package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/geodata"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/subscriptions"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

// fakeRunner is a narrow double of the single ProcessManager. It is used only
// to inject start outcomes that a real binary cannot produce deterministically.
type fakeRunner struct {
	startErr      error
	validate      error
	version       string
	versionErr    error
	verifyCalls   int
	validateCalls int
	running       bool
	pid           int
	started       int
	stopped       int
	lastInput     xray.BuildInput
	lastJSON      []byte
	lastValidate  []byte
}

func (f *fakeRunner) Build(ctx context.Context, in any) (xray.BuildResult, error) {
	value := in.(xray.BuildInput)
	f.lastInput = value
	return xray.NewCompiler().Build(ctx, value)
}

func (f *fakeRunner) Validate(_ context.Context, body []byte) error {
	f.validateCalls++
	f.lastValidate = append([]byte(nil), body...)
	return f.validate
}

func (f *fakeRunner) VerifyVersion(context.Context) (string, error) {
	f.verifyCalls++
	if f.versionErr != nil {
		return "", f.versionErr
	}
	if f.version == "" {
		return "Xray 26.11.9 (Xray, Penetrates Everything.) Custom (go1.27.5 linux/amd64)", nil
	}
	return f.version, nil
}

func (f *fakeRunner) Start(_ context.Context, body []byte) (xray.Status, error) {
	if f.startErr != nil {
		return xray.Status{}, f.startErr
	}
	f.started++
	f.running = true
	f.pid = 4242
	f.lastJSON = append([]byte(nil), body...)
	return xray.Status{Running: true, PID: 4242}, nil
}

func (f *fakeRunner) Stop(context.Context) error {
	f.stopped++
	f.running = false
	return nil
}

func (f *fakeRunner) Status(context.Context) (xray.Status, error) {
	if !f.running {
		return xray.Status{Running: false}, nil
	}
	return xray.Status{Running: true, PID: f.pid}, nil
}

type fakeServers struct{ items []subscriptions.Server }

func (f *fakeServers) Servers(context.Context, string) ([]subscriptions.Server, error) {
	return f.items, nil
}

func (f *fakeServers) Server(_ context.Context, id string) (subscriptions.Server, error) {
	for _, s := range f.items {
		if s.ID == id {
			return s, nil
		}
	}
	return subscriptions.Server{}, vmerrors.New(vmerrors.CodeNotFound, "servers.get", "server not found")
}

type harness struct {
	engine *Engine
	runner *fakeRunner
	store  *storage.Store
	root   string
	mgrs   *profiles.Manager
	cfg    config.Config
}

func newHarness(t *testing.T, servers ...subscriptions.Server) *harness {
	t.Helper()
	root := t.TempDir()
	store, err := storage.New(root)
	if err != nil {
		t.Fatalf("storage.New: %v", err)
	}
	if err := store.EnsureRoot(storage.DirMode); err != nil {
		t.Fatalf("EnsureRoot: %v", err)
	}
	cfg := config.Default()
	cfg.SchemaVersion = config.SchemaVersion
	cfg.Intent = config.IntentDisabled
	body, err := config.Marshal(cfg)
	if err != nil {
		t.Fatalf("Marshal settings: %v", err)
	}
	if _, err := store.WriteAtomicOutcome(config.SettingsFileName, body, storage.FileMode); err != nil {
		t.Fatalf("write settings: %v", err)
	}
	mgrs, err := profiles.New(profiles.Options{Store: store})
	if err != nil {
		t.Fatalf("profiles.New: %v", err)
	}
	if err := mgrs.Start(context.Background()); err != nil {
		t.Fatalf("profiles.Start: %v", err)
	}
	runner := &fakeRunner{}
	assetsDir := filepath.Join(root, "usr", "share", "xray")
	eng, err := New(Options{
		Store:     store,
		Profiles:  mgrs,
		Servers:   &fakeServers{items: servers},
		Process:   runner,
		AssetsDir: assetsDir,
		APIListen: "127.0.0.1:18085",
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	return &harness{engine: eng, runner: runner, store: store, root: root, mgrs: mgrs, cfg: cfg}
}

func (h *harness) newEngine(t *testing.T, runner ProcessRunner) *Engine {
	t.Helper()
	eng, err := New(Options{
		Store:     h.store,
		Profiles:  h.mgrs,
		Servers:   h.engine.servers,
		Process:   runner,
		AssetsDir: filepath.Join(h.root, "usr", "share", "xray"),
		APIListen: "127.0.0.1:18085",
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	return eng
}

func server(id string, restricted bool) subscriptions.Server {
	return subscriptions.Server{
		ID: id, Protocol: "vless", Host: "127.0.0.1", Port: 18444,
		Transport: "tcp", Security: "none", UUID: "4656790c-24ca-4b48-bd3f-371630deae51",
		Name: id, Enabled: true, Restricted: restricted,
	}
}

func customProfile(t *testing.T, h *harness, name string, rules ...profiles.Rule) profiles.Profile {
	t.Helper()
	p, err := h.mgrs.Save(context.Background(), profiles.Profile{
		Name: name, Mode: profiles.ModeSelective, DefaultAction: profiles.ActionDirect,
		DomainStrategy: profiles.StrategyIPIfNonMac, Rules: rules,
	}, 0)
	if err != nil {
		t.Fatalf("save profile: %v", err)
	}
	return p
}

// outboundTags returns the server outbounds of a published configuration.
func outboundTags(t *testing.T, body []byte) []string {
	t.Helper()
	var doc struct {
		Outbounds []struct {
			Tag string `json:"tag"`
		} `json:"outbounds"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatalf("decode config: %v", err)
	}
	var tags []string
	for _, o := range doc.Outbounds {
		if o.Tag != xray.DirectTag && o.Tag != xray.BlackholeTag {
			tags = append(tags, o.Tag)
		}
	}
	return tags
}

func TestEnableUsesOnlyServersAssignedToTheActiveProfile(t *testing.T) {
	h := newHarness(t, server("srv_1", false), server("srv_2", false), server("srv_3", false))
	p := customProfile(t, h, "Strict", profiles.Rule{ID: "r1", Action: profiles.ActionBlock, ExactDomains: []string{"blocked.example"}})
	ctx := context.Background()
	if err := h.mgrs.Assign(ctx, "srv_1", p.ID); err != nil {
		t.Fatalf("assign srv_1: %v", err)
	}
	if err := h.mgrs.Assign(ctx, "srv_2", p.ID); err != nil {
		t.Fatalf("assign srv_2: %v", err)
	}
	// srv_3 stays on the default profile.
	if _, err := h.engine.Enable(ctx, "", p.ID); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	tags := outboundTags(t, h.runner.lastJSON)
	if len(tags) != 3 || tags[0] != xray.ServerTag("srv_1") || tags[1] != xray.ServerTag("srv_2") || tags[2] != xray.ServerTag("srv_3") {
		t.Fatalf("an explicit profile must compile every compatible enabled server, got %v", tags)
	}
	if h.runner.lastInput.Ruleset.ProfileID != p.ID {
		t.Fatalf("ruleset belongs to another profile: %s", h.runner.lastInput.Ruleset.ProfileID)
	}
	if len(h.runner.lastInput.Ruleset.Rules) != 1 {
		t.Fatalf("expected the profile rule set, got %d rules", len(h.runner.lastInput.Ruleset.Rules))
	}
}

func TestEnableRefusesMixedAssignmentsWithoutProfile(t *testing.T) {
	h := newHarness(t, server("srv_1", false), server("srv_2", false))
	p := customProfile(t, h, "Other")
	ctx := context.Background()
	if err := h.mgrs.Assign(ctx, "srv_2", p.ID); err != nil {
		t.Fatalf("assign: %v", err)
	}
	_, err := h.engine.Enable(ctx, "", "")
	if !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("expected a conflict instead of an arbitrary profile, got %v", err)
	}
	if h.runner.started != 0 {
		t.Fatal("no process may start when the profile is ambiguous")
	}
}

func TestEnableMissingAssignmentUsesDefaultProfile(t *testing.T) {
	h := newHarness(t, server("srv_1", false))
	ctx := context.Background()
	if _, err := h.engine.Enable(ctx, "", ""); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	if h.runner.lastInput.Ruleset.ProfileID != DefaultProfileID {
		t.Fatalf("expected the default profile, got %s", h.runner.lastInput.Ruleset.ProfileID)
	}
}

func TestEnableStaleAssignmentIsRefused(t *testing.T) {
	h := newHarness(t, server("srv_1", false))
	body := []byte(`{"schema_version":1,"assignments":[{"server_id":"srv_1","profile_id":"prf_missing"}]}`)
	if _, err := h.store.WriteAtomicOutcome(profiles.AssignmentsFile, body, storage.FileMode); err != nil {
		t.Fatalf("seed assignments: %v", err)
	}
	_, err := h.engine.Enable(context.Background(), "", "")
	if !vmerrors.Is(err, vmerrors.CodeInvalidState) {
		t.Fatalf("expected an invalid-state error for a stale assignment, got %v", err)
	}
	if h.runner.started != 0 {
		t.Fatal("a stale assignment must not reach the compiler")
	}
}

func TestEnableManualServerOfIncompatibleScopeIsRefused(t *testing.T) {
	h := newHarness(t, server("srv_1", false), server("srv_r", true))
	ctx := context.Background()
	// A provider-limited server selects the built-in restricted profile.
	if _, err := h.engine.Enable(ctx, "srv_r", ""); err != nil {
		t.Fatalf("Enable restricted server: %v", err)
	}
	if err := h.engine.Disable(ctx); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if _, err := h.engine.Enable(ctx, "srv_1", ""); err != nil {
		t.Fatalf("Enable normal server: %v", err)
	}
	if _, err := h.engine.Enable(ctx, "srv_r", "prf_default"); !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("expected a conflict for a server outside the active profile scope, got %v", err)
	}
}

func TestEnableSelectedServerNarrowsTheBalancer(t *testing.T) {
	h := newHarness(t, server("srv_1", false), server("srv_2", false))
	ctx := context.Background()
	if _, err := h.engine.Enable(ctx, "srv_2", ""); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	if sel := h.runner.lastInput.ManualServerID; sel != "srv_2" {
		t.Fatalf("selected server must narrow the selector, got %q", sel)
	}
	var doc struct {
		Routing struct {
			Balancers []struct {
				Selector []string `json:"selector"`
			} `json:"balancers"`
		} `json:"routing"`
	}
	if err := json.Unmarshal(h.runner.lastJSON, &doc); err != nil {
		t.Fatalf("decode: %v", err)
	}
	sel := doc.Routing.Balancers[0].Selector
	if len(sel) != 1 || sel[0] != xray.ServerTag("srv_2") {
		t.Fatalf("unexpected selector: %v", sel)
	}
}

func TestEnableAlreadyRunningKeepsPersistentConfiguration(t *testing.T) {
	h := newHarness(t, server("srv_1", false))
	old := []byte("previous-configuration")
	if _, err := h.store.WriteAtomicOutcome(ConfigFile, old, storage.FileMode); err != nil {
		t.Fatalf("seed config: %v", err)
	}
	h.runner.startErr = vmerrors.New(vmerrors.CodeConflict, "xray.start", "xray is already running")
	_, err := h.engine.Enable(context.Background(), "", "")
	if !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("expected a conflict, got %v", err)
	}
	body, readErr := h.store.Read(ConfigFile)
	if readErr != nil || string(body) != string(old) {
		t.Fatalf("persistent configuration changed on a start conflict: %q, %v", body, readErr)
	}
	if state, _ := h.engine.Selection(context.Background()); state.Applied != nil || state.PendingReconnect {
		t.Fatalf("no configuration may be reported as applied: %+v", state)
	}
}

func TestEnableStartFailureKeepsPersistentConfiguration(t *testing.T) {
	h := newHarness(t, server("srv_1", false))
	old := []byte("previous-configuration")
	if _, err := h.store.WriteAtomicOutcome(ConfigFile, old, storage.FileMode); err != nil {
		t.Fatalf("seed config: %v", err)
	}
	h.runner.startErr = vmerrors.New(vmerrors.CodeInternal, "xray.start", "xray exited during startup")
	if _, err := h.engine.Enable(context.Background(), "", ""); err == nil {
		t.Fatal("expected a start failure")
	}
	body, _ := h.store.Read(ConfigFile)
	if string(body) != string(old) {
		t.Fatalf("persistent configuration changed after a start failure: %q", body)
	}
}

func TestEnableValidationFailureDoesNotStartOrPublish(t *testing.T) {
	h := newHarness(t, server("srv_1", false))
	h.runner.validate = vmerrors.New(vmerrors.CodeValidation, "xray.validate", "xray -test failed")
	if _, err := h.engine.Enable(context.Background(), "", ""); err == nil {
		t.Fatal("expected a validation failure")
	}
	if h.runner.started != 0 {
		t.Fatal("no process may start after a validation failure")
	}
	if exists, _ := h.store.Exists(ConfigFile); exists {
		t.Fatal("nothing may be published after a validation failure")
	}
}

func TestEnablePublicationFailureStopsTheStartedProcess(t *testing.T) {
	h := newHarness(t, server("srv_1", false))
	// A regular file at "xray" makes the managed directory unusable, so the
	// persistent configuration cannot be published.
	if err := os.WriteFile(filepath.Join(h.root, "xray"), []byte("not a directory"), 0o600); err != nil {
		t.Fatalf("prepare failing path: %v", err)
	}
	_, err := h.engine.Enable(context.Background(), "", "")
	if !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("expected a storage error, got %v", err)
	}
	if h.runner.started != 1 || h.runner.stopped != 1 {
		t.Fatalf("the started process must be rolled back: started=%d stopped=%d", h.runner.started, h.runner.stopped)
	}
	view, _ := h.engine.Selection(context.Background())
	if view.Applied != nil || view.ApplicationState != ApplicationNotActive {
		t.Fatalf("a failed publication must not be reported as applied: %+v", view)
	}
}

func TestStrategyAndOverrideStatesAreTruthful(t *testing.T) {
	h := newHarness(t, server("srv_1", false), server("srv_2", false))
	ctx := context.Background()

	// Candidate edits while stopped: nothing is applied and confirmed settings
	// keep their previous values.
	if err := h.engine.SetStrategy(ctx, "roundRobin"); err != nil {
		t.Fatalf("SetStrategy: %v", err)
	}
	confirmed, err := h.engine.loadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if confirmed.Strategy != config.StrategyRandom {
		t.Fatalf("candidate strategy edit mutated confirmed settings: %+v", confirmed)
	}
	view, err := h.engine.Selection(ctx)
	if err != nil {
		t.Fatalf("Selection: %v", err)
	}
	if view.Strategy != "roundRobin" || view.ApplicationState != ApplicationNotActive || view.Applied != nil {
		t.Fatalf("candidate settings must not be reported as applied: %+v", view)
	}

	// Enable uses the confirmed settings, not the unconfirmed candidate.
	if _, err := h.engine.Enable(ctx, "", ""); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	view, _ = h.engine.Selection(ctx)
	if view.ApplicationState != ApplicationPending || !view.PendingReconnect || view.Applied == nil || view.Applied.Strategy != "random" {
		t.Fatalf("expected confirmed random applied with candidate roundRobin pending: %+v", view)
	}

	// A further candidate strategy edit remains pending, not applied.
	if err := h.engine.SetStrategy(ctx, "leastPing"); err != nil {
		t.Fatalf("SetStrategy: %v", err)
	}
	view, _ = h.engine.Selection(ctx)
	if view.Strategy != "leastPing" || view.Applied.Strategy != "random" ||
		!view.PendingReconnect || view.ApplicationState != ApplicationPending {
		t.Fatalf("candidate strategy must be pending, not applied: %+v", view)
	}

	// A manual override is pending in the same way.
	if err := h.engine.SetOverride(ctx, "srv_2"); err != nil {
		t.Fatalf("SetOverride: %v", err)
	}
	view, _ = h.engine.Selection(ctx)
	if view.OverrideServerID != "srv_2" || view.Applied.ManualServer != "" || !view.PendingReconnect {
		t.Fatalf("override must be pending: %+v", view)
	}
	confirmed, err = h.engine.loadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if confirmed.SelectionMode != config.SelectionAuto || confirmed.ManualServerID != nil {
		t.Fatalf("candidate override mutated confirmed settings: %+v", confirmed)
	}

	// A missing server is refused and the candidate selection is unchanged.
	if err := h.engine.SetOverride(ctx, "srv_missing"); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("SetOverride missing: %v", err)
	}
	view, _ = h.engine.Selection(ctx)
	if view.OverrideServerID != "srv_2" {
		t.Fatalf("a failed override changed settings: %+v", view)
	}

	// Explicit stop clears the applied values but preserves the candidate.
	if err := h.engine.Disable(ctx); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	view, _ = h.engine.Selection(ctx)
	if view.Applied != nil || view.PendingReconnect || view.ApplicationState != ApplicationNotActive {
		t.Fatalf("a stopped process has no applied settings: %+v", view)
	}
	if view.OverrideServerID != "srv_2" {
		t.Fatalf("Disable discarded the candidate override: %+v", view)
	}
}

func TestProfileEditWhileRunningIsPending(t *testing.T) {
	h := newHarness(t, server("srv_1", false))
	ctx := context.Background()
	p := customProfile(t, h, "Custom")
	if err := h.mgrs.Assign(ctx, "srv_1", p.ID); err != nil {
		t.Fatalf("assign: %v", err)
	}
	if _, err := h.engine.Enable(ctx, "", p.ID); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	view, _ := h.engine.Selection(ctx)
	if view.ApplicationState != ApplicationApplied {
		t.Fatalf("expected the applied state: %+v", view)
	}

	// The running child keeps its configuration; the saved profile changed.
	p.Rules = append(p.Rules, profiles.Rule{ID: "proxy1", Action: profiles.ActionProxy, DomainSuffixes: []string{"proxy.example"}})
	if _, err := h.mgrs.Save(ctx, p, p.Revision); err != nil {
		t.Fatalf("save edited profile: %v", err)
	}
	view, _ = h.engine.Selection(ctx)
	if view.ApplicationState != ApplicationPending || !view.PendingReconnect {
		t.Fatalf("an edited active profile must be pending: %+v", view)
	}
	if view.Applied == nil || view.Applied.ProfileID != p.ID {
		t.Fatalf("the applied snapshot must stay visible: %+v", view.Applied)
	}

	// Explicit stop and enable publish the saved profile again.
	if err := h.engine.Disable(ctx); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if _, err := h.engine.Enable(ctx, "", p.ID); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	view, _ = h.engine.Selection(ctx)
	if view.ApplicationState != ApplicationApplied || view.PendingReconnect {
		t.Fatalf("a successful enable must apply the saved profile: %+v", view)
	}
}

func TestAssignmentChangeWhileRunningIsPending(t *testing.T) {
	h := newHarness(t, server("srv_1", false), server("srv_2", false))
	ctx := context.Background()
	p := customProfile(t, h, "Custom")
	if err := h.mgrs.Assign(ctx, "srv_1", p.ID); err != nil {
		t.Fatalf("assign srv_1: %v", err)
	}
	if err := h.mgrs.Assign(ctx, "srv_2", p.ID); err != nil {
		t.Fatalf("assign srv_2: %v", err)
	}
	if _, err := h.engine.Enable(ctx, "", ""); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	view, _ := h.engine.Selection(ctx)
	if view.ApplicationState != ApplicationApplied {
		t.Fatalf("expected the applied state: %+v", view)
	}

	// Moving a server out of the running legacy-assigned profile changes resolution.
	if err := h.mgrs.Assign(ctx, "srv_2", DefaultProfileID); err != nil {
		t.Fatalf("reassign srv_2: %v", err)
	}
	view, _ = h.engine.Selection(ctx)
	if view.ApplicationState != ApplicationPending || !view.PendingReconnect {
		t.Fatalf("a moved assignment must be pending: %+v", view)
	}

	if err := h.engine.Disable(ctx); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if _, err := h.engine.Enable(ctx, "", p.ID); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	view, _ = h.engine.Selection(ctx)
	if view.ApplicationState != ApplicationApplied || view.Applied.Servers != 2 {
		t.Fatalf("the explicit active profile must apply all compatible servers: %+v", view)
	}
}

func TestUnrelatedChangesDoNotCreatePendingState(t *testing.T) {
	disabled := server("srv_off", false)
	disabled.Enabled = false
	h := newHarness(t, server("srv_1", false), disabled)
	ctx := context.Background()
	unused := customProfile(t, h, "Unused")
	if _, err := h.engine.Enable(ctx, "", ""); err != nil {
		t.Fatalf("Enable: %v", err)
	}

	// Editing a profile that is not in the running configuration changes no
	// compiled input.
	unused.Rules = []profiles.Rule{{ID: "local", Action: profiles.ActionDirect, ExactDomains: []string{"local.example"}}}
	if _, err := h.mgrs.Save(ctx, unused, unused.Revision); err != nil {
		t.Fatalf("save unused profile: %v", err)
	}
	// Assigning a disabled server changes no enabled server either.
	if err := h.mgrs.Assign(ctx, "srv_off", unused.ID); err != nil {
		t.Fatalf("assign disabled server: %v", err)
	}

	view, _ := h.engine.Selection(ctx)
	if view.ApplicationState != ApplicationApplied || view.PendingReconnect {
		t.Fatalf("an unrelated change must not be pending: %+v", view)
	}
}

func TestFailedEnableDoesNotAdvanceAppliedState(t *testing.T) {
	h := newHarness(t, server("srv_1", false))
	ctx := context.Background()
	p := customProfile(t, h, "Custom")
	if err := h.mgrs.Assign(ctx, "srv_1", p.ID); err != nil {
		t.Fatalf("assign: %v", err)
	}
	if _, err := h.engine.Enable(ctx, "", p.ID); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	before, _ := h.engine.Selection(ctx)

	p.Rules = append(p.Rules, profiles.Rule{ID: "proxy1", Action: profiles.ActionProxy, DomainSuffixes: []string{"proxy.example"}})
	if _, err := h.mgrs.Save(ctx, p, p.Revision); err != nil {
		t.Fatalf("save edited profile: %v", err)
	}
	h.runner.startErr = vmerrors.New(vmerrors.CodeInternal, "xray.start", "xray exited during startup")
	if _, err := h.engine.Enable(ctx, "", p.ID); err == nil {
		t.Fatal("expected a start failure")
	}
	after, _ := h.engine.Selection(ctx)
	if after.ApplicationState != ApplicationPending || !after.PendingReconnect {
		t.Fatalf("a failed enable must not mark the saved profile applied: %+v", after)
	}
	if after.Applied == nil || after.Applied.AppliedAt != before.Applied.AppliedAt {
		t.Fatalf("a failed enable changed the applied snapshot: %+v", after.Applied)
	}
}

func TestUnexpectedExitIsNotReportedAsApplied(t *testing.T) {
	h := newHarness(t, server("srv_1", false))
	ctx := context.Background()
	if _, err := h.engine.Enable(ctx, "", ""); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	// The ProcessManager clears its child when the child exits unexpectedly.
	h.runner.running = false
	view, _ := h.engine.Selection(ctx)
	if view.ApplicationState != ApplicationNotActive || view.Applied != nil || view.PendingReconnect {
		t.Fatalf("an exited child must not be reported as applied: %+v", view)
	}
}

func TestDaemonRestartDoesNotClaimApplied(t *testing.T) {
	h := newHarness(t, server("srv_1", false))
	ctx := context.Background()
	if _, err := h.engine.Enable(ctx, "", ""); err != nil {
		t.Fatalf("Enable: %v", err)
	}

	// A new engine instance has no applied snapshot, though the persistent
	// configuration and the adopted process exist.
	restarted := h.newEngine(t, &fakeRunner{running: true, pid: 5150})
	view, _ := restarted.Selection(ctx)
	if view.ApplicationState != ApplicationUnknown || view.Applied != nil || view.PendingReconnect {
		t.Fatalf("a restarted daemon must not claim the previous snapshot: %+v", view)
	}
}

func syntheticGeoSite(codes ...string) []byte {
	out := []byte{}
	for _, code := range codes {
		entry := append([]byte{0x0a, byte(len(code))}, []byte(code)...)
		out = append(out, 0x0a, byte(len(entry)))
		out = append(out, entry...)
	}
	return out
}

func TestEnableWithoutGeoAssetsIsRefused(t *testing.T) {
	h := newHarness(t, server("srv_1", false))
	ctx := context.Background()
	lib := h.engine.GeoData()
	if lib == nil {
		t.Fatal("engine has no shared GeoData library")
	}
	if _, err := lib.RegisterURL(ctx, "user_site", "User Site", geodata.KindGeoSite,
		"test source", "https://example.invalid/user_site.dat.gz", geodata.OriginUser); err != nil {
		t.Fatalf("RegisterURL: %v", err)
	}
	const category = "custom"
	views, err := lib.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for _, v := range views {
		if v.Available {
			t.Fatalf("no initial asset was embedded; dataset must be unavailable: %+v", v)
		}
	}
	p := customProfile(t, h, "Geo", profiles.Rule{ID: "geo", Action: profiles.ActionProxy,
		GeoSite: &profiles.GeoRef{DatasetID: "user_site", Category: category}})
	if err := h.mgrs.Assign(ctx, "srv_1", p.ID); err != nil {
		t.Fatalf("assign: %v", err)
	}

	// A URL-registered dataset is not available until a local file exists.
	_, err = h.engine.Enable(ctx, "", p.ID)
	if err == nil {
		t.Fatal("expected activation to fail when the referenced dataset is not available")
	}
	missing, missingErr := h.engine.MissingGeoAssets(ctx, p.ID)
	if missingErr != nil || len(missing) != 1 || missing[0] != "user_site:"+category {
		t.Fatalf("MissingGeoAssets = %v, %v", missing, missingErr)
	}
	if h.runner.started != 0 {
		t.Fatal("a configuration without its geo asset must not start")
	}
	if exists, _ := h.store.Exists(ConfigFile); exists {
		t.Fatal("a configuration without its geo asset must not be published")
	}

	// Explicit local import publishes the owned asset in the asset directory;
	// activation then works.
	if _, err := lib.ImportLocal(ctx, geodata.KindGeoSite, "User Site", "user_site",
		geodata.OriginUser, "user_site.dat", syntheticGeoSite(category)); err != nil {
		t.Fatalf("ImportLocal: %v", err)
	}
	if _, err := h.engine.Enable(ctx, "", p.ID); err != nil {
		t.Fatalf("Enable with imported asset: %v", err)
	}
	for _, f := range h.runner.lastInput.GeoData.Files {
		if !strings.HasPrefix(f, geodata.OwnedFilePrefix) {
			t.Fatalf("compiled GeoData file %q lacks owned prefix", f)
		}
	}
}

func TestCompilerOutputIsDeterministicThroughTheEngine(t *testing.T) {
	h := newHarness(t, server("srv_1", false), server("srv_2", false))
	ctx := context.Background()
	if _, err := h.engine.Enable(ctx, "", ""); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	first := append([]byte(nil), h.runner.lastJSON...)
	if err := h.engine.Disable(ctx); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if _, err := h.engine.Enable(ctx, "", ""); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	if string(first) != string(h.runner.lastJSON) {
		t.Fatal("identical input produced different configuration bytes")
	}
	applied, _ := h.engine.Selection(ctx)
	if applied.Applied == nil || len(first) == 0 {
		t.Fatal("applied configuration was not recorded")
	}
	if applied.ApplicationState != ApplicationApplied {
		t.Fatalf("identical saved input must be applied: %+v", applied)
	}
}
