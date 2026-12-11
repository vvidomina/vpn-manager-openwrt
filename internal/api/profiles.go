package api

import (
	"context"
	"fmt"
	"strings"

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
			out = append(out, profileMap(p, view))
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
		return map[string]any{"profile": profileMap(p, s.selectionView(ctx))}, nil

	case "save":
		p, err := parseProfile(args["profile"])
		if err != nil {
			return nil, err
		}
		rev := int(intArg(args, "expected_revision"))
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

func profileMap(p profiles.Profile, view *engine.SelectionView) map[string]any {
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
		"state":           presentedProfileState(p, view),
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

func parseProfile(raw any) (profiles.Profile, error) {
	obj, ok := raw.(map[string]any)
	if !ok || obj == nil {
		return profiles.Profile{}, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.profiles.save",
			"profile is required")
	}
	p := profiles.Profile{
		ID:             strArg(obj, "id"),
		Name:           strArg(obj, "name"),
		DomainStrategy: strArg(obj, "domain_strategy"),
	}
	if v, ok := obj["global_proxy"].(bool); ok {
		p.GlobalProxy = v
	}
	if order, ok := obj["route_order"].([]any); ok {
		for _, item := range order {
			if category, ok := item.(string); ok {
				p.RouteOrder = append(p.RouteOrder, category)
			}
		}
	}
	if lists, ok := obj["lists"].(map[string]any); ok {
		var err error
		if p.Lists.Direct, err = parseRules(lists["direct"]); err != nil {
			return profiles.Profile{}, err
		}
		if p.Lists.Proxy, err = parseRules(lists["proxy"]); err != nil {
			return profiles.Profile{}, err
		}
	}
	return p, nil
}

func parseRules(raw any) ([]profiles.Rule, error) {
	if raw == nil {
		return []profiles.Rule{}, nil
	}
	arr, ok := raw.([]any)
	if !ok {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.profiles.save",
			"profile rule list must be an array")
	}
	out := make([]profiles.Rule, 0, len(arr))
	for _, item := range arr {
		obj, ok := item.(map[string]any)
		if !ok {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.profiles.save",
				"profile rule must be an object")
		}
		r := profiles.Rule{
			Type:  strArg(obj, "type"),
			Value: strArg(obj, "value"),
			Port:  int(intArg(obj, "port")),
		}
		out = append(out, r)
	}
	return out, nil
}

// validateProfileError keeps the error text free of the profile content.
func validateProfileError(err error) error {
	if vmerrors.CodeOf(err) == "" {
		return vmerrors.New(vmerrors.CodeValidation, "vpnmanager.profiles.save", fmt.Sprintf("%v", err))
	}
	return err
}

var _ = strings.TrimSpace
