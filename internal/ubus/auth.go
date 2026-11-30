package ubus

import (
	"context"
	"time"
)

// AuthorizeTimeout — дедлайн проверки прав из демона (№60 §9.2, решение D4
// задачи №66). 2 с относятся именно к вызову session.access из демона и не
// имеют отношения к script_timeout uhttpd.
const AuthorizeTimeout = 2 * time.Second

// Причины отказа. Значения используются только в журнале; вызывающему они не
// раскрываются.
const (
	ReasonE2Stub       = "e2_stub"
	ReasonMissingSID   = "missing_sid"
	ReasonMalformedSID = "malformed_sid"
)

// DecisionKind — результат проверки прав.
type DecisionKind int

const (
	// DecisionAllow — вызов разрешён; в E2 не возвращается.
	DecisionAllow DecisionKind = iota
	// DecisionDeny — вызов запрещён (нет права, нет сессии, неверный SID).
	DecisionDeny
	// DecisionUnavailable — проверка не выполнена (rpcd/ubusd недоступны,
	// таймаут, обрыв). Для вызывающего неотличима от DecisionDeny.
	DecisionUnavailable
)

func (k DecisionKind) String() string {
	switch k {
	case DecisionAllow:
		return "allow"
	case DecisionDeny:
		return "deny"
	case DecisionUnavailable:
		return "unavailable"
	default:
		return "unknown"
	}
}

// Decision — результат проверки. Reason читается только журналом.
type Decision struct {
	Kind   DecisionKind
	Reason string
}

// AllowDecision возвращает разрешение.
func AllowDecision() Decision { return Decision{Kind: DecisionAllow} }

// DenyDecision возвращает отказ с причиной для журнала.
func DenyDecision(reason string) Decision {
	return Decision{Kind: DecisionDeny, Reason: reason}
}

// UnavailableDecision возвращает «проверка недоступна» с причиной для журнала.
func UnavailableDecision(reason string) Decision {
	return Decision{Kind: DecisionUnavailable, Reason: reason}
}

// Authorizer — единственная точка проверки прав. В E3 реализация вызывает
// session.access с дедлайном AuthorizeTimeout; обработчики методов и их
// контракт при замене не меняются.
type Authorizer interface {
	Authorize(ctx context.Context, sid, object, method string) Decision
}

// AuthorizerFunc — адаптер функции к Authorizer (используется тестами,
// которые проверяют путь после разрешения).
type AuthorizerFunc func(ctx context.Context, sid, object, method string) Decision

// Authorize реализует Authorizer.
func (f AuthorizerFunc) Authorize(ctx context.Context, sid, object, method string) Decision {
	return f(ctx, sid, object, method)
}

// DenyAuthorizer — заглушка E2: любой вызов запрещён, включая вызовы с
// корректным SID. Заглушка не возвращает Allow ни при каких входных данных,
// поэтому каркас работает fail-closed.
type DenyAuthorizer struct{}

// Authorize всегда возвращает отказ.
func (DenyAuthorizer) Authorize(context.Context, string, string, string) Decision {
	return DenyDecision(ReasonE2Stub)
}

var _ Authorizer = DenyAuthorizer{}
