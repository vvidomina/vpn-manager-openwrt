package storage

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	st, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureRoot(DirMode); err != nil {
		t.Fatalf("ensure root: %v", err)
	}
	return st
}

// tempFiles lists leftover temporary files in dir.
func tempFiles(t *testing.T, dir string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, ".tmp-*"))
	if err != nil {
		t.Fatal(err)
	}
	return matches
}

func TestWriteAndRead(t *testing.T) {
	st := newStore(t)
	if err := st.WriteAtomic("state/snapshot.json", []byte(`{"ok":true}`), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	got, err := st.Read("state/snapshot.json")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(got) != `{"ok":true}` {
		t.Fatalf("content = %q", got)
	}
	// Windows does not store POSIX modes; the check is Unix-only.
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(st.Root(), "state", "snapshot.json"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("mode = %v, expected 0600", info.Mode().Perm())
		}
	}
	if left := tempFiles(t, filepath.Join(st.Root(), "state")); len(left) != 0 {
		t.Fatalf("temporary files left: %v", left)
	}
}

func TestReadMissing(t *testing.T) {
	st := newStore(t)
	if _, err := st.Read("missing.json"); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("expected VM_ERR_NOT_FOUND, got %v", err)
	}
}

func TestPathTraversal(t *testing.T) {
	st, _ := New(t.TempDir())
	for _, name := range []string{"../secret", "/etc/passwd", "", "  ", "a/../../b", `C:\secret`} {
		if _, err := st.Path(name); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
			t.Fatalf("path %q must be rejected, got %v", name, err)
		}
	}
}

func TestNewEmptyRoot(t *testing.T) {
	if _, err := New(" "); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("expected VM_ERR_INVALID_ARGUMENT, got %v", err)
	}
}

// TestWriteFailurePreservesPreviousFile injects failures at every step of the
// atomic write and checks that the previous file survives and no temporary file
// remains.
func TestWriteFailurePreservesPreviousFile(t *testing.T) {
	const oldBody = `{"old":true}`
	cases := []struct {
		name   string
		inject func(o *fileOps)
		code   vmerrors.Code
	}{
		{"write", func(o *fileOps) {
			o.writeFile = func(*os.File, []byte) (int, error) { return 0, errors.New("write failed") }
		}, vmerrors.CodeStorage},
		{"no space", func(o *fileOps) {
			o.writeFile = func(*os.File, []byte) (int, error) { return 0, testErrNoSpace() }
		}, vmerrors.CodeNoSpace},
		{"chmod", func(o *fileOps) {
			o.chmod = func(string, os.FileMode) error { return errors.New("chmod failed") }
		}, vmerrors.CodeStorage},
		{"fsync", func(o *fileOps) {
			o.syncFile = func(*os.File) error { return errors.New("fsync failed") }
		}, vmerrors.CodeStorage},
		{"close", func(o *fileOps) {
			o.closeFile = func(f *os.File) error {
				_ = f.Close()
				return errors.New("close failed")
			}
		}, vmerrors.CodeStorage},
		{"rename", func(o *fileOps) {
			o.rename = func(string, string) error { return errors.New("rename failed") }
		}, vmerrors.CodeStorage},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := newStore(t)
			if err := st.WriteAtomic("settings.json", []byte(oldBody), 0o600); err != nil {
				t.Fatalf("seed: %v", err)
			}
			tc.inject(st.ops)
			err := st.WriteAtomic("settings.json", []byte(`{"new":true}`), 0o600)
			if err == nil {
				t.Fatal("expected an error")
			}
			if got := vmerrors.CodeOf(err); got != tc.code {
				t.Fatalf("code = %q, expected %q (%v)", got, tc.code, err)
			}
			got, readErr := st.Read("settings.json")
			if readErr != nil {
				t.Fatalf("previous file unreadable: %v", readErr)
			}
			if string(got) != oldBody {
				t.Fatalf("previous content lost: %q", got)
			}
			if left := tempFiles(t, st.Root()); len(left) != 0 {
				t.Fatalf("temporary files left: %v", left)
			}
		})
	}
}

// A failing directory fsync happens after the new content is published. The
// outcome must say so, the new content must be readable, and the error must be
// distinguishable from a failure before publication.
func TestDirectorySyncErrorPublishesNewContent(t *testing.T) {
	st := newStore(t)
	if err := st.WriteAtomic("settings.json", []byte(`{"old":true}`), 0o600); err != nil {
		t.Fatalf("seed: %v", err)
	}
	st.ops.syncDir = func(string) error { return errors.New("directory fsync failed") }

	outcome, err := st.WriteAtomicOutcome("settings.json", []byte(`{"new":true}`), 0o600)
	if outcome != WritePublishedUnconfirmed {
		t.Fatalf("outcome = %d, expected WritePublishedUnconfirmed", outcome)
	}
	if !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("expected VM_ERR_STORAGE, got %v", err)
	}
	got, readErr := st.Read("settings.json")
	if readErr != nil {
		t.Fatalf("read: %v", readErr)
	}
	if string(got) != `{"new":true}` {
		t.Fatalf("the published content is not readable: %q", got)
	}
	if left := tempFiles(t, st.Root()); len(left) != 0 {
		t.Fatalf("temporary files left: %v", left)
	}

	wrapErr := st.WriteAtomic("settings.json", []byte(`{"third":true}`), 0o600)
	if !IsPublished(wrapErr) {
		t.Fatalf("WriteAtomic must report publication: %v", wrapErr)
	}
	if !vmerrors.Is(wrapErr, vmerrors.CodeStorage) {
		t.Fatalf("the wrapped error must keep VM_ERR_STORAGE: %v", wrapErr)
	}
}

// A failure before publication must not be reported as published.
func TestFailureBeforePublicationIsNotPublished(t *testing.T) {
	st := newStore(t)
	st.ops.rename = func(string, string) error { return errors.New("rename failed") }
	outcome, err := st.WriteAtomicOutcome("settings.json", []byte(`{"new":true}`), 0o600)
	if outcome != WriteNotPublished {
		t.Fatalf("outcome = %d, expected WriteNotPublished", outcome)
	}
	if err == nil || IsPublished(err) {
		t.Fatalf("a pre-publication failure must not be reported as published: %v", err)
	}
}

func TestReadOnlyAndPermissionErrorsAreMapped(t *testing.T) {
	st := newStore(t)
	st.ops.writeFile = func(*os.File, []byte) (int, error) { return 0, testErrReadOnly() }
	if err := st.WriteAtomic("a.json", []byte("x"), 0o600); !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("expected VM_ERR_FORBIDDEN for read-only filesystem, got %v", err)
	}
}

func TestWriteAtomicIfAbsent(t *testing.T) {
	st := newStore(t)
	created, err := st.WriteAtomicIfAbsent("settings.json", []byte(`{"first":true}`), 0o600)
	if err != nil || !created {
		t.Fatalf("create: created=%v err=%v", created, err)
	}
	created, err = st.WriteAtomicIfAbsent("settings.json", []byte(`{"second":true}`), 0o600)
	if err != nil {
		t.Fatalf("second create: %v", err)
	}
	if created {
		t.Fatal("second create must not report creation")
	}
	got, err := st.Read("settings.json")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"first":true}` {
		t.Fatalf("existing file overwritten: %q", got)
	}
	if left := tempFiles(t, st.Root()); len(left) != 0 {
		t.Fatalf("temporary files left: %v", left)
	}
}

// Concurrent initializers must produce exactly one file and no corruption.
func TestConcurrentWriteAtomicIfAbsent(t *testing.T) {
	st := newStore(t)
	const workers = 8
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		created int
		errs    []error
	)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := st.WriteAtomicIfAbsent("settings.json", []byte(`{"schema_version":1}`), 0o600)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, err)
			}
			if ok {
				created++
			}
		}()
	}
	wg.Wait()
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if created != 1 {
		t.Fatalf("created = %d, expected exactly 1", created)
	}
	got, err := st.Read("settings.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, []byte(`{"schema_version":1}`)) {
		t.Fatalf("unexpected content: %q", got)
	}
}

func TestEnsureDirAndRootRefuseNonDirectories(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	st, _ := New(root)
	if err := st.EnsureDir("file", DirMode); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("expected VM_ERR_STORAGE for a file, got %v", err)
	}

	fileRoot := filepath.Join(t.TempDir(), "notdir")
	if err := os.WriteFile(fileRoot, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	st, _ = New(fileRoot)
	if err := st.EnsureRoot(DirMode); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("expected VM_ERR_STORAGE for a file root, got %v", err)
	}
}

// A zero permission argument falls back to the secure file mode.
func TestWriteAtomicDefaultMode(t *testing.T) {
	st := newStore(t)
	if err := st.WriteAtomic("settings.json", []byte("{}"), 0); err != nil {
		t.Fatalf("write: %v", err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(st.Root(), "settings.json"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("mode = %v, expected 0600", info.Mode().Perm())
		}
	}
}
