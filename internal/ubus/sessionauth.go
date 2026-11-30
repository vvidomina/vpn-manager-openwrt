package ubus

import (
	"context"
	"fmt"
)

// Объект и метод rpcd для проверки прав (№12 §9.1, №60 §9.2, №66 §4.1).
const (
	sessionObject = "session"
	sessionMethod = "access"
	// sessionGetMethod — метод rpcd session.get, возвращающий данные сессии,
	// включая username при наличии (№12 §6.4, W-11 критерий 11).
	sessionGetMethod = "get"
	// authScope — scope ACL, который проверяет uhttpd и rpcd
	// (rpc_session_access(sid, "ubus", object, function)). Передаётся явно,
	// хотя rpcd подставляет "ubus" по умолчанию.
	authScope = "ubus"
)

// Причины отказа E3. Значения попадают только в журнал демона; вызывающему
// они не раскрываются.
const (
	ReasonSIDInvalid      = "sid_invalid"
	ReasonEmptyTarget     = "empty_target"
	ReasonRPCDUnavailable = "rpcd_unavailable"
	ReasonLookupFailed    = "session_lookup_failed"
	ReasonCallFailed      = "session_access_failed"
	ReasonBadReply        = "session_access_bad_reply"
	ReasonAccessDenied    = "session_access_denied"
	ReasonUnknownSession  = "unknown_session"
)

// CallerProvider отдаёт текущее соединение с ubusd. Провайдер нужен потому,
// что после переподключения объектные id и само соединение меняются, а
// Authorizer живёт всё время работы демона.
type CallerProvider interface {
	Caller() Caller
}

// SessionAuthorizer проверяет право на пару (object, method) через
// rpcd session.access. Любая неопределённость — отказ: разрешение выдаётся
// только при явном access:true.
type SessionAuthorizer struct {
	provider CallerProvider
}

// NewSessionAuthorizer создаёт авторизатор поверх текущего соединения ubus.
func NewSessionAuthorizer(p CallerProvider) *SessionAuthorizer {
	return &SessionAuthorizer{provider: p}
}

var _ Authorizer = (*SessionAuthorizer)(nil)

// Authorize вызывает session.access{sid, scope:"ubus", object, function} и
// разрешает вызов только при access:true. Дедлайн задаёт вызывающий
// (Dispatcher.Handle передаёт AuthorizeTimeout = 2 с), он покрывает и LOOKUP,
// и сам вызов.
func (a *SessionAuthorizer) Authorize(ctx context.Context, sid, object, method string) Decision {
	// Формат SID повторно не ослабляется: до rpcd доходит только 32 hex.
	if !ValidSID(sid) {
		return DenyDecision(ReasonSIDInvalid)
	}
	if object == "" || method == "" {
		// Точные имена обязательны: wildcard и подстановка не допускаются.
		return DenyDecision(ReasonEmptyTarget)
	}

	var provider CallerProvider
	if a != nil {
		provider = a.provider
	}
	if provider == nil {
		return UnavailableDecision(ReasonRPCDUnavailable)
	}
	caller := provider.Caller()
	if caller == nil {
		// Нет соединения с ubusd: rpcd недоступен, разрешать нечего.
		return UnavailableDecision(ReasonRPCDUnavailable)
	}

	objID, err := caller.Lookup(ctx, sessionObject)
	if err != nil {
		return UnavailableDecision(ReasonLookupFailed)
	}

	req := &msgTable{}
	req.SetString(sidField, sid)
	req.SetString("scope", authScope)
	req.SetString("object", object)
	req.SetString("function", method)

	msgs, status, err := caller.Call(ctx, objID, sessionMethod, req.marshal())
	if err != nil {
		return UnavailableDecision(ReasonCallFailed)
	}
	if status != StatusOK {
		// 2 — rpcd не принял SID, 4 — неизвестная или истёкшая сессия:
		// это решение об отказе. Остальные статусы означают, что проверка
		// не выполнена. Для вызывающего разницы нет: оба случая — отказ.
		switch status {
		case StatusInvalidArgument:
			return DenyDecision(ReasonMalformedSID)
		case StatusNotFound:
			return DenyDecision(ReasonUnknownSession)
		default:
			return UnavailableDecision(fmt.Sprintf("rpcd_status_%d", status))
		}
	}

	access, ok := parseAccessReply(msgs)
	if !ok {
		// Нет поля access, неверный тип, несколько противоречивых ответов
		// или битая таблица: это не разрешение.
		return UnavailableDecision(ReasonBadReply)
	}
	if !access {
		return DenyDecision(ReasonAccessDenied)
	}
	return AllowDecision()
}

// parseAccessReply извлекает булево access из ответа session.access. Ответ
// обязан содержать ровно одну таблицу DATA с полем access типа bool; пустой
// или неоднозначный ответ разрешением не считается.
func parseAccessReply(msgs []*Message) (bool, bool) {
	var (
		access  bool
		found   bool
		dataNum int
	)
	for _, m := range msgs {
		if m == nil || m.Type != MsgData {
			continue
		}
		payload, ok := m.attr(AttrData)
		if !ok {
			continue
		}
		dataNum++
		table, err := parseMsgTable(payload)
		if err != nil {
			return false, false
		}
		v, ok := table["access"]
		if !ok {
			return false, false
		}
		value, ok := v.boolValue()
		if !ok {
			return false, false
		}
		if found && value != access {
			// Два противоречивых DATA-сообщения: неоднозначный ответ.
			return false, false
		}
		access, found = value, true
	}
	if dataNum != 1 || !found {
		return false, false
	}
	return access, true
}

// Audit actor (W-11 критерий 11): доверенная личность текущей сессии,
// полученная через rpcd session.get. При отсутствии username применяется
// безопасный fallback sid:<первые 8 символов SID>. Полный SID никогда не
// возвращается и не журналируется.

// Actor возвращает audit actor для заданного SID. Любая неопределённость
// (ошибка, таймаут, некорректный ответ, отсутствие username) приводит к
// fallback sid:<8>, а не к пустому значению и не к повышению прав.
func (a *SessionAuthorizer) Actor(ctx context.Context, sid string) string {
	return a.resolveActor(ctx, sid)
}

// resolveActor — внутренняя реализация: обращается к rpcd session.get и
// извлекает username из поля values.username. При любой ошибке возвращает
// fallback, не раскрывая SID.
func (a *SessionAuthorizer) resolveActor(ctx context.Context, sid string) string {
	fallback := RedactSID(sid)
	if !ValidSID(sid) {
		return fallback
	}

	var provider CallerProvider
	if a != nil {
		provider = a.provider
	}
	if provider == nil {
		return fallback
	}
	caller := provider.Caller()
	if caller == nil {
		return fallback
	}

	// Дедлайн взаимодействия с rpcd: 2 с, если вызывающий не задал свой.
	actx := ctx
	cancel := func() {}
	if _, ok := ctx.Deadline(); !ok {
		var c context.CancelFunc
		actx, c = context.WithTimeout(ctx, AuthorizeTimeout)
		cancel = c
	}
	defer cancel()

	objID, err := caller.Lookup(actx, sessionObject)
	if err != nil {
		return fallback
	}

	req := &msgTable{}
	req.SetString(sidField, sid)
	// keys не передаём: session.get без keys возвращает все data, включая
	// username. Это совместимо с rpcd get_policy (keys опционален).

	msgs, status, err := caller.Call(actx, objID, sessionGetMethod, req.marshal())
	if err != nil || status != StatusOK {
		return fallback
	}

	username, ok := parseSessionUsername(msgs)
	if !ok || username == "" {
		return fallback
	}
	return username
}

// parseSessionUsername извлекает username из ответа session.get.
// Ожидается ровно одно DATA-сообщение с таблицей values, внутри которой
// может быть поле username строкового типа. Любая неоднозначность, неверный
// тип, пустой или противоречивый ответ считаются некорректными.
func parseSessionUsername(msgs []*Message) (string, bool) {
	var (
		dataNum       int
		username      string
		usernameFound bool
		valuesFound   bool
	)
	for _, m := range msgs {
		if m == nil || m.Type != MsgData {
			continue
		}
		payload, ok := m.attr(AttrData)
		if !ok {
			continue
		}
		dataNum++
		table, err := parseMsgTable(payload)
		if err != nil {
			return "", false
		}

		// Прямое поле username на верхнем уровне (на случай совместимости).
		if v, ok := table["username"]; ok {
			s, ok := v.string()
			if !ok {
				return "", false
			}
			if usernameFound && s != username {
				return "", false
			}
			username, usernameFound = s, true
		}

		v, hasValues := table["values"]
		if !hasValues {
			continue
		}
		if v.typ != TypeTable {
			return "", false
		}
		valuesFound = true
		if u, ok := v.table["username"]; ok {
			s, ok := u.string()
			if !ok {
				return "", false
			}
			if usernameFound && s != username {
				return "", false
			}
			username, usernameFound = s, true
		}
	}
	if dataNum != 1 {
		return "", false
	}
	if !valuesFound && !usernameFound {
		// session.get всегда возвращает values; отсутствие — некорректный ответ.
		return "", false
	}
	if !usernameFound {
		return "", true
	}
	if username == "" {
		return "", true
	}
	return username, true
}
