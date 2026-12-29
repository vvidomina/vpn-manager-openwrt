package txn

import (
	"context"
	"os"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/policy"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

// Store is the durable persistence surface owned by internal/storage. The
// production *storage.Store implements it; tests may wrap the real store to
// inject controlled failures while keeping real atomic file writes.
type Store interface {
	Read(name string) ([]byte, error)
	Exists(name string) (bool, error)
	WriteAtomicOutcome(name string, data []byte, perm os.FileMode) (storage.WriteOutcome, error)
	Remove(name string) error
	EnsureDir(name string, perm os.FileMode) error
	EnsureRoot(perm os.FileMode) error
}

// Artifact is one candidate Xray configuration compiled and validated by the
// Xray Manager without changing process or persistent files.
type Artifact struct {
	ConfigJSON         []byte
	ConfigSHA256       string
	InputsSHA256       string
	Strategy           string
	SelectionMode      string
	ManualServer       string
	SavedStrategy      string
	SavedSelectionMode string
	SavedOverride      string
	RequestedServer    string
	RequestedProfile   string
	ProfileID          string
	ServerIDs          []string
	AppliedAt          time.Time
}

// OutboundObservation is the approved Observatory-based P2 input. Healthy is
// true only for fresh observation of a selected managed outbound.
type OutboundObservation struct {
	State   string
	Healthy bool
	Reason  string
}

// Engine is the narrow engine/Xray compilation surface owned by the Engine.
type Engine interface {
	PrepareCandidate(ctx context.Context, cfg config.Config) (Artifact, error)
	ObserveOutbound(ctx context.Context) (OutboundObservation, error)
	CurrentArtifact(ctx context.Context) ([]byte, error)
	ActivateCommitted(ctx context.Context, artifact Artifact) error
}

// Xray is the Xray Manager process and listener readiness surface.
type Xray interface {
	Status(ctx context.Context) (xray.Status, error)
	Start(ctx context.Context, configJSON []byte) (xray.Status, error)
	Stop(ctx context.Context) error
	TProxyReadiness(ctx context.Context, port int) (xray.ReadinessSnapshot, error)
}

// Policy is the Policy Manager transaction surface. Staging, activation,
// rollback and verification are owned by Policy Manager; the Transaction
// Manager never manipulates nftables, fwmarks, rules or routes.
type Policy interface {
	CurrentApplied(ctx context.Context) (policy.Applied, bool)
	BeginTransaction(ctx context.Context) (policy.Applied, bool, error)
	AbortTransaction(ctx context.Context) error
	StageTransaction(ctx context.Context, udp []policy.PortRange) (policy.Plan, error)
	ApplyTransaction(ctx context.Context, plan policy.Plan) (policy.Applied, error)
	VerifyTransaction(ctx context.Context, generation uint64, alwaysDirect []string, udp []policy.PortRange) (policy.Status, error)
	CommitTransaction(ctx context.Context) error
	RollbackTransaction(ctx context.Context, prev *policy.Applied) error
	Status(ctx context.Context) (policy.Status, error)
}
