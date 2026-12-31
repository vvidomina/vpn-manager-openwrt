// Package engine coordinates the Phase 4 vertical slice: it turns the saved
// server set, settings and one profile into a validated Xray configuration,
// publishes the last-good configuration, starts or stops the existing managed
// Xray process and reads the native Observatory.
//
// The engine owns no process, no lock and no storage implementation. The Xray
// ProcessManager owns the single child process; internal/storage is the only
// writer; internal/profiles owns the profile files.
//
// Server-to-profile consistency: one running configuration has exactly one
// active profile. The balancer contains only the enabled servers whose
// assignment resolves to that profile, so a server can never be used with the
// routing rules of a different profile (document 18 sections 3 and 7.4).
package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/geodata"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/subscriptions"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

// ConfigFile is the persistent generated configuration inside the persistent
// root. It is replaced only after the running process accepted the same bytes.
const ConfigFile = "xray/config.json"

// DefaultAssetsDir is the approved location of the GeoIP/GeoSite assets.
const DefaultAssetsDir = "/usr/share/xray"

// DefaultProfileID is the profile used when no assignment exists.
const DefaultProfileID = "prf_default"

// Application states of the saved selection against the running process.
const (
	ApplicationApplied   = "applied"
	ApplicationPending   = "pending_reconnect"
	ApplicationNotActive = "not_applied"
	ApplicationUnknown   = "unknown"
)

// ProcessRunner is the process surface the engine needs. The single
// *xray.ProcessManager implements it; tests use a narrow double only to inject
// failures that cannot be produced deterministically with a real binary.
type ProcessRunner interface {
	Build(ctx context.Context, cfg any) (xray.BuildResult, error)
	Validate(ctx context.Context, configJSON []byte) error
	Start(ctx context.Context, configJSON []byte) (xray.Status, error)
	Stop(ctx context.Context) error
	Status(ctx context.Context) (xray.Status, error)
}

// ObservationSource is the native Observatory surface the engine reads. The
// production implementation is *xray.Observatory; tests use a narrow double.
type ObservationSource interface {
	Get(ctx context.Context) (xray.Result, error)
}

// Options configures the engine.
type Options struct {
	Store       *storage.Store
	Candidates  *config.CandidateStore
	Profiles    *profiles.Manager
	Servers     ServerSource
	Process     ProcessRunner
	Observatory ObservationSource
	GeoData     *geodata.Library
	Log         logging.Logger
	Now         func() time.Time

	APIListen     string
	ProbeURL      string
	ProbeInterval string
	AccessLog     string
	ErrorLog      string
	// AssetsDir holds geoip.dat and geosite.dat (document 13 section 2). A
	// configuration that needs a geo rule is refused when the asset is absent.
	AssetsDir string
}

// ServerSource is the read-only server registry surface the engine needs.
type ServerSource interface {
	Servers(ctx context.Context, subscriptionID string) ([]subscriptions.Server, error)
	Server(ctx context.Context, id string) (subscriptions.Server, error)
}

// Applied is the configuration the running child accepted. It is the truthful
// counterpart of the saved settings: a change is not applied because it was
// saved, only because a child was started with it.
//
// The record keeps three kinds of evidence: the effective values the child
// uses, the saved settings that existed at enable time, and a digest of the
// exact compiler input. Selection compares the current saved state with this
// evidence, so an edited profile or a moved assignment is pending even when
// the selection strategy did not change.
type Applied struct {
	Strategy      string `json:"strategy"`
	SelectionMode string `json:"selection_mode"`
	// ManualServer is the effective pin the child uses: an explicit enable
	// server, or the saved manual override.
	ManualServer string `json:"manual_server_id,omitempty"`
	// SavedStrategy, SavedSelectionMode and SavedOverride are the saved
	// selection at enable time. They detect a later saved change even when the
	// enable call carried an explicit server or profile.
	SavedStrategy      string    `json:"saved_strategy"`
	SavedSelectionMode string    `json:"saved_selection_mode"`
	SavedOverride      string    `json:"saved_manual_server_id,omitempty"`
	RequestedServer    string    `json:"requested_server_id,omitempty"`
	RequestedProfile   string    `json:"requested_profile_id,omitempty"`
	ProfileID          string    `json:"profile_id"`
	ServerIDs          []string  `json:"server_ids"`
	ConfigSHA256       string    `json:"config_sha256"`
	InputsSHA256       string    `json:"inputs_sha256"`
	Durable            bool      `json:"durable"`
	AppliedAt          time.Time `json:"applied_at"`
}

// AppliedView is the API view of Applied without internal hashes.
type AppliedView struct {
	Strategy      string `json:"strategy"`
	SelectionMode string `json:"selection_mode"`
	ManualServer  string `json:"manual_server_id,omitempty"`
	ProfileID     string `json:"profile_id"`
	Servers       int    `json:"servers"`
	AppliedAt     string `json:"applied_at"`
	Durable       bool   `json:"durable"`
}

// SelectionView separates what is saved from what the running process uses.
type SelectionView struct {
	Strategy         string       `json:"strategy"`
	Mode             string       `json:"mode"`
	OverrideServerID string       `json:"override_server_id,omitempty"`
	Applied          *AppliedView `json:"applied,omitempty"`
	PendingReconnect bool         `json:"pending_reconnect"`
	ApplicationState string       `json:"application_state"`
}

// Engine is the Phase 4 coordinator.
type Engine struct {
	store       *storage.Store
	candidates  *config.CandidateStore
	profiles    *profiles.Manager
	servers     ServerSource
	process     ProcessRunner
	observatory ObservationSource
	geodata     *geodata.Library
	log         logging.Logger
	now         func() time.Time

	apiListen     string
	probeURL      string
	probeInterval string
	accessLog     string
	errorLog      string
	assetsDir     string
	assetDirs     []string

	mu       sync.Mutex
	obsMu    sync.RWMutex
	tagOwner map[string]string
	applied  *Applied
}

// New creates the engine.
func New(opts Options) (*Engine, error) {
	if opts.Store == nil || opts.Profiles == nil || opts.Servers == nil || opts.Process == nil {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "engine.new",
			"storage, profiles, servers and process are required")
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	assetsDir := strings.TrimSpace(opts.AssetsDir)
	if assetsDir == "" {
		assetsDir = filepath.Join(opts.Store.Root(), "geodata")
	}
	assetDirs := []string{assetsDir}
	geoLib := opts.GeoData
	if geoLib == nil {
		var err error
		geoLib, err = geodata.New(geodata.Options{Store: opts.Store, Root: opts.Store.Root(), AssetsDir: assetsDir, SeedEmbedded: true, Logger: opts.Log})
		if err != nil {
			return nil, err
		}
	}
	opts.Profiles.SetValidator(geoLib.ValidateProfileReferencesForSave)
	opts.Profiles.SetGeoResolver(geoLib)
	candidates := opts.Candidates
	if candidates == nil {
		candidates = config.NewCandidateStore(opts.Store, opts.Store.Root())
	}
	return &Engine{
		store:         opts.Store,
		candidates:    candidates,
		profiles:      opts.Profiles,
		servers:       opts.Servers,
		process:       opts.Process,
		observatory:   opts.Observatory,
		geodata:       geoLib,
		log:           opts.Log,
		now:           now,
		apiListen:     opts.APIListen,
		probeURL:      opts.ProbeURL,
		probeInterval: opts.ProbeInterval,
		accessLog:     opts.AccessLog,
		errorLog:      opts.ErrorLog,
		assetsDir:     assetsDir,
		assetDirs:     assetDirs,
		tagOwner:      map[string]string{},
	}, nil
}

// Profiles exposes the profile manager to the API.
func (e *Engine) Profiles() *profiles.Manager { return e.profiles }

// GeoData exposes the shared GeoData library to the API.
func (e *Engine) GeoData() *geodata.Library { return e.geodata }

func (e *Engine) compileProfile(ctx context.Context, p profiles.Profile) (profiles.Ruleset, error) {
	if e.geodata == nil {
		return p.CompileWith(ctx, nil)
	}
	return p.CompileWith(ctx, e.geodata)
}

// Enable compiles the servers assigned to one profile, validates the
// configuration with the pinned Xray binary, starts the owned process and only
// then publishes the same bytes as the persistent configuration.
//
// Order matters: the child reads a private temporary copy, so a failed start
// leaves the persistent file unchanged. A failed publication after a
// successful start is reported as not durable, never as unchanged.
func (e *Engine) Enable(ctx context.Context, serverID, profileID string) (xray.Status, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	cfg, err := e.loadSettings()
	if err != nil {
		return xray.Status{}, err
	}
	servers, err := e.servers.Servers(ctx, "")
	if err != nil {
		return xray.Status{}, err
	}
	profile, scoped, server, err := e.resolve(ctx, cfg, servers, serverID, profileID)
	if err != nil {
		return xray.Status{}, err
	}
	ruleset, err := e.compileProfile(ctx, profile)
	if err != nil {
		return xray.Status{}, err
	}
	if err := e.checkGeoAssets(ctx, ruleset); err != nil {
		return xray.Status{}, err
	}

	// A server passed to enable is a one-time manual selection: it narrows the
	// balancer selector, exactly like the saved manual override (document 18
	// section 7.4).
	pin := ""
	if strings.TrimSpace(serverID) != "" {
		pin = server.ID
	} else if cfg.SelectionMode == config.SelectionManual && cfg.ManualServerID != nil {
		pin = *cfg.ManualServerID
	}

	in, err := e.buildInput(ctx, cfg, ruleset, scoped, pin)
	if err != nil {
		return xray.Status{}, err
	}
	inputsDigest, err := digestInput(in)
	if err != nil {
		return xray.Status{}, vmerrors.Wrap(vmerrors.CodeInternal, "engine.digest", err)
	}
	result, err := e.process.Build(ctx, in)
	if err != nil {
		return xray.Status{}, err
	}
	if err := e.process.Validate(ctx, result.ConfigJSON); err != nil {
		return xray.Status{}, err
	}

	// The process starts first. An already-running engine or any start failure
	// returns before the persistent configuration is touched.
	status, err := e.process.Start(ctx, result.ConfigJSON)
	if err != nil {
		return xray.Status{}, err
	}

	savedOverride := ""
	if cfg.ManualServerID != nil {
		savedOverride = *cfg.ManualServerID
	}
	record := &Applied{
		Strategy:           string(cfg.Strategy),
		SelectionMode:      string(cfg.SelectionMode),
		ManualServer:       pin,
		SavedStrategy:      string(cfg.Strategy),
		SavedSelectionMode: string(cfg.SelectionMode),
		SavedOverride:      savedOverride,
		RequestedServer:    strings.TrimSpace(serverID),
		RequestedProfile:   strings.TrimSpace(profileID),
		ProfileID:          profile.ID,
		ServerIDs:          serverIDs(scoped),
		ConfigSHA256:       sha256Hex(result.ConfigJSON),
		InputsSHA256:       inputsDigest,
		AppliedAt:          e.now(),
	}

	outcome, pubErr := e.store.WriteAtomicOutcome(ConfigFile, result.ConfigJSON, storage.FileMode)
	if pubErr != nil {
		if !outcome.Published() {
			// The child runs the new bytes from its temporary copy while the
			// persistent file still holds the previous configuration. Stop the
			// child we just started, so saved, persisted and running state do
			// not disagree, and report the failure.
			stopErr := e.process.Stop(ctx)
			e.clearApplied()
			msg := fmt.Errorf("%s: configuration was not published", ConfigFile)
			if stopErr != nil {
				msg = fmt.Errorf("%s: configuration was not published; the started process could not be stopped: %v", ConfigFile, stopErr)
			}
			return xray.Status{}, vmerrors.Wrap(vmerrors.CodeStorage, "engine.publish", msg)
		}
		// Published but the directory sync failed: the running child and the
		// readable file agree, durability does not. Keep the child and say so.
		record.Durable = false
	} else {
		record.Durable = true
	}
	e.setApplied(record, scoped)

	if cfg.Intent != config.IntentEnabled {
		cfg.Intent = config.IntentEnabled
		if err := e.saveSettings(cfg); err != nil {
			e.clearApplied()
			_ = e.process.Stop(ctx)
			return xray.Status{}, err
		}
	}
	e.info("engine started from a validated configuration",
		"pid", status.PID, "server_id", server.ID, "profile_id", profile.ID,
		"servers", len(scoped), "strategy", cfg.Strategy, "durable", record.Durable)
	if pubErr != nil {
		return status, vmerrors.Wrap(vmerrors.CodeStorage, "engine.publish",
			fmt.Errorf("%s: published, directory sync failed: %w", ConfigFile, pubErr))
	}
	return status, nil
}

// Disable stops the owned process and records intent=disabled.
func (e *Engine) Disable(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.process.Stop(ctx); err != nil {
		return err
	}
	e.clearApplied()
	cfg, err := e.loadSettings()
	if err != nil {
		return err
	}
	if cfg.Intent != config.IntentDisabled {
		cfg.Intent = config.IntentDisabled
		if err := e.saveSettings(cfg); err != nil {
			return err
		}
	}
	e.info("engine stopped by user intent")
	return nil
}

// Process reports the observed child, not an assumption.
func (e *Engine) Process(ctx context.Context) (xray.Status, error) {
	return e.process.Status(ctx)
}

// Observation is one server observation. It is transient and never persisted.
type Observation struct {
	ServerID    string `json:"server_id"`
	OutboundTag string `json:"outbound_tag"`
	Alive       bool   `json:"alive"`
	DelayMS     int64  `json:"delay_ms"`
	LastSeen    int64  `json:"last_seen_ts"`
	LastTry     int64  `json:"last_try_ts"`
	Fresh       bool   `json:"fresh"`
	Selected    bool   `json:"selected"`
}

// Fallback is derived, never reported by Xray.
type Fallback struct {
	Active bool   `json:"active"`
	Mode   string `json:"mode"`
	Source string `json:"source"`
	Basis  string `json:"basis"`
}

// ObservatoryView is the application view of the native service.
type ObservatoryView struct {
	State      string        `json:"state"`
	ErrorCode  string        `json:"error_code,omitempty"`
	LastOKTS   int64         `json:"last_ok_ts,omitempty"`
	ObservedAt int64         `json:"observed_at"`
	Servers    []Observation `json:"servers"`
	Fallback   *Fallback     `json:"fallback,omitempty"`
	ColdStart  bool          `json:"cold_start,omitempty"`
	Strategy   string        `json:"strategy,omitempty"`
	EngineDown bool          `json:"engine_down,omitempty"`
}

// runningSelection is the effective selector of the running Xray config. It is
// read from the running configuration, not from saved settings which may have
// changed without a reconnect.
type runningSelection struct {
	Selected    map[string]bool
	Strategy    string
	FallbackTag string
}

type selectionStats struct {
	fresh      int
	freshAlive int
	stale      int
	staleAlive int
	missing    int
}

// Observe reads the native Observatory. The process state decides engine_down;
// an API error while the process runs is reported as observability=error and is
// not presented as a VPN failure.
//
// Diagnostics evaluate the effective selector of the running configuration
// (manual override narrows the selector to one outbound) and use only fresh
// observations for a normal availability verdict. Xray's pinned strategies
// differ: leastPing/leastLoad ignore unobserved outbounds and fall back during
// cold start, while random/roundRobin treat an unobserved candidate as alive
// and filter only observed Alive=false candidates. Fallback is derived from
// the running balancer's fallbackTag and is never reported when settings cannot
// be read or verified.
func (e *Engine) Observe(ctx context.Context) ObservatoryView {
	now := e.now()
	status, _ := e.process.Status(ctx)
	if !status.Running {
		return ObservatoryView{
			State:      xray.ObservabilityError,
			ObservedAt: now.UnixNano() / int64(time.Millisecond),
			Servers:    []Observation{},
			EngineDown: true,
		}
	}
	if e.observatory == nil {
		return ObservatoryView{State: xray.ObservabilityError, ObservedAt: now.UnixNano() / int64(time.Millisecond), Servers: []Observation{}}
	}
	res, _ := e.observatory.Get(ctx)
	view := ObservatoryView{
		State:      res.State,
		ErrorCode:  res.ErrorCode,
		ObservedAt: now.UnixNano() / int64(time.Millisecond),
		Servers:    []Observation{},
	}
	if !res.LastOK.IsZero() {
		view.LastOKTS = res.LastOK.UnixNano() / int64(time.Millisecond)
	}
	sel, haveSelection := e.loadRunningSelection()
	if haveSelection {
		view.Strategy = sel.Strategy
	}
	owners := e.owners(ctx)
	statuses := make(map[string]xray.OutboundStatus, len(res.Statuses))
	for _, st := range res.Statuses {
		statuses[st.Tag] = st
	}
	allFresh := 0
	allTotal := 0
	for _, st := range res.Statuses {
		owner, ok := owners[st.Tag]
		if !ok {
			continue
		}
		rec := Observation{
			ServerID:    owner,
			OutboundTag: st.Tag,
			Alive:       st.Alive,
			DelayMS:     st.DelayMS,
			LastSeen:    st.LastSeen,
			LastTry:     st.LastTry,
			Fresh:       st.Fresh(now),
			Selected:    haveSelection && sel.Selected[st.Tag],
		}
		if rec.Fresh {
			allFresh++
		}
		allTotal++
		view.Servers = append(view.Servers, rec)
	}

	if !haveSelection {
		// The selector of the running configuration cannot be read. Report the
		// raw observation state without claiming cold start or fallback.
		if view.State == xray.ObservabilityOK && allTotal > 0 && allFresh == 0 {
			view.State = xray.ObservabilityStale
		}
		return view
	}

	stats := selectionStats{}
	for tag := range sel.Selected {
		st, ok := statuses[tag]
		if !ok {
			stats.missing++
			continue
		}
		if st.Fresh(now) {
			stats.fresh++
			if st.Alive {
				stats.freshAlive++
			}
		} else {
			stats.stale++
			if st.Alive {
				stats.staleAlive++
			}
		}
	}
	if res.State == xray.ObservabilityOK {
		switch {
		case stats.fresh > 0:
			view.State = xray.ObservabilityOK
		case stats.stale > 0:
			view.State = xray.ObservabilityStale
		default:
			view.State = xray.ObservabilityNoData
		}
	}
	if res.State != xray.ObservabilityError && view.State == xray.ObservabilityNoData {
		view.ColdStart = true
	}

	// Fallback diagnostics are derived from the running balancer and fresh
	// observations. Stale observations never justify a new fallback claim, and
	// unreadable settings suppress the claim entirely.
	active := false
	basis := "no_alive_outbound"
	switch sel.Strategy {
	case "leastPing", "leastLoad":
		if view.ColdStart {
			active = true
			basis = "cold_start"
		} else if res.State == xray.ObservabilityOK && view.State == xray.ObservabilityOK &&
			stats.freshAlive == 0 && stats.staleAlive == 0 {
			active = true
		}
	case "random", "roundRobin":
		if res.State == xray.ObservabilityOK && view.State == xray.ObservabilityOK &&
			stats.freshAlive == 0 && stats.staleAlive == 0 && stats.missing == 0 {
			active = true
		}
	}
	if active {
		if _, err := e.loadSettings(); err == nil {
			mode := ""
			switch sel.FallbackTag {
			case xray.DirectTag:
				mode = "direct"
			case xray.BlackholeTag:
				mode = "block"
			}
			if mode != "" {
				view.Fallback = &Fallback{Active: true, Mode: mode, Source: "derived", Basis: basis}
			}
		}
	}
	return view
}

// loadRunningSelection reads the balancer selector, strategy and fallback tag
// of the running configuration. A missing or unreadable configuration is
// reported as unavailable, never guessed from saved settings.
func (e *Engine) loadRunningSelection() (runningSelection, bool) {
	body, err := e.store.Read(ConfigFile)
	if err != nil {
		return runningSelection{}, false
	}
	var doc xray.Config
	if err := json.Unmarshal(body, &doc); err != nil || doc.Routing == nil {
		return runningSelection{}, false
	}
	var bal *xray.Balancer
	for i := range doc.Routing.Balancers {
		if doc.Routing.Balancers[i].Tag == xray.BalancerTag {
			bal = &doc.Routing.Balancers[i]
			break
		}
	}
	if bal == nil && len(doc.Routing.Balancers) > 0 {
		bal = &doc.Routing.Balancers[0]
	}
	if bal == nil {
		return runningSelection{}, false
	}
	sel := runningSelection{Selected: map[string]bool{}, FallbackTag: bal.FallbackTag}
	if bal.Strategy != nil {
		sel.Strategy = bal.Strategy.Type
	}
	for _, out := range doc.Outbounds {
		if out.Tag == xray.DirectTag || out.Tag == xray.BlackholeTag {
			continue
		}
		for _, prefix := range bal.Selector {
			if strings.HasPrefix(out.Tag, prefix) {
				sel.Selected[out.Tag] = true
				break
			}
		}
	}
	return sel, true
}

// GetStrategy returns the candidate strategy and manual preference. Runtime
// selection remains derived from the confirmed configuration actually applied.
func (e *Engine) GetStrategy(ctx context.Context) (string, string, string, error) {
	snap, err := e.candidates.Load()
	if err != nil {
		return "", "", "", err
	}
	cfg := snap.Candidate
	override := ""
	if cfg.ManualServerID != nil {
		override = *cfg.ManualServerID
	}
	return string(cfg.Strategy), string(cfg.SelectionMode), override, nil
}

// SetStrategy edits the candidate strategy only. The confirmed configuration,
// running process and Policy Manager are not changed; the value becomes active
// only after the future approved Commit path and an explicit activation.
func (e *Engine) SetStrategy(ctx context.Context, strategy string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	result := e.candidates.Update(func(cfg *config.Config) error {
		cfg.Strategy = config.Strategy(strings.TrimSpace(strategy))
		return nil
	})
	if result.Err != nil {
		return result.Err
	}
	e.infoSelectionChange(ctx, "candidate strategy saved")
	return nil
}

// SetOverride pins one server of the current set in the candidate, or returns
// to automatic mode when serverID is empty. The pinned server must exist. The
// confirmed configuration and running process are not changed.
func (e *Engine) SetOverride(ctx context.Context, serverID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	serverID = strings.TrimSpace(serverID)
	if serverID != "" {
		srv, err := e.servers.Server(ctx, serverID)
		if err != nil {
			return err
		}
		if !srv.Enabled {
			return vmerrors.New(vmerrors.CodeValidation, "engine.override",
				"the selected server is disabled and cannot be pinned")
		}
	}
	result := e.candidates.Update(func(cfg *config.Config) error {
		if serverID == "" {
			cfg.SelectionMode = config.SelectionAuto
			cfg.ManualServerID = nil
			return nil
		}
		id := serverID
		cfg.SelectionMode = config.SelectionManual
		cfg.ManualServerID = &id
		return nil
	})
	if result.Err != nil {
		return result.Err
	}
	if serverID == "" {
		e.infoSelectionChange(ctx, "candidate manual override cleared")
	} else {
		e.infoSelectionChange(ctx, "candidate manual override saved")
	}
	return nil
}

// Selection reports the candidate selection, the applied configuration and the
// pending state. It never presents a saved candidate value as applied.
func (e *Engine) Selection(ctx context.Context) (SelectionView, error) {
	snap, err := e.candidates.Load()
	if err != nil {
		return SelectionView{}, err
	}
	cfg := snap.Candidate
	view := SelectionView{
		Strategy:         string(cfg.Strategy),
		Mode:             string(cfg.SelectionMode),
		ApplicationState: ApplicationNotActive,
	}
	if cfg.ManualServerID != nil {
		view.OverrideServerID = *cfg.ManualServerID
	}
	status, _ := e.process.Status(ctx)
	e.obsMu.RLock()
	applied := e.applied
	e.obsMu.RUnlock()
	if !status.Running {
		return view, nil
	}
	if applied == nil {
		// The child was started before this engine instance existed (daemon
		// restart). The applied values are not known, so they are not claimed.
		view.ApplicationState = ApplicationUnknown
		return view, nil
	}
	view.Applied = &AppliedView{
		Strategy:      applied.Strategy,
		SelectionMode: applied.SelectionMode,
		ManualServer:  applied.ManualServer,
		ProfileID:     applied.ProfileID,
		Servers:       len(applied.ServerIDs),
		AppliedAt:     applied.AppliedAt.UTC().Format(time.RFC3339),
		Durable:       applied.Durable,
	}
	view.ApplicationState = e.applicationState(ctx, cfg, applied)
	view.PendingReconnect = view.ApplicationState == ApplicationPending
	return view, nil
}

// applicationState compares the current saved state with the snapshot a
// running child accepted. Only an exact match is reported as applied. Saved
// changes that would alter the compiled configuration, or that cannot be
// compiled at all, are pending. The check never starts, stops or restarts the
// child.
func (e *Engine) applicationState(ctx context.Context, cfg config.Config, applied *Applied) string {
	override := ""
	if cfg.ManualServerID != nil {
		override = *cfg.ManualServerID
	}
	if applied.SavedStrategy != string(cfg.Strategy) ||
		applied.SavedSelectionMode != string(cfg.SelectionMode) ||
		applied.SavedOverride != override {
		return ApplicationPending
	}

	servers, err := e.servers.Servers(ctx, "")
	if err != nil {
		return ApplicationPending
	}
	profile, scoped, _, err := e.resolve(ctx, cfg, servers, applied.RequestedServer, applied.RequestedProfile)
	if err != nil {
		// The saved state can no longer produce a configuration. It cannot be
		// the configuration the child accepted.
		return ApplicationPending
	}
	ruleset, err := e.compileProfile(ctx, profile)
	if err != nil {
		return ApplicationPending
	}
	pin := applied.RequestedServer
	if pin == "" && cfg.SelectionMode == config.SelectionManual && cfg.ManualServerID != nil {
		pin = *cfg.ManualServerID
	}
	in, err := e.buildInput(ctx, cfg, ruleset, scoped, pin)
	if err != nil {
		return ApplicationUnknown
	}
	digest, err := digestInput(in)
	if err != nil {
		return ApplicationUnknown
	}
	if digest != applied.InputsSHA256 || profile.ID != applied.ProfileID {
		return ApplicationPending
	}
	return ApplicationApplied
}

// buildInput is the single place that turns saved state into compiler input.
// Enable compiles it; Selection fingerprints it, so both use the same rules.
func (e *Engine) buildInput(ctx context.Context, cfg config.Config, ruleset profiles.Ruleset, scoped []subscriptions.Server, pin string) (xray.BuildInput, error) {
	geoInput, err := e.geoDataInput(ctx, ruleset)
	if err != nil {
		return xray.BuildInput{}, err
	}
	return xray.BuildInput{
		Servers:         specs(scoped),
		Strategy:        string(cfg.Strategy),
		DirectOnFailure: cfg.DirectOnFail,
		Ruleset:         ruleset,
		GeoData:         geoInput,
		APIListen:       e.apiListen,
		ProbeURL:        e.probeURL,
		ProbeInterval:   e.probeInterval,
		LogLevel:        logLevel(cfg),
		AccessLog:       e.accessLog,
		ErrorLog:        e.errorLog,
		ManualServerID:  pin,
	}, nil
}

// geoDataInput maps the shared GeoData library into compiler input. The native
// updater block is only emitted when assets or GeoData rules need it.
func (e *Engine) geoDataInput(ctx context.Context, ruleset profiles.Ruleset) (*xray.GeoDataInput, error) {
	if e.geodata == nil {
		return nil, nil
	}
	views, err := e.geodata.List(ctx)
	if err != nil {
		return nil, err
	}
	files := make(map[string]string, len(views))
	for _, v := range views {
		files[v.ID] = v.File
	}
	assets, err := e.geodata.UpdaterAssets(ctx)
	if err != nil {
		return nil, err
	}
	hasRefs := false
	for _, r := range ruleset.Rules {
		if r.GeoIP != nil || r.GeoSite != nil {
			hasRefs = true
			break
		}
	}
	if len(assets) == 0 && !hasRefs {
		return nil, nil
	}
	out := make([]xray.GeoDataAsset, 0, len(assets))
	for _, a := range assets {
		out = append(out, xray.GeoDataAsset{URL: a.URL, File: a.File})
	}
	return &xray.GeoDataInput{
		Files: files, Assets: out,
		Cron: geodata.DefaultCron, Outbound: geodata.DefaultOutbound,
	}, nil
}

// digestInput is the deterministic fingerprint of one compiler input.
func digestInput(in xray.BuildInput) (string, error) {
	body, err := json.Marshal(in)
	if err != nil {
		return "", err
	}
	return sha256Hex(body), nil
}

func (e *Engine) infoSelectionChange(ctx context.Context, msg string) {
	status, _ := e.process.Status(ctx)
	e.info(msg, "running", status.Running, "note", "saved settings become active after an explicit stop and enable")
}

// resolve chooses the active profile and the enabled servers that belong to it.
// It refuses to guess when enabled servers carry different assignments.
func (e *Engine) resolve(ctx context.Context, cfg config.Config, servers []subscriptions.Server, requested, requestedProfile string) (profiles.Profile, []subscriptions.Server, subscriptions.Server, error) {
	items, err := e.profiles.List(ctx)
	if err != nil {
		return profiles.Profile{}, nil, subscriptions.Server{}, err
	}
	activeID := strings.TrimSpace(requestedProfile)
	if activeID == "" {
		activeID = strings.TrimSpace(cfg.ActiveProfileID)
	}
	if activeID != "" {
		var selected *profiles.Profile
		for i := range items {
			if items[i].ID == activeID {
				p := items[i]
				selected = &p
				break
			}
		}
		if selected == nil {
			return profiles.Profile{}, nil, subscriptions.Server{}, vmerrors.New(vmerrors.CodeNotFound,
				"engine.enable", "active profile not found")
		}
		scoped := make([]subscriptions.Server, 0, len(servers))
		for _, s := range servers {
			if !s.Enabled {
				continue
			}
			if s.Restricted == selected.Restricted {
				scoped = append(scoped, s)
			}
		}
		if len(scoped) == 0 {
			return profiles.Profile{}, nil, subscriptions.Server{}, vmerrors.New(vmerrors.CodeConflict,
				"engine.enable", "no enabled server is compatible with the active profile")
		}
		if id := strings.TrimSpace(requested); id != "" {
			if _, ok := findByID(scoped, id); !ok {
				return profiles.Profile{}, nil, subscriptions.Server{}, vmerrors.New(vmerrors.CodeConflict,
					"engine.enable", "the selected server is not compatible with the active profile")
			}
		}
		if cfg.SelectionMode == config.SelectionManual && cfg.ManualServerID != nil {
			if _, ok := findByID(scoped, *cfg.ManualServerID); !ok {
				return profiles.Profile{}, nil, subscriptions.Server{}, vmerrors.New(vmerrors.CodeConflict,
					"engine.enable", "the manually selected server is not compatible with the active profile")
			}
		}
		chosen := scoped[0]
		if id := strings.TrimSpace(requested); id != "" {
			chosen, _ = findByID(scoped, id)
		} else if cfg.SelectionMode == config.SelectionManual && cfg.ManualServerID != nil {
			chosen, _ = findByID(scoped, *cfg.ManualServerID)
		}
		return *selected, scoped, chosen, nil
	}
	known := make(map[string]bool, len(items))
	for _, p := range items {
		known[p.ID] = true
	}
	assignments, err := e.profiles.Assignments(ctx)
	if err != nil {
		return profiles.Profile{}, nil, subscriptions.Server{}, err
	}
	byServer := make(map[string]string, len(assignments))
	for _, a := range assignments {
		if !known[a.ProfileID] {
			// A stale assignment must never reach the compiler.
			return profiles.Profile{}, nil, subscriptions.Server{}, vmerrors.New(vmerrors.CodeInvalidState,
				"engine.resolve", "a saved assignment references a missing profile")
		}
		byServer[a.ServerID] = a.ProfileID
	}
	effective := func(s subscriptions.Server) string {
		if s.Restricted {
			return profiles.RestrictedProfile().ID
		}
		if id := byServer[s.ID]; id != "" {
			return id
		}
		return DefaultProfileID
	}

	enabled := make([]subscriptions.Server, 0, len(servers))
	distinct := map[string]bool{}
	for _, s := range servers {
		if !s.Enabled {
			continue
		}
		enabled = append(enabled, s)
		distinct[effective(s)] = true
	}
	if len(enabled) == 0 {
		return profiles.Profile{}, nil, subscriptions.Server{}, vmerrors.New(vmerrors.CodeValidation,
			"engine.enable", "no enabled server to activate")
	}

	active := strings.TrimSpace(requestedProfile)
	switch {
	case active != "":
	case strings.TrimSpace(requested) != "":
		srv, ok := findByID(enabled, requested)
		if !ok {
			return profiles.Profile{}, nil, subscriptions.Server{}, vmerrors.New(vmerrors.CodeNotFound,
				"engine.enable", "requested server is not in the enabled set")
		}
		active = effective(srv)
	case cfg.SelectionMode == config.SelectionManual && cfg.ManualServerID != nil:
		srv, ok := findByID(enabled, *cfg.ManualServerID)
		if !ok {
			return profiles.Profile{}, nil, subscriptions.Server{}, vmerrors.New(vmerrors.CodeNotFound,
				"engine.enable", "the manually selected server is not in the enabled set")
		}
		active = effective(srv)
	default:
		if len(distinct) != 1 {
			return profiles.Profile{}, nil, subscriptions.Server{}, vmerrors.New(vmerrors.CodeConflict,
				"engine.enable", "enabled servers are assigned to different profiles; select a profile explicitly")
		}
		for id := range distinct {
			active = id
		}
	}

	profile, err := e.profiles.Get(ctx, active)
	if err != nil {
		return profiles.Profile{}, nil, subscriptions.Server{}, err
	}
	scoped := make([]subscriptions.Server, 0, len(enabled))
	for _, s := range enabled {
		if effective(s) == active {
			scoped = append(scoped, s)
		}
	}
	if len(scoped) == 0 {
		return profiles.Profile{}, nil, subscriptions.Server{}, vmerrors.New(vmerrors.CodeConflict,
			"engine.enable", "no enabled server is assigned to the selected profile")
	}
	if id := strings.TrimSpace(requested); id != "" {
		if _, ok := findByID(scoped, id); !ok {
			return profiles.Profile{}, nil, subscriptions.Server{}, vmerrors.New(vmerrors.CodeConflict,
				"engine.enable", "the selected server is assigned to a different profile")
		}
	}
	if cfg.SelectionMode == config.SelectionManual && cfg.ManualServerID != nil {
		if _, ok := findByID(scoped, *cfg.ManualServerID); !ok {
			return profiles.Profile{}, nil, subscriptions.Server{}, vmerrors.New(vmerrors.CodeConflict,
				"engine.enable", "the manually selected server is assigned to a different profile")
		}
	}

	chosen := scoped[0]
	if id := strings.TrimSpace(requested); id != "" {
		chosen, _ = findByID(scoped, id)
	} else if cfg.SelectionMode == config.SelectionManual && cfg.ManualServerID != nil {
		chosen, _ = findByID(scoped, *cfg.ManualServerID)
	}
	if profile.Restricted != chosen.Restricted {
		return profiles.Profile{}, nil, subscriptions.Server{}, vmerrors.New(vmerrors.CodeForbidden,
			"engine.enable", "the restricted profile and restricted subscription do not match")
	}
	return profile, scoped, chosen, nil
}

// owners maps outbound tags to server IDs. The last successful build is used;
// after a restart the current server set is derived again so observations are
// not lost.
func (e *Engine) owners(ctx context.Context) map[string]string {
	e.obsMu.RLock()
	owners := e.tagOwner
	e.obsMu.RUnlock()
	if len(owners) > 0 {
		return owners
	}
	servers, err := e.servers.Servers(ctx, "")
	if err != nil {
		return map[string]string{}
	}
	built := make(map[string]string, len(servers))
	for _, s := range servers {
		built[xray.ServerTag(s.ID)] = s.ID
	}
	e.obsMu.Lock()
	e.tagOwner = built
	e.obsMu.Unlock()
	return built
}

func (e *Engine) setApplied(record *Applied, scoped []subscriptions.Server) {
	owners := make(map[string]string, len(scoped))
	for _, s := range scoped {
		owners[xray.ServerTag(s.ID)] = s.ID
	}
	e.obsMu.Lock()
	e.applied = record
	e.tagOwner = owners
	e.obsMu.Unlock()
}

func (e *Engine) clearApplied() {
	e.obsMu.Lock()
	e.applied = nil
	e.obsMu.Unlock()
}

func (e *Engine) loadSettings() (config.Config, error) {
	cfg, found, err := config.Load(e.store, config.SettingsFileName)
	if err != nil {
		return config.Config{}, err
	}
	if !found {
		return config.Config{}, vmerrors.New(vmerrors.CodeNotFound, "engine.settings",
			"settings.json is missing")
	}
	return cfg, nil
}

func (e *Engine) saveSettings(cfg config.Config) error {
	body, err := config.Marshal(cfg)
	if err != nil {
		return err
	}
	outcome, err := e.store.WriteAtomicOutcome(config.SettingsFileName, body, storage.FileMode)
	if err != nil {
		return vmerrors.Wrap(vmerrors.CodeStorage, "engine.settings",
			fmt.Errorf("settings.json: published=%t: %w", outcome.Published(), err))
	}
	return nil
}

// checkGeoAssets refuses a profile when any referenced shared GeoData dataset
// or category is unavailable. Validation happens before Xray validation, start
// and publication, so the last-known-good configuration stays in place.
func (e *Engine) checkGeoAssets(ctx context.Context, set profiles.Ruleset) error {
	if e.geodata == nil {
		return nil
	}
	for _, r := range set.Rules {
		if r.GeoIP != nil {
			if err := e.geodata.ValidateReference(ctx, geodata.KindGeoIP, *r.GeoIP); err != nil {
				return vmerrors.New(vmerrors.CodeNotFound, "engine.assets",
					fmt.Sprintf("geo asset unavailable for %s:%s: %v", r.GeoIP.DatasetID, r.GeoIP.Category, err))
			}
		}
		if r.GeoSite != nil {
			if err := e.geodata.ValidateReference(ctx, geodata.KindGeoSite, *r.GeoSite); err != nil {
				return vmerrors.New(vmerrors.CodeNotFound, "engine.assets",
					fmt.Sprintf("geo asset unavailable for %s:%s: %v", r.GeoSite.DatasetID, r.GeoSite.Category, err))
			}
		}
	}
	return nil
}

// MissingGeoAssets reports missing dataset/category references of a stored
// profile. A profile without geo rules returns an empty list.
func (e *Engine) MissingGeoAssets(ctx context.Context, profileID string) ([]string, error) {
	p, err := e.profiles.Get(ctx, profileID)
	if err != nil {
		return nil, err
	}
	if _, err := e.compileProfile(ctx, p); err != nil {
		return nil, err
	}
	if e.geodata == nil {
		return []string{}, nil
	}
	missing := make([]string, 0)
	for _, r := range p.Rules {
		if r.GeoIP != nil {
			if err := e.geodata.ValidateReference(ctx, geodata.KindGeoIP, *r.GeoIP); err != nil {
				missing = append(missing, r.GeoIP.DatasetID+":"+r.GeoIP.Category)
			}
		}
		if r.GeoSite != nil {
			if err := e.geodata.ValidateReference(ctx, geodata.KindGeoSite, *r.GeoSite); err != nil {
				missing = append(missing, r.GeoSite.DatasetID+":"+r.GeoSite.Category)
			}
		}
	}
	return missing, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func findByID(servers []subscriptions.Server, id string) (subscriptions.Server, bool) {
	for _, s := range servers {
		if s.ID == id {
			return s, true
		}
	}
	return subscriptions.Server{}, false
}

func serverIDs(servers []subscriptions.Server) []string {
	ids := make([]string, 0, len(servers))
	for _, s := range servers {
		ids = append(ids, s.ID)
	}
	sort.Strings(ids)
	return ids
}

func sha256Hex(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func specs(servers []subscriptions.Server) []xray.ServerSpec {
	out := make([]xray.ServerSpec, 0, len(servers))
	for _, s := range servers {
		out = append(out, xray.ServerSpec{
			ID:                   s.ID,
			Protocol:             s.Protocol,
			Host:                 s.Host,
			Port:                 s.Port,
			Transport:            s.Transport,
			Security:             s.Security,
			SNI:                  s.SNI,
			Fingerprint:          s.Fingerprint,
			PublicKey:            s.PublicKey,
			ShortID:              s.ShortID,
			SpiderX:              s.SpiderX,
			Flow:                 s.Flow,
			Path:                 s.Path,
			HostHeader:           s.HostHeader,
			ServiceName:          s.ServiceName,
			GRPCAuthority:        s.GRPCAuthority,
			GRPCMultiMode:        s.GRPCMultiMode,
			XHTTPMode:            s.XHTTPMode,
			XHTTPExtra:           s.XHTTPExtra,
			ALPN:                 s.Alpn,
			KCPMTU:               s.KCPMTU,
			KCPTTI:               s.KCPTTI,
			KCPUplink:            s.KCPUplink,
			KCPDownlink:          s.KCPDownlink,
			KCPCwnd:              s.KCPCwnd,
			KCPWindow:            s.KCPWindow,
			UUID:                 s.UUID,
			Password:             s.Password,
			Encryption:           s.Encryption,
			HysteriaAuth:         s.HysteriaAuth,
			ECHConfigList:        s.ECHConfigList,
			PinnedPeerCertSHA256: s.PinnedPeerCertSHA256,
			Enabled:              s.Enabled,
		})
	}
	return out
}

func logLevel(cfg config.Config) string {
	if cfg.Logs != nil {
		return cfg.Logs.Level
	}
	return ""
}

func (e *Engine) info(msg string, kv ...any) {
	if e.log != nil {
		e.log.Info(msg, kv...)
	}
}
