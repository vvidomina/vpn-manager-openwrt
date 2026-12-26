package policy

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

const task203LocalBypass = `fib daddr type local return`

func task203RemoveLocalBypass(f *fakeRunner) bool {
	out := make([]any, 0, len(f.ownEntries))
	removed := false
	for _, entry := range f.ownEntries {
		if r, ok := entry.(map[string]any)["rule"]; ok {
			body, _ := json.Marshal(r)
			if strings.Contains(string(body), `"fib"`) {
				removed = true
				continue
			}
		}
		out = append(out, entry)
	}
	f.ownEntries = out
	return removed
}

func TestTask203ManagementPlaneBypassInCaptureAndDirect(t *testing.T) {
	for _, mode := range []Mode{ModeCapture, ModeDirect} {
		t.Run(string(mode), func(t *testing.T) {
			b, f, _, _ := newTestBackend(t)
			d := testDesired(1)
			d.Mode = mode
			p := stageTestPlan(t, b, f, d)
			script := p.exec.script
			if strings.Count(script, task203LocalBypass) != 1 {
				t.Fatalf("local bypass must appear exactly once:\n%s", script)
			}
			ingress := strings.Index(script, `iifname != "br-lan" return`)
			local := strings.Index(script, task203LocalBypass)
			dnsUDP := strings.Index(script, "udp dport 53 return")
			dnsTCP := strings.Index(script, "tcp dport 53 return")
			savedDirect := strings.Index(script, "ct mark & 0x30000000 == 0x10000000 return")
			if !(ingress >= 0 && ingress < local && local < dnsUDP && dnsUDP < dnsTCP && dnsTCP < savedDirect) {
				t.Fatalf("local bypass precedence is wrong:\n%s", script)
			}
			if mode == ModeCapture {
				always := strings.Index(script, "ether saddr @always_direct ct mark set ct mark & 0xcfffffff | 0x10000000 return")
				if !(savedDirect < always && local < always && local < strings.Index(script, "goto tproxy_tcp") && local < strings.Index(script, "goto tproxy_udp")) {
					t.Fatalf("local bypass must precede every TPROXY path and classification:\n%s", script)
				}
			} else {
				directTCP := strings.Index(script, "meta l4proto tcp ct mark set ct mark & 0xcfffffff | 0x10000000 return")
				if !(savedDirect < directTCP && local < directTCP) {
					t.Fatalf("local bypass must precede DIRECT classification:\n%s", script)
				}
			}
			applyTestPlan(t, b, f, p)
			if st, err := b.Status(context.Background()); err != nil || st.Mismatch {
				t.Fatalf("status after apply = %+v err=%v", st, err)
			}
			if !task203RemoveLocalBypass(f) {
				t.Fatal("test setup: fib rule not found after apply")
			}
			st, err := b.Status(context.Background())
			if err != nil {
				t.Fatalf("Status after removing local bypass: %v", err)
			}
			if !st.Mismatch {
				t.Fatalf("missing local bypass was not reported as mismatch: %+v", st)
			}
		})
	}
}

func TestTask203MissingLocalBypassFailsApplyAndRollsBack(t *testing.T) {
	ctx := context.Background()
	t.Run("initial apply removes table and routing", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		p := stageTestPlan(t, b, f, testDesired(1))
		f.afterNftApply = func(r *fakeRunner) { task203RemoveLocalBypass(r) }
		if _, err := b.Apply(ctx, p); err == nil {
			t.Fatal("Apply succeeded without verified management-plane protection")
		} else {
			requireCode(t, err, vmerrors.CodeInvalidState)
		}
		if f.ownEntries != nil {
			t.Fatal("failed initial apply left the project table in place")
		}
		if len(f.rules) != 0 || len(f.routes) != 0 {
			t.Fatalf("failed initial apply left routing support: rules=%v routes=%v", f.rules, f.routes)
		}
	})

	t.Run("failed update restores previous protected generation", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		p1 := stageTestPlan(t, b, f, testDesired(1))
		if _, err := b.Apply(ctx, p1); err != nil {
			t.Fatalf("initial Apply: %v", err)
		}
		p2 := stageTestPlan(t, b, f, testDesired(2))
		injected := false
		f.afterNftApply = func(r *fakeRunner) {
			if !injected {
				injected = true
				task203RemoveLocalBypass(r)
			}
		}
		if _, err := b.Apply(ctx, p2); err == nil {
			t.Fatal("Apply succeeded without management-plane protection")
		}
		st, err := b.Status(ctx)
		if err != nil || st.Mismatch || st.Generation != 1 || st.Mode != ModeCapture || !st.Present {
			t.Fatalf("rollback status = %+v err=%v, want protected generation 1", st, err)
		}
		if !strings.Contains(b.applied.plan.script, task203LocalBypass) {
			t.Fatal("restored generation lacks the local bypass")
		}
	})
}

func TestTask203UnsupportedFibFailsStageBeforeKernelChange(t *testing.T) {
	b, f, _, _ := newTestBackend(t)
	f.failNftCheck = true
	plan, err := b.Stage(context.Background(), testDesired(1))
	if err == nil {
		t.Fatalf("Stage succeeded without syntax/capability check support: %+v", plan)
	}
	requireCode(t, err, vmerrors.CodeNft)
	if f.countExact("nft", "-f", "-") != 0 || f.countCalls("ip", "add") != 0 {
		t.Fatal("Stage mutated kernel state after failed nft check")
	}
}

func TestTask203RepeatedGenerationsDoNotAccumulateBypassRules(t *testing.T) {
	for gen := uint64(1); gen <= 5; gen++ {
		for _, mode := range []Mode{ModeCapture, ModeDirect} {
			d := testDesired(gen)
			d.Mode = mode
			ep, err := buildExecutionPlan(d)
			if err != nil {
				t.Fatalf("build gen %d %s: %v", gen, mode, err)
			}
			if strings.Count(ep.script, task203LocalBypass) != 1 {
				t.Fatalf("gen %d %s contains %d bypass rules", gen, mode, strings.Count(ep.script, task203LocalBypass))
			}
			if ep.totalRules > 23 {
				t.Fatalf("gen %d %s has %d rules, rules accumulated", gen, mode, ep.totalRules)
			}
		}
	}
}
