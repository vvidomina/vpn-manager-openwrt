package policy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

type recordedCommand struct {
	cmd Command
}

type fakeRunner struct {
	mu    sync.Mutex
	calls []Command

	missingTools map[string]bool

	planScripts    map[string]*executionPlan
	ownEntries     []any
	foreignEntries []any
	rules          []string
	routes         []string

	fw4Drop          bool
	fw4Admission     bool
	fw4LateAdmission bool
	flowtable        bool
	foreignHook      bool
	foreignMark      bool
	foreignCtMark    bool
	failListRuleset  bool
	failNftCheck     bool
	failNftApply     bool
	failNftDelete    bool
	failRouteAdd     bool
	failRouteDel     bool
	failRuleAdd      bool
	failRuleDel      bool
	failRuleShow     bool
	failRouteShow    bool
	failRuleShowText string

	afterNftApply  func(*fakeRunner)
	beforeRuleAdd  func(*fakeRunner)
	beforeNftApply func(*fakeRunner)
}

func newFakeRunner() *fakeRunner {
	return &fakeRunner{
		missingTools: map[string]bool{},
		planScripts:  map[string]*executionPlan{},
	}
}

func (f *fakeRunner) registerPlan(plan Plan) {
	if plan.exec == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.planScripts[plan.exec.script] = plan.exec
}

func (f *fakeRunner) registerExecutionPlan(ep *executionPlan) {
	if ep == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.planScripts[ep.script] = ep
}

func (f *fakeRunner) LookPath(name string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.missingTools[name] {
		return "", fmt.Errorf("exec: %q: executable file not found in $PATH", name)
	}
	return "/usr/bin/" + name, nil
}

func (f *fakeRunner) recorded() []Command {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]Command, len(f.calls))
	copy(out, f.calls)
	return out
}

func (f *fakeRunner) record(cmd Command) {
	f.calls = append(f.calls, cmd)
}

func fakeErr(msg string) ([]byte, []byte, error) {
	return nil, []byte(msg), errors.New("exit status 1")
}

func (f *fakeRunner) Run(_ context.Context, cmd Command) ([]byte, []byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record(cmd)
	switch cmd.Name {
	case "nft":
		return f.runNft(cmd)
	case "ip":
		return f.runIP(cmd)
	default:
		return fakeErr("unexpected command " + cmd.Name)
	}
}

func (f *fakeRunner) runNft(cmd Command) ([]byte, []byte, error) {
	args := strings.Join(cmd.Args, " ")
	switch args {
	case "-c -f -":
		if f.failNftCheck {
			return fakeErr("Error: injected nft check failure")
		}
		return nil, nil, nil
	case "-f -":
		if f.beforeNftApply != nil {
			f.beforeNftApply(f)
		}
		if f.failNftApply {
			return fakeErr("Error: injected nft apply failure")
		}
		batch := string(cmd.Stdin)
		script := batch
		if strings.HasPrefix(batch, "delete table inet vpnmanager\n") {
			script = strings.TrimPrefix(batch, "delete table inet vpnmanager\n")
		}
		ep := f.planScripts[script]
		if ep == nil {
			return fakeErr("fake nft: unregistered plan script")
		}
		f.ownEntries = entriesForExecutionPlan(ep)
		if f.afterNftApply != nil {
			f.afterNftApply(f)
		}
		return nil, nil, nil
	case "delete table inet vpnmanager":
		if f.failNftDelete {
			return fakeErr("Error: injected nft delete failure")
		}
		if f.ownEntries == nil {
			return fakeErr("Error: No such file or directory")
		}
		f.ownEntries = nil
		return nil, nil, nil
	case "-j list ruleset":
		if f.failListRuleset {
			return fakeErr("Error: injected nft list failure")
		}
		return f.rulesetJSON(), nil, nil
	default:
		return fakeErr("fake nft: unexpected arguments: " + args)
	}
}

func (f *fakeRunner) rulesetJSON() []byte {
	items := []any{map[string]any{"metainfo": map[string]any{"version": "1.0.9", "json_schema_version": 1}}}
	items = append(items, f.ownEntries...)
	items = append(items, f.foreignEntries...)
	if f.fw4Drop || f.fw4Admission {
		policy := "drop"
		items = append(items,
			map[string]any{"table": map[string]any{"family": "inet", "name": "fw4", "handle": 1}},
			map[string]any{"chain": map[string]any{"family": "inet", "table": "fw4", "name": "input", "type": "filter", "hook": "input", "prio": 0, "policy": policy, "handle": 1}},
			map[string]any{"rule": map[string]any{"family": "inet", "table": "fw4", "chain": "input", "handle": 2, "comment": "!fw4: Accept traffic from loopback", "expr": []any{
				map[string]any{"match": map[string]any{"op": "==", "left": map[string]any{"meta": map[string]any{"key": "iif"}}, "right": "lo"}},
				map[string]any{"accept": nil},
			}}},
		)
		if f.fw4Admission {
			admission := map[string]any{"rule": map[string]any{"family": "inet", "table": "fw4", "chain": "input", "handle": 3, "comment": Fw4AdmissionRuleComment, "expr": []any{
				map[string]any{"match": map[string]any{"op": "==", "left": map[string]any{"meta": map[string]any{"key": "mark"}}, "right": float64(FwMark)}},
				map[string]any{"match": map[string]any{"op": "==", "left": map[string]any{"meta": map[string]any{"key": "iifname"}}, "right": DefaultIngress}},
				map[string]any{"match": map[string]any{"op": "==", "left": map[string]any{"meta": map[string]any{"key": "l4proto"}}, "right": map[string]any{"set": []string{"tcp", "udp"}}}},
				map[string]any{"accept": nil},
			}}}
			blocking := map[string]any{"rule": map[string]any{"family": "inet", "table": "fw4", "chain": "input", "handle": 4, "comment": "!fw4: Handle inbound flows", "expr": []any{
				map[string]any{"vmap": map[string]any{"key": map[string]any{"ct": map[string]any{"key": "state"}}, "data": map[string]any{"set": []any{[]any{"invalid", map[string]any{"drop": nil}}}}}},
			}}}
			if f.fw4LateAdmission {
				items = append(items, blocking, admission)
			} else {
				items = append(items, admission, blocking)
			}
		} else if f.fw4Drop {
			items = append(items, map[string]any{"rule": map[string]any{"family": "inet", "table": "fw4", "chain": "input", "handle": 4, "expr": []any{map[string]any{"drop": nil}}}})
		}
	}
	if f.flowtable {
		items = append(items, map[string]any{"flowtable": map[string]any{
			"family": "inet", "table": "fw4", "name": "ft", "hook": "ingress",
			"flags": []string{"offload"}, "devices": []string{"br-lan"},
		}})
	}
	if f.foreignHook {
		items = append(items,
			map[string]any{"table": map[string]any{"family": "inet", "name": "foreign_hook", "handle": 20}},
			map[string]any{"chain": map[string]any{"family": "inet", "table": "foreign_hook", "name": "pre", "type": "filter", "hook": "prerouting", "prio": HookPriority, "policy": "accept", "handle": 20}},
		)
	}
	if f.foreignMark {
		items = append(items,
			map[string]any{"table": map[string]any{"family": "inet", "name": "foreign_mark", "handle": 21}},
			map[string]any{"chain": map[string]any{"family": "inet", "table": "foreign_mark", "name": "out", "type": "filter", "hook": "output", "prio": 0, "policy": "accept", "handle": 21}},
			map[string]any{"rule": map[string]any{"family": "inet", "table": "foreign_mark", "chain": "out", "handle": 21, "expr": []any{
				map[string]any{"mangle": map[string]any{"key": map[string]any{"meta": map[string]any{"key": "mark"}}, "value": float64(FwMark)}},
			}}},
		)
	}
	if f.foreignCtMark {
		items = append(items,
			map[string]any{"table": map[string]any{"family": "inet", "name": "foreign_ct", "handle": 22}},
			map[string]any{"chain": map[string]any{"family": "inet", "table": "foreign_ct", "name": "pre", "type": "filter", "hook": "prerouting", "prio": -140, "policy": "accept", "handle": 22}},
			map[string]any{"rule": map[string]any{"family": "inet", "table": "foreign_ct", "chain": "pre", "handle": 22, "expr": []any{
				map[string]any{"match": map[string]any{"op": "==", "left": map[string]any{"ct": map[string]any{"key": "mark"}}, "right": float64(ctMarkDirect)}},
				map[string]any{"return": nil},
			}}},
		)
	}
	b, _ := json.Marshal(map[string]any{"nftables": items})
	return b
}

func (f *fakeRunner) runIP(cmd Command) ([]byte, []byte, error) {
	args := strings.Join(cmd.Args, " ")
	switch args {
	case "-4 rule show":
		if f.failRuleShow {
			return fakeErr("Error: injected ip rule show failure")
		}
		lines := []string{"0:\tfrom all lookup local"}
		lines = append(lines, f.rules...)
		lines = append(lines, "32766:\tfrom all lookup main", "32767:\tfrom all lookup default")
		return []byte(strings.Join(lines, "\n") + "\n"), nil, nil
	case "-4 rule add fwmark 0x1000 lookup 1000":
		if f.beforeRuleAdd != nil {
			f.beforeRuleAdd(f)
		}
		if f.failRuleAdd {
			return fakeErr("Error: injected ip rule add failure")
		}
		f.rules = append(f.rules, "32765:\tfrom all fwmark 0x1000 lookup 1000")
		return nil, nil, nil
	case "-4 rule del fwmark 0x1000 lookup 1000":
		if f.failRuleDel {
			return fakeErr("Error: injected ip rule del failure")
		}
		for i, r := range f.rules {
			if strings.Contains(r, "fwmark 0x1000 lookup 1000") && strings.HasPrefix(strings.TrimSpace(strings.Split(r, ":")[1]), "from all fwmark 0x1000 lookup 1000") {
				f.rules = append(f.rules[:i], f.rules[i+1:]...)
				return nil, nil, nil
			}
		}
		return fakeErr("Error: No such file or directory")
	case "-4 route show table 1000":
		if f.failRouteShow {
			return fakeErr("Error: injected ip route show failure")
		}
		if len(f.routes) == 0 {
			return fakeErr("Error: ipv4: FIB table does not exist.\nDump terminated")
		}
		return []byte(strings.Join(f.routes, "\n") + "\n"), nil, nil
	case "-4 route add local default dev lo table 1000":
		if f.failRouteAdd {
			return fakeErr("Error: injected ip route add failure")
		}
		f.routes = append(f.routes, "local default dev lo scope host")
		return nil, nil, nil
	case "-4 route del local default dev lo table 1000":
		if f.failRouteDel {
			return fakeErr("Error: injected ip route delete failure")
		}
		for i, r := range f.routes {
			if isExactProjectRoute(r) {
				f.routes = append(f.routes[:i], f.routes[i+1:]...)
				return nil, nil, nil
			}
		}
		return fakeErr("Error: No such file or directory")
	default:
		return fakeErr("fake ip: unexpected arguments: " + args)
	}
}

func entriesForExecutionPlan(ep *executionPlan) []any {
	gen := ep.generation
	items := []any{
		map[string]any{"table": map[string]any{"family": TableFamily, "name": TableName, "handle": 4, "comment": ownerComment(gen)}},
	}
	addMacSet := func(name string, macs []string) {
		s := map[string]any{
			"family": TableFamily, "table": TableName, "name": name, "type": "ether_addr",
			"handle": 4, "comment": setComment(name, gen), "flags": []string{"interval"},
		}
		if len(macs) > 0 {
			var elem []any
			for _, m := range macs {
				elem = append(elem, m)
			}
			s["elem"] = elem
		}
		items = append(items, map[string]any{"set": s})
	}
	addMacSet(setAlwaysDirect, ep.desired.AlwaysDirect)
	addMacSet(setProxyClients, ep.desired.ProxyMACs)
	udpSet := map[string]any{
		"family": TableFamily, "table": TableName, "name": setUDPAllow, "type": "inet_service",
		"handle": 5, "comment": setComment(setUDPAllow, gen), "flags": []string{"interval"},
	}
	if len(ep.desired.UDPPorts) > 0 {
		var elem []any
		for _, r := range ep.desired.UDPPorts {
			if r.From == r.To {
				elem = append(elem, r.From)
			} else {
				elem = append(elem, map[string]any{"range": []int{r.From, r.To}})
			}
		}
		udpSet["elem"] = elem
	}
	items = append(items, map[string]any{"set": udpSet})
	items = append(items,
		map[string]any{"chain": map[string]any{"family": TableFamily, "table": TableName, "name": chainPreRouting, "handle": 1, "comment": chainComment(chainPreRouting, gen), "type": "filter", "hook": "prerouting", "prio": HookPriority, "policy": "accept"}},
	)
	// D-56 keeps both TPROXY chains in every mode for saved PROXY flows.
	items = append(items,
		map[string]any{"chain": map[string]any{"family": TableFamily, "table": TableName, "name": chainTProxyTCP, "handle": 2, "comment": chainComment(chainTProxyTCP, gen)}},
		map[string]any{"chain": map[string]any{"family": TableFamily, "table": TableName, "name": chainTProxyUDP, "handle": 3, "comment": chainComment(chainTProxyUDP, gen)}},
	)
	chains := []string{chainPreRouting, chainTProxyTCP, chainTProxyUDP}
	handle := 10
	for _, chain := range chains {
		for _, lit := range ep.ruleExprs[chain] {
			var expr any
			if err := json.Unmarshal([]byte(lit), &expr); err != nil {
				panic(err)
			}
			items = append(items, map[string]any{"rule": map[string]any{
				"family": TableFamily, "table": TableName, "chain": chain, "handle": handle, "expr": expr,
			}})
			handle++
		}
	}
	return items
}

func (f *fakeRunner) mutateOwnTable(fn func(entries []any) []any) {
	f.ownEntries = fn(f.ownEntries)
}

func (f *fakeRunner) setRuleLines(lines ...string) {
	f.rules = append([]string(nil), lines...)
}

func (f *fakeRunner) setRouteLines(lines ...string) {
	f.routes = append([]string(nil), lines...)
}

func (f *fakeRunner) setOwnTableForeign() {
	f.ownEntries = []any{
		map[string]any{"table": map[string]any{"family": TableFamily, "name": TableName, "handle": 1}},
	}
}

func (f *fakeRunner) setOwnEntries(entries []any) {
	f.ownEntries = entries
}

func (f *fakeRunner) countExact(name string, args ...string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	want := strings.Join(args, " ")
	n := 0
	for _, c := range f.calls {
		if c.Name == name && strings.Join(c.Args, " ") == want {
			n++
		}
	}
	return n
}

func (f *fakeRunner) countCalls(name string, argsContains ...string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if c.Name != name {
			continue
		}
		joined := strings.Join(c.Args, " ")
		ok := true
		for _, a := range argsContains {
			if !strings.Contains(joined, a) {
				ok = false
				break
			}
		}
		if ok {
			n++
		}
	}
	return n
}

type fakeHostProbe struct {
	brlanExists      bool
	brlanBridge      bool
	loExists         bool
	tproxyLoaded     bool
	tproxyAvailable  bool
	conntrackMark    bool
	conntrackMarkErr error
	bridgePresent    bool
	bridgeEnabled    bool
	flowSW           bool
	flowHW           bool
	err              error
	ifaceErr         error
	tproxyErr        error
	bridgeErr        error
	flowErr          error
}

func newFakeHostProbe() *fakeHostProbe {
	return &fakeHostProbe{
		brlanExists:     true,
		brlanBridge:     true,
		loExists:        true,
		tproxyLoaded:    false,
		tproxyAvailable: true,
		conntrackMark:   true,
		bridgePresent:   true,
		bridgeEnabled:   false,
	}
}

func (h *fakeHostProbe) InterfaceInfo(name string) (bool, bool, error) {
	if h.err != nil {
		return false, false, h.err
	}
	if h.ifaceErr != nil {
		return false, false, h.ifaceErr
	}
	switch name {
	case DefaultIngress:
		return h.brlanExists, h.brlanBridge, nil
	case "lo":
		return h.loExists, false, nil
	default:
		return false, false, nil
	}
}

func (h *fakeHostProbe) TProxyModule() (bool, bool, error) {
	if h.err != nil {
		return false, false, h.err
	}
	if h.tproxyErr != nil {
		return false, false, h.tproxyErr
	}
	return h.tproxyLoaded, h.tproxyAvailable, nil
}

func (h *fakeHostProbe) ConntrackMark() (bool, error) {
	if h.err != nil {
		return false, h.err
	}
	if h.conntrackMarkErr != nil {
		return false, h.conntrackMarkErr
	}
	return h.conntrackMark, nil
}

func (h *fakeHostProbe) BridgeNetfilter() (bool, bool, error) {
	if h.err != nil {
		return false, false, h.err
	}
	if h.bridgeErr != nil {
		return false, false, h.bridgeErr
	}
	return h.bridgePresent, h.bridgeEnabled, nil
}

func (h *fakeHostProbe) FlowOffloadConfig() (bool, bool, error) {
	if h.err != nil {
		return false, false, h.err
	}
	if h.flowErr != nil {
		return false, false, h.flowErr
	}
	return h.flowSW, h.flowHW, nil
}

type fakeListener struct {
	mu    sync.Mutex
	calls int
	ready bool
	err   error
	fn    func(call int, port int) (ListenerReadiness, error)
}

func newFakeListener(ready bool) *fakeListener { return &fakeListener{ready: ready} }

func readyReadiness(port int, id string) ListenerReadiness {
	sock := SocketReadiness{Verified: true, Address: ListenerAddress, Port: port, IPTransparent: true}
	return ListenerReadiness{
		State:            ReadinessReady,
		PID:              4242,
		StartTime:        77,
		ConfigGeneration: 1,
		ConfigHash:       strings.Repeat("a", 64),
		Address:          ListenerAddress,
		Port:             port,
		TCP:              sock,
		UDP:              sock,
		Evidence:         "test",
		SnapshotID:       id,
		ObservedAt:       time.Now().UTC(),
	}
}

func notReadyReadiness(port int, reason string) ListenerReadiness {
	return ListenerReadiness{
		State:      ReadinessNotReady,
		Reason:     reason,
		Address:    ListenerAddress,
		Port:       port,
		Evidence:   "test",
		SnapshotID: "not-ready",
		ObservedAt: time.Now().UTC(),
	}
}

func (l *fakeListener) TProxyReadiness(_ context.Context, port int) (ListenerReadiness, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls++
	if l.fn != nil {
		return l.fn(l.calls, port)
	}
	if l.err != nil {
		return ListenerReadiness{}, l.err
	}
	if !l.ready {
		return notReadyReadiness(port, "listener_not_ready"), nil
	}
	return readyReadiness(port, fmt.Sprintf("snap-%d", l.calls)), nil
}

func (l *fakeListener) callCount() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.calls
}

func newTestBackend(t *testing.T) (*Backend, *fakeRunner, *fakeHostProbe, *fakeListener) {
	t.Helper()
	r := newFakeRunner()
	h := newFakeHostProbe()
	l := newFakeListener(true)
	b := NewBackend(r, h, l)
	return b, r, h, l
}

func testDesired(gen uint64) Desired {
	return Desired{
		Mode:         ModeCapture,
		Generation:   gen,
		UDPPorts:     []PortRange{{From: 443, To: 443}, {From: 6000, To: 6005}},
		AlwaysDirect: []string{"aa:bb:cc:dd:ee:ff"},
		ProxyMACs:    []string{"02:00:00:00:00:02"},
		TProxyPort:   18080,
	}
}

func stageTestPlan(t *testing.T, b *Backend, f *fakeRunner, d Desired) Plan {
	t.Helper()
	plan, err := b.Stage(context.Background(), d)
	if err != nil {
		t.Fatalf("Stage: %v", err)
	}
	f.registerPlan(plan)
	return plan
}

func applyTestPlan(t *testing.T, b *Backend, f *fakeRunner, plan Plan) Applied {
	t.Helper()
	applied, err := b.Apply(context.Background(), plan)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	return applied
}

func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}
