package policy

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

const (
	maxRememberedPlans = 32
	// maxAppliedHistory bounds proven-applied records to the current generation
	// and the immediately previous successfully applied generation.
	maxAppliedHistory = 2
)

// Backend is the production IPv4 Policy Manager kernel backend.
type Backend struct {
	runner   Runner
	host     HostProbe
	listener ListenerChecker
	now      func() time.Time

	mu                 sync.Mutex
	knownPlans         map[string]*executionPlan
	planOrder          []string
	staged             *executionPlan
	applied            *appliedRecord
	appliedGenerations map[uint64]*appliedRecord
	emergency          *emergencyRecord
	lastGeneration     uint64
}

type appliedRecord struct {
	plan    *executionPlan
	applied Applied
}

type emergencyRecord struct {
	reason   string
	residual []string
}

// NewBackend creates a kernel backend with injected platform seams. A nil
// listener checker is allowed for tests of refusal but Apply always requires
// positively verified listener readiness.
func NewBackend(runner Runner, host HostProbe, listener ListenerChecker) *Backend {
	if runner == nil {
		runner = ExecRunner{}
	}
	if host == nil {
		host = OSProbe{}
	}
	return &Backend{
		runner:             runner,
		host:               host,
		listener:           listener,
		now:                time.Now,
		knownPlans:         make(map[string]*executionPlan),
		appliedGenerations: make(map[uint64]*appliedRecord),
	}
}

// NewPlatformBackend creates a backend using real command and platform probes.
func NewPlatformBackend(listener ListenerChecker) *Backend {
	return NewBackend(ExecRunner{}, OSProbe{}, listener)
}

// Name implements core.Component.
func (b *Backend) Name() string { return "policy" }

// Start implements core.Component; it never changes kernel state.
func (b *Backend) Start(context.Context) error { return nil }

// Stop implements core.Component; it never removes protective policy. Explicit
// Remove is required by the lifecycle owner after listener shutdown ordering.
func (b *Backend) Stop(context.Context) error { return nil }

type ipRuleEntry struct {
	raw          string
	hasFwmark    bool
	fwmark       uint32
	fwmarkMask   uint32
	table        string
	exactProject bool
}

func (e ipRuleEntry) matchesProjectMark() bool {
	if !e.hasFwmark {
		return false
	}
	if e.fwmarkMask == 0 {
		return true
	}
	return (FwMark & e.fwmarkMask) == (e.fwmark & e.fwmarkMask)
}

func parseRuleMark(s string) (uint32, uint32, error) {
	valPart := s
	maskPart := ""
	if i := strings.IndexByte(s, '/'); i >= 0 {
		valPart = s[:i]
		maskPart = s[i+1:]
	}
	v, err := strconv.ParseUint(valPart, 0, 32)
	if err != nil {
		return 0, 0, err
	}
	mask := uint64(0xffffffff)
	if maskPart != "" {
		m, err := strconv.ParseUint(maskPart, 0, 32)
		if err != nil {
			return 0, 0, err
		}
		mask = m
	}
	return uint32(v), uint32(mask), nil
}

func parseIPRules(out []byte) ([]ipRuleEntry, error) {
	lines := strings.Split(string(out), "\n")
	entries := make([]ipRuleEntry, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon < 0 {
			return nil, fmt.Errorf("unrecognized ip rule line %q", line)
		}
		fields := strings.Fields(strings.TrimSpace(line[colon+1:]))
		e := ipRuleEntry{raw: line, fwmarkMask: 0xffffffff}
		for i := 0; i < len(fields); i++ {
			switch fields[i] {
			case "fwmark":
				if i+1 >= len(fields) {
					return nil, fmt.Errorf("invalid fwmark ip rule line %q", line)
				}
				v, m, err := parseRuleMark(fields[i+1])
				if err != nil {
					return nil, fmt.Errorf("invalid fwmark in ip rule line %q: %w", line, err)
				}
				e.hasFwmark = true
				e.fwmark = v
				e.fwmarkMask = m
				i++
			case "lookup", "table":
				if i+1 >= len(fields) {
					return nil, fmt.Errorf("invalid table in ip rule line %q", line)
				}
				e.table = fields[i+1]
				i++
			}
		}
		e.exactProject = len(fields) == 6 &&
			fields[0] == "from" && fields[1] == "all" &&
			fields[2] == "fwmark" && fields[4] == "lookup" &&
			e.hasFwmark && e.fwmark == FwMark && e.fwmarkMask == 0xffffffff &&
			e.table == strconv.Itoa(RoutingTable)
		entries = append(entries, e)
	}
	return entries, nil
}

type routeTableState struct {
	rawLines   []string
	exactCount int
	foreign    []string
}

func parseRouteTable(out []byte) routeTableState {
	var st routeTableState
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		st.rawLines = append(st.rawLines, line)
		if isExactProjectRoute(line) {
			st.exactCount++
			continue
		}
		st.foreign = append(st.foreign, line)
	}
	return st
}

func isExactProjectRoute(line string) bool {
	fields := strings.Fields(line)
	if len(fields) < 4 || fields[0] != "local" || fields[1] != "default" {
		return false
	}
	devLo := false
	for i := 2; i < len(fields); i++ {
		switch fields[i] {
		case "dev":
			if i+1 >= len(fields) || fields[i+1] != "lo" {
				return false
			}
			devLo = true
			i++
		case "scope":
			if i+1 >= len(fields) || fields[i+1] != "host" {
				return false
			}
			i++
		default:
			return false
		}
	}
	return devLo
}

type ipAnalysis struct {
	ownRuleCount  int
	ownRouteCount int
	markConflict  string
	tableConflict string
}

func analyzeIPState(rules []ipRuleEntry, routes routeTableState, ownTableOwned bool) ipAnalysis {
	var a ipAnalysis
	for _, e := range rules {
		if e.exactProject && ownTableOwned {
			a.ownRuleCount++
			continue
		}
		if e.matchesProjectMark() {
			if a.markConflict == "" {
				a.markConflict = fmt.Sprintf("foreign or ambiguous ip rule uses fwmark 0x%x: %s", FwMark, e.raw)
			}
			continue
		}
		if e.table == strconv.Itoa(RoutingTable) {
			if a.tableConflict == "" {
				a.tableConflict = fmt.Sprintf("foreign ip rule uses routing table %d: %s", RoutingTable, e.raw)
			}
		}
	}
	if a.ownRuleCount > 1 {
		a.markConflict = fmt.Sprintf("multiple exact project ip rules exist for fwmark 0x%x table %d", FwMark, RoutingTable)
	}
	if len(routes.foreign) > 0 {
		a.tableConflict = fmt.Sprintf("foreign routes exist in routing table %d: %s", RoutingTable, strings.Join(routes.foreign, "; "))
	} else if routes.exactCount > 0 {
		if !ownTableOwned {
			a.tableConflict = fmt.Sprintf("project local route exists in table %d without an owned policy table", RoutingTable)
		} else if routes.exactCount > 1 {
			a.tableConflict = fmt.Sprintf("multiple exact project local routes exist in table %d", RoutingTable)
		} else {
			a.ownRouteCount = routes.exactCount
		}
	}
	return a
}

type nftInspection struct {
	state         *nftState
	ownTable      *nftTableInfo
	ownOwned      bool
	ownGeneration uint64
}

type kernelSnapshot struct {
	nft  *nftState
	insp *nftInspection
	ip   ipAnalysis
}

func commandError(code vmerrors.Code, op string, cmd Command, stdout, stderr []byte, err error) error {
	msg := strings.TrimSpace(string(stderr))
	if msg == "" {
		msg = strings.TrimSpace(string(stdout))
	}
	if msg == "" && err != nil {
		msg = err.Error()
	}
	return &vmerrors.Error{
		Code: code,
		Op:   op,
		Msg:  fmt.Sprintf("%s %s failed: %s", cmd.Name, strings.Join(cmd.Args, " "), msg),
		Err:  err,
	}
}

func (b *Backend) checkTools() error {
	for _, tool := range []string{"nft", "ip"} {
		if _, err := b.runner.LookPath(tool); err != nil {
			return vmerrors.Wrap(vmerrors.CodeCapability, "policy.preflight", fmt.Errorf("required tool %q is unavailable: %w", tool, err))
		}
	}
	return nil
}

func (b *Backend) inspectNft(ctx context.Context) (*nftState, error) {
	cmd := Command{Name: "nft", Args: []string{"-j", "list", "ruleset"}}
	stdout, stderr, err := b.runner.Run(ctx, cmd)
	if err != nil {
		return nil, commandError(vmerrors.CodeNft, "policy.nft_read", cmd, stdout, stderr, err)
	}
	st, err := parseNftState(stdout)
	if err != nil {
		return nil, vmerrors.Wrap(vmerrors.CodeNft, "policy.nft_read", err)
	}
	return st, nil
}

func inspectOwnedTable(st *nftState) *nftInspection {
	insp := &nftInspection{state: st}
	if t := st.findTable(TableFamily, TableName); t != nil {
		insp.ownTable = t
		if gen, ok := parseOwnerGeneration(t.Comment); ok {
			insp.ownOwned = true
			insp.ownGeneration = gen
		}
	}
	return insp
}

func checkOwnTableOwnership(insp *nftInspection) error {
	if insp.ownTable != nil && !insp.ownOwned {
		return vmerrors.New(vmerrors.CodeTableBusy, "policy.preflight",
			fmt.Sprintf("existing %s table has no valid project ownership marker; refusing to modify it", TableRef))
	}
	return nil
}

func checkNftPreflight(st *nftState, insp *nftInspection) error {
	if len(st.Flowtables) > 0 {
		names := make([]string, 0, len(st.Flowtables))
		for _, ft := range st.Flowtables {
			names = append(names, fmt.Sprintf("%s %s", ft.Family, ft.Name))
		}
		return vmerrors.New(vmerrors.CodeCapability, "policy.preflight",
			fmt.Sprintf("Flow Offload flowtable state is present (%s); TPROXY activation refused without changing Flow Offload", strings.Join(names, ", ")))
	}
	for _, c := range st.Chains {
		if c.Hook == "prerouting" && c.Prio != nil && *c.Prio == HookPriority {
			if insp.ownOwned && c.Family == TableFamily && c.Table == TableName {
				continue
			}
			return vmerrors.New(vmerrors.CodeTableBusy, "policy.preflight",
				fmt.Sprintf("prerouting hook priority %d is occupied by %s %s chain %q", HookPriority, c.Family, c.Table, c.Name))
		}
	}
	for _, r := range st.Rules {
		if insp.ownOwned && r.Family == TableFamily && r.Table == TableName {
			continue
		}
		// The single VPN Manager-owned fw4 admission rule is the only
		// non-project-table rule allowed to reference the project mark.
		if isFw4InputAdmission(r, st) {
			continue
		}
		if ruleUsesCtMark(r) {
			return vmerrors.New(vmerrors.CodeMarkBusy, "policy.preflight",
				fmt.Sprintf("conntrack mark is already used by foreign nftables rule in %s %s chain %q", r.Family, r.Table, r.Chain))
		}
		if ruleUsesMark(r, FwMark) {
			return vmerrors.New(vmerrors.CodeMarkBusy, "policy.preflight",
				fmt.Sprintf("fwmark 0x%x is already used by foreign nftables rule in %s %s chain %q", FwMark, r.Family, r.Table, r.Chain))
		}
	}
	return checkFw4Input(st)
}

func (b *Backend) listIPRules(ctx context.Context) ([]ipRuleEntry, error) {
	cmd := Command{Name: "ip", Args: []string{"-4", "rule", "show"}}
	stdout, stderr, err := b.runner.Run(ctx, cmd)
	if err != nil {
		return nil, commandError(vmerrors.CodeRule, "policy.rule_read", cmd, stdout, stderr, err)
	}
	entries, err := parseIPRules(stdout)
	if err != nil {
		return nil, vmerrors.Wrap(vmerrors.CodeRule, "policy.rule_read", err)
	}
	return entries, nil
}

func (b *Backend) listRouteTable(ctx context.Context) (routeTableState, error) {
	cmd := Command{Name: "ip", Args: []string{"-4", "route", "show", "table", strconv.Itoa(RoutingTable)}}
	stdout, stderr, err := b.runner.Run(ctx, cmd)
	if err != nil {
		combined := strings.ToLower(strings.TrimSpace(string(stderr) + " " + string(stdout)))
		if strings.Contains(combined, "fib table does not exist") || strings.Contains(combined, "table does not exist") {
			return routeTableState{}, nil
		}
		return routeTableState{}, commandError(vmerrors.CodeRoute, "policy.route_read", cmd, stdout, stderr, err)
	}
	return parseRouteTable(stdout), nil
}

// capabilityIssues revalidates the critical platform capabilities required by
// Apply. Probe errors, malformed values and incompatible state are reported as
// issues; they are never treated as absent or disabled capabilities.
func (b *Backend) capabilityIssues(ctx context.Context) []string {
	var issues []string
	exists, bridge, err := b.host.InterfaceInfo(DefaultIngress)
	if err != nil {
		issues = append(issues, fmt.Sprintf("interface %s probe failed: %v", DefaultIngress, err))
	} else if !exists || !bridge {
		issues = append(issues, fmt.Sprintf("interface %s must exist and be a bridge (exists=%v bridge=%v)", DefaultIngress, exists, bridge))
	}
	loExists, _, err := b.host.InterfaceInfo("lo")
	if err != nil {
		issues = append(issues, fmt.Sprintf("interface lo probe failed: %v", err))
	} else if !loExists {
		issues = append(issues, "loopback interface lo is required for the local policy route")
	}
	loaded, available, err := b.host.TProxyModule()
	if err != nil {
		issues = append(issues, fmt.Sprintf("TPROXY kernel support probe failed: %v", err))
	} else if !loaded && !available {
		issues = append(issues, "TPROXY kernel support (nft_tproxy/nf_tproxy_ipv4) is unavailable")
	}
	conntrackSupported, err := b.host.ConntrackMark()
	if err != nil {
		issues = append(issues, fmt.Sprintf("conntrack mark support probe failed: %v", err))
	} else if !conntrackSupported {
		issues = append(issues, "conntrack mark support (CONFIG_NF_CONNTRACK_MARK) is unavailable")
	}
	present, enabled, err := b.host.BridgeNetfilter()
	if err != nil {
		issues = append(issues, fmt.Sprintf("br_netfilter probe failed: %v", err))
	} else if present && enabled {
		// Enabled br_netfilter runs TPROXY early in br_nf_pre_routing(); the
		// later IPv4 receive path orphans the socket association, so a TPROXY
		// listener never receives the connection. Disabled/absent br_netfilter
		// keeps the normal IP prerouting path for traffic routed through
		// br-lan to the router gateway. Policy Manager never changes it.
		issues = append(issues, "br_netfilter IPv4 bridge hook is enabled (incompatible with TPROXY socket delivery on bridged traffic); Policy Manager does not change br_netfilter or sysctls")
	}
	flow := b.FlowOffload(ctx)
	if flow.Software != OffloadDisabled || flow.Hardware != OffloadDisabled {
		var msg string
		if flow.Software == OffloadEnabled || flow.Hardware == OffloadEnabled {
			msg = fmt.Sprintf("Flow Offload is enabled (software=%s hardware=%s); TPROXY activation refused without changing Flow Offload", flow.Software, flow.Hardware)
		} else {
			msg = fmt.Sprintf("Flow Offload state is unknown (software=%s hardware=%s); TPROXY activation refused without changing Flow Offload", flow.Software, flow.Hardware)
		}
		if flow.Detail != "" {
			msg += ": " + flow.Detail
		}
		issues = append(issues, msg)
	}
	return issues
}

func (b *Backend) preflight(ctx context.Context, ep *executionPlan) (*kernelSnapshot, error) {
	if err := b.checkTools(); err != nil {
		return nil, err
	}
	if issues := b.capabilityIssues(ctx); len(issues) > 0 {
		return nil, vmerrors.New(vmerrors.CodeCapability, "policy.preflight", strings.Join(issues, "; "))
	}
	st, err := b.inspectNft(ctx)
	if err != nil {
		return nil, err
	}
	insp := inspectOwnedTable(st)
	if err := checkOwnTableOwnership(insp); err != nil {
		return nil, err
	}
	if err := checkNftPreflight(st, insp); err != nil {
		return nil, err
	}
	rules, err := b.listIPRules(ctx)
	if err != nil {
		return nil, err
	}
	routes, err := b.listRouteTable(ctx)
	if err != nil {
		return nil, err
	}
	ip := analyzeIPState(rules, routes, insp.ownOwned)
	if ip.markConflict != "" {
		return nil, vmerrors.New(vmerrors.CodeMarkBusy, "policy.preflight", ip.markConflict)
	}
	if ip.tableConflict != "" {
		return nil, vmerrors.New(vmerrors.CodeTableBusy, "policy.preflight", ip.tableConflict)
	}
	return &kernelSnapshot{nft: st, insp: insp, ip: ip}, nil
}

func (b *Backend) nftCheck(ctx context.Context, script string) error {
	cmd := Command{Name: "nft", Args: []string{"-c", "-f", "-"}, Stdin: []byte(script)}
	stdout, stderr, err := b.runner.Run(ctx, cmd)
	if err != nil {
		return commandError(vmerrors.CodeNft, "policy.nft_check", cmd, stdout, stderr, err)
	}
	return nil
}

func (b *Backend) listenerReady(ctx context.Context, ep *executionPlan) error {
	_, err := b.listenerReadiness(ctx, ep)
	return err
}

func (b *Backend) verifyPlanStatus(ctx context.Context, ep *executionPlan, requireListener bool) error {
	st, err := b.inspectNft(ctx)
	if err != nil {
		return err
	}
	insp := inspectOwnedTable(st)
	if err := checkOwnTableOwnership(insp); err != nil {
		return err
	}
	if !insp.ownOwned {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.verify", fmt.Sprintf("owned %s table is missing", TableRef))
	}
	if err := checkNftPreflight(st, insp); err != nil {
		return err
	}
	if err := verifyOwnedTable(st, ep); err != nil {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.verify", err.Error())
	}
	rules, err := b.listIPRules(ctx)
	if err != nil {
		return err
	}
	routes, err := b.listRouteTable(ctx)
	if err != nil {
		return err
	}
	ip := analyzeIPState(rules, routes, true)
	if ip.markConflict != "" {
		return vmerrors.New(vmerrors.CodeMarkBusy, "policy.verify", ip.markConflict)
	}
	if ip.tableConflict != "" {
		return vmerrors.New(vmerrors.CodeTableBusy, "policy.verify", ip.tableConflict)
	}
	// D-56 keeps the TPROXY rule/route in every mode, including BLOCK and
	// DIRECT, so established PROXY connections retain their class or fail
	// closed instead of falling through to DIRECT.
	if ip.ownRuleCount != 1 {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.verify",
			fmt.Sprintf("project ip rule count is %d, want 1", ip.ownRuleCount))
	}
	if ip.ownRouteCount != 1 {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.verify",
			fmt.Sprintf("project local route count in table %d is %d, want 1", RoutingTable, ip.ownRouteCount))
	}
	if issues := b.capabilityIssues(ctx); len(issues) > 0 {
		return vmerrors.New(vmerrors.CodeCapability, "policy.verify", strings.Join(issues, "; "))
	}
	if requireListener {
		if err := b.listenerReady(ctx, ep); err != nil {
			return err
		}
	}
	return nil
}

func (b *Backend) planInAppliedHistory(planID string) bool {
	for _, rec := range b.appliedGenerations {
		if rec.plan.plan.PlanID == planID {
			return true
		}
	}
	return false
}

func (b *Backend) rememberPlan(ep *executionPlan) {
	if _, ok := b.knownPlans[ep.plan.PlanID]; ok {
		return
	}
	b.knownPlans[ep.plan.PlanID] = ep
	b.planOrder = append(b.planOrder, ep.plan.PlanID)
	for len(b.planOrder) > maxRememberedPlans {
		id := b.planOrder[0]
		b.planOrder = b.planOrder[1:]
		keep := (b.staged != nil && b.staged.plan.PlanID == id) ||
			(b.applied != nil && b.applied.plan.plan.PlanID == id) ||
			b.planInAppliedHistory(id)
		if keep {
			b.planOrder = append(b.planOrder, id)
			continue
		}
		delete(b.knownPlans, id)
	}
}

// recordApplied stores a newly verified applied generation while retaining
// only the current generation and the immediately previous successfully
// applied generation. The bounded history prevents obsolete execution plans
// and nft scripts from remaining reachable indefinitely.
func (b *Backend) recordApplied(record *appliedRecord) {
	next := make(map[uint64]*appliedRecord, maxAppliedHistory)
	if b.applied != nil {
		if b.applied.plan.generation != record.plan.generation {
			next[b.applied.plan.generation] = b.applied
		} else {
			for gen, rec := range b.appliedGenerations {
				if gen != record.plan.generation {
					next[gen] = rec
					break
				}
			}
		}
	}
	next[record.plan.generation] = record
	b.appliedGenerations = next
	b.applied = record
}

func (b *Backend) validatePlanReference(plan Plan) (*executionPlan, error) {
	if plan.PlanID == "" {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "policy.plan", "plan is missing generation/plan identity")
	}
	ep := b.knownPlans[plan.PlanID]
	if ep == nil {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "policy.plan", "plan was not staged by this Policy Manager instance")
	}
	if plan.exec != nil && plan.exec != ep {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "policy.plan", "plan identity does not match the staged immutable plan")
	}
	if !planMatchesExecutionPlan(plan, ep) {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "policy.plan", "plan fields were modified after Stage")
	}
	return ep, nil
}

// Stage validates the policy, resources, capabilities, ownership, nftables
// check mode and route/rule preconditions without changing kernel state.
func (b *Backend) Stage(ctx context.Context, d Desired) (Plan, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	ep, err := buildExecutionPlan(d)
	if err != nil {
		return Plan{}, err
	}
	if ep.generation < b.lastGeneration {
		return Plan{}, validationErr(fmt.Sprintf("stale policy generation %d (latest is %d)", ep.generation, b.lastGeneration))
	}
	if ep.generation == b.lastGeneration {
		known := b.knownPlans[ep.plan.PlanID]
		if known == nil || known.generation != ep.generation {
			return Plan{}, validationErr(fmt.Sprintf("policy generation %d is already used by a different plan", ep.generation))
		}
		ep = known
	}
	if _, err := b.preflight(ctx, ep); err != nil {
		return Plan{}, err
	}
	if err := b.nftCheck(ctx, ep.script); err != nil {
		return Plan{}, err
	}
	if err := ctx.Err(); err != nil {
		return Plan{}, vmerrors.Wrap(vmerrors.CodeInternal, "policy.stage", err)
	}
	b.rememberPlan(ep)
	// Test seam: a fake runner may register the staged plan so its apply
	// path can validate it without manual pre-registration. Production
	// runners do not implement this method.
	if reg, ok := b.runner.(interface{ registerExecutionPlan(*executionPlan) }); ok {
		reg.registerExecutionPlan(ep)
	}
	b.staged = ep
	if ep.generation > b.lastGeneration {
		b.lastGeneration = ep.generation
	}
	return ep.plan, nil
}

func (b *Backend) routeAdd(ctx context.Context) error {
	cmd := Command{Name: "ip", Args: []string{"-4", "route", "add", "local", "default", "dev", "lo", "table", strconv.Itoa(RoutingTable)}}
	stdout, stderr, err := b.runner.Run(ctx, cmd)
	if err != nil {
		return commandError(vmerrors.CodeRoute, "policy.route_add", cmd, stdout, stderr, err)
	}
	return nil
}

func (b *Backend) routeDel(ctx context.Context) error {
	cmd := Command{Name: "ip", Args: []string{"-4", "route", "del", "local", "default", "dev", "lo", "table", strconv.Itoa(RoutingTable)}}
	stdout, stderr, err := b.runner.Run(ctx, cmd)
	if err != nil {
		return commandError(vmerrors.CodeRoute, "policy.route_del", cmd, stdout, stderr, err)
	}
	return nil
}

func (b *Backend) ruleAdd(ctx context.Context) error {
	cmd := Command{Name: "ip", Args: []string{"-4", "rule", "add", "fwmark", fmt.Sprintf("0x%x", FwMark), "lookup", strconv.Itoa(RoutingTable)}}
	stdout, stderr, err := b.runner.Run(ctx, cmd)
	if err != nil {
		return commandError(vmerrors.CodeRule, "policy.rule_add", cmd, stdout, stderr, err)
	}
	return nil
}

func (b *Backend) ruleDel(ctx context.Context) error {
	cmd := Command{Name: "ip", Args: []string{"-4", "rule", "del", "fwmark", fmt.Sprintf("0x%x", FwMark), "lookup", strconv.Itoa(RoutingTable)}}
	stdout, stderr, err := b.runner.Run(ctx, cmd)
	if err != nil {
		return commandError(vmerrors.CodeRule, "policy.rule_del", cmd, stdout, stderr, err)
	}
	return nil
}

func (b *Backend) nftDeleteTable(ctx context.Context) error {
	cmd := Command{Name: "nft", Args: []string{"delete", "table", TableFamily, TableName}}
	stdout, stderr, err := b.runner.Run(ctx, cmd)
	if err != nil {
		return commandError(vmerrors.CodeNft, "policy.table_delete", cmd, stdout, stderr, err)
	}
	return nil
}

func (b *Backend) nftApplyPlan(ctx context.Context, ep *executionPlan, deleteExisting bool) error {
	batch := ep.script
	if deleteExisting {
		batch = fmt.Sprintf("delete table %s %s\n%s", TableFamily, TableName, ep.script)
	}
	cmd := Command{Name: "nft", Args: []string{"-f", "-"}, Stdin: []byte(batch)}
	stdout, stderr, err := b.runner.Run(ctx, cmd)
	if err != nil {
		return commandError(vmerrors.CodeNft, "policy.nft_apply", cmd, stdout, stderr, err)
	}
	return nil
}

func (b *Backend) ensureRouting(ctx context.Context, snap *kernelSnapshot) (createdRoute bool, createdRule bool, err error) {
	if snap.ip.ownRouteCount == 0 {
		if err := b.routeAdd(ctx); err != nil {
			return false, false, err
		}
		createdRoute = true
	}
	if snap.ip.ownRuleCount == 0 {
		if err := b.ruleAdd(ctx); err != nil {
			return createdRoute, false, err
		}
		createdRule = true
	}
	return createdRoute, createdRule, nil
}

func (b *Backend) cleanupCreatedRouting(ctx context.Context, createdRoute, createdRule bool) error {
	var errs []string
	if createdRule {
		if err := b.ruleDel(ctx); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if createdRoute {
		if err := b.routeDel(ctx); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

func (b *Backend) residualState(ctx context.Context) []string {
	var out []string
	st, err := b.inspectNft(ctx)
	if err != nil {
		out = append(out, "nftables state unavailable: "+err.Error())
		return out
	}
	if t := st.findTable(TableFamily, TableName); t != nil {
		if gen, ok := parseOwnerGeneration(t.Comment); ok {
			out = append(out, fmt.Sprintf("table %s present owned generation %d", TableRef, gen))
		} else {
			out = append(out, fmt.Sprintf("table %s present with unknown ownership", TableRef))
		}
	} else {
		out = append(out, fmt.Sprintf("table %s absent", TableRef))
	}
	if rules, err := b.listIPRules(ctx); err == nil {
		exact := 0
		for _, r := range rules {
			if r.exactProject {
				exact++
			}
		}
		out = append(out, fmt.Sprintf("exact project ip rules: %d", exact))
	} else {
		out = append(out, "ip rules unavailable: "+err.Error())
	}
	if routes, err := b.listRouteTable(ctx); err == nil {
		out = append(out, fmt.Sprintf("routing table %d exact route count: %d, foreign lines: %d",
			RoutingTable, routes.exactCount, len(routes.foreign)))
	} else {
		out = append(out, "routing table unavailable: "+err.Error())
	}
	return out
}

func (b *Backend) setEmergency(reason string, residual []string) {
	b.emergency = &emergencyRecord{reason: reason, residual: residual}
}

func (b *Backend) restorePlanKernel(ctx context.Context, target *executionPlan) error {
	// An atomic failed batch or rejected transition often leaves the previous
	// generation intact; verify it first and avoid an unnecessary rewrite.
	if err := b.verifyPlanStatus(ctx, target, false); err == nil {
		return nil
	}
	st, err := b.inspectNft(ctx)
	if err != nil {
		return err
	}
	insp := inspectOwnedTable(st)
	if insp.ownTable != nil && !insp.ownOwned {
		return vmerrors.New(vmerrors.CodeTableBusy, "policy.restore", "cannot restore policy over a foreign table")
	}
	rules, err := b.listIPRules(ctx)
	if err != nil {
		return err
	}
	routes, err := b.listRouteTable(ctx)
	if err != nil {
		return err
	}
	ip := analyzeIPState(rules, routes, insp.ownOwned)
	if ip.markConflict != "" {
		return vmerrors.New(vmerrors.CodeMarkBusy, "policy.restore", ip.markConflict)
	}
	if ip.tableConflict != "" {
		return vmerrors.New(vmerrors.CodeTableBusy, "policy.restore", ip.tableConflict)
	}
	snap := &kernelSnapshot{nft: st, insp: insp, ip: ip}
	_, _, err = b.ensureRouting(ctx, snap)
	if err != nil {
		return err
	}
	if err := b.nftApplyPlan(ctx, target, insp.ownOwned); err != nil {
		return err
	}
	return b.verifyPlanStatus(ctx, target, false)
}

// Apply installs the staged immutable plan using the safe order routing
// support first, then one atomic nftables batch, then readback verification.
func (b *Backend) Apply(ctx context.Context, plan Plan) (Applied, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.emergency != nil {
		return Applied{}, vmerrors.New(vmerrors.CodePolicyEmergency, "policy.apply",
			"Policy Manager is in POLICY_EMERGENCY after failed restoration; explicit Remove is required: "+b.emergency.reason)
	}
	ep, err := b.validatePlanReference(plan)
	if err != nil {
		return Applied{}, err
	}
	currentStaged := b.staged != nil && b.staged.plan.PlanID == ep.plan.PlanID
	currentApplied := b.applied != nil && b.applied.plan.plan.PlanID == ep.plan.PlanID
	if !currentStaged && !(b.staged == nil && currentApplied) {
		return Applied{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.apply",
			"staged policy generation is stale or was superseded; Stage must be repeated")
	}

	snap, err := b.preflight(ctx, ep)
	if err != nil {
		return Applied{}, err
	}
	if ep.plan.Desired.Mode == ModeCapture {
		if err := b.listenerReady(ctx, ep); err != nil {
			return Applied{}, err
		}
	}
	prev := b.applied
	if prev == nil && snap.insp.ownOwned {
		return Applied{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.apply",
			fmt.Sprintf("pre-existing owned %s table has no recorded applied generation; explicit Remove is required", TableRef))
	}
	if prev != nil && snap.insp.ownOwned && snap.insp.ownGeneration != prev.plan.generation {
		return Applied{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.apply",
			fmt.Sprintf("owned table generation %d differs from applied generation %d; external modification detected", snap.insp.ownGeneration, prev.plan.generation))
	}

	requireListener := ep.plan.Desired.Mode == ModeCapture
	if currentApplied {
		if err := b.verifyPlanStatus(ctx, ep, requireListener); err == nil {
			return b.applied.applied, nil
		}
	}

	prevTablePresent := prev != nil && snap.insp.ownOwned
	createdRoute, createdRule := false, false
	var routeErr error
	createdRoute, createdRule, routeErr = b.ensureRouting(ctx, snap)
	if routeErr != nil {
		if err := b.cleanupCreatedRouting(ctx, createdRoute, createdRule); err != nil {
			b.setEmergency(err.Error(), b.residualState(ctx))
			return Applied{}, vmerrors.Wrap(vmerrors.CodePolicyEmergency, "policy.apply",
				fmt.Errorf("routing installation failed and cleanup failed: %w", err))
		}
		return Applied{}, routeErr
	}

	failApply := func(cause error) (Applied, error) {
		if prev != nil {
			if restoreErr := b.restorePlanKernel(ctx, prev.plan); restoreErr != nil {
				reason := fmt.Sprintf("apply failed (%v) and restoring previous generation failed: %v", cause, restoreErr)
				b.setEmergency(reason, b.residualState(ctx))
				return Applied{}, vmerrors.New(vmerrors.CodePolicyEmergency, "policy.apply", reason)
			}
			return Applied{}, cause
		}
		// Initial apply failed: remove only what this attempt created and
		// verify kernel state. Foreign resources are never touched.
		cleanupErr := b.cleanupFailedInitialApply(ctx, ep, createdRoute, createdRule)
		if cleanupErr != nil {
			reason := fmt.Sprintf("apply failed (%v) and cleanup failed: %v", cause, cleanupErr)
			b.setEmergency(reason, b.residualState(ctx))
			return Applied{}, vmerrors.New(vmerrors.CodePolicyEmergency, "policy.apply", reason)
		}
		return Applied{}, cause
	}

	if err := b.nftApplyPlan(ctx, ep, snap.insp.ownOwned); err != nil {
		return failApply(err)
	}
	if err := b.verifyPlanStatus(ctx, ep, requireListener); err != nil {
		return failApply(err)
	}
	// If this plan updates an applied generation, routing was already present
	// or re-created above; never drop it during successful transition.
	_ = prevTablePresent
	applied := Applied{
		Plan:       ep.plan,
		Table:      TableRef,
		Rules:      ep.totalRules,
		AppliedAt:  b.now().UTC(),
		Generation: ep.generation,
	}
	record := &appliedRecord{plan: ep, applied: applied}
	b.recordApplied(record)
	if currentStaged {
		b.staged = nil
	}
	return applied, nil
}

func (b *Backend) cleanupFailedInitialApply(ctx context.Context, ep *executionPlan, createdRoute, createdRule bool) error {
	var errs []string
	tableRemains := false
	st, err := b.inspectNft(ctx)
	if err != nil {
		errs = append(errs, "inspect nftables: "+err.Error())
		tableRemains = true
	} else if t := st.findTable(TableFamily, TableName); t != nil {
		gen, owned := parseOwnerGeneration(t.Comment)
		if !owned || gen != ep.generation {
			errs = append(errs, fmt.Sprintf("table %s exists without this attempt's ownership marker; refusing to delete", TableRef))
			tableRemains = true
		} else if err := b.nftDeleteTable(ctx); err != nil {
			errs = append(errs, err.Error())
			tableRemains = true
		} else if st2, err := b.inspectNft(ctx); err != nil {
			errs = append(errs, "verify nftables cleanup: "+err.Error())
			tableRemains = true
		} else if st2.findTable(TableFamily, TableName) != nil {
			errs = append(errs, fmt.Sprintf("table %s still present after delete", TableRef))
			tableRemains = true
		}
	}
	if tableRemains {
		// Never remove routing support while an interception table may remain:
		// that could make marked traffic fall back to the main table.
		errs = append(errs, "interception table may remain; routing support was preserved")
	} else {
		if err := b.cleanupCreatedRouting(ctx, createdRoute, createdRule); err != nil {
			errs = append(errs, err.Error())
		}
		if rules, err := b.listIPRules(ctx); err != nil {
			errs = append(errs, "verify ip rules: "+err.Error())
		} else {
			for _, r := range rules {
				if r.exactProject {
					errs = append(errs, "project ip rule remained after cleanup: "+r.raw)
				}
			}
		}
		if routes, err := b.listRouteTable(ctx); err != nil {
			errs = append(errs, "verify routing table: "+err.Error())
		} else if routes.exactCount != 0 || len(routes.foreign) != 0 {
			errs = append(errs, fmt.Sprintf("routing table %d not clean after cleanup (exact=%d foreign=%d)", RoutingTable, routes.exactCount, len(routes.foreign)))
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

func sameAppliedRecord(got, recorded Applied) bool {
	return got.Generation == recorded.Generation &&
		got.Table == recorded.Table &&
		got.Rules == recorded.Rules &&
		got.AppliedAt.Equal(recorded.AppliedAt)
}

// Rollback restores a generation this backend instance proves was previously
// and successfully applied, then verifies the readback. A staged-only,
// unknown, modified or substituted record is rejected without kernel changes.
// Failure enters POLICY_EMERGENCY and preserves routing support.
func (b *Backend) Rollback(ctx context.Context, prev Applied) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.emergency != nil {
		return vmerrors.New(vmerrors.CodePolicyEmergency, "policy.rollback",
			"Policy Manager is in POLICY_EMERGENCY; explicit Remove is required: "+b.emergency.reason)
	}
	if prev.Generation == 0 || prev.Plan.Generation != prev.Generation {
		return vmerrors.New(vmerrors.CodeInvalidArgument, "policy.rollback", "Applied record generation metadata is missing or inconsistent with Plan.Generation")
	}
	target, err := b.validatePlanReference(prev.Plan)
	if err != nil {
		return err
	}
	if b.applied == nil {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.rollback", "no applied generation exists to roll back from")
	}
	record := b.appliedGenerations[target.generation]
	if record == nil || record.plan != target {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.rollback",
			fmt.Sprintf("generation %d was not successfully applied by this Policy Manager instance", target.generation))
	}
	if !sameAppliedRecord(prev, record.applied) {
		return vmerrors.New(vmerrors.CodeInvalidArgument, "policy.rollback",
			"Applied record does not match the successfully applied record for this generation")
	}
	if target.generation > b.applied.plan.generation {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.rollback", "rollback target generation is newer than the applied generation")
	}
	requireListener := target.plan.Desired.Mode == ModeCapture
	if target.generation == b.applied.plan.generation && target.plan.PlanID == b.applied.plan.plan.PlanID {
		if err := b.verifyPlanStatus(ctx, target, requireListener); err == nil {
			return nil
		} else {
			reason := "rollback target is already applied but current state verification failed: " + err.Error()
			b.setEmergency(reason, b.residualState(ctx))
			return vmerrors.New(vmerrors.CodePolicyEmergency, "policy.rollback", reason)
		}
	}

	failRollback := func(cause error) error {
		reason := "rollback to generation " + strconv.FormatUint(target.generation, 10) + " failed: " + cause.Error()
		b.setEmergency(reason, b.residualState(ctx))
		return vmerrors.New(vmerrors.CodePolicyEmergency, "policy.rollback", reason)
	}
	snap, err := b.preflight(ctx, target)
	if err != nil {
		return failRollback(err)
	}
	if requireListener {
		if err := b.listenerReady(ctx, target); err != nil {
			return failRollback(err)
		}
	}
	if snap.insp.ownTable != nil && !snap.insp.ownOwned {
		return failRollback(vmerrors.New(vmerrors.CodeTableBusy, "policy.rollback", "foreign policy table present"))
	}
	if _, _, err := b.ensureRouting(ctx, snap); err != nil {
		return failRollback(err)
	}
	if err := b.nftApplyPlan(ctx, target, snap.insp.ownOwned); err != nil {
		return failRollback(err)
	}
	if err := b.verifyPlanStatus(ctx, target, requireListener); err != nil {
		return failRollback(err)
	}
	b.applied = record
	b.staged = nil
	return nil
}

// VerifyApplied revalidates the last successfully applied generation without
// accepting new configuration or requiring listener readiness. It is used for
// fail-closed engine-down handling, where the existing capture plan with a
// dead listener is the protective terminal-drop state. A mismatch never
// triggers a policy change; the error is returned for policy-error reporting.
func (b *Backend) VerifyApplied(ctx context.Context) (Applied, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.emergency != nil {
		return Applied{}, vmerrors.New(vmerrors.CodePolicyEmergency, "policy.verify_applied",
			"Policy Manager is in POLICY_EMERGENCY: "+b.emergency.reason)
	}
	if b.applied == nil {
		return Applied{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.verify_applied", "no applied policy generation exists")
	}
	if err := b.verifyPlanStatus(ctx, b.applied.plan, false); err != nil {
		return Applied{}, err
	}
	return b.applied.applied, nil
}

// Remove deletes only positively owned project resources in safe order:
// interception table first, then the exact ip rule and local route.
func (b *Backend) Remove(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if err := b.checkTools(); err != nil {
		return err
	}
	st, err := b.inspectNft(ctx)
	if err != nil {
		return err
	}
	insp := inspectOwnedTable(st)
	if insp.ownTable != nil && !insp.ownOwned {
		return vmerrors.New(vmerrors.CodeTableBusy, "policy.remove",
			fmt.Sprintf("existing %s table has no valid project ownership marker; refusing removal", TableRef))
	}
	rules, err := b.listIPRules(ctx)
	if err != nil {
		return err
	}
	routes, err := b.listRouteTable(ctx)
	if err != nil {
		return err
	}
	// Ownership of exact routing resources can also be established by this
	// instance's applied/emergency record when the table was externally lost.
	allowOwned := insp.ownOwned || b.applied != nil || b.emergency != nil
	ip := analyzeIPState(rules, routes, allowOwned)
	if ip.markConflict != "" {
		return vmerrors.New(vmerrors.CodeMarkBusy, "policy.remove", ip.markConflict)
	}
	if ip.tableConflict != "" {
		return vmerrors.New(vmerrors.CodeTableBusy, "policy.remove", ip.tableConflict)
	}
	if !insp.ownOwned && b.applied == nil && b.emergency == nil && (ip.ownRuleCount > 0 || ip.ownRouteCount > 0) {
		return vmerrors.New(vmerrors.CodeRule, "policy.remove",
			"exact project ip rule or route exists without an owned policy table; ownership is ambiguous, refusing removal")
	}
	if !insp.ownOwned && b.applied == nil && b.emergency == nil && ip.ownRuleCount == 0 && ip.ownRouteCount == 0 {
		b.appliedGenerations = make(map[uint64]*appliedRecord)
		b.staged = nil
		b.emergency = nil
		return nil
	}

	needTable := insp.ownOwned
	needRule := ip.ownRuleCount > 0
	needRoute := ip.ownRouteCount > 0

	if needTable {
		if err := b.nftDeleteTable(ctx); err != nil {
			return err
		}
		st2, err := b.inspectNft(ctx)
		if err != nil {
			return err
		}
		if st2.findTable(TableFamily, TableName) != nil {
			return vmerrors.New(vmerrors.CodeNft, "policy.remove", fmt.Sprintf("table %s still present after delete", TableRef))
		}
	}
	if needRule {
		if err := b.ruleDel(ctx); err != nil {
			return err
		}
		rules2, err := b.listIPRules(ctx)
		if err != nil {
			return err
		}
		for _, r := range rules2 {
			if r.exactProject {
				return vmerrors.New(vmerrors.CodeRule, "policy.remove", "project ip rule still present after delete: "+r.raw)
			}
		}
	}
	if needRoute {
		if err := b.routeDel(ctx); err != nil {
			return err
		}
		routes2, err := b.listRouteTable(ctx)
		if err != nil {
			return err
		}
		if routes2.exactCount != 0 || len(routes2.foreign) != 0 {
			return vmerrors.New(vmerrors.CodeRoute, "policy.remove",
				fmt.Sprintf("routing table %d not clean after route delete", RoutingTable))
		}
	}
	// Final readback: owned resources absent, no foreign conflict introduced.
	st3, err := b.inspectNft(ctx)
	if err != nil {
		return err
	}
	if st3.findTable(TableFamily, TableName) != nil {
		return vmerrors.New(vmerrors.CodeNft, "policy.remove", fmt.Sprintf("table %s present after cleanup", TableRef))
	}
	rules3, err := b.listIPRules(ctx)
	if err != nil {
		return err
	}
	for _, r := range rules3 {
		if r.exactProject {
			return vmerrors.New(vmerrors.CodeRule, "policy.remove", "project ip rule present after cleanup: "+r.raw)
		}
	}
	routes3, err := b.listRouteTable(ctx)
	if err != nil {
		return err
	}
	if routes3.exactCount != 0 || len(routes3.foreign) != 0 {
		return vmerrors.New(vmerrors.CodeRoute, "policy.remove", fmt.Sprintf("routing table %d not clean after cleanup", RoutingTable))
	}
	b.applied = nil
	b.appliedGenerations = make(map[uint64]*appliedRecord)
	b.staged = nil
	b.emergency = nil
	return nil
}

// Status is read-only: it compares expected and actual kernel state and never
// repairs, rewrites or cleans anything.
func (b *Backend) Status(ctx context.Context) (Status, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if err := b.checkTools(); err != nil {
		return Status{}, err
	}
	st, err := b.inspectNft(ctx)
	if err != nil {
		return Status{}, err
	}
	rules, err := b.listIPRules(ctx)
	if err != nil {
		return Status{}, err
	}
	routes, err := b.listRouteTable(ctx)
	if err != nil {
		return Status{}, err
	}

	out := Status{Emergency: b.emergency != nil}
	if b.applied != nil {
		out.ExpectedGeneration = b.applied.plan.generation
		out.Mode = b.applied.plan.desired.Mode
		out.Reason = b.applied.plan.desired.Reason
		projection := ProjectionFor(b.applied.plan.desired.AlwaysDirect, b.applied.plan.desired.UDPPorts)
		out.AppliedPolicy = &projection
	}
	addDetail := func(format string, args ...any) {
		out.Mismatch = true
		out.Details = append(out.Details, fmt.Sprintf(format, args...))
	}
	if b.emergency != nil {
		addDetail("POLICY_EMERGENCY: %s", b.emergency.reason)
		for _, r := range b.emergency.residual {
			addDetail("residual: %s", r)
		}
	}

	table := st.findTable(TableFamily, TableName)
	ownTableOwned := false
	if table != nil {
		out.Present = true
		out.Table = TableRef
		out.Rules = st.countRulesIn(TableFamily, TableName)
		if gen, ok := parseOwnerGeneration(table.Comment); ok {
			ownTableOwned = true
			out.Owned = true
			out.Generation = gen
		} else {
			addDetail("table %s exists without a valid project ownership marker", TableRef)
		}
	}
	if out.Owned && table != nil {
		if b.applied == nil {
			addDetail("owned table %s generation %d is present without a recorded applied generation", TableRef, out.Generation)
		} else if out.Generation != b.applied.plan.generation {
			addDetail("table generation %d differs from expected applied generation %d", out.Generation, b.applied.plan.generation)
		}
		if b.applied != nil {
			if err := verifyOwnedTable(st, b.applied.plan); err != nil {
				addDetail("applied policy table mismatch: %s", err.Error())
			}
		}
	}

	// Unexpected foreign resources that conflict with the project identity.
	for _, c := range st.Chains {
		if c.Hook == "prerouting" && c.Prio != nil && *c.Prio == HookPriority {
			if ownTableOwned && c.Family == TableFamily && c.Table == TableName {
				continue
			}
			addDetail("unexpected prerouting chain at priority %d in %s %s (%s)", HookPriority, c.Family, c.Table, c.Name)
		}
	}
	for _, r := range st.Rules {
		if ownTableOwned && r.Family == TableFamily && r.Table == TableName {
			continue
		}
		// The single VPN Manager-owned fw4 admission rule is the only
		// non-project-table rule allowed to reference the project mark.
		if isFw4InputAdmission(r, st) {
			continue
		}
		if ruleUsesCtMark(r) {
			addDetail("unexpected foreign nftables rule using conntrack mark in %s %s chain %q", r.Family, r.Table, r.Chain)
		}
		if ruleUsesMark(r, FwMark) {
			addDetail("unexpected foreign nftables rule using fwmark 0x%x in %s %s chain %q", FwMark, r.Family, r.Table, r.Chain)
		}
	}
	if len(st.Flowtables) > 0 && b.applied != nil {
		addDetail("Flow Offload flowtable state is present while policy generation %d is expected", b.applied.plan.generation)
	}
	if err := checkFw4Input(st); err != nil {
		addDetail("%s", err.Error())
	}
	for _, issue := range b.capabilityIssues(ctx) {
		addDetail("critical platform capability mismatch: %s", issue)
	}

	ip := analyzeIPState(rules, routes, ownTableOwned)
	if ip.markConflict != "" {
		addDetail("%s", ip.markConflict)
	}
	if ip.tableConflict != "" {
		addDetail("%s", ip.tableConflict)
	}
	if b.applied != nil {
		if ip.ownRuleCount != 1 {
			addDetail("project ip rule count is %d, expected 1", ip.ownRuleCount)
		}
		if ip.ownRouteCount != 1 {
			addDetail("project local route count in table %d is %d, expected 1", RoutingTable, ip.ownRouteCount)
		}
		if b.applied.plan.desired.Mode == ModeCapture {
			if _, err := b.listenerReadiness(ctx, b.applied.plan); err != nil {
				addDetail("%s", err.Error())
			} else {
				out.ListenerReady = true
			}
		}
		if !out.Present {
			addDetail("owned table %s is missing", TableRef)
		}
	} else {
		if ip.ownRuleCount > 0 {
			addDetail("unexpected project ip rule count %d without an applied policy", ip.ownRuleCount)
		}
		if ip.ownRouteCount > 0 {
			addDetail("unexpected project route in table %d without an applied policy", RoutingTable)
		}
	}
	sort.Strings(out.Details)
	out.BackendMismatch = out.Mismatch
	return out, nil
}
