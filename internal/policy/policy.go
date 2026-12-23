// Package policy implements the Policy Manager contract (document 11 §3).
// The initial production slice owns only the project IPv4 TPROXY resources:
// the inet vpnmanager nftables table, fwmark 0x1000, routing table 1000 and
// its exact local route, and the matching ip rule. It never touches inet fw4,
// UCI, sysctls, Flow Offload settings or DNS state.
package policy

import (
	"context"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// Mode is the policy mode for client traffic.
type Mode string

const (
	ModeCapture Mode = "capture" // client traffic selected for PROXY is captured
	ModeDirect  Mode = "direct"  // no interception
	ModeBlock   Mode = "block"   // explicit fail-closed handling, not DIRECT
)

// PortRange is one UDP allowlist range (document 18 §5).
type PortRange struct {
	From int
	To   int
}

// Desired is the requested policy passed to Stage. User strings are never
// interpreted as commands or nftables syntax fragments.
type Desired struct {
	Mode         Mode
	Generation   uint64
	UDPPorts     []PortRange
	AlwaysDirect []string // MAC addresses with Always DIRECT priority
	ProxyMACs    []string // optional selected-for-PROXY MAC scope; empty means all non-Always DIRECT clients
	Ingress      string   // optional; empty defaults to br-lan (the only supported ingress)
	TProxyPort   int      // required transparent listener port
}

// Plan is an immutable, generation-bound Stage result. Kernel state is not
// changed until Apply succeeds and verifies the readback.
type Plan struct {
	Desired      Desired
	Table        string
	Generation   uint64
	PlanID       string
	FwMark       uint32
	RoutingTable int
	HookPriority int
	Ingress      string
	TProxyPort   int
	Rules        int
	exec         *executionPlan
}

// Applied is the last successfully applied and verified policy generation.
type Applied struct {
	Plan       Plan
	Table      string
	Rules      int
	AppliedAt  time.Time
	Generation uint64
}

// Status is a read-only comparison of expected and actual kernel state.
type Status struct {
	Present            bool
	Table              string
	Rules              int
	Mismatch           bool
	Owned              bool
	Generation         uint64
	ExpectedGeneration uint64
	ListenerReady      bool
	Emergency          bool
	Details            []string
}

// ListenerChecker is the approved integration boundary for Xray transparent
// listener readiness. A running Xray process alone is not proof of readiness.
// The production Xray Manager does not yet provide this contract; callers must
// inject an approved implementation (tests use a dedicated fake/listener).
type ListenerChecker interface {
	TProxyReady(ctx context.Context, port int) (bool, error)
}

// Policy is the Policy Manager contract (document 11 §3). Only the lifecycle
// operations in the initial slice are present on the existing interface.
type Policy interface {
	Stage(ctx context.Context, d Desired) (Plan, error)
	Apply(ctx context.Context, plan Plan) (Applied, error)
	Rollback(ctx context.Context, prev Applied) error
	Remove(ctx context.Context) error
	Status(ctx context.Context) (Status, error)
}

// Stub is the Stage-1 placeholder; every operation returns VM_ERR_UNSUPPORTED.
type Stub struct{}

// NewStub creates the placeholder implementation.
func NewStub() *Stub { return &Stub{} }

// Name implements core.Component.
func (*Stub) Name() string { return "policy" }

// Start implements core.Component; it performs no system actions.
func (*Stub) Start(context.Context) error { return nil }

// Stop implements core.Component; it performs no system actions.
func (*Stub) Stop(context.Context) error { return nil }

// Stage implements Policy; no rules are prepared.
func (*Stub) Stage(context.Context, Desired) (Plan, error) {
	return Plan{}, vmerrors.Unsupported("policy.stage", "Policy Manager and nftables (stage 3)")
}

// Apply implements Policy; no rules are applied.
func (*Stub) Apply(context.Context, Plan) (Applied, error) {
	return Applied{}, vmerrors.Unsupported("policy.apply", "Policy Manager and nftables (stage 3)")
}

// Rollback implements Policy; there is nothing to roll back.
func (*Stub) Rollback(context.Context, Applied) error {
	return vmerrors.Unsupported("policy.rollback", "policy rollback (stage 3)")
}

// Remove implements Policy; no rules are removed.
func (*Stub) Remove(context.Context) error {
	return vmerrors.Unsupported("policy.remove", "rule removal (stage 3)")
}

// Status implements Policy; there is no observable policy state.
func (*Stub) Status(context.Context) (Status, error) {
	return Status{}, vmerrors.Unsupported("policy.status", "policy status (stage 3)")
}
