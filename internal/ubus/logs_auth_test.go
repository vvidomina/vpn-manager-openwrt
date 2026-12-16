package ubus

import (
	"context"
	"sync/atomic"
	"testing"
)

func logsObject(t *testing.T) Object {
	t.Helper()
	for _, o := range Registry() {
		if o.Name == "vpnmanager.logs" {
			return o
		}
	}
	t.Fatal("object vpnmanager.logs is missing")
	return Object{}
}

func invokeLogs(t *testing.T, method, sid string) Invoke {
	t.Helper()
	return invoke(t, method, func(tbl *msgTable) {
		if method == "tail" {
			tbl.SetString("file", "vpnmanager.log")
			tbl.SetInt32("lines", 20)
		}
		if sid != "" {
			tbl.SetString(sidField, sid)
		}
	})
}

func hasTableKey(tbl *msgTable, key string) bool {
	if tbl == nil {
		return false
	}
	for _, e := range tbl.entries {
		if e.name == key {
			return true
		}
	}
	return false
}

func TestLogsMethodsRequireSIDAndAuthorization(t *testing.T) {
	for _, method := range []string{"list", "tail", "get_rotation"} {
		t.Run(method+"/allow", func(t *testing.T) {
			var called atomic.Int64
			var gotObject, gotMethod string
			d := newTestDispatcher(t, AuthorizerFunc(func(_ context.Context, _ string, object, name string) Decision {
				gotObject, gotMethod = object, name
				return AllowDecision()
			}), nil)
			d.SetHandler(handlerFunc(func(_ context.Context, object, name string, _ map[string]any) (map[string]any, error) {
				called.Add(1)
				return map[string]any{"lines": []any{"ok"}}, nil
			}))
			reply := d.Handle(context.Background(), logsObject(t), invokeLogs(t, method, validTestSID))
			if reply == nil || reply.IsStatus {
				t.Fatalf("reply = %+v, want application success", reply)
			}
			if hasTableKey(reply.Data, "code") {
				t.Fatalf("unexpected application error reply for %s", method)
			}
			if called.Load() != 1 {
				t.Fatalf("handler calls = %d, want 1", called.Load())
			}
			if gotObject != "vpnmanager.logs" || gotMethod != method {
				t.Fatalf("authorizer got %s.%s, want vpnmanager.logs.%s", gotObject, gotMethod, method)
			}
		})

		t.Run(method+"/deny", func(t *testing.T) {
			var called atomic.Int64
			d := newTestDispatcher(t, DenyAuthorizer{}, nil)
			d.SetHandler(handlerFunc(func(context.Context, string, string, map[string]any) (map[string]any, error) {
				called.Add(1)
				return map[string]any{"lines": []any{"secret"}}, nil
			}))
			reply := d.Handle(context.Background(), logsObject(t), invokeLogs(t, method, validTestSID))
			if reply == nil || reply.IsStatus || tableString(t, reply.Data, "code") != CodeForbidden {
				t.Fatalf("denied call reply = %+v, want VM_ERR_FORBIDDEN", reply)
			}
			if called.Load() != 0 {
				t.Fatal("handler ran after a denied authorization")
			}
		})

		t.Run(method+"/missing_sid", func(t *testing.T) {
			var called atomic.Int64
			d := newTestDispatcher(t, AuthorizerFunc(func(context.Context, string, string, string) Decision {
				return AllowDecision()
			}), nil)
			d.SetHandler(handlerFunc(func(context.Context, string, string, map[string]any) (map[string]any, error) {
				called.Add(1)
				return map[string]any{}, nil
			}))
			reply := d.Handle(context.Background(), logsObject(t), invokeLogs(t, method, ""))
			if reply == nil || reply.IsStatus || tableString(t, reply.Data, "code") != CodeForbidden {
				t.Fatalf("missing SID reply = %+v, want VM_ERR_FORBIDDEN", reply)
			}
			if called.Load() != 0 {
				t.Fatal("handler ran without a SID")
			}
		})
	}
}

func TestLogsSetRotationIsNotInRegistry(t *testing.T) {
	d := newTestDispatcher(t, AuthorizerFunc(func(context.Context, string, string, string) Decision {
		return AllowDecision()
	}), nil)
	reply := d.Handle(context.Background(), logsObject(t), invokeLogs(t, "set_rotation", validTestSID))
	if reply == nil || !reply.IsStatus || reply.Status != StatusMethodNotFound {
		t.Fatalf("set_rotation reply = %+v, want STATUS %d", reply, StatusMethodNotFound)
	}
}
