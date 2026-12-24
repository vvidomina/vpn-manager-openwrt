package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/api"
	"github.com/vvidomina/vpn-manager-openwrt/internal/policy"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

type fakeEngineRuntime struct {
	api.Runtime
	enableErr    error
	disableErr   error
	enableCalls  int
	disableCalls int
	order        *[]string
}

func (f *fakeEngineRuntime) Enable(_ context.Context, _, _ string) (xray.Status, error) {
	f.enableCalls++
	if f.order != nil {
		*f.order = append(*f.order, "engine.enable")
	}
	if f.enableErr != nil {
		return xray.Status{}, f.enableErr
	}
	return xray.Status{Running: true}, nil
}

func (f *fakeEngineRuntime) Disable(_ context.Context) error {
	f.disableCalls++
	if f.order != nil {
		*f.order = append(*f.order, "engine.disable")
	}
	return f.disableErr
}

type fakePolicyLifecycle struct {
	applyErr    error
	removeErr   error
	applyCalls  int
	removeCalls int
	order       *[]string
}

func (f *fakePolicyLifecycle) Apply(context.Context) (policy.Applied, error) {
	f.applyCalls++
	if f.order != nil {
		*f.order = append(*f.order, "policy.apply")
	}
	if f.applyErr != nil {
		return policy.Applied{}, f.applyErr
	}
	return policy.Applied{Generation: 1}, nil
}

func (f *fakePolicyLifecycle) Remove(context.Context) error {
	f.removeCalls++
	if f.order != nil {
		*f.order = append(*f.order, "policy.remove")
	}
	return f.removeErr
}

func TestPolicyRuntimeEnableRequiresSuccessfulPolicyApply(t *testing.T) {
	ctx := context.Background()
	var order []string
	eng := &fakeEngineRuntime{order: &order}
	pol := &fakePolicyLifecycle{order: &order}
	r := &policyRuntime{Runtime: eng, coord: pol}
	st, err := r.Enable(ctx, "srv", "prof")
	if err != nil || !st.Running {
		t.Fatalf("Enable = %+v %v", st, err)
	}
	if strings.Join(order, ",") != "engine.enable,policy.apply" {
		t.Fatalf("order = %v", order)
	}

	order = nil
	applyErr := errors.New("listener readiness unknown")
	eng = &fakeEngineRuntime{order: &order}
	pol = &fakePolicyLifecycle{applyErr: applyErr, order: &order}
	r = &policyRuntime{Runtime: eng, coord: pol}
	if _, err := r.Enable(ctx, "srv", "prof"); !errors.Is(err, applyErr) {
		t.Fatalf("Enable error = %v, want policy failure", err)
	}
	if strings.Join(order, ",") != "engine.enable,policy.apply,engine.disable" {
		t.Fatalf("failed activation must stop Xray; order = %v", order)
	}

	order = nil
	eng = &fakeEngineRuntime{order: &order, enableErr: errors.New("xray start failed")}
	pol = &fakePolicyLifecycle{order: &order}
	r = &policyRuntime{Runtime: eng, coord: pol}
	if _, err := r.Enable(ctx, "srv", "prof"); err == nil {
		t.Fatal("Enable succeeded when Xray start failed")
	}
	if pol.applyCalls != 0 || eng.disableCalls != 0 {
		t.Fatalf("policy applied or Xray disabled after failed start: apply=%d disable=%d", pol.applyCalls, eng.disableCalls)
	}

	eng = &fakeEngineRuntime{}
	r = &policyRuntime{Runtime: eng, coord: nil}
	if _, err := r.Enable(ctx, "srv", "prof"); err == nil {
		t.Fatal("Enable succeeded without policy coordinator")
	}
	if eng.disableCalls != 1 {
		t.Fatalf("Xray was not stopped after missing policy coordinator: %d", eng.disableCalls)
	}
}

func TestPolicyRuntimeDisableRemovesInterceptionBeforeStoppingListener(t *testing.T) {
	ctx := context.Background()
	var order []string
	eng := &fakeEngineRuntime{order: &order}
	pol := &fakePolicyLifecycle{order: &order}
	r := &policyRuntime{Runtime: eng, coord: pol}
	if err := r.Disable(ctx); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if strings.Join(order, ",") != "policy.remove,engine.disable" {
		t.Fatalf("disable order = %v, want policy.remove before engine.disable", order)
	}

	order = nil
	removeErr := errors.New("owned table removal failed")
	eng = &fakeEngineRuntime{order: &order}
	pol = &fakePolicyLifecycle{removeErr: removeErr, order: &order}
	r = &policyRuntime{Runtime: eng, coord: pol}
	if err := r.Disable(ctx); !errors.Is(err, removeErr) {
		t.Fatalf("Disable error = %v", err)
	}
	if eng.disableCalls != 0 {
		t.Fatal("listener was stopped after failed interception removal")
	}
}
