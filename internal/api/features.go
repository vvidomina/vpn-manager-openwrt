package api

import (
	"context"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/engine"
	"github.com/vvidomina/vpn-manager-openwrt/internal/policy"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
	"github.com/vvidomina/vpn-manager-openwrt/internal/subscriptions"
	"github.com/vvidomina/vpn-manager-openwrt/internal/txn"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// Features is the subscription and server registry surface used by the ubus
// handler. A nil value keeps every feature method unsupported.
type Features interface {
	ListSubscriptions(ctx context.Context) ([]subscriptions.Subscription, error)
	AddSubscription(ctx context.Context, src subscriptions.Source, name string, restricted bool) (subscriptions.Subscription, subscriptions.Report, error)
	UpdateSubscription(ctx context.Context, id string) (subscriptions.Report, error)
	RemoveSubscription(ctx context.Context, id string) error
	ReorderSubscriptions(ctx context.Context, ids []string) error
	SubscriptionReport(ctx context.Context, id string) (subscriptions.Report, error)
	Servers(ctx context.Context, subscriptionID string) ([]subscriptions.Server, error)
	Server(ctx context.Context, id string) (subscriptions.Server, error)
	GetAutoUpdate(ctx context.Context) (subscriptions.AutoUpdate, error)
	SetAutoUpdate(ctx context.Context, enabled bool, intervalHours int) error
	PreviewSubscription(ctx context.Context, sid string, src subscriptions.Source, name string, restricted bool) (subscriptions.Preview, error)
	ConfirmSubscription(ctx context.Context, sid, previewID string, allowPartial bool) (subscriptions.Subscription, subscriptions.Report, error)
	CancelSubscriptionPreview(ctx context.Context, sid, previewID string) error
}

// SetFeatures registers the subscription and server implementation.
func (s *Service) SetFeatures(f Features) { s.features = f }

// Invoke executes one authorized ubus method. It is the single application
// handler behind the transport dispatcher.
func (s *Service) Invoke(ctx context.Context, object, method string, args map[string]any) (map[string]any, error) {
	switch object {
	case "vpnmanager":
		switch method {
		case "status":
			if s.core == nil {
				return nil, vmerrors.New(vmerrors.CodeInvalidState, "vpnmanager.status", "core is not available")
			}
			return s.statusResult(ctx), nil
		case "enable":
			if s.runtime == nil {
				return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.enable",
					"engine is not available")
			}
			serverID := strArg(args, "server_id")
			profileID := strArg(args, "profile_id")
			opID, err := s.startRuntime("vpnmanager.enable", strArg(args, "client_token"), func(ctx context.Context) error {
				if _, err := s.runtime.Enable(ctx, serverID, profileID); err != nil {
					return err
				}
				// The engine persists intent=enabled; publish the derived state so
				// status does not keep reporting DISABLED_BY_USER.
				return s.core.SetIntent(ctx, true)
			})
			if err != nil {
				return nil, err
			}
			return map[string]any{"op_id": opID}, nil
		case "disable":
			if s.runtime == nil {
				return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.disable",
					"engine is not available")
			}
			opID, err := s.startRuntime("vpnmanager.disable", strArg(args, "client_token"), func(ctx context.Context) error {
				if err := s.runtime.Disable(ctx); err != nil {
					return err
				}
				return s.core.SetIntent(ctx, false)
			})
			if err != nil {
				return nil, err
			}
			return map[string]any{"op_id": opID}, nil
		}
	case "vpnmanager.policy":
		switch method {
		case "status":
			if s.policy == nil {
				return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.policy.status",
					"policy manager is not available")
			}
			st, err := s.policy.Status(ctx)
			if err != nil {
				return nil, err
			}
			return policyStatusMap(st), nil
		case "remove":
			if s.policy == nil {
				return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.policy.remove",
					"policy manager is not available")
			}
			if err := s.policy.Recover(ctx); err != nil {
				return nil, err
			}
			return map[string]any{"ok": true}, nil
		}
	case "vpnmanager.config":
		return s.configCall(ctx, method, args)
	case "vpnmanager.profiles":
		return s.profileCall(ctx, method, args)
	case "vpnmanager.logs":
		return s.logsCall(ctx, method, args)
	case "vpnmanager.devices":
		return s.devicesCall(ctx, method, args)
	case "vpnmanager.operation":
		switch method {
		case "status":
			if s.core == nil {
				return nil, vmerrors.New(vmerrors.CodeInvalidState, "vpnmanager.operation.status", "core is not available")
			}
			return s.operationResult(ctx, args)
		}
	case "vpnmanager.subscriptions":
		return s.subscriptionCall(ctx, method, args)
	case "vpnmanager.servers":
		return s.serverCall(ctx, method, args)
	}
	return nil, vmerrors.New(vmerrors.CodeUnsupported, object+"."+method,
		"method is not implemented in this phase")
}

// statusObservations are the independently read backend facts used to derive
// the service state for vpnmanager.status. The Core snapshot owns intent,
// configuration and explicit failure/recovery states; process and policy are
// separate observations and are never inferred from a stored flag.
type statusObservations struct {
	Snap              state.Snapshot
	Transaction       map[string]any
	RuntimeConfigured bool
	ProcessKnown      bool
	ProcessRunning    bool
	PolicyKnown       bool
	Policy            map[string]any
}

// deriveStatusState reports the current service state from the observed
// process and policy facts. It never claims ACTIVE: real tunnel traffic (S6)
// is not probed by the product. A running Xray with an applied and
// synchronized local policy is therefore reported as
// DEGRADED/TRAFFIC_UNVERIFIED, and unknown observations as UNKNOWN.
func deriveStatusState(obs statusObservations) (state.State, string) {
	snap := obs.Snap
	if snap.Config == state.ConfigInvalid {
		return snap.State, snap.Reason
	}
	switch snap.State {
	case state.StateDegraded, state.StateUnknown, state.StateEmergencyDirect,
		state.StateMaintenance, state.StateWANDown:
		return snap.State, snap.Reason
	}
	if obs.Transaction != nil {
		if ts, _ := obs.Transaction["state"].(string); ts != "" {
			switch ts {
			case "rolling_back":
				return state.StateRollingBack, "ROLLING_BACK: transaction rollback is in progress"
			case "preparing", "validating", "preflight", "staging", "starting", "applying", "trial", "committing":
				return state.StateApplying, "APPLYING: transaction phase " + ts
			}
		}
	}
	intentEnabled, intentKnown := snapshotIntent(snap)
	if !intentKnown {
		return snap.State, snap.Reason
	}
	if !intentEnabled {
		if obs.RuntimeConfigured {
			if !obs.ProcessKnown {
				return state.StateUnknown, "UNKNOWN: Xray process state is not available"
			}
			if obs.ProcessRunning {
				return state.StateStopping, "STOPPING: Xray process is still present after disable"
			}
		}
		return state.StateDisabledByUser, "intent=disabled"
	}
	if !obs.RuntimeConfigured || !obs.ProcessKnown {
		return state.StateUnknown, "UNKNOWN: Xray process state is not available"
	}
	if !obs.ProcessRunning {
		return state.StateStarting, "Xray process is not running yet; startup is not complete"
	}
	if !obs.PolicyKnown || obs.Policy == nil {
		return state.StateUnknown, "UNKNOWN: policy state is not available"
	}
	emergency, _ := obs.Policy["emergency"].(bool)
	recoveryRequired, _ := obs.Policy["recovery_required"].(bool)
	if emergency {
		return state.StateDegraded, "DEGRADED/POLICY_EMERGENCY: policy recovery is required"
	}
	present, _ := obs.Policy["present"].(bool)
	mode, _ := obs.Policy["mode"].(string)
	synchronized, _ := obs.Policy["synchronized"].(bool)
	syncState, _ := obs.Policy["sync_state"].(string)
	if recoveryRequired || !present || mode != string(policy.ModeCapture) || !synchronized || syncState != string(policy.SyncSynchronized) {
		if syncState == string(policy.SyncUnknown) {
			return state.StateDegraded, "DEGRADED/POLICY_NOT_APPLIED: policy state is unknown"
		}
		return state.StateDegraded, "DEGRADED/POLICY_NOT_APPLIED: Xray is running but the policy is not applied and synchronized"
	}
	return state.StateDegraded, "DEGRADED/TRAFFIC_UNVERIFIED: Xray is running and the local policy is applied and synchronized, but real tunnel traffic is not verified"
}

func snapshotIntent(snap state.Snapshot) (enabled bool, known bool) {
	for _, sig := range snap.Signals {
		if sig.Name != state.SignalIntent || !sig.Known {
			continue
		}
		switch sig.Value {
		case "enabled":
			return true, true
		case "disabled":
			return false, true
		}
	}
	return false, false
}

func (s *Service) statusResult(ctx context.Context) map[string]any {
	snap := s.core.Status()
	policyView := s.policyStatusResult(ctx)
	_, policyFailed := policyView["error"]
	policyKnown := s.policy != nil && !policyFailed
	runtimeConfigured := s.runtime != nil
	processKnown := false
	processRunning := false
	var processView map[string]any
	if runtimeConfigured {
		if st, err := s.runtime.Process(ctx); err == nil {
			processKnown = true
			processRunning = st.Running
			processView = map[string]any{"running": st.Running, "pid": int64(st.PID)}
		}
	}
	var transactionView map[string]any
	if s.transactions != nil {
		if op, err := s.transactions.Latest(ctx); err == nil {
			transactionView = transactionMap(op)
		}
	}
	runtimeState, runtimeReason := deriveStatusState(statusObservations{
		Snap:              snap,
		Transaction:       transactionView,
		RuntimeConfigured: runtimeConfigured,
		ProcessKnown:      processKnown,
		ProcessRunning:    processRunning,
		PolicyKnown:       policyKnown,
		Policy:            policyView,
	})
	res := map[string]any{
		"api_version":  int64(1),
		"state":        string(runtimeState),
		"reason":       runtimeReason,
		"config":       string(snap.Config),
		"config_error": snap.ConfigError,
		"ready":        s.core.Ready(),
		"observed_at":  snap.ObservedAt.UTC().Format(time.RFC3339),
		"flow_offload": s.flowOffloadResult(ctx),
		"policy":       policyView,
	}
	if transactionView != nil {
		res["transaction"] = transactionView
	}
	if !runtimeConfigured {
		return res
	}
	if processKnown {
		res["process"] = processView
	}
	// Observability is an observation of the native service, never proof that
	// system traffic is routed through the tunnel. Convert it explicitly at
	// this boundary: the ubus serializer accepts only maps, slices and
	// primitives and silently drops Go structs.
	res["observability"] = observatoryMap(s.runtime.Observe(ctx))
	if view, err := s.runtime.Selection(ctx); err == nil {
		selection := map[string]any{
			"strategy":          view.Strategy,
			"mode":              view.Mode,
			"pending_reconnect": view.PendingReconnect,
			"application_state": view.ApplicationState,
		}
		if view.OverrideServerID != "" {
			selection["override_server_id"] = view.OverrideServerID
		}
		if view.Applied != nil {
			applied := map[string]any{
				"strategy":       view.Applied.Strategy,
				"selection_mode": view.Applied.SelectionMode,
				"profile_id":     view.Applied.ProfileID,
				"servers":        int64(view.Applied.Servers),
				"applied_at":     view.Applied.AppliedAt,
				"durable":        view.Applied.Durable,
			}
			if view.Applied.ManualServer != "" {
				applied["manual_server_id"] = view.Applied.ManualServer
			}
			selection["applied"] = applied
		}
		res["selection"] = selection
	}
	return res
}

// flowOffloadResult converts the shared Policy Manager capability result into
// the Dashboard view. A missing or failed probe is unknown with a warning so
// an unreadable state is never presented as disabled.
func (s *Service) flowOffloadResult(ctx context.Context) map[string]any {
	if s.flowOffload == nil {
		return map[string]any{
			"software": string(policy.OffloadUnknown),
			"hardware": string(policy.OffloadUnknown),
			"warning":  true,
			"detail":   "Flow Offload capability probe is unavailable",
		}
	}
	st := s.flowOffload.FlowOffload(ctx)
	out := map[string]any{
		"software": string(st.Software),
		"hardware": string(st.Hardware),
		"warning":  st.Warning,
	}
	if st.Detail != "" {
		out["detail"] = st.Detail
	}
	return out
}

// observatoryMap converts the engine view into ubus-supported values. Every
// field is listed explicitly, so adding an engine field cannot silently drop
// it from vpnmanager.status. Optional fields follow the API view tags.
func observatoryMap(view engine.ObservatoryView) map[string]any {
	servers := make([]any, 0, len(view.Servers))
	for _, rec := range view.Servers {
		servers = append(servers, observationMap(rec))
	}
	out := map[string]any{
		"state":       view.State,
		"error_code":  view.ErrorCode,
		"last_ok_ts":  view.LastOKTS,
		"observed_at": view.ObservedAt,
		"cold_start":  view.ColdStart,
		"strategy":    view.Strategy,
		"engine_down": view.EngineDown,
		"servers":     servers,
	}
	if view.Fallback != nil {
		out["fallback"] = map[string]any{
			"active": view.Fallback.Active,
			"mode":   view.Fallback.Mode,
			"source": view.Fallback.Source,
			"basis":  view.Fallback.Basis,
		}
	}
	return out
}

func observationMap(rec engine.Observation) map[string]any {
	return map[string]any{
		"server_id":    rec.ServerID,
		"outbound_tag": rec.OutboundTag,
		"alive":        rec.Alive,
		"delay_ms":     rec.DelayMS,
		"last_seen_ts": rec.LastSeen,
		"last_try_ts":  rec.LastTry,
		"fresh":        rec.Fresh,
		"selected":     rec.Selected,
	}
}

func (s *Service) operationResult(ctx context.Context, args map[string]any) (map[string]any, error) {
	id := strArg(args, "op_id")
	if id == "" {
		id = s.core.ActiveOperation()
	}
	st, err := s.core.Operation(id)
	if err != nil {
		return nil, err
	}
	out := map[string]any{
		"op_id":    st.ID,
		"type":     st.Type,
		"phase":    st.Phase,
		"state":    st.State,
		"progress": int64(st.Progress),
	}
	if st.Error != "" {
		out["error"] = st.Error
	}
	if s.transactions != nil && id != "" {
		if op, terr := s.transactions.Status(ctx, id); terr == nil {
			// The operation slot keeps its own state/phase/error fields. The
			// transaction's phase states (for example "validating") must stay
			// nested so a running operation is not mistaken for a finished one.
			out["transaction"] = transactionMap(op)
		}
	}
	return out, nil
}

// transactionMap converts the complete transaction status to ubus-safe
// primitives. READY_LOCAL is explicitly scoped as local runtime readiness and
// is never described as proof of VPN connectivity or external traffic.
func transactionMap(op txn.Operation) map[string]any {
	out := map[string]any{
		"operation_id": op.ID,
		"state":        string(op.State),
		"phase":        string(op.Phase),
		"result":       op.Result,
	}
	if op.Reason != "" {
		out["reason"] = op.Reason
	}
	if op.Error != "" {
		out["error"] = op.Error
	}
	if op.Revision != 0 {
		out["expected_revision"] = op.Revision
	}
	if op.SnapshotID != "" {
		out["snapshot_id"] = op.SnapshotID
	}
	if !op.StartedAt.IsZero() {
		out["started_at"] = op.StartedAt.UTC().Format(time.RFC3339Nano)
	}
	if !op.FinishedAt.IsZero() {
		out["finished_at"] = op.FinishedAt.UTC().Format(time.RFC3339Nano)
	}
	if op.P2 != nil {
		p2 := map[string]any{"status": op.P2.Status}
		if op.P2.Reason != "" {
			p2["reason"] = op.P2.Reason
		}
		out["p2"] = p2
	}
	if op.P6 != nil {
		p6 := map[string]any{
			"status": op.P6.Status,
			"scope":  "local_runtime_readiness_only",
			"note":   "READY_LOCAL confirms local runtime readiness only; it does not verify external VPN connectivity, server reachability or egress",
		}
		if op.P6.OperationID != "" {
			p6["operation_id"] = op.P6.OperationID
		}
		if op.P6.CandidateRevision != 0 {
			p6["candidate_revision"] = op.P6.CandidateRevision
		}
		if op.P6.ConfigSHA256 != "" {
			p6["config_sha256"] = op.P6.ConfigSHA256
		}
		if op.P6.PolicyGeneration != 0 {
			p6["policy_generation"] = op.P6.PolicyGeneration
		}
		if !op.P6.VerifiedAt.IsZero() {
			p6["verified_at"] = op.P6.VerifiedAt.UTC().Format(time.RFC3339Nano)
		}
		if op.P6.Reason != "" {
			p6["reason"] = op.P6.Reason
		}
		out["p6"] = p6
	}
	if op.Rollback != nil {
		rb := map[string]any{
			"attempted": op.Rollback.Attempted,
			"succeeded": op.Rollback.Succeeded,
			"degraded":  op.Rollback.Degraded,
		}
		if op.Rollback.Reason != "" {
			rb["reason"] = op.Rollback.Reason
		}
		if op.Rollback.Error != "" {
			rb["error"] = op.Rollback.Error
		}
		out["rollback"] = rb
	}
	if op.Commit != nil {
		cm := map[string]any{"snapshot_id": op.Commit.SnapshotID}
		if op.Commit.SnapshotSHA256 != "" {
			cm["snapshot_sha256"] = op.Commit.SnapshotSHA256
		}
		if op.Commit.ConfigSHA256 != "" {
			cm["config_sha256"] = op.Commit.ConfigSHA256
		}
		if op.Commit.PolicyGeneration != 0 {
			cm["policy_generation"] = op.Commit.PolicyGeneration
		}
		if !op.Commit.CommittedAt.IsZero() {
			cm["committed_at"] = op.Commit.CommittedAt.UTC().Format(time.RFC3339Nano)
		}
		out["commit"] = cm
	}
	if op.Recovery != nil {
		rc := map[string]any{
			"attempted": op.Recovery.Attempted,
			"succeeded": op.Recovery.Succeeded,
			"attempt":   int64(op.Recovery.Attempt),
		}
		if op.Recovery.Outcome != "" {
			rc["outcome"] = op.Recovery.Outcome
		}
		if op.Recovery.Reason != "" {
			rc["reason"] = op.Recovery.Reason
		}
		if !op.Recovery.FinishedAt.IsZero() {
			rc["finished_at"] = op.Recovery.FinishedAt.UTC().Format(time.RFC3339Nano)
		}
		out["recovery"] = rc
	}
	return out
}

// startUpdate runs one subscription update as the Core's single long
// operation. The call returns at once; the work uses the daemon context, not
// the request context, and the slot is always closed.
func (s *Service) startUpdate(id, token string) (string, error) {
	if s.core == nil {
		return "", vmerrors.New(vmerrors.CodeInvalidState, "vpnmanager.subscriptions.update", "core is not available")
	}
	opID, started, err := s.core.SubmitOperation("subscriptions.update", token)
	if err != nil {
		return "", err
	}
	if !started {
		// The same client token repeated a running request.
		return opID, nil
	}
	ctx := s.baseCtx
	if ctx == nil {
		ctx = context.Background()
	}
	_ = s.core.SetOperationProgress(opID, "download", 5)
	go func() {
		var opErr error
		defer func() {
			if r := recover(); r != nil {
				opErr = vmerrors.New(vmerrors.CodeInternal, "vpnmanager.subscriptions.update",
					"subscription update aborted by an internal error")
			}
			_ = s.core.FinishOperation(opID, opErr)
		}()
		_ = s.core.SetOperationProgress(opID, "parse", 50)
		if _, updateErr := s.features.UpdateSubscription(ctx, id); updateErr != nil {
			opErr = updateErr
			return
		}
		_ = s.core.SetOperationProgress(opID, "persist", 90)
	}()
	return opID, nil
}

func (s *Service) subscriptionCall(ctx context.Context, method string, args map[string]any) (map[string]any, error) {
	if s.features == nil {
		return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.subscriptions."+method,
			"subscription storage is not available")
	}
	switch method {
	case "list":
		items, err := s.features.ListSubscriptions(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]any, 0, len(items))
		for _, item := range items {
			out = append(out, subscriptionMap(item))
		}
		return map[string]any{"items": out}, nil

	case "add":
		src := subscriptions.Source{URL: strArg(args, "url"), File: strArg(args, "file"), JSON: strArg(args, "json")}
		sub, report, err := s.features.AddSubscription(ctx, src, strArg(args, "name"), boolArg(args, "restricted"))
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": sub.ID, "report": reportMap(report)}, nil

	case "preview":
		sid := strArg(args, "ubus_rpc_session")
		src := subscriptions.Source{URL: strArg(args, "url"), File: strArg(args, "file"), JSON: strArg(args, "json")}
		preview, err := s.features.PreviewSubscription(ctx, sid, src, strArg(args, "name"), boolArg(args, "restricted"))
		if err != nil {
			return nil, err
		}
		return previewMap(preview), nil

	case "confirm":
		previewID := strArg(args, "preview_id")
		if previewID == "" {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.subscriptions.confirm", "preview_id is required")
		}
		sid := strArg(args, "ubus_rpc_session")
		sub, report, err := s.features.ConfirmSubscription(ctx, sid, previewID, boolArg(args, "allow_partial"))
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": sub.ID, "report": reportMap(report)}, nil

	case "cancel_preview":
		previewID := strArg(args, "preview_id")
		if previewID == "" {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.subscriptions.cancel_preview", "preview_id is required")
		}
		if err := s.features.CancelSubscriptionPreview(ctx, strArg(args, "ubus_rpc_session"), previewID); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil

	case "update":
		id := strArg(args, "id")
		if id == "" {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.subscriptions.update", "id is required")
		}
		opID, err := s.startUpdate(id, strArg(args, "client_token"))
		if err != nil {
			return nil, err
		}
		// Long operation (document 12 section 1): the call returns op_id and
		// the state is published by vpnmanager.operation.status. The final
		// import report is read through vpnmanager.subscriptions.report.
		return map[string]any{"op_id": opID}, nil

	case "remove":
		id := strArg(args, "id")
		if id == "" {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.subscriptions.remove", "id is required")
		}
		if !boolArg(args, "confirm") {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.subscriptions.remove", "confirm is required")
		}
		if err := s.features.RemoveSubscription(ctx, id); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil

	case "reorder":
		ids, err := stringList(args, "ids")
		if err != nil {
			return nil, err
		}
		if err := s.features.ReorderSubscriptions(ctx, ids); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil

	case "report":
		id := strArg(args, "id")
		if id == "" {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.subscriptions.report", "id is required")
		}
		report, err := s.features.SubscriptionReport(ctx, id)
		if err != nil {
			return nil, err
		}
		return reportMap(report), nil

	case "get_autoupdate":
		policy, err := s.features.GetAutoUpdate(ctx)
		if err != nil {
			return nil, err
		}
		res := map[string]any{
			"enabled":        policy.Enabled,
			"interval_hours": int64(policy.IntervalHours),
		}
		if !policy.LastRun.IsZero() {
			res["last_run"] = policy.LastRun.UTC().Format(time.RFC3339)
		}
		if !policy.NextRun.IsZero() {
			res["next_run"] = policy.NextRun.UTC().Format(time.RFC3339)
		}
		return res, nil

	case "set_autoupdate":
		enabled := boolArg(args, "enabled")
		interval := int(intArg(args, "interval_hours"))
		if enabled && interval == 0 {
			interval = 24
		}
		if err := s.features.SetAutoUpdate(ctx, enabled, interval); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	}
	return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.subscriptions."+method,
		"method is not implemented in this phase")
}

func (s *Service) serverCall(ctx context.Context, method string, args map[string]any) (map[string]any, error) {
	if s.features == nil {
		return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.servers."+method,
			"subscription storage is not available")
	}
	switch method {
	case "list":
		all, err := s.features.Servers(ctx, strArg(args, "subscription_id"))
		if err != nil {
			return nil, err
		}
		offset := int(intArg(args, "offset"))
		if offset < 0 {
			offset = 0
		}
		limit := int(intArg(args, "limit"))
		if limit <= 0 || limit > 1000 {
			limit = 1000
		}
		if offset > len(all) {
			offset = len(all)
		}
		end := offset + limit
		if end > len(all) {
			end = len(all)
		}
		items := make([]any, 0, end-offset)
		for _, srv := range all[offset:end] {
			items = append(items, serverMap(srv.View()))
		}
		return map[string]any{"total": int64(len(all)), "items": items}, nil

	case "get":
		id := strArg(args, "id")
		if id == "" {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.servers.get", "id is required")
		}
		srv, err := s.features.Server(ctx, id)
		if err != nil {
			return nil, err
		}
		return map[string]any{"server": serverMap(srv.View())}, nil

	case "get_strategy":
		if s.runtime == nil {
			return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.servers.get_strategy",
				"engine is not available")
		}
		strategy, mode, override, err := s.runtime.GetStrategy(ctx)
		if err != nil {
			return nil, err
		}
		res := map[string]any{"strategy": strategy, "mode": mode}
		if override != "" {
			res["override_server_id"] = override
		}
		// Saved values are not applied values: report the application state so
		// a caller never reads a saved change as active.
		if view, selErr := s.runtime.Selection(ctx); selErr == nil {
			res["pending_reconnect"] = view.PendingReconnect
			res["application_state"] = view.ApplicationState
			if view.Applied != nil {
				res["applied"] = map[string]any{
					"strategy":       view.Applied.Strategy,
					"selection_mode": view.Applied.SelectionMode,
					"profile_id":     view.Applied.ProfileID,
					"servers":        int64(view.Applied.Servers),
				}
			}
		}
		return res, nil

	case "set_strategy":
		if s.runtime == nil {
			return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.servers.set_strategy",
				"engine is not available")
		}
		strategy := strArg(args, "strategy")
		if strategy == "" {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.servers.set_strategy",
				"strategy is required")
		}
		opID, err := s.startRuntime("vpnmanager.servers.set_strategy", strArg(args, "client_token"), func(ctx context.Context) error {
			return s.runtime.SetStrategy(ctx, strategy)
		})
		if err != nil {
			return nil, err
		}
		return map[string]any{"op_id": opID}, nil

	case "set_override":
		if s.runtime == nil {
			return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.servers.set_override",
				"engine is not available")
		}
		serverID := strArg(args, "server_id")
		opID, err := s.startRuntime("vpnmanager.servers.set_override", strArg(args, "client_token"), func(ctx context.Context) error {
			return s.runtime.SetOverride(ctx, serverID)
		})
		if err != nil {
			return nil, err
		}
		return map[string]any{"op_id": opID}, nil
	}
	return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.servers."+method,
		"method is not implemented in this phase")
}

func subscriptionMap(s subscriptions.Subscription) map[string]any {
	m := map[string]any{
		"id":         s.ID,
		"name":       s.Name,
		"restricted": s.Restricted,
		"state":      s.State,
		"order":      int64(s.Order),
		"servers":    int64(s.Servers),
	}
	if !s.UpdatedAt.IsZero() {
		m["updated_at"] = s.UpdatedAt.UTC().Format(time.RFC3339)
	}
	if s.LastError != "" {
		m["last_error"] = s.LastError
	}
	return m
}

// reportMap follows the approved report shape: accepted is a count, rejected
// is the list of rejected entries, reasons is the flat reason list.
func reportMap(r subscriptions.Report) map[string]any {
	reasons := make([]any, 0, len(r.Reasons))
	for _, reason := range r.Reasons {
		reasons = append(reasons, reason)
	}
	rejected := make([]any, 0, len(r.Entries))
	for _, entry := range r.Entries {
		rejected = append(rejected, map[string]any{
			"index":  int64(entry.Index),
			"reason": entry.Reason,
		})
	}
	return map[string]any{
		"accepted":         int64(r.Accepted),
		"rejected":         rejected,
		"reasons":          reasons,
		"format":           r.Format,
		"candidates":       int64(r.Candidates),
		"expanded":         int64(r.Expanded),
		"warnings":         r.Warnings,
		"ignored_sections": r.IgnoredSections,
	}
}

func previewMap(p subscriptions.Preview) map[string]any {
	servers := make([]any, 0, len(p.Servers))
	for _, srv := range p.Servers {
		servers = append(servers, map[string]any{
			"name":      srv.Name,
			"protocol":  srv.Protocol,
			"host":      srv.Host,
			"port":      int64(srv.Port),
			"transport": srv.Transport,
			"security":  srv.Security,
		})
	}
	rejections := make([]any, 0, len(p.Rejections))
	for _, entry := range p.Rejections {
		rejections = append(rejections, map[string]any{
			"index":  int64(entry.Index),
			"reason": entry.Reason,
		})
	}
	counts := map[string]any{}
	for key, value := range p.ProtocolCounts {
		counts[key] = int64(value)
	}
	return map[string]any{
		"preview_id":       p.ID,
		"expires_at":       p.ExpiresAt.UTC().Format(time.RFC3339),
		"format":           p.Format,
		"candidates":       int64(p.Candidates),
		"accepted":         int64(p.Accepted),
		"rejected_count":   int64(p.Rejected),
		"expanded":         int64(p.Expanded),
		"protocol_counts":  counts,
		"servers":          servers,
		"rejections":       rejections,
		"warnings":         p.Warnings,
		"ignored_sections": p.IgnoredSections,
	}
}

func serverMap(v subscriptions.ServerView) map[string]any {
	m := map[string]any{
		"id":              v.ID,
		"subscription_id": v.SubscriptionID,
		"protocol":        v.Protocol,
		"host":            v.Host,
		"port":            int64(v.Port),
		"transport":       v.Transport,
		"security":        v.Security,
		"name":            v.Name,
		"order":           int64(v.Order),
		"enabled":         v.Enabled,
		"restricted":      v.Restricted,
		"has_credentials": v.HasCredentials,
		"first_seen":      v.FirstSeen,
		"last_seen":       v.LastSeen,
	}
	for key, value := range map[string]string{
		"sni":            v.SNI,
		"fingerprint":    v.Fingerprint,
		"flow":           v.Flow,
		"path":           v.Path,
		"host_header":    v.HostHeader,
		"service_name":   v.ServiceName,
		"grpc_authority": v.GRPCAuthority,
		"xhttp_mode":     v.XHTTPMode,
		"spider_x":       v.SpiderX,
		"alpn":           v.Alpn,
	} {
		if value != "" {
			m[key] = value
		}
	}
	if v.GRPCMultiMode {
		m["grpc_multi_mode"] = true
	}
	for key, value := range map[string]int{
		"kcp_mtu":                v.KCPMTU,
		"kcp_tti":                v.KCPTTI,
		"kcp_uplink_capacity":    v.KCPUplink,
		"kcp_downlink_capacity":  v.KCPDownlink,
		"kcp_cwnd_multiplier":    v.KCPCwnd,
		"kcp_max_sending_window": v.KCPWindow,
	} {
		if value != 0 {
			m[key] = int64(value)
		}
	}
	return m
}

func strArg(args map[string]any, name string) string {
	if v, ok := args[name].(string); ok {
		return v
	}
	return ""
}

func boolArg(args map[string]any, name string) bool {
	if v, ok := args[name].(bool); ok {
		return v
	}
	return false
}

func intArg(args map[string]any, name string) int64 {
	switch v := args[name].(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	}
	return 0
}

func stringList(args map[string]any, name string) ([]string, error) {
	raw, ok := args[name].([]any)
	if !ok {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.subscriptions.reorder", "ids must be an array")
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		s, ok := item.(string)
		if !ok {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.subscriptions.reorder", "ids must contain strings")
		}
		out = append(out, s)
	}
	return out, nil
}

// policyStatusMap converts the Policy Manager status into ubus-supported
// primitive values. It is read-only and performs no kernel mutation.
func policyStatusMap(st policy.Status) map[string]any {
	out := map[string]any{
		"present":                  st.Present,
		"table":                    st.Table,
		"rules":                    int64(st.Rules),
		"mismatch":                 st.Mismatch,
		"backend_mismatch":         st.BackendMismatch,
		"desired_applied_mismatch": st.DesiredAppliedMismatch,
		"owned":                    st.Owned,
		"generation":               int64(st.Generation),
		"expected_generation":      int64(st.ExpectedGeneration),
		"mode":                     string(st.Mode),
		"reason":                   st.Reason,
		"listener_ready":           st.ListenerReady,
		"emergency":                st.Emergency,
		"synchronized":             st.Synchronized,
		"sync_state":               string(st.SyncState),
		"recovery_required":        st.RecoveryRequired,
		"reconcile_error":          st.ReconcileError,
		"desired_policy":           policyProjectionMap(st.DesiredPolicy),
		"applied_policy":           policyProjectionMap(st.AppliedPolicy),
	}
	details := make([]any, 0, len(st.Details))
	for _, d := range st.Details {
		details = append(details, d)
	}
	out["details"] = details
	return out
}

func policyProjectionMap(p *policy.PolicyProjection) any {
	if p == nil {
		return nil
	}
	macs := make([]any, 0, len(p.AlwaysDirect))
	for _, mac := range p.AlwaysDirect {
		macs = append(macs, mac)
	}
	ports := make([]any, 0, len(p.UDPAllowlist))
	for _, r := range p.UDPAllowlist {
		ports = append(ports, map[string]any{"from": int64(r.From), "to": int64(r.To)})
	}
	return map[string]any{
		"always_direct": macs,
		"udp_allowlist": ports,
	}
}

// policyStatusResult is used by vpnmanager.status and never mutates state.
func (s *Service) policyStatusResult(ctx context.Context) map[string]any {
	if s.policy == nil {
		return map[string]any{"error": "policy manager is not available"}
	}
	st, err := s.policy.Status(ctx)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	return policyStatusMap(st)
}
