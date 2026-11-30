package ubus

import (
	"bytes"
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
)

func vpnmanagerObject(t *testing.T) Object {
	t.Helper()
	for _, o := range Registry() {
		if o.Name == "vpnmanager" {
			return o
		}
	}
	t.Fatal("object vpnmanager is missing")
	return Object{}
}

func invoke(t *testing.T, method string, fields func(*msgTable)) Invoke {
	t.Helper()
	tbl := &msgTable{}
	if fields != nil {
		fields(tbl)
	}
	data, err := parseMsgTable(tbl.marshal())
	if err != nil {
		t.Fatalf("invoke data: %v", err)
	}
	return Invoke{Seq: 5, Peer: 9, ObjID: 1, Method: method, HasData: true, Data: data}
}

func tableString(t *testing.T, tbl *msgTable, key string) string {
	t.Helper()
	if tbl == nil {
		t.Fatal("reply has no data table")
	}
	for _, e := range tbl.entries {
		if e.name != key {
			continue
		}
		if e.typ != TypeString || len(e.payload) == 0 || e.payload[len(e.payload)-1] != 0 {
			t.Fatalf("entry %q is not a string", key)
		}
		return string(e.payload[:len(e.payload)-1])
	}
	t.Fatalf("reply has no field %q", key)
	return ""
}

func newTestDispatcher(t *testing.T, a Authorizer, logBuf *bytes.Buffer) *Dispatcher {
	t.Helper()
	var log logging.Logger
	if logBuf != nil {
		log = logging.New(logBuf, logging.LevelInfo)
	}
	return newDispatcher(a, log)
}

func TestDispatchUnknownMethod(t *testing.T) {
	d := newTestDispatcher(t, DenyAuthorizer{}, nil)
	reply := d.Handle(context.Background(), vpnmanagerObject(t), invoke(t, "nope", nil))
	if reply == nil || !reply.IsStatus || reply.Status != StatusMethodNotFound {
		t.Fatalf("reply = %+v, want STATUS %d", reply, StatusMethodNotFound)
	}
}

func TestDispatchMissingData(t *testing.T) {
	d := newTestDispatcher(t, DenyAuthorizer{}, nil)
	reply := d.Handle(context.Background(), vpnmanagerObject(t), Invoke{Method: "status"})
	if reply == nil || !reply.IsStatus || reply.Status != StatusInvalidArgument {
		t.Fatalf("reply = %+v, want STATUS %d", reply, StatusInvalidArgument)
	}
}

func TestDispatchBadArgumentType(t *testing.T) {
	var calls atomic.Int64
	a := AuthorizerFunc(func(context.Context, string, string, string) Decision {
		calls.Add(1)
		return AllowDecision()
	})
	d := newTestDispatcher(t, a, nil)

	// server_id объявлен строкой, передаётся int32.
	inv := invoke(t, "enable", func(tbl *msgTable) {
		tbl.SetInt32("server_id", 1)
		tbl.SetString("ubus_rpc_session", validTestSID)
	})
	reply := d.Handle(context.Background(), vpnmanagerObject(t), inv)
	if reply == nil || reply.IsStatus {
		t.Fatalf("reply = %+v, want application error", reply)
	}
	if code := tableString(t, reply.Data, "code"); code != CodeInvalidArgument {
		t.Fatalf("code = %q, want %q", code, CodeInvalidArgument)
	}
	if calls.Load() != 0 {
		t.Fatal("authorizer must not be called for malformed arguments")
	}
	if d.stubCalls.Load() != 0 {
		t.Fatal("stub must not be called for malformed arguments")
	}
}

func TestDispatchMissingSID(t *testing.T) {
	var calls atomic.Int64
	a := AuthorizerFunc(func(context.Context, string, string, string) Decision {
		calls.Add(1)
		return AllowDecision()
	})
	d := newTestDispatcher(t, a, nil)

	reply := d.Handle(context.Background(), vpnmanagerObject(t), invoke(t, "status", nil))
	if reply == nil || reply.IsStatus {
		t.Fatalf("reply = %+v, want application error", reply)
	}
	if code := tableString(t, reply.Data, "code"); code != CodeForbidden {
		t.Fatalf("code = %q, want %q", code, CodeForbidden)
	}
	if calls.Load() != 0 {
		t.Fatal("authorizer must not be called without a SID")
	}
}

func TestDispatchMalformedSID(t *testing.T) {
	cases := map[string]func(*msgTable){
		"short":      func(tbl *msgTable) { tbl.SetString(sidField, "abc") },
		"uppercase":  func(tbl *msgTable) { tbl.SetString(sidField, strings.ToUpper(validTestSID)) },
		"non-string": func(tbl *msgTable) { tbl.SetInt32(sidField, 1) },
	}
	for name, fields := range cases {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int64
			a := AuthorizerFunc(func(context.Context, string, string, string) Decision {
				calls.Add(1)
				return AllowDecision()
			})
			d := newTestDispatcher(t, a, nil)
			reply := d.Handle(context.Background(), vpnmanagerObject(t), invoke(t, "status", fields))
			if reply == nil || reply.IsStatus {
				t.Fatalf("reply = %+v, want application error", reply)
			}
			if code := tableString(t, reply.Data, "code"); code != CodeForbidden {
				t.Fatalf("code = %q", code)
			}
			if calls.Load() != 0 {
				t.Fatal("authorizer must not be called with a malformed SID")
			}
		})
	}
}

func TestDispatchDenyAuthorizerBlocksCall(t *testing.T) {
	var logBuf bytes.Buffer
	d := newTestDispatcher(t, DenyAuthorizer{}, &logBuf)

	inv := invoke(t, "status", func(tbl *msgTable) { tbl.SetString(sidField, validTestSID) })
	reply := d.Handle(context.Background(), vpnmanagerObject(t), inv)
	if reply == nil || reply.IsStatus {
		t.Fatalf("reply = %+v, want application error", reply)
	}
	if code := tableString(t, reply.Data, "code"); code != CodeForbidden {
		t.Fatalf("code = %q, want %q", code, CodeForbidden)
	}
	if d.stubCalls.Load() != 0 {
		t.Fatal("stub must not run after a deny")
	}

	out := logBuf.String()
	if strings.Contains(out, validTestSID) {
		t.Fatalf("full SID leaked into the log: %q", out)
	}
	if !strings.Contains(out, "sid:01234567") {
		t.Fatalf("redacted SID missing from the log: %q", out)
	}
	if !strings.Contains(out, "reason=e2_stub") {
		t.Fatalf("reason missing from the log: %q", out)
	}
}

func TestDispatchAuthorizerReceivesExactPair(t *testing.T) {
	var gotObj, gotMethod string
	a := AuthorizerFunc(func(_ context.Context, _ string, object, method string) Decision {
		gotObj, gotMethod = object, method
		return DenyDecision("test")
	})
	d := newTestDispatcher(t, a, nil)
	inv := invoke(t, "disable", func(tbl *msgTable) {
		tbl.SetString(sidField, validTestSID)
		tbl.SetString("reason", "manual")
	})
	d.Handle(context.Background(), vpnmanagerObject(t), inv)
	if gotObj != "vpnmanager" || gotMethod != "disable" {
		t.Fatalf("authorizer got %s.%s", gotObj, gotMethod)
	}
}

func TestDispatchAuthorizerDeadline(t *testing.T) {
	var tooLong atomic.Bool
	a := AuthorizerFunc(func(ctx context.Context, _, _, _ string) Decision {
		dl, ok := ctx.Deadline()
		if !ok {
			tooLong.Store(true)
			return DenyDecision("no_deadline")
		}
		if remaining := time.Until(dl); remaining > AuthorizeTimeout {
			tooLong.Store(true)
		}
		return DenyDecision("checked")
	})
	d := newTestDispatcher(t, a, nil)
	inv := invoke(t, "status", func(tbl *msgTable) { tbl.SetString(sidField, validTestSID) })
	d.Handle(context.Background(), vpnmanagerObject(t), inv)
	if tooLong.Load() {
		t.Fatalf("authorize context must carry a deadline of at most %s", AuthorizeTimeout)
	}
}

func TestDispatchAllowReachesStubWithoutSuccess(t *testing.T) {
	d := newTestDispatcher(t, AuthorizerFunc(func(context.Context, string, string, string) Decision {
		return AllowDecision()
	}), nil)

	inv := invoke(t, "status", func(tbl *msgTable) { tbl.SetString(sidField, validTestSID) })
	reply := d.Handle(context.Background(), vpnmanagerObject(t), inv)
	if reply == nil || reply.IsStatus {
		t.Fatalf("reply = %+v, want application error", reply)
	}
	if code := tableString(t, reply.Data, "code"); code != CodeUnsupported {
		t.Fatalf("code = %q, want %q (E2 must not report success)", code, CodeUnsupported)
	}
	if d.stubCalls.Load() != 1 {
		t.Fatalf("stub calls = %d, want 1", d.stubCalls.Load())
	}
}

func TestDispatchNoReplySendsNothing(t *testing.T) {
	d := newTestDispatcher(t, DenyAuthorizer{}, nil)
	inv := invoke(t, "status", func(tbl *msgTable) { tbl.SetString(sidField, validTestSID) })
	inv.NoReply = true
	if reply := d.Handle(context.Background(), vpnmanagerObject(t), inv); reply != nil {
		t.Fatalf("NO_REPLY produced a reply: %+v", reply)
	}
	if d.stubCalls.Load() != 0 {
		t.Fatal("NO_REPLY must not reach the stub")
	}
}

func TestDispatchNeverLogsRequestData(t *testing.T) {
	var logBuf bytes.Buffer
	d := newTestDispatcher(t, DenyAuthorizer{}, &logBuf)
	var subs Object
	for _, o := range Registry() {
		if o.Name == "vpnmanager.subscriptions" {
			subs = o
		}
	}
	inv := invoke(t, "add", func(tbl *msgTable) {
		tbl.SetString(sidField, validTestSID)
		tbl.SetString("url", "https://secret.example/subscription")
		tbl.SetString("name", "secret-name")
	})
	d.Handle(context.Background(), subs, inv)
	out := logBuf.String()
	for _, secret := range []string{validTestSID, "secret.example", "secret-name"} {
		if strings.Contains(out, secret) {
			t.Fatalf("request data leaked into the log: %q", out)
		}
	}
}

func TestDispatchRateLimitsDenials(t *testing.T) {
	var logBuf bytes.Buffer
	d := newTestDispatcher(t, DenyAuthorizer{}, &logBuf)

	now := time.Unix(1000, 0)
	d.limiter.now = func() time.Time { return now }

	inv := invoke(t, "status", func(tbl *msgTable) { tbl.SetString(sidField, validTestSID) })
	d.Handle(context.Background(), vpnmanagerObject(t), inv)
	d.Handle(context.Background(), vpnmanagerObject(t), inv)

	out := logBuf.String()
	if got := strings.Count(out, "отказ в доступе"); got != 1 {
		t.Fatalf("log records = %d, want 1 (second is rate limited): %q", got, out)
	}

	now = now.Add(1100 * time.Millisecond)
	d.Handle(context.Background(), vpnmanagerObject(t), inv)
	out = logBuf.String()
	if !strings.Contains(out, "suppressed=1") {
		t.Fatalf("suppressed counter missing: %q", out)
	}
}
