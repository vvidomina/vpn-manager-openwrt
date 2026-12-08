package testmanifest

import (
	"strings"
	"testing"
)

const valid = `{
  "manifest_version": 1,
  "build_id": "20261130T193000Z-abcdef0",
  "build_sha256": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "version": "0.2.0",
  "installed_at": "2026-11-30T19:30:00Z",
  "status": "installed",
  "created_dirs": ["/usr/share/vpnmanager/defaults"],
  "files": [{
    "path": "/usr/sbin/vpnmand",
    "mode": "0755",
    "uid": 0,
    "gid": 0,
    "sha256": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
    "source": "usr/sbin/vpnmand",
    "state": "installed"
  }]
}`

func TestValid(t *testing.T) {
	m, err := Parse([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if m.BuildID == "" || len(m.Files) != 1 {
		t.Fatalf("неполный разбор: %+v", m)
	}
}

func TestRejectDuplicateKeys(t *testing.T) {
	bad := strings.Replace(valid, `"status": "installed"`, `"status": "installed", "status": "removing"`, 1)
	if _, err := Parse([]byte(bad)); err == nil || !strings.Contains(err.Error(), "дублирующийся") {
		t.Fatalf("ожидалась ошибка дубликата, получено %v", err)
	}
}

func TestRejectUnknownAndBadPaths(t *testing.T) {
	cases := []string{
		strings.Replace(valid, `"status": "installed"`, `"status": "installed", "extra": true`, 1),
		strings.Replace(valid, `"/usr/sbin/vpnmand"`, `"/usr/../etc/passwd"`, 1),
		strings.Replace(valid, `"source": "usr/sbin/vpnmand"`, `"source": "/etc/passwd"`, 1),
		strings.Replace(valid, `"uid": 0`, `"uid": 1000`, 1),
		strings.Replace(valid, `"mode": "0755"`, `"mode": "755"`, 1),
		strings.Replace(valid, `"state": "installed"`, `"state": "unknown"`, 1),
		strings.Replace(valid, `"manifest_version": 1`, `"manifest_version": 2`, 1),
	}
	for i, in := range cases {
		if _, err := Parse([]byte(in)); err == nil {
			t.Fatalf("случай %d: ожидалась ошибка", i)
		}
	}
}

func TestRejectDuplicatePaths(t *testing.T) {
	bad := strings.Replace(valid, `"state": "installed"`, `"state": "installed"}, {"path": "/usr/sbin/vpnmand", "mode": "0755", "uid": 0, "gid": 0, "sha256": "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc", "source": "usr/sbin/vpnmand", "state": "installed"`, 1)
	if _, err := Parse([]byte(bad)); err == nil {
		t.Fatal("ожидалась ошибка повторяющегося пути")
	}
}
