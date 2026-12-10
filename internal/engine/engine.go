// Package engine coordinates the Phase 4 vertical slice: it turns the saved
// server set, settings and one profile into a validated Xray configuration,
// publishes the last-good configuration, starts or stops the existing managed
// Xray process and reads the native Observatory.
//
// The engine owns no process, no lock and no storage implementation. The Xray
// ProcessManager owns the single child process; internal/storage is the only
// writer; internal/profiles owns the profile files.
package engine

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/subscriptions"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

// ConfigFile is the persistent generated configuration inside the persistent
// root. It is replaced only after static invariants and `xray run -test` pass.
const ConfigFile = "xray/config.json"

// DefaultProfileID is the profile used when no profile is selected or assigned.
const DefaultProfileID = "prf_default"

// Options configures the engine.
type Options struct {
	Store       *storage.Store
	Profiles    *profiles.Manager
	Servers     ServerSource
	Process     *xray.ProcessManager
	Observatory *xray.Observatory
	Log         logging.Logger
	Now         func() time.Time

	APIListen     string
	ProbeURL      string
	ProbeInterval string
	AccessLog     string
	ErrorLog      string
}

// ServerSource is the read-only server registry surface the engine needs.
type ServerSource interface {
	Servers(ctx context.Context, subscriptionID string) ([]subscriptions.Server, error)
	Server(ctx context.Context, id string) (subscriptions.Server, error)
}

// Engine is the Phase 4 coordinator.
type Engine struct {
	store       *storage.Store
	profiles    *profiles.Manager
	servers     ServerSource
	process     *xray.ProcessManager
	observatory *xray.Observatory
	log         logging.Logger
	now         func() time.Time

	apiListen     string
	probeURL      string
	probeInterval string
	accessLog     string
	errorLog      string

	mu       sync.Mutex
	obsMu    sync.RWMutex
	tagOwner map[string]string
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
	return &Engine{
		store:         opts.Store,
		profiles:      opts.Profiles,
		servers:       opts.Servers,
		process:       opts.Process,
		observatory:   opts.Observatory,
		log:           opts.Log,
		now:           now,
		apiListen:     opts.APIListen,
		probeURL:      opts.ProbeURL,
		probeInterval: opts.ProbeInterval,
		accessLog:     opts.AccessLog,
		errorLog:      opts.ErrorLog,
		tagOwner:      map[string]string{},
	}, nil
}

// Profiles exposes the profile manager to the API.
func (e *Engine) Profiles() *profiles.Manager { return e.profiles }

// Enable compiles the selected server and profile, validates the configuration
// with the pinned Xray binary, publishes it and starts the owned process. Any
// failure before publication leaves the previous configuration untouched.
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
	server, err := chooseServer(servers, cfg, serverID)
	if err != nil {
		return xray.Status{}, err
	}
	if profileID == "" {
		if assigned, aErr := e.profiles.ProfileForServer(ctx, server.ID); aErr != nil {
			return xray.Status{}, aErr
		} else if assigned != "" {
			profileID = assigned
		}
	}
	if profileID == "" {
		profileID = DefaultProfileID
	}
	profile, err := e.profiles.Get(ctx, profileID)
	if err != nil {
		return xray.Status{}, err
	}
	if profile.ID == profiles.RestrictedProfile().ID && !server.Restricted {
		return xray.Status{}, vmerrors.New(vmerrors.CodeForbidden, "engine.enable",
			"the restricted profile can only be used with a restricted subscription")
	}
	if server.Restricted && !profile.Restricted {
		return xray.Status{}, vmerrors.New(vmerrors.CodeForbidden, "engine.enable",
			"a restricted subscription server cannot use a custom profile")
	}
	ruleset, err := profile.Compile()
	if err != nil {
		return xray.Status{}, err
	}

	in := xray.BuildInput{
		Servers:         specs(servers),
		Strategy:        string(cfg.Strategy),
		DirectOnFailure: cfg.DirectOnFail,
		Ruleset:         ruleset,
		APIListen:       e.apiListen,
		ProbeURL:        e.probeURL,
		ProbeInterval:   e.probeInterval,
		LogLevel:        logLevel(cfg),
		AccessLog:       e.accessLog,
		ErrorLog:        e.errorLog,
	}
	if cfg.SelectionMode == config.SelectionManual && cfg.ManualServerID != nil && serverID == "" {
		in.ManualServerID = *cfg.ManualServerID
	}
	result, err := e.process.Build(ctx, in)
	if err != nil {
		return xray.Status{}, err
	}
	if err := e.process.Validate(ctx, result.ConfigJSON); err != nil {
		return xray.Status{}, err
	}
	// The previous configuration is replaced only after successful validation.
	outcome, err := e.store.WriteAtomicOutcome(ConfigFile, result.ConfigJSON, storage.FileMode)
	if err != nil {
		return xray.Status{}, vmerrors.Wrap(vmerrors.CodeStorage, "engine.publish",
			fmt.Errorf("%s: published=%t: %w", ConfigFile, outcome.Published(), err))
	}
	status, err := e.process.Start(ctx, result.ConfigJSON)
	if err != nil {
		return xray.Status{}, err
	}

	// Persist the intent only after the engine accepted the configuration. A
	// failed settings write stops the just-started process instead of leaving
	// an unrecorded running engine.
	if cfg.Intent != config.IntentEnabled {
		cfg.Intent = config.IntentEnabled
		if err := e.saveSettings(cfg); err != nil {
			_ = e.process.Stop(ctx)
			return xray.Status{}, err
		}
	}
	owners := make(map[string]string, len(servers))
	for _, s := range servers {
		owners[xray.ServerTag(s.ID)] = s.ID
	}
	e.obsMu.Lock()
	e.tagOwner = owners
	e.obsMu.Unlock()
	e.info("engine started from a validated configuration",
		"pid", status.PID, "server_id", server.ID, "profile_id", profile.ID, "strategy", cfg.Strategy)
	return status, nil
}

// Disable stops the owned process and records intent=disabled.
func (e *Engine) Disable(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.process.Stop(ctx); err != nil {
		return err
	}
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
	EngineDown bool          `json:"engine_down,omitempty"`
}

// Observe reads the native Observatory. The process state decides engine_down;
// an API error while the process runs is reported as observability=error and is
// not presented as a VPN failure.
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
	owners := e.owners(ctx)
	fresh := 0
	alive := 0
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
		}
		if rec.Fresh {
			fresh++
			if rec.Alive {
				alive++
			}
		}
		view.Servers = append(view.Servers, rec)
	}
	if view.State == xray.ObservabilityOK && len(view.Servers) > 0 && fresh == 0 {
		view.State = xray.ObservabilityStale
	}
	if view.State == xray.ObservabilityOK && fresh > 0 && alive == 0 {
		mode := "block"
		if e.directOnFailure() {
			mode = "direct"
		}
		view.Fallback = &Fallback{Active: true, Mode: mode, Source: "derived", Basis: "no_alive_outbound"}
	}
	return view
}

// GetStrategy returns the saved strategy and manual override.
func (e *Engine) GetStrategy(ctx context.Context) (string, string, string, error) {
	cfg, err := e.loadSettings()
	if err != nil {
		return "", "", "", err
	}
	override := ""
	if cfg.ManualServerID != nil {
		override = *cfg.ManualServerID
	}
	return string(cfg.Strategy), string(cfg.SelectionMode), override, nil
}

// SetStrategy saves a standard Xray strategy.
func (e *Engine) SetStrategy(ctx context.Context, strategy string) error {
	cfg, err := e.loadSettings()
	if err != nil {
		return err
	}
	cfg.Strategy = config.Strategy(strings.TrimSpace(strategy))
	if err := cfg.Validate(); err != nil {
		return err
	}
	return e.saveSettings(cfg)
}

// SetOverride pins one server of the current set, or returns to automatic mode
// when serverID is empty. The pinned server must exist.
func (e *Engine) SetOverride(ctx context.Context, serverID string) error {
	cfg, err := e.loadSettings()
	if err != nil {
		return err
	}
	serverID = strings.TrimSpace(serverID)
	if serverID == "" {
		cfg.SelectionMode = config.SelectionAuto
		cfg.ManualServerID = nil
		return e.saveSettings(cfg)
	}
	if _, err := e.servers.Server(ctx, serverID); err != nil {
		return err
	}
	id := serverID
	cfg.SelectionMode = config.SelectionManual
	cfg.ManualServerID = &id
	if err := cfg.Validate(); err != nil {
		return err
	}
	return e.saveSettings(cfg)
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

func (e *Engine) directOnFailure() bool {
	cfg, err := e.loadSettings()
	if err != nil {
		return true
	}
	return cfg.DirectOnFail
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

func chooseServer(servers []subscriptions.Server, cfg config.Config, requested string) (subscriptions.Server, error) {
	if strings.TrimSpace(requested) != "" {
		for _, s := range servers {
			if s.ID == requested && s.Enabled {
				return s, nil
			}
		}
		return subscriptions.Server{}, vmerrors.New(vmerrors.CodeNotFound, "engine.enable",
			"requested server is not in the current set")
	}
	if cfg.SelectionMode == config.SelectionManual && cfg.ManualServerID != nil {
		for _, s := range servers {
			if s.ID == *cfg.ManualServerID && s.Enabled {
				return s, nil
			}
		}
		return subscriptions.Server{}, vmerrors.New(vmerrors.CodeNotFound, "engine.enable",
			"the manually selected server is not in the current set")
	}
	for _, s := range servers {
		if s.Enabled {
			return s, nil
		}
	}
	return subscriptions.Server{}, vmerrors.New(vmerrors.CodeValidation, "engine.enable",
		"no enabled server to activate")
}

func specs(servers []subscriptions.Server) []xray.ServerSpec {
	out := make([]xray.ServerSpec, 0, len(servers))
	for _, s := range servers {
		out = append(out, xray.ServerSpec{
			ID:          s.ID,
			Protocol:    s.Protocol,
			Host:        s.Host,
			Port:        s.Port,
			Transport:   s.Transport,
			Security:    s.Security,
			SNI:         s.SNI,
			Fingerprint: s.Fingerprint,
			PublicKey:   s.PublicKey,
			ShortID:     s.ShortID,
			Flow:        s.Flow,
			Path:        s.Path,
			HostHeader:  s.HostHeader,
			ServiceName: s.ServiceName,
			ALPN:        s.Alpn,
			UUID:        s.UUID,
			Password:    s.Password,
			Encryption:  s.Encryption,
			Enabled:     s.Enabled,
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
