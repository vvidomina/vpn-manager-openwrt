// Package audit implements the existing settings-audit JSONL file used for
// user-authorized mutations. It is not an event journal, analytics system or
// general history. Writes go through Storage atomically and stay bounded.
package audit

import (
	"bytes"
	"encoding/json"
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

// Writer appends entries to audit.jsonl through Storage.
type Writer struct {
	store *storage.Store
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
	if len(lines) >= MaxEntries {
		if err := w.store.WriteAtomic(RotatedFile, append(bytes.Join(lines, []byte("\n")), '\n'), storage.FileMode); err != nil {
			return vmerrors.New(vmerrors.CodeStorage, "audit.rotate", "audit log cannot be rotated")
		}
		lines = nil
	}
	var lastSeq int64
	if len(lines) > 0 {
		var prev Entry
		if err := json.Unmarshal(lines[len(lines)-1], &prev); err != nil {
			return vmerrors.New(vmerrors.CodeStorage, "audit.parse", "audit log is malformed")
		}
		lastSeq = prev.Seq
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
	if err := w.store.WriteAtomic(FileName, body, storage.FileMode); err != nil {
		return vmerrors.New(vmerrors.CodeStorage, "audit.write", "audit log cannot be written")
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
