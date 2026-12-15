package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"

	"github.com/vvidomina/vpn-manager-openwrt/internal/engine"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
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
	if s.profiles == nil {
		return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.profiles."+method,
			"profile storage is not available")
	}
	switch method {
	case "list":
		items, err := s.profiles.ListProfiles(ctx)
		if err != nil {
			return nil, err
		}
		// Saved server-to-profile assignments are part of the profile view:
		// the UI must show which profile each server uses. A failed read is
		// propagated: an empty list would claim that no assignment exists.
		list, err := s.profiles.ListAssignments(ctx)
		if err != nil {
			return nil, assignmentReadError("vpnmanager.profiles.list", err)
		}
		assignments := make([]any, 0, len(list))
		for _, a := range list {
			assignments = append(assignments, map[string]any{
				"server_id":  a.ServerID,
				"profile_id": a.ProfileID,
			})
		}
		view := s.selectionView(ctx)
		out := make([]any, 0, len(items))
		for _, p := range items {
			out = append(out, s.profileMap(ctx, p, view))
		}
		return map[string]any{"items": out, "assignments": assignments}, nil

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
		return map[string]any{"id": saved.ID, "revision": int64(saved.Revision)}, nil

	case "remove":
		id := strArg(args, "id")
		if id == "" {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.profiles.remove", "id is required")
		}
		if !boolArg(args, "confirm") {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.profiles.remove", "confirm is required")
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
	}
	return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.profiles."+method,
		"method is not implemented in this phase")
}

// geoAssetChecker is implemented by the engine. It lets the profile view mark
// a profile invalid when a required geo asset is absent, without making the API
// read the filesystem itself.
type geoAssetChecker interface {
	MissingGeoAssets(ctx context.Context, profileID string) ([]string, error)
}

func (s *Service) profileMap(ctx context.Context, p profiles.Profile, view *engine.SelectionView) map[string]any {
	state := presentedProfileState(p, view)
	if state != profiles.StateApplied && state != profiles.StatePendingReconnect {
		if checker, ok := s.runtime.(geoAssetChecker); ok {
			if missing, err := checker.MissingGeoAssets(ctx, p.ID); err == nil && len(missing) > 0 {
				state = profiles.StateInvalid
			}
		}
	}
	return map[string]any{
		"id":          p.ID,
		"name":        p.Name,
		"route_order": stringSlice(p.RouteOrder),
		"lists": map[string]any{
			"direct": ruleList(p.Lists.Direct),
			"proxy":  ruleList(p.Lists.Proxy),
		},
		"domain_strategy": p.DomainStrategy,
		"global_proxy":    p.GlobalProxy,
		"revision":        int64(p.Revision),
		"state":           state,
		"restricted":      p.Restricted,
		"builtin":         p.Builtin,
	}
}

// selectionView reads the application state once per request. A nil view means
// the engine cannot confirm anything, and no profile state is claimed.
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

// presentedProfileState reports the profile state for the API without a false
// claim. The active profile is "applied" only when the running child confirms
// its exact inputs, and "pending_reconnect" when the saved inputs differ. A
// persisted "applied" state is otherwise downgraded to "saved".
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

// assignmentReadError keeps the code of a failed assignment read and removes
// storage paths and internal detail from the public message.
func assignmentReadError(method string, err error) error {
	code := vmerrors.CodeOf(err)
	if code == "" {
		code = vmerrors.CodeStorage
	}
	return vmerrors.New(code, method, "saved assignments cannot be read")
}

func ruleList(items []profiles.Rule) []any {
	out := make([]any, 0, len(items))
	for _, r := range items {
		m := map[string]any{"type": r.Type, "value": r.Value}
		if r.Type == profiles.RulePort {
			m["port"] = int64(r.Port)
		}
		out = append(out, m)
	}
	return out
}

func stringSlice(items []string) []any {
	out := make([]any, 0, len(items))
	for _, s := range items {
		out = append(out, s)
	}
	return out
}

func profileValidationErr(format string, args ...any) error {
	return vmerrors.New(vmerrors.CodeValidation, "vpnmanager.profiles.save",
		fmt.Sprintf(format, args...))
}

// strictInt accepts only integral numeric values. Strings, booleans and
// fractional numbers are rejected instead of being silently truncated.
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

// parseProfile rejects missing, wrongly typed and invalid fields instead of
// substituting zero values. Defaults remain only where the API contract
// defines them: id is optional on create and profile normalization fills
// nothing that the caller omitted.
func parseProfile(raw any) (profiles.Profile, error) {
	obj, ok := raw.(map[string]any)
	if !ok || obj == nil {
		return profiles.Profile{}, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.profiles.save",
			"profile is required")
	}
	p := profiles.Profile{}
	if rawID, exists := obj["id"]; exists {
		id, ok := rawID.(string)
		if !ok {
			return profiles.Profile{}, profileValidationErr("profile field \"id\" must be a string")
		}
		p.ID = id
	}
	name, err := requiredString(obj, "name")
	if err != nil {
		return profiles.Profile{}, err
	}
	p.Name = name
	domainStrategy, err := requiredString(obj, "domain_strategy")
	if err != nil {
		return profiles.Profile{}, err
	}
	p.DomainStrategy = domainStrategy
	globalProxy, err := requiredBool(obj, "global_proxy")
	if err != nil {
		return profiles.Profile{}, err
	}
	p.GlobalProxy = globalProxy
	orderRaw, exists := obj["route_order"]
	if !exists {
		return profiles.Profile{}, profileValidationErr("profile field \"route_order\" is required")
	}
	order, ok := orderRaw.([]any)
	if !ok {
		return profiles.Profile{}, profileValidationErr("profile field \"route_order\" must be an array")
	}
	p.RouteOrder = make([]string, 0, len(order))
	for i, item := range order {
		category, ok := item.(string)
		if !ok {
			return profiles.Profile{}, profileValidationErr("profile field \"route_order\" element %d must be a string", i)
		}
		p.RouteOrder = append(p.RouteOrder, category)
	}
	listsRaw, exists := obj["lists"]
	if !exists {
		return profiles.Profile{}, profileValidationErr("profile field \"lists\" is required")
	}
	lists, ok := listsRaw.(map[string]any)
	if !ok || lists == nil {
		return profiles.Profile{}, profileValidationErr("profile field \"lists\" must be an object")
	}
	directRaw, exists := lists["direct"]
	if !exists {
		return profiles.Profile{}, profileValidationErr("profile field \"lists.direct\" is required")
	}
	proxyRaw, exists := lists["proxy"]
	if !exists {
		return profiles.Profile{}, profileValidationErr("profile field \"lists.proxy\" is required")
	}
	if p.Lists.Direct, err = parseRules(directRaw); err != nil {
		return profiles.Profile{}, err
	}
	if p.Lists.Proxy, err = parseRules(proxyRaw); err != nil {
		return profiles.Profile{}, err
	}
	if err := p.Validate(); err != nil {
		return profiles.Profile{}, err
	}
	return p, nil
}

func requiredString(obj map[string]any, key string) (string, error) {
	raw, exists := obj[key]
	if !exists {
		return "", profileValidationErr("profile field %q is required", key)
	}
	value, ok := raw.(string)
	if !ok {
		return "", profileValidationErr("profile field %q must be a string", key)
	}
	return value, nil
}

func requiredBool(obj map[string]any, key string) (bool, error) {
	raw, exists := obj[key]
	if !exists {
		return false, profileValidationErr("profile field %q is required", key)
	}
	value, ok := raw.(bool)
	if !ok {
		return false, profileValidationErr("profile field %q must be a boolean", key)
	}
	return value, nil
}

func parseRules(raw any) ([]profiles.Rule, error) {
	if raw == nil {
		return nil, profileValidationErr("profile rule list is required")
	}
	arr, ok := raw.([]any)
	if !ok {
		return nil, profileValidationErr("profile rule list must be an array")
	}
	out := make([]profiles.Rule, 0, len(arr))
	for i, item := range arr {
		obj, ok := item.(map[string]any)
		if !ok || obj == nil {
			return nil, profileValidationErr("profile rule %d must be an object", i)
		}
		ruleType, err := requiredString(obj, "type")
		if err != nil {
			return nil, profileValidationErr("profile rule %d field \"type\" is required and must be a string", i)
		}
		if ruleType == "" {
			return nil, profileValidationErr("profile rule %d field \"type\" must not be empty", i)
		}
		value, err := requiredString(obj, "value")
		if err != nil {
			return nil, profileValidationErr("profile rule %d field \"value\" is required and must be a string", i)
		}
		r := profiles.Rule{Type: ruleType, Value: value}
		if ruleType == profiles.RulePort {
			portRaw, exists := obj["port"]
			if !exists {
				return nil, profileValidationErr("profile rule %d port is required for port rules", i)
			}
			port, ok := strictInt(portRaw)
			if !ok {
				return nil, profileValidationErr("profile rule %d field \"port\" must be an integer", i)
			}
			r.Port = port
		} else if _, exists := obj["port"]; exists {
			return nil, profileValidationErr("profile rule %d field \"port\" is only valid for port rules", i)
		}
		out = append(out, r)
	}
	return out, nil
}
