package subscriptions

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
)

// TestCronLinePropagatesConfiguredPathsAndEscapes proves that the scheduled
// command carries the exact configured settings path plus the lock/log
// directory overrides, and that no raw '%' or '#' from the path reaches the
// crontab line (BusyBox crond 1.37.0 ends the command at '#'; other crons
// expand '%').
func TestCronLinePropagatesConfiguredPathsAndEscapes(t *testing.T) {
	anchor := time.Date(2027, 1, 16, 2, 7, 0, 0, time.UTC)
	policy := config.Autoupdate{Enabled: true, IntervalHours: 6}
	binary := "/usr/bin/vpnmand"
	configPath := "/etc/vpnmanager/custom root % # ' \" \\ $x;&().json"
	lockDir := "/var/run/vpn manager % # ' \" \\ $x;&()"
	logDir := "/var/log/vpn manager % # ' \" \\ $x;&()"
	line, err := cronLine(binary, configPath, lockDir, logDir, policy, anchor)
	if err != nil {
		t.Fatalf("cronLine: %v", err)
	}
	if !strings.HasPrefix(line, "7 2,8,14,20 * * * ") {
		t.Fatalf("schedule changed: %q", line)
	}
	if strings.Count(line, cronMarker) != 1 || !strings.HasSuffix(line, cronMarker) {
		t.Fatalf("managed marker missing: %q", line)
	}
	command := cronCommandPart(t, line)
	if strings.ContainsAny(command, "%#") {
		t.Fatalf("command contains raw crontab-special characters: %q", command)
	}
	for _, want := range []string{"-autoupdate", "-config", "-lock-dir", "-log-dir"} {
		if !strings.Contains(command, want) {
			t.Fatalf("command does not contain %q: %q", want, command)
		}
	}
	// The custom path must not be replaced by the package default.
	if strings.Contains(command, "/etc/vpnmanager/settings.json") {
		t.Fatalf("command fell back to the default settings path: %q", command)
	}
}

func TestCronLineRejectsLineBreak(t *testing.T) {
	anchor := time.Date(2027, 1, 16, 2, 7, 0, 0, time.UTC)
	policy := config.Autoupdate{Enabled: true, IntervalHours: 6}
	if _, err := cronLine("/usr/bin/vpnmand", "/etc/vpnmanager/bad\nname.json", "", "", policy, anchor); err == nil {
		t.Fatal("a line break in the config path must be rejected")
	}
	if _, err := shellCronQuote("bad\rname"); err == nil {
		t.Fatal("a carriage return must be rejected")
	}
}

func TestNewRejectsRelativeConfigPath(t *testing.T) {
	store, err := storage.New(filepath.Join(t.TempDir(), "root"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(Options{Store: store, ConfigPath: "relative/settings.json"}); err == nil {
		t.Fatal("relative config path must be rejected")
	}
}

// cronCommandPart returns the command field of the five-field crontab line
// without the output redirection and the trailing marker comment.
func cronCommandPart(t *testing.T, line string) string {
	t.Helper()
	parts := strings.SplitN(line, " ", 6)
	if len(parts) != 6 {
		t.Fatalf("managed line has no command: %q", line)
	}
	command := parts[5]
	if i := strings.Index(command, " >/dev/null 2>&1 "); i >= 0 {
		command = command[:i]
	}
	return command
}
