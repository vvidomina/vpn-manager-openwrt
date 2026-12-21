package audit

import (
	"encoding/json"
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
