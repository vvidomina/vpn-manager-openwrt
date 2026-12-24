package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// A failed ubus registration must stop startup before any component (Xray or
// Policy Manager) is started. The closed done channel cancels the attempt
// immediately, so the test does not depend on a timeout or a real ubusd.
func TestTask203UbusRegistrationFailurePreventsActivation(t *testing.T) {
	l := newLayout(t)
	env := testEnvironment(t)
	settings := `{"schema_version":1,"intent":"enabled"}`
	if err := os.WriteFile(l.configPath, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	var buf syncBuffer
	args := []string{
		"-ubus-socket", l.dir + "/missing-ubus.sock",
		"-config", l.configPath,
		"-runtime-dir", l.runtimeDir,
	}
	if code := runWith(args, &buf, closedChannel(), env); code != 1 {
		t.Fatalf("exit code = %d, want 1 after failed ubus registration: %s", code, buf.String())
	}
	log := buf.String()
	if !strings.Contains(log, "ubus registration cancelled; components are not started") {
		t.Fatalf("startup log does not report refused activation: %s", log)
	}
	if strings.Contains(log, "daemon started in foreground") {
		t.Fatalf("daemon reported started despite failed API registration: %s", log)
	}
	body, err := os.ReadFile(l.configPath)
	if err != nil || !bytes.Equal(body, []byte(settings)) {
		t.Fatalf("settings changed or unreadable: %q err=%v", body, err)
	}
}
