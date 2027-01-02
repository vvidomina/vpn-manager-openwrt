package api

import (
	"context"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/core"
	"github.com/vvidomina/vpn-manager-openwrt/internal/txn"
)

type task262OperationCore struct{ fakeCore }

func (c *task262OperationCore) Operation(string) (core.OperationStatus, error) {
	return core.OperationStatus{
		ID: "op-task262", Type: "vpnmanager.config.apply",
		Phase: "starting", State: core.OpRunning, Progress: 40,
	}, nil
}

func (c *task262OperationCore) ActiveOperation() string { return "op-task262" }

type task262Transactions struct{}

func (task262Transactions) Begin(context.Context, txn.Request) (txn.Operation, error) {
	return txn.Operation{}, nil
}
func (task262Transactions) Status(context.Context, string) (txn.Operation, error) {
	return txn.Operation{
		ID: "op-task262", State: txn.StateValidating, Phase: txn.PhaseValidate,
	}, nil
}
func (task262Transactions) Latest(context.Context) (txn.Operation, error) {
	return txn.Operation{}, nil
}
func (task262Transactions) Rollback(context.Context, string, string) error { return nil }
func (task262Transactions) Recover(context.Context) (txn.RecoveryReport, error) {
	return txn.RecoveryReport{}, nil
}
func (task262Transactions) ReconcileRuntime(context.Context) error { return nil }

// Task 262: the operation slot keeps its own lifecycle state while the
// transaction state is published only under "transaction". A running Apply in
// transaction state "validating" must remain "running" for UI polling.
func TestTask262OperationStatusKeepsOperationStateDuringValidation(t *testing.T) {
	svc := New(&task262OperationCore{})
	svc.SetTransactions(task262Transactions{})
	res, err := svc.Invoke(context.Background(), "vpnmanager.operation", "status", map[string]any{"op_id": "op-task262"})
	if err != nil {
		t.Fatalf("operation status: %v", err)
	}
	if res["state"] != core.OpRunning {
		t.Fatalf("operation state was overwritten: %+v", res)
	}
	if res["phase"] != "starting" {
		t.Fatalf("operation phase was overwritten: %+v", res)
	}
	tm, ok := res["transaction"].(map[string]any)
	if !ok {
		t.Fatalf("transaction status missing: %+v", res)
	}
	if tm["state"] != string(txn.StateValidating) {
		t.Fatalf("transaction state = %+v", tm["state"])
	}
}
