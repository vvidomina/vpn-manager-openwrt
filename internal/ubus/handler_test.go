package ubus

import (
	"context"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

type handlerFunc func(ctx context.Context, object, method string, args map[string]any) (map[string]any, error)

func (f handlerFunc) Invoke(ctx context.Context, object, method string, args map[string]any) (map[string]any, error) {
	return f(ctx, object, method, args)
}

func objectByName(t *testing.T, name string) Object {
	t.Helper()
	for _, o := range Registry() {
		if o.Name == name {
			return o
		}
	}
	t.Fatalf("object %s is missing", name)
	return Object{}
}

func allowAll() Authorizer {
	return AuthorizerFunc(func(context.Context, string, string, string) Decision {
		return AllowDecision()
	})
}

func TestDispatchInvokesHandler(t *testing.T) {
	d := newTestDispatcher(t, allowAll(), nil)
	var gotObject, gotMethod string
	var gotArgs map[string]any
	d.SetHandler(handlerFunc(func(ctx context.Context, object, method string, args map[string]any) (map[string]any, error) {
		gotObject, gotMethod, gotArgs = object, method, args
		return map[string]any{"ok": "yes", "count": int64(2)}, nil
	}))

	inv := invoke(t, "add", func(tbl *msgTable) {
		tbl.SetString(sidField, validTestSID)
		tbl.SetString("name", "Main")
		tbl.SetBool("restricted", true)
	})
	reply := d.Handle(context.Background(), objectByName(t, "vpnmanager.subscriptions"), inv)
	if reply == nil || reply.IsStatus {
		t.Fatalf("reply = %+v", reply)
	}
	if gotObject != "vpnmanager.subscriptions" || gotMethod != "add" {
		t.Fatalf("handler got %s.%s", gotObject, gotMethod)
	}
	if gotArgs["name"] != "Main" || gotArgs["restricted"] != true {
		t.Fatalf("args = %+v", gotArgs)
	}
	if tableString(t, reply.Data, "ok") != "yes" {
		t.Fatalf("unexpected ok value")
	}
}

func TestDispatchMapsHandlerErrorCode(t *testing.T) {
	d := newTestDispatcher(t, allowAll(), nil)
	d.SetHandler(handlerFunc(func(context.Context, string, string, map[string]any) (map[string]any, error) {
		return nil, vmerrors.New(vmerrors.CodeNotFound, "servers.get", "unknown server")
	}))
	inv := invoke(t, "status", func(tbl *msgTable) { tbl.SetString(sidField, validTestSID) })
	reply := d.Handle(context.Background(), vpnmanagerObject(t), inv)
	if reply == nil || reply.IsStatus {
		t.Fatalf("reply = %+v", reply)
	}
	if code := tableString(t, reply.Data, "code"); code != string(vmerrors.CodeNotFound) {
		t.Fatalf("code = %q", code)
	}
}

func TestDispatchWithoutHandlerStaysUnsupported(t *testing.T) {
	d := newTestDispatcher(t, allowAll(), nil)
	inv := invoke(t, "status", func(tbl *msgTable) { tbl.SetString(sidField, validTestSID) })
	reply := d.Handle(context.Background(), vpnmanagerObject(t), inv)
	if code := tableString(t, reply.Data, "code"); code != CodeUnsupported {
		t.Fatalf("code = %q", code)
	}
}

func TestValueConversion(t *testing.T) {
	tbl := &msgTable{}
	tbl.SetString("s", "text")
	tbl.SetBool("b", true)
	tbl.SetInt32("n", 7)
	nested := tbl.SetTable("t")
	nested.SetString("inner", "v")
	arr := tbl.SetArray("a")
	arr.AddString("x")

	parsed, err := parseMsgTable(tbl.marshal())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	args := argsToMap(parsed)
	if args["s"] != "text" || args["b"] != true || args["n"] != int64(7) {
		t.Fatalf("args = %+v", args)
	}
	inner, ok := args["t"].(map[string]any)
	if !ok || inner["inner"] != "v" {
		t.Fatalf("nested table = %+v", args["t"])
	}
	list, ok := args["a"].([]any)
	if !ok || len(list) != 1 || list[0] != "x" {
		t.Fatalf("array = %+v", args["a"])
	}
}
