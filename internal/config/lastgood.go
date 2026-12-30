package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"strings"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

const (
	// LastGoodDir holds complete last-good snapshots inside the persistent root.
	LastGoodDir = "last-good"
	// SnapshotFilePrefix begins every newly published last-good snapshot file.
	// The legacy unprefixed name remains readable and is never written.
	SnapshotFilePrefix = "ovpnmngr_"
	// LastGoodSchemaVersion is the supported last-good snapshot schema.
	LastGoodSchemaVersion = 1
	// ConfirmedSnapshotMarkerSchemaVersion is the complete confirmed marker
	// schema. Version 1 markers contained only a revision and are not accepted
	// as proof that a complete last-good snapshot exists.
	ConfirmedSnapshotMarkerSchemaVersion = 2
	// MaxLastGoodBytes bounds one complete last-good snapshot document.
	MaxLastGoodBytes = 4 << 20
)

// SnapshotPolicy is the policy identity and semantic input set of one last-good
// snapshot. It contains no credentials.
type SnapshotPolicy struct {
	Generation   uint64      `json:"generation"`
	Mode         string      `json:"mode"`
	AlwaysDirect []string    `json:"always_direct"`
	UDPAllowlist []PortRange `json:"udp_allowlist"`
}

// LastGoodSnapshot is one complete, immutable last-good snapshot. Settings and
// the Xray configuration are embedded so recovery and rollback never depend on
// re-deriving the applied artifact from later mutable profile data.
type LastGoodSnapshot struct {
	SchemaVersion    int             `json:"schema_version"`
	SnapshotID       string          `json:"snapshot_id"`
	CreatedAt        time.Time       `json:"created_at"`
	OperationID      string          `json:"operation_id"`
	EditableRevision int64           `json:"editable_revision"`
	ConfigSHA256     string          `json:"config_sha256"`
	Settings         json.RawMessage `json:"settings"`
	XrayConfigSHA256 string          `json:"xray_config_sha256"`
	// XrayConfig is stored as base64-encoded exact artifact bytes so recovery
	// restores the same bytes whose hash the Xray Manager reports.
	XrayConfig       []byte         `json:"xray_config"`
	Policy           SnapshotPolicy `json:"policy"`
	PreviousSnapshot string         `json:"previous_snapshot_id,omitempty"`
}

// ConfirmedSnapshotMarker binds settings.json to one complete durable snapshot.
// The marker is published only after the snapshot file and settings.json are
// durable, and it is the single commit point of P7.
type ConfirmedSnapshotMarker struct {
	SchemaVersion    int       `json:"schema_version"`
	State            string    `json:"state"`
	Revision         int64     `json:"revision"`
	SnapshotID       string    `json:"snapshot_id"`
	SnapshotSHA256   string    `json:"snapshot_sha256"`
	ConfigSHA256     string    `json:"config_sha256"`
	XrayConfigSHA256 string    `json:"xray_config_sha256"`
	PolicyGeneration uint64    `json:"policy_generation"`
	TransactionID    string    `json:"transaction_id"`
	CommittedAt      time.Time `json:"committed_at"`
}

// ValidSnapshotID reports whether id can be used as a last-good file name.
func ValidSnapshotID(id string) bool {
	if len(id) < 4 || len(id) > 128 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' {
			continue
		}
		return false
	}
	return !strings.Contains(id, "..")
}

// SnapshotFileName is the path of one newly published snapshot inside the
// persistent root.
func SnapshotFileName(id string) string {
	return LastGoodDir + "/" + SnapshotFilePrefix + id + ".json"
}

// LegacySnapshotFileName is the pre-Task-237 snapshot path. It remains readable
// for existing installations and is never used for new writes.
func LegacySnapshotFileName(id string) string { return LastGoodDir + "/" + id + ".json" }

func sha256HexBytes(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// ConfirmedConfigSHA256 hashes the confirmed settings projection with the
// runtime-only Intent normalized out. Enable/Disable changes must not
// invalidate the confirmed marker or last-good snapshot (S-3).
func ConfirmedConfigSHA256(cfg Config) (string, error) {
	cfg.Intent = IntentDisabled
	body, err := Marshal(cfg)
	if err != nil {
		return "", err
	}
	return sha256HexBytes(body), nil
}

// MarshalLastGoodSnapshot builds the canonical snapshot document and returns
// the serialized bytes plus its identity. The returned bytes are what the
// marker hashes; no secrets are logged or exposed by this function.
func MarshalLastGoodSnapshot(id, operationID string, cfg Config, xrayConfig []byte, pol SnapshotPolicy, previousSnapshotID string, now time.Time) ([]byte, LastGoodSnapshot, error) {
	if !ValidSnapshotID(id) {
		return nil, LastGoodSnapshot{}, vmerrors.New(vmerrors.CodeInvalidArgument, "config.lastgood", "invalid snapshot id")
	}
	if strings.TrimSpace(operationID) == "" {
		return nil, LastGoodSnapshot{}, vmerrors.New(vmerrors.CodeInvalidArgument, "config.lastgood", "operation id is required")
	}
	if len(xrayConfig) == 0 || !json.Valid(xrayConfig) {
		return nil, LastGoodSnapshot{}, vmerrors.New(vmerrors.CodeValidation, "config.lastgood", "xray configuration is empty or invalid JSON")
	}
	if pol.Generation == 0 {
		return nil, LastGoodSnapshot{}, vmerrors.New(vmerrors.CodeValidation, "config.lastgood", "policy generation must be non-zero")
	}
	if previousSnapshotID != "" && !ValidSnapshotID(previousSnapshotID) {
		return nil, LastGoodSnapshot{}, vmerrors.New(vmerrors.CodeValidation, "config.lastgood", "invalid previous snapshot id")
	}
	settingsBytes, err := Marshal(cfg)
	if err != nil {
		return nil, LastGoodSnapshot{}, err
	}
	configSHA, err := ConfirmedConfigSHA256(cfg)
	if err != nil {
		return nil, LastGoodSnapshot{}, err
	}
	rev, err := EditableRevision(cfg)
	if err != nil {
		return nil, LastGoodSnapshot{}, err
	}
	pol.AlwaysDirect = canonicalSnapshotStrings(pol.AlwaysDirect)
	pol.UDPAllowlist = canonicalSnapshotUDP(pol.UDPAllowlist)
	snap := LastGoodSnapshot{
		SchemaVersion:    LastGoodSchemaVersion,
		SnapshotID:       id,
		CreatedAt:        now.UTC(),
		OperationID:      operationID,
		EditableRevision: rev,
		ConfigSHA256:     configSHA,
		Settings:         json.RawMessage(bytes.TrimSpace(settingsBytes)),
		XrayConfigSHA256: sha256HexBytes(xrayConfig),
		XrayConfig:       append([]byte(nil), xrayConfig...),
		Policy:           pol,
		PreviousSnapshot: previousSnapshotID,
	}
	body, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return nil, LastGoodSnapshot{}, vmerrors.Wrap(vmerrors.CodeInternal, "config.lastgood", err)
	}
	return append(body, '\n'), snap, nil
}

func canonicalSnapshotStrings(in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, raw := range in {
		v := strings.ToLower(strings.TrimSpace(raw))
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	// Small deterministic insertion sort avoids importing sort in this file.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func canonicalSnapshotUDP(in []PortRange) []PortRange {
	out := make([]PortRange, 0, len(in))
	for _, r := range in {
		if r.From <= 0 || r.To <= 0 || r.From > r.To || r.To > 65535 {
			continue
		}
		dup := false
		for _, have := range out {
			if have == r {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, r)
		}
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && (out[j].From < out[j-1].From || (out[j].From == out[j-1].From && out[j].To < out[j-1].To)); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// ParseLastGoodSnapshot parses and fully validates one snapshot document.
func ParseLastGoodSnapshot(data []byte) (LastGoodSnapshot, error) {
	raw := bytes.TrimSpace(data)
	if len(raw) == 0 {
		return LastGoodSnapshot{}, vmerrors.New(vmerrors.CodeValidation, "config.lastgood", "empty last-good snapshot")
	}
	if len(raw) > MaxLastGoodBytes {
		return LastGoodSnapshot{}, vmerrors.New(vmerrors.CodeValidation, "config.lastgood", "last-good snapshot exceeds size limit")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var snap LastGoodSnapshot
	if err := dec.Decode(&snap); err != nil {
		return LastGoodSnapshot{}, vmerrors.Wrap(vmerrors.CodeValidation, "config.lastgood", err)
	}
	if err := requireJSONEOF(dec); err != nil {
		return LastGoodSnapshot{}, vmerrors.Wrap(vmerrors.CodeValidation, "config.lastgood", err)
	}
	if snap.SchemaVersion != LastGoodSchemaVersion {
		return LastGoodSnapshot{}, vmerrors.New(vmerrors.CodeValidation, "config.lastgood", "unsupported last-good schema_version")
	}
	if !ValidSnapshotID(snap.SnapshotID) || snap.OperationID == "" || snap.CreatedAt.IsZero() {
		return LastGoodSnapshot{}, vmerrors.New(vmerrors.CodeValidation, "config.lastgood", "last-good identity metadata is incomplete")
	}
	if snap.PreviousSnapshot != "" && !ValidSnapshotID(snap.PreviousSnapshot) {
		return LastGoodSnapshot{}, vmerrors.New(vmerrors.CodeValidation, "config.lastgood", "invalid previous snapshot id")
	}
	if len(snap.Settings) == 0 {
		return LastGoodSnapshot{}, vmerrors.New(vmerrors.CodeValidation, "config.lastgood", "last-good settings are missing")
	}
	cfg, err := ParseBytes(snap.Settings)
	if err != nil {
		return LastGoodSnapshot{}, err
	}
	configSHA, err := ConfirmedConfigSHA256(cfg)
	if err != nil {
		return LastGoodSnapshot{}, err
	}
	if configSHA != snap.ConfigSHA256 {
		return LastGoodSnapshot{}, vmerrors.New(vmerrors.CodeValidation, "config.lastgood", "last-good settings hash mismatch")
	}
	rev, err := EditableRevision(cfg)
	if err != nil {
		return LastGoodSnapshot{}, err
	}
	if rev != snap.EditableRevision || snap.EditableRevision < 0 {
		return LastGoodSnapshot{}, vmerrors.New(vmerrors.CodeValidation, "config.lastgood", "last-good editable revision mismatch")
	}
	if len(snap.XrayConfig) == 0 || !json.Valid(snap.XrayConfig) {
		return LastGoodSnapshot{}, vmerrors.New(vmerrors.CodeValidation, "config.lastgood", "last-good xray configuration is missing or invalid")
	}
	if sha256HexBytes(snap.XrayConfig) != snap.XrayConfigSHA256 {
		return LastGoodSnapshot{}, vmerrors.New(vmerrors.CodeValidation, "config.lastgood", "last-good xray configuration hash mismatch")
	}
	if snap.Policy.Generation == 0 || snap.Policy.Mode == "" {
		return LastGoodSnapshot{}, vmerrors.New(vmerrors.CodeValidation, "config.lastgood", "last-good policy identity is incomplete")
	}
	return snap, nil
}

// MarshalConfirmedSnapshotMarker renders the complete confirmed marker.
func MarshalConfirmedSnapshotMarker(snapBytes []byte, snap LastGoodSnapshot, committedAt time.Time, transactionID string) ([]byte, ConfirmedSnapshotMarker, error) {
	if len(snapBytes) == 0 || transactionID == "" || committedAt.IsZero() {
		return nil, ConfirmedSnapshotMarker{}, vmerrors.New(vmerrors.CodeInvalidArgument, "config.confirmed_snapshot", "complete marker metadata is required")
	}
	marker := ConfirmedSnapshotMarker{
		SchemaVersion:    ConfirmedSnapshotMarkerSchemaVersion,
		State:            ConfirmedMarkerStateConfirmed,
		Revision:         snap.EditableRevision,
		SnapshotID:       snap.SnapshotID,
		SnapshotSHA256:   sha256HexBytes(snapBytes),
		ConfigSHA256:     snap.ConfigSHA256,
		XrayConfigSHA256: snap.XrayConfigSHA256,
		PolicyGeneration: snap.Policy.Generation,
		TransactionID:    transactionID,
		CommittedAt:      committedAt.UTC(),
	}
	body, err := json.MarshalIndent(marker, "", "  ")
	if err != nil {
		return nil, ConfirmedSnapshotMarker{}, vmerrors.Wrap(vmerrors.CodeInternal, "config.confirmed_snapshot", err)
	}
	return append(body, '\n'), marker, nil
}

// ParseConfirmedSnapshotMarker parses the complete confirmed marker strictly.
func ParseConfirmedSnapshotMarker(data []byte) (ConfirmedSnapshotMarker, error) {
	raw := bytes.TrimSpace(data)
	if len(raw) == 0 || len(raw) > 8192 {
		return ConfirmedSnapshotMarker{}, vmerrors.New(vmerrors.CodeValidation, "config.confirmed_snapshot", "confirmed marker is empty or too large")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var marker ConfirmedSnapshotMarker
	if err := dec.Decode(&marker); err != nil {
		return ConfirmedSnapshotMarker{}, vmerrors.Wrap(vmerrors.CodeValidation, "config.confirmed_snapshot", err)
	}
	if err := requireJSONEOF(dec); err != nil {
		return ConfirmedSnapshotMarker{}, vmerrors.Wrap(vmerrors.CodeValidation, "config.confirmed_snapshot", err)
	}
	if marker.SchemaVersion != ConfirmedSnapshotMarkerSchemaVersion {
		return ConfirmedSnapshotMarker{}, vmerrors.New(vmerrors.CodeValidation, "config.confirmed_snapshot", "unsupported confirmed marker schema_version")
	}
	if marker.State != ConfirmedMarkerStateConfirmed {
		return ConfirmedSnapshotMarker{}, vmerrors.New(vmerrors.CodeValidation, "config.confirmed_snapshot", "confirmed marker state is not confirmed")
	}
	if marker.Revision < 0 || !ValidSnapshotID(marker.SnapshotID) || marker.TransactionID == "" || marker.CommittedAt.IsZero() {
		return ConfirmedSnapshotMarker{}, vmerrors.New(vmerrors.CodeValidation, "config.confirmed_snapshot", "confirmed marker metadata is incomplete")
	}
	if !isSHA256Hex(marker.SnapshotSHA256) || !isSHA256Hex(marker.ConfigSHA256) || !isSHA256Hex(marker.XrayConfigSHA256) || marker.PolicyGeneration == 0 {
		return ConfirmedSnapshotMarker{}, vmerrors.New(vmerrors.CodeValidation, "config.confirmed_snapshot", "confirmed marker hashes or generation are invalid")
	}
	return marker, nil
}

func isSHA256Hex(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

// ReadConfirmedSnapshot validates a marker and its referenced snapshot against
// the reader (production: internal/storage.Store). It never accepts a marker
// whose snapshot is missing, corrupt or mismatched.
func ReadConfirmedSnapshot(r Reader, markerBytes []byte) (LastGoodSnapshot, ConfirmedSnapshotMarker, []byte, error) {
	if r == nil {
		return LastGoodSnapshot{}, ConfirmedSnapshotMarker{}, nil, vmerrors.New(vmerrors.CodeInvalidArgument, "config.lastgood", "reader is required")
	}
	marker, err := ParseConfirmedSnapshotMarker(markerBytes)
	if err != nil {
		return LastGoodSnapshot{}, ConfirmedSnapshotMarker{}, nil, err
	}
	body, err := r.Read(SnapshotFileName(marker.SnapshotID))
	if err != nil {
		// Only a missing prefixed file may fall back to the legacy name. Any
		// other read error or later validation failure is returned directly.
		if !vmerrors.Is(err, vmerrors.CodeNotFound) {
			return LastGoodSnapshot{}, ConfirmedSnapshotMarker{}, nil, vmerrors.Wrap(vmerrors.CodeValidation, "config.lastgood", err)
		}
		body, err = r.Read(LegacySnapshotFileName(marker.SnapshotID))
		if err != nil {
			return LastGoodSnapshot{}, ConfirmedSnapshotMarker{}, nil, vmerrors.Wrap(vmerrors.CodeValidation, "config.lastgood", err)
		}
	}
	if sha256HexBytes(body) != marker.SnapshotSHA256 {
		return LastGoodSnapshot{}, ConfirmedSnapshotMarker{}, nil, vmerrors.New(vmerrors.CodeValidation, "config.lastgood", "last-good snapshot hash does not match confirmed marker")
	}
	snap, err := ParseLastGoodSnapshot(body)
	if err != nil {
		return LastGoodSnapshot{}, ConfirmedSnapshotMarker{}, nil, err
	}
	if snap.SnapshotID != marker.SnapshotID || snap.EditableRevision != marker.Revision ||
		snap.ConfigSHA256 != marker.ConfigSHA256 || snap.XrayConfigSHA256 != marker.XrayConfigSHA256 ||
		snap.Policy.Generation != marker.PolicyGeneration {
		return LastGoodSnapshot{}, ConfirmedSnapshotMarker{}, nil, vmerrors.New(vmerrors.CodeValidation, "config.lastgood", "last-good snapshot does not match confirmed marker")
	}
	return snap, marker, body, nil
}

var _ = io.EOF
