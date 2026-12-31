// Package config holds the canonical settings model of VPN Manager (U9) and
// the read/validate helpers used by Storage.
//
// The model follows document 13 sections 4.1 and 11: intent, strategy,
// selection mode, optional manual server override, direct_on_failure,
// subscription autoupdate, UDP allowlist, UI flag and the optional logs level.
// Superseded fields (monitor, recovery, udp.mode, dns.*, server_health,
// last_working_server, proxy_fallback, logs.rotate_size_mb and others) are not
// part of the model and are rejected as unknown fields.
//
// The package performs no file I/O: reading is done through the Reader
// interface implemented by internal/storage, writing is the responsibility of
// Storage and the bootstrap package.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// SchemaVersion is the supported settings schema version.
const SchemaVersion = 1

// SettingsFileName is the canonical working settings file name inside the
// persistent root.
const SettingsFileName = "settings.json"

// Reader is the minimal read abstraction implemented by *storage.Store. A
// missing file is reported as VM_ERR_NOT_FOUND.
type Reader interface {
	Read(name string) ([]byte, error)
}

// Intent is the user's VPN intent.
type Intent string

const (
	IntentEnabled  Intent = "enabled"
	IntentDisabled Intent = "disabled"
)

// Strategy is the stock Xray balancer strategy.
type Strategy string

const (
	StrategyRandom     Strategy = "random"
	StrategyRoundRobin Strategy = "roundRobin"
	StrategyLeastPing  Strategy = "leastPing"
	StrategyLeastLoad  Strategy = "leastLoad"
)

// SelectionMode is the server selection mode.
type SelectionMode string

const (
	SelectionAuto   SelectionMode = "auto"
	SelectionManual SelectionMode = "manual"
)

// PortRange is one UDP allowlist entry.
type PortRange struct {
	From int `json:"from"`
	To   int `json:"to"`
}

// Autoupdate is the subscription autoupdate policy.
type Autoupdate struct {
	Enabled       bool `json:"enabled"`
	IntervalHours int  `json:"interval_hours"`
}

// Subscription groups subscription-related settings.
type Subscription struct {
	Autoupdate Autoupdate `json:"autoupdate"`
}

// UDP groups UDP policy settings. The allowlist is the only UDP parameter.
type UDP struct {
	Allowlist []PortRange `json:"allowlist"`
}

// UI groups interface settings.
type UI struct {
	ShowAdvanced bool `json:"show_advanced"`
}

// Logs groups log settings. The block is optional: a missing block means the
// stock Xray log level, and its absence is preserved on rewrite.
type Logs struct {
	Level string `json:"level,omitempty"`
}

// Config is the settings document stored in settings.json. Unknown fields are
// rejected; a missing optional field keeps its documented default.
type Config struct {
	SchemaVersion  int           `json:"schema_version"`
	Intent         Intent        `json:"intent"`
	Strategy       Strategy      `json:"strategy"`
	SelectionMode  SelectionMode `json:"selection_mode"`
	ManualServerID *string       `json:"manual_server_id"`
	// ActiveProfileID selects the single active normalized Routing Profile.
	// Empty keeps the legacy server-assignment resolution for upgrades.
	ActiveProfileID string       `json:"active_profile_id,omitempty"`
	DirectOnFail    bool         `json:"direct_on_failure"`
	Subscription    Subscription `json:"subscription"`
	UDP             UDP          `json:"udp"`
	UI              UI           `json:"ui"`
	Logs            *Logs        `json:"logs,omitempty"`
}

// Log levels accepted by the optional logs block.
const (
	LogLevelDebug   = "debug"
	LogLevelInfo    = "info"
	LogLevelWarning = "warning"
	LogLevelError   = "error"
	LogLevelNone    = "none"
)

// Default returns the documented first-run settings.
func Default() Config {
	return Config{
		SchemaVersion: SchemaVersion,
		Intent:        IntentDisabled,
		Strategy:      StrategyRandom,
		SelectionMode: SelectionAuto,
		DirectOnFail:  true,
		Subscription: Subscription{
			Autoupdate: Autoupdate{Enabled: false, IntervalHours: 24},
		},
		UDP: UDP{Allowlist: []PortRange{}},
		UI:  UI{ShowAdvanced: false},
	}
}

// Validate checks the documented values and cross-field rules.
func (c Config) Validate() error {
	if c.SchemaVersion != SchemaVersion {
		return vmerrors.New(vmerrors.CodeValidation, "config.validate",
			fmt.Sprintf("unsupported schema_version: %d (expected %d)", c.SchemaVersion, SchemaVersion))
	}
	switch c.Intent {
	case IntentEnabled, IntentDisabled:
	default:
		return vmerrors.New(vmerrors.CodeValidation, "config.validate",
			fmt.Sprintf("invalid intent: %q", c.Intent))
	}
	switch c.Strategy {
	case StrategyRandom, StrategyRoundRobin, StrategyLeastPing, StrategyLeastLoad:
	default:
		return vmerrors.New(vmerrors.CodeValidation, "config.validate",
			fmt.Sprintf("invalid strategy: %q", c.Strategy))
	}
	switch c.SelectionMode {
	case SelectionAuto:
		if c.ManualServerID != nil {
			return vmerrors.New(vmerrors.CodeValidation, "config.validate",
				"manual_server_id must be null when selection_mode is auto")
		}
	case SelectionManual:
		if c.ManualServerID == nil || strings.TrimSpace(*c.ManualServerID) == "" {
			return vmerrors.New(vmerrors.CodeValidation, "config.validate",
				"manual_server_id is required when selection_mode is manual")
		}
	default:
		return vmerrors.New(vmerrors.CodeValidation, "config.validate",
			fmt.Sprintf("invalid selection_mode: %q", c.SelectionMode))
	}
	switch c.Subscription.Autoupdate.IntervalHours {
	case 6, 12, 24:
	default:
		return vmerrors.New(vmerrors.CodeValidation, "config.validate",
			fmt.Sprintf("invalid subscription.autoupdate.interval_hours: %d", c.Subscription.Autoupdate.IntervalHours))
	}
	for i, r := range c.UDP.Allowlist {
		if r.From < 1 || r.To > 65535 || r.From > r.To {
			return vmerrors.New(vmerrors.CodeValidation, "config.validate",
				fmt.Sprintf("invalid UDP port range at index %d: %d-%d", i, r.From, r.To))
		}
	}
	if c.ActiveProfileID != "" {
		if len(c.ActiveProfileID) > 64 {
			return vmerrors.New(vmerrors.CodeValidation, "config.validate", "active_profile_id is too long")
		}
		for _, r := range c.ActiveProfileID {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
				continue
			}
			return vmerrors.New(vmerrors.CodeValidation, "config.validate", "active_profile_id has invalid characters")
		}
	}
	if c.Logs != nil && c.Logs.Level != "" {
		switch c.Logs.Level {
		case LogLevelDebug, LogLevelInfo, LogLevelWarning, LogLevelError, LogLevelNone:
		default:
			return vmerrors.New(vmerrors.CodeValidation, "config.validate",
				fmt.Sprintf("invalid logs.level: %q", c.Logs.Level))
		}
	}
	return nil
}

// Normalize fills in collections that must be present in the document.
func (c *Config) Normalize() {
	if c.UDP.Allowlist == nil {
		c.UDP.Allowlist = []PortRange{}
	}
}

// ParseBytes parses a settings document. Unknown fields and missing required
// fields are errors; absent optional fields keep their defaults.
func ParseBytes(data []byte) (Config, error) {
	raw := bytes.TrimSpace(data)
	if len(raw) == 0 {
		return Config{}, vmerrors.New(vmerrors.CodeValidation, "config.parse", "empty settings document")
	}

	// schema_version is mandatory: a zero value must not silently fall back to
	// the default.
	var probe struct {
		SchemaVersion *int `json:"schema_version"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return Config{}, vmerrors.Wrap(vmerrors.CodeValidation, "config.parse", err)
	}
	if probe.SchemaVersion == nil {
		return Config{}, vmerrors.New(vmerrors.CodeValidation, "config.parse",
			"mandatory field schema_version is missing")
	}

	cfg := Default()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, vmerrors.Wrap(vmerrors.CodeValidation, "config.parse", err)
	}
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Parse parses a settings document from a stream (size limit 1 MiB).
func Parse(r io.Reader) (Config, error) {
	raw, err := io.ReadAll(io.LimitReader(r, 1<<20))
	if err != nil {
		return Config{}, vmerrors.Wrap(vmerrors.CodeStorage, "config.parse", err)
	}
	return ParseBytes(raw)
}

// EditableProjection returns the canonical editable-settings projection of
// cfg. Intent is runtime-only control and is excluded from candidate and
// confirmed-baseline revisions and comparisons, so the projection replaces it
// with a fixed value before hashing. All other fields are preserved.
func EditableProjection(cfg Config) Config {
	cfg.Intent = IntentDisabled
	return cfg
}

// EditableRevision derives the stable non-negative revision of the editable
// settings projection (all fields except the runtime-only Intent). Candidate
// revision, confirmed-baseline revision and candidate-versus-confirmed
// comparison use this same deterministic function.
func EditableRevision(cfg Config) (int64, error) {
	return Revision(EditableProjection(cfg))
}

// Revision derives the stable non-negative full-document settings revision
// from the canonical settings document, including Intent. It remains a general
// document revision; candidate and confirmed-baseline code uses
// EditableRevision instead.
func Revision(cfg Config) (int64, error) {
	body, err := Marshal(cfg)
	if err != nil {
		return 0, err
	}
	h := fnv.New64a()
	_, _ = h.Write(body)
	return int64(h.Sum64() & 0x7fffffff), nil
}

// Marshal renders the canonical document. All documented fields are written,
// so a read followed by a write never drops a supported field.
func Marshal(cfg Config) ([]byte, error) {
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	body, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, vmerrors.Wrap(vmerrors.CodeInternal, "config.marshal", err)
	}
	return append(body, '\n'), nil
}

// Load reads settings through the Storage abstraction. A missing file is the
// normal first run: defaults are returned with found=false.
func Load(r Reader, name string) (cfg Config, found bool, err error) {
	if r == nil {
		return Config{}, false, vmerrors.New(vmerrors.CodeInvalidArgument, "config.load",
			"storage is not provided")
	}
	if strings.TrimSpace(name) == "" {
		return Config{}, false, vmerrors.New(vmerrors.CodeInvalidArgument, "config.load",
			"empty settings file name")
	}
	data, err := r.Read(name)
	if err != nil {
		if vmerrors.Is(err, vmerrors.CodeNotFound) {
			return Default(), false, nil
		}
		return Config{}, false, vmerrors.Wrap(vmerrors.CodeStorage, "config.load", err)
	}

	cfg, err = ParseBytes(data)
	if err != nil {
		return Config{}, true, err
	}
	return cfg, true, nil
}
