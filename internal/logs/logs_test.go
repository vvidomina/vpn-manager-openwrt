package logs

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func newTestService(t *testing.T) (*Service, string) {
	t.Helper()
	dir := t.TempDir()
	svc, err := New(Options{LogDir: dir, StatusPath: filepath.Join(dir, "logrotate.status")})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return svc, dir
}

func writeLog(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestNewRejectsInvalidLogDir(t *testing.T) {
	if _, err := New(Options{}); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("empty dir: got %v", err)
	}
	if _, err := New(Options{LogDir: "relative/path"}); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("relative dir: got %v", err)
	}
}

func TestListReportsAllFixedSources(t *testing.T) {
	svc, dir := newTestService(t)
	res, err := svc.List(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(res.Files) != 3 {
		t.Fatalf("files = %+v, want 3 fixed sources", res.Files)
	}
	for _, f := range res.Files {
		if f.Available || f.Size != 0 {
			t.Fatalf("missing source reported available: %+v", f)
		}
	}
	writeLog(t, filepath.Join(dir, SourceVPNManager), "app\n")
	writeLog(t, filepath.Join(dir, "xray", SourceAccess), "access\n")
	writeLog(t, filepath.Join(dir, "xray", SourceError), "error\n")
	res, err = svc.List(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	names := []string{SourceVPNManager, SourceAccess, SourceError}
	for i, f := range res.Files {
		if f.Name != names[i] || !f.Available || f.Size == 0 || f.MTime == 0 {
			t.Fatalf("file[%d] = %+v", i, f)
		}
	}
}

func TestTailEachSourceAndLineLimits(t *testing.T) {
	svc, dir := newTestService(t)
	files := map[string]string{
		filepath.Join(dir, SourceVPNManager):     "app-1\napp-2\n",
		filepath.Join(dir, "xray", SourceAccess): "access-1\naccess-2\n",
		filepath.Join(dir, "xray", SourceError):  "error-1\nerror-2\n",
	}
	// Add enough lines to exercise 20/50/100.
	for i := 1; i <= 150; i++ {
		key := filepath.Join(dir, SourceVPNManager)
		files[key] += fmt.Sprintf("app-%d\n", i+2)
	}
	for path, body := range files {
		writeLog(t, path, body)
	}
	cases := []struct {
		source string
		lines  int
		want   int
		last   string
	}{
		{SourceVPNManager, 20, 20, "app-152"},
		{SourceVPNManager, 50, 50, "app-152"},
		{SourceVPNManager, 100, 100, "app-152"},
		{SourceAccess, 20, 2, "access-2"},
		{SourceError, 50, 2, "error-2"},
	}
	for _, tc := range cases {
		res, err := svc.Tail(context.Background(), tc.source, tc.lines)
		if err != nil {
			t.Fatalf("Tail(%s,%d): %v", tc.source, tc.lines, err)
		}
		if len(res.Lines) != tc.want {
			t.Fatalf("Tail(%s,%d) lines = %d, want %d", tc.source, tc.lines, len(res.Lines), tc.want)
		}
		if res.Lines[len(res.Lines)-1] != tc.last {
			t.Fatalf("Tail(%s,%d) last = %q, want %q", tc.source, tc.lines, res.Lines[len(res.Lines)-1], tc.last)
		}
	}
}

func TestTailRejectsInvalidSourceAndLimit(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	for _, source := range []string{"", "other.log", "../vpnmanager.log", "/etc/passwd", "xray/access.log"} {
		if _, err := svc.Tail(ctx, source, 20); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
			t.Fatalf("source %q: got %v, want invalid argument", source, err)
		}
	}
	for _, lines := range []int{0, -1, 10, 21, 99, 101, 1000} {
		if _, err := svc.Tail(ctx, SourceVPNManager, lines); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
			t.Fatalf("lines %d: got %v, want invalid argument", lines, err)
		}
	}
}

func TestTailEmptyMissingPartiallyWrittenAndCRLF(t *testing.T) {
	svc, dir := newTestService(t)
	ctx := context.Background()
	if _, err := svc.Tail(ctx, SourceVPNManager, 20); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("missing: got %v, want not found", err)
	}
	app := filepath.Join(dir, SourceVPNManager)
	writeLog(t, app, "")
	res, err := svc.Tail(ctx, SourceVPNManager, 20)
	if err != nil || res.Lines == nil || len(res.Lines) != 0 {
		t.Fatalf("empty file: lines=%#v err=%v", res.Lines, err)
	}
	writeLog(t, app, "line-1\r\nline-2\r\npartial")
	res, err = svc.Tail(ctx, SourceVPNManager, 20)
	if err != nil {
		t.Fatalf("partial: %v", err)
	}
	if len(res.Lines) != 3 || res.Lines[0] != "line-1" || res.Lines[2] != "partial" {
		t.Fatalf("partial/CRLF result = %#v", res.Lines)
	}
}

func TestTailLargeFileIsBounded(t *testing.T) {
	svc, dir := newTestService(t)
	app := filepath.Join(dir, SourceVPNManager)
	f, err := os.OpenFile(app, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	// More than MaxTailBytes of log data.
	huge := strings.Repeat("A", 1000)
	for i := 0; i < 400; i++ {
		if _, err := fmt.Fprintf(f, "%s-%03d\n", huge, i); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	res, err := svc.Tail(context.Background(), SourceVPNManager, 100)
	if err != nil {
		t.Fatalf("Tail: %v", err)
	}
	if len(res.Lines) > 100 {
		t.Fatalf("returned %d lines, max 100", len(res.Lines))
	}
	if len(res.Lines) == 0 || !strings.HasSuffix(res.Lines[len(res.Lines)-1], "-399") {
		t.Fatalf("last line lost: %d lines, last=%q", len(res.Lines), res.Lines[len(res.Lines)-1])
	}
	total := 0
	for _, line := range res.Lines {
		total += len(line) + 1
	}
	if total > MaxTailBytes {
		t.Fatalf("response bytes = %d, cap %d", total, MaxTailBytes)
	}
	// The first line must be complete, not a slice from the middle of a line.
	if strings.HasPrefix(res.Lines[0], "A") && !strings.HasPrefix(res.Lines[0], huge[:10]) {
		t.Fatalf("first line is malformed: %q", res.Lines[0])
	}
	if !strings.HasPrefix(res.Lines[0], huge) {
		t.Fatalf("partial first line was not dropped: %q", res.Lines[0][:min(40, len(res.Lines[0]))])
	}
}

func TestTailRejectsSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires privileges on Windows")
	}
	ctx := context.Background()
	svc, dir := newTestService(t)
	target := filepath.Join(dir, "outside.log")
	writeLog(t, target, "secret\n")
	link := filepath.Join(dir, SourceVPNManager)
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Tail(ctx, SourceVPNManager, 20); !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("file symlink: got %v, want forbidden", err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	// A symlinked xray directory must not be traversed.
	realXray := filepath.Join(dir, "real-xray")
	writeLog(t, filepath.Join(realXray, SourceAccess), "x\n")
	if err := os.Symlink(realXray, filepath.Join(dir, "xray")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Tail(ctx, SourceAccess, 20); !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("dir symlink: got %v, want forbidden", err)
	}
	// A symlinked log directory itself is rejected.
	linkDir := filepath.Join(t.TempDir(), "logs")
	if err := os.Symlink(dir, linkDir); err != nil {
		t.Fatal(err)
	}
	svcLink, err := New(Options{LogDir: linkDir, StatusPath: filepath.Join(dir, "status")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svcLink.Tail(ctx, SourceVPNManager, 20); !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("log dir symlink: got %v, want forbidden", err)
	}
}

func TestTailPermissionDenied(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("POSIX permission enforcement requires a non-root Unix user")
	}
	svc, dir := newTestService(t)
	path := filepath.Join(dir, SourceVPNManager)
	writeLog(t, path, "hidden\n")
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o600) })
	if _, err := svc.Tail(context.Background(), SourceVPNManager, 20); !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("unreadable file: got %v, want forbidden", err)
	}
}

func TestTailRedactsSecrets(t *testing.T) {
	svc, dir := newTestService(t)
	writeLog(t, filepath.Join(dir, SourceVPNManager),
		"url=https://sub.example.com/sub?token=abc123 vless://11111111-2222-3333-4444-555555555555@host:443 password=hunter2\n")
	res, err := svc.Tail(context.Background(), SourceVPNManager, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Lines) != 1 {
		t.Fatalf("lines = %#v", res.Lines)
	}
	for _, secret := range []string{"abc123", "11111111-2222-3333-4444-555555555555", "hunter2"} {
		if strings.Contains(res.Lines[0], secret) {
			t.Fatalf("secret %q exposed in API response: %q", secret, res.Lines[0])
		}
	}
}

func TestTailConcurrentWritesAndReads(t *testing.T) {
	svc, dir := newTestService(t)
	path := filepath.Join(dir, SourceVPNManager)
	writeLog(t, path, "")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	stop := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			_, _ = fmt.Fprintf(f, "writer line %d\n", i)
		}
	}()
	for i := 0; i < 50; i++ {
		res, err := svc.Tail(context.Background(), SourceVPNManager, 100)
		if err != nil {
			t.Fatalf("concurrent Tail: %v", err)
		}
		if len(res.Lines) > 100 {
			t.Fatalf("too many lines: %d", len(res.Lines))
		}
	}
	close(stop)
	wg.Wait()
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestTailConcurrentReadsDuringTruncate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("concurrent truncate/open semantics differ on Windows")
	}
	svc, dir := newTestService(t)
	path := filepath.Join(dir, SourceVPNManager)
	writeLog(t, path, strings.Repeat("rotation line\n", 500))
	var wg sync.WaitGroup
	stop := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			// copytruncate: copy then truncate the original in place.
			_, _ = os.ReadFile(path)
			if err := os.Truncate(path, 0); err != nil {
				return
			}
			f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
			if err == nil {
				_, _ = f.WriteString("after rotation\n")
				_ = f.Close()
			}
		}
	}()
	for i := 0; i < 100; i++ {
		res, err := svc.Tail(context.Background(), SourceVPNManager, 20)
		if err != nil {
			t.Fatalf("Tail during rotation: %v", err)
		}
		if len(res.Lines) > 20 {
			t.Fatalf("too many lines: %d", len(res.Lines))
		}
	}
	close(stop)
	wg.Wait()
}

func TestRotationReadsOnlyFixedStatusEntries(t *testing.T) {
	svc, dir := newTestService(t)
	ctx := context.Background()
	res, err := svc.Rotation(ctx)
	if err != nil || res.ThresholdMB != ThresholdMB || res.LastRun != "" {
		t.Fatalf("missing status: %+v err=%v", res, err)
	}
	app := filepath.Join(dir, SourceVPNManager)
	access := filepath.Join(dir, "xray", SourceAccess)
	status := fmt.Sprintf("logrotate state -- version 2\n\"%s\" 2026-12-15-4:0:0\n\"%s\" 2026-12-16-4:0:0\n\"/etc/other\" 2027-1-1-0:0:0\n",
		app, access)
	writeLog(t, filepath.Join(dir, "logrotate.status"), status)
	res, err = svc.Rotation(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 12, 16, 4, 0, 0, 0, time.Local).Format(time.RFC3339)
	if res.LastRun != want {
		t.Fatalf("last_run = %q, want %q", res.LastRun, want)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
