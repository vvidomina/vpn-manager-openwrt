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
	Reason       string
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
	Mode               Mode
	Reason             string
	ListenerReady      bool
	Emergency          bool
	Details            []string
}

// TPROXY listener readiness vocabulary (Task 200). A boolean is never enough:
// readiness is a structured snapshot tied to one Xray process identity and one
// active configuration identity, with separate TCP and UDP socket evidence.
const (
	ReadinessReady    = "ready"
	ReadinessNotReady = "not_ready"
	ReadinessUnknown  = "unknown"

	// ListenerAddress is the wildcard IPv4 bind owned by Xray Manager.
	ListenerAddress = "0.0.0.0"
	// MaxReadinessAge bounds snapshot freshness; Policy Manager refuses older
	// evidence, missing identity fields and contradictory socket results.
	MaxReadinessAge = 5 * time.Second
	// ReadinessClockSkew tolerates small wall-clock differences between the
	// snapshot producer and the Policy Manager process.
	ReadinessClockSkew = time.Second
)

// SocketReadiness is the verification result for one transparent socket.
type SocketReadiness struct {
	Verified      bool   `json:"verified"`
	Address       string `json:"address"`
	Port          int    `json:"port"`
	IPTransparent bool   `json:"ip_transparent"`
	Error         string `json:"error,omitempty"`
}

// ListenerReadiness is the structured readiness snapshot provided by the Xray
// Manager. Policy Manager refuses Apply unless State is ready and every
// identity, freshness and socket field validates.
type ListenerReadiness struct {
	State            string          `json:"state"`
	Reason           string          `json:"reason,omitempty"`
	PID              int             `json:"pid"`
	StartTime        uint64          `json:"start_time"`
	ConfigGeneration uint64          `json:"config_generation"`
	ConfigHash       string          `json:"config_hash"`
	Address          string          `json:"address"`
	Port             int             `json:"port"`
	TCP              SocketReadiness `json:"tcp"`
	UDP              SocketReadiness `json:"udp"`
	Evidence         string          `json:"evidence"`
	SnapshotID       string          `json:"snapshot_id"`
	ObservedAt       time.Time       `json:"observed_at"`
}

// ListenerChecker is the approved integration boundary for Xray transparent
// listener readiness. A running Xray process alone is not proof of readiness.
type ListenerChecker interface {
	TProxyReadiness(ctx context.Context, port int) (ListenerReadiness, error)
}

// OffloadState is the effective state of one Flow Offload setting. Unknown is
// never presented or treated as disabled.
type OffloadState string

const (
	OffloadDisabled OffloadState = "disabled"
	OffloadEnabled  OffloadState = "enabled"
	OffloadUnknown  OffloadState = "unknown"
)

// FlowOffloadState is the shared D-27/D-54 capability result used by both
// Policy Manager preflight and the Dashboard.
type FlowOffloadState struct {
	Software OffloadState `json:"software"`
	Hardware OffloadState `json:"hardware"`
	Warning  bool         `json:"warning"`
	Detail   string       `json:"detail,omitempty"`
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
