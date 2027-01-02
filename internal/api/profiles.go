package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/engine"
	"github.com/vvidomina/vpn-manager-openwrt/internal/geodata"
	"github.com/vvidomina/vpn-manager-openwrt/internal/happ"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/txn"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// ProfileFeatures is the Profile Manager surface used by the ubus handler.
type ProfileFeatures interface {
	ListProfiles(ctx context.Context) ([]profiles.Profile, error)
	GetProfile(ctx context.Context, id string) (profiles.Profile, error)
	SaveProfile(ctx context.Context, p profiles.Profile, expectedRevision int) (profiles.Profile, error)
	RemoveProfile(ctx context.Context, id string) error
	AssignProfile(ctx context.Context, serverID, profileID string) error
	ListAssignments(ctx context.Context) ([]profiles.Assignment, error)
}

// SetProfiles registers the profile implementation.
func (s *Service) SetProfiles(p ProfileFeatures) { s.profiles = p }

// NewProfileFeatures adapts the Profile Manager to the ubus handler surface.
func NewProfileFeatures(m *profiles.Manager) ProfileFeatures {
	if m == nil {
		return nil
	}
	return profileAdapter{m: m}
}

type profileAdapter struct{ m *profiles.Manager }

func (a profileAdapter) ListProfiles(ctx context.Context) ([]profiles.Profile, error) {
	return a.m.List(ctx)
}
func (a profileAdapter) GetProfile(ctx context.Context, id string) (profiles.Profile, error) {
	return a.m.Get(ctx, id)
}
func (a profileAdapter) SaveProfile(ctx context.Context, p profiles.Profile, rev int) (profiles.Profile, error) {
	return a.m.Save(ctx, p, rev)
}
func (a profileAdapter) RemoveProfile(ctx context.Context, id string) error {
	return a.m.Remove(ctx, id)
}
func (a profileAdapter) AssignProfile(ctx context.Context, serverID, profileID string) error {
	return a.m.Assign(ctx, serverID, profileID)
}
func (a profileAdapter) ListAssignments(ctx context.Context) ([]profiles.Assignment, error) {
	return a.m.Assignments(ctx)
}

func (s *Service) profileCall(ctx context.Context, method string, args map[string]any) (map[string]any, error) {
	if method == "geodata_list" || method == "geodata_updater_info" {
		return s.geodataCall(ctx, method, args)
	}
	if s.profiles == nil {
		return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.profiles."+method,
			"profile storage is not available")
	}
	switch method {
	case "list":
		return s.profilesList(ctx)
	case "get":
		id := strArg(args, "id")
		if id == "" {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.profiles.get", "id is required")
		}
		p, err := s.profiles.GetProfile(ctx, id)
		if err != nil {
			return nil, err
		}
		return map[string]any{"profile": s.profileMap(ctx, p, s.selectionView(ctx))}, nil
	case "save":
		p, err := parseProfile(args["profile"])
		if err != nil {
			return nil, err
		}
		rev, err := optionalRevision(args)
		if err != nil {
			return nil, err
		}
		saved, err := s.profiles.SaveProfile(ctx, p, rev)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"id": saved.ID, "revision": int64(saved.Revision),
			"profile": s.profileMap(ctx, saved, s.selectionView(ctx)),
		}, nil
	case "remove":
		id := strArg(args, "id")
		if id == "" {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.profiles.remove", "id is required")
		}
		if !boolArg(args, "confirm") {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.profiles.remove", "confirm is required")
		}
		if err := s.refuseActiveProfileRemoval(ctx, id); err != nil {
			return nil, err
		}
		if err := s.profiles.RemoveProfile(ctx, id); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	case "assign":
		serverID := strArg(args, "server_id")
		profileID := strArg(args, "profile_id")
		if serverID == "" || profileID == "" {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.profiles.assign",
				"server_id and profile_id are required")
		}
		if s.features != nil {
			srv, err := s.features.Server(ctx, serverID)
			if err != nil {
				return nil, err
			}
			if srv.Restricted != profiles.IsRestrictedID(profileID) {
				return nil, vmerrors.New(vmerrors.CodeForbidden, "vpnmanager.profiles.assign",
					"a restricted subscription requires the restricted profile and vice versa")
			}
		}
		if err := s.profiles.AssignProfile(ctx, serverID, profileID); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	case "apply":
		return s.profileApply(ctx, args)
	case "preview":
		return s.profilePreview(ctx, args)
	case "happ_preview", "happ_import":
		return s.profileHAPP(ctx, method, args)
	}
	if strings.HasPrefix(method, "geodata_") || strings.HasPrefix(method, "upload_") {
		return s.geodataCall(ctx, method, args)
	}
	return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.profiles."+method,
		"method is not implemented in this phase")
}

func (s *Service) profilesList(ctx context.Context) (map[string]any, error) {
	items, err := s.profiles.ListProfiles(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.profiles.ListAssignments(ctx)
	if err != nil {
		return nil, assignmentReadError("vpnmanager.profiles.list", err)
	}
	assignments := make([]any, 0, len(list))
	for _, a := range list {
		assignments = append(assignments, map[string]any{"server_id": a.ServerID, "profile_id": a.ProfileID})
	}
	view := s.selectionView(ctx)
	configured := ""
	configRev := int64(0)
	if viewCfg, ok := s.configView(ctx); ok {
		configured = viewCfg.ConfirmedSettings.ActiveProfileID
		configRev = viewCfg.CandidateRevision
	}
	applied := ""
	if view != nil && view.Applied != nil {
		applied = view.Applied.ProfileID
	}
	out := make([]any, 0, len(items))
	for _, p := range items {
		out = append(out, s.profileMap(ctx, p, view))
	}
	res := map[string]any{
		"items": out, "assignments": assignments,
		"active_profile_id": configured, "applied_profile_id": applied,
		"config_revision": configRev,
	}
	if s.geodata != nil {
		res["references"] = geodataRefsMap(s.geodata.ReferenceMap(items))
	} else {
		res["references"] = map[string]any{}
	}
	return res, nil
}

func (s *Service) profileMap(ctx context.Context, p profiles.Profile, view *engine.SelectionView) map[string]any {
	state := presentedProfileState(p, view)
	if state != profiles.StateApplied && state != profiles.StatePendingReconnect && s.geodata != nil {
		if err := s.geodata.ValidateProfileReferences(ctx, p); err != nil {
			state = profiles.StateInvalid
		}
	}
	rules := make([]any, 0, len(p.Rules))
	for _, r := range p.Rules {
		rules = append(rules, ruleMap(r))
	}
	return map[string]any{
		"id": p.ID, "name": p.Name, "mode": string(p.Mode),
		"rules": rules, "default_action": string(p.DefaultAction),
		"domain_strategy": p.DomainStrategy,
		"revision":        int64(p.Revision), "state": state,
		"restricted": p.Restricted, "builtin": p.Builtin,
	}
}

func ruleMap(r profiles.Rule) map[string]any {
	m := map[string]any{"id": r.ID, "action": string(r.Action)}
	if len(r.ExactDomains) > 0 {
		m["exact_domains"] = stringSlice(r.ExactDomains)
	}
	if len(r.DomainSuffixes) > 0 {
		m["domain_suffixes"] = stringSlice(r.DomainSuffixes)
	}
	if len(r.IPs) > 0 {
		m["ips"] = stringSlice(r.IPs)
	}
	if r.GeoIP != nil {
		m["geoip"] = map[string]any{"dataset_id": r.GeoIP.DatasetID, "category": r.GeoIP.Category}
	}
	if r.GeoSite != nil {
		m["geosite"] = map[string]any{"dataset_id": r.GeoSite.DatasetID, "category": r.GeoSite.Category}
	}
	if len(r.Ports) > 0 {
		ports := make([]any, 0, len(r.Ports))
		for _, pr := range r.Ports {
			ports = append(ports, map[string]any{"from": int64(pr.From), "to": int64(pr.To)})
		}
		m["ports"] = ports
	}
	return m
}

func (s *Service) selectionView(ctx context.Context) *engine.SelectionView {
	if s.runtime == nil {
		return nil
	}
	view, err := s.runtime.Selection(ctx)
	if err != nil {
		return nil
	}
	return &view
}

func (s *Service) configView(ctx context.Context) (engine.ConfigView, bool) {
	cr, ok := s.runtime.(ConfigRuntime)
	if !ok || s.runtime == nil {
		return engine.ConfigView{}, false
	}
	view, err := cr.GetConfig(ctx)
	if err != nil {
		return engine.ConfigView{}, false
	}
	return view, true
}

func presentedProfileState(p profiles.Profile, view *engine.SelectionView) string {
	if view != nil && view.Applied != nil && view.Applied.ProfileID == p.ID {
		switch view.ApplicationState {
		case engine.ApplicationApplied:
			return profiles.StateApplied
		case engine.ApplicationPending:
			return profiles.StatePendingReconnect
		}
	}
	if p.State == profiles.StateApplied {
		return profiles.StateSaved
	}
	return p.State
}

func (s *Service) refuseActiveProfileRemoval(ctx context.Context, id string) error {
	if viewCfg, ok := s.configView(ctx); ok && viewCfg.Settings.ActiveProfileID == id {
		return vmerrors.New(vmerrors.CodeConflict, "vpnmanager.profiles.remove",
			"cannot remove the active profile; activate another profile first")
	}
	if view := s.selectionView(ctx); view != nil && view.Applied != nil && view.Applied.ProfileID == id {
		return vmerrors.New(vmerrors.CodeConflict, "vpnmanager.profiles.remove",
			"cannot remove the profile used by the running configuration")
	}
	return nil
}

func assignmentReadError(method string, err error) error {
	code := vmerrors.CodeOf(err)
	if code == "" {
		code = vmerrors.CodeStorage
	}
	return vmerrors.New(code, method, "saved assignments cannot be read")
}

func stringSlice(items []string) []any {
	out := make([]any, 0, len(items))
	for _, s := range items {
		out = append(out, s)
	}
	return out
}

func strictInt(raw any) (int, bool) {
	switch v := raw.(type) {
	case int:
		return v, true
	case int64:
		return int(v), true
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Trunc(v) != v ||
			v < float64(math.MinInt) || v > float64(math.MaxInt) {
			return 0, false
		}
		return int(v), true
	case json.Number:
		n, err := strconv.ParseInt(v.String(), 10, 64)
		if err != nil {
			return 0, false
		}
		return int(n), true
	default:
		return 0, false
	}
}

func optionalRevision(args map[string]any) (int, error) {
	raw, ok := args["expected_revision"]
	if !ok {
		return 0, nil
	}
	n, ok := strictInt(raw)
	if !ok || n < 0 {
		return 0, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.profiles.save",
			"expected_revision must be a non-negative integer")
	}
	return n, nil
}

func parseProfile(raw any) (profiles.Profile, error) {
	return parseProfileFor("vpnmanager.profiles.save", raw)
}

func parseProfileFor(method string, raw any) (profiles.Profile, error) {
	if raw == nil {
		return profiles.Profile{}, vmerrors.New(vmerrors.CodeInvalidArgument, method, "profile is required")
	}
	body, err := json.Marshal(raw)
	if err != nil {
		return profiles.Profile{}, vmerrors.New(vmerrors.CodeInvalidArgument, method, "profile must be an object")
	}
	p, err := profiles.ParseProfileJSON(body)
	if err != nil {
		code := vmerrors.CodeOf(err)
		if code == "" {
			code = vmerrors.CodeValidation
		}
		return profiles.Profile{}, vmerrors.New(code, method, err.Error())
	}
	return p, nil
}

var _ = base64.StdEncoding
var _ = fmt.Sprintf

func (s *Service) profileApply(ctx context.Context, args map[string]any) (map[string]any, error) {
	id := strArg(args, "id")
	if id == "" {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.profiles.apply", "id is required")
	}
	p, err := s.profiles.GetProfile(ctx, id)
	if err != nil {
		return nil, err
	}
	if s.geodata != nil {
		if _, err := p.CompileWith(ctx, s.geodata); err != nil {
			return nil, err
		}
		if err := s.geodata.ValidateProfileReferences(ctx, p); err != nil {
			return nil, vmerrors.New(vmerrors.CodeValidation, "vpnmanager.profiles.apply", err.Error())
		}
	}
	if s.transactions == nil || s.core == nil {
		return nil, vmerrors.New(vmerrors.CodeInvalidState, "vpnmanager.profiles.apply", "transaction manager is not available")
	}
	cr, ok := s.runtime.(ConfigRuntime)
	if !ok || s.runtime == nil {
		return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.profiles.apply", "engine is not available")
	}
	view, err := cr.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	if raw, exists := args["expected_revision"]; exists {
		expected, ok := strictInt(raw)
		if !ok || expected < 0 {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.profiles.apply",
				"expected_revision must be a non-negative integer")
		}
		if int64(expected) != view.CandidateRevision {
			return nil, vmerrors.New(vmerrors.CodeConflict, "vpnmanager.profiles.apply",
				"expected_revision does not match the current candidate revision")
		}
	}
	if view.Settings.Intent != config.IntentEnabled {
		return nil, vmerrors.New(vmerrors.CodeInvalidState, "vpnmanager.profiles.apply",
			"runtime intent is disabled; profile Apply requires enabled runtime intent")
	}
	previous := view.Settings
	cfg := previous
	cfg.ActiveProfileID = id
	saved, err := cr.SaveCandidateConfig(ctx, cfg, view.CandidateRevision)
	if err != nil {
		return nil, err
	}
	newRev := saved.CandidateRevision
	token := strArg(args, "client_token")
	opID, started, err := s.core.SubmitOperation("vpnmanager.profiles.apply", token)
	if err != nil {
		// The operation was refused. Do not leave the candidate pointing at a
		// profile that no transaction will ever publish.
		if rerr := restoreStagedProfileCandidate(context.Background(), cr, previous, id); rerr != nil {
			return nil, combineProfileApplyErrors(err, rerr)
		}
		return nil, err
	}
	if !started {
		return map[string]any{"op_id": opID}, nil
	}
	base := s.baseCtx
	if base == nil {
		base = context.Background()
	}
	_ = s.core.SetOperationProgress(opID, string(txn.PhasePrepare), 5)
	go func() {
		req := txn.Request{
			OpID: opID, Reason: "profiles.apply", ExpectedRevision: newRev, RevisionSet: true,
			ClientToken: token,
			OnPhase: func(phase txn.Phase) {
				_ = s.core.SetOperationProgress(opID, string(phase), phaseProgress(phase))
			},
		}
		op, applyErr := s.transactions.Begin(base, req)
		if applyErr == nil && op.State == txn.StateCommitted {
			if latest, verr := cr.GetConfig(base); verr == nil {
				_ = s.core.SetIntent(base, latest.ConfirmedSettings.Intent == config.IntentEnabled)
			}
		} else {
			if applyErr == nil {
				applyErr = vmerrors.New(vmerrors.CodeRolledBack, "vpnmanager.profiles.apply",
					"routing profile transaction did not commit")
			}
			if rerr := restoreStagedProfileCandidate(base, cr, previous, id); rerr != nil {
				applyErr = combineProfileApplyErrors(applyErr, rerr)
			}
		}
		_ = s.core.FinishOperation(opID, applyErr)
	}()
	return map[string]any{"op_id": opID, "expected_revision": newRev}, nil
}

// restoreStagedProfileCandidate removes only the staged ActiveProfileID from
// a failed profile Apply, preserving any unrelated candidate fields written
// concurrently. Each attempt re-reads the current candidate and saves with
// its expected revision, so a newer complete snapshot is never overwritten by
// a stale one. A revision conflict means another writer won; retry from the
// fresh candidate.
func restoreStagedProfileCandidate(ctx context.Context, cr ConfigRuntime, previous config.Config, profileID string) error {
	const maxAttempts = 8
	for attempt := 0; attempt < maxAttempts; attempt++ {
		current, err := cr.GetConfig(ctx)
		if err != nil {
			return err
		}
		if current.Settings.ActiveProfileID != profileID {
			return nil
		}
		restored := current.Settings
		restored.ActiveProfileID = previous.ActiveProfileID
		_, err = cr.SaveCandidateConfig(ctx, restored, current.CandidateRevision)
		if err == nil {
			return nil
		}
		if !vmerrors.Is(err, vmerrors.CodeConflict) {
			return err
		}
	}
	return vmerrors.New(vmerrors.CodeConflict, "vpnmanager.profiles.apply",
		"candidate changed concurrently during profile rollback")
}

func combineProfileApplyErrors(primary, restore error) error {
	if restore == nil {
		return primary
	}
	code := vmerrors.CodeInternal
	if primary != nil {
		if c := vmerrors.CodeOf(primary); c != "" {
			code = c
		}
	}
	if primary == nil {
		return vmerrors.Wrap(code, "vpnmanager.profiles.apply", fmt.Errorf("candidate restore failed: %w", restore))
	}
	return vmerrors.Wrap(code, "vpnmanager.profiles.apply", fmt.Errorf("%v; candidate restore failed: %w", primary, restore))
}

func (s *Service) profileHAPP(ctx context.Context, method string, args map[string]any) (map[string]any, error) {
	link := strArg(args, "link")
	providerJSON := strArg(args, "provider_json")
	if providerJSON == "" {
		providerJSON = strArg(args, "json")
	}
	if link != "" && providerJSON != "" {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.profiles."+method, "provide either link or provider_json, not both")
	}
	if link == "" && providerJSON == "" {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.profiles."+method, "link or provider_json is required")
	}
	opts := happ.ParseOptions{RouteOrder: strArg(args, "route_order")}
	var report happ.Report
	var err error
	if providerJSON != "" {
		report, err = happ.ParseJSON(providerJSON, opts)
	} else {
		report, err = happ.ParseLink(link, opts)
	}
	if err != nil {
		return nil, err
	}
	out := map[string]any{
		"report":                 happReportMap(report),
		"needs_route_order":      report.NeedsRouteOrder,
		"needs_url_confirmation": report.NeedsURLConfirmation,
		"complete":               report.Complete,
		"input_format":           report.InputFormat,
	}
	if method == "happ_preview" {
		return out, nil
	}
	if report.NeedsRouteOrder {
		out["requires_route_order"] = true
		return out, nil
	}
	if report.NeedsURLConfirmation && !boolArg(args, "confirm_urls") {
		out["requires_confirmation"] = true
		return out, nil
	}
	registered := make([]any, 0, len(report.Sources))
	for _, src := range report.Sources {
		if !src.Supported {
			return nil, vmerrors.New(vmerrors.CodeValidation, "vpnmanager.profiles.happ_import", src.Message)
		}
		if s.geodata == nil {
			return nil, vmerrors.New(vmerrors.CodeInvalidState, "vpnmanager.profiles.happ_import", "GeoData library is not available")
		}
		v, err := s.geodata.RegisterURL(ctx, src.DatasetID, src.Name, geodata.Kind(src.Kind), src.SourceName, src.URL, geodata.OriginHAPP)
		if err != nil {
			return nil, err
		}
		registered = append(registered, geodataViewMap(v))
	}
	saved, err := s.profiles.SaveProfile(ctx, report.Profile, 0)
	if err != nil {
		return nil, err
	}
	out["id"] = saved.ID
	out["revision"] = int64(saved.Revision)
	out["profile"] = s.profileMap(ctx, saved, s.selectionView(ctx))
	out["sources_registered"] = registered
	pending, err := s.happPendingGeoData(ctx, saved)
	if err != nil {
		return nil, err
	}
	out["geodata_pending"] = pending
	out["geodata_ready"] = len(pending) == 0
	return out, nil
}

// happPendingGeoData lists profile GeoData references whose local .dat is not
// available. URL registration is metadata only; Xray's native updater cannot
// bootstrap a missing file, so the import result must not present the profile
// as ready to apply until a matching local .dat is imported.
func (s *Service) happPendingGeoData(ctx context.Context, p profiles.Profile) ([]any, error) {
	pending := make([]any, 0)
	if s.geodata == nil {
		return pending, nil
	}
	seen := map[string]bool{}
	for _, ref := range p.GeoRefs() {
		if seen[ref.DatasetID] {
			continue
		}
		seen[ref.DatasetID] = true
		v, err := s.geodata.Get(ctx, ref.DatasetID)
		if err != nil {
			if !vmerrors.Is(err, vmerrors.CodeNotFound) {
				return nil, err
			}
			pending = append(pending, map[string]any{
				"dataset_id": ref.DatasetID, "available": false,
				"reason":      "GeoData dataset is not registered in the shared library",
				"next_action": "Register its source or import a matching local .dat before applying the profile",
			})
			continue
		}
		if v.Available {
			continue
		}
		pending = append(pending, map[string]any{
			"dataset_id": v.ID, "kind": string(v.Kind), "name": v.Name, "source_url": v.SourceURL,
			"available":   false,
			"reason":      "Required local .dat is missing; URL registration is metadata only and Xray's native updater updates existing files only",
			"next_action": "Press Download in the Builder for this dataset or import a matching local .dat before applying this profile",
			"limitation":  v.Limitation,
		})
	}
	return pending, nil
}

func geodataViewMap(v geodata.View) map[string]any {
	return map[string]any{
		"id": v.ID, "kind": string(v.Kind), "name": v.Name, "file": v.File,
		"origin": v.Origin, "system": v.System, "source_name": v.SourceName,
		"source_url": v.SourceURL, "provenance_url": v.ProvenanceURL,
		"pinned_revision": v.PinnedRevision, "pinned_commit": v.PinnedCommit,
		"license": v.License, "initial_sha256": v.InitialSHA256,
		"imported_filename": v.ImportedFilename, "available": v.Available,
		"size": v.Size, "modified_at": v.ModifiedAt,
		"categories":     stringSliceNonNil(v.Categories),
		"category_error": v.CategoryError, "update_configured": v.UpdateConfigured,
		"download_state": v.DownloadState, "download_error": v.DownloadError,
		"limitation": v.Limitation,
	}
}

func stringSliceNonNil(items []string) []any {
	if items == nil {
		return []any{}
	}
	return stringSlice(items)
}

func geodataRefsMap(refs map[string][]geodata.RefUse) map[string]any {
	out := map[string]any{}
	for id, uses := range refs {
		arr := make([]any, 0, len(uses))
		for _, u := range uses {
			arr = append(arr, map[string]any{
				"profile_id": u.ProfileID, "profile_name": u.ProfileName,
				"rule_index": int64(u.RuleIndex), "rule_id": u.RuleID,
				"field": u.Field, "category": u.Category,
			})
		}
		out[id] = arr
	}
	return out
}

func (s *Service) geodataCall(ctx context.Context, method string, args map[string]any) (map[string]any, error) {
	if s.geodata == nil {
		return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.profiles."+method, "GeoData library is not available")
	}
	switch method {
	case "geodata_list":
		views, err := s.geodata.List(ctx)
		if err != nil {
			return nil, err
		}
		info, err := s.geodata.UpdaterInfo(ctx)
		if err != nil {
			return nil, err
		}
		items := make([]any, 0, len(views))
		for _, v := range views {
			items = append(items, geodataViewMap(v))
		}
		refs := map[string]any{}
		if s.profiles != nil {
			if ps, perr := s.profiles.ListProfiles(ctx); perr == nil {
				refs = geodataRefsMap(s.geodata.ReferenceMap(ps))
			}
		}
		return map[string]any{
			"datasets": items, "references": refs,
			"updater": geodataUpdaterMap(info),
			"upstream": map[string]any{
				"repository": geodata.UpstreamRepository, "release": geodata.PinnedRelease,
				"commit": geodata.PinnedCommit,
			},
			"notices": stringSlice(geodata.NoticeFiles()),
		}, nil
	case "geodata_updater_info":
		info, err := s.geodata.UpdaterInfo(ctx)
		if err != nil {
			return nil, err
		}
		return geodataUpdaterMap(info), nil
	case "geodata_register_url":
		id := strArg(args, "id")
		name := strArg(args, "name")
		kind := geodata.Kind(strArg(args, "kind"))
		v, err := s.geodata.RegisterURL(ctx, id, name, kind, strArg(args, "source_name"), strArg(args, "source_url"), geodata.OriginUser)
		if err != nil {
			return nil, err
		}
		return map[string]any{"dataset": geodataViewMap(v)}, nil
	case "geodata_download":
		id := strArg(args, "id")
		if id == "" {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.profiles.geodata_download", "id is required")
		}
		v, err := s.geodata.Download(ctx, id)
		if err != nil {
			return nil, err
		}
		return map[string]any{"dataset": geodataViewMap(v)}, nil
	case "geodata_delete":
		id := strArg(args, "id")
		if id == "" {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.profiles.geodata_delete", "id is required")
		}
		if !boolArg(args, "confirm") {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.profiles.geodata_delete", "confirm is required")
		}
		var ps []profiles.Profile
		if s.profiles != nil {
			var err error
			ps, err = s.profiles.ListProfiles(ctx)
			if err != nil {
				return nil, err
			}
		}
		if err := s.geodata.Delete(ctx, id, ps); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	case "geodata_upload_begin":
		total, ok := strictInt(args["total_bytes"])
		if !ok || total <= 0 {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.profiles.geodata_upload_begin", "total_bytes must be a positive integer")
		}
		sess, err := s.geodata.BeginUpload(ctx, geodata.Kind(strArg(args, "kind")), strArg(args, "name"), strArg(args, "dataset_id"), strArg(args, "origin"), strArg(args, "filename"), int64(total))
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"upload_id": sess.ID, "kind": string(sess.Kind), "name": sess.Name,
			"dataset_id": sess.DatasetID, "filename": sess.Filename,
			"total_bytes": sess.TotalBytes, "max_chunk_bytes": int64(sess.MaxChunkBytes),
		}, nil
	case "geodata_upload_chunk":
		id := strArg(args, "upload_id")
		offset, ok := strictInt(args["offset"])
		if !ok || offset < 0 {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.profiles.geodata_upload_chunk", "offset must be a non-negative integer")
		}
		data, err := base64.StdEncoding.DecodeString(strArg(args, "data"))
		if err != nil {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.profiles.geodata_upload_chunk", "data must be base64")
		}
		if err := s.geodata.AppendUpload(ctx, id, int64(offset), data); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	case "geodata_upload_finish":
		v, err := s.geodata.FinishUpload(ctx, strArg(args, "upload_id"))
		if err != nil {
			return nil, err
		}
		return map[string]any{"dataset": geodataViewMap(v)}, nil
	case "geodata_upload_cancel":
		if err := s.geodata.CancelUpload(ctx, strArg(args, "upload_id")); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	case "geodata_categories":
		kind := strArg(args, "kind")
		query := strings.ToLower(strings.TrimSpace(strArg(args, "query")))
		views, err := s.geodata.List(ctx)
		if err != nil {
			return nil, err
		}
		items := make([]any, 0)
		for _, v := range views {
			if kind != "" && string(v.Kind) != kind {
				continue
			}
			for _, cat := range v.Categories {
				if query != "" && !strings.Contains(strings.ToLower(cat), query) && !strings.Contains(strings.ToLower(v.Name), query) {
					continue
				}
				items = append(items, map[string]any{
					"dataset_id": v.ID, "dataset_name": v.Name, "kind": string(v.Kind),
					"available": v.Available, "category": cat,
				})
			}
		}
		return map[string]any{"items": items}, nil
	}
	return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.profiles."+method, "method is not implemented in this phase")
}

func geodataUpdaterMap(info geodata.UpdaterInfo) map[string]any {
	assets := make([]any, 0, len(info.Assets))
	for _, a := range info.Assets {
		assets = append(assets, map[string]any{"url": a.URL, "file": a.File})
	}
	return map[string]any{
		"cron": info.Cron, "outbound": info.Outbound, "assets": assets,
		"limitations": stringSlice(info.Limitations),
	}
}

func happReportMap(r happ.Report) map[string]any {
	fields := make([]any, 0, len(r.Fields))
	for _, f := range r.Fields {
		fields = append(fields, map[string]any{"field": f.Field, "category": f.Category, "message": f.Message})
	}
	sources := make([]any, 0, len(r.Sources))
	for _, s := range r.Sources {
		sources = append(sources, map[string]any{
			"kind": s.Kind, "url": s.URL, "dataset_id": s.DatasetID, "name": s.Name,
			"source_name": s.SourceName, "canonical": s.Canonical,
			"requires_confirmation": s.RequiresConfirmation,
			"supported":             s.Supported, "message": s.Message,
		})
	}
	rules := make([]any, 0, len(r.Profile.Rules))
	for _, rule := range r.Profile.Rules {
		rules = append(rules, ruleMap(rule))
	}
	profile := map[string]any{
		"id": r.Profile.ID, "name": r.Profile.Name, "mode": string(r.Profile.Mode),
		"rules": rules, "default_action": string(r.Profile.DefaultAction),
		"domain_strategy": r.Profile.DomainStrategy,
		"revision":        int64(r.Profile.Revision), "state": r.Profile.State,
		"restricted": r.Profile.Restricted, "builtin": r.Profile.Builtin,
	}
	return map[string]any{
		"profile": profile, "fields": fields,
		"imported": stringSlice(r.Imported), "unsupported": stringSlice(r.Unsupported),
		"attention": stringSlice(r.Attention), "semantic_differences": stringSlice(r.SemanticDifferences),
		"sources": sources, "route_order": stringSlice(r.RouteOrder),
		"route_order_source":     r.RouteOrderSource,
		"needs_route_order":      r.NeedsRouteOrder,
		"needs_url_confirmation": r.NeedsURLConfirmation,
		"last_updated":           r.LastUpdated,
		"input_format":           r.InputFormat,
		"deferred_phase7":        stringSlice(r.DeferredPhase7),
		"complete":               r.Complete,
	}
}

var _ = fmt.Sprintf
