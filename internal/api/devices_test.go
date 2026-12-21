package api

import (
	"context"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/devices"
	"github.com/vvidomina/vpn-manager-openwrt/internal/requestctx"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

type fakeDevices struct {
	list       devices.ListResult
	item       devices.Item
	meta       devices.Meta
	lastMAC    string
	lastLabel  string
	lastMode   string
	deletedMAC string
	err        error
}

func (f *fakeDevices) List(context.Context) (devices.ListResult, error) {
	return f.list, f.err
}

func (f *fakeDevices) Rename(_ context.Context, mac, label string, meta devices.Meta) (devices.Item, error) {
	f.meta, f.lastMAC, f.lastLabel = meta, mac, label
	return f.item, f.err
}

func (f *fakeDevices) SetMode(_ context.Context, mac, mode string, meta devices.Meta) (devices.Item, error) {
	f.meta, f.lastMAC, f.lastMode = meta, mac, mode
	return f.item, f.err
}

func (f *fakeDevices) Delete(_ context.Context, mac string, meta devices.Meta) error {
	f.meta, f.deletedMAC = meta, mac
	return f.err
}

func TestDeviceAPIShapeValidationAndPermissions(t *testing.T) {
	ctx := context.Background()
	svc := New(nil)
	fd := &fakeDevices{
		list: devices.ListResult{
			Discovery: devices.Discovery{State: devices.DiscoveryDegraded, MaxDevices: 256, Sources: []devices.SourceStatus{{Name: "wifi", Status: devices.SourceUnavailable, Reason: "call_failed"}}},
			Items:     []devices.Item{{MAC: "aa:bb:cc:dd:ee:01", DisplayName: "aa:bb:cc:dd:ee:01", Mode: devices.ModeFollow, Presence: devices.PresenceUnknown, Section: "offline"}},
		},
		item: devices.Item{MAC: "aa:bb:cc:dd:ee:01", Label: "TV", DisplayName: "TV", Mode: devices.ModeFollow, Presence: devices.PresenceOnline, Section: "online"},
	}
	svc.SetDevices(fd)

	// Direct call without a session has no mutation permissions.
	res, err := svc.Invoke(ctx, "vpnmanager.devices", "list", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	perms := res["permissions"].(map[string]any)
	if perms["control"] != false || perms["admin"] != false {
		t.Fatalf("permissions without session: %+v", perms)
	}
	disc := res["discovery"].(map[string]any)
	if disc["state"] != "degraded" || disc["limit_error"] != nil || disc["limit_reached"] != false {
		t.Fatalf("discovery: %+v", disc)
	}
	item := res["items"].([]any)[0].(map[string]any)
	if _, ok := item["ip"]; !ok || item["ip"] != nil || item["hostname"] != nil {
		t.Fatalf("null optional fields expected: %+v", item)
	}
	if _, ok := res["items"].([]any)[0].(map[string]any)["temp_direct"]; ok {
		t.Fatal("temp_direct must not be exposed")
	}

	// Session-based permissions and verified actor.
	sctx := requestctx.WithSessionSID(ctx, "0123456789abcdef0123456789abcdef")
	svc.SetDeviceAccessChecker(func(_ context.Context, sid, method string) bool {
		if sid != "0123456789abcdef0123456789abcdef" {
			t.Fatalf("unexpected sid %q", sid)
		}
		return method == "rename" || method == "delete"
	})
	svc.SetDeviceAuditActor(func(context.Context, string) string { return "alice" })
	if _, err := svc.Invoke(sctx, "vpnmanager.devices", "list", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	res, _ = svc.Invoke(sctx, "vpnmanager.devices", "list", map[string]any{})
	perms = res["permissions"].(map[string]any)
	if perms["control"] != true || perms["admin"] != true {
		t.Fatalf("session permissions: %+v", perms)
	}

	// Rename validates types and carries the actor; no partial mutation on bad args.
	if _, err := svc.Invoke(ctx, "vpnmanager.devices", "rename", map[string]any{"mac": "aa:bb:cc:dd:ee:01"}); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("missing label: %v", err)
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.devices", "rename", map[string]any{"mac": 1, "label": "x"}); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("wrong mac type: %v", err)
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.devices", "rename", map[string]any{"mac": "aa:bb:cc:dd:ee:01", "label": "x", "extra": true}); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("unknown field accepted: %v", err)
	}
	if _, err := svc.Invoke(sctx, "vpnmanager.devices", "rename", map[string]any{"mac": "aa:bb:cc:dd:ee:01", "label": "TV"}); err != nil {
		t.Fatal(err)
	}
	if fd.meta.Actor != "alice" || fd.meta.Source != "luci" || fd.lastLabel != "TV" {
		t.Fatalf("meta/label: %+v %q", fd.meta, fd.lastLabel)
	}

	// Set mode and delete validation.
	if _, err := svc.Invoke(ctx, "vpnmanager.devices", "set_mode", map[string]any{"mac": "aa:bb:cc:dd:ee:01", "mode": "follow"}); err != nil {
		t.Fatal(err)
	}
	if fd.lastMode != "follow" {
		t.Fatalf("mode = %q", fd.lastMode)
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.devices", "delete", map[string]any{"mac": "aa:bb:cc:dd:ee:01"}); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("missing confirm: %v", err)
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.devices", "delete", map[string]any{"mac": "aa:bb:cc:dd:ee:01", "confirm": false}); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("false confirm: %v", err)
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.devices", "delete", map[string]any{"mac": "aa:bb:cc:dd:ee:01", "confirm": true}); err != nil {
		t.Fatal(err)
	}
	if fd.deletedMAC != "aa:bb:cc:dd:ee:01" {
		t.Fatal("delete did not reach manager")
	}

	// Removed methods are unsupported.
	for _, method := range []string{"enable_temp_direct", "cancel_temp_direct", "merge", "forget"} {
		if _, err := svc.Invoke(ctx, "vpnmanager.devices", method, map[string]any{}); !vmerrors.Is(err, vmerrors.CodeUnsupported) {
			t.Fatalf("%s accepted: %v", method, err)
		}
	}
}
