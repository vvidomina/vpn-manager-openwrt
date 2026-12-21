package audit

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func TestAppendWritesStructuredJSONL(t *testing.T) {
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureRoot(storage.DirMode); err != nil {
		t.Fatal(err)
	}
	w, err := NewWriter(st)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"label", "mode"} {
		if err := w.Append(Entry{Actor: "alice", Source: "luci", Object: "device:aa:bb:cc:dd:ee:01", Field: field, Old: "a", New: "b"}); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := st.Read(FileName)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines = %d", len(lines))
	}
	var first, second Entry
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(lines[1]), &second); err != nil {
		t.Fatal(err)
	}
	if first.Seq != 1 || second.Seq != 2 || first.Actor != "alice" || first.Source != "luci" ||
		first.Result != "ok" || first.Undoable || first.TS == "" {
		t.Fatalf("unexpected entries: %+v %+v", first, second)
	}
}

func TestMalformedAuditIsNotOverwritten(t *testing.T) {
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	bad := []byte("{not json}\n")
	if err := st.WriteAtomic(FileName, bad, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	w, _ := NewWriter(st)
	if err := w.Append(Entry{Actor: "a", Source: "api", Object: "device:x", Field: "label"}); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("malformed audit accepted: %v", err)
	}
	got, _ := st.Read(FileName)
	if string(got) != string(bad) {
		t.Fatalf("malformed audit overwritten: %s", got)
	}
}

type outcomeStore struct {
	inner *storage.Store
	hook  func(name string) (outcome storage.WriteOutcome, err error, handled bool)
}

func (s *outcomeStore) Read(name string) ([]byte, error) { return s.inner.Read(name) }

func (s *outcomeStore) WriteAtomicOutcome(name string, data []byte, perm os.FileMode) (storage.WriteOutcome, error) {
	if s.hook != nil {
		if outcome, err, handled := s.hook(name); handled {
			if outcome.Published() {
				if _, writeErr := s.inner.WriteAtomicOutcome(name, data, perm); writeErr != nil {
					return storage.WriteNotPublished, writeErr
				}
			}
			return outcome, err
		}
	}
	return s.inner.WriteAtomicOutcome(name, data, perm)
}

func TestAppendReportsPublicationOutcome(t *testing.T) {
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	w, _ := NewWriter(st)
	w.store = &outcomeStore{inner: st, hook: func(name string) (storage.WriteOutcome, error, bool) {
		if name != FileName {
			return 0, nil, false
		}
		return storage.WritePublishedUnconfirmed, errors.New("directory fsync failed"), true
	}}
	err := w.Append(Entry{Actor: "alice", Source: "luci", Object: "device:x", Field: "label", Old: "a", New: "b"})
	if !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("published-unconfirmed audit error = %v", err)
	}
	if !storage.IsPublished(err) {
		t.Fatalf("audit error must keep publication outcome: %v", err)
	}
	if !strings.Contains(err.Error(), "published") || strings.Contains(err.Error(), "not written") {
		t.Fatalf("published audit error text is inaccurate: %v", err)
	}
	raw, readErr := st.Read(FileName)
	if readErr != nil || !strings.Contains(string(raw), `"field":"label"`) {
		t.Fatalf("published audit entry is not visible: %q, %v", raw, readErr)
	}

	// A failure before publication keeps the old file and is not reported as
	// published.
	w.store = &outcomeStore{inner: st, hook: func(name string) (storage.WriteOutcome, error, bool) {
		if name != FileName {
			return 0, nil, false
		}
		return storage.WriteNotPublished, errors.New("rename failed"), true
	}}
	before, _ := st.Read(FileName)
	err = w.Append(Entry{Actor: "bob", Source: "luci", Object: "device:x", Field: "mode", Old: "follow", New: "always_direct"})
	if !vmerrors.Is(err, vmerrors.CodeStorage) || storage.IsPublished(err) {
		t.Fatalf("pre-publication audit error = %v", err)
	}
	if !strings.Contains(err.Error(), "not written") {
		t.Fatalf("pre-publication audit error text is inaccurate: %v", err)
	}
	after, _ := st.Read(FileName)
	if string(before) != string(after) {
		t.Fatalf("audit content changed after a pre-publication failure")
	}
}

func TestRotateFailureKeepsAuditFile(t *testing.T) {
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	var b strings.Builder
	for i := 1; i <= MaxEntries; i++ {
		e := Entry{Seq: int64(i), TS: "2026-12-21T00:00:00Z", Actor: "a", Source: "api", Object: "o", Field: "label", Result: "ok"}
		line, _ := json.Marshal(e)
		b.Write(line)
		b.WriteByte('\n')
	}
	original := []byte(b.String())
	if err := st.WriteAtomic(FileName, original, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	w, _ := NewWriter(st)
	w.store = &outcomeStore{inner: st, hook: func(name string) (storage.WriteOutcome, error, bool) {
		if name != RotatedFile {
			return 0, nil, false
		}
		return storage.WriteNotPublished, errors.New("rename failed"), true
	}}
	err := w.Append(Entry{Actor: "b", Source: "api", Object: "o", Field: "mode"})
	if !vmerrors.Is(err, vmerrors.CodeStorage) || storage.IsPublished(err) {
		t.Fatalf("failed rotation error = %v", err)
	}
	got, _ := st.Read(FileName)
	if string(got) != string(original) {
		t.Fatal("failed rotation changed the audit file")
	}
}

func TestRotateAtLimit(t *testing.T) {
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	// Directly seed MaxEntries minimal valid entries to exercise rotation.
	var b strings.Builder
	for i := 1; i <= MaxEntries; i++ {
		e := Entry{Seq: int64(i), TS: "2026-12-21T00:00:00Z", Actor: "a", Source: "api", Object: "o", Field: "label", Result: "ok"}
		line, _ := json.Marshal(e)
		b.Write(line)
		b.WriteByte('\n')
	}
	if err := st.WriteAtomic(FileName, []byte(b.String()), storage.FileMode); err != nil {
		t.Fatal(err)
	}
	w, _ := NewWriter(st)
	if err := w.Append(Entry{Actor: "b", Source: "api", Object: "o", Field: "mode"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Read(RotatedFile); err != nil {
		t.Fatalf("rotated file missing: %v", err)
	}
	raw, _ := st.Read(FileName)
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 1 {
		t.Fatalf("new audit file lines = %d", len(lines))
	}
	if _, err := os.Stat(filepath.Join(st.Root(), FileName)); err != nil {
		t.Fatal(err)
	}
}

func validAuditLine(seq int64) string {
	e := Entry{
		Seq:      seq,
		TS:       "2026-12-21T00:00:00Z",
		Actor:    "alice",
		Source:   "api",
		Object:   "device:x",
		Field:    "label",
		Old:      "a",
		New:      "b",
		Result:   "ok",
		Undoable: false,
	}
	line, _ := json.Marshal(e)
	return string(line) + "\n"
}

func TestCorruptedFirstRecordRejected(t *testing.T) {
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	before := []byte("{not json}\n" + validAuditLine(2))
	if err := st.WriteAtomic(FileName, before, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	w, _ := NewWriter(st)
	if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("corrupted first record accepted: %v", err)
	}
	got, _ := st.Read(FileName)
	if string(got) != string(before) {
		t.Fatalf("active audit changed")
	}
}

func TestCorruptedMiddleRecordRejected(t *testing.T) {
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	before := []byte(validAuditLine(1) + "{not json}\n" + validAuditLine(3))
	if err := st.WriteAtomic(FileName, before, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	w, _ := NewWriter(st)
	if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("corrupted middle record accepted: %v", err)
	}
	got, _ := st.Read(FileName)
	if string(got) != string(before) {
		t.Fatalf("active audit changed")
	}
}

func TestCorruptedFinalRecordRejected(t *testing.T) {
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	before := []byte(validAuditLine(1) + "{not json}\n")
	if err := st.WriteAtomic(FileName, before, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	w, _ := NewWriter(st)
	if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("corrupted final record accepted: %v", err)
	}
	got, _ := st.Read(FileName)
	if string(got) != string(before) {
		t.Fatalf("active audit changed")
	}
}

func TestInvalidJSONRecordRejected(t *testing.T) {
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	before := []byte(validAuditLine(1) + "{not json}\n")
	if err := st.WriteAtomic(FileName, before, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	w, _ := NewWriter(st)
	if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("invalid JSON accepted: %v", err)
	}
}

func TestMissingOrInvalidRequiredFieldsRejected(t *testing.T) {
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	bad := Entry{Seq: 2, TS: "2026-12-21T00:00:00Z", Actor: "", Source: "bogus", Object: "", Field: "", Result: ""}
	line, _ := json.Marshal(bad)
	before := []byte(validAuditLine(1) + string(line) + "\n")
	if err := st.WriteAtomic(FileName, before, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	w, _ := NewWriter(st)
	if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("invalid required fields accepted: %v", err)
	}
	got, _ := st.Read(FileName)
	if string(got) != string(before) {
		t.Fatalf("active audit changed")
	}
}

func TestDuplicateSequenceNumbersRejected(t *testing.T) {
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	before := []byte(validAuditLine(1) + validAuditLine(1))
	if err := st.WriteAtomic(FileName, before, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	w, _ := NewWriter(st)
	if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("duplicate sequence accepted: %v", err)
	}
	got, _ := st.Read(FileName)
	if string(got) != string(before) {
		t.Fatalf("active audit changed")
	}
}

func TestDecreasingSequenceNumbersRejected(t *testing.T) {
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	before := []byte(validAuditLine(2) + validAuditLine(1))
	if err := st.WriteAtomic(FileName, before, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	w, _ := NewWriter(st)
	if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("decreasing sequence accepted: %v", err)
	}
	got, _ := st.Read(FileName)
	if string(got) != string(before) {
		t.Fatalf("active audit changed")
	}
}

func TestValidJournalStrictlyIncreasingAppends(t *testing.T) {
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	before := []byte(validAuditLine(1) + validAuditLine(2))
	if err := st.WriteAtomic(FileName, before, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	w, _ := NewWriter(st)
	if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); err != nil {
		t.Fatal(err)
	}
	raw, _ := st.Read(FileName)
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 3 {
		t.Fatalf("lines = %d", len(lines))
	}
	var third Entry
	if err := json.Unmarshal([]byte(lines[2]), &third); err != nil {
		t.Fatal(err)
	}
	if third.Seq != 3 {
		t.Fatalf("seq = %d", third.Seq)
	}
}

func TestEmptyJournalAppendsFirstRecord(t *testing.T) {
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	w, _ := NewWriter(st)
	if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); err != nil {
		t.Fatal(err)
	}
	raw, _ := st.Read(FileName)
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 1 {
		t.Fatalf("lines = %d", len(lines))
	}
	var first Entry
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatal(err)
	}
	if first.Seq != 1 {
		t.Fatalf("seq = %d", first.Seq)
	}
}

func TestCorruptionAtRotationBoundaryLeavesBothFilesUnchanged(t *testing.T) {
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	rotated := []byte("rotated-original\n")
	if err := st.WriteAtomic(RotatedFile, rotated, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString("{not json}\n")
	for i := 2; i <= MaxEntries; i++ {
		b.WriteString(validAuditLine(int64(i)))
	}
	active := []byte(b.String())
	if err := st.WriteAtomic(FileName, active, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	w, _ := NewWriter(st)
	if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("corrupted rotation-boundary journal accepted: %v", err)
	}
	gotActive, _ := st.Read(FileName)
	if string(gotActive) != string(active) {
		t.Fatal("active audit changed")
	}
	gotRotated, _ := st.Read(RotatedFile)
	if string(gotRotated) != string(rotated) {
		t.Fatal("rotated audit changed")
	}
}

func auditLineMap(seq int64, set func(map[string]any)) string {
	m := map[string]any{
		"seq":      seq,
		"ts":       "2026-12-21T00:00:00Z",
		"actor":    "alice",
		"source":   "api",
		"object":   "device:x",
		"field":    "label",
		"old":      "a",
		"new":      "b",
		"result":   "ok",
		"undoable": false,
	}
	if set != nil {
		set(m)
	}
	line, _ := json.Marshal(m)
	return string(line) + "\n"
}

func TestRequiredAuditJSONFieldsMissing(t *testing.T) {
	for _, field := range []string{"old", "new", "undoable"} {
		t.Run(field, func(t *testing.T) {
			st, _ := storage.New(t.TempDir())
			_ = st.EnsureRoot(storage.DirMode)
			before := []byte(auditLineMap(1, func(m map[string]any) { delete(m, field) }))
			if err := st.WriteAtomic(FileName, before, storage.FileMode); err != nil {
				t.Fatal(err)
			}
			w, _ := NewWriter(st)
			if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); !vmerrors.Is(err, vmerrors.CodeStorage) {
				t.Fatalf("missing %s accepted: %v", field, err)
			}
			got, _ := st.Read(FileName)
			if string(got) != string(before) {
				t.Fatalf("active audit changed")
			}
		})
	}
}

func TestRequiredAuditJSONFieldsNull(t *testing.T) {
	for _, field := range []string{"old", "new", "undoable"} {
		t.Run(field, func(t *testing.T) {
			st, _ := storage.New(t.TempDir())
			_ = st.EnsureRoot(storage.DirMode)
			before := []byte(auditLineMap(1, func(m map[string]any) { m[field] = nil }))
			if err := st.WriteAtomic(FileName, before, storage.FileMode); err != nil {
				t.Fatal(err)
			}
			w, _ := NewWriter(st)
			if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); !vmerrors.Is(err, vmerrors.CodeStorage) {
				t.Fatalf("null %s accepted: %v", field, err)
			}
			got, _ := st.Read(FileName)
			if string(got) != string(before) {
				t.Fatalf("active audit changed")
			}
		})
	}
}

func TestRequiredAuditJSONFieldsWrongType(t *testing.T) {
	cases := []struct {
		field string
		value any
	}{
		{"old", 1},
		{"new", true},
		{"undoable", "false"},
	}
	for _, tc := range cases {
		t.Run(tc.field, func(t *testing.T) {
			st, _ := storage.New(t.TempDir())
			_ = st.EnsureRoot(storage.DirMode)
			before := []byte(auditLineMap(1, func(m map[string]any) { m[tc.field] = tc.value }))
			if err := st.WriteAtomic(FileName, before, storage.FileMode); err != nil {
				t.Fatal(err)
			}
			w, _ := NewWriter(st)
			if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); !vmerrors.Is(err, vmerrors.CodeStorage) {
				t.Fatalf("wrong type for %s accepted: %v", tc.field, err)
			}
			got, _ := st.Read(FileName)
			if string(got) != string(before) {
				t.Fatalf("active audit changed")
			}
		})
	}
}

func TestEmptyAuditStringFieldsAndFalseUndoableValid(t *testing.T) {
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	before := []byte(auditLineMap(1, func(m map[string]any) {
		m["old"] = ""
		m["new"] = ""
		m["undoable"] = false
	}))
	if err := st.WriteAtomic(FileName, before, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	w, _ := NewWriter(st)
	if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); err != nil {
		t.Fatal(err)
	}
	raw, _ := st.Read(FileName)
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines = %d", len(lines))
	}
	var second Entry
	if err := json.Unmarshal([]byte(lines[1]), &second); err != nil {
		t.Fatal(err)
	}
	if second.Seq != 2 {
		t.Fatalf("seq = %d", second.Seq)
	}
}

func TestOptionalTxIDCompatibility(t *testing.T) {
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	if err := st.WriteAtomic(FileName, []byte(auditLineMap(1, nil)), storage.FileMode); err != nil {
		t.Fatal(err)
	}
	w, _ := NewWriter(st)
	if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); err != nil {
		t.Fatal(err)
	}
	// Replace the journal with a valid record that includes tx_id and append again.
	if err := st.WriteAtomic(FileName, []byte(auditLineMap(1, func(m map[string]any) { m["tx_id"] = "tx-1" })), storage.FileMode); err != nil {
		t.Fatal(err)
	}
	w, _ = NewWriter(st)
	if err := w.Append(Entry{Actor: "c", Source: "api", Object: "device:x", Field: "mode"}); err != nil {
		t.Fatal(err)
	}
	raw, _ := st.Read(FileName)
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines = %d", len(lines))
	}
	var first Entry
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatal(err)
	}
	if first.TxID != "tx-1" {
		t.Fatalf("tx_id = %q", first.TxID)
	}
}

func TestRequiredAuditJSONFieldsLeaveRotatedFileUnchanged(t *testing.T) {
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	rotated := []byte("rotated-original\n")
	if err := st.WriteAtomic(RotatedFile, rotated, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	before := []byte(auditLineMap(1, func(m map[string]any) { m["undoable"] = nil }))
	if err := st.WriteAtomic(FileName, before, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	w, _ := NewWriter(st)
	if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("invalid record accepted: %v", err)
	}
	gotActive, _ := st.Read(FileName)
	if string(gotActive) != string(before) {
		t.Fatal("active audit changed")
	}
	gotRotated, _ := st.Read(RotatedFile)
	if string(gotRotated) != string(rotated) {
		t.Fatal("rotated audit changed")
	}
}

func TestDuplicateTopLevelJSONKeyRejected(t *testing.T) {
	cases := []struct {
		name string
		line string
	}{
		{
			name: "invalid value first",
			line: `{"seq":1,"ts":"2026-12-21T00:00:00Z","actor":"alice","source":"api","object":"device:x","field":"label","old":1,"old":"a","new":"b","result":"ok","undoable":false}` + "\n",
		},
		{
			name: "invalid value second",
			line: `{"seq":1,"ts":"2026-12-21T00:00:00Z","actor":"alice","source":"api","object":"device:x","field":"label","old":"a","old":1,"new":"b","result":"ok","undoable":false}` + "\n",
		},
		{
			name: "identical values",
			line: `{"seq":1,"ts":"2026-12-21T00:00:00Z","actor":"alice","source":"api","object":"device:x","field":"label","old":"a","old":"a","new":"b","result":"ok","undoable":false}` + "\n",
		},
		{
			name: "duplicate seq",
			line: `{"seq":1,"seq":2,"ts":"2026-12-21T00:00:00Z","actor":"alice","source":"api","object":"device:x","field":"label","old":"a","new":"b","result":"ok","undoable":false}` + "\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, _ := storage.New(t.TempDir())
			_ = st.EnsureRoot(storage.DirMode)
			before := []byte(tc.line)
			if err := st.WriteAtomic(FileName, before, storage.FileMode); err != nil {
				t.Fatal(err)
			}
			w, _ := NewWriter(st)
			if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); !vmerrors.Is(err, vmerrors.CodeStorage) {
				t.Fatalf("duplicate key accepted: %v", err)
			}
			got, _ := st.Read(FileName)
			if string(got) != string(before) {
				t.Fatalf("active audit changed")
			}
		})
	}
}

func TestDuplicateOptionalTxIDKeyRejected(t *testing.T) {
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	line := `{"seq":1,"ts":"2026-12-21T00:00:00Z","actor":"alice","source":"api","object":"device:x","field":"label","old":"a","new":"b","result":"ok","undoable":false,"tx_id":"a","tx_id":"b"}` + "\n"
	before := []byte(line)
	if err := st.WriteAtomic(FileName, before, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	w, _ := NewWriter(st)
	if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("duplicate tx_id accepted: %v", err)
	}
	got, _ := st.Read(FileName)
	if string(got) != string(before) {
		t.Fatalf("active audit changed")
	}
}

func TestDuplicateKeysLeaveRotatedFileUnchanged(t *testing.T) {
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	rotated := []byte("rotated-original\n")
	if err := st.WriteAtomic(RotatedFile, rotated, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	line := `{"seq":1,"ts":"2026-12-21T00:00:00Z","actor":"alice","source":"api","object":"device:x","field":"label","old":"a","old":"a","new":"b","result":"ok","undoable":false}` + "\n"
	before := []byte(line)
	if err := st.WriteAtomic(FileName, before, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	w, _ := NewWriter(st)
	if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("duplicate key accepted: %v", err)
	}
	gotActive, _ := st.Read(FileName)
	if string(gotActive) != string(before) {
		t.Fatal("active audit changed")
	}
	gotRotated, _ := st.Read(RotatedFile)
	if string(gotRotated) != string(rotated) {
		t.Fatal("rotated audit changed")
	}
}

func TestTxIDNullAndNonStringRejected(t *testing.T) {
	cases := []struct {
		name  string
		value any
	}{
		{"null", nil},
		{"number", 1},
		{"boolean", true},
		{"array", []any{"a"}},
		{"object", map[string]any{"a": "b"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, _ := storage.New(t.TempDir())
			_ = st.EnsureRoot(storage.DirMode)
			before := []byte(auditLineMap(1, func(m map[string]any) { m["tx_id"] = tc.value }))
			if err := st.WriteAtomic(FileName, before, storage.FileMode); err != nil {
				t.Fatal(err)
			}
			w, _ := NewWriter(st)
			if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); !vmerrors.Is(err, vmerrors.CodeStorage) {
				t.Fatalf("invalid tx_id accepted: %v", err)
			}
			got, _ := st.Read(FileName)
			if string(got) != string(before) {
				t.Fatalf("active audit changed")
			}
		})
	}
}

func TestAuditRecordStructureRejected(t *testing.T) {
	cases := []struct {
		name string
		line string
	}{
		{"root array", "[]\n"},
		{"root scalar", "1\n"},
		{"empty object", "{}\n"},
		{"truncated object", `{"seq":1` + "\n"},
		{"malformed json", "{bad}\n"},
		{"two objects", strings.TrimSuffix(validAuditLine(1), "\n") + strings.TrimSuffix(validAuditLine(1), "\n") + "\n"},
		{"trailing garbage", validAuditLine(1) + "x\n"},
		{"nested scalar value", `{"seq":{"a":1},"ts":"2026-12-21T00:00:00Z","actor":"alice","source":"api","object":"device:x","field":"label","old":"a","new":"b","result":"ok","undoable":false}` + "\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, _ := storage.New(t.TempDir())
			_ = st.EnsureRoot(storage.DirMode)
			before := []byte(tc.line)
			if err := st.WriteAtomic(FileName, before, storage.FileMode); err != nil {
				t.Fatal(err)
			}
			w, _ := NewWriter(st)
			if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); !vmerrors.Is(err, vmerrors.CodeStorage) {
				t.Fatalf("invalid structure accepted: %v", err)
			}
			got, _ := st.Read(FileName)
			if string(got) != string(before) {
				t.Fatalf("active audit changed")
			}
		})
	}
}

func TestAuditFieldNameValidationRejected(t *testing.T) {
	cases := []struct {
		name string
		line string
	}{
		{"case variant seq", `{"SEQ":1,"ts":"2026-12-21T00:00:00Z","actor":"alice","source":"api","object":"device:x","field":"label","old":"a","new":"b","result":"ok","undoable":false}` + "\n"},
		{"case variant source", `{"seq":1,"ts":"2026-12-21T00:00:00Z","actor":"alice","SOURCE":"api","object":"device:x","field":"label","old":"a","new":"b","result":"ok","undoable":false}` + "\n"},
		{"case variant tx_id", `{"seq":1,"ts":"2026-12-21T00:00:00Z","actor":"alice","source":"api","object":"device:x","field":"label","old":"a","new":"b","result":"ok","undoable":false,"TX_ID":"x"}` + "\n"},
		{"go field alias", `{"Seq":1,"ts":"2026-12-21T00:00:00Z","actor":"alice","source":"api","object":"device:x","field":"label","old":"a","new":"b","result":"ok","undoable":false}` + "\n"},
		{"unknown field", `{"seq":1,"ts":"2026-12-21T00:00:00Z","actor":"alice","source":"api","object":"device:x","field":"label","old":"a","new":"b","result":"ok","undoable":false,"extra":"x"}` + "\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, _ := storage.New(t.TempDir())
			_ = st.EnsureRoot(storage.DirMode)
			before := []byte(tc.line)
			if err := st.WriteAtomic(FileName, before, storage.FileMode); err != nil {
				t.Fatal(err)
			}
			w, _ := NewWriter(st)
			if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); !vmerrors.Is(err, vmerrors.CodeStorage) {
				t.Fatalf("invalid field name accepted: %v", err)
			}
			got, _ := st.Read(FileName)
			if string(got) != string(before) {
				t.Fatalf("active audit changed")
			}
		})
	}
}

func TestAuditFloatSequenceRejected(t *testing.T) {
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	line := `{"seq":1.0,"ts":"2026-12-21T00:00:00Z","actor":"alice","source":"api","object":"device:x","field":"label","old":"a","new":"b","result":"ok","undoable":false}` + "\n"
	before := []byte(line)
	if err := st.WriteAtomic(FileName, before, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	w, _ := NewWriter(st)
	if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode"}); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("float sequence accepted: %v", err)
	}
	got, _ := st.Read(FileName)
	if string(got) != string(before) {
		t.Fatalf("active audit changed")
	}
}

func TestAuditValidRecordCompatibility(t *testing.T) {
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	line := auditLineMap(1, func(m map[string]any) { m["tx_id"] = "tx-1" })
	if err := st.WriteAtomic(FileName, []byte(line), storage.FileMode); err != nil {
		t.Fatal(err)
	}
	w, _ := NewWriter(st)
	if err := w.Append(Entry{Actor: "b", Source: "api", Object: "device:x", Field: "mode", Old: "", New: "", Result: "ok"}); err != nil {
		t.Fatal(err)
	}
	raw, _ := st.Read(FileName)
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines = %d", len(lines))
	}
	var first, second Entry
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(lines[1]), &second); err != nil {
		t.Fatal(err)
	}
	if first.TxID != "tx-1" || second.Seq != 2 || second.Old != "" || second.New != "" {
		t.Fatalf("unexpected entries: %+v %+v", first, second)
	}
}
