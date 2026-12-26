package policy

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

type task202Fixture struct {
	backend  *Backend
	runner   *fakeRunner
	listener *fakeListener
	coord    *Coordinator
}

func newTask202Fixture(t *testing.T, allow bool, allowErr error, pid int) *task202Fixture {
	t.Helper()
	b, f, _, l := newTestBackend(t)
	const port = 18081
	always := []string{"aa:bb:cc:dd:ee:ff"}
	udp := []PortRange{{From: 443, To: 443}}
	c := NewCoordinator(CoordinatorOptions{
		Backend:         b,
		Listener:        l,
		TProxyPort:      port,
		AlwaysDirect:    func(context.Context) ([]string, error) { return always, nil },
		UDPAllowlist:    func(context.Context) ([]PortRange, error) { return udp, nil },
		DirectOnFailure: func(context.Context) (bool, error) { return allow, allowErr },
		ProcessPID:      func(context.Context) (int, error) { return pid, nil },
		WaitTimeout:     100 * 1000 * 1000,
		WaitInterval:    1000 * 1000,
	})
	return &task202Fixture{backend: b, runner: f, listener: l, coord: c}
}

func (fx *task202Fixture) registerCapture(t *testing.T, gen uint64) {
	t.Helper()
	plan, err := fx.backend.Stage(context.Background(), Desired{
		Mode:         ModeCapture,
		Generation:   gen,
		AlwaysDirect: []string{"aa:bb:cc:dd:ee:ff"},
		UDPPorts:     []PortRange{{From: 443, To: 443}},
		TProxyPort:   18081,
		Ingress:      DefaultIngress,
	})
	if err != nil {
		t.Fatalf("stage capture gen %d: %v", gen, err)
	}
	fx.runner.registerPlan(plan)
}

func (fx *task202Fixture) registerDirect(t *testing.T, gen uint64) {
	t.Helper()
	plan, err := fx.backend.Stage(context.Background(), Desired{
		Mode:         ModeDirect,
		Generation:   gen,
		Reason:       xrayDirectFallbackReason,
		AlwaysDirect: []string{"aa:bb:cc:dd:ee:ff"},
		UDPPorts:     []PortRange{{From: 443, To: 443}},
		TProxyPort:   18081,
		Ingress:      DefaultIngress,
	})
	if err != nil {
		t.Fatalf("stage direct gen %d: %v", gen, err)
	}
	fx.runner.registerPlan(plan)
}

func (fx *task202Fixture) applyCapture(t *testing.T) {
	t.Helper()
	fx.registerCapture(t, 1)
	if applied, err := fx.coord.Apply(context.Background()); err != nil || applied.Generation != 1 {
		t.Fatalf("capture Apply = %+v err=%v", applied, err)
	}
}

// D1: direct_on_failure=true transitions to an explicit, verified DIRECT
// generation; duplicate callbacks do not create another generation and
// Always DIRECT/DNS/UDP exclusions remain in the explicit table.
func TestTask202UnexpectedExitDirectFallback(t *testing.T) {
	ctx := context.Background()
	fx := newTask202Fixture(t, true, nil, 0)
	fx.applyCapture(t)
	fx.listener.ready = false
	fx.registerDirect(t, 2)
	appliesBefore := fx.runner.countExact("nft", "-f", "-")

	out, err := fx.coord.HandleUnexpectedExit(ctx, 100)
	if err != nil {
		t.Fatalf("HandleUnexpectedExit: %v", err)
	}
	if !out.Verified || out.FailClosed || out.Mode != ModeDirect || out.Generation != 2 || out.Reason != xrayDirectFallbackReason {
		t.Fatalf("outcome = %+v, want verified DIRECT gen 2", out)
	}
	if got := fx.runner.countExact("nft", "-f", "-"); got != appliesBefore+1 {
		t.Fatalf("direct fallback nft apply count delta = %d, want 1", got-appliesBefore)
	}
	st, err := fx.backend.Status(ctx)
	if err != nil || st.Mismatch || st.Emergency || !st.Owned || st.Generation != 2 || st.Mode != ModeDirect || st.Reason != xrayDirectFallbackReason || st.ListenerReady {
		t.Fatalf("status after DIRECT fallback = %+v err=%v", st, err)
	}
	script := ""
	for _, e := range fx.runner.ownEntries {
		if r, ok := e.(map[string]any)["rule"]; ok {
			script += r.(map[string]any)["chain"].(string) + " "
		}
	}
	if !strings.Contains(script, chainPreRouting) || !strings.Contains(script, chainTProxyTCP) || !strings.Contains(script, chainTProxyUDP) {
		t.Fatalf("DIRECT generation rules = %q, want prerouting and both TPROXY chains for saved PROXY flows", script)
	}
	if plan := fx.backend.applied.plan; !strings.Contains(plan.script, "udp dport 53 return") ||
		!strings.Contains(plan.script, "tcp dport 53 return") ||
		!strings.Contains(plan.script, "meta l4proto udp ct mark set ct mark & 0xcfffffff | 0x10000000 return") ||
		!strings.Contains(plan.script, "meta l4proto tcp ct mark set ct mark & 0xcfffffff | 0x10000000 return") ||
		!strings.Contains(plan.script, "ct mark & 0x30000000 == 0x20000000 meta l4proto tcp goto tproxy_tcp") ||
		!strings.Contains(plan.script, "ct mark & 0x30000000 == 0x30000000 drop") {
		t.Fatalf("DIRECT script lacks D-56 classification, saved-class or fail-closed rules:\n%s", plan.script)
	}

	// Duplicate callback verifies the same generation and does not mutate kernel.
	before := len(fx.runner.recorded())
	out2, err := fx.coord.HandleUnexpectedExit(ctx, 100)
	if err != nil || out2.Generation != 2 || out2.Mode != ModeDirect || !out2.Verified {
		t.Fatalf("duplicate outcome = %+v err=%v", out2, err)
	}
	assertNoKernelMutation(t, fx.runner.recorded()[before:])
}

// D2: direct_on_failure=false preserves and verifies the dead-listener capture
// policy as fail-closed; no DIRECT generation is created.
func TestTask202UnexpectedExitFailClosed(t *testing.T) {
	ctx := context.Background()
	fx := newTask202Fixture(t, false, nil, 0)
	fx.applyCapture(t)
	fx.listener.ready = false
	before := len(fx.runner.recorded())

	out, err := fx.coord.HandleUnexpectedExit(ctx, 100)
	if err != nil {
		t.Fatalf("HandleUnexpectedExit: %v", err)
	}
	if !out.Verified || !out.FailClosed || out.Mode != ModeCapture || out.Generation != 1 {
		t.Fatalf("outcome = %+v, want verified fail-closed generation 1", out)
	}
	assertNoKernelMutation(t, fx.runner.recorded()[before:])
	st, err := fx.backend.Status(ctx)
	if err != nil || st.Mode != ModeCapture || st.Generation != 1 || st.ListenerReady || !st.Present {
		t.Fatalf("status after fail-closed = %+v err=%v", st, err)
	}
	if fx.backend.applied.plan.desired.Mode != ModeCapture {
		t.Fatal("capture policy was replaced by DIRECT with direct_on_failure=false")
	}
	if _, err := fx.coord.HandleUnexpectedExit(ctx, 100); err != nil {
		t.Fatalf("duplicate fail-closed callback: %v", err)
	}
	if fx.coord.generation != 1 {
		t.Fatalf("duplicate fail-closed callback changed generation to %d", fx.coord.generation)
	}
}

// D3: configuration read failure, DIRECT stage failure and failed restore never
// report DIRECT; protective capture policy is preserved or policy emergency is
// exposed.
func TestTask202PolicyFailureBoundary(t *testing.T) {
	ctx := context.Background()

	t.Run("config read error preserves capture", func(t *testing.T) {
		fx := newTask202Fixture(t, false, errors.New("settings.json unreadable"), 0)
		fx.applyCapture(t)
		fx.listener.ready = false
		before := len(fx.runner.recorded())
		out, err := fx.coord.HandleUnexpectedExit(ctx, 100)
		if err == nil || out.Mode == ModeDirect {
			t.Fatalf("config error produced outcome=%+v err=%v, want policy error and no DIRECT", out, err)
		}
		requireCode(t, err, vmerrors.CodeCapability)
		assertNoKernelMutation(t, fx.runner.recorded()[before:])
		st, serr := fx.backend.Status(ctx)
		if serr != nil || st.Mode != ModeCapture || st.Generation != 1 || !st.Present {
			t.Fatalf("protective policy lost after config error: %+v err=%v", st, serr)
		}
	})

	t.Run("direct plan construction failure preserves capture", func(t *testing.T) {
		fx := newTask202Fixture(t, true, nil, 0)
		fx.applyCapture(t)
		fx.listener.ready = false
		fx.registerDirect(t, 2)
		fx.runner.failNftCheck = true
		before := len(fx.runner.recorded())
		out, err := fx.coord.HandleUnexpectedExit(ctx, 100)
		if err == nil || out.Mode == ModeDirect {
			t.Fatalf("stage failure produced outcome=%+v err=%v, want error and no DIRECT", out, err)
		}
		for _, c := range fx.runner.recorded()[before:] {
			joined := strings.Join(c.Args, " ")
			if c.Name == "nft" && joined == "-f -" {
				t.Fatalf("stage failure executed nft apply: %s", joined)
			}
		}
		st, serr := fx.backend.Status(ctx)
		if serr != nil || st.Mode != ModeCapture || st.Generation != 1 || !st.Present {
			t.Fatalf("protective policy lost after stage failure: %+v err=%v", st, serr)
		}
	})

	t.Run("apply failure restores capture without emergency", func(t *testing.T) {
		fx := newTask202Fixture(t, true, nil, 0)
		fx.applyCapture(t)
		fx.listener.ready = false
		fx.registerDirect(t, 2)
		fx.runner.failNftApply = true
		out, err := fx.coord.HandleUnexpectedExit(ctx, 100)
		if err == nil || out.Mode == ModeDirect {
			t.Fatalf("apply failure produced outcome=%+v err=%v, want error and no DIRECT", out, err)
		}
		st, serr := fx.backend.Status(ctx)
		if serr != nil || st.Emergency || st.Mode != ModeCapture || st.Generation != 1 || !st.Present {
			t.Fatalf("capture not restored after apply failure: %+v err=%v", st, serr)
		}
	})

	t.Run("failed restore exposes policy emergency", func(t *testing.T) {
		fx := newTask202Fixture(t, true, nil, 0)
		fx.applyCapture(t)
		fx.listener.ready = false
		fx.registerDirect(t, 2)
		fx.runner.afterNftApply = func(fr *fakeRunner) {
			fr.afterNftApply = nil
			fr.mutateOwnTable(func(entries []any) []any {
				out := append([]any(nil), entries...)
				if len(out) > 0 {
					if tbl, ok := out[0].(map[string]any)["table"]; ok {
						tbl.(map[string]any)["comment"] = ownerComment(99)
					}
				}
				return out
			})
			fr.failNftApply = true
		}
		out, err := fx.coord.HandleUnexpectedExit(ctx, 100)
		requireCode(t, err, vmerrors.CodePolicyEmergency)
		if out.Mode == ModeDirect || out.Verified {
			t.Fatalf("failed restore reported %+v as successful DIRECT", out)
		}
		st, serr := fx.backend.Status(ctx)
		if serr != nil || !st.Emergency {
			t.Fatalf("policy emergency not observable: %+v err=%v", st, serr)
		}
		if st.Mode == ModeDirect {
			t.Fatal("direct fallback became the recorded applied policy during rollback failure")
		}
	})
}

// D4: explicit recovery creates a fresh capture generation; a late callback
// from the old process identity cannot overwrite it or apply DIRECT again.
func TestTask202RecoveryAndStaleCallback(t *testing.T) {
	ctx := context.Background()
	fx := newTask202Fixture(t, true, nil, 0)
	fx.applyCapture(t)
	fx.listener.ready = false
	fx.registerDirect(t, 2)
	if out, err := fx.coord.HandleUnexpectedExit(ctx, 100); err != nil || out.Mode != ModeDirect {
		t.Fatalf("direct fallback = %+v err=%v", out, err)
	}

	fx.listener.ready = true
	fx.registerCapture(t, 3)
	applied, err := fx.coord.Apply(ctx)
	if err != nil || applied.Generation != 3 || applied.Plan.Desired.Mode != ModeCapture {
		t.Fatalf("recovery Apply = %+v err=%v, want capture gen 3", applied, err)
	}
	// New Xray process is running with a new PID.
	fx.coord.procPID = func(context.Context) (int, error) { return 200, nil }
	before := len(fx.runner.recorded())
	out, err := fx.coord.HandleUnexpectedExit(ctx, 100)
	if err != nil || out.Mode != ModeCapture || out.Generation != 3 {
		t.Fatalf("late old callback = %+v err=%v, want no change to capture gen 3", out, err)
	}
	assertNoKernelMutation(t, fx.runner.recorded()[before:])
	st, err := fx.backend.Status(ctx)
	if err != nil || st.Mode != ModeCapture || st.Generation != 3 || st.Mismatch || !st.ListenerReady {
		t.Fatalf("recovered policy changed by late callback: %+v err=%v", st, err)
	}

	// Manual disable removes policy; a late exit callback cannot recreate it.
	if err := fx.coord.Remove(ctx); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	fx.coord.procPID = func(context.Context) (int, error) { return 0, nil }
	if out, err := fx.coord.HandleUnexpectedExit(ctx, 100); err != nil || out.Mode != "" || out.Verified {
		t.Fatalf("callback after manual disable = %+v err=%v, want no-op", out, err)
	}
	if fx.runner.ownEntries != nil || len(fx.runner.rules) != 0 || len(fx.runner.routes) != 0 {
		t.Fatal("late exit callback recreated policy after manual disable")
	}
}
