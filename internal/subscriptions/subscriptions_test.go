package subscriptions

import (
	"context"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func TestStubImplementsContract(t *testing.T) {
	var s Subscriptions = NewStub()
	ctx := context.Background()

	sub, rep, err := s.Add(ctx, Source{URL: "https://example.invalid/sub"}, "test", false)
	if !vmerrors.Is(err, vmerrors.CodeUnsupported) {
		t.Fatalf("Add: expected VM_ERR_UNSUPPORTED, got %v", err)
	}
	if sub.ID != "" || rep.Accepted != 0 {
		t.Fatalf("Add returned data: %+v %+v", sub, rep)
	}

	if _, err := s.Update(ctx, "sub-1"); !vmerrors.Is(err, vmerrors.CodeUnsupported) {
		t.Fatalf("Update: expected VM_ERR_UNSUPPORTED, got %v", err)
	}
	if err := s.Remove(ctx, "sub-1"); !vmerrors.Is(err, vmerrors.CodeUnsupported) {
		t.Fatalf("Remove: expected VM_ERR_UNSUPPORTED, got %v", err)
	}
	if err := s.Reorder(ctx, []string{"sub-2", "sub-1"}); !vmerrors.Is(err, vmerrors.CodeUnsupported) {
		t.Fatalf("Reorder: expected VM_ERR_UNSUPPORTED, got %v", err)
	}
	if list, err := s.List(ctx); !vmerrors.Is(err, vmerrors.CodeUnsupported) || len(list) != 0 {
		t.Fatalf("List: expected VM_ERR_UNSUPPORTED and no data, got %v %+v", err, list)
	}
	if _, err := s.Report(ctx, "sub-1"); !vmerrors.Is(err, vmerrors.CodeUnsupported) {
		t.Fatalf("Report: expected VM_ERR_UNSUPPORTED, got %v", err)
	}
	if _, err := s.Servers(ctx, ""); !vmerrors.Is(err, vmerrors.CodeUnsupported) {
		t.Fatalf("Servers: expected VM_ERR_UNSUPPORTED, got %v", err)
	}
	if _, err := s.Server(ctx, "srv-1"); !vmerrors.Is(err, vmerrors.CodeUnsupported) {
		t.Fatalf("Server: expected VM_ERR_UNSUPPORTED, got %v", err)
	}
	if _, err := s.GetAutoUpdate(ctx); !vmerrors.Is(err, vmerrors.CodeUnsupported) {
		t.Fatalf("GetAutoUpdate: expected VM_ERR_UNSUPPORTED, got %v", err)
	}
	if err := s.SetAutoUpdate(ctx, true, 6); !vmerrors.Is(err, vmerrors.CodeUnsupported) {
		t.Fatalf("SetAutoUpdate: expected VM_ERR_UNSUPPORTED, got %v", err)
	}
}

func TestStubLifecycleIsNoop(t *testing.T) {
	stub := NewStub()
	if stub.Name() != "subscriptions" {
		t.Fatalf("component name = %q", stub.Name())
	}
	if err := stub.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := stub.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
}
