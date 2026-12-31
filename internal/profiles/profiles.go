package profiles

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"

	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// Options configures the Profile Manager. The storage must be the initialized
// persistent store: the manager never creates its own writer.
type Options struct {
	Store  *storage.Store
	Logger logging.Logger
}

// Manager implements the Profile Manager (document 11 section 9). It owns
// profiles.json and assignments.json only. Server selection stays in
// settings.json and is not touched here.
type Manager struct {
	fs  *fileStore
	log logging.Logger
	mu  sync.Mutex

	validate func(context.Context, Profile) error
	resolver GeoDataResolver
}

// SetValidator installs the shared GeoData reference validator used before a
// profile is persisted. It must not call back into the Profile Manager.
func (m *Manager) SetValidator(v func(context.Context, Profile) error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.validate = v
}

// SetGeoResolver installs the shared GeoData category resolver used by Compile
// for exact cross-family AND intersections. It must not call back into the
// Profile Manager.
func (m *Manager) SetGeoResolver(r GeoDataResolver) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.resolver = r
}

// New creates the manager. No file is written until a mutating call runs.
func New(opts Options) (*Manager, error) {
	if opts.Store == nil {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "profiles.new", "storage is not provided")
	}
	return &Manager{fs: &fileStore{store: opts.Store}, log: opts.Logger}, nil
}

// Name implements core.Component.
func (*Manager) Name() string { return "profiles" }

// Start publishes the built-in profiles once. A storage error is reported and
// does not stop the daemon: the API then reports the missing profiles instead
// of inventing them.
func (m *Manager) Start(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.ensureDefaultsLocked()
}

// Stop implements core.Component. The manager owns no background work.
func (*Manager) Stop(ctx context.Context) error { return nil }

func (m *Manager) ensureDefaultsLocked() error {
	items, err := m.fs.loadProfiles()
	if err != nil {
		return err
	}
	changed := false
	have := map[string]bool{}
	for _, p := range items {
		have[p.ID] = true
	}
	if !have[restrictedID] {
		items = append(items, RestrictedProfile())
		changed = true
	}
	if !have[defaultID] {
		items = append(items, DefaultProfile())
		changed = true
	}
	if !changed {
		return nil
	}
	if w := m.fs.saveProfiles(items); w.err != nil {
		return storageProblem("profiles.start", w)
	}
	return nil
}

// List returns every profile. The built-in profiles are created on Start; a
// missing file simply has no profiles.
func (m *Manager) List(ctx context.Context) ([]Profile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	items, err := m.fs.loadProfiles()
	if err != nil {
		return nil, err
	}
	out := make([]Profile, 0, len(items))
	for _, p := range items {
		p.Normalize()
		out = append(out, p)
	}
	return out, nil
}

// Get returns one profile.
func (m *Manager) Get(ctx context.Context, id string) (Profile, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Profile{}, vmerrors.New(vmerrors.CodeInvalidArgument, "profiles.get", "id is required")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	items, err := m.fs.loadProfiles()
	if err != nil {
		return Profile{}, err
	}
	for _, p := range items {
		if p.ID == id {
			p.Normalize()
			return p, nil
		}
	}
	return Profile{}, vmerrors.New(vmerrors.CodeNotFound, "profiles.get", "profile not found")
}

// Save creates or replaces a profile. An invalid profile is rejected and never
// replaces the stored one. The protected profile cannot be edited.
func (m *Manager) Save(ctx context.Context, p Profile, expectedRevision int) (Profile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	p.ID = strings.TrimSpace(p.ID)
	if p.ID == restrictedID {
		return Profile{}, vmerrors.New(vmerrors.CodeForbidden, "profiles.save",
			"the restricted profile cannot be modified")
	}
	if p.Restricted {
		return Profile{}, vmerrors.New(vmerrors.CodeForbidden, "profiles.save",
			"a profile cannot be marked restricted by the user")
	}
	p.Name = strings.TrimSpace(p.Name)
	p.Normalize()
	if len(p.ID) > maxIDLength {
		return Profile{}, vmerrors.New(vmerrors.CodeValidation, "profiles.save", "profile id is too long")
	}
	if err := p.Validate(); err != nil {
		return Profile{}, err
	}
	if m.validate != nil {
		if err := m.validate(ctx, p); err != nil {
			return Profile{}, err
		}
	}

	items, err := m.fs.loadProfiles()
	if err != nil {
		return Profile{}, err
	}
	idx := -1
	for i := range items {
		if items[i].ID == p.ID {
			idx = i
			break
		}
	}
	if idx >= 0 {
		stored := items[idx]
		if stored.Restricted {
			return Profile{}, vmerrors.New(vmerrors.CodeForbidden, "profiles.save",
				"the restricted profile cannot be modified")
		}
		if expectedRevision > 0 && stored.Revision != expectedRevision {
			return Profile{}, vmerrors.New(vmerrors.CodeConflict, "profiles.save",
				fmt.Sprintf("profile revision changed (expected %d, current %d)", expectedRevision, stored.Revision))
		}
		p.ID = stored.ID
		p.Builtin = stored.Builtin
		p.Restricted = stored.Restricted
		p.Revision = stored.Revision + 1
		p.State = StateSaved
		items[idx] = p
	} else {
		if expectedRevision > 0 {
			return Profile{}, vmerrors.New(vmerrors.CodeConflict, "profiles.save",
				"profile does not exist at the expected revision")
		}
		if len(items) >= MaxProfiles {
			return Profile{}, vmerrors.New(vmerrors.CodeStorage, "profiles.save", "profile limit reached")
		}
		id, err := newProfileID()
		if err != nil {
			return Profile{}, vmerrors.Wrap(vmerrors.CodeInternal, "profiles.save", err)
		}
		p.ID = id
		p.Revision = 1
		p.State = StateSaved
		p.Builtin = false
		items = append(items, p)
	}
	if w := m.fs.saveProfiles(items); w.err != nil {
		return Profile{}, storageProblem("profiles.save", w)
	}
	m.info("profile saved", "id", p.ID, "revision", p.Revision)
	return p, nil
}

// Remove deletes a profile and every assignment that references it. The
// protected profile cannot be removed.
func (m *Manager) Remove(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return vmerrors.New(vmerrors.CodeInvalidArgument, "profiles.remove", "id is required")
	}
	if id == restrictedID {
		return vmerrors.New(vmerrors.CodeForbidden, "profiles.remove",
			"the restricted profile cannot be removed")
	}
	if id == defaultID {
		return vmerrors.New(vmerrors.CodeForbidden, "profiles.remove",
			"the default profile cannot be removed")
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	items, err := m.fs.loadProfiles()
	if err != nil {
		return err
	}
	idx := -1
	for i := range items {
		if items[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return vmerrors.New(vmerrors.CodeNotFound, "profiles.remove", "profile not found")
	}
	if items[idx].Restricted {
		return vmerrors.New(vmerrors.CodeForbidden, "profiles.remove",
			"the restricted profile cannot be removed")
	}
	if items[idx].Builtin {
		return vmerrors.New(vmerrors.CodeForbidden, "profiles.remove",
			"built-in profiles cannot be removed")
	}
	// Order is part of the safety contract. assignments.json is published
	// first: if the second write fails, assignments no longer reference the
	// profile and the profile still exists. The opposite order could leave a
	// stale assignment that the compiler must never see.
	assignments, err := m.fs.loadAssignments()
	if err != nil {
		return err
	}
	filtered := make([]Assignment, 0, len(assignments))
	for _, a := range assignments {
		if a.ProfileID != id {
			filtered = append(filtered, a)
		}
	}
	if len(filtered) != len(assignments) {
		if w := m.fs.saveAssignments(filtered); w.err != nil {
			return storageProblem("profiles.remove.assignments", w)
		}
	}

	kept := append([]Profile(nil), items[:idx]...)
	kept = append(kept, items[idx+1:]...)
	if w := m.fs.saveProfiles(kept); w.err != nil {
		return storageProblem("profiles.remove", w)
	}
	m.info("profile removed", "id", id)
	return nil
}

// Assign binds one server to one profile. A previous assignment of that server
// is replaced. The profile must exist.
func (m *Manager) Assign(ctx context.Context, serverID, profileID string) error {
	serverID = strings.TrimSpace(serverID)
	profileID = strings.TrimSpace(profileID)
	if serverID == "" || profileID == "" {
		return vmerrors.New(vmerrors.CodeInvalidArgument, "profiles.assign",
			"server_id and profile_id are required")
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	items, err := m.fs.loadProfiles()
	if err != nil {
		return err
	}
	found := false
	for _, p := range items {
		if p.ID == profileID {
			found = true
			break
		}
	}
	if !found {
		return vmerrors.New(vmerrors.CodeNotFound, "profiles.assign", "profile not found")
	}
	assignments, err := m.fs.loadAssignments()
	if err != nil {
		return err
	}
	replaced := false
	for i := range assignments {
		if assignments[i].ServerID == serverID {
			assignments[i].ProfileID = profileID
			replaced = true
			break
		}
	}
	if !replaced {
		assignments = append(assignments, Assignment{ServerID: serverID, ProfileID: profileID})
	}
	if err := ValidateAssignments(assignments, profileSet(items)); err != nil {
		return err
	}
	if w := m.fs.saveAssignments(assignments); w.err != nil {
		return storageProblem("profiles.assign", w)
	}
	m.info("profile assigned", "server_id", serverID, "profile_id", profileID)
	return nil
}

// Assignments returns a copy of the saved server-to-profile assignments.
func (m *Manager) Assignments(ctx context.Context) ([]Assignment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	items, err := m.fs.loadAssignments()
	if err != nil {
		return nil, err
	}
	SortAssignments(items)
	return items, nil
}

// ProfileForServer returns the assigned profile ID for a server, or "".
func (m *Manager) ProfileForServer(ctx context.Context, serverID string) (string, error) {
	items, err := m.Assignments(ctx)
	if err != nil {
		return "", err
	}
	for _, a := range items {
		if a.ServerID == serverID {
			return a.ProfileID, nil
		}
	}
	return "", nil
}

// Compile returns the deterministic rule set of a stored profile.
func (m *Manager) Compile(ctx context.Context, id string) (Ruleset, error) {
	p, err := m.Get(ctx, id)
	if err != nil {
		return Ruleset{}, err
	}
	m.mu.Lock()
	resolver := m.resolver
	m.mu.Unlock()
	return p.CompileWith(ctx, resolver)
}

// SetPending marks a profile as pending_reconnect after a saved change while
// the VPN stays active (D-13). The state persists until the next reconnection.
func (m *Manager) SetPending(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return vmerrors.New(vmerrors.CodeInvalidArgument, "profiles.set_pending", "id is required")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	items, err := m.fs.loadProfiles()
	if err != nil {
		return err
	}
	for i := range items {
		if items[i].ID != id {
			continue
		}
		if items[i].State == StatePendingReconnect {
			return nil
		}
		items[i].State = StatePendingReconnect
		if w := m.fs.saveProfiles(items); w.err != nil {
			return storageProblem("profiles.set_pending", w)
		}
		return nil
	}
	return vmerrors.New(vmerrors.CodeNotFound, "profiles.set_pending", "profile not found")
}

// ReconcileServers removes assignments that reference server IDs no longer
// present in the published set. Profiles are preserved. The call is
// idempotent and returns how many stale assignments were removed.
func (m *Manager) ReconcileServers(ctx context.Context, serverIDs []string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	assignments, err := m.fs.loadAssignments()
	if err != nil {
		return 0, err
	}
	if len(assignments) == 0 {
		return 0, nil
	}
	valid := make(map[string]bool, len(serverIDs))
	for _, id := range serverIDs {
		valid[id] = true
	}
	kept := make([]Assignment, 0, len(assignments))
	removed := 0
	for _, a := range assignments {
		if valid[a.ServerID] {
			kept = append(kept, a)
			continue
		}
		removed++
	}
	if removed == 0 {
		return 0, nil
	}
	if w := m.fs.saveAssignments(kept); w.err != nil {
		return removed, storageProblem("profiles.reconcile", w)
	}
	m.info("stale assignments removed", "count", removed)
	return removed, nil
}

func profileSet(items []Profile) map[string]bool {
	set := make(map[string]bool, len(items))
	for _, p := range items {
		set[p.ID] = true
	}
	return set
}

func newProfileID() (string, error) {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return "prf_" + hex.EncodeToString(raw[:]), nil
}

// storageProblem preserves the storage outcome: a published-but-unsynced file
// is not reported as an unchanged file.
func storageProblem(op string, w fileWrite) error {
	if w.err == nil {
		return nil
	}
	code := vmerrors.CodeOf(w.err)
	if code == "" {
		code = vmerrors.CodeStorage
	}
	return vmerrors.Wrap(code, op, fmt.Errorf("%s: %s", w.name, w.state()))
}

func (m *Manager) info(msg string, kv ...any) {
	if m.log != nil {
		m.log.Info(msg, kv...)
	}
}
