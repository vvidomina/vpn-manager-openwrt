//go:build !windows

package storage

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func TestEnsureRootAndDirModes(t *testing.T) {
	st := newStore(t)
	info, err := os.Stat(st.Root())
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Fatalf("root mode = %v, expected 0700", info.Mode().Perm())
	}
	if err := st.EnsureDir("last-good", DirMode); err != nil {
		t.Fatal(err)
	}
	info, err = os.Stat(filepath.Join(st.Root(), "last-good"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Fatalf("last-good mode = %v, expected 0700", info.Mode().Perm())
	}
}

// Existing managed directories are brought to the documented mode.
func TestExistingDirectoryModeIsTightened(t *testing.T) {
	root := filepath.Join(t.TempDir(), "vpnmanager")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "last-good"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(root, "last-good"), 0o755); err != nil {
		t.Fatal(err)
	}

	st, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureRoot(DirMode); err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureDir("last-good", DirMode); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{root, filepath.Join(root, "last-good")} {
		info, statErr := os.Stat(dir)
		if statErr != nil {
			t.Fatal(statErr)
		}
		if info.Mode().Perm() != 0o700 {
			t.Fatalf("%s mode = %v, expected 0700", dir, info.Mode().Perm())
		}
	}
}

func TestRootSymlinkRefused(t *testing.T) {
	target := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	st, err := New(link)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureRoot(DirMode); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("expected VM_ERR_INVALID_ARGUMENT for a symlinked root, got %v", err)
	}
}

func TestEntrySymlinkNotFollowed(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "outside.json")
	if err := os.WriteFile(outside, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	st := newStore(t)
	if err := os.Symlink(outside, filepath.Join(st.Root(), "settings.json")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	if err := st.WriteAtomic("settings.json", []byte("new"), 0o600); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("expected VM_ERR_INVALID_ARGUMENT, got %v", err)
	}
	if _, err := st.Read("settings.json"); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("expected VM_ERR_INVALID_ARGUMENT on read, got %v", err)
	}
	got, err := os.ReadFile(outside)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "original" {
		t.Fatalf("symlink target was modified: %q", got)
	}
}

func TestParentSymlinkEscapeRefused(t *testing.T) {
	outsideDir := t.TempDir()
	st := newStore(t)
	if err := os.Symlink(outsideDir, filepath.Join(st.Root(), "backup")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := st.WriteAtomic("backup/archive.json", []byte("x"), 0o600); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("expected VM_ERR_INVALID_ARGUMENT, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(outsideDir, "archive.json")); !os.IsNotExist(err) {
		t.Fatalf("write escaped the store root: %v", err)
	}
}

func TestReadOnlyDirectoryRefused(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses directory permissions")
	}
	st := newStore(t)
	dir := filepath.Join(st.Root(), "last-good")
	if err := st.EnsureDir("last-good", DirMode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	err := st.WriteAtomic("last-good/config.json", []byte("x"), 0o600)
	if !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("expected VM_ERR_FORBIDDEN, got %v", err)
	}
}
