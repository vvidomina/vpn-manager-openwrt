package logging

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestAttachFileWritesFileAndStderr(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "vpnmanager", "vpnmanager.log")
	var stderr bytes.Buffer
	log := New(&stderr, LevelInfo).With("daemon", "vpnmand")
	closer, err := AttachFile(log, path)
	if err != nil {
		t.Fatalf("AttachFile: %v", err)
	}
	log.Info("daemon started", "state", "DISABLED")
	// A second line is appended through the same file descriptor.
	log.Warn("second line")
	if err := closer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	text := string(body)
	if !strings.Contains(text, "daemon started") || !strings.Contains(text, "state=DISABLED") {
		t.Fatalf("file content missing first line: %q", text)
	}
	if !strings.Contains(text, "second line") {
		t.Fatalf("file content missing second line: %q", text)
	}
	if strings.Count(text, "\n") != 2 {
		t.Fatalf("expected 2 file lines, got %q", text)
	}
	if stderr.String() != text {
		t.Fatalf("stderr and file differ:\nstderr=%q\nfile=%q", stderr.String(), text)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("Stat: %v", err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("file mode = %o, want 600", info.Mode().Perm())
		}
		dirInfo, err := os.Stat(filepath.Dir(path))
		if err != nil {
			t.Fatalf("Stat dir: %v", err)
		}
		if dirInfo.Mode().Perm() != 0o755 {
			t.Fatalf("dir mode = %o, want 755", dirInfo.Mode().Perm())
		}
	}
}

func TestAttachFileRejectsSymlinkAndDirectory(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.log")
	if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.log")
	if runtime.GOOS != "windows" {
		if err := os.Symlink(target, link); err != nil {
			t.Fatalf("Symlink: %v", err)
		}
		if _, err := OpenFile(link); err == nil {
			t.Fatal("symlink log file accepted")
		}
	}
	if _, err := OpenFile(dir); err == nil {
		t.Fatal("directory accepted as log file")
	}
}

func TestAttachFileOpenFailureKeepsSystemLogging(t *testing.T) {
	dir := t.TempDir()
	// A regular file where the directory must be makes OpenFile fail.
	blocker := filepath.Join(dir, "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	log := New(&stderr, LevelInfo)
	if _, err := AttachFile(log, filepath.Join(blocker, "vpnmanager.log")); err == nil {
		t.Fatal("expected open failure")
	}
	log.Info("still logged to stderr")
	if !strings.Contains(stderr.String(), "still logged to stderr") {
		t.Fatalf("system logging lost after failure: %q", stderr.String())
	}
}

type failWriter struct {
	fail bool
	buf  bytes.Buffer
}

func (w *failWriter) Write(p []byte) (int, error) {
	if w.fail {
		return 0, errors.New("injected write failure")
	}
	return w.buf.Write(p)
}

func TestFileWriteFailureReportsOnceAndRecovers(t *testing.T) {
	var stderr bytes.Buffer
	file := &failWriter{fail: true}
	log := NewSplit(&stderr, file, LevelInfo)
	log.Info("first")
	log.Info("second")
	text := stderr.String()
	if !strings.Contains(text, "first") || !strings.Contains(text, "second") {
		t.Fatalf("system logging stopped after file failure: %q", text)
	}
	if strings.Count(text, "application log file write failed") != 1 {
		t.Fatalf("expected one diagnostic, got %q", text)
	}
	if !file.fail {
		t.Fatal("test writer did not fail")
	}
	file.fail = false
	log.Info("recovered")
	if !strings.Contains(file.buf.String(), "recovered") {
		t.Fatalf("file did not receive a line after recovery: %q", file.buf.String())
	}
	if !strings.Contains(stderr.String(), "application log file is writable again") {
		t.Fatalf("recovery notice missing: %q", stderr.String())
	}
}

func TestRedactSecretsInLogsAndAPI(t *testing.T) {
	var buf bytes.Buffer
	log := New(&buf, LevelInfo)
	log.Info("subscription https://sub.example.com/sub?token=abc123 failed",
		"uri", "vless://11111111-2222-3333-4444-555555555555@host:443")
	log.Info("auth header", "value", "Bearer secret-token")
	out := buf.String()
	for _, secret := range []string{"abc123", "11111111-2222-3333-4444-555555555555", "secret-token"} {
		if strings.Contains(out, secret) {
			t.Fatalf("secret %q leaked: %q", secret, out)
		}
	}
	if !strings.Contains(out, "token=***") || !strings.Contains(out, "vless://***") || !strings.Contains(out, "Bearer ***") {
		t.Fatalf("redaction marker missing: %q", out)
	}
}

func TestLoggerWithSharesFileSink(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.log")
	var stderr bytes.Buffer
	base := New(&stderr, LevelInfo)
	closer, err := AttachFile(base, path)
	if err != nil {
		t.Fatal(err)
	}
	child := base.With("component", "xray")
	child.Info("child line")
	if err := closer.Close(); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "component=xray") {
		t.Fatalf("derived logger did not share the file sink: %q", body)
	}
}

// copytruncate keeps the same inode: the attached writer continues to write
// after an external copy and truncate, with no restart or re-open.
func TestCopyTruncateKeepsWriterAlive(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "vpnmanager.log")
	var stderr bytes.Buffer
	log := New(&stderr, LevelInfo)
	closer, err := AttachFile(log, path)
	if err != nil {
		t.Fatal(err)
	}
	defer closer.Close()
	log.Info("before rotation")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(before), "before rotation") {
		t.Fatalf("pre-rotation line missing: %q", before)
	}
	// Simulate logrotate copytruncate: copy the active file, then truncate it.
	if err := os.WriteFile(path+".1.gz", before, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, 0); err != nil {
		t.Fatal(err)
	}
	log.Info("after rotation")
	if err := closer.Close(); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(after), "before rotation") {
		t.Fatalf("truncated file still has old content: %q", after)
	}
	if !strings.Contains(string(after), "after rotation") {
		t.Fatalf("writer stopped after copytruncate: %q", after)
	}
	if !strings.Contains(stderr.String(), "after rotation") {
		t.Fatalf("stderr logging stopped after copytruncate: %q", stderr.String())
	}
}

func TestClosedFileKeepsSystemLogging(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "vpnmanager.log")
	var stderr bytes.Buffer
	log := New(&stderr, LevelInfo)
	closer, err := AttachFile(log, path)
	if err != nil {
		t.Fatal(err)
	}
	log.Info("before close")
	if err := closer.Close(); err != nil {
		t.Fatal(err)
	}
	log.Info("after close")
	out := stderr.String()
	if !strings.Contains(out, "after close") {
		t.Fatalf("stderr logging stopped after close: %q", out)
	}
	if !strings.Contains(out, "application log file write failed") {
		t.Fatalf("closed file failure not reported: %q", out)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "after close") {
		t.Fatalf("closed file was written: %q", body)
	}
}

func TestLogTimestampIsUTC(t *testing.T) {
	var buf bytes.Buffer
	now := time.Date(2026, 12, 16, 4, 0, 0, 0, time.UTC)
	log := NewWithClock(&buf, LevelInfo, func() time.Time { return now })
	log.Info("rotation")
	if !strings.HasPrefix(buf.String(), "2026-12-16T04:00:00Z") {
		t.Fatalf("unexpected timestamp format: %q", buf.String())
	}
}
