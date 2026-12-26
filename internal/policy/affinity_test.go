package policy

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestConntrackMarkProbeStates(t *testing.T) {
	dir := t.TempDir()
	absent := filepath.Join(dir, "missing-sysctl")
	p := OSProbe{conntrackMarkPath: absent}
	supported, err := p.ConntrackMark()
	if err != nil || supported {
		t.Fatalf("absent conntrack sysctl = supported=%v err=%v, want false,nil", supported, err)
	}
	okPath := filepath.Join(dir, "nf_conntrack_max")
	writeProbeFile(t, okPath, "65536\n")
	p = OSProbe{conntrackMarkPath: okPath}
	supported, err = p.ConntrackMark()
	if err != nil || !supported {
		t.Fatalf("valid conntrack sysctl = supported=%v err=%v, want true,nil", supported, err)
	}
	badPath := filepath.Join(dir, "malformed")
	writeProbeFile(t, badPath, "not-a-number\n")
	p = OSProbe{conntrackMarkPath: badPath}
	if _, err := p.ConntrackMark(); err == nil {
		t.Fatal("malformed conntrack sysctl must be an error")
	}
	p = OSProbe{conntrackMarkPath: okPath, readFileFn: func(string) ([]byte, error) { return nil, errors.New("io error") }}
	if _, err := p.ConntrackMark(); err == nil {
		t.Fatal("unreadable conntrack sysctl must be an error")
	}
	p = OSProbe{conntrackMarkPath: okPath, readFileFn: func(string) ([]byte, error) { return nil, os.ErrPermission }}
	if _, err := p.ConntrackMark(); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("permission error = %v, want wrapped EACCES", err)
	}
}

func TestConnectionAffinityMarksPreserveForeignBits(t *testing.T) {
	// Kernel readback normalizes ct mark writes. The masks clear only the bit
	// being set and OR the class bit; all non-project bits are preserved.
	for _, tc := range []struct {
		class uint32
		want  string
	}{
		{ctMarkDirect, `{"mangle":{"key":{"ct":{"key":"mark"}},"value":{"|":[{"&":[{"ct":{"key":"mark"}},3758096383]},268435456]}}}`},
		{ctMarkProxy, `{"mangle":{"key":{"ct":{"key":"mark"}},"value":{"|":[{"&":[{"ct":{"key":"mark"}},4026531839]},536870912]}}}`},
		{ctMarkBlock, `{"mangle":{"key":{"ct":{"key":"mark"}},"value":{"|":[{"ct":{"key":"mark"}},805306368]}}}`},
	} {
		if got := ctMarkMangleJSON(tc.class); got != tc.want {
			t.Fatalf("class %#x mangle = %s, want %s", tc.class, got, tc.want)
		}
	}
	for _, tc := range []struct {
		class uint32
		want  string
	}{
		{ctMarkDirect, `{"match":{"op":"==","left":{"&":[{"ct":{"key":"mark"}},805306368]},"right":268435456}}`},
		{ctMarkProxy, `{"match":{"op":"==","left":{"&":[{"ct":{"key":"mark"}},805306368]},"right":536870912}}`},
		{ctMarkBlock, `{"match":{"op":"==","left":{"&":[{"ct":{"key":"mark"}},805306368]},"right":805306368}}`},
	} {
		if got := ctMarkMatchJSON(tc.class); got != tc.want {
			t.Fatalf("class %#x match = %s, want %s", tc.class, got, tc.want)
		}
	}
}

func TestCoordinatorReapplyPreservesModeAndGenerationFailure(t *testing.T) {
	ctx := context.Background()
	b, f, _, l := newTestBackend(t)
	plans := 0
	coord := NewCoordinator(CoordinatorOptions{
		Backend:  b,
		Listener: l,
		AlwaysDirect: func(context.Context) ([]string, error) {
			plans++
			return []string{"aa:bb:cc:dd:ee:01"}, nil
		},
		TProxyPort:   18080,
		WaitTimeout:  100 * 1000 * 1000,
		WaitInterval: 1000 * 1000,
	})
	if _, err := coord.Apply(ctx); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if f.ownEntries == nil {
		t.Fatal("Apply did not install table")
	}
	beforeRules := f.countExact("nft", "-f", "-")
	applied, err := coord.Reapply(ctx)
	if err != nil || applied.Generation != 2 || applied.Plan.Desired.Mode != ModeCapture {
		t.Fatalf("Reapply = %+v err=%v", applied, err)
	}
	if f.countExact("nft", "-f", "-") != beforeRules+1 {
		t.Fatal("Reapply did not atomically replace the table")
	}
	if plans < 2 {
		t.Fatalf("AlwaysDirect called %d times, want at least 2", plans)
	}

	// Failed staging keeps the previous generation and refuses without mutation.
	f.failNftCheck = true
	beforeFail := len(f.recorded())
	if _, err := coord.Reapply(ctx); err == nil {
		t.Fatal("Reapply succeeded with failing staging")
	}
	for _, c := range f.recorded()[beforeFail:] {
		if mutatingCall(c) {
			t.Fatalf("failed Reapply mutated kernel: %+v", c)
		}
	}
	if b.applied == nil || b.applied.plan.generation != 2 {
		t.Fatalf("failed Reapply changed applied generation: %+v", b.applied)
	}
	if f.ownEntries == nil {
		t.Fatal("failed Reapply removed previous table")
	}
	st, err := b.Status(ctx)
	if err != nil || st.Mismatch || st.Generation != 2 || st.Mode != ModeCapture {
		t.Fatalf("status after failed Reapply = %+v err=%v", st, err)
	}
}

func TestReapplyNoopWhenInactive(t *testing.T) {
	ctx := context.Background()
	b, f, _, _ := newTestBackend(t)
	coord := NewCoordinator(CoordinatorOptions{Backend: b, AlwaysDirect: func(context.Context) ([]string, error) { return nil, nil }, TProxyPort: 18080})
	if _, err := coord.Reapply(ctx); err != nil {
		t.Fatalf("inactive Reapply: %v", err)
	}
	if len(f.recorded()) != 0 {
		t.Fatalf("inactive Reapply touched commands: %v", f.recorded())
	}
}

func TestRuleUsesCtMarkDetectsAllForms(t *testing.T) {
	for _, expr := range []string{
		`[{"match":{"op":"==","left":{"ct":{"key":"mark"}},"right":1}}]`,
		`[{"mangle":{"key":{"ct":{"key":"mark"}},"value":1}}]`,
		`[{"match":{"op":"!=","left":{"ct":{"key":"state"}},"right":"invalid"}},{"vmap":{"key":{"ct":{"key":"mark"}},"data":{"0":1}}}]`,
	} {
		if !ruleUsesCtMark(nftRuleInfo{Expr: []byte(expr)}) {
			t.Fatalf("ruleUsesCtMark missed %s", expr)
		}
	}
	for _, expr := range []string{
		`[{"match":{"op":"==","left":{"ct":{"key":"state"}},"right":"new"}}]`,
		`[{"mangle":{"key":{"meta":{"key":"mark"}},"value":4096}}]`,
	} {
		if ruleUsesCtMark(nftRuleInfo{Expr: []byte(expr)}) {
			t.Fatalf("ruleUsesCtMark false positive on %s", expr)
		}
	}
}
