// Package requestctx carries the validated ubus request identity from the
// transport dispatcher to application handlers without creating an import
// cycle between internal/ubus and internal/api.
package requestctx

import "context"

type sessionSIDKey struct{}

// WithSessionSID stores the already validated session SID.
func WithSessionSID(ctx context.Context, sid string) context.Context {
	return context.WithValue(ctx, sessionSIDKey{}, sid)
}

// SessionSID returns the validated SID of the current ubus request, if any.
func SessionSID(ctx context.Context) (string, bool) {
	sid, ok := ctx.Value(sessionSIDKey{}).(string)
	if !ok || sid == "" {
		return "", false
	}
	return sid, true
}
