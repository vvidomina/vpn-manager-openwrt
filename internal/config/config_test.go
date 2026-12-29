package config

import (
	"reflect"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// memReader is a minimal Reader for tests.
type memReader map[string][]byte

func (m memReader) Read(name string) ([]byte, error) {
	if data, ok := m[name]; ok {
		return data, nil
	}
	return nil, vmerrors.New(vmerrors.CodeNotFound, "mem.read", "no file: "+name)
}

// failReader simulates a storage failure that is not a missing file.
type failReader struct{}

func (failReader) Read(string) ([]byte, error) {
	return nil, vmerrors.New(vmerrors.CodeStorage, "mem.read", "io unavailable")
}

func TestDefault(t *testing.T) {
	cfg := Default()
	if cfg.SchemaVersion != SchemaVersion || cfg.Intent != IntentDisabled ||
		cfg.Strategy != StrategyRandom || cfg.SelectionMode != SelectionAuto {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg.ManualServerID != nil || !cfg.DirectOnFail {
		t.Fatalf("unexpected override/failure defaults: %+v", cfg)
	}
	if cfg.Subscription.Autoupdate.Enabled || cfg.Subscription.Autoupdate.IntervalHours != 24 {
		t.Fatalf("unexpected autoupdate defaults: %+v", cfg.Subscription)
	}
	if cfg.UDP.Allowlist == nil || len(cfg.UDP.Allowlist) != 0 || cfg.UI.ShowAdvanced {
		t.Fatalf("unexpected udp/ui defaults: %+v", cfg)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("defaults do not validate: %v", err)
	}
}

func TestParseMinimal(t *testing.T) {
	cfg, err := Parse(strings.NewReader(`{"schema_version":1,"intent":"enabled"}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Intent != IntentEnabled || cfg.Strategy != StrategyRandom || !cfg.DirectOnFail {
		t.Fatalf("defaults not applied: %+v", cfg)
	}
	if cfg.UDP.Allowlist == nil {
		t.Fatal("allowlist must be normalized to an empty array")
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"empty":                 "   ",
		"no schema_version":     `{"intent":"enabled"}`,
		"schema version":        `{"schema_version":2}`,
		"unknown field":         `{"schema_version":1,"nftables":true}`,
		"superseded field":      `{"schema_version":1,"monitor":{}}`,
		"legacy flat allowlist": `{"schema_version":1,"udp_allowlist":[{"from":53,"to":53}]}`,
		"invalid intent":        `{"schema_version":1,"intent":"maybe"}`,
		"invalid strategy":      `{"schema_version":1,"strategy":"fastest"}`,
		"invalid selection":     `{"schema_version":1,"selection_mode":"pinned"}`,
		"override with auto":    `{"schema_version":1,"manual_server_id":"srv_1"}`,
		"manual without id":     `{"schema_version":1,"selection_mode":"manual"}`,
		"port zero":             `{"schema_version":1,"udp":{"allowlist":[{"from":0,"to":53}]}}`,
		"reverse range":         `{"schema_version":1,"udp":{"allowlist":[{"from":53,"to":10}]}}`,
		"interval":              `{"schema_version":1,"subscription":{"autoupdate":{"interval_hours":5}}}`,
		"log level":             `{"schema_version":1,"logs":{"level":"trace"}}`,
		"broken json":           `{"schema_version":`,
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(in))
			if err == nil {
				t.Fatal("expected an error")
			}
			if got := vmerrors.CodeOf(err); got != vmerrors.CodeValidation {
				t.Fatalf("code = %q, expected VM_ERR_VALIDATION (%v)", got, err)
			}
		})
	}
}

// A read/write cycle must not drop a supported field.
func TestMarshalPreservesSupportedFields(t *testing.T) {
	in := `{
	  "schema_version": 1,
	  "intent": "enabled",
	  "strategy": "leastPing",
	  "selection_mode": "manual",
	  "manual_server_id": "srv_abc",
	  "direct_on_failure": false,
	  "subscription": {"autoupdate": {"enabled": true, "interval_hours": 6}},
	  "udp": {"allowlist": [{"from": 443, "to": 443}]},
	  "ui": {"show_advanced": true},
	  "logs": {"level": "warning"}
	}`
	cfg, err := ParseBytes([]byte(in))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	body, err := Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	back, err := ParseBytes(body)
	if err != nil {
		t.Fatalf("re-parse: %v\n%s", err, body)
	}
	if !reflect.DeepEqual(cfg, back) {
		t.Fatalf("round trip changed the document:\nbefore %+v\nafter  %+v", cfg, back)
	}
	for _, want := range []string{`"manual_server_id": "srv_abc"`, `"level": "warning"`, `"interval_hours": 6`} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("field %s missing from %s", want, body)
		}
	}
}

func TestMarshalWritesNullOverride(t *testing.T) {
	body, err := Marshal(Default())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"manual_server_id": null`) {
		t.Fatalf("null override missing: %s", body)
	}
	if !strings.Contains(string(body), `"allowlist": []`) {
		t.Fatalf("empty allowlist missing: %s", body)
	}
}

func TestLoadMissingFile(t *testing.T) {
	cfg, found, err := Load(memReader{}, SettingsFileName)
	if err != nil {
		t.Fatalf("a missing file is not an error: %v", err)
	}
	if found {
		t.Fatal("found must be false")
	}
	if cfg.Intent != IntentDisabled {
		t.Fatalf("defaults expected, got %+v", cfg)
	}
}

func TestLoadInvalidFileIsReported(t *testing.T) {
	r := memReader{SettingsFileName: []byte(`{"schema_version":9}`)}
	cfg, found, err := Load(r, SettingsFileName)
	if err == nil {
		t.Fatal("expected a validation error")
	}
	if !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("expected VM_ERR_VALIDATION, got %v", err)
	}
	if !found {
		t.Fatal("file exists: found must be true")
	}
	if cfg.SchemaVersion != 0 || cfg.Intent != "" {
		t.Fatalf("invalid configuration must not be substituted: %+v", cfg)
	}
}

func TestLoadStorageFailureIsNotMissingFile(t *testing.T) {
	if _, _, err := Load(failReader{}, SettingsFileName); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("expected VM_ERR_STORAGE, got %v", err)
	}
}

func TestLoadRejectsEmptyArguments(t *testing.T) {
	if _, _, err := Load(nil, SettingsFileName); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("expected VM_ERR_INVALID_ARGUMENT for nil storage, got %v", err)
	}
	if _, _, err := Load(memReader{}, "  "); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("expected VM_ERR_INVALID_ARGUMENT for an empty name, got %v", err)
	}
}

func TestLoadThroughStorage(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	body := `{"schema_version":1,"intent":"enabled","strategy":"leastPing","udp":{"allowlist":[{"from":53,"to":53}]}}`
	if err := store.WriteAtomic(SettingsFileName, []byte(body), 0o600); err != nil {
		t.Fatalf("storage write: %v", err)
	}

	cfg, found, err := Load(store, SettingsFileName)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !found || cfg.Intent != IntentEnabled || cfg.Strategy != StrategyLeastPing {
		t.Fatalf("settings read incorrectly: found=%v cfg=%+v", found, cfg)
	}
	if len(cfg.UDP.Allowlist) != 1 || cfg.UDP.Allowlist[0].From != 53 {
		t.Fatalf("allowlist not mapped: %+v", cfg.UDP.Allowlist)
	}
}

func TestEditableRevisionExcludesIntentWhileFullRevisionKeepsIt(t *testing.T) {
	disabled := Default()
	enabled := Default()
	enabled.Intent = IntentEnabled

	a, err := EditableRevision(disabled)
	if err != nil {
		t.Fatal(err)
	}
	b, err := EditableRevision(enabled)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("editable revision changed with intent: %d != %d", a, b)
	}
	changed := enabled
	changed.DirectOnFail = false
	c, err := EditableRevision(changed)
	if err != nil {
		t.Fatal(err)
	}
	if c == a {
		t.Fatal("editable revision did not change with an editable field")
	}

	fullA, err := Revision(disabled)
	if err != nil {
		t.Fatal(err)
	}
	fullB, err := Revision(enabled)
	if err != nil {
		t.Fatal(err)
	}
	if fullA == fullB {
		t.Fatal("general full-document revision must still include intent")
	}
}

func TestParseLegacyMapsFields(t *testing.T) {
	in := `{"schema_version":1,"intent":"enabled","strategy":"roundRobin","direct_on_failure":false,"udp_allowlist":[{"from":443,"to":443}]}`
	cfg, err := ParseLegacy([]byte(in))
	if err != nil {
		t.Fatalf("legacy parse: %v", err)
	}
	if cfg.Intent != IntentEnabled || cfg.Strategy != StrategyRoundRobin || cfg.DirectOnFail {
		t.Fatalf("fields not mapped: %+v", cfg)
	}
	if len(cfg.UDP.Allowlist) != 1 || cfg.UDP.Allowlist[0].To != 443 {
		t.Fatalf("allowlist not mapped: %+v", cfg.UDP.Allowlist)
	}
	if cfg.SelectionMode != SelectionAuto || cfg.Subscription.Autoupdate.IntervalHours != 24 {
		t.Fatalf("canonical defaults not applied: %+v", cfg)
	}
}

// Unknown and superseded legacy fields are ignored, never carried over.
func TestParseLegacyIgnoresUnknownAndSupersededFields(t *testing.T) {
	in := `{"schema_version":1,"intent":"enabled","monitor":{"x":1},"recovery":true,
	  "server_health":{},"last_working_server":"srv_1","proxy_fallback":true,
	  "udp":{"mode":"proxy"},"dns":{"mode":"doh"},"logs":{"rotate_size_mb":5},"unknown":"x"}`
	cfg, err := ParseLegacy([]byte(in))
	if err != nil {
		t.Fatalf("legacy parse: %v", err)
	}
	if cfg.Intent != IntentEnabled {
		t.Fatalf("intent not mapped: %+v", cfg)
	}
	if len(cfg.UDP.Allowlist) != 0 || cfg.Logs != nil {
		t.Fatalf("superseded fields leaked: %+v", cfg)
	}
}

func TestParseLegacyRejectsInvalidDocuments(t *testing.T) {
	cases := map[string]string{
		"empty":      " ",
		"broken":     `{"intent":`,
		"schema 2":   `{"schema_version":2}`,
		"bad intent": `{"intent":"maybe"}`,
		"bad ports":  `{"udp_allowlist":[{"from":0,"to":1}]}`,
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseLegacy([]byte(in)); !vmerrors.Is(err, vmerrors.CodeValidation) {
				t.Fatalf("expected VM_ERR_VALIDATION, got %v", err)
			}
		})
	}
}
