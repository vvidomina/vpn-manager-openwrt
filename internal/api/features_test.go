package api

import (
	"context"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/subscriptions"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

type fakeFeatures struct {
	subs       []subscriptions.Subscription
	servers    []subscriptions.Server
	report     subscriptions.Report
	policy     subscriptions.AutoUpdate
	lastAdd    subscriptions.Source
	lastName   string
	lastRemove string
	lastIDs    []string
	lastEnable bool
	lastInterv int
}

func (f *fakeFeatures) ListSubscriptions(context.Context) ([]subscriptions.Subscription, error) {
	return f.subs, nil
}

func (f *fakeFeatures) AddSubscription(_ context.Context, src subscriptions.Source, name string, restricted bool) (subscriptions.Subscription, subscriptions.Report, error) {
	f.lastAdd = src
	f.lastName = name
	return subscriptions.Subscription{ID: "sub_1", Name: name, Servers: 2, State: subscriptions.StateOK}, f.report, nil
}

func (f *fakeFeatures) UpdateSubscription(context.Context, string) (subscriptions.Report, error) {
	return f.report, nil
}

func (f *fakeFeatures) RemoveSubscription(_ context.Context, id string) error {
	f.lastRemove = id
	return nil
}

func (f *fakeFeatures) ReorderSubscriptions(_ context.Context, ids []string) error {
	f.lastIDs = ids
	return nil
}

func (f *fakeFeatures) SubscriptionReport(context.Context, string) (subscriptions.Report, error) {
	return f.report, nil
}

func (f *fakeFeatures) Servers(context.Context, string) ([]subscriptions.Server, error) {
	return f.servers, nil
}

func (f *fakeFeatures) Server(_ context.Context, id string) (subscriptions.Server, error) {
	for _, s := range f.servers {
		if s.ID == id {
			return s, nil
		}
	}
	return subscriptions.Server{}, vmerrors.New(vmerrors.CodeNotFound, "servers.get", "unknown server")
}

func (f *fakeFeatures) GetAutoUpdate(context.Context) (subscriptions.AutoUpdate, error) {
	return f.policy, nil
}

func (f *fakeFeatures) SetAutoUpdate(_ context.Context, enabled bool, intervalHours int) error {
	f.lastEnable = enabled
	f.lastInterv = intervalHours
	return nil
}

func (f *fakeFeatures) PreviewSubscription(_ context.Context, _ string, src subscriptions.Source, name string, restricted bool) (subscriptions.Preview, error) {
	f.lastAdd = src
	f.lastName = name
	return subscriptions.Preview{ID: "prv_1", Accepted: 1}, nil
}

func (f *fakeFeatures) ConfirmSubscription(_ context.Context, _ string, previewID string, _ bool) (subscriptions.Subscription, subscriptions.Report, error) {
	return subscriptions.Subscription{ID: "sub_1", Name: "preview", Servers: 1, State: subscriptions.StateOK}, f.report, nil
}

func (f *fakeFeatures) CancelSubscriptionPreview(context.Context, string, string) error {
	return nil
}

func TestSubscriptionsPreviewConfirmAndCancel(t *testing.T) {
	f := &fakeFeatures{report: subscriptions.Report{Accepted: 1}}
	svc := newFeatureService(f)
	res, err := svc.Invoke(context.Background(), "vpnmanager.subscriptions", "preview", map[string]any{
		"json": "{\"outbounds\":[]}", "name": "Manual", "ubus_rpc_session": "sid-1",
	})
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if res["preview_id"] != "prv_1" {
		t.Fatalf("preview response = %+v", res)
	}
	if f.lastAdd.JSON != "{\"outbounds\":[]}" || f.lastName != "Manual" {
		t.Fatalf("preview did not receive the source: %+v %q", f.lastAdd, f.lastName)
	}
	if _, err := svc.Invoke(context.Background(), "vpnmanager.subscriptions", "confirm", map[string]any{
		"preview_id": "prv_1", "ubus_rpc_session": "sid-1",
	}); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if _, err := svc.Invoke(context.Background(), "vpnmanager.subscriptions", "cancel_preview", map[string]any{
		"preview_id": "prv_1", "ubus_rpc_session": "sid-1",
	}); err != nil {
		t.Fatalf("cancel_preview: %v", err)
	}
}

func newFeatureService(f *fakeFeatures) *Service {
	svc := New(nil)
	svc.SetFeatures(f)
	return svc
}

func TestSubscriptionsAddAndList(t *testing.T) {
	f := &fakeFeatures{
		subs: []subscriptions.Subscription{{ID: "sub_1", Name: "Main", State: subscriptions.StateOK, Servers: 2}},
		report: subscriptions.Report{Accepted: 2, Rejected: 1, Reasons: []string{"unsupported scheme: ss"},
			Entries: []subscriptions.RejectedEntry{{Index: 3, Reason: "unsupported scheme: ss"}}},
	}
	svc := newFeatureService(f)

	res, err := svc.Invoke(context.Background(), "vpnmanager.subscriptions", "add", map[string]any{
		"url":  "https://example.com/sub",
		"name": "Main",
	})
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if res["id"] != "sub_1" {
		t.Fatalf("id = %v", res["id"])
	}
	if f.lastAdd.URL != "https://example.com/sub" || f.lastName != "Main" {
		t.Fatalf("add args = %+v %q", f.lastAdd, f.lastName)
	}
	report, ok := res["report"].(map[string]any)
	if !ok || report["accepted"] != int64(2) {
		t.Fatalf("report = %+v", res["report"])
	}
	rejected, ok := report["rejected"].([]any)
	if !ok || len(rejected) != 1 {
		t.Fatalf("rejected = %+v", report["rejected"])
	}

	list, err := svc.Invoke(context.Background(), "vpnmanager.subscriptions", "list", nil)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	items, ok := list["items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("items = %+v", list["items"])
	}
}

func TestSubscriptionsRemoveRequiresConfirm(t *testing.T) {
	f := &fakeFeatures{}
	svc := newFeatureService(f)
	if _, err := svc.Invoke(context.Background(), "vpnmanager.subscriptions", "remove", map[string]any{"id": "sub_1"}); err == nil {
		t.Fatalf("remove without confirm must fail")
	}
	if _, err := svc.Invoke(context.Background(), "vpnmanager.subscriptions", "remove", map[string]any{"id": "sub_1", "confirm": true}); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if f.lastRemove != "sub_1" {
		t.Fatalf("removed = %q", f.lastRemove)
	}
}

func TestSubscriptionsReorder(t *testing.T) {
	f := &fakeFeatures{}
	svc := newFeatureService(f)
	if _, err := svc.Invoke(context.Background(), "vpnmanager.subscriptions", "reorder", map[string]any{
		"ids": []any{"sub_2", "sub_1"},
	}); err != nil {
		t.Fatalf("reorder: %v", err)
	}
	if len(f.lastIDs) != 2 || f.lastIDs[0] != "sub_2" {
		t.Fatalf("ids = %+v", f.lastIDs)
	}
	if _, err := svc.Invoke(context.Background(), "vpnmanager.subscriptions", "reorder", map[string]any{"ids": "x"}); err == nil {
		t.Fatalf("a non-array ids value must fail")
	}
}

func TestSubscriptionsUpdateWithoutCore(t *testing.T) {
	f := &fakeFeatures{report: subscriptions.Report{Accepted: 3, Rejected: 0}}
	svc := newFeatureService(f)
	// A long operation needs the core operation slot; without a core the call
	// must fail instead of pretending to start work.
	if _, err := svc.Invoke(context.Background(), "vpnmanager.subscriptions", "update", map[string]any{"id": "sub_1"}); !vmerrors.Is(err, vmerrors.CodeInvalidState) {
		t.Fatalf("update without a core: %v", err)
	}
	if _, err := svc.Invoke(context.Background(), "vpnmanager.subscriptions", "update", map[string]any{}); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("update without an id: %v", err)
	}
}

func TestServersListPaginationAndGet(t *testing.T) {
	f := &fakeFeatures{servers: []subscriptions.Server{
		{ID: "srv_1", SubscriptionID: "sub_1", Protocol: "vless", Host: "a.example", Port: 443, Transport: "tcp", Security: "tls", UUID: "secret", Name: "A", Enabled: true},
		{ID: "srv_2", SubscriptionID: "sub_1", Protocol: "trojan", Host: "b.example", Port: 443, Transport: "tcp", Security: "tls", Password: "secret", Name: "B", Enabled: true},
	}}
	svc := newFeatureService(f)

	res, err := svc.Invoke(context.Background(), "vpnmanager.servers", "list", map[string]any{"offset": int64(1), "limit": int64(1)})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if res["total"] != int64(2) {
		t.Fatalf("total = %v", res["total"])
	}
	items, _ := res["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items = %+v", items)
	}
	item := items[0].(map[string]any)
	if item["id"] != "srv_2" {
		t.Fatalf("item = %+v", item)
	}
	if _, leaked := item["uuid"]; leaked {
		t.Fatalf("the server view leaked a credential")
	}

	one, err := svc.Invoke(context.Background(), "vpnmanager.servers", "get", map[string]any{"id": "srv_1"})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	server, _ := one["server"].(map[string]any)
	if server["has_credentials"] != true {
		t.Fatalf("server = %+v", server)
	}
	if _, err := svc.Invoke(context.Background(), "vpnmanager.servers", "get", map[string]any{"id": "missing"}); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("missing server: %v", err)
	}
}

func TestAutoUpdateDefaultsAndValidation(t *testing.T) {
	f := &fakeFeatures{policy: subscriptions.AutoUpdate{Enabled: false, IntervalHours: 24, NextRun: time.Unix(1_800_000_000, 0)}}
	svc := newFeatureService(f)

	res, err := svc.Invoke(context.Background(), "vpnmanager.subscriptions", "get_autoupdate", nil)
	if err != nil {
		t.Fatalf("get_autoupdate: %v", err)
	}
	if res["enabled"] != false || res["interval_hours"] != int64(24) {
		t.Fatalf("res = %+v", res)
	}

	if _, err := svc.Invoke(context.Background(), "vpnmanager.subscriptions", "set_autoupdate", map[string]any{"enabled": true}); err != nil {
		t.Fatalf("set_autoupdate: %v", err)
	}
	if !f.lastEnable || f.lastInterv != 24 {
		t.Fatalf("policy = %v %d", f.lastEnable, f.lastInterv)
	}
}

func TestUnsupportedMethodsAreReported(t *testing.T) {
	svc := newFeatureService(&fakeFeatures{})
	for _, tc := range []struct{ object, method string }{
		{"vpnmanager.profiles", "list"},
		{"vpnmanager.subscriptions", "unknown"},
		{"vpnmanager.servers", "set_strategy"},
	} {
		if _, err := svc.Invoke(context.Background(), tc.object, tc.method, nil); !vmerrors.Is(err, vmerrors.CodeUnsupported) {
			t.Fatalf("%s.%s: %v", tc.object, tc.method, err)
		}
	}
}

func TestStatusWithoutCore(t *testing.T) {
	svc := newFeatureService(&fakeFeatures{})
	if _, err := svc.Invoke(context.Background(), "vpnmanager", "status", nil); err == nil {
		t.Fatalf("status without a core must not report success")
	}
}
