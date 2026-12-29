//go:build unix

package subscriptions

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
)

// TestShellCronQuotePreservesExactArguments executes the generated command
// with the POSIX shell that BusyBox crond invokes and verifies that every
// path arrives byte-for-byte, including spaces, quotes, backslashes, shell
// metacharacters, '%' and '#'.
func TestShellCronQuotePreservesExactArguments(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cron dir % # ' \" $x;&()")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "print args")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n' \"$a\"; done\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(dir, "settings % # ' \" \\ $x;&().json")
	lockDir := filepath.Join(dir, "lock % # ' \" \\ $x;&()")
	logDir := filepath.Join(dir, "log % # ' \" \\ $x;&()")
	command, err := cronCommand(script, configPath, lockDir, logDir)
	if err != nil {
		t.Fatalf("cronCommand: %v", err)
	}
	if strings.ContainsAny(command, "%#") {
		t.Fatalf("command contains raw crontab-special characters: %q", command)
	}
	out, err := exec.Command("/bin/sh", "-c", command).CombinedOutput()
	if err != nil {
		t.Fatalf("sh -c %q: %v: %s", command, err, out)
	}
	got := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	want := []string{"-autoupdate", "-config", configPath, "-lock-dir", lockDir, "-log-dir", logDir}
	if len(got) != len(want) {
		t.Fatalf("argv = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("argv[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

// TestCronLineRunsThroughShell proves the full line including redirection and
// the trailing marker keeps the command intact under sh.
func TestCronLineRunsThroughShell(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "args.txt")
	script := filepath.Join(dir, "vpnmand")
	body := "#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n' \"$a\"; done > '" + outPath + "'\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(dir, "settings % # ' \" $x;&().json")
	anchor := time.Date(2027, 1, 16, 2, 7, 0, 0, time.UTC)
	line, err := cronLine(script, configPath, "", "", config.Autoupdate{Enabled: true, IntervalHours: 24}, anchor)
	if err != nil {
		t.Fatal(err)
	}
	command := cronCommandPart(t, line)
	if err := exec.Command("/bin/sh", "-c", command).Run(); err != nil {
		t.Fatalf("sh -c %q: %v", command, err)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); !strings.Contains(got, configPath) {
		t.Fatalf("config path was not preserved: %q, want to contain %q", got, configPath)
	}
}
