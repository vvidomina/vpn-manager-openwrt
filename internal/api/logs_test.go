package api

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/logs"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func newLogsService(t *testing.T) (*Service, string) {
	t.Helper()
	dir := t.TempDir()
	svc := New(nil)
	logSvc, err := logs.New(logs.Options{LogDir: dir, StatusPath: filepath.Join(dir, "logrotate.status")})
	if err != nil {
		t.Fatal(err)
	}
	svc.SetLogs(logSvc)
	return svc, dir
}

func writeLogFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLogsListAndTailMethods(t *testing.T) {
	svc, dir := newLogsService(t)
	ctx := context.Background()
	writeLogFile(t, filepath.Join(dir, logs.SourceVPNManager), "app line\n")
	writeLogFile(t, filepath.Join(dir, "xray", logs.SourceAccess), "access line\n")
	writeLogFile(t, filepath.Join(dir, "xray", logs.SourceError), "error line\n")

	res, err := svc.Invoke(ctx, "vpnmanager.logs", "list", map[string]any{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	files, ok := res["files"].([]any)
	if !ok || len(files) != 3 {
		t.Fatalf("list result = %#v", res)
	}
	for _, raw := range files {
		entry := raw.(map[string]any)
		if entry["available"] != true || entry["size"].(int64) == 0 {
			t.Fatalf("file entry = %#v", entry)
		}
		if _, ok := entry["mtime"]; !ok {
			t.Fatalf("mtime missing: %#v", entry)
		}
	}
	// Missing sources still appear with available=false.
	res, err = svc.Invoke(ctx, "vpnmanager.logs", "list", nil)
	if err != nil || len(res["files"].([]any)) != 3 {
		t.Fatalf("list nil args: %#v err=%v", res, err)
	}

	for _, source := range []string{logs.SourceVPNManager, logs.SourceAccess, logs.SourceError} {
		res, err := svc.Invoke(ctx, "vpnmanager.logs", "tail", map[string]any{"file": source, "lines": int64(20)})
		if err != nil {
			t.Fatalf("tail %s: %v", source, err)
		}
		lines, ok := res["lines"].([]any)
		if !ok || len(lines) != 1 {
			t.Fatalf("tail %s result = %#v", source, res)
		}
	}
	// Default lines is 20 and integer variants are accepted.
	for _, linesArg := range []any{int(50), int32(100), float64(20)} {
		if _, err := svc.Invoke(ctx, "vpnmanager.logs", "tail", map[string]any{"file": logs.SourceVPNManager, "lines": linesArg}); err != nil {
			t.Fatalf("lines %T(%v): %v", linesArg, linesArg, err)
		}
	}
	res, err = svc.Invoke(ctx, "vpnmanager.logs", "tail", map[string]any{"file": logs.SourceVPNManager})
	if err != nil {
		t.Fatalf("default lines: %v", err)
	}
	if len(res["lines"].([]any)) != 1 {
		t.Fatalf("default tail = %#v", res)
	}
}

func TestLogsTailValidationAndErrors(t *testing.T) {
	svc, _ := newLogsService(t)
	ctx := context.Background()
	badArgs := []map[string]any{
		nil,
		{},
		{"file": int64(1)},
		{"file": ""},
		{"file": "other.log"},
		{"file": "../vpnmanager.log"},
		{"file": "/etc/passwd"},
		{"file": logs.SourceVPNManager, "lines": int64(0)},
		{"file": logs.SourceVPNManager, "lines": int64(21)},
		{"file": logs.SourceVPNManager, "lines": int64(101)},
		{"file": logs.SourceVPNManager, "lines": 1.5},
		{"file": logs.SourceVPNManager, "lines": "20"},
		{"file": logs.SourceVPNManager, "lines": true},
	}
	for _, args := range badArgs {
		_, err := svc.Invoke(ctx, "vpnmanager.logs", "tail", args)
		if !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
			t.Fatalf("args %#v: got %v, want invalid argument", args, err)
		}
	}
	_, err := svc.Invoke(ctx, "vpnmanager.logs", "tail", map[string]any{"file": logs.SourceVPNManager, "lines": int64(20)})
	if !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("missing log: got %v, want not found", err)
	}
	_, err = svc.Invoke(ctx, "vpnmanager.logs", "set_rotation", map[string]any{})
	if !vmerrors.Is(err, vmerrors.CodeUnsupported) {
		t.Fatalf("set_rotation: got %v, want unsupported", err)
	}
	// No logs implementation is an unsupported feature, not an empty result.
	bare := New(nil)
	if _, err := bare.Invoke(ctx, "vpnmanager.logs", "list", nil); !vmerrors.Is(err, vmerrors.CodeUnsupported) {
		t.Fatalf("nil logs: got %v, want unsupported", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := svc.Invoke(canceled, "vpnmanager.logs", "tail", map[string]any{"file": logs.SourceVPNManager, "lines": int64(20)}); !vmerrors.Is(err, vmerrors.CodeTimeout) {
		t.Fatalf("canceled context: got %v, want timeout", err)
	}
}

func TestLogsRotationMethod(t *testing.T) {
	svc, dir := newLogsService(t)
	ctx := context.Background()
	writeLogFile(t, filepath.Join(dir, "logrotate.status"),
		fmt.Sprintf("logrotate state -- version 2\n\"%s\" 2026-12-16-4:0:0\n", filepath.Join(dir, logs.SourceVPNManager)))
	res, err := svc.Invoke(ctx, "vpnmanager.logs", "get_rotation", map[string]any{})
	if err != nil {
		t.Fatalf("get_rotation: %v", err)
	}
	if res["threshold_mb"] != int64(1) {
		t.Fatalf("threshold_mb = %#v, want 1", res["threshold_mb"])
	}
	if run, ok := res["last_run"].(string); !ok || !strings.Contains(run, "2026-12-16T04:00:00") {
		t.Fatalf("last_run = %#v", res["last_run"])
	}
}

func TestLogsRotationRouterLocalTimezone(t *testing.T) {
	dir := t.TempDir()
	tzPath := filepath.Join(dir, "TZ")
	if err := os.WriteFile(tzPath, []byte("MSK-3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	logSvc, err := logs.New(logs.Options{
		LogDir:       dir,
		StatusPath:   filepath.Join(dir, "logrotate.status"),
		TimezoneFile: tzPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	svc := New(nil)
	svc.SetLogs(logSvc)
	writeLogFile(t, filepath.Join(dir, "logrotate.status"),
		fmt.Sprintf("logrotate state -- version 2\n\"%s\" 2026-12-16-20:0:0\n", filepath.Join(dir, logs.SourceVPNManager)))
	res, err := svc.Invoke(context.Background(), "vpnmanager.logs", "get_rotation", map[string]any{})
	if err != nil {
		t.Fatalf("get_rotation: %v", err)
	}
	if run, ok := res["last_run"].(string); !ok || run != "2026-12-16T20:00:00+03:00" {
		t.Fatalf("last_run = %#v, want 2026-12-16T20:00:00+03:00", res["last_run"])
	}
}

func TestLogsTailBoundedAndRedacted(t *testing.T) {
	svc, dir := newLogsService(t)
	path := filepath.Join(dir, logs.SourceVPNManager)
	var b strings.Builder
	for i := 0; i < 500; i++ {
		fmt.Fprintf(&b, "line-%03d https://x.test/?token=secret%d\n", i, i)
	}
	writeLogFile(t, path, b.String())
	res, err := svc.Invoke(context.Background(), "vpnmanager.logs", "tail", map[string]any{
		"file": logs.SourceVPNManager, "lines": int64(100),
	})
	if err != nil {
		t.Fatal(err)
	}
	lines := res["lines"].([]any)
	if len(lines) != 100 {
		t.Fatalf("lines = %d, want 100", len(lines))
	}
	if lines[0] != "line-400 https://x.test/?token=***" {
		t.Fatalf("first line = %q", lines[0])
	}
	for _, raw := range lines {
		if strings.Contains(raw.(string), "secret") {
			t.Fatalf("secret exposed: %q", raw)
		}
	}
}
