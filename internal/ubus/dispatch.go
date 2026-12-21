package ubus

import (
	"context"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/requestctx"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// sidField — имя поля, из которого берётся SID. Другие поля identity
// (user, username, actor, uid) для авторизации не читаются (№12 §9.1).
const sidField = "ubus_rpc_session"

// Invoke — разобранный входящий вызов.
type Invoke struct {
	Seq     uint16
	Peer    uint32
	ObjID   uint32
	Method  string
	Data    map[string]msgValue
	HasData bool
	NoReply bool
}

// Reply — подготовленный ответ. IsStatus=true означает транспортный STATUS-
// ответ, иначе DATA с прикладной таблицей.
type Reply struct {
	IsStatus bool
	Status   int32
	Data     *msgTable
}

func statusReply(code int32) *Reply {
	return &Reply{IsStatus: true, Status: code}
}

// Handler executes an authorized application method. It receives plain Go
// values and returns a table-shaped result. A nil handler keeps the safe
// unsupported response.
type Handler interface {
	Invoke(ctx context.Context, object, method string, args map[string]any) (map[string]any, error)
}

// Dispatcher is the single entry point for every method call. After a
// successful authorization the registered handler runs; without a handler the
// call is refused with VM_ERR_UNSUPPORTED and no side effects.
type Dispatcher struct {
	mu         sync.RWMutex
	authorizer Authorizer
	handler    Handler
	log        logging.Logger
	limiter    *denyLimiter
	timeout    time.Duration
	stubCalls  atomic.Int64
}

func newDispatcher(a Authorizer, log logging.Logger) *Dispatcher {
	if a == nil {
		a = DenyAuthorizer{}
	}
	if log == nil {
		log = logging.New(io.Discard, logging.LevelError)
	}
	return &Dispatcher{
		authorizer: a,
		log:        log,
		limiter:    newDenyLimiter(time.Second, time.Now),
		timeout:    AuthorizeTimeout,
	}
}

// SetAuthorizer заменяет реализацию проверки прав. Вызывается при старте
// демона (E3 подключает SessionAuthorizer) и из тестов; nil означает
// безопасный режим DenyAuthorizer. Метод безопасен для конкурентных вызовов.
func (d *Dispatcher) SetAuthorizer(a Authorizer) {
	if a == nil {
		a = DenyAuthorizer{}
	}
	d.mu.Lock()
	d.authorizer = a
	d.mu.Unlock()
}

func (d *Dispatcher) authorizerFor() Authorizer {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.authorizer
}

// SetHandler registers the application handler. A nil value restores the safe
// unsupported response.
func (d *Dispatcher) SetHandler(h Handler) {
	d.mu.Lock()
	d.handler = h
	d.mu.Unlock()
}

func (d *Dispatcher) handlerFor() Handler {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.handler
}

// Handle выполняет разбор и проверку вызова в фиксированном порядке:
// объект/метод → формат аргументов → SID → авторизация → ответ. Любая ошибка
// на любом шаге ведёт к отказу; бизнес-обработчика в E2 нет.
func (d *Dispatcher) Handle(ctx context.Context, obj Object, inv Invoke) *Reply {
	if inv.NoReply {
		// Ответ не формируется, побочных действий нет, вызов не считается
		// разрешённым (#66 §6.4 п.6).
		d.log.Debug("вызов с NO_REPLY: ответ не отправляется", "object", obj.Name, "method", inv.Method)
		return nil
	}

	method, ok := obj.FindMethod(inv.Method)
	if !ok {
		// Транспортный код 3: метода нет в объекте. ubusd не проверяет методы
		// сам, поэтому решение принимает демон (libubus-obj.c).
		d.log.Warn("неизвестный метод", "object", obj.Name, "method", inv.Method, "status", StatusMethodNotFound)
		return statusReply(StatusMethodNotFound)
	}

	if !inv.HasData {
		d.log.Warn("вызов без аргументов", "object", obj.Name, "method", method.Name, "status", StatusInvalidArgument)
		return statusReply(StatusInvalidArgument)
	}

	if err := validateArgs(method, inv.Data); err != nil {
		// Прикладная ошибка формата: вызов не доходит до авторизации и до
		// обработчика. Значения аргументов не журналируются.
		d.log.Warn("неверный формат аргументов", "object", obj.Name, "method", method.Name, "error", err)
		return &Reply{Data: errorTable(CodeInvalidArgument, "неверный аргумент")}
	}

	sid, reason := extractSID(inv.Data)
	if reason != "" {
		return d.deny(obj, method, sid, reason)
	}

	actx, cancel := context.WithTimeout(ctx, d.timeout)
	decision := d.authorizerFor().Authorize(actx, sid, obj.Name, method.Name)
	cancel()

	if decision.Kind != DecisionAllow {
		reason := decision.Reason
		if reason == "" {
			reason = "denied"
		}
		return d.denyDecision(obj, method, sid, decision.Kind, reason)
	}

	handler := d.handlerFor()
	if handler == nil {
		d.stubCalls.Add(1)
		return &Reply{Data: errorTable(CodeUnsupported, "method is registered but has no implementation")}
	}
	result, err := handler.Invoke(requestctx.WithSessionSID(ctx, sid), obj.Name, method.Name, argsToMap(inv.Data))
	if err != nil {
		code := vmerrors.CodeOf(err)
		if code == "" {
			code = vmerrors.CodeInternal
		}
		return &Reply{Data: errorTable(string(code), err.Error())}
	}
	return &Reply{Data: tableFromMap(result)}
}

// extractSID достаёт SID из DATA. Возвращает причину отказа, если SID нет или
// он некорректен. Поля user/username/actor/uid не читаются.
func extractSID(data map[string]msgValue) (string, string) {
	v, ok := data[sidField]
	if !ok {
		return "", ReasonMissingSID
	}
	sid, ok := v.string()
	if !ok {
		return "", ReasonMalformedSID
	}
	if !ValidSID(sid) {
		return sid, ReasonMalformedSID
	}
	return sid, ""
}

func (d *Dispatcher) deny(obj Object, m Method, sid, reason string) *Reply {
	return d.denyDecision(obj, m, sid, DecisionDeny, reason)
}

func (d *Dispatcher) denyDecision(obj Object, m Method, sid string, kind DecisionKind, reason string) *Reply {
	d.record(obj.Name, m.Name, sid, kind, reason)
	// Вызывающему не раскрывается, какая проверка не прошла.
	return &Reply{Data: errorTable(CodeForbidden, "доступ запрещён")}
}

// record пишет отказ в журнал с ограничением частоты: не более одной записи на
// (sid:<8>, object, method) в секунду. Полный SID не журналируется.
func (d *Dispatcher) record(object, method, sid string, kind DecisionKind, reason string) {
	source := "local"
	if sid != "" {
		source = "http"
	}
	key := RedactSID(sid) + "|" + object + "|" + method
	suppressed, ok := d.limiter.shouldLog(key, d.limiter.now())
	if !ok {
		return
	}
	kv := []any{
		"sid", RedactSID(sid),
		"object", object,
		"method", method,
		"decision", kind.String(),
		"reason", reason,
		"source", source,
	}
	if suppressed > 0 {
		kv = append(kv, "suppressed", suppressed)
	}
	d.log.Info("отказ в доступе", kv...)
}

// validateArgs сверяет типы переданных аргументов с сигнатурой метода.
// Неизвестные аргументы игнорируются: uhttpd добавляет ubus_rpc_session, а
// будущие версии могут присылать дополнительные поля. Отсутствие аргумента не
// считается ошибкой формата: обязательность полей проверяется бизнес-логикой
// (E3+), а в E2 её нет.
func validateArgs(m Method, data map[string]msgValue) error {
	for _, a := range m.Args {
		v, ok := data[a.Name]
		if !ok {
			continue
		}
		if !v.matchesType(a.Type) {
			return argTypeError{arg: a.Name}
		}
	}
	return nil
}

type argTypeError struct{ arg string }

func (e argTypeError) Error() string { return "argument " + e.arg + " has unexpected type" }

// denyLimiter ограничивает частоту записей об отказах.
type denyLimiter struct {
	mu         sync.Mutex
	interval   time.Duration
	now        func() time.Time
	last       map[string]time.Time
	suppressed map[string]int
}

func newDenyLimiter(interval time.Duration, now func() time.Time) *denyLimiter {
	return &denyLimiter{
		interval:   interval,
		now:        now,
		last:       make(map[string]time.Time),
		suppressed: make(map[string]int),
	}
}

// shouldLog сообщает, нужно ли писать запись, и сколько записей было подавлено
// с прошлого раза.
func (l *denyLimiter) shouldLog(key string, at time.Time) (int, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if last, ok := l.last[key]; ok && at.Sub(last) < l.interval {
		l.suppressed[key]++
		return 0, false
	}
	suppressed := l.suppressed[key]
	delete(l.suppressed, key)
	l.last[key] = at
	return suppressed, true
}
