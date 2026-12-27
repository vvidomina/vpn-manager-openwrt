package policy

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func requireCode(t *testing.T, err error, code vmerrors.Code) {
	t.Helper()
	if !vmerrors.Is(err, code) {
		t.Fatalf("error code = %q (%v), want %q", vmerrors.CodeOf(err), err, code)
	}
}

func TestStageValidation(t *testing.T) {
	cases := []struct {
		name string
		d    Desired
		code vmerrors.Code
	}{
		{"empty mode", Desired{Generation: 1, TProxyPort: 18080}, vmerrors.CodeValidation},
		{"direct zero generation", Desired{Mode: ModeDirect, TProxyPort: 18080}, vmerrors.CodeValidation},
		{"direct zero port", Desired{Mode: ModeDirect, Generation: 1}, vmerrors.CodeValidation},
		{"zero generation", Desired{Mode: ModeCapture, TProxyPort: 18080}, vmerrors.CodeValidation},
		{"zero port", Desired{Mode: ModeCapture, Generation: 1}, vmerrors.CodeValidation},
		{"port too high", Desired{Mode: ModeCapture, Generation: 1, TProxyPort: 65536}, vmerrors.CodeValidation},
		{"wrong ingress", Desired{Mode: ModeCapture, Generation: 1, TProxyPort: 18080, Ingress: "eth0"}, vmerrors.CodeValidation},
		{"bad udp range", Desired{Mode: ModeCapture, Generation: 1, TProxyPort: 18080, UDPPorts: []PortRange{{From: 10, To: 5}}}, vmerrors.CodeValidation},
		{"udp port zero", Desired{Mode: ModeCapture, Generation: 1, TProxyPort: 18080, UDPPorts: []PortRange{{From: 0, To: 10}}}, vmerrors.CodeValidation},
		{"dns udp port rejected", Desired{Mode: ModeCapture, Generation: 1, TProxyPort: 18080, UDPPorts: []PortRange{{From: 53, To: 53}}}, vmerrors.CodeValidation},
		{"dns inside range rejected", Desired{Mode: ModeCapture, Generation: 1, TProxyPort: 18080, UDPPorts: []PortRange{{From: 50, To: 60}}}, vmerrors.CodeValidation},
		{"bad always direct mac", Desired{Mode: ModeCapture, Generation: 1, TProxyPort: 18080, AlwaysDirect: []string{"not-a-mac"}}, vmerrors.CodeValidation},
		{"multicast mac rejected", Desired{Mode: ModeCapture, Generation: 1, TProxyPort: 18080, AlwaysDirect: []string{"01:00:5e:00:00:01"}}, vmerrors.CodeValidation},
		{"broadcast mac rejected", Desired{Mode: ModeCapture, Generation: 1, TProxyPort: 18080, AlwaysDirect: []string{"ff:ff:ff:ff:ff:ff"}}, vmerrors.CodeValidation},
		{"all zero mac rejected", Desired{Mode: ModeCapture, Generation: 1, TProxyPort: 18080, AlwaysDirect: []string{"00:00:00:00:00:00"}}, vmerrors.CodeValidation},
		{"bad proxy mac", Desired{Mode: ModeCapture, Generation: 1, TProxyPort: 18080, ProxyMACs: []string{"zz:bb:cc:dd:ee:ff"}}, vmerrors.CodeValidation},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, fake, _, _ := newTestBackend(t)
			_, err := b.Stage(context.Background(), tc.d)
			requireCode(t, err, tc.code)
			for _, c := range fake.recorded() {
				if c.Name != "nft" && c.Name != "ip" {
					t.Fatalf("invalid plan executed command %q", c.Name)
				}
			}
		})
	}
}

func TestStageDeterministicPlanAndImmutability(t *testing.T) {
	b, fake, _, _ := newTestBackend(t)
	d1 := testDesired(7)
	d1.UDPPorts = []PortRange{{From: 6000, To: 6005}, {From: 443, To: 443}}
	d1.AlwaysDirect = []string{"AA:BB:CC:DD:EE:FF", "aa:bb:cc:dd:ee:ff"}
	p1 := stageTestPlan(t, b, fake, d1)

	// Mutating the caller's slice must not mutate the immutable plan.
	d1.UDPPorts[0] = PortRange{From: 1, To: 2}

	d2 := testDesired(7)
	d2.UDPPorts = []PortRange{{From: 443, To: 443}, {From: 6000, To: 6005}}
	d2.AlwaysDirect = []string{"aa:bb:cc:dd:ee:ff"}
	p2, err := b.Stage(context.Background(), d2)
	if err != nil {
		t.Fatalf("restage same generation: %v", err)
	}
	if p1.PlanID != p2.PlanID || p1.Rules != p2.Rules || p1.Table != p2.Table {
		t.Fatalf("plan is not deterministic: %+v vs %+v", p1, p2)
	}
	if p2.Desired.UDPPorts[0] != (PortRange{From: 443, To: 443}) || p2.Desired.UDPPorts[1] != (PortRange{From: 6000, To: 6005}) {
		t.Fatalf("normalized ports not preserved: %+v", p2.Desired.UDPPorts)
	}
	if p2.Desired.AlwaysDirect[0] != "aa:bb:cc:dd:ee:ff" || len(p2.Desired.AlwaysDirect) != 1 {
		t.Fatalf("normalized MACs not preserved: %+v", p2.Desired.AlwaysDirect)
	}
	p3 := stageTestPlan(t, b, fake, testDesired(8))
	if p3.PlanID == p1.PlanID {
		t.Fatal("different generation produced identical PlanID")
	}
	if p3.Rules != p1.Rules || p3.Table != TableRef || p3.FwMark != FwMark || p3.RoutingTable != RoutingTable || p3.HookPriority != HookPriority {
		t.Fatalf("unexpected plan fields: %+v", p3)
	}
}

func TestStageSideEffectFreeAndSyntax(t *testing.T) {
	b, fake, _, _ := newTestBackend(t)
	plan := stageTestPlan(t, b, fake, testDesired(1))

	if plan.Rules != 25 {
		t.Fatalf("rules with proxy scope = %d, want 25", plan.Rules)
	}
	for _, c := range fake.recorded() {
		joined := strings.Join(c.Args, " ")
		switch {
		case c.Name == "nft" && joined == "-j list ruleset":
		case c.Name == "nft" && joined == "-c -f -":
		case c.Name == "ip" && (joined == "-4 rule show" || joined == "-4 route show table 1000"):
		default:
			t.Fatalf("Stage executed a non-read-only command: %s %s", c.Name, joined)
		}
	}
	if fake.countExact("nft", "-f", "-") != 0 || fake.countCalls("ip", "add") != 0 || fake.countCalls("ip", "del") != 0 {
		t.Fatal("Stage mutated kernel state")
	}

	script := plan.exec.script
	// Required precedence order in the prerouting chain.
	order := []string{
		`meta nfproto != ipv4 return`,
		`iifname != "br-lan" return`,
		`fib daddr type local return`,
		`udp dport 53 return`,
		`tcp dport 53 return`,
		`ct state invalid drop`,
		`ct state untracked drop`,
		`ct mark & 0x30000000 == 0x10000000 return`,
		`ct mark & 0x30000000 == 0x20000000 meta l4proto tcp goto tproxy_tcp`,
		`ct mark & 0x30000000 == 0x20000000 meta l4proto udp goto tproxy_udp`,
		`ct mark & 0x30000000 == 0x20000000 drop`,
		`ct mark & 0x30000000 == 0x30000000 drop`,
		`ct state established ct mark set ct mark & 0xcfffffff | 0x10000000 return`,
		`ether saddr @always_direct ct mark set ct mark & 0xcfffffff | 0x10000000 return`,
		`ether saddr != @proxy_clients ct mark set ct mark & 0xcfffffff | 0x10000000 return`,
		`udp dport @udp_allow ct mark set ct mark & 0xcfffffff | 0x20000000 goto tproxy_udp`,
		`meta l4proto udp ct mark set ct mark & 0xcfffffff | 0x10000000 return`,
		`meta l4proto tcp ct mark set ct mark & 0xcfffffff | 0x20000000 goto tproxy_tcp`,
		"\n\t\treturn\n",
	}
	pos := -1
	for _, needle := range order {
		i := strings.Index(script, needle)
		if i < 0 {
			t.Fatalf("script missing %q", needle)
		}
		if i <= pos {
			t.Fatalf("script rule %q is out of precedence order", needle)
		}
		pos = i
	}
	// Terminal failure handling after each TPROXY statement.
	for _, proto := range []string{"tcp", "udp"} {
		needle := "meta l4proto " + proto + " tproxy ip to 127.0.0.1:18080 meta mark set 0x1000 accept"
		i := strings.Index(script, needle)
		if i < 0 {
			t.Fatalf("missing %s tproxy rule", proto)
		}
		rest := script[i+len(needle):]
		j := strings.Index(rest, "drop")
		if j < 0 || strings.TrimSpace(rest[:j]) != "" {
			t.Fatalf("terminal drop must immediately follow %s tproxy rule", proto)
		}
	}
	if strings.Contains(script, "flush ruleset") || strings.Contains(script, "inet fw4") {
		t.Fatal("generated script contains a forbidden broad or foreign operation")
	}

	// Unscoped plan omits proxy_clients guard and has one fewer rule.
	b2, fake2, _, _ := newTestBackend(t)
	d := testDesired(1)
	d.ProxyMACs = nil
	p2 := stageTestPlan(t, b2, fake2, d)
	if p2.Rules != 24 {
		t.Fatalf("rules without proxy scope = %d, want 24", p2.Rules)
	}
	if strings.Contains(p2.exec.script, "proxy_clients return") {
		t.Fatal("unscoped plan must not contain proxy_clients guard")
	}
}

func TestStagePreflightCapabilityRefusals(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*fakeRunner, *fakeHostProbe)
		code  vmerrors.Code
	}{
		{"missing nft tool", func(f *fakeRunner, _ *fakeHostProbe) { f.missingTools["nft"] = true }, vmerrors.CodeCapability},
		{"missing ip tool", func(f *fakeRunner, _ *fakeHostProbe) { f.missingTools["ip"] = true }, vmerrors.CodeCapability},
		{"br-lan missing", func(_ *fakeRunner, h *fakeHostProbe) { h.brlanExists = false }, vmerrors.CodeCapability},
		{"br-lan not bridge", func(_ *fakeRunner, h *fakeHostProbe) { h.brlanBridge = false }, vmerrors.CodeCapability},
		{"lo missing", func(_ *fakeRunner, h *fakeHostProbe) { h.loExists = false }, vmerrors.CodeCapability},
		{"tproxy module unavailable", func(_ *fakeRunner, h *fakeHostProbe) { h.tproxyLoaded = false; h.tproxyAvailable = false }, vmerrors.CodeCapability},
		{"bridge netfilter enabled", func(_ *fakeRunner, h *fakeHostProbe) { h.bridgePresent = true; h.bridgeEnabled = true }, vmerrors.CodeCapability},
		{"flow offload software", func(_ *fakeRunner, h *fakeHostProbe) { h.flowSW = true }, vmerrors.CodeCapability},
		{"flow offload hardware", func(_ *fakeRunner, h *fakeHostProbe) { h.flowHW = true }, vmerrors.CodeCapability},
		{"flowtable in ruleset", func(f *fakeRunner, _ *fakeHostProbe) { f.flowtable = true }, vmerrors.CodeCapability},
		{"fw4 input drop without admission", func(f *fakeRunner, _ *fakeHostProbe) { f.fw4Drop = true }, vmerrors.CodeCapability},
		{"fw4 admission after blocking rule", func(f *fakeRunner, _ *fakeHostProbe) { f.fw4Admission = true; f.fw4LateAdmission = true }, vmerrors.CodeCapability},
		{"host probe error", func(_ *fakeRunner, h *fakeHostProbe) { h.err = errors.New("probe failed") }, vmerrors.CodeCapability},
		{"bridge netfilter probe permission denied", func(_ *fakeRunner, h *fakeHostProbe) { h.bridgeErr = errors.New("permission denied") }, vmerrors.CodeCapability},
		{"bridge netfilter probe I/O error", func(_ *fakeRunner, h *fakeHostProbe) { h.bridgeErr = errors.New("input/output error") }, vmerrors.CodeCapability},
		{"flow offload probe permission denied", func(_ *fakeRunner, h *fakeHostProbe) { h.flowErr = errors.New("permission denied") }, vmerrors.CodeCapability},
		{"flow offload malformed UCI", func(_ *fakeRunner, h *fakeHostProbe) { h.flowErr = errors.New("malformed UCI boolean value") }, vmerrors.CodeCapability},
		{"tproxy module probe error", func(_ *fakeRunner, h *fakeHostProbe) { h.tproxyErr = errors.New("permission denied") }, vmerrors.CodeCapability},
		{"conntrack mark unavailable", func(_ *fakeRunner, h *fakeHostProbe) { h.conntrackMark = false }, vmerrors.CodeCapability},
		{"conntrack mark probe error", func(_ *fakeRunner, h *fakeHostProbe) { h.conntrackMarkErr = errors.New("malformed conntrack sysctl") }, vmerrors.CodeCapability},
		{"interface probe error", func(_ *fakeRunner, h *fakeHostProbe) { h.ifaceErr = errors.New("permission denied") }, vmerrors.CodeCapability},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, f, h, _ := newTestBackend(t)
			tc.setup(f, h)
			_, err := b.Stage(context.Background(), testDesired(1))
			requireCode(t, err, tc.code)
			if f.countExact("nft", "-f", "-") != 0 || f.countCalls("nft", "delete") != 0 || f.countCalls("ip", "add") != 0 {
				t.Fatal("refused Stage changed kernel state")
			}
		})
	}
}

func TestStageResourceConflicts(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*fakeRunner)
		code  vmerrors.Code
	}{
		{"foreign inet vpnmanager table", func(f *fakeRunner) { f.setOwnTableForeign() }, vmerrors.CodeTableBusy},
		{"foreign hook priority -145", func(f *fakeRunner) { f.foreignHook = true }, vmerrors.CodeTableBusy},
		{"foreign nft mark", func(f *fakeRunner) { f.foreignMark = true }, vmerrors.CodeMarkBusy},
		{"foreign nft conntrack mark", func(f *fakeRunner) { f.foreignCtMark = true }, vmerrors.CodeMarkBusy},
		{"foreign ip rule mark", func(f *fakeRunner) { f.setRuleLines("100:\tfrom all fwmark 0x1000 lookup 200") }, vmerrors.CodeMarkBusy},
		{"foreign ip rule table", func(f *fakeRunner) { f.setRuleLines("100:\tfrom all lookup 1000") }, vmerrors.CodeTableBusy},
		{"foreign route in table 1000", func(f *fakeRunner) { f.setRouteLines("10.0.0.0/24 via 192.0.2.1 dev eth0") }, vmerrors.CodeTableBusy},
		{"project local route without owned table", func(f *fakeRunner) { f.setRouteLines("local default dev lo scope host") }, vmerrors.CodeTableBusy},
		{"exact rule without owned table", func(f *fakeRunner) { f.setRuleLines("32765:\tfrom all fwmark 0x1000 lookup 1000") }, vmerrors.CodeMarkBusy},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, f, _, _ := newTestBackend(t)
			tc.setup(f)
			_, err := b.Stage(context.Background(), testDesired(1))
			requireCode(t, err, tc.code)
			if f.countExact("nft", "-f", "-") != 0 || f.countCalls("ip", "add") != 0 {
				t.Fatal("conflicting Stage changed kernel state")
			}
		})
	}
}

func TestOwnedPreExistingResourcesAndStalePlans(t *testing.T) {
	b, f, _, _ := newTestBackend(t)
	ctx := context.Background()
	p1 := stageTestPlan(t, b, f, testDesired(1))
	a1 := applyTestPlan(t, b, f, p1)

	// Stage a new generation over owned resources must not mutate them.
	mutBefore := f.countExact("nft", "-f", "-") + f.countCalls("ip", "add")
	p2, err := b.Stage(ctx, testDesired(2))
	if err != nil {
		t.Fatalf("Stage generation 2: %v", err)
	}
	f.registerPlan(p2)
	if got := f.countExact("nft", "-f", "-") + f.countCalls("ip", "add"); got != mutBefore {
		t.Fatal("Stage changed kernel state while a prior generation exists")
	}

	// plan1 is stale once generation 2 was staged.
	_, err = b.Apply(ctx, p1)
	requireCode(t, err, vmerrors.CodeInvalidState)
	if b.applied.applied.Generation != 1 {
		t.Fatal("stale Apply replaced the applied generation")
	}
	// Restaging an old generation is stale.
	_, err = b.Stage(ctx, testDesired(1))
	requireCode(t, err, vmerrors.CodeValidation)
	// Same generation with different desired policy is rejected.
	d := testDesired(2)
	d.TProxyPort = 18081
	_, err = b.Stage(ctx, d)
	requireCode(t, err, vmerrors.CodeValidation)

	// Tampered plan fields are rejected.
	tampered := p2
	tampered.Desired.TProxyPort = 18099
	_, err = b.Apply(ctx, tampered)
	requireCode(t, err, vmerrors.CodeInvalidArgument)
	unknown := Applied{Plan: Plan{PlanID: "not-staged", Generation: 1}}
	err = b.Rollback(ctx, unknown)
	requireCode(t, err, vmerrors.CodeInvalidArgument)

	// Stage and apply generation 2, then Remove invalidates old plans.
	a2 := applyTestPlan(t, b, f, p2)
	if a2.Generation != 2 {
		t.Fatalf("applied generation = %d", a2.Generation)
	}
	if err := b.Remove(ctx); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	_, err = b.Apply(ctx, p2)
	requireCode(t, err, vmerrors.CodeInvalidState)
	if a1.Generation != 1 {
		t.Fatal("unexpected first applied generation")
	}
}

func TestApplySuccessOrderReadbackAndIdempotency(t *testing.T) {
	b, f, _, l := newTestBackend(t)
	ctx := context.Background()
	plan := stageTestPlan(t, b, f, testDesired(1))
	applied, err := b.Apply(ctx, plan)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if applied.Generation != 1 || applied.Rules != 25 || applied.Table != TableRef || applied.AppliedAt.IsZero() {
		t.Fatalf("unexpected Applied: %+v", applied)
	}
	// Install order: route add, rule add, then atomic nft batch.
	calls := f.recorded()
	var order []string
	for _, c := range calls {
		joined := strings.Join(c.Args, " ")
		switch {
		case c.Name == "ip" && strings.HasPrefix(joined, "-4 route add"):
			order = append(order, "route")
		case c.Name == "ip" && strings.HasPrefix(joined, "-4 rule add"):
			order = append(order, "rule")
		case c.Name == "nft" && joined == "-f -":
			order = append(order, "nft")
		}
	}
	want := []string{"route", "rule", "nft"}
	if strings.Join(order, ",") != strings.Join(want, ",") {
		t.Fatalf("install order = %v, want %v", order, want)
	}

	st, err := b.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Mismatch || !st.Present || !st.Owned || st.Generation != 1 || st.ExpectedGeneration != 1 || !st.ListenerReady || st.Rules != 25 {
		t.Fatalf("unexpected Status after Apply: %+v", st)
	}
	if l.callCount() < 2 {
		t.Fatalf("listener readiness checks = %d, want pre and post apply checks", l.callCount())
	}

	mutBefore := f.countExact("nft", "-f", "-") + f.countCalls("ip", "add")
	applied2, err := b.Apply(ctx, plan)
	if err != nil {
		t.Fatalf("repeated Apply: %v", err)
	}
	if applied2.AppliedAt != applied.AppliedAt {
		t.Fatal("idempotent Apply returned a different Applied record")
	}
	if got := f.countExact("nft", "-f", "-") + f.countCalls("ip", "add"); got != mutBefore {
		t.Fatal("repeated Apply mutated an already healthy policy")
	}
	if len(f.rules) != 1 || len(f.routes) != 1 {
		t.Fatalf("duplicate resources after repeated Apply: rules=%d routes=%d", len(f.rules), len(f.routes))
	}

	// Replacement uses one atomic batch with delete+add in the same stdin.
	p2 := stageTestPlan(t, b, f, testDesired(2))
	applyTestPlan(t, b, f, p2)
	var batch string
	for _, c := range f.recorded() {
		if c.Name == "nft" && strings.Join(c.Args, " ") == "-f -" && strings.Contains(string(c.Stdin), "gen:2") {
			batch = string(c.Stdin)
		}
	}
	if !strings.HasPrefix(batch, "delete table inet vpnmanager\n") || !strings.Contains(batch, "table inet vpnmanager {") {
		t.Fatalf("replacement batch is not atomic delete+add: %q", batch)
	}
	if len(f.rules) != 1 || len(f.routes) != 1 {
		t.Fatalf("resources duplicated on generation replacement: rules=%d routes=%d", len(f.rules), len(f.routes))
	}
}

func TestApplyListenerReadinessGating(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*Backend, *fakeListener)
	}{
		{"nil checker", func(b *Backend, _ *fakeListener) { b.listener = nil }},
		{"listener not ready", func(_ *Backend, l *fakeListener) { l.ready = false }},
		{"listener check error", func(_ *Backend, l *fakeListener) { l.err = errors.New("listener probe failed") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, f, _, l := newTestBackend(t)
			tc.setup(b, l)
			plan := stageTestPlan(t, b, f, testDesired(1))
			mutBefore := f.countExact("nft", "-f", "-") + f.countCalls("ip", "add")
			_, err := b.Apply(context.Background(), plan)
			requireCode(t, err, vmerrors.CodeTProxyUnavailable)
			if got := f.countExact("nft", "-f", "-") + f.countCalls("ip", "add"); got != mutBefore {
				t.Fatal("Apply mutated kernel state without a ready listener")
			}
			if f.ownEntries != nil || len(f.rules) != 0 || len(f.routes) != 0 {
				t.Fatal("resources exist after listener gating refusal")
			}
		})
	}
}

func TestApplyFailureAndRecovery(t *testing.T) {
	ctx := context.Background()
	t.Run("route add failure", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		f.failRouteAdd = true
		p := stageTestPlan(t, b, f, testDesired(1))
		_, err := b.Apply(ctx, p)
		requireCode(t, err, vmerrors.CodeRoute)
		if f.countCalls("ip", "add") != 1 || f.countExact("nft", "-f", "-") != 0 || len(f.rules) != 0 {
			t.Fatal("unexpected mutation after route add failure")
		}
	})
	t.Run("rule add failure cleans created route", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		f.failRuleAdd = true
		p := stageTestPlan(t, b, f, testDesired(1))
		_, err := b.Apply(ctx, p)
		requireCode(t, err, vmerrors.CodeRule)
		if f.countExact("nft", "-f", "-") != 0 || len(f.routes) != 0 || len(f.rules) != 0 {
			t.Fatalf("created route not cleaned after rule failure: routes=%d rules=%d", len(f.routes), len(f.rules))
		}
	})
	t.Run("nft apply failure initial cleans routing", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		f.failNftApply = true
		p := stageTestPlan(t, b, f, testDesired(1))
		_, err := b.Apply(ctx, p)
		requireCode(t, err, vmerrors.CodeNft)
		if f.ownEntries != nil || len(f.rules) != 0 || len(f.routes) != 0 {
			t.Fatalf("resources leaked after nft failure: table=%v rules=%d routes=%d", f.ownEntries != nil, len(f.rules), len(f.routes))
		}
		st, err := b.Status(ctx)
		if err != nil || st.Present || st.Mismatch || st.Emergency {
			t.Fatalf("unexpected status after clean initial failure: %+v err=%v", st, err)
		}
	})
	t.Run("nft apply failure preserves previous generation", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		p1 := stageTestPlan(t, b, f, testDesired(1))
		applyTestPlan(t, b, f, p1)
		p2 := stageTestPlan(t, b, f, testDesired(2))
		f.failNftApply = true
		_, err := b.Apply(ctx, p2)
		requireCode(t, err, vmerrors.CodeNft)
		st, err := b.Status(ctx)
		if err != nil || st.Mismatch || st.Generation != 1 || st.ExpectedGeneration != 1 || len(f.rules) != 1 || len(f.routes) != 1 {
			t.Fatalf("previous generation not preserved: status=%+v err=%v rules=%d routes=%d", st, err, len(f.rules), len(f.routes))
		}
	})
	t.Run("post-apply readback mismatch initial cleans owned resources", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		f.afterNftApply = func(fr *fakeRunner) {
			fr.afterNftApply = nil
			fr.mutateOwnTable(func(entries []any) []any {
				// Remove one tproxy rule while keeping the owner table comment.
				var out []any
				removed := false
				for _, e := range entries {
					if !removed {
						if r, ok := e.(map[string]any)["rule"]; ok {
							rm := r.(map[string]any)
							if rm["chain"] == chainTProxyTCP {
								removed = true
								continue
							}
						}
					}
					out = append(out, e)
				}
				return out
			})
		}
		p := stageTestPlan(t, b, f, testDesired(1))
		_, err := b.Apply(ctx, p)
		requireCode(t, err, vmerrors.CodeInvalidState)
		if f.ownEntries != nil || len(f.rules) != 0 || len(f.routes) != 0 {
			t.Fatalf("partial apply resources not cleaned: table=%v rules=%d routes=%d", f.ownEntries != nil, len(f.rules), len(f.routes))
		}
	})
	t.Run("failed table cleanup preserves created routing support", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		f.failNftDelete = true
		f.afterNftApply = func(fr *fakeRunner) {
			fr.afterNftApply = nil
			fr.mutateOwnTable(func(entries []any) []any {
				var out []any
				removed := false
				for _, e := range entries {
					if !removed {
						if r, ok := e.(map[string]any)["rule"]; ok {
							rm := r.(map[string]any)
							if rm["chain"] == chainTProxyTCP {
								removed = true
								continue
							}
						}
					}
					out = append(out, e)
				}
				return out
			})
		}
		p := stageTestPlan(t, b, f, testDesired(1))
		_, err := b.Apply(ctx, p)
		requireCode(t, err, vmerrors.CodePolicyEmergency)
		if f.ownEntries == nil || len(f.rules) != 1 || len(f.routes) != 1 {
			t.Fatalf("failed cleanup removed protective routing: table=%v rules=%d routes=%d", f.ownEntries != nil, len(f.rules), len(f.routes))
		}
		st, err := b.Status(ctx)
		if err != nil || !st.Emergency || !st.Mismatch {
			t.Fatalf("expected emergency status after failed cleanup: %+v err=%v", st, err)
		}
		f.failNftDelete = false
		if err := b.Remove(ctx); err != nil {
			t.Fatalf("Remove after emergency cleanup failure: %v", err)
		}
		if f.ownEntries != nil || len(f.rules) != 0 || len(f.routes) != 0 {
			t.Fatalf("resources remained after recovery Remove: table=%v rules=%d routes=%d", f.ownEntries != nil, len(f.rules), len(f.routes))
		}
	})
	t.Run("post-apply listener loss restores previous", func(t *testing.T) {
		b, f, _, l := newTestBackend(t)
		p1 := stageTestPlan(t, b, f, testDesired(1))
		applyTestPlan(t, b, f, p1)
		p2 := stageTestPlan(t, b, f, testDesired(2))
		l.fn = func(call, port int) (ListenerReadiness, error) {
			if call == 1 {
				return readyReadiness(port, "snap-1"), nil
			}
			return notReadyReadiness(port, "injected-loss"), nil
		}
		_, err := b.Apply(ctx, p2)
		requireCode(t, err, vmerrors.CodeTProxyUnavailable)
		l.fn = nil
		l.ready = true
		st, err := b.Status(ctx)
		if err != nil || st.Mismatch || st.Generation != 1 {
			t.Fatalf("previous generation not restored after listener loss: %+v err=%v", st, err)
		}
	})
	t.Run("failed initial cleanup enters emergency and Remove recovers", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		f.failNftApply = true
		f.failRouteDel = true
		p := stageTestPlan(t, b, f, testDesired(1))
		_, err := b.Apply(ctx, p)
		requireCode(t, err, vmerrors.CodePolicyEmergency)
		st, err := b.Status(ctx)
		if err != nil || !st.Emergency || !st.Mismatch {
			t.Fatalf("expected emergency status: %+v err=%v", st, err)
		}
		// Apply is blocked until explicit recovery.
		_, err = b.Apply(ctx, p)
		requireCode(t, err, vmerrors.CodePolicyEmergency)
		// Remove is explicit recovery and can remove positively owned residual routing.
		f.failRouteDel = false
		if err := b.Remove(ctx); err != nil {
			t.Fatalf("Remove after emergency: %v", err)
		}
		st, err = b.Status(ctx)
		if err != nil || st.Present || st.Emergency || st.Mismatch || len(f.rules) != 0 || len(f.routes) != 0 {
			t.Fatalf("state not clean after emergency Remove: status=%+v err=%v rules=%d routes=%d", st, err, len(f.rules), len(f.routes))
		}
	})
	t.Run("previous restore failure enters emergency", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		p1 := stageTestPlan(t, b, f, testDesired(1))
		applyTestPlan(t, b, f, p1)
		p2 := stageTestPlan(t, b, f, testDesired(2))
		f.afterNftApply = func(fr *fakeRunner) {
			fr.afterNftApply = nil
			fr.mutateOwnTable(func(entries []any) []any {
				// Corrupt generation while keeping owner prefix.
				out := append([]any(nil), entries...)
				if len(out) > 0 {
					if t, ok := out[0].(map[string]any)["table"]; ok {
						t.(map[string]any)["comment"] = ownerComment(99)
					}
				}
				return out
			})
			fr.failNftApply = true
		}
		_, err := b.Apply(ctx, p2)
		requireCode(t, err, vmerrors.CodePolicyEmergency)
		if b.emergency == nil {
			t.Fatal("emergency state not recorded")
		}
		st, err := b.Status(ctx)
		if err != nil || !st.Emergency || !st.Mismatch {
			t.Fatalf("expected emergency status: %+v err=%v", st, err)
		}
	})
}

func TestRollbackSuccessAndFailure(t *testing.T) {
	ctx := context.Background()
	t.Run("successful rollback verifies previous generation", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		p1 := stageTestPlan(t, b, f, testDesired(1))
		a1 := applyTestPlan(t, b, f, p1)
		p2 := stageTestPlan(t, b, f, testDesired(2))
		applyTestPlan(t, b, f, p2)
		if err := b.Rollback(ctx, a1); err != nil {
			t.Fatalf("Rollback: %v", err)
		}
		st, err := b.Status(ctx)
		if err != nil || st.Mismatch || st.Generation != 1 || st.ExpectedGeneration != 1 || len(f.rules) != 1 || len(f.routes) != 1 {
			t.Fatalf("rollback readback mismatch: %+v err=%v rules=%d routes=%d", st, err, len(f.rules), len(f.routes))
		}
		mutBefore := f.countExact("nft", "-f", "-")
		if err := b.Rollback(ctx, a1); err != nil {
			t.Fatalf("repeated Rollback: %v", err)
		}
		if f.countExact("nft", "-f", "-") != mutBefore {
			t.Fatal("repeated Rollback mutated healthy state")
		}
	})
	t.Run("failed rollback enters emergency and preserves current resources", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		p1 := stageTestPlan(t, b, f, testDesired(1))
		a1 := applyTestPlan(t, b, f, p1)
		p2 := stageTestPlan(t, b, f, testDesired(2))
		applyTestPlan(t, b, f, p2)
		f.failNftApply = true
		err := b.Rollback(ctx, a1)
		requireCode(t, err, vmerrors.CodePolicyEmergency)
		st, err := b.Status(ctx)
		if err != nil || !st.Emergency || !st.Mismatch {
			t.Fatalf("failed rollback did not report emergency: %+v err=%v", st, err)
		}
		if f.ownEntries == nil || len(f.rules) != 1 || len(f.routes) != 1 {
			t.Fatal("protective resources were removed on failed rollback")
		}
		// Further Apply/Rollback are refused; explicit Remove recovers.
		_, err = b.Apply(ctx, p2)
		requireCode(t, err, vmerrors.CodePolicyEmergency)
		if err := b.Remove(ctx); err != nil {
			t.Fatalf("Remove after failed rollback: %v", err)
		}
		st, err = b.Status(ctx)
		if err != nil || st.Present || st.Emergency || st.Mismatch {
			t.Fatalf("state not clean after recovery: %+v err=%v", st, err)
		}
	})
	t.Run("listener loss before rollback enters emergency", func(t *testing.T) {
		b, f, _, l := newTestBackend(t)
		p1 := stageTestPlan(t, b, f, testDesired(1))
		a1 := applyTestPlan(t, b, f, p1)
		p2 := stageTestPlan(t, b, f, testDesired(2))
		applyTestPlan(t, b, f, p2)
		l.ready = false
		err := b.Rollback(ctx, a1)
		requireCode(t, err, vmerrors.CodePolicyEmergency)
		if b.emergency == nil || f.ownEntries == nil {
			t.Fatal("rollback failure did not preserve emergency state/resources")
		}
	})
}

func TestRemoveOwnershipOrderAndIdempotency(t *testing.T) {
	ctx := context.Background()
	t.Run("safe order and foreign preservation", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		p := stageTestPlan(t, b, f, testDesired(1))
		applyTestPlan(t, b, f, p)
		// Add a foreign table and foreign ip rule outside the project identity.
		f.foreignEntries = []any{
			map[string]any{"table": map[string]any{"family": "inet", "name": "foreign_keep", "handle": 90}},
			map[string]any{"chain": map[string]any{"family": "inet", "table": "foreign_keep", "name": "input", "type": "filter", "hook": "input", "prio": 10, "policy": "accept", "handle": 90}},
		}
		f.rules = append(f.rules, "100:\tfrom all fwmark 0x2000 lookup 200")
		callsBefore := len(f.recorded())
		if err := b.Remove(ctx); err != nil {
			t.Fatalf("Remove: %v", err)
		}
		var order []string
		for _, c := range f.recorded()[callsBefore:] {
			joined := strings.Join(c.Args, " ")
			switch {
			case c.Name == "nft" && joined == "delete table inet vpnmanager":
				order = append(order, "nft")
			case c.Name == "ip" && strings.HasPrefix(joined, "-4 rule del"):
				order = append(order, "rule")
			case c.Name == "ip" && strings.HasPrefix(joined, "-4 route del"):
				order = append(order, "route")
			}
		}
		if strings.Join(order, ",") != "nft,rule,route" {
			t.Fatalf("removal order = %v, want nft,rule,route", order)
		}
		if f.ownEntries != nil || len(f.rules) != 1 || len(f.routes) != 0 {
			t.Fatalf("owned resources not removed cleanly: table=%v rules=%v routes=%v", f.ownEntries != nil, f.rules, f.routes)
		}
		if len(f.foreignEntries) != 2 {
			t.Fatal("foreign nftables resources were removed")
		}
		st, err := b.Status(ctx)
		if err != nil || st.Present || st.Owned || st.Mismatch {
			// The foreign ip rule 0x2000/table 200 is not a project conflict;
			// project state itself must be absent and clean.
			t.Fatalf("unexpected status after Remove: %+v err=%v", st, err)
		}
		// Repeated Remove is idempotent and performs no mutation.
		mutBefore := len(f.recorded())
		if err := b.Remove(ctx); err != nil {
			t.Fatalf("repeated Remove: %v", err)
		}
		for _, c := range f.recorded()[mutBefore:] {
			joined := strings.Join(c.Args, " ")
			if strings.Contains(joined, " add ") || strings.Contains(joined, " del ") || strings.Contains(joined, "delete") || joined == "-f -" {
				t.Fatalf("repeated Remove mutated state: %s %s", c.Name, joined)
			}
		}
	})
	t.Run("foreign table refused without deletion", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		f.setOwnTableForeign()
		err := b.Remove(ctx)
		requireCode(t, err, vmerrors.CodeTableBusy)
		if f.countCalls("nft", "delete") != 0 || f.countCalls("ip", "del") != 0 {
			t.Fatal("Remove touched foreign resources")
		}
	})
	t.Run("foreign ip rule mark refused before deletion", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		p := stageTestPlan(t, b, f, testDesired(1))
		applyTestPlan(t, b, f, p)
		f.rules = append(f.rules, "99:\tfrom all fwmark 0x1000 lookup 100")
		err := b.Remove(ctx)
		requireCode(t, err, vmerrors.CodeMarkBusy)
		if f.countCalls("nft", "delete") != 0 || f.countCalls("ip", "del") != 0 {
			t.Fatal("Remove proceeded despite ambiguous/foreign mark state")
		}
		if f.ownEntries == nil {
			t.Fatal("policy table was deleted before conflict refusal")
		}
	})
	t.Run("duplicate exact rule refused", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		p := stageTestPlan(t, b, f, testDesired(1))
		applyTestPlan(t, b, f, p)
		f.rules = append(f.rules, "32764:\tfrom all fwmark 0x1000 lookup 1000")
		err := b.Remove(ctx)
		requireCode(t, err, vmerrors.CodeMarkBusy)
		if f.countCalls("nft", "delete") != 0 || f.countCalls("ip", "del") != 0 {
			t.Fatal("Remove acted on duplicate exact rule")
		}
	})
	t.Run("rule delete failure is explicit residual", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		p := stageTestPlan(t, b, f, testDesired(1))
		applyTestPlan(t, b, f, p)
		f.failRuleDel = true
		err := b.Remove(ctx)
		requireCode(t, err, vmerrors.CodeRule)
		st, err := b.Status(ctx)
		if err != nil || !st.Mismatch {
			t.Fatalf("expected mismatch after partial Remove: %+v err=%v", st, err)
		}
		if len(f.routes) != 1 {
			t.Fatal("route removed despite failed ip rule deletion")
		}
	})
}

func TestStatusReadOnlyMismatchDetection(t *testing.T) {
	ctx := context.Background()
	t.Run("all healthy", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		p := stageTestPlan(t, b, f, testDesired(1))
		applyTestPlan(t, b, f, p)
		before := len(f.recorded())
		st, err := b.Status(ctx)
		if err != nil || st.Mismatch || !st.Present || !st.Owned || !st.ListenerReady {
			t.Fatalf("unexpected healthy status: %+v err=%v", st, err)
		}
		for _, c := range f.recorded()[before:] {
			joined := strings.Join(c.Args, " ")
			if c.Name == "nft" && joined != "-j list ruleset" {
				t.Fatalf("Status executed non-read-only nft command: %s", joined)
			}
			if c.Name == "ip" && joined != "-4 rule show" && joined != "-4 route show table 1000" {
				t.Fatalf("Status executed non-read-only ip command: %s", joined)
			}
		}
	})
	t.Run("owned fw4 admission rule is not a foreign mark conflict", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		f.fw4Admission = true
		p := stageTestPlan(t, b, f, testDesired(1))
		applyTestPlan(t, b, f, p)
		st, err := b.Status(ctx)
		if err != nil || st.Mismatch || !st.Present || !st.Owned || !st.ListenerReady {
			t.Fatalf("unexpected status with owned fw4 admission rule: %+v err=%v", st, err)
		}
		for _, d := range st.Details {
			if strings.Contains(d, "fwmark 0x1000") {
				t.Fatalf("owned fw4 admission rule reported as foreign: %q", d)
			}
		}
	})
	t.Run("external table deletion detected without repair", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		p := stageTestPlan(t, b, f, testDesired(1))
		applyTestPlan(t, b, f, p)
		f.ownEntries = nil
		st, err := b.Status(ctx)
		if err != nil || !st.Mismatch || st.Present || st.Owned {
			t.Fatalf("missing table not detected: %+v err=%v", st, err)
		}
		if f.ownEntries != nil {
			t.Fatal("Status repaired kernel state")
		}
	})
	t.Run("external rule deletion detected without repair", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		p := stageTestPlan(t, b, f, testDesired(1))
		applyTestPlan(t, b, f, p)
		f.rules = nil
		st, err := b.Status(ctx)
		if err != nil || !st.Mismatch {
			t.Fatalf("missing ip rule not detected: %+v err=%v", st, err)
		}
		if len(f.rules) != 0 {
			t.Fatal("Status repaired ip rule")
		}
	})
	t.Run("external route deletion detected without repair", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		p := stageTestPlan(t, b, f, testDesired(1))
		applyTestPlan(t, b, f, p)
		f.routes = nil
		st, err := b.Status(ctx)
		if err != nil || !st.Mismatch {
			t.Fatalf("missing route not detected: %+v err=%v", st, err)
		}
		if len(f.routes) != 0 {
			t.Fatal("Status repaired route")
		}
	})
	t.Run("generation mismatch detected", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		p := stageTestPlan(t, b, f, testDesired(1))
		applyTestPlan(t, b, f, p)
		f.mutateOwnTable(func(entries []any) []any {
			if len(entries) > 0 {
				if tbl, ok := entries[0].(map[string]any)["table"]; ok {
					tbl.(map[string]any)["comment"] = ownerComment(42)
				}
			}
			return entries
		})
		st, err := b.Status(ctx)
		if err != nil || !st.Mismatch || st.Generation != 42 || st.ExpectedGeneration != 1 {
			t.Fatalf("generation mismatch not detected: %+v err=%v", st, err)
		}
	})
	t.Run("external rule modification detected", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		p := stageTestPlan(t, b, f, testDesired(1))
		applyTestPlan(t, b, f, p)
		f.mutateOwnTable(func(entries []any) []any {
			for _, e := range entries {
				r, ok := e.(map[string]any)["rule"]
				if !ok {
					continue
				}
				rm := r.(map[string]any)
				if rm["chain"] == chainTProxyTCP {
					rm["expr"] = []any{map[string]any{"drop": nil}}
					break
				}
			}
			return entries
		})
		st, err := b.Status(ctx)
		if err != nil || !st.Mismatch {
			t.Fatalf("rule modification not detected: %+v err=%v", st, err)
		}
	})
	t.Run("listener loss detected", func(t *testing.T) {
		b, f, _, l := newTestBackend(t)
		p := stageTestPlan(t, b, f, testDesired(1))
		applyTestPlan(t, b, f, p)
		l.ready = false
		st, err := b.Status(ctx)
		if err != nil || !st.Mismatch || st.ListenerReady {
			t.Fatalf("listener loss not detected: %+v err=%v", st, err)
		}
	})
	t.Run("foreign table and resources detected", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		f.setOwnTableForeign()
		st, err := b.Status(ctx)
		if err != nil || !st.Mismatch || !st.Present || st.Owned {
			t.Fatalf("foreign table not reported: %+v err=%v", st, err)
		}
		b2, f3, _, _ := newTestBackend(t)
		f3.foreignHook = true
		f3.foreignMark = true
		st2, err := b2.Status(ctx)
		if err != nil || !st2.Mismatch || len(st2.Details) < 2 {
			t.Fatalf("foreign nft resources not reported: %+v err=%v", st2, err)
		}
	})
}

func TestPlanPrecedenceAndDNSExclusion(t *testing.T) {
	// Test script structure directly for all approved precedence rules.
	b, f, _, _ := newTestBackend(t)
	d := Desired{
		Mode:         ModeCapture,
		Generation:   3,
		UDPPorts:     []PortRange{{From: 443, To: 443}, {From: 6000, To: 6005}, {From: 6006, To: 6010}},
		AlwaysDirect: []string{"aa:bb:cc:dd:ee:ff"},
		ProxyMACs:    []string{"02:00:00:00:00:02"},
		TProxyPort:   19090,
	}
	p := stageTestPlan(t, b, f, d)
	script := p.exec.script
	// D-56 order: exclusions, saved connection class, legacy DIRECT, then
	// current classification (Always DIRECT before every interception path).
	savedDirect := strings.Index(script, "ct mark & 0x30000000 == 0x10000000 return")
	savedTCP := strings.Index(script, "ct mark & 0x30000000 == 0x20000000 meta l4proto tcp goto tproxy_tcp")
	savedUDP := strings.Index(script, "ct mark & 0x30000000 == 0x20000000 meta l4proto udp goto tproxy_udp")
	savedProxyDrop := strings.Index(script, "ct mark & 0x30000000 == 0x20000000 drop")
	savedBlock := strings.Index(script, "ct mark & 0x30000000 == 0x30000000 drop")
	legacy := strings.Index(script, "ct state established ct mark set ct mark & 0xcfffffff | 0x10000000 return")
	always := strings.Index(script, "ether saddr @always_direct ct mark set ct mark & 0xcfffffff | 0x10000000 return")
	scope := strings.Index(script, "ether saddr != @proxy_clients ct mark set ct mark & 0xcfffffff | 0x10000000 return")
	udpAllow := strings.Index(script, "udp dport @udp_allow ct mark set ct mark & 0xcfffffff | 0x20000000 goto tproxy_udp")
	tcp := strings.Index(script, "meta l4proto tcp ct mark set ct mark & 0xcfffffff | 0x20000000 goto tproxy_tcp")
	dnsUDP := strings.Index(script, "udp dport 53 return")
	dnsTCP := strings.Index(script, "tcp dport 53 return")
	udpDefault := strings.Index(script, "meta l4proto udp ct mark set ct mark & 0xcfffffff | 0x10000000 return")
	invalidState := strings.Index(script, "ct state invalid drop")
	untrackedState := strings.Index(script, "ct state untracked drop")
	if !(dnsUDP >= 0 && dnsTCP > dnsUDP && invalidState > dnsTCP && untrackedState > invalidState && savedDirect > untrackedState && savedTCP > savedDirect && savedUDP > savedTCP && savedProxyDrop > savedUDP && savedBlock > savedProxyDrop && legacy > savedBlock) {
		t.Fatalf("connection-affinity precedence not encoded:\n%s", script)
	}
	if !(always > legacy && always < scope && scope < udpAllow && udpAllow < udpDefault && udpDefault < tcp) {
		t.Fatalf("Always DIRECT/UDP/TCP precedence not encoded:\n%s", script)
	}
	if !strings.Contains(script, "elements = { 443, 6000-6010 }") {
		t.Fatalf("normalized UDP allowlist missing: %s", script)
	}
	if !strings.Contains(script, "meta l4proto tcp tproxy ip to 127.0.0.1:19090 meta mark set 0x1000 accept") ||
		!strings.Contains(script, "meta l4proto udp tproxy ip to 127.0.0.1:19090 meta mark set 0x1000 accept") {
		t.Fatalf("mark/port TPROXY statements missing:\n%s", script)
	}
	if strings.Count(script, "\t\tdrop\n") != 2 {
		t.Fatalf("expected exactly two terminal drop rules, got script:\n%s", script)
	}
	if strings.Count(script, " drop\n") != 4 {
		t.Fatalf("expected four named drop statements (invalid, untracked, 2 saved-class), got script:\n%s", script)
	}
}

func mutatingCall(c Command) bool {
	joined := strings.Join(c.Args, " ")
	if c.Name == "nft" && (joined == "-f -" || strings.HasPrefix(joined, "delete ")) {
		return true
	}
	if c.Name == "ip" && (strings.Contains(joined, " add ") || strings.Contains(joined, " del ")) {
		return true
	}
	return false
}

func requireNoKernelMutationSince(t *testing.T, f *fakeRunner, since int) {
	t.Helper()
	for _, c := range f.recorded()[since:] {
		if mutatingCall(c) {
			t.Fatalf("unexpected kernel mutation: %s %s", c.Name, strings.Join(c.Args, " "))
		}
	}
}

func requireReadOnlyCallsSince(t *testing.T, f *fakeRunner, since int) {
	t.Helper()
	for _, c := range f.recorded()[since:] {
		joined := strings.Join(c.Args, " ")
		switch {
		case c.Name == "nft" && joined == "-j list ruleset":
		case c.Name == "ip" && (joined == "-4 rule show" || joined == "-4 route show table 1000"):
		default:
			t.Fatalf("Status or verification executed a non-read-only command: %s %s", c.Name, joined)
		}
	}
}

func TestRollbackRequiresPreviouslyAppliedGeneration(t *testing.T) {
	b, f, _, _ := newTestBackend(t)
	ctx := context.Background()
	p1 := stageTestPlan(t, b, f, testDesired(1))
	a1 := applyTestPlan(t, b, f, p1)
	p2 := stageTestPlan(t, b, f, testDesired(2)) // staged only, never applied
	p3 := stageTestPlan(t, b, f, testDesired(3))
	a3 := applyTestPlan(t, b, f, p3)
	if a3.Generation != 3 || b.applied == nil || b.applied.applied.Generation != 3 {
		t.Fatalf("precondition: expected applied generation 3, got %+v", a3)
	}
	since := len(f.recorded())

	assertUnchanged := func(t *testing.T, wantGen uint64) {
		t.Helper()
		if b.applied == nil || b.applied.applied.Generation != wantGen {
			t.Fatalf("applied generation changed after rejected rollback: %+v", b.applied)
		}
		st, err := b.Status(ctx)
		if err != nil || st.Mismatch || st.Generation != wantGen || st.ExpectedGeneration != wantGen {
			t.Fatalf("kernel state changed after rejected rollback: %+v err=%v", st, err)
		}
	}

	t.Run("staged-only plan", func(t *testing.T) {
		stagedOnly := Applied{Plan: p2, Table: TableRef, Rules: p2.Rules, Generation: 2, AppliedAt: a3.AppliedAt}
		err := b.Rollback(ctx, stagedOnly)
		requireCode(t, err, vmerrors.CodeInvalidState)
		assertUnchanged(t, 3)
	})
	t.Run("unknown plan", func(t *testing.T) {
		unknown := Applied{Plan: Plan{PlanID: "not-staged", Generation: 1}, Table: TableRef, Generation: 1}
		err := b.Rollback(ctx, unknown)
		requireCode(t, err, vmerrors.CodeInvalidArgument)
		assertUnchanged(t, 3)
	})
	t.Run("modified plan identity", func(t *testing.T) {
		mod := a1
		mod.Plan.PlanID = "substituted-plan"
		err := b.Rollback(ctx, mod)
		requireCode(t, err, vmerrors.CodeInvalidArgument)
		assertUnchanged(t, 3)
	})
	t.Run("mismatched Applied.Generation", func(t *testing.T) {
		mod := a1
		mod.Generation = 2
		err := b.Rollback(ctx, mod)
		requireCode(t, err, vmerrors.CodeInvalidArgument)
		assertUnchanged(t, 3)
	})
	t.Run("substituted Applied record fields", func(t *testing.T) {
		mod := a1
		mod.Table = "inet foreign"
		err := b.Rollback(ctx, mod)
		requireCode(t, err, vmerrors.CodeInvalidArgument)
		assertUnchanged(t, 3)
	})
	t.Run("substituted Applied timestamp", func(t *testing.T) {
		mod := a1
		mod.Rules++
		err := b.Rollback(ctx, mod)
		requireCode(t, err, vmerrors.CodeInvalidArgument)
		assertUnchanged(t, 3)
	})
	t.Run("modified generation metadata", func(t *testing.T) {
		mod := a1
		mod.Generation = 9
		mod.Plan.Generation = 9
		mod.Plan.Desired.Generation = 9
		err := b.Rollback(ctx, mod)
		requireCode(t, err, vmerrors.CodeInvalidArgument)
		assertUnchanged(t, 3)
	})
	requireNoKernelMutationSince(t, f, since)

	t.Run("valid previously applied generation", func(t *testing.T) {
		if err := b.Rollback(ctx, a1); err != nil {
			t.Fatalf("Rollback to applied generation 1: %v", err)
		}
		st, err := b.Status(ctx)
		if err != nil || st.Mismatch || st.Generation != 1 || st.ExpectedGeneration != 1 {
			t.Fatalf("valid rollback readback mismatch: %+v err=%v", st, err)
		}
	})
}

func TestBoundedAppliedGenerationHistory(t *testing.T) {
	b, f, _, _ := newTestBackend(t)
	ctx := context.Background()

	const appliedCount = 40
	applied := make(map[uint64]Applied, appliedCount)
	for gen := uint64(1); gen <= appliedCount; gen++ {
		p := stageTestPlan(t, b, f, testDesired(gen))
		applied[gen] = applyTestPlan(t, b, f, p)
		if len(b.appliedGenerations) > maxAppliedHistory {
			t.Fatalf("applied history grew beyond bound after generation %d: %d > %d", gen, len(b.appliedGenerations), maxAppliedHistory)
		}
	}
	if len(b.appliedGenerations) != maxAppliedHistory {
		t.Fatalf("applied history size = %d, want bounded %d", len(b.appliedGenerations), maxAppliedHistory)
	}
	if len(b.knownPlans) > maxRememberedPlans {
		t.Fatalf("knownPlans size = %d, want bounded %d", len(b.knownPlans), maxRememberedPlans)
	}
	if _, ok := b.appliedGenerations[appliedCount]; !ok {
		t.Fatalf("current generation %d is missing from applied history", appliedCount)
	}
	if _, ok := b.appliedGenerations[appliedCount-1]; !ok {
		t.Fatalf("immediately previous generation %d is missing from applied history", appliedCount-1)
	}
	for _, expired := range []uint64{1, appliedCount - 2} {
		if _, ok := b.appliedGenerations[expired]; ok {
			t.Fatalf("expired generation %d is still retained in applied history", expired)
		}
	}
	if b.applied == nil || b.applied.applied.Generation != appliedCount {
		t.Fatalf("current applied generation = %+v, want %d", b.applied, appliedCount)
	}

	t.Run("current generation remains valid", func(t *testing.T) {
		before := len(f.recorded())
		if err := b.Rollback(ctx, applied[appliedCount]); err != nil {
			t.Fatalf("Rollback to current generation %d: %v", appliedCount, err)
		}
		requireNoKernelMutationSince(t, f, before)
		st, err := b.Status(ctx)
		if err != nil || st.Mismatch || st.Generation != appliedCount || st.ExpectedGeneration != appliedCount {
			t.Fatalf("current generation status mismatch: %+v err=%v", st, err)
		}
	})

	t.Run("expired generation rejected without kernel mutation", func(t *testing.T) {
		expired := uint64(appliedCount - 2)
		before := len(f.recorded())
		err := b.Rollback(ctx, applied[expired])
		requireCode(t, err, vmerrors.CodeInvalidState)
		requireNoKernelMutationSince(t, f, before)
		if b.applied == nil || b.applied.applied.Generation != appliedCount {
			t.Fatalf("rejected expired rollback changed current generation: %+v", b.applied)
		}
		st, err := b.Status(ctx)
		if err != nil || st.Mismatch || st.Generation != appliedCount || st.ExpectedGeneration != appliedCount {
			t.Fatalf("rejected expired rollback changed kernel state: %+v err=%v", st, err)
		}
	})

	t.Run("retained previous generation rollback succeeds", func(t *testing.T) {
		previous := uint64(appliedCount - 1)
		if err := b.Rollback(ctx, applied[previous]); err != nil {
			t.Fatalf("Rollback to retained previous generation %d: %v", previous, err)
		}
		if len(b.appliedGenerations) > maxAppliedHistory {
			t.Fatalf("applied history exceeded bound after rollback: %d", len(b.appliedGenerations))
		}
		st, err := b.Status(ctx)
		if err != nil || st.Mismatch || st.Generation != previous || st.ExpectedGeneration != previous {
			t.Fatalf("rollback readback mismatch for generation %d: %+v err=%v", previous, st, err)
		}
	})

	t.Run("Remove clears bounded history", func(t *testing.T) {
		if err := b.Remove(ctx); err != nil {
			t.Fatalf("Remove: %v", err)
		}
		if len(b.appliedGenerations) != 0 || b.applied != nil {
			t.Fatalf("Remove did not clear applied history: history=%d applied=%v", len(b.appliedGenerations), b.applied != nil)
		}
		before := len(f.recorded())
		err := b.Rollback(ctx, applied[appliedCount-1])
		requireCode(t, err, vmerrors.CodeInvalidState)
		requireNoKernelMutationSince(t, f, before)
		if len(b.appliedGenerations) != 0 {
			t.Fatalf("rejected rollback after Remove repopulated history: %d", len(b.appliedGenerations))
		}
	})
}

func TestCriticalCapabilityRevalidation(t *testing.T) {
	ctx := context.Background()
	t.Run("apply succeeds with approved capabilities", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		p := stageTestPlan(t, b, f, testDesired(1))
		applyTestPlan(t, b, f, p)
		st, err := b.Status(ctx)
		if err != nil || st.Mismatch || !st.Present || !st.Owned || !st.ListenerReady {
			t.Fatalf("approved capabilities produced unhealthy status: %+v err=%v", st, err)
		}
	})

	for _, tc := range []struct {
		name   string
		mutate func(*fakeHostProbe)
		want   string
	}{
		{"Flow Offload software enabled after Apply", func(h *fakeHostProbe) { h.flowSW = true }, "Flow Offload is enabled"},
		{"Flow Offload hardware enabled after Apply", func(h *fakeHostProbe) { h.flowHW = true }, "Flow Offload is enabled"},
		{"br_netfilter enabled after Apply", func(h *fakeHostProbe) { h.bridgePresent = true; h.bridgeEnabled = true }, "br_netfilter"},
		{"Flow Offload probe unreadable after Apply", func(h *fakeHostProbe) { h.flowErr = errors.New("permission denied") }, "Flow Offload configuration probe failed"},
		{"br_netfilter probe unreadable after Apply", func(h *fakeHostProbe) { h.bridgeErr = errors.New("input/output error") }, "br_netfilter probe failed"},
		{"br-lan probe unreadable after Apply", func(h *fakeHostProbe) { h.ifaceErr = errors.New("permission denied") }, "probe failed"},
		{"br-lan disappears after Apply", func(h *fakeHostProbe) { h.brlanExists = false }, "interface br-lan must exist and be a bridge"},
		{"br-lan stops being a bridge after Apply", func(h *fakeHostProbe) { h.brlanBridge = false }, "interface br-lan must exist and be a bridge"},
	} {
		t.Run("Status detects: "+tc.name, func(t *testing.T) {
			b, f, h, _ := newTestBackend(t)
			p := stageTestPlan(t, b, f, testDesired(1))
			applyTestPlan(t, b, f, p)
			tc.mutate(h)
			before := len(f.recorded())
			st, err := b.Status(ctx)
			if err != nil {
				t.Fatalf("Status returned transport error instead of mismatch: %v", err)
			}
			if !st.Mismatch {
				t.Fatalf("Status did not detect platform capability mismatch: %+v", st)
			}
			found := false
			for _, d := range st.Details {
				if strings.Contains(d, tc.want) {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("Status details %v do not contain %q", st.Details, tc.want)
			}
			requireReadOnlyCallsSince(t, f, before)
		})
	}

	t.Run("Status detects nftables flowtable after Apply without repair", func(t *testing.T) {
		b, f, _, _ := newTestBackend(t)
		p := stageTestPlan(t, b, f, testDesired(1))
		applyTestPlan(t, b, f, p)
		f.flowtable = true
		before := len(f.recorded())
		st, err := b.Status(ctx)
		if err != nil || !st.Mismatch {
			t.Fatalf("flowtable mismatch not detected: %+v err=%v", st, err)
		}
		found := false
		for _, d := range st.Details {
			if strings.Contains(d, "flowtable") {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("Status details %v do not mention flowtable", st.Details)
		}
		requireReadOnlyCallsSince(t, f, before)
		if !f.flowtable {
			t.Fatal("Status removed the foreign flowtable configuration")
		}
	})

	for _, tc := range []struct {
		name   string
		mutate func(*fakeHostProbe)
		want   string
	}{
		{"Flow Offload enabled between Stage and Apply", func(h *fakeHostProbe) { h.flowHW = true }, "Flow Offload is enabled"},
		{"br_netfilter enabled between Stage and Apply", func(h *fakeHostProbe) { h.bridgeEnabled = true }, "br_netfilter"},
		{"capability probe unreadable between Stage and Apply", func(h *fakeHostProbe) { h.bridgeErr = errors.New("permission denied") }, "br_netfilter probe failed"},
		{"Flow Offload malformed UCI between Stage and Apply", func(h *fakeHostProbe) { h.flowErr = errors.New("malformed UCI boolean value") }, "Flow Offload configuration probe failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, f, h, _ := newTestBackend(t)
			p := stageTestPlan(t, b, f, testDesired(1))
			tc.mutate(h)
			since := len(f.recorded())
			_, err := b.Apply(ctx, p)
			requireCode(t, err, vmerrors.CodeCapability)
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Apply error %q does not report %q", err.Error(), tc.want)
			}
			requireNoKernelMutationSince(t, f, since)
			if b.applied != nil || f.ownEntries != nil || len(f.rules) != 0 || len(f.routes) != 0 {
				t.Fatalf("Apply published or created resources after capability refusal: applied=%v table=%v rules=%d routes=%d",
					b.applied != nil, f.ownEntries != nil, len(f.rules), len(f.routes))
			}
		})
	}

	for _, tc := range []struct {
		name   string
		mutate func(*fakeRunner, *fakeHostProbe)
		want   string
	}{
		{"Flow Offload enabled during Apply", func(_ *fakeRunner, h *fakeHostProbe) { h.flowSW = true }, "Flow Offload is enabled"},
		{"br-lan disappears during Apply", func(_ *fakeRunner, h *fakeHostProbe) { h.brlanExists = false }, "interface br-lan must exist and be a bridge"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, f, h, _ := newTestBackend(t)
			f.afterNftApply = func(fr *fakeRunner) {
				fr.afterNftApply = nil
				tc.mutate(fr, h)
			}
			p := stageTestPlan(t, b, f, testDesired(1))
			_, err := b.Apply(ctx, p)
			requireCode(t, err, vmerrors.CodeCapability)
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Apply error %q does not report %q", err.Error(), tc.want)
			}
			if b.applied != nil {
				t.Fatalf("ACTIVE/Applied was published after post-install capability mismatch: %+v", b.applied.applied)
			}
			if f.ownEntries != nil || len(f.rules) != 0 || len(f.routes) != 0 {
				t.Fatalf("failed initial apply left resources: table=%v rules=%d routes=%d", f.ownEntries != nil, len(f.rules), len(f.routes))
			}
			st, err := b.Status(ctx)
			if err != nil || !st.Mismatch {
				t.Fatalf("Status did not report the post-Apply platform mismatch: %+v err=%v", st, err)
			}
		})
	}
}

func TestConcurrentStageAndStatusRace(t *testing.T) {
	b, f, _, _ := newTestBackend(t)
	p := stageTestPlan(t, b, f, testDesired(1))
	applyTestPlan(t, b, f, p)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := b.Status(context.Background()); err != nil {
				t.Errorf("Status: %v", err)
			}
		}()
	}
	wg.Wait()
}
