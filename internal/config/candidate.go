package config

import (
	"bytes"
	"encoding/json"
	"io"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// CandidateFileName is the persistent editable candidate document inside the
// persistent root. Owner: the configuration candidate model (engine/config),
// written only through internal/storage.
const CandidateFileName = "settings.candidate.json"

// ConfirmedMarkerFileName is the durable marker that identifies settings.json
// as a confirmed generation at a specific revision. A missing, corrupt or
// mismatched marker never proves that settings.json was confirmed.
const ConfirmedMarkerFileName = "settings.confirmed.json"

// CandidateLockFileName is the dedicated OS lock file inside the persistent
// root. It is never replaced, so all processes lock the same inode; the kernel
// releases the lock when the holder exits or is killed.
const CandidateLockFileName = "settings.candidate.lock"

// CandidateSchemaVersion and ConfirmedMarkerSchemaVersion are the supported
// envelope schema versions.
const (
	CandidateSchemaVersion       = 1
	ConfirmedMarkerSchemaVersion = 1
)

// CandidateStateConfirmed is the marker state value that confirms a baseline.
const ConfirmedMarkerStateConfirmed = "confirmed"

// MaxCandidateBytes bounds the candidate document size. The canonical settings
// document is limited independently by ParseBytes callers.
const MaxCandidateBytes = 1 << 20

// CandidateDocument is the candidate envelope. The settings document inside
// it uses the canonical settings schema and validation.
type CandidateDocument struct {
	SchemaVersion int             `json:"schema_version"`
	Settings      json.RawMessage `json:"settings"`
}

// ConfirmedMarker is the durable confirmed-baseline marker.
type ConfirmedMarker struct {
	SchemaVersion int    `json:"schema_version"`
	State         string `json:"state"`
	Revision      int64  `json:"revision"`
}

// MarshalCandidate renders the candidate envelope deterministically.
func MarshalCandidate(cfg Config) ([]byte, error) {
	settings, err := Marshal(cfg)
	if err != nil {
		return nil, err
	}
	doc := CandidateDocument{
		SchemaVersion: CandidateSchemaVersion,
		Settings:      json.RawMessage(bytes.TrimSpace(settings)),
	}
	body, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, vmerrors.Wrap(vmerrors.CodeInternal, "config.marshal_candidate", err)
	}
	return append(body, '\n'), nil
}

// ParseCandidate parses and validates the candidate envelope. Unknown fields,
// unsupported schema versions, oversize documents and invalid settings are
// rejected with VM_ERR_VALIDATION.
func ParseCandidate(data []byte) (Config, error) {
	raw := bytes.TrimSpace(data)
	if len(raw) == 0 {
		return Config{}, vmerrors.New(vmerrors.CodeValidation, "config.candidate", "empty candidate document")
	}
	if len(raw) > MaxCandidateBytes {
		return Config{}, vmerrors.New(vmerrors.CodeValidation, "config.candidate",
			"candidate document exceeds the size limit")
	}
	var probe struct {
		SchemaVersion *int            `json:"schema_version"`
		Settings      json.RawMessage `json:"settings"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return Config{}, vmerrors.Wrap(vmerrors.CodeValidation, "config.candidate", err)
	}
	if probe.SchemaVersion == nil {
		return Config{}, vmerrors.New(vmerrors.CodeValidation, "config.candidate",
			"mandatory field schema_version is missing")
	}
	if *probe.SchemaVersion != CandidateSchemaVersion {
		return Config{}, vmerrors.New(vmerrors.CodeValidation, "config.candidate",
			"unsupported candidate schema_version")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var doc CandidateDocument
	if err := dec.Decode(&doc); err != nil {
		return Config{}, vmerrors.Wrap(vmerrors.CodeValidation, "config.candidate", err)
	}
	if err := requireJSONEOF(dec); err != nil {
		return Config{}, vmerrors.Wrap(vmerrors.CodeValidation, "config.candidate", err)
	}
	if len(bytes.TrimSpace(doc.Settings)) == 0 {
		return Config{}, vmerrors.New(vmerrors.CodeValidation, "config.candidate",
			"mandatory field settings is missing")
	}
	return ParseBytes(doc.Settings)
}

// MarshalConfirmedMarker renders the confirmed-baseline marker
// deterministically.
func MarshalConfirmedMarker(revision int64) ([]byte, error) {
	if revision < 0 {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "config.marshal_confirmed",
			"revision must be non-negative")
	}
	body, err := json.MarshalIndent(ConfirmedMarker{
		SchemaVersion: ConfirmedMarkerSchemaVersion,
		State:         ConfirmedMarkerStateConfirmed,
		Revision:      revision,
	}, "", "  ")
	if err != nil {
		return nil, vmerrors.Wrap(vmerrors.CodeInternal, "config.marshal_confirmed", err)
	}
	return append(body, '\n'), nil
}

// ParseConfirmedMarker parses the confirmed-baseline marker strictly. A
// corrupt, unsupported or non-confirmed marker is rejected; callers must not
// treat such a marker as a confirmed baseline.
func ParseConfirmedMarker(data []byte) (int64, error) {
	raw := bytes.TrimSpace(data)
	if len(raw) == 0 {
		return 0, vmerrors.New(vmerrors.CodeValidation, "config.confirmed_marker", "empty confirmed marker")
	}
	if len(raw) > 4096 {
		return 0, vmerrors.New(vmerrors.CodeValidation, "config.confirmed_marker",
			"confirmed marker exceeds the size limit")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var doc struct {
		SchemaVersion *int    `json:"schema_version"`
		State         *string `json:"state"`
		Revision      *int64  `json:"revision"`
	}
	if err := dec.Decode(&doc); err != nil {
		return 0, vmerrors.Wrap(vmerrors.CodeValidation, "config.confirmed_marker", err)
	}
	if err := requireJSONEOF(dec); err != nil {
		return 0, vmerrors.Wrap(vmerrors.CodeValidation, "config.confirmed_marker", err)
	}
	if doc.SchemaVersion == nil || doc.State == nil || doc.Revision == nil {
		return 0, vmerrors.New(vmerrors.CodeValidation, "config.confirmed_marker",
			"confirmed marker is missing a mandatory field")
	}
	if *doc.SchemaVersion != ConfirmedMarkerSchemaVersion {
		return 0, vmerrors.New(vmerrors.CodeValidation, "config.confirmed_marker",
			"unsupported confirmed marker schema_version")
	}
	if *doc.State != ConfirmedMarkerStateConfirmed {
		return 0, vmerrors.New(vmerrors.CodeValidation, "config.confirmed_marker",
			"confirmed marker state is not confirmed")
	}
	if *doc.Revision < 0 {
		return 0, vmerrors.New(vmerrors.CodeValidation, "config.confirmed_marker",
			"confirmed marker revision must be non-negative")
	}
	return *doc.Revision, nil
}

// requireJSONEOF rejects a second JSON value and any non-whitespace bytes after
// the first decoded value.
func requireJSONEOF(dec *json.Decoder) error {
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return vmerrors.New(vmerrors.CodeValidation, "config.json", "unexpected trailing JSON value")
		}
		return vmerrors.Wrap(vmerrors.CodeValidation, "config.json", err)
	}
	return nil
}
