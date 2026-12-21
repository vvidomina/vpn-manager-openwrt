// Package audit implements the existing settings-audit JSONL file used for
// user-authorized mutations. It is not an event journal, analytics system or
// general history. Writes go through Storage atomically and stay bounded.
package audit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

const (
	FileName    = "audit.jsonl"
	RotatedFile = "audit.jsonl.1"
	MaxEntries  = 20000
)

// Entry follows the documented settings-audit record structure.
type Entry struct {
	Seq      int64  `json:"seq"`
	TS       string `json:"ts"`
	Actor    string `json:"actor"`
	Source   string `json:"source"`
	Object   string `json:"object"`
	Field    string `json:"field"`
	Old      string `json:"old"`
	New      string `json:"new"`
	Result   string `json:"result"`
	Undoable bool   `json:"undoable"`
	TxID     string `json:"tx_id,omitempty"`
}

// auditStore is the storage surface the writer needs. Production uses
// *storage.Store; tests wrap it to inject publication outcomes.
type auditStore interface {
	Read(name string) ([]byte, error)
	WriteAtomicOutcome(name string, data []byte, perm os.FileMode) (storage.WriteOutcome, error)
}

// Writer appends entries to audit.jsonl through Storage.
type Writer struct {
	store auditStore
	mu    sync.Mutex
	now   func() time.Time
}

// NewWriter creates the settings-audit writer.
func NewWriter(store *storage.Store) (*Writer, error) {
	if store == nil {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "audit.new", "storage is not provided")
	}
	return &Writer{store: store, now: time.Now}, nil
}

// Append adds one record. The file is bounded by MaxEntries; reaching the bound
// rotates the previous content to audit.jsonl.1 once and starts a new file.
// Secrets and dynamic discovery data are never accepted here by callers.
func (w *Writer) Append(entry Entry) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	raw, err := w.store.Read(FileName)
	if err != nil {
		if !vmerrors.Is(err, vmerrors.CodeNotFound) {
			return vmerrors.New(vmerrors.CodeStorage, "audit.read", "audit log cannot be read")
		}
		raw = nil
	}
	lines := splitLines(raw)

	// Validate every existing record before append or rotation. Validation must
	// precede any write, including rotation; an invalid or inconsistent
	// journal is rejected without changing either audit file.
	var lastSeq int64
	hasLastSeq := false
	for _, line := range lines {
		prev, err := parseAuditRecord(line)
		if err != nil {
			return err
		}
		if err := validateEntry(prev); err != nil {
			return err
		}
		if hasLastSeq && prev.Seq <= lastSeq {
			return vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log has inconsistent sequence numbers")
		}
		lastSeq = prev.Seq
		hasLastSeq = true
	}

	if len(lines) >= MaxEntries {
		if err := w.write("audit.rotate", RotatedFile, append(bytes.Join(lines, []byte("\n")), '\n')); err != nil {
			return err
		}
		lines = nil
	}
	entry.Seq = lastSeq + 1
	entry.TS = w.now().UTC().Format(time.RFC3339)
	if entry.Result == "" {
		entry.Result = "ok"
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return vmerrors.New(vmerrors.CodeStorage, "audit.marshal", "audit entry cannot be serialized")
	}
	lines = append(lines, line)
	body := append(bytes.Join(lines, []byte("\n")), '\n')
	return w.write("audit.write", FileName, body)
}

// write publishes one audit file and reports what Storage actually did. A
// directory-sync failure after rename means the new content is already visible:
// it is reported as published with unconfirmed durability, never as unchanged.
// The wrapped error keeps storage.PublishError so callers can detect it.
func (w *Writer) write(op, name string, body []byte) error {
	outcome, err := w.store.WriteAtomicOutcome(name, body, storage.FileMode)
	if err == nil {
		return nil
	}
	if outcome.Published() {
		return vmerrors.Wrap(vmerrors.CodeStorage, op,
			fmt.Errorf("%s: published, directory sync failed: %w", name, &storage.PublishError{Err: err}))
	}
	return vmerrors.Wrap(vmerrors.CodeStorage, op,
		fmt.Errorf("%s: not written: %w", name, err))
}

var validAuditSources = map[string]bool{
	"luci":      true,
	"import":    true,
	"automatic": true,
	"recovery":  true,
	"api":       true,
}

// checkDuplicateTopLevelKeys rejects ambiguous JSON objects that contain the
// same top-level key more than once. Only the top-level audit object is
// checked; nested structures are not part of the audit record contract.
func checkDuplicateTopLevelKeys(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log is malformed")
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log is malformed")
	}
	seen := make(map[string]bool)
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log is malformed")
		}
		key, ok := keyTok.(string)
		if !ok {
			return vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log is malformed")
		}
		if seen[key] {
			return vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log has duplicate JSON key")
		}
		seen[key] = true
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log is malformed")
		}
	}
	endTok, err := dec.Token()
	if err != nil {
		return vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log is malformed")
	}
	endDelim, ok := endTok.(json.Delim)
	if !ok || endDelim != '}' {
		return vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log is malformed")
	}
	var extra json.RawMessage
	if err := dec.Decode(&extra); err == nil {
		return vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log is malformed")
	} else if err != io.EOF {
		return vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log is malformed")
	}
	return nil
}

// parseAuditRecord validates the JSON object structure and types of one audit
// record, then decodes it into Entry. Required fields are mandatory; tx_id is
// optional. Record contents are never included in errors.
func parseAuditRecord(raw []byte) (Entry, error) {
	if err := checkDuplicateTopLevelKeys(raw); err != nil {
		return Entry{}, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return Entry{}, vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log is malformed")
	}

	allowedFields := map[string]bool{
		"seq":      true,
		"ts":       true,
		"actor":    true,
		"source":   true,
		"object":   true,
		"field":    true,
		"old":      true,
		"new":      true,
		"result":   true,
		"undoable": true,
		"tx_id":    true,
	}
	for name := range fields {
		if !allowedFields[name] {
			return Entry{}, vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log has an unknown field")
		}
	}

	required := []string{"seq", "ts", "actor", "source", "object", "field", "old", "new", "result", "undoable"}
	for _, name := range required {
		value, ok := fields[name]
		if !ok {
			return Entry{}, vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log has a missing required field")
		}
		if isJSONNull(value) {
			return Entry{}, vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log has a null required field")
		}
	}

	var seqNumber json.Number
	if err := json.Unmarshal(fields["seq"], &seqNumber); err != nil {
		return Entry{}, vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log has an invalid sequence type")
	}
	if !isJSONInteger(seqNumber.String()) {
		return Entry{}, vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log has an invalid sequence type")
	}
	seq, err := seqNumber.Int64()
	if err != nil {
		return Entry{}, vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log has an invalid sequence type")
	}

	stringFields := []string{"ts", "actor", "source", "object", "field", "old", "new", "result"}
	values := make(map[string]string, len(stringFields))
	for _, name := range stringFields {
		var value string
		if err := json.Unmarshal(fields[name], &value); err != nil {
			return Entry{}, vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log has an invalid string field")
		}
		values[name] = value
	}
	var undoable bool
	if err := json.Unmarshal(fields["undoable"], &undoable); err != nil {
		return Entry{}, vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log has an invalid boolean field")
	}
	var txID string
	hasTxID := false
	if txRaw, ok := fields["tx_id"]; ok {
		if isJSONNull(txRaw) {
			return Entry{}, vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log has a null optional field")
		}
		if err := json.Unmarshal(txRaw, &txID); err != nil {
			return Entry{}, vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log has an invalid optional field")
		}
		hasTxID = true
	}

	entry := Entry{
		Seq:      seq,
		TS:       values["ts"],
		Actor:    values["actor"],
		Source:   values["source"],
		Object:   values["object"],
		Field:    values["field"],
		Old:      values["old"],
		New:      values["new"],
		Result:   values["result"],
		Undoable: undoable,
	}
	if hasTxID {
		entry.TxID = txID
	}
	return entry, nil
}

func isJSONInteger(value string) bool {
	if value == "" {
		return false
	}
	i := 0
	if value[0] == '-' {
		i = 1
		if len(value) == 1 {
			return false
		}
	}
	if value[i] == '0' {
		return i == len(value)-1
	}
	for ; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}

func isJSONNull(raw json.RawMessage) bool {
	return strings.TrimSpace(string(raw)) == "null"
}

// validateEntry checks one decoded audit record against the existing audit
// contract. It returns a storage error and does not include record contents.
func validateEntry(e Entry) error {
	if e.Seq <= 0 {
		return vmerrors.New(vmerrors.CodeStorage, "audit.validate", "audit log has an invalid sequence number")
	}
	if strings.TrimSpace(e.TS) == "" {
		return vmerrors.New(vmerrors.CodeStorage, "audit.validate", "audit log has a missing timestamp")
	}
	if _, err := time.Parse(time.RFC3339, e.TS); err != nil {
		return vmerrors.New(vmerrors.CodeStorage, "audit.validate", "audit log has an invalid timestamp")
	}
	if strings.TrimSpace(e.Actor) == "" {
		return vmerrors.New(vmerrors.CodeStorage, "audit.validate", "audit log has a missing actor")
	}
	if !validAuditSources[e.Source] {
		return vmerrors.New(vmerrors.CodeStorage, "audit.validate", "audit log has an invalid source")
	}
	if strings.TrimSpace(e.Object) == "" {
		return vmerrors.New(vmerrors.CodeStorage, "audit.validate", "audit log has a missing object")
	}
	if strings.TrimSpace(e.Field) == "" {
		return vmerrors.New(vmerrors.CodeStorage, "audit.validate", "audit log has a missing field")
	}
	if strings.TrimSpace(e.Result) == "" {
		return vmerrors.New(vmerrors.CodeStorage, "audit.validate", "audit log has a missing result")
	}
	return nil
}

func splitLines(raw []byte) [][]byte {
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return nil
	}
	parts := strings.Split(text, "\n")
	out := make([][]byte, 0, len(parts))
	for _, p := range parts {
		if strings.TrimSpace(p) == "" {
			continue
		}
		out = append(out, []byte(p))
	}
	return out
}
