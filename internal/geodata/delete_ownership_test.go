package geodata

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func setupDeleteDataset(t *testing.T) (*Library, string, string, []byte) {
	t.Helper()
	lib, root := newTestLibrary(t, false)
	if err := lib.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	previous := protoDat("private")
	if _, err := lib.ImportLocal(context.Background(), KindGeoIP, "User delete", "user_del", OriginUser, "geoip.dat", previous); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "geodata", OwnedFileName(KindGeoIP, "user_del"))
	return lib, root, path, previous
}

func TestDeleteRefusesExistingBackupAndPreservesRecoveryData(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, backup string) (verify func(t *testing.T, backup string))
	}{
		{
			name: "existing regular backup file",
			setup: func(t *testing.T, backup string) func(t *testing.T, backup string) {
				if err := os.WriteFile(backup, []byte("foreign backup"), 0o600); err != nil {
					t.Fatal(err)
				}
				return func(t *testing.T, backup string) {
					data, err := os.ReadFile(backup)
					if err != nil || string(data) != "foreign backup" {
						t.Fatalf("existing backup was modified or removed: data=%q err=%v", data, err)
					}
				}
			},
		},
		{
			name: "existing backup directory",
			setup: func(t *testing.T, backup string) func(t *testing.T, backup string) {
				if err := os.Mkdir(backup, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(backup, "owned-by-someone-else"), []byte("keep"), 0o600); err != nil {
					t.Fatal(err)
				}
				return func(t *testing.T, backup string) {
					info, err := os.Lstat(backup)
					if err != nil || !info.IsDir() {
						t.Fatalf("backup directory was removed or changed: info=%v err=%v", info, err)
					}
					data, err := os.ReadFile(filepath.Join(backup, "owned-by-someone-else"))
					if err != nil || string(data) != "keep" {
						t.Fatalf("backup directory contents changed: data=%q err=%v", data, err)
					}
				}
			},
		},
		{
			name: "existing backup symlink",
			setup: func(t *testing.T, backup string) func(t *testing.T, backup string) {
				outside := filepath.Join(t.TempDir(), "outside")
				if err := os.WriteFile(outside, []byte("outside target"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, backup); err != nil {
					t.Fatal(err)
				}
				return func(t *testing.T, backup string) {
					info, err := os.Lstat(backup)
					if err != nil || info.Mode()&os.ModeSymlink == 0 {
						t.Fatalf("backup symlink was removed or replaced: info=%v err=%v", info, err)
					}
					data, err := os.ReadFile(outside)
					if err != nil || string(data) != "outside target" {
						t.Fatalf("symlink target was modified: data=%q err=%v", data, err)
					}
				}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lib, _, path, previous := setupDeleteDataset(t)
			backup := path + ".deleting"
			verify := tc.setup(t, backup)
			err := lib.Delete(ctx, "user_del", nil)
			if !vmerrors.Is(err, vmerrors.CodeConflict) {
				t.Fatalf("Delete with existing backup error = %v, want conflict", err)
			}
			data, readErr := os.ReadFile(path)
			if readErr != nil || !bytes.Equal(data, previous) {
				t.Fatalf("dataset file changed after refused delete: data=%q err=%v", data, readErr)
			}
			verify(t, backup)
			view, getErr := lib.Get(ctx, "user_del")
			if getErr != nil || !view.Available {
				t.Fatalf("dataset registry/data unavailable after refused delete: view=%+v err=%v", view, getErr)
			}
			if _, statErr := os.Lstat(path + ".previous"); !os.IsNotExist(statErr) {
				t.Fatalf("unexpected unrelated backup path: %v", statErr)
			}
		})
	}
}

func TestDeleteRefusesSymlinkOrNonRegularTarget(t *testing.T) {
	ctx := context.Background()
	lib, _, path, _ := setupDeleteDataset(t)
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("outside target"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, path); err != nil {
		t.Fatal(err)
	}
	err := lib.Delete(ctx, "user_del", nil)
	if !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("Delete with symlink target error = %v, want forbidden", err)
	}
	info, statErr := os.Lstat(path)
	if statErr != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink target changed after refused delete: info=%v err=%v", info, statErr)
	}
	data, readErr := os.ReadFile(outside)
	if readErr != nil || string(data) != "outside target" {
		t.Fatalf("outside symlink target changed: data=%q err=%v", data, readErr)
	}
	if _, getErr := lib.Get(ctx, "user_del"); getErr != nil {
		t.Fatalf("registry entry disappeared after refused delete: %v", getErr)
	}
}

func TestDeleteSuccessRemovesOwnedBackup(t *testing.T) {
	ctx := context.Background()
	lib, _, path, _ := setupDeleteDataset(t)
	if err := lib.Delete(ctx, "user_del", nil); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("dataset file remains after delete: %v", err)
	}
	if _, err := os.Lstat(path + ".deleting"); !os.IsNotExist(err) {
		t.Fatalf("deletion backup remains after success: %v", err)
	}
	if _, err := lib.Get(ctx, "user_del"); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("deleted dataset remains in registry: %v", err)
	}
}

func TestDeleteRegistrySaveFailureRestoresDatasetAndPreservesRecovery(t *testing.T) {
	ctx := context.Background()
	lib, root, path, previous := setupDeleteDataset(t)
	lib.saveRegistryHook = func([]Dataset) error {
		return vmerrors.New(vmerrors.CodeStorage, "geodata.save", "injected registry publication failure")
	}
	err := lib.Delete(ctx, "user_del", nil)
	if !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("Delete with failed registry save error = %v, want storage", err)
	}
	data, readErr := os.ReadFile(path)
	if readErr != nil || !bytes.Equal(data, previous) {
		t.Fatalf("dataset file was not restored after registry save failure: data=%q err=%v", data, readErr)
	}
	if _, statErr := os.Lstat(path + ".deleting"); !os.IsNotExist(statErr) {
		t.Fatalf("owned deletion backup remains after rollback: %v", statErr)
	}
	view, getErr := lib.Get(ctx, "user_del")
	if getErr != nil || !view.Available {
		t.Fatalf("dataset unavailable after rollback: view=%+v err=%v", view, getErr)
	}
	if got, err := os.ReadFile(filepath.Join(root, RegistryFile)); err != nil || len(got) == 0 {
		t.Fatalf("registry unreadable after rollback: %v", err)
	}
}
