package api

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/core"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
	"github.com/vvidomina/vpn-manager-openwrt/internal/subscriptions"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// blockingFeatures holds an update open until the test releases it, so the
// operation lifecycle is observed without a race.
type blockingFeatures struct {
	*fakeFeatures
	started chan struct{}
	release chan struct{}
	err     error
}

func (b *blockingFeatures) UpdateSubscription(context.Context, string) (subscriptions.Report, error) {
	close(b.started)
	<-b.release
	return b.report, b.err
}

func newRealCore(t *testing.T) *core.Core {
	t.Helper()
	c := core.New(config.Default(), logging.New(io.Discard, logging.LevelError), state.NewStore())
	if err := c.Start(context.Background()); err != nil {
		t.Fatalf("core start: %v", err)
	}
	t.Cleanup(func() { _ = c.Stop(context.Background()) })
	return c
}

func waitForState(t *testing.T, svc *Service, opID, want string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		res, err := svc.Invoke(context.Background(), "vpnmanager.operation", "status", map[string]any{"op_id": opID})
		if err != nil {
			t.Fatalf("operation.status: %v", err)
		}
		if res["state"] == want {
			return res
		}
		if time.Now().After(deadline) {
			t.Fatalf("operation did not reach %q: %+v", want, res)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestUpdateRunsAsLongOperation(t *testing.T) {
	f := &blockingFeatures{
		fakeFeatures: &fakeFeatures{report: subscriptions.Report{Accepted: 2}},
		started:      make(chan struct{}),
		release:      make(chan struct{}),
	}
	c := newRealCore(t)
	svc := New(c)
	svc.SetFeatures(f)
	svc.SetBaseContext(context.Background())

	res, err := svc.Invoke(context.Background(), "vpnmanager.subscriptions", "update", map[string]any{"id": "sub_1"})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	opID, _ := res["op_id"].(string)
	if opID == "" {
		t.Fatalf("update returned no op_id: %+v", res)
	}
	if _, hasReport := res["accepted"]; hasReport {
		t.Fatalf("a long operation must not return the report: %+v", res)
	}
	<-f.started

	running := waitForState(t, svc, opID, core.OpRunning)
	if running["type"] != "subscriptions.update" {
		t.Fatalf("status = %+v", running)
	}

	// Duplicate protection while the operation runs: a second request with a
	// different token is refused instead of starting parallel work.
	if _, err := svc.Invoke(context.Background(), "vpnmanager.subscriptions", "update", map[string]any{"id": "sub_1"}); !vmerrors.Is(err, vmerrors.CodeBusy) {
		t.Fatalf("parallel update: %v", err)
	}
	if _, err := svc.Invoke(context.Background(), "vpnmanager.subscriptions", "update", map[string]any{"id": "sub_1", "client_token": "call-1"}); !vmerrors.Is(err, vmerrors.CodeBusy) {
		t.Fatalf("parallel update with another token: %v", err)
	}

	close(f.release)
	done := waitForState(t, svc, opID, core.OpCompleted)
	if done["progress"] != int64(100) {
		t.Fatalf("completed status = %+v", done)
	}
	if c.ActiveOperation() != "" {
		t.Fatal("the operation slot stayed active after completion")
	}
}

func TestUpdateOperationReportsFailure(t *testing.T) {
	f := &blockingFeatures{
		fakeFeatures: &fakeFeatures{},
		started:      make(chan struct{}),
		release:      make(chan struct{}),
		err:          vmerrors.New(vmerrors.CodeValidation, "subscriptions.fetch", "download failed"),
	}
	c := newRealCore(t)
	svc := New(c)
	svc.SetFeatures(f)
	svc.SetBaseContext(context.Background())

	res, err := svc.Invoke(context.Background(), "vpnmanager.subscriptions", "update", map[string]any{"id": "sub_1"})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	opID := res["op_id"].(string)
	<-f.started
	close(f.release)
	failed := waitForState(t, svc, opID, core.OpFailed)
	if msg, _ := failed["error"].(string); msg != "VM_ERR_VALIDATION: subscriptions.fetch: download failed" {
		t.Fatalf("failure status = %+v", failed)
	}
	if c.ActiveOperation() != "" {
		t.Fatal("the operation slot stayed active after a failure")
	}
}

func TestUpdateClientTokenIsIdempotent(t *testing.T) {
	f := &blockingFeatures{
		fakeFeatures: &fakeFeatures{},
		started:      make(chan struct{}),
		release:      make(chan struct{}),
	}
	c := newRealCore(t)
	svc := New(c)
	svc.SetFeatures(f)
	svc.SetBaseContext(context.Background())

	res, err := svc.Invoke(context.Background(), "vpnmanager.subscriptions", "update", map[string]any{"id": "sub_1", "client_token": "same"})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	<-f.started
	repeat, err := svc.Invoke(context.Background(), "vpnmanager.subscriptions", "update", map[string]any{"id": "sub_1", "client_token": "same"})
	if err != nil {
		t.Fatalf("idempotent repeat: %v", err)
	}
	if repeat["op_id"] != res["op_id"] {
		t.Fatalf("repeat created a second operation: %v -> %v", res, repeat)
	}
	close(f.release)
	waitForState(t, svc, res["op_id"].(string), core.OpCompleted)
}

func TestOperationStatusWithoutOperation(t *testing.T) {
	c := newRealCore(t)
	svc := New(c)
	res, err := svc.Invoke(context.Background(), "vpnmanager.operation", "status", nil)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if res["state"] != "idle" {
		t.Fatalf("status = %+v", res)
	}
	if _, err := svc.Invoke(context.Background(), "vpnmanager.operation", "status", map[string]any{"op_id": "op-404"}); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("unknown operation: %v", err)
	}
}
