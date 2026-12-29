// Package txn implements the production D-06 Transaction Manager.
//
// The Transaction Manager coordinates the complete P0–P8 Apply workflow and
// owns durable transaction state. Core owns operation serialization, Xray
// Manager owns the Xray process and listener, Policy Manager owns nftables,
// fwmarks, routing rules and interception, and internal/storage owns durable
// file primitives.
package txn

import (
	"context"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// Phase is one P0–P8 transaction phase (analysis/10 section 7.1).
type Phase string

const (
	PhasePrepare           Phase = "P0_PREPARE"
	PhaseValidate          Phase = "P1_VALIDATE"
	PhasePreflightOutbound Phase = "P2_PREFLIGHT_OUTBOUND"
	PhaseStagePolicy       Phase = "P3_STAGE_POLICY"
	PhaseStartEngine       Phase = "P4_START_ENGINE"
	PhaseApplyPolicy       Phase = "P5_APPLY_POLICY"
	PhaseTrial             Phase = "P6_TRIAL"
	PhaseLocalReadiness    Phase = PhaseTrial
	PhaseCommit            Phase = "P7_COMMIT"
	PhaseRollback          Phase = "P8_ROLLBACK"
)

// applyPhases is the ordered apply sequence P0–P7. P8 rollback runs only after
// a failure and is not part of the successful sequence.
var applyPhases = []Phase{
	PhasePrepare,
	PhaseValidate,
	PhasePreflightOutbound,
	PhaseStagePolicy,
	PhaseStartEngine,
	PhaseApplyPolicy,
	PhaseTrial,
	PhaseCommit,
}

// Phases returns a copy of the ordered P0–P7 phases.
func Phases() []Phase { return append([]Phase(nil), applyPhases...) }

// Valid reports whether p belongs to the P0–P8 phase model.
func (p Phase) Valid() bool {
	if p == PhaseRollback {
		return true
	}
	for _, known := range applyPhases {
		if p == known {
			return true
		}
	}
	return false
}

// OpState is the durable and observable state of one transaction operation.
type OpState string

const (
	StatePreparing      OpState = "preparing"
	StateValidating     OpState = "validating"
	StatePreflight      OpState = "preflight"
	StateStaging        OpState = "staging"
	StateStarting       OpState = "starting"
	StateApplying       OpState = "applying"
	StateTrial          OpState = "trial"
	StateCommitting     OpState = "committing"
	StateCommitted      OpState = "committed"
	StateRollingBack    OpState = "rolling_back"
	StateRolledBack     OpState = "rolled_back"
	StateRollbackFailed OpState = "rollback_failed"
	StateFailed         OpState = "failed"
	StateRecoveryFailed OpState = "recovery_failed"
)

// Request starts one serialized Apply transaction.
type Request struct {
	OpID             string
	Reason           string
	ConfigRevision   string // legacy textual form; ExpectedRevision is authoritative
	ExpectedRevision int64
	RevisionSet      bool
	ClientToken      string
	// OnPhase is called as the transaction enters each phase. It is used by
	// the API to update Core operation progress; it is never persisted.
	OnPhase func(Phase)
}

// P2Result records the S-1 outbound preflight outcome.
type P2Result struct {
	Status string `json:"status"` // PASS, FAIL or SKIPPED
	Reason string `json:"reason,omitempty"`
}

// P6Result records the owner-approved local readiness result. READY_LOCAL is
// never proof of external VPN reachability, egress or traffic connectivity.
type P6Result struct {
	Status            string    `json:"status"` // READY_LOCAL, FAIL or SKIPPED
	OperationID       string    `json:"operation_id,omitempty"`
	CandidateRevision int64     `json:"candidate_revision,omitempty"`
	ConfigSHA256      string    `json:"config_sha256,omitempty"`
	PolicyGeneration  uint64    `json:"policy_generation,omitempty"`
	VerifiedAt        time.Time `json:"verified_at,omitempty"`
	Reason            string    `json:"reason,omitempty"`
	Scope             string    `json:"scope,omitempty"`
}

// RollbackResult records P8 separately from the original failure.
type RollbackResult struct {
	Attempted bool   `json:"attempted"`
	Succeeded bool   `json:"succeeded"`
	Reason    string `json:"reason,omitempty"`
	Error     string `json:"error,omitempty"`
	Degraded  bool   `json:"degraded"`
}

// CommitResult records the durable P7 publication outcome.
type CommitResult struct {
	SnapshotID       string    `json:"snapshot_id,omitempty"`
	SnapshotSHA256   string    `json:"snapshot_sha256,omitempty"`
	ConfigSHA256     string    `json:"config_sha256,omitempty"`
	PolicyGeneration uint64    `json:"policy_generation,omitempty"`
	CommittedAt      time.Time `json:"committed_at,omitempty"`
}

// RecoveryInfo records startup recovery diagnostics.
type RecoveryInfo struct {
	Attempted  bool      `json:"attempted"`
	Succeeded  bool      `json:"succeeded"`
	Outcome    string    `json:"outcome,omitempty"`
	Reason     string    `json:"reason,omitempty"`
	Attempt    int       `json:"attempt,omitempty"`
	FinishedAt time.Time `json:"finished_at,omitempty"`
}

// Operation is the complete observable transaction status. It is returned by
// Status, persisted in the journal and surfaced through API/UI diagnostics.
type Operation struct {
	ID         string          `json:"operation_id"`
	State      OpState         `json:"state"`
	Phase      Phase           `json:"phase"`
	Reason     string          `json:"reason,omitempty"`
	StartedAt  time.Time       `json:"started_at,omitempty"`
	FinishedAt time.Time       `json:"finished_at,omitempty"`
	Result     string          `json:"result,omitempty"`
	Error      string          `json:"error,omitempty"`
	Revision   int64           `json:"expected_revision,omitempty"`
	SnapshotID string          `json:"snapshot_id,omitempty"`
	P2         *P2Result       `json:"p2,omitempty"`
	P6         *P6Result       `json:"p6,omitempty"`
	Rollback   *RollbackResult `json:"rollback,omitempty"`
	Commit     *CommitResult   `json:"commit,omitempty"`
	Recovery   *RecoveryInfo   `json:"recovery,omitempty"`
}

// RecoveryReport is the result of automatic or explicit transaction recovery.
type RecoveryReport struct {
	Recovered bool     `json:"recovered"`
	State     string   `json:"state"`
	Outcome   string   `json:"outcome,omitempty"`
	Reason    string   `json:"reason,omitempty"`
	Attempt   int      `json:"attempt,omitempty"`
	Discarded []string `json:"discarded,omitempty"`
}

// Transactions is the Transaction Manager contract used by Core and API.
type Transactions interface {
	Begin(ctx context.Context, req Request) (Operation, error)
	Status(ctx context.Context, opID string) (Operation, error)
	Latest(ctx context.Context) (Operation, error)
	Rollback(ctx context.Context, opID string, reason string) error
	Recover(ctx context.Context) (RecoveryReport, error)
	ReconcileRuntime(ctx context.Context) error
}

// Stub is retained only for focused unit tests of callers. Production
// vpnmand must register NewManager, never NewStub.
type Stub struct{}

// NewStub creates an unsupported Transaction Manager stub.
func NewStub() *Stub { return &Stub{} }

// Name implements core.Component.
func (*Stub) Name() string { return "txn" }

// Start implements core.Component; it creates no journal.
func (*Stub) Start(ctx context.Context) error { return nil }

// Stop implements core.Component.
func (*Stub) Stop(ctx context.Context) error { return nil }

// Begin implements Transactions; no transaction starts.
func (*Stub) Begin(ctx context.Context, req Request) (Operation, error) {
	return Operation{}, vmerrors.Unsupported("txn.begin", "transaction manager (stage 3)")
}

// Status implements Transactions; no operation status exists.
func (*Stub) Status(ctx context.Context, opID string) (Operation, error) {
	return Operation{}, vmerrors.Unsupported("txn.status", "transaction status (stage 3)")
}

// Latest implements Transactions; no operation exists.
func (*Stub) Latest(ctx context.Context) (Operation, error) {
	return Operation{}, vmerrors.Unsupported("txn.latest", "transaction status (stage 3)")
}

// Rollback implements Transactions; no rollback runs.
func (*Stub) Rollback(ctx context.Context, opID string, reason string) error {
	return vmerrors.Unsupported("txn.rollback", "transaction rollback (stage 3)")
}

// Recover implements Transactions; no recovery runs.
func (*Stub) Recover(ctx context.Context) (RecoveryReport, error) {
	return RecoveryReport{}, vmerrors.Unsupported("txn.recover", "crash recovery (stage 3)")
}

// ReconcileRuntime implements Transactions; no recovery is pending.
func (*Stub) ReconcileRuntime(ctx context.Context) error { return nil }
