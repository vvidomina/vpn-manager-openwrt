//go:build linux

package engine

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/subscriptions"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

// The end-to-end test uses the real Storage, the real Profile Manager, the real
// Subscription Manager (server registry), the real Engine, the real
// ProcessManager and the real Observatory with the pinned Xray binary. Only the
// loopback VLESS server and the SOCKS inbound of the transfer step are test
// infrastructure. Set VPNMANAGER_E2E_XRAY to the pinned binary to run it.
const e2eUUID = "4656790c-24ca-4b48-bd3f-371630deae51"

func e2eBinary(t *testing.T) string {
	t.Helper()
	path := os.Getenv("VPNMANAGER_E2E_XRAY")
	if path == "" {
		t.Skip("VPNMANAGER_E2E_XRAY is not set")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("pinned Xray binary: %v", err)
	}
	return path
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("free port: %v", err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func waitPort(t *testing.T, port int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 200*time.Millisecond)
		if err == nil {
			c.Close()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("port %d did not open", port)
}

// startLoopbackServer starts a real Xray VLESS server on 127.0.0.1.
func startLoopbackServer(t *testing.T, binary string, dir string) (int, *exec.Cmd) {
	t.Helper()
	port := freePort(t)
	doc := map[string]any{
		"inbounds": []any{map[string]any{
			"listen": "127.0.0.1", "port": port, "protocol": "vless",
			"settings": map[string]any{
				"decryption": "none",
				"clients":    []any{map[string]any{"id": e2eUUID}},
			},
		}},
		// Test infrastructure: the pinned core blocks loopback destinations in
		// freedom by default, so the loopback payload needs an explicit rule.
		"outbounds": []any{map[string]any{
			"protocol": "freedom",
			"settings": map[string]any{
				"finalRules": []any{map[string]any{
					"action": "allow", "network": "tcp,udp", "ip": []string{"127.0.0.0/8"},
				}},
			},
		}},
	}
	body, _ := json.Marshal(doc)
	path := filepath.Join(dir, "server.json")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatalf("write server config: %v", err)
	}
	logFile, err := os.Create(filepath.Join(dir, "server.log"))
	if err != nil {
		t.Fatalf("server log: %v", err)
	}
	cmd := exec.Command(binary, "run", "-config", path)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		t.Fatalf("start loopback server: %v", err)
	}
	waitPort(t, port)
	return port, cmd
}

func copyBinary(t *testing.T, src, dst string) string {
	t.Helper()
	body, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read binary: %v", err)
	}
	if err := os.WriteFile(dst, body, 0o755); err != nil {
		t.Fatalf("copy binary: %v", err)
	}
	return dst
}

// seedServers publishes servers.json through the same Storage the product uses.
func seedServers(t *testing.T, store *storage.Store, port int) {
	t.Helper()
	doc := map[string]any{
		"schema_version": 1,
		"servers": []any{map[string]any{
			"id": "srv_e2e", "subscription_id": "sub_e2e", "protocol": "vless",
			"host": "127.0.0.1", "port": port, "transport": "tcp", "security": "none",
			"name": "loopback", "order": 1, "enabled": true, "restricted": false,
			"uuid": e2eUUID,
		}},
	}
	body, _ := json.MarshalIndent(doc, "", "  ")
	if _, err := store.WriteAtomicOutcome(subscriptions.ServersFile, append(body, '\n'), storage.FileMode); err != nil {
		t.Fatalf("seed servers.json: %v", err)
	}
}

// socksGet performs a SOCKS5 CONNECT and one HTTP GET without external modules.
func socksGet(proxyPort int, host string, port int, path string) ([]byte, error) {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", proxyPort), 5*time.Second)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	if _, err := conn.Write([]byte{5, 1, 0}); err != nil {
		return nil, err
	}
	reply := make([]byte, 2)
	if _, err := io.ReadFull(conn, reply); err != nil {
		return nil, err
	}
	if reply[0] != 5 || reply[1] != 0 {
		return nil, fmt.Errorf("socks greeting refused: %v", reply)
	}
	ip := net.ParseIP(host).To4()
	if ip == nil {
		return nil, fmt.Errorf("test host must be IPv4")
	}
	req := []byte{5, 1, 0, 1, ip[0], ip[1], ip[2], ip[3], 0, 0}
	binary.BigEndian.PutUint16(req[8:], uint16(port))
	if _, err := conn.Write(req); err != nil {
		return nil, err
	}
	head := make([]byte, 4)
	if _, err := io.ReadFull(conn, head); err != nil {
		return nil, err
	}
	if head[1] != 0 {
		return nil, fmt.Errorf("socks connect failed: code %d", head[1])
	}
	switch head[3] {
	case 1:
		_, err = io.ReadFull(conn, make([]byte, 4+2))
	case 4:
		_, err = io.ReadFull(conn, make([]byte, 16+2))
	default:
		return nil, fmt.Errorf("unexpected address type %d", head[3])
	}
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(conn, "GET %s HTTP/1.0\r\nHost: %s\r\n\r\n", path, host)
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("payload status %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

// injectSOCKSMakes a copy of the published configuration with a test-only
// loopback SOCKS inbound. The production configuration has no inbound; this
// transformation exists only in the test harness.
func injectSOCKS(t *testing.T, published []byte, socksPort int) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(published, &doc); err != nil {
		t.Fatalf("decode published config: %v", err)
	}
	doc["inbounds"] = []any{map[string]any{
		"tag": "test-socks", "listen": "127.0.0.1", "port": socksPort,
		"protocol": "socks", "settings": map[string]any{"udp": false},
	}}
	body, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatalf("encode test config: %v", err)
	}
	return append(body, '\n')
}

func TestEndToEndEnableWithRealComponents(t *testing.T) {
	binary := e2eBinary(t)
	root := t.TempDir()
	work := t.TempDir()

	store, err := storage.New(root)
	if err != nil {
		t.Fatalf("storage.New: %v", err)
	}
	if err := store.EnsureRoot(storage.DirMode); err != nil {
		t.Fatalf("EnsureRoot: %v", err)
	}

	// The loopback server must not be the managed binary path: the accepted
	// singleton rule refuses to start next to an Xray process it does not own.
	serverBinary := copyBinary(t, binary, filepath.Join(work, "xray-e2e-server"))
	serverPort, serverCmd := startLoopbackServer(t, serverBinary, work)
	defer func() {
		_ = serverCmd.Process.Kill()
		_ = serverCmd.Wait()
	}()

	payload := bytes.Repeat([]byte("phase4-e2e-payload-"), 4096)
	payloadSHA := sha256.Sum256(payload)
	httpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer httpSrv.Close()
	httpPort := httpSrv.Listener.Addr().(*net.TCPAddr).Port

	seedServers(t, store, serverPort)

	cfg := config.Default()
	cfg.Intent = config.IntentDisabled
	settingsBody, err := config.Marshal(cfg)
	if err != nil {
		t.Fatalf("Marshal settings: %v", err)
	}
	if _, err := store.WriteAtomicOutcome(config.SettingsFileName, settingsBody, storage.FileMode); err != nil {
		t.Fatalf("write settings: %v", err)
	}

	profileMgr, err := profiles.New(profiles.Options{Store: store})
	if err != nil {
		t.Fatalf("profiles.New: %v", err)
	}
	if err := profileMgr.Start(context.Background()); err != nil {
		t.Fatalf("profiles.Start: %v", err)
	}

	serverMgr, err := subscriptions.New(subscriptions.Options{
		Store: store, CrontabPath: filepath.Join(work, "crontab"),
		BinaryPath: "/bin/true", LockPath: filepath.Join(work, "sub.lock"),
	})
	if err != nil {
		t.Fatalf("subscriptions.New: %v", err)
	}

	apiPort := freePort(t)
	apiListen := fmt.Sprintf("127.0.0.1:%d", apiPort)
	clientLog := filepath.Join(work, "client.log")
	clientOut, err := os.Create(clientLog)
	if err != nil {
		t.Fatalf("client log: %v", err)
	}
	proc := xray.NewProcessManager(xray.ProcessOptions{
		BinaryPath:  binary,
		ConfigPath:  filepath.Join(root, "xray", "config.json"),
		RuntimeDir:  work,
		LockPath:    filepath.Join(work, "xray.lock"),
		PIDPath:     filepath.Join(work, "xray.pid"),
		StartupWait: time.Second,
		Output:      clientOut,
	})
	eng, err := New(Options{
		Store:         store,
		Profiles:      profileMgr,
		Servers:       serverMgr,
		Process:       proc,
		Observatory:   xray.NewObservatory(apiListen),
		APIListen:     apiListen,
		ProbeURL:      fmt.Sprintf("http://127.0.0.1:%d/health", httpPort),
		ProbeInterval: "300s",
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}

	ctx := context.Background()
	status, err := eng.Enable(ctx, "", "")
	if err != nil {
		t.Fatalf("Enable: %v", err)
	}
	if !status.Running || status.PID <= 0 {
		t.Fatalf("process did not start: %+v", status)
	}
	defer func() { _ = eng.Disable(ctx) }()

	// 1-7: real storage, registry, profile resolution, compiler, invariants,
	// exact xray -test and publication.
	published, err := store.Read(ConfigFile)
	if err != nil {
		t.Fatalf("published configuration: %v", err)
	}
	var doc struct {
		Outbounds []struct {
			Tag string `json:"tag"`
		} `json:"outbounds"`
	}
	if err := json.Unmarshal(published, &doc); err != nil {
		t.Fatalf("decode published: %v", err)
	}
	found := false
	for _, o := range doc.Outbounds {
		if o.Tag == xray.ServerTag("srv_e2e") {
			found = true
		}
	}
	if !found {
		t.Fatalf("published configuration lacks the resolved server: %s", published)
	}

	// 8: the Observatory reads state from the running process.
	deadline := time.Now().Add(10 * time.Second)
	observed := false
	for time.Now().Before(deadline) {
		view := eng.Observe(ctx)
		if view.EngineDown {
			t.Fatalf("observatory reports engine_down while the process runs")
		}
		if view.State == xray.ObservabilityOK {
			observed = true
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !observed {
		t.Fatalf("observatory did not report a fresh result: %+v", eng.Observe(ctx))
	}

	sel, err := eng.Selection(ctx)
	if err != nil || sel.ApplicationState != ApplicationApplied || !sel.Applied.Durable {
		t.Fatalf("applied state is not truthful: %+v, %v", sel, err)
	}

	// 9: real loopback transfer through the generated configuration. The
	// published bytes get only a loopback SOCKS inbound for the test.
	socksPort := freePort(t)
	testCfg := injectSOCKS(t, published, socksPort)
	if err := eng.Disable(ctx); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if _, err := proc.Start(ctx, testCfg); err != nil {
		t.Fatalf("start transfer configuration: %v", err)
	}
	waitPort(t, socksPort)
	got, err := socksGet(socksPort, "127.0.0.1", httpPort, "/payload.bin")
	if err != nil {
		_ = proc.Stop(ctx)
		serverLog, _ := os.ReadFile(filepath.Join(work, "server.log"))
		fallbackLog, _ := os.ReadFile(clientLog)
		t.Fatalf("loopback transfer: %v\nserver log:\n%s\nclient log:\n%s", err, serverLog, fallbackLog)
	}
	if sha256.Sum256(got) != payloadSHA {
		_ = proc.Stop(ctx)
		t.Fatal("loopback transfer payload mismatch")
	}

	// 10: shutdown and cleanup.
	if err := proc.Stop(ctx); err != nil {
		t.Fatalf("stop transfer process: %v", err)
	}
	if st, _ := proc.Status(ctx); st.Running {
		t.Fatal("process is still running after Stop")
	}

	// Negative case: an already-running process keeps the persistent file.
	before, _ := store.Read(ConfigFile)
	if _, err := eng.Enable(ctx, "", ""); err != nil {
		t.Fatalf("Enable after cleanup: %v", err)
	}
	if _, err := eng.Enable(ctx, "", ""); !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("expected a conflict for an already-running process, got %v", err)
	}
	after, _ := store.Read(ConfigFile)
	if !bytes.Equal(before, after) {
		t.Fatal("persistent configuration changed on a start conflict")
	}

	// Negative case: unexpected exit is observed, not masked.
	st, _ := eng.Process(ctx)
	proc2, err := os.FindProcess(st.PID)
	if err != nil {
		t.Fatalf("find child: %v", err)
	}
	if err := proc2.Kill(); err != nil {
		t.Fatalf("kill child: %v", err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if st, _ := eng.Process(ctx); !st.Running {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if st, _ := eng.Process(ctx); st.Running {
		t.Fatal("unexpected exit was not observed")
	}
	if view := eng.Observe(ctx); !view.EngineDown {
		t.Fatalf("observatory must report engine_down after exit: %+v", view)
	}
}
