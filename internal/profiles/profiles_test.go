package profiles

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

type memStore struct {
	files    map[string][]byte
	failName string
	fail     bool
	readFail string
}

func newMemStore() *memStore { return &memStore{files: map[string][]byte{}} }

func (m *memStore) Read(name string) ([]byte, error) {
	if m.readFail == name {
		return nil, errors.New("injected read failure at /etc/vpnmanager/assignments.json")
	}
	if body, ok := m.files[name]; ok {
		return body, nil
	}
	return nil, vmerrors.New(vmerrors.CodeNotFound, "test.read", "missing")
}

func (m *memStore) WriteAtomicOutcome(name string, data []byte, perm os.FileMode) (storage.WriteOutcome, error) {
	if m.fail && m.failName == name {
		return storage.WriteNotPublished, errors.New("injected write failure")
	}
	m.files[name] = append([]byte(nil), data...)
	return storage.WritePublished, nil
}

func newManager(t *testing.T) (*Manager, *memStore) {
	t.Helper()
	store := newMemStore()
	mgr, err := New(Options{Store: nil})
	if err == nil || !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("New without storage: got %v", err)
	}
	_ = mgr
	fs := &fileStore{store: store}
	return &Manager{fs: fs}, store
}

func TestStartPublishesBuiltinProfiles(t *testing.T) {
	m, _ := newManager(t)
	if err := m.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	items, err := m.List(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected default and restricted profiles, got %d", len(items))
	}
	got, err := m.Get(context.Background(), "prf_restricted")
	if err != nil {
		t.Fatalf("Get restricted: %v", err)
	}
	if !got.Restricted || got.Name != "Restricted" {
		t.Fatalf("unexpected restricted profile: %+v", got)
	}
}

func TestSaveValidationRevisionAndRestrictedProtection(t *testing.T) {
	m, _ := newManager(t)
	if err := m.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	ctx := context.Background()

	if _, err := m.Save(ctx, Profile{Name: "broken", RouteOrder: []string{"proxy"}}, 0); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("route_order validation: got %v", err)
	}
	if _, err := m.Save(ctx, Profile{Name: "bad rule", RouteOrder: []string{"direct", "proxy"},
		Lists: Lists{Proxy: []Rule{{Type: "unknown", Value: "x"}}}}, 0); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("rule validation: got %v", err)
	}

	saved, err := m.Save(ctx, Profile{
		Name:           "Custom",
		RouteOrder:     []string{"proxy", "direct"},
		DomainStrategy: StrategyAsIs,
		Lists: Lists{
			Direct: []Rule{{Type: RuleDomain, Value: "direct.example"}},
			Proxy:  []Rule{{Type: RuleSuffix, Value: "example.org"}, {Type: RulePort, Value: "443", Port: 443}},
		},
	}, 0)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if saved.ID == "" || saved.Revision != 1 || saved.State != StateSaved {
		t.Fatalf("unexpected saved profile: %+v", saved)
	}
	// A stale expected revision is refused.
	if _, err := m.Save(ctx, Profile{ID: saved.ID, Name: "again", RouteOrder: []string{"direct", "proxy"}}, 99); !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("revision conflict: got %v", err)
	}
	// The protected profile cannot be edited or removed.
	if _, err := m.Save(ctx, Profile{ID: "prf_restricted", Name: "x", RouteOrder: []string{"direct", "proxy"}}, 0); !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("restricted save: got %v", err)
	}
	if err := m.Remove(ctx, "prf_restricted"); !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("restricted remove: got %v", err)
	}
}

func TestDefaultProfileCannotBeRemoved(t *testing.T) {
	m, _ := newManager(t)
	ctx := context.Background()
	if err := m.Start(ctx); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := m.Assign(ctx, "srv_1", "prf_default"); err != nil {
		t.Fatalf("assign default: %v", err)
	}
	err := m.Remove(ctx, "prf_default")
	if !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("remove default = %v, want VM_ERR_FORBIDDEN", err)
	}
	p, err := m.Get(ctx, "prf_default")
	if err != nil || p.Name != "Default" || !p.Builtin {
		t.Fatalf("default profile after refused removal = %+v, %v", p, err)
	}
	assignments, err := m.Assignments(ctx)
	if err != nil || len(assignments) != 1 || assignments[0].ProfileID != "prf_default" {
		t.Fatalf("assignments after refused removal = %+v, %v", assignments, err)
	}
	// Default remains editable: protection is against deletion only.
	p.Lists.Direct = []Rule{{Type: RuleDomain, Value: "local.example"}}
	if _, err := m.Save(ctx, p, p.Revision); err != nil {
		t.Fatalf("edit default: %v", err)
	}
	if err := m.Remove(ctx, "prf_default"); !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("remove edited default = %v, want VM_ERR_FORBIDDEN", err)
	}
}

func TestCompileIsDeterministicAndHonorsRouteOrder(t *testing.T) {
	p := Profile{
		ID:             "prf_x",
		Name:           "X",
		RouteOrder:     []string{"proxy", "direct"},
		DomainStrategy: StrategyIPIfNonMac,
		GlobalProxy:    true,
		Lists: Lists{
			Direct: []Rule{{Type: RuleDomain, Value: "a.example"}},
			Proxy:  []Rule{{Type: RuleDomain, Value: "b.example"}},
		},
	}
	first, err := p.Compile()
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	second, err := p.Compile()
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if len(first.Rules) != 2 || first.Rules[0].Outbound != CategoryProxy || first.Rules[1].Outbound != CategoryDirect {
		t.Fatalf("route_order not honored: %+v", first.Rules)
	}
	if first.Rules[0] != second.Rules[0] || first.Rules[1] != second.Rules[1] {
		t.Fatal("compilation is not deterministic")
	}
}

// M-10 validation: domain values must be valid domains, not matcher prefixes
// or malformed names. suffix accepts one optional leading dot.
func TestDomainAndSuffixValidation(t *testing.T) {
	base := Profile{Name: "rules", RouteOrder: []string{"direct", "proxy"}, DomainStrategy: StrategyAsIs}
	valid := []Rule{
		{Type: RuleDomain, Value: "example.com"},
		{Type: RuleDomain, Value: "Example.COM"},
		{Type: RuleDomain, Value: "a_b.example.com"},
		{Type: RuleSuffix, Value: "example.com"},
		{Type: RuleSuffix, Value: ".example.com"},
	}
	for _, rule := range valid {
		p := base
		p.Lists = Lists{Direct: []Rule{rule}, Proxy: []Rule{}}
		if err := p.Validate(); err != nil {
			t.Fatalf("valid rule %+v rejected: %v", rule, err)
		}
	}
	invalid := []Rule{
		{Type: RuleDomain, Value: ""},
		{Type: RuleDomain, Value: "full:example.com"},
		{Type: RuleDomain, Value: "domain:example.com"},
		{Type: RuleDomain, Value: "*.example.com"},
		{Type: RuleDomain, Value: ".example.com"},
		{Type: RuleDomain, Value: "example.com."},
		{Type: RuleDomain, Value: "example..com"},
		{Type: RuleDomain, Value: "_example.com"},
		{Type: RuleDomain, Value: "example_.com"},
		{Type: RuleDomain, Value: "-example.com"},
		{Type: RuleDomain, Value: "example-.com"},
		{Type: RuleDomain, Value: "a.-b.com"},
		{Type: RuleDomain, Value: "a."},
		{Type: RuleDomain, Value: "example com"},
		{Type: RuleDomain, Value: strings.Repeat("a", 64) + ".com"},
		{Type: RuleSuffix, Value: ""},
		{Type: RuleSuffix, Value: "full:example.com"},
		{Type: RuleSuffix, Value: "..example.com"},
		{Type: RuleSuffix, Value: "example.com."},
		{Type: RuleSuffix, Value: "example.com/path"},
	}
	for _, rule := range invalid {
		p := base
		p.Lists = Lists{Direct: []Rule{rule}, Proxy: []Rule{}}
		if err := p.Validate(); err == nil {
			t.Fatalf("invalid rule %+v accepted", rule)
		}
	}
}

func TestAssignReconcileAndFailedWriteKeepsState(t *testing.T) {
	m, store := newManager(t)
	if err := m.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	ctx := context.Background()
	if err := m.Assign(ctx, "srv_1", "prf_default"); err != nil {
		t.Fatalf("Assign: %v", err)
	}
	if err := m.Assign(ctx, "srv_2", "prf_default"); err != nil {
		t.Fatalf("Assign: %v", err)
	}
	removed, err := m.ReconcileServers(ctx, []string{"srv_1"})
	if err != nil {
		t.Fatalf("ReconcileServers: %v", err)
	}
	if removed != 1 {
		t.Fatalf("expected 1 removed assignment, got %d", removed)
	}
	items, err := m.Assignments(ctx)
	if err != nil || len(items) != 1 || items[0].ServerID != "srv_1" {
		t.Fatalf("unexpected assignments: %+v, %v", items, err)
	}
	// Profiles survive reconciliation.
	if _, err := m.Get(ctx, "prf_default"); err != nil {
		t.Fatalf("profile lost: %v", err)
	}

	store.fail, store.failName = true, ProfilesFile
	if _, err := m.Save(ctx, Profile{Name: "new", RouteOrder: []string{"direct", "proxy"}, GlobalProxy: true}, 0); err == nil {
		t.Fatal("expected a storage error")
	}
	store.fail = false
	itemsAfter, err := m.List(ctx)
	if err != nil || len(itemsAfter) != 2 {
		t.Fatalf("previous profiles were not preserved: %v, %d", err, len(itemsAfter))
	}
}

// TestRemovePublishesAssignmentsBeforeProfiles proves the failure ordering: a
// failed profile write leaves no assignment that references a missing profile.
func TestRemovePublishesAssignmentsBeforeProfiles(t *testing.T) {
	m, store := newManager(t)
	if err := m.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	ctx := context.Background()
	p, err := m.Save(ctx, Profile{Name: "Temporary", RouteOrder: []string{"direct", "proxy"}, GlobalProxy: true}, 0)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := m.Assign(ctx, "srv_1", p.ID); err != nil {
		t.Fatalf("Assign: %v", err)
	}

	store.fail, store.failName = true, ProfilesFile
	err = m.Remove(ctx, p.ID)
	if !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("expected a storage error, got %v", err)
	}
	store.fail = false

	// The profile still exists; its assignments are already gone, so the
	// compiler cannot use a stale reference.
	if _, err := m.Get(ctx, p.ID); err != nil {
		t.Fatalf("profile must survive a failed removal: %v", err)
	}
	items, err := m.Assignments(ctx)
	if err != nil {
		t.Fatalf("Assignments: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("stale assignment survived: %+v", items)
	}
}

// TestRemoveStopsWhenAssignmentPublishFails proves that a failed first write
// changes nothing and returns a truthful error.
func TestRemoveStopsWhenAssignmentPublishFails(t *testing.T) {
	m, store := newManager(t)
	if err := m.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	ctx := context.Background()
	p, err := m.Save(ctx, Profile{Name: "Temporary", RouteOrder: []string{"direct", "proxy"}, GlobalProxy: true}, 0)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := m.Assign(ctx, "srv_1", p.ID); err != nil {
		t.Fatalf("Assign: %v", err)
	}

	store.fail, store.failName = true, AssignmentsFile
	if err := m.Remove(ctx, p.ID); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("expected a storage error, got %v", err)
	}
	store.fail = false
	if _, err := m.Get(ctx, p.ID); err != nil {
		t.Fatalf("profile must be preserved: %v", err)
	}
	items, _ := m.Assignments(ctx)
	if len(items) != 1 || items[0].ProfileID != p.ID {
		t.Fatalf("assignments must be unchanged: %+v", items)
	}
}

// TestAssignmentsReadOutcomes proves that only a successful empty read is an
// empty list; malformed data and a read failure are errors.
func TestAssignmentsReadOutcomes(t *testing.T) {
	m, store := newManager(t)
	if err := m.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	ctx := context.Background()

	// No file: a successful empty read.
	items, err := m.Assignments(ctx)
	if err != nil || len(items) != 0 {
		t.Fatalf("a missing assignments file must be empty, not an error: %+v, %v", items, err)
	}

	// Malformed data is a storage error.
	store.files[AssignmentsFile] = []byte("{not json")
	if _, err := m.Assignments(ctx); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("malformed assignments must be a storage error, got %v", err)
	}

	// A read failure is propagated, not hidden as an empty list.
	store.files[AssignmentsFile] = []byte(`{"schema_version":1,"assignments":[]}`)
	store.readFail = AssignmentsFile
	if _, err := m.Assignments(ctx); err == nil || vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("a read failure must be propagated, got %v", err)
	}
}

func TestSetPending(t *testing.T) {
	m, _ := newManager(t)
	if err := m.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := m.SetPending(context.Background(), "prf_default"); err != nil {
		t.Fatalf("SetPending: %v", err)
	}
	p, err := m.Get(context.Background(), "prf_default")
	if err != nil || p.State != StatePendingReconnect {
		t.Fatalf("pending state not saved: %+v, %v", p, err)
	}
}
