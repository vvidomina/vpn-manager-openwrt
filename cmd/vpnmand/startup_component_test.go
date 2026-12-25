package main

import (
	"context"
	"errors"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/policy"
)

type fakeXrayComp struct {
	startErr   error
	stopErr    error
	startCalls int
	stopCalls  int
	order      *[]string
}

func (f *fakeXrayComp) Start(ctx context.Context) error {
	f.startCalls++
	if f.order != nil {
		*f.order = append(*f.order, "xray.start")
	}
	return f.startErr
}

func (f *fakeXrayComp) Stop(ctx context.Context) error {
	f.stopCalls++
	if f.order != nil {
		*f.order = append(*f.order, "xray.stop")
	}
	return f.stopErr
}

type fakePolicyCoord struct {
	startErr    error
	applyErr    error
	removeErr   error
	startCalls  int
	applyCalls  int
	removeCalls int
	order       *[]string
}

func (f *fakePolicyCoord) Start(ctx context.Context) error {
	f.startCalls++
	if f.order != nil {
		*f.order = append(*f.order, "policy.fallback")
	}
	return f.startErr
}

func (f *fakePolicyCoord) Apply(ctx context.Context) (policy.Applied, error) {
	f.applyCalls++
	if f.order != nil {
		*f.order = append(*f.order, "policy.apply")
	}
	if f.applyErr != nil {
		return policy.Applied{}, f.applyErr
	}
	return policy.Applied{Generation: 1}, nil
}

func (f *fakePolicyCoord) Remove(ctx context.Context) error {
	f.removeCalls++
	if f.order != nil {
		*f.order = append(*f.order, "policy.remove")
	}
	return f.removeErr
}

func newVPNComp(x *fakeXrayComp, p *fakePolicyCoord, intent func() (bool, error)) *vpnComponent {
	if intent == nil {
		intent = func() (bool, error) { return true, nil }
	}
	return &vpnComponent{xrayComp: x, policyCoord: p, xrayIntent: intent}
}

func TestVPNComponentStartupSuccess(t *testing.T) {
	ctx := context.Background()
	order := &[]string{}
	x := &fakeXrayComp{order: order}
	p := &fakePolicyCoord{order: order}
	vc := newVPNComp(x, p, nil)
	if err := vc.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	want := []string{"policy.fallback", "xray.start", "policy.apply"}
	if len(*order) != len(want) {
		t.Fatalf("order = %v, want %v", *order, want)
	}
	for i := range want {
		if (*order)[i] != want[i] {
			t.Fatalf("order = %v, want %v", *order, want)
		}
	}
	if x.startCalls != 1 || p.applyCalls != 1 {
		t.Fatalf("calls xray=%d apply=%d", x.startCalls, p.applyCalls)
	}
	if vc.RetainOnFailure() {
		t.Fatal("RetainOnFailure must be false after Capture")
	}
}

func TestVPNComponentDisabledIntent(t *testing.T) {
	ctx := context.Background()
	order := &[]string{}
	x := &fakeXrayComp{order: order}
	p := &fakePolicyCoord{order: order}
	vc := newVPNComp(x, p, func() (bool, error) { return false, nil })
	if err := vc.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if len(*order) != 1 || (*order)[0] != "xray.start" {
		t.Fatalf("disabled intent should not apply policy: %v", *order)
	}
	if p.startCalls != 0 || p.applyCalls != 0 {
		t.Fatalf("policy called on disabled intent: fallback=%d apply=%d", p.startCalls, p.applyCalls)
	}
	if vc.RetainOnFailure() {
		t.Fatal("no retention on disabled intent")
	}
}

func TestVPNComponentDisabledIntentError(t *testing.T) {
	ctx := context.Background()
	x := &fakeXrayComp{startErr: errors.New("intent probe failed")}
	p := &fakePolicyCoord{}
	vc := newVPNComp(x, p, func() (bool, error) { return false, nil })
	if err := vc.Start(ctx); err == nil {
		t.Fatal("expected error")
	}
}

func TestVPNComponentFallbackFailure(t *testing.T) {
	ctx := context.Background()
	order := &[]string{}
	x := &fakeXrayComp{order: order}
	p := &fakePolicyCoord{startErr: errors.New("fallback boom"), order: order}
	vc := newVPNComp(x, p, nil)
	err := vc.Start(ctx)
	if err == nil {
		t.Fatal("expected error")
	}
	if x.startCalls != 0 {
		t.Fatal("xray started after fallback failure")
	}
	if p.applyCalls != 0 {
		t.Fatal("capture applied after fallback failure")
	}
	if vc.RetainOnFailure() {
		t.Fatal("no retention when fallback not applied")
	}
}

func TestVPNComponentXrayStartFailureRetainsFallback(t *testing.T) {
	ctx := context.Background()
	order := &[]string{}
	x := &fakeXrayComp{startErr: errors.New("xray missing"), order: order}
	p := &fakePolicyCoord{order: order}
	vc := newVPNComp(x, p, nil)
	err := vc.Start(ctx)
	if err == nil {
		t.Fatal("expected error")
	}
	if p.applyCalls != 0 {
		t.Fatal("capture applied after xray start failure")
	}
	if !vc.RetainOnFailure() {
		t.Fatal("fallback must be retained after xray start failure")
	}
	want := []string{"policy.fallback", "xray.start"}
	if len(*order) != len(want) {
		t.Fatalf("order = %v, want %v", *order, want)
	}
	for i := range want {
		if (*order)[i] != want[i] {
			t.Fatalf("order = %v, want %v", *order, want)
		}
	}
}

func TestVPNComponentCaptureFailureStopsXrayAndRetainsFallback(t *testing.T) {
	ctx := context.Background()
	order := &[]string{}
	x := &fakeXrayComp{order: order}
	p := &fakePolicyCoord{applyErr: errors.New("readiness boom"), order: order}
	vc := newVPNComp(x, p, nil)
	err := vc.Start(ctx)
	if err == nil {
		t.Fatal("expected error")
	}
	if x.stopCalls != 1 {
		t.Fatalf("xray stop calls = %d, want 1", x.stopCalls)
	}
	if !vc.RetainOnFailure() {
		t.Fatal("fallback must be retained after capture failure")
	}
	want := []string{"policy.fallback", "xray.start", "policy.apply", "xray.stop"}
	if len(*order) != len(want) {
		t.Fatalf("order = %v, want %v", *order, want)
	}
	for i := range want {
		if (*order)[i] != want[i] {
			t.Fatalf("order = %v, want %v", *order, want)
		}
	}
}

func TestVPNComponentCaptureFailureXrayStopErrorJoined(t *testing.T) {
	ctx := context.Background()
	x := &fakeXrayComp{stopErr: errors.New("stop boom")}
	p := &fakePolicyCoord{applyErr: errors.New("readiness boom")}
	vc := newVPNComp(x, p, nil)
	err := vc.Start(ctx)
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.Is(err, p.applyErr) {
		t.Fatalf("expected joined error to contain original error")
	}
	// Ensure both errors present in message.
	if !containsErr(err, "readiness boom") || !containsErr(err, "stop boom") {
		t.Fatalf("joined error missing details: %v", err)
	}
}

func TestVPNComponentNormalShutdown(t *testing.T) {
	ctx := context.Background()
	order := &[]string{}
	x := &fakeXrayComp{order: order}
	p := &fakePolicyCoord{order: order}
	vc := newVPNComp(x, p, nil)
	if err := vc.Start(ctx); err != nil {
		t.Fatal(err)
	}
	order = &[]string{}
	x.order = order
	p.order = order
	if err := vc.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	want := []string{"policy.remove", "xray.stop"}
	if len(*order) != len(want) {
		t.Fatalf("order = %v, want %v", *order, want)
	}
	for i := range want {
		if (*order)[i] != want[i] {
			t.Fatalf("order = %v, want %v", *order, want)
		}
	}
}

func TestVPNComponentShutdownAfterRetainedFallback(t *testing.T) {
	ctx := context.Background()
	order := &[]string{}
	x := &fakeXrayComp{order: order}
	p := &fakePolicyCoord{applyErr: errors.New("readiness boom"), order: order}
	vc := newVPNComp(x, p, nil)
	if err := vc.Start(ctx); err == nil {
		t.Fatal("expected startup error")
	}
	// Now shutdown should remove policy and stop xray (already stopped but call again).
	if err := vc.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if p.removeCalls != 1 {
		t.Fatalf("policy remove calls = %d, want 1", p.removeCalls)
	}
}

func TestVPNComponentRepeatedStartupShutdown(t *testing.T) {
	ctx := context.Background()
	x := &fakeXrayComp{}
	p := &fakePolicyCoord{}
	vc := newVPNComp(x, p, nil)
	for i := 0; i < 2; i++ {
		if err := vc.Start(ctx); err != nil {
			t.Fatalf("Start %d: %v", i, err)
		}
		if err := vc.Stop(ctx); err != nil {
			t.Fatalf("Stop %d: %v", i, err)
		}
	}
	if x.startCalls != 2 {
		t.Fatalf("xray start calls = %d, want 2", x.startCalls)
	}
}

func TestVPNComponentPolicyCleanupFailureDuringShutdown(t *testing.T) {
	ctx := context.Background()
	x := &fakeXrayComp{}
	p := &fakePolicyCoord{removeErr: errors.New("remove boom")}
	vc := newVPNComp(x, p, nil)
	if err := vc.Start(ctx); err != nil {
		t.Fatal(err)
	}
	err := vc.Stop(ctx)
	if err == nil || !containsErr(err, "remove boom") {
		t.Fatalf("expected remove error, got %v", err)
	}
}

func TestVPNComponentStopBothErrorsJoined(t *testing.T) {
	ctx := context.Background()
	x := &fakeXrayComp{stopErr: errors.New("xray stop boom")}
	p := &fakePolicyCoord{removeErr: errors.New("remove boom")}
	vc := newVPNComp(x, p, nil)
	if err := vc.Start(ctx); err != nil {
		t.Fatal(err)
	}
	err := vc.Stop(ctx)
	if err == nil {
		t.Fatal("expected error")
	}
	if !containsErr(err, "remove boom") || !containsErr(err, "xray stop boom") {
		t.Fatalf("joined error missing details: %v", err)
	}
}

func containsErr(err error, sub string) bool {
	return err != nil && (func() bool {
		s := err.Error()
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

func TestVPNComponentPartialCleanupPolicySuccessXrayFailureRetry(t *testing.T) {
	ctx := context.Background()
	x := &fakeXrayComp{stopErr: errors.New("xray stop boom")}
	p := &fakePolicyCoord{}
	vc := newVPNComp(x, p, nil)
	if err := vc.Start(ctx); err != nil {
		t.Fatal(err)
	}
	err := vc.Stop(ctx)
	if err == nil || !containsErr(err, "xray stop boom") {
		t.Fatalf("expected xray stop error, got %v", err)
	}
	if p.removeCalls != 1 {
		t.Fatalf("policy remove calls = %d, want 1", p.removeCalls)
	}
	if x.stopCalls != 1 {
		t.Fatalf("xray stop calls = %d, want 1", x.stopCalls)
	}

	x.stopErr = nil
	if err := vc.Stop(ctx); err != nil {
		t.Fatalf("retry must succeed: %v", err)
	}
	if p.removeCalls != 1 {
		t.Fatalf("policy removed again: %d", p.removeCalls)
	}
	if x.stopCalls != 2 {
		t.Fatalf("xray stop not retried: %d", x.stopCalls)
	}

	removeCalls := p.removeCalls
	stopCalls := x.stopCalls
	if err := vc.Stop(ctx); err != nil {
		t.Fatalf("repeated stop: %v", err)
	}
	if p.removeCalls != removeCalls || x.stopCalls != stopCalls {
		t.Fatalf("repeated stop had side effects: remove=%d/%d stop=%d/%d",
			p.removeCalls, removeCalls, x.stopCalls, stopCalls)
	}
}

func TestVPNComponentPartialCleanupPolicyFailureXraySuccessRetry(t *testing.T) {
	ctx := context.Background()
	x := &fakeXrayComp{}
	p := &fakePolicyCoord{removeErr: errors.New("remove boom")}
	vc := newVPNComp(x, p, nil)
	if err := vc.Start(ctx); err != nil {
		t.Fatal(err)
	}
	err := vc.Stop(ctx)
	if err == nil || !containsErr(err, "remove boom") {
		t.Fatalf("expected policy remove error, got %v", err)
	}
	if x.stopCalls != 1 {
		t.Fatalf("xray stop calls = %d, want 1", x.stopCalls)
	}

	p.removeErr = nil
	if err := vc.Stop(ctx); err != nil {
		t.Fatalf("retry must succeed: %v", err)
	}
	if p.removeCalls != 2 {
		t.Fatalf("policy remove not retried: %d", p.removeCalls)
	}
	if x.stopCalls != 1 {
		t.Fatalf("xray stopped again: %d", x.stopCalls)
	}

	removeCalls := p.removeCalls
	stopCalls := x.stopCalls
	if err := vc.Stop(ctx); err != nil {
		t.Fatalf("repeated stop: %v", err)
	}
	if p.removeCalls != removeCalls || x.stopCalls != stopCalls {
		t.Fatalf("repeated stop had side effects")
	}
}

func TestVPNComponentPartialCleanupBothFailRetry(t *testing.T) {
	ctx := context.Background()
	removeErr := errors.New("remove boom")
	stopErr := errors.New("xray stop boom")
	x := &fakeXrayComp{stopErr: stopErr}
	p := &fakePolicyCoord{removeErr: removeErr}
	vc := newVPNComp(x, p, nil)
	if err := vc.Start(ctx); err != nil {
		t.Fatal(err)
	}
	err := vc.Stop(ctx)
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.Is(err, removeErr) {
		t.Fatalf("expected joined error to contain policy error: %v", err)
	}
	if !errors.Is(err, stopErr) {
		t.Fatalf("expected joined error to contain xray error: %v", err)
	}

	p.removeErr = nil
	x.stopErr = nil
	if err := vc.Stop(ctx); err != nil {
		t.Fatalf("retry must succeed: %v", err)
	}
	if p.removeCalls < 2 || x.stopCalls < 2 {
		t.Fatalf("cleanup not retried: remove=%d stop=%d", p.removeCalls, x.stopCalls)
	}

	removeCalls := p.removeCalls
	stopCalls := x.stopCalls
	if err := vc.Stop(ctx); err != nil {
		t.Fatalf("repeated stop: %v", err)
	}
	if p.removeCalls != removeCalls || x.stopCalls != stopCalls {
		t.Fatalf("repeated stop had side effects")
	}
}

func TestVPNComponentPartialCleanupRepeatedSuccessIdempotent(t *testing.T) {
	ctx := context.Background()
	x := &fakeXrayComp{}
	p := &fakePolicyCoord{}
	vc := newVPNComp(x, p, nil)
	if err := vc.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := vc.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	removeCalls := p.removeCalls
	stopCalls := x.stopCalls
	if err := vc.Stop(ctx); err != nil {
		t.Fatalf("repeated stop: %v", err)
	}
	if p.removeCalls != removeCalls || x.stopCalls != stopCalls {
		t.Fatalf("repeated stop had side effects: remove=%d/%d stop=%d/%d",
			p.removeCalls, removeCalls, x.stopCalls, stopCalls)
	}
}
