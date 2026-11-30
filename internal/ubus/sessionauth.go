package ubus

import (
	"context"
	"fmt"
)

// Объект и метод rpcd для проверки прав (№12 §9.1, №60 §9.2, №66 §4.1).
const (
	sessionObject = "session"
	sessionMethod = "access"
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
