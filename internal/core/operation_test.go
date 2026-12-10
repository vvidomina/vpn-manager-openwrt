package core

import (
	"context"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func TestOperationLifecycle(t *testing.T) {
	c, _, _ := newTestCore(t, config.IntentDisabled)
	if _, _, err := c.SubmitOperation("subscriptions.update", ""); !vmerrors.Is(err, vmerrors.CodeInvalidState) {
		t.Fatalf("before Start: %v", err)
	}
	if err := c.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Stop(context.Background()) }()

	idle, err := c.Operation("")
	if err != nil || idle.State != "idle" {
		t.Fatalf("idle status: %+v %v", idle, err)
	}

	id, started, err := c.SubmitOperation("subscriptions.update", "token-1")
	if err != nil || !started {
		t.Fatalf("submit: %q %v %v", id, started, err)
	}
	st, err := c.Operation(id)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if st.State != OpRunning || st.Type != "subscriptions.update" || st.Progress != 0 {
		t.Fatalf("status = %+v", st)
	}
	if c.ActiveOperation() != id {
		t.Fatalf("active operation = %q", c.ActiveOperation())
	}

	// A repeat with the same client token returns the running operation.
	same, again, err := c.SubmitOperation("subscriptions.update", "token-1")
	if err != nil || same != id || again {
		t.Fatalf("idempotent repeat = %q %v %v", same, again, err)
	}
	// A different request is refused instead of starting a second operation.
	if _, _, err := c.SubmitOperation("subscriptions.update", "token-2"); !vmerrors.Is(err, vmerrors.CodeBusy) {
		t.Fatalf("parallel operation: %v", err)
	}

	if err := c.SetOperationProgress(id, "parse", 50); err != nil {
		t.Fatalf("progress: %v", err)
	}
	if err := c.SetOperationProgress("op-999", "parse", 10); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("unknown progress: %v", err)
	}
	st, _ = c.Operation(id)
	if st.Phase != "parse" || st.Progress != 50 {
		t.Fatalf("status = %+v", st)
	}

	cause := vmerrors.New(vmerrors.CodeValidation, "subscriptions.update", "no usable servers in the subscription")
	if err := c.FinishOperation(id, cause); err != nil {
		t.Fatalf("finish: %v", err)
	}
	st, err = c.Operation(id)
	if err != nil {
		t.Fatalf("status after finish: %v", err)
	}
	if st.State != OpFailed || !strings.Contains(st.Error, "no usable servers") {
		t.Fatalf("status = %+v", st)
	}
	if c.ActiveOperation() != "" {
		t.Fatal("the operation slot was not released")
	}
	if err := c.FinishOperation(id, nil); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("finishing twice: %v", err)
	}

	// A completed operation releases the slot for the next request.
	next, startedNext, err := c.SubmitOperation("subscriptions.update", "")
	if err != nil || !startedNext {
		t.Fatalf("second operation: %q %v %v", next, startedNext, err)
	}
	if next == id {
		t.Fatal("the operation identifier was reused")
	}
	if err := c.Complete(next); err != nil {
		t.Fatalf("complete: %v", err)
	}
	st, _ = c.Operation(next)
	if st.State != OpCompleted || st.Progress != 100 {
		t.Fatalf("status = %+v", st)
	}
	if c.ActiveOperation() != "" {
		t.Fatal("the operation slot was not released")
	}
}

func TestOperationUnknownID(t *testing.T) {
	c, _, _ := newTestCore(t, config.IntentDisabled)
	if err := c.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Stop(context.Background()) }()
	if _, err := c.Operation("op-404"); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("unknown operation: %v", err)
	}
}
