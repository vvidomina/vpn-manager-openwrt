//go:build linux

package xray

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// TestRealXrayTProxyReadiness proves the structured readiness snapshot against
// the pinned Xray binary. It runs only when XRAY_TEST_BINARY names a real Xray
// executable and is intended for an isolated network namespace:
//
//	unshare -rnm env XRAY_TEST_BINARY=/path/to/xray go test -run TestRealXrayTProxyReadiness ./internal/xray
func TestRealXrayTProxyReadiness(t *testing.T) {
	binary := os.Getenv("XRAY_TEST_BINARY")
	if binary == "" {
		t.Skip("XRAY_TEST_BINARY is not set")
	}
	ctx := context.Background()
	dir := t.TempDir()
	m := NewProcessManager(ProcessOptions{
		BinaryPath:  binary,
		ConfigPath:  filepath.Join(dir, "config.json"),
		RuntimeDir:  dir,
		LockPath:    filepath.Join(dir, "xray.lock"),
		PIDPath:     filepath.Join(dir, "xray.pid"),
		StopTimeout: 3 * time.Second,
		KillTimeout: 2 * time.Second,
		StartupWait: 500 * time.Millisecond,
		Output:      io.Discard,
	})
	config := []byte(`{
  "log": {"loglevel": "warning"},
  "inbounds": [{
    "tag": "tproxy-in",
    "listen": "0.0.0.0",
    "port": 18081,
    "protocol": "dokodemo-door",
    "settings": {"network": "tcp,udp", "followRedirect": true},
    "streamSettings": {"sockopt": {"tproxy": "tproxy"}}
  }],
  "outbounds": [{"protocol": "freedom", "tag": "direct"}]
}`)
	if _, err := m.Start(ctx, config); err != nil {
		t.Fatalf("start xray: %v", err)
	}
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		_ = m.Stop(stopCtx)
	})

	var snap ReadinessSnapshot
	deadline := time.Now().Add(8 * time.Second)
	for {
		var err error
		snap, err = m.TProxyReadiness(ctx, TProxyListenPort)
		if err != nil {
			t.Fatalf("readiness: %v", err)
		}
		if snap.State == ReadinessReady {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("xray transparent listener did not become ready: %+v", snap)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if snap.PID <= 0 || snap.StartTime == 0 || snap.ConfigGeneration != 1 || snap.ConfigHash == "" {
		t.Fatalf("snapshot lacks process/config identity: %+v", snap)
	}
	if snap.Address != TProxyListenAddress || snap.Port != TProxyListenPort {
		t.Fatalf("snapshot listener mismatch: %+v", snap)
	}
	for name, s := range map[string]SocketReadiness{"tcp": snap.TCP, "udp": snap.UDP} {
		if !s.Verified || !s.IPTransparent || s.Address != TProxyListenAddress || s.Port != TProxyListenPort || s.Error != "" {
			t.Fatalf("%s socket readiness = %+v", name, s)
		}
	}
	if snap.SnapshotID == "" || snap.ObservedAt.IsZero() || snap.Evidence == "" {
		t.Fatalf("snapshot identity/freshness missing: %+v", snap)
	}

	// Stale process identity: the kernel reports a different start time.
	m.mu.Lock()
	origStart := m.childStart
	m.childStart = origStart + 1
	m.mu.Unlock()
	stale, err := m.TProxyReadiness(ctx, TProxyListenPort)
	if err != nil {
		t.Fatalf("readiness after identity change: %v", err)
	}
	if stale.State != ReadinessNotReady || stale.Reason != "stale_process_identity" {
		t.Fatalf("stale process identity = %+v", stale)
	}
	m.mu.Lock()
	m.childStart = origStart
	cfgPath := m.cfgPath
	m.mu.Unlock()

	// Changed active configuration bytes invalidate configuration identity.
	body, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read active runtime config: %v", err)
	}
	if err := os.WriteFile(cfgPath, append(append([]byte(nil), body...), '\n'), 0o600); err != nil {
		t.Fatalf("mutate runtime config: %v", err)
	}
	changed, err := m.TProxyReadiness(ctx, TProxyListenPort)
	if err != nil {
		t.Fatalf("readiness after config change: %v", err)
	}
	if changed.State != ReadinessUnknown || changed.Reason != "config_identity_mismatch" {
		t.Fatalf("changed config identity = %+v", changed)
	}
	if err := os.WriteFile(cfgPath, body, 0o600); err != nil {
		t.Fatalf("restore runtime config: %v", err)
	}

	// Planned stop invalidates readiness and removes the listener.
	stopCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	if err := m.Stop(stopCtx); err != nil {
		cancel()
		t.Fatalf("stop xray: %v", err)
	}
	cancel()
	stopped, err := m.TProxyReadiness(ctx, TProxyListenPort)
	if err != nil {
		t.Fatalf("readiness after stop: %v", err)
	}
	if stopped.State == ReadinessReady {
		t.Fatalf("readiness stayed ready after planned stop: %+v", stopped)
	}

	// Unexpected process loss invalidates readiness immediately.
	if _, err := m.Start(ctx, config); err != nil {
		t.Fatalf("restart xray: %v", err)
	}
	deadline = time.Now().Add(8 * time.Second)
	for {
		snap, err = m.TProxyReadiness(ctx, TProxyListenPort)
		if err == nil && snap.State == ReadinessReady {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("restarted listener did not become ready: %+v err=%v", snap, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	m.mu.Lock()
	pid := m.pid
	m.mu.Unlock()
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatalf("kill xray: %v", err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for {
		lost, err := m.TProxyReadiness(ctx, TProxyListenPort)
		if err != nil {
			t.Fatalf("readiness after process loss: %v", err)
		}
		if lost.State != ReadinessReady {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("readiness stayed ready after process loss: %+v", lost)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
