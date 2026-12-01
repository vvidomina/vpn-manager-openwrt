package config

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// legacyDocument is the previous on-disk format that lived in
// /etc/vpnmanager/config.json. Only fields that have a documented counterpart
// in the canonical model are mapped; unknown and superseded fields are ignored
// and never carried over (document 13 section 9).
type legacyDocument struct {
	SchemaVersion *int        `json:"schema_version"`
	Intent        *Intent     `json:"intent"`
	Strategy      *Strategy   `json:"strategy"`
	DirectOnFail  *bool       `json:"direct_on_failure"`
	UDPAllowlist  []PortRange `json:"udp_allowlist"`
}

// ParseLegacy converts the legacy config.json document into the canonical
// settings model. Missing fields keep their documented defaults. The result is
// validated by the caller before it is published.
func ParseLegacy(data []byte) (Config, error) {
	raw := bytes.TrimSpace(data)
	if len(raw) == 0 {
		return Config{}, vmerrors.New(vmerrors.CodeValidation, "config.legacy", "empty legacy document")
	}
	var doc legacyDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return Config{}, vmerrors.Wrap(vmerrors.CodeValidation, "config.legacy", err)
	}
	if doc.SchemaVersion != nil && *doc.SchemaVersion != SchemaVersion {
		// Schema downgrade and forward migration are not supported; the
		// original file is left untouched.
		return Config{}, vmerrors.New(vmerrors.CodeValidation, "config.legacy",
			fmt.Sprintf("unsupported legacy schema_version: %d (expected %d)", *doc.SchemaVersion, SchemaVersion))
	}

	cfg := Default()
	if doc.Intent != nil {
		cfg.Intent = *doc.Intent
	}
	if doc.Strategy != nil {
		cfg.Strategy = *doc.Strategy
	}
	if doc.DirectOnFail != nil {
		cfg.DirectOnFail = *doc.DirectOnFail
	}
	if doc.UDPAllowlist != nil {
		cfg.UDP.Allowlist = append([]PortRange{}, doc.UDPAllowlist...)
	}
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
