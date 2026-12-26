package policy

import (
	"context"
	"errors"
	"testing"
)

func TestC01CoordinatorStatusTracksDesiredAndAppliedPolicy(t *testing.T) {
	ctx := context.Background()
	b, r, _, l := newTestBackend(t)
	l.ready = true
	macs := []string{"aa:bb:cc:dd:ee:01"}
	udp := []PortRange{{From: 443, To: 443}}
	var resolveErr error
	coord := NewCoordinator(CoordinatorOptions{
		Backend:  b,
		Listener: l,
		AlwaysDirect: func(context.Context) ([]string, error) {
			if resolveErr != nil {
				return nil, resolveErr
			}
			return append([]string(nil), macs...), nil
		},
		UDPAllowlist: func(context.Context) ([]PortRange, error) {
			if resolveErr != nil {
				return nil, resolveErr
			}
			return append([]PortRange(nil), udp...), nil
		},
		TProxyPort:   18081,
		WaitTimeout:  100 * 1000 * 1000,
		WaitInterval: 1000 * 1000,
	})
	if _, err := coord.Apply(ctx); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	st, err := coord.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !st.Synchronized || st.SyncState != SyncSynchronized || st.Mismatch || st.RecoveryRequired {
		t.Fatalf("synchronized status = %+v", st)
	}
	if st.DesiredPolicy == nil || st.AppliedPolicy == nil || !st.DesiredPolicy.Equal(*st.AppliedPolicy) {
		t.Fatalf("desired/applied policy = %+v / %+v", st.DesiredPolicy, st.AppliedPolicy)
	}
	if st.DesiredAppliedMismatch || st.BackendMismatch {
		t.Fatalf("unexpected mismatch flags: %+v", st)
	}
	if len(st.DesiredPolicy.AlwaysDirect) != 1 || st.DesiredPolicy.AlwaysDirect[0] != "aa:bb:cc:dd:ee:01" ||
		len(st.DesiredPolicy.UDPAllowlist) != 1 || st.DesiredPolicy.UDPAllowlist[0] != (PortRange{From: 443, To: 443}) {
		t.Fatalf("desired policy values = %+v", st.DesiredPolicy)
	}

	// Desired inputs change without an apply: mismatch is on inputs, not backend.
	macs = append(macs, "aa:bb:cc:dd:ee:02")
	udp = []PortRange{{From: 5000, To: 6000}, {From: 6001, To: 7000}}
	st, err = coord.Status(ctx)
	if err != nil {
		t.Fatalf("Status after desired change: %v", err)
	}
	if st.Synchronized || st.SyncState != SyncMismatch || !st.Mismatch || !st.RecoveryRequired ||
		!st.DesiredAppliedMismatch || st.BackendMismatch {
		t.Fatalf("desired mismatch status = %+v", st)
	}
	if st.AppliedPolicy == nil || len(st.AppliedPolicy.AlwaysDirect) != 1 {
		t.Fatalf("applied policy must derive from applied generation: %+v", st.AppliedPolicy)
	}
	if st.DesiredPolicy == nil || len(st.DesiredPolicy.AlwaysDirect) != 2 ||
		len(st.DesiredPolicy.UDPAllowlist) != 1 || st.DesiredPolicy.UDPAllowlist[0] != (PortRange{From: 5000, To: 7000}) {
		t.Fatalf("desired policy canonicalization = %+v", st.DesiredPolicy)
	}
	if st.ReconcileError == "" {
		t.Fatal("desired/applied mismatch must have sanitized reconcile_error")
	}

	if _, err := coord.Reapply(ctx); err != nil {
		t.Fatalf("Reapply: %v", err)
	}
	st, _ = coord.Status(ctx)
	if !st.Synchronized || st.Mismatch || st.RecoveryRequired || st.ReconcileError != "" {
		t.Fatalf("status after Reapply = %+v", st)
	}

	// Backend/kernel mismatch is distinguishable from desired/applied mismatch.
	r.mu.Lock()
	r.ownEntries = nil
	r.rules = nil
	r.routes = nil
	r.mu.Unlock()
	st, err = coord.Status(ctx)
	if err != nil {
		t.Fatalf("Status after kernel drift: %v", err)
	}
	if !st.BackendMismatch || st.DesiredAppliedMismatch || !st.Mismatch || !st.RecoveryRequired {
		t.Fatalf("backend mismatch status = %+v", st)
	}
	if _, err := coord.Reapply(ctx); err != nil {
		t.Fatalf("Reapply after kernel drift: %v", err)
	}
	st, _ = coord.Status(ctx)
	if !st.Synchronized || st.BackendMismatch || st.Mismatch {
		t.Fatalf("status after backend repair = %+v", st)
	}

	// Desired readback failure: unknown, mismatch, recovery required.
	resolveErr = errors.New("devices.json unreadable")
	st, err = coord.Status(ctx)
	if err != nil {
		t.Fatalf("Status must expose unknown desired read as status: %v", err)
	}
	if st.SyncState != SyncUnknown || !st.Mismatch || !st.RecoveryRequired ||
		st.Synchronized || st.DesiredPolicy != nil || st.ReconcileError == "" {
		t.Fatalf("unknown desired status = %+v", st)
	}

	// Failed Reapply records diagnostics; a verified successful Reapply clears them.
	resolveErr = nil
	coord.RecordReconcileError(errors.New("reconcile   failure\nwith details"))
	st, _ = coord.Status(ctx)
	if st.ReconcileError != "reconcile failure with details" || !st.RecoveryRequired || !st.Mismatch || st.Synchronized {
		t.Fatalf("recorded error status = %+v", st)
	}
	if _, err := coord.Reapply(ctx); err != nil {
		t.Fatalf("recovery Reapply: %v", err)
	}
	st, _ = coord.Status(ctx)
	if !st.Synchronized || st.RecoveryRequired || st.Mismatch || st.ReconcileError != "" {
		t.Fatalf("status after diagnostic clear = %+v", st)
	}
	coord.ClearReconcileError()
}

func TestC01CoordinatorStatusInactiveIsDistinct(t *testing.T) {
	ctx := context.Background()
	b, _, _, _ := newTestBackend(t)
	coord := NewCoordinator(CoordinatorOptions{
		Backend:      b,
		TProxyPort:   18081,
		AlwaysDirect: func(context.Context) ([]string, error) { return []string{"aa:bb:cc:dd:ee:01"}, nil },
	})
	st, err := coord.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.SyncState != SyncInactive || st.Synchronized || st.Mismatch || st.RecoveryRequired {
		t.Fatalf("inactive status = %+v", st)
	}
	if st.DesiredPolicy == nil || len(st.DesiredPolicy.AlwaysDirect) != 1 || st.AppliedPolicy != nil {
		t.Fatalf("inactive desired/applied = %+v / %+v", st.DesiredPolicy, st.AppliedPolicy)
	}
}
