package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/core"
	"github.com/vvidomina/vpn-manager-openwrt/internal/policy"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
	"github.com/vvidomina/vpn-manager-openwrt/internal/ubus"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

// fakeUbusd is a minimal ubusd wire peer for startup failure tests. It speaks
// the pinned ubus message and blob format through the exported protocol
// constants, so the daemon uses the real ubus.Server and real registry.
type fakeUbusd struct {
	t    *testing.T
	ln   net.Listener
	path string

	writeMu sync.Mutex

	mu           sync.Mutex
	nextClient   uint32
	nextObject   uint32
	rejectPath   string
	silentAdds   bool
	connections  map[net.Conn]struct{}
	addEvents    chan fakeAddOutcome
	removeEvents chan uint32
	closed       chan struct{}
}

type fakeAddOutcome struct {
	path    string
	outcome string // "registered", "rejected", "silent"
}

func newFakeUbusd(t *testing.T) *fakeUbusd {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ubus.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Skipf("unix sockets are unavailable: %v", err)
	}
	f := &fakeUbusd{
		t:            t,
		ln:           ln,
		path:         path,
		connections:  make(map[net.Conn]struct{}),
		addEvents:    make(chan fakeAddOutcome, 512),
		removeEvents: make(chan uint32, 512),
		closed:       make(chan struct{}, 64),
	}
	t.Cleanup(func() {
		_ = ln.Close()
		f.mu.Lock()
		for c := range f.connections {
			_ = c.Close()
		}
		f.mu.Unlock()
	})
	go f.acceptLoop()
	return f
}

func (f *fakeUbusd) setBehavior(rejectPath string, silentAdds bool) {
	f.mu.Lock()
	f.rejectPath = rejectPath
	f.silentAdds = silentAdds
	f.mu.Unlock()
}

func (f *fakeUbusd) acceptLoop() {
	for {
		c, err := f.ln.Accept()
		if err != nil {
			return
		}
		f.mu.Lock()
		f.nextClient++
		peer := 100 + f.nextClient
		f.connections[c] = struct{}{}
		f.mu.Unlock()
		go f.serveClient(c, peer)
	}
}

func (f *fakeUbusd) serveClient(c net.Conn, peer uint32) {
	defer func() {
		_ = c.Close()
		f.mu.Lock()
		delete(f.connections, c)
		f.mu.Unlock()
		select {
		case f.closed <- struct{}{}:
		default:
		}
	}()
	if err := f.writeMessage(c, ubus.MsgHello, 0, peer); err != nil {
		return
	}
	for {
		msg, err := readFakeMessage(c)
		if err != nil {
			return
		}
		switch msg.typ {
		case ubus.MsgAddObject:
			path := fakeAttrString(msg.attrs, ubus.AttrObjPath)
			f.mu.Lock()
			reject := f.rejectPath != "" && path == f.rejectPath
			silent := f.silentAdds
			f.mu.Unlock()
			if silent {
				f.recordAdd(path, "silent")
				continue
			}
			if reject {
				f.recordAdd(path, "rejected")
				_ = f.writeMessage(c, ubus.MsgStatus, msg.seq, msg.peer,
					fakeBlobAttr(ubus.AttrObjID, fakeUint32(0)),
					fakeBlobAttr(ubus.AttrStatus, fakeUint32(uint32(ubus.StatusPermissionDenied))))
				continue
			}
			f.mu.Lock()
			f.nextObject++
			id := f.nextObject
			f.mu.Unlock()
			f.recordAdd(path, "registered")
			_ = f.writeMessage(c, ubus.MsgData, msg.seq, msg.peer,
				fakeBlobAttr(ubus.AttrObjID, fakeUint32(id)),
				fakeBlobAttr(ubus.AttrObjType, fakeUint32(id+1000)))
			_ = f.writeMessage(c, ubus.MsgStatus, msg.seq, msg.peer,
				fakeBlobAttr(ubus.AttrObjID, fakeUint32(id)),
				fakeBlobAttr(ubus.AttrStatus, fakeUint32(uint32(ubus.StatusOK))))
		case ubus.MsgRemoveObject:
			id := fakeAttrUint32(msg.attrs, ubus.AttrObjID)
			select {
			case f.removeEvents <- id:
			default:
			}
			_ = f.writeMessage(c, ubus.MsgData, msg.seq, msg.peer,
				fakeBlobAttr(ubus.AttrObjID, fakeUint32(id)))
			_ = f.writeMessage(c, ubus.MsgStatus, msg.seq, msg.peer,
				fakeBlobAttr(ubus.AttrObjID, fakeUint32(id)),
				fakeBlobAttr(ubus.AttrStatus, fakeUint32(uint32(ubus.StatusOK))))
		case ubus.MsgLookup:
			_ = f.writeMessage(c, ubus.MsgStatus, msg.seq, msg.peer,
				fakeBlobAttr(ubus.AttrObjID, fakeUint32(0)),
				fakeBlobAttr(ubus.AttrStatus, fakeUint32(uint32(ubus.StatusNotFound))))
		}
	}
}

func (f *fakeUbusd) recordAdd(path, outcome string) {
	select {
	case f.addEvents <- fakeAddOutcome{path: path, outcome: outcome}:
	default:
	}
}

func (f *fakeUbusd) writeMessage(w io.Writer, typ uint8, seq uint16, peer uint32, attrs ...[]byte) error {
	f.writeMu.Lock()
	defer f.writeMu.Unlock()
	var payload []byte
	for _, a := range attrs {
		payload = append(payload, a...)
	}
	rootLen := 4 + len(payload)
	buf := make([]byte, 8+rootLen)
	buf[0] = ubus.ProtocolVersion
	buf[1] = typ
	binary.BigEndian.PutUint16(buf[2:4], seq)
	binary.BigEndian.PutUint32(buf[4:8], peer)
	binary.BigEndian.PutUint32(buf[8:12], uint32(rootLen))
	copy(buf[12:], payload)
	for len(buf) > 0 {
		n, err := w.Write(buf)
		if err != nil {
			return err
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
		buf = buf[n:]
	}
	return nil
}

type fakeMessage struct {
	typ   uint8
	seq   uint16
	peer  uint32
	attrs map[uint32][]byte
}

func readFakeMessage(r io.Reader) (*fakeMessage, error) {
	var hdr [8]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	if hdr[0] != ubus.ProtocolVersion {
		return nil, fmt.Errorf("unexpected protocol version %d", hdr[0])
	}
	var lenBuf [4]byte
	if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
		return nil, err
	}
	rawLen := int(binary.BigEndian.Uint32(lenBuf[:]) & 0x00ffffff)
	if rawLen < 4 {
		return nil, fmt.Errorf("invalid blob length %d", rawLen)
	}
	blob := make([]byte, rawLen)
	copy(blob[:4], lenBuf[:])
	if _, err := io.ReadFull(r, blob[4:]); err != nil {
		return nil, err
	}
	payload := blob[4:]
	attrs := make(map[uint32][]byte)
	for pos := 0; pos+4 <= len(payload); {
		v := binary.BigEndian.Uint32(payload[pos : pos+4])
		id := (v >> 24) & 0x7f
		alen := int(v & 0x00ffffff)
		if alen < 4 || pos+alen > len(payload) {
			return nil, fmt.Errorf("invalid attribute length %d at offset %d", alen, pos)
		}
		attrs[id] = append([]byte(nil), payload[pos+4:pos+alen]...)
		step := (alen + 3) &^ 3
		if step <= 0 {
			return nil, fmt.Errorf("invalid attribute step %d", step)
		}
		pos += step
	}
	return &fakeMessage{
		typ:   hdr[1],
		seq:   binary.BigEndian.Uint16(hdr[2:4]),
		peer:  binary.BigEndian.Uint32(hdr[4:8]),
		attrs: attrs,
	}, nil
}

func fakeBlobAttr(id uint32, payload []byte) []byte {
	rawLen := 4 + len(payload)
	out := make([]byte, (rawLen+3)&^3)
	binary.BigEndian.PutUint32(out, (id<<24)|uint32(rawLen))
	copy(out[4:], payload)
	return out
}

func fakeUint32(v uint32) []byte {
	buf := make([]byte, 4)
	binary.BigEndian.PutUint32(buf, v)
	return buf
}

func fakeAttrString(attrs map[uint32][]byte, id uint32) string {
	payload := attrs[id]
	if len(payload) == 0 {
		return ""
	}
	if payload[len(payload)-1] == 0 {
		payload = payload[:len(payload)-1]
	}
	return string(payload)
}

func fakeAttrUint32(attrs map[uint32][]byte, id uint32) uint32 {
	payload := attrs[id]
	if len(payload) != 4 {
		return 0
	}
	return binary.BigEndian.Uint32(payload)
}

func (f *fakeUbusd) waitEvent(t *testing.T, match func(fakeAddOutcome) bool, timeout time.Duration) fakeAddOutcome {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case ev := <-f.addEvents:
			if match(ev) {
				return ev
			}
		case <-deadline:
			t.Fatal("expected ubus registration event was not observed")
			return fakeAddOutcome{}
		}
	}
}

func (f *fakeUbusd) waitRegistered(t *testing.T, n int, timeout time.Duration) []string {
	t.Helper()
	deadline := time.After(timeout)
	paths := make([]string, 0, n)
	for len(paths) < n {
		select {
		case ev := <-f.addEvents:
			if ev.outcome != "registered" {
				t.Fatalf("unexpected registration outcome %q for %q", ev.outcome, ev.path)
			}
			paths = append(paths, ev.path)
		case <-deadline:
			t.Fatalf("registered %d of %d objects", len(paths), n)
		}
	}
	return paths
}

func (f *fakeUbusd) waitClosed(t *testing.T, timeout time.Duration) {
	t.Helper()
	select {
	case <-f.closed:
	case <-time.After(timeout):
		t.Fatal("client connection was not closed after startup refusal")
	}
}

func (f *fakeUbusd) waitRemoved(t *testing.T, n int, timeout time.Duration) {
	t.Helper()
	deadline := time.After(timeout)
	removed := 0
	for removed < n {
		select {
		case <-f.removeEvents:
			removed++
		case <-deadline:
			t.Fatalf("removed %d of %d objects during shutdown", removed, n)
		}
	}
}

// activationProbe records whether Core.Start and the Xray and Policy Manager
// components were invoked. Rejected startup paths must record zero calls.
type activationProbe struct {
	mu           sync.Mutex
	coreStarts   int
	vpnStarts    int
	coreDone     chan struct{}
	coreDoneOnce sync.Once
}

func newActivationProbe() *activationProbe {
	return &activationProbe{coreDone: make(chan struct{})}
}

func (p *activationProbe) options() startupOptions {
	return startupOptions{
		startCore: func(c *core.Core, ctx context.Context) error {
			p.mu.Lock()
			p.coreStarts++
			p.mu.Unlock()
			err := c.Start(ctx)
			p.coreDoneOnce.Do(func() { close(p.coreDone) })
			return err
		},
		vpnComponent: func(m *xray.ProcessManager, intent func() (bool, error), coord *policy.Coordinator) core.Component {
			return probeComponent{
				Component: newVPNComponent(m, intent, coord),
				onStart: func() {
					p.mu.Lock()
					p.vpnStarts++
					p.mu.Unlock()
				},
			}
		},
	}
}

func (p *activationProbe) snapshot() (coreStarts, vpnStarts int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.coreStarts, p.vpnStarts
}

type probeComponent struct {
	core.Component
	onStart func()
}

func (p probeComponent) Start(ctx context.Context) error {
	if p.onStart != nil {
		p.onStart()
	}
	return p.Component.Start(ctx)
}

func testUbusServer(cfg ubus.Config) (*ubus.Server, error) {
	cfg.DialTimeout = 150 * time.Millisecond
	cfg.RequestTimeout = 250 * time.Millisecond
	cfg.BackoffMin = 10 * time.Millisecond
	cfg.BackoffMax = 20 * time.Millisecond
	cfg.ShutdownGrace = 100 * time.Millisecond
	return ubus.NewServer(cfg)
}

type daemonRunHandle struct {
	done     chan struct{}
	doneOnce sync.Once
	codeCh   chan int
	buf      *syncBuffer
}

func startDaemon(args []string, env environment, opts startupOptions) *daemonRunHandle {
	h := &daemonRunHandle{
		done:   make(chan struct{}),
		codeCh: make(chan int, 1),
		buf:    &syncBuffer{},
	}
	go func() {
		h.codeCh <- runWithOptions(args, h.buf, h.done, env, opts)
	}()
	return h
}

func (h *daemonRunHandle) stop() {
	h.doneOnce.Do(func() { close(h.done) })
}

func (h *daemonRunHandle) wait(t *testing.T, timeout time.Duration) int {
	t.Helper()
	select {
	case code := <-h.codeCh:
		return code
	case <-time.After(timeout):
		h.stop()
		select {
		case code := <-h.codeCh:
			t.Fatalf("daemon did not exit before timeout (exit code %d): %s", code, h.buf.String())
		case <-time.After(2 * time.Second):
			t.Fatalf("daemon did not exit after cancellation: %s", h.buf.String())
		}
		return -1
	}
}

func waitProbeDone(t *testing.T, h *daemonRunHandle, probe *activationProbe, timeout time.Duration) {
	t.Helper()
	select {
	case <-probe.coreDone:
	case code := <-h.codeCh:
		t.Fatalf("daemon exited before component startup: code=%d log=%s", code, h.buf.String())
	case <-time.After(timeout):
		h.stop()
		t.Fatalf("daemon did not complete startup: %s", h.buf.String())
	}
}

func layoutArgs(l layout, ubusSocket string, extra ...string) []string {
	args := []string{
		"-ubus-socket", ubusSocket,
		"-config", l.configPath,
		"-runtime-dir", l.runtimeDir,
	}
	return append(args, extra...)
}

func writeSettings(t *testing.T, l layout, body string) {
	t.Helper()
	if err := os.WriteFile(l.configPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func assertNoActivation(t *testing.T, probe *activationProbe) {
	t.Helper()
	coreStarts, vpnStarts := probe.snapshot()
	if coreStarts != 0 || vpnStarts != 0 {
		t.Fatalf("components started on a rejected path: core=%d vpn=%d",
			coreStarts, vpnStarts)
	}
}

func assertSettingsUnchanged(t *testing.T, l layout, want string) {
	t.Helper()
	body, err := os.ReadFile(l.configPath)
	if err != nil || !bytes.Equal(body, []byte(want)) {
		t.Fatalf("settings changed or unreadable: %q err=%v", body, err)
	}
}

// runDaemonWithFakeUbus is the normal startup helper for tests that need a
// complete ubus registration and persisted intent.
func runDaemonWithFakeUbus(t *testing.T, l layout, env environment, extra ...string) (int, string) {
	t.Helper()
	fake := newFakeUbusd(t)
	probe := newActivationProbe()
	opts := probe.options()
	opts.readyTimeout = 2 * time.Second
	opts.newUbusServer = testUbusServer
	h := startDaemon(layoutArgs(l, fake.path, extra...), env, opts)
	defer h.stop()
	waitProbeDone(t, h, probe, 3*time.Second)
	h.stop()
	code := h.wait(t, 3*time.Second)
	return code, h.buf.String()
}

func TestTask204EmptyUbusWithEnabledIntentPreventsStartup(t *testing.T) {
	l := newLayout(t)
	env := testEnvironment(t)
	const settings = `{"schema_version":1,"intent":"enabled"}`
	writeSettings(t, l, settings)
	probe := newActivationProbe()
	h := startDaemon(l.args(), env, probe.options())
	defer h.stop()
	if code := h.wait(t, 3*time.Second); code != 1 {
		t.Fatalf("exit code = %d, want 1: %s", code, h.buf.String())
	}
	log := h.buf.String()
	if !strings.Contains(log, "intent is enabled; components are not started") {
		t.Fatalf("startup log does not report refused disabled ubus with enabled intent: %s", log)
	}
	if strings.Contains(log, "daemon started in foreground") || strings.Contains(log, "ubus transport ready") {
		t.Fatalf("daemon reported startup without a management API: %s", log)
	}
	assertNoActivation(t, probe)
	assertSettingsUnchanged(t, l, settings)
}

func TestTask204EmptyUbusWithDisabledIntentPreservesDiagnosticStartup(t *testing.T) {
	l := newLayout(t)
	env := testEnvironment(t)
	const settings = `{"schema_version":1,"intent":"disabled"}`
	writeSettings(t, l, settings)
	probe := newActivationProbe()
	h := startDaemon(l.args(), env, probe.options())
	defer h.stop()
	waitProbeDone(t, h, probe, 3*time.Second)
	h.stop()
	if code := h.wait(t, 3*time.Second); code != 0 {
		t.Fatalf("exit code = %d, want 0: %s", code, h.buf.String())
	}
	log := h.buf.String()
	for _, want := range []string{
		"ubus transport disabled by -ubus-socket",
		"intent=disabled: xray is not started",
		"daemon started in foreground",
		"daemon stopped",
	} {
		if !strings.Contains(log, want) {
			t.Fatalf("startup log does not contain %q: %s", want, log)
		}
	}
	if strings.Contains(log, "ubus transport ready") {
		t.Fatalf("disabled ubus transport reported ready: %s", log)
	}
	coreStarts, vpnStarts := probe.snapshot()
	if coreStarts != 1 || vpnStarts != 1 {
		t.Fatalf("diagnostic startup component calls: core=%d vpn=%d, want 1/1",
			coreStarts, vpnStarts)
	}
	body, err := os.ReadFile(filepath.Join(l.runtimeDir, "runtime.json"))
	if err != nil {
		t.Fatalf("runtime snapshot not written: %v", err)
	}
	if !strings.Contains(string(body), string(state.StateDisabledByUser)) {
		t.Fatalf("runtime snapshot is not DISABLED_BY_USER: %s", body)
	}
}

func TestTask204UbusServerCreationFailurePreventsStartup(t *testing.T) {
	l := newLayout(t)
	env := testEnvironment(t)
	const settings = `{"schema_version":1,"intent":"enabled"}`
	writeSettings(t, l, settings)
	probe := newActivationProbe()
	opts := probe.options()
	opts.newUbusServer = func(ubus.Config) (*ubus.Server, error) {
		return nil, errors.New("test ubus server creation failure")
	}
	h := startDaemon(layoutArgs(l, "/tmp/unused-ubus.sock"), env, opts)
	defer h.stop()
	if code := h.wait(t, 3*time.Second); code != 1 {
		t.Fatalf("exit code = %d, want 1: %s", code, h.buf.String())
	}
	log := h.buf.String()
	if !strings.Contains(log, "ubus server not created; components are not started") {
		t.Fatalf("startup log does not report server creation failure: %s", log)
	}
	if strings.Contains(log, "daemon started in foreground") || strings.Contains(log, "ubus transport ready") {
		t.Fatalf("daemon reported startup without a ubus server: %s", log)
	}
	assertNoActivation(t, probe)
	assertSettingsUnchanged(t, l, settings)
}

func TestTask204InvalidSettingsWithEmptyUbusStaysDiagnostic(t *testing.T) {
	l := newLayout(t)
	env := testEnvironment(t)
	const broken = `{"schema_version":1,"intent":"enabled",}`
	writeSettings(t, l, broken)
	probe := newActivationProbe()
	var buf syncBuffer
	if code := runWithOptions(l.args(), &buf, closedChannel(), env, probe.options()); code != 0 {
		t.Fatalf("exit code = %d, want 0 diagnostic mode: %s", code, buf.String())
	}
	log := buf.String()
	if !strings.Contains(log, "ubus transport disabled by -ubus-socket") || !strings.Contains(log, "ready=false") {
		t.Fatalf("diagnostic mode not reported for invalid settings: %s", log)
	}
	if strings.Contains(log, "daemon started in foreground") && strings.Contains(log, "ready=true") {
		t.Fatalf("invalid settings reported ready: %s", log)
	}
	coreStarts, vpnStarts := probe.snapshot()
	if coreStarts != 1 || vpnStarts != 0 {
		t.Fatalf("invalid-config diagnostic component calls: core=%d vpn=%d, want 1/0",
			coreStarts, vpnStarts)
	}
	assertSettingsUnchanged(t, l, broken)
}

func TestTask204UbusdConnectionFailurePreventsStartup(t *testing.T) {
	l := newLayout(t)
	env := testEnvironment(t)
	const settings = `{"schema_version":1,"intent":"enabled"}`
	writeSettings(t, l, settings)
	probe := newActivationProbe()
	opts := probe.options()
	opts.readyTimeout = 120 * time.Millisecond
	opts.newUbusServer = testUbusServer
	socket := filepath.Join(t.TempDir(), "missing-ubus.sock")
	h := startDaemon(layoutArgs(l, socket), env, opts)
	defer h.stop()
	if code := h.wait(t, 3*time.Second); code != 1 {
		t.Fatalf("exit code = %d, want 1: %s", code, h.buf.String())
	}
	log := h.buf.String()
	if !strings.Contains(log, "ubus registration did not become ready; components are not started") {
		t.Fatalf("startup log does not report refused registration: %s", log)
	}
	if strings.Contains(log, "daemon started in foreground") || strings.Contains(log, "ubus transport ready") {
		t.Fatalf("daemon reported startup without ubusd: %s", log)
	}
	assertNoActivation(t, probe)
	assertSettingsUnchanged(t, l, settings)
}

func TestTask204ObjectRegistrationRejectionPreventsStartup(t *testing.T) {
	l := newLayout(t)
	env := testEnvironment(t)
	const settings = `{"schema_version":1,"intent":"enabled"}`
	writeSettings(t, l, settings)
	objects := ubus.Registry()
	fake := newFakeUbusd(t)
	fake.setBehavior(objects[0].Name, false)
	probe := newActivationProbe()
	opts := probe.options()
	opts.readyTimeout = 120 * time.Millisecond
	opts.newUbusServer = testUbusServer
	h := startDaemon(layoutArgs(l, fake.path), env, opts)
	defer h.stop()
	ev := fake.waitEvent(t, func(ev fakeAddOutcome) bool {
		return ev.outcome == "rejected" && ev.path == objects[0].Name
	}, 2*time.Second)
	if ev.path != objects[0].Name {
		t.Fatalf("rejected %q, want %q", ev.path, objects[0].Name)
	}
	if code := h.wait(t, 3*time.Second); code != 1 {
		t.Fatalf("exit code = %d, want 1: %s", code, h.buf.String())
	}
	log := h.buf.String()
	if !strings.Contains(log, "ubus registration did not become ready; components are not started") {
		t.Fatalf("startup log does not report refused registration: %s", log)
	}
	if strings.Contains(log, "daemon started in foreground") || strings.Contains(log, "ubus transport ready") {
		t.Fatalf("daemon reported startup after rejected object registration: %s", log)
	}
	fake.waitClosed(t, 2*time.Second)
	assertNoActivation(t, probe)
	assertSettingsUnchanged(t, l, settings)
}

func TestTask204PartialRegistrationPreventsStartup(t *testing.T) {
	l := newLayout(t)
	env := testEnvironment(t)
	const settings = `{"schema_version":1,"intent":"enabled"}`
	writeSettings(t, l, settings)
	objects := ubus.Registry()
	fake := newFakeUbusd(t)
	fake.setBehavior(objects[1].Name, false)
	probe := newActivationProbe()
	opts := probe.options()
	opts.readyTimeout = 150 * time.Millisecond
	opts.newUbusServer = testUbusServer
	h := startDaemon(layoutArgs(l, fake.path), env, opts)
	defer h.stop()
	fake.waitEvent(t, func(ev fakeAddOutcome) bool {
		return ev.outcome == "registered" && ev.path == objects[0].Name
	}, 2*time.Second)
	fake.waitEvent(t, func(ev fakeAddOutcome) bool {
		return ev.outcome == "rejected" && ev.path == objects[1].Name
	}, 2*time.Second)
	if code := h.wait(t, 3*time.Second); code != 1 {
		t.Fatalf("exit code = %d, want 1: %s", code, h.buf.String())
	}
	log := h.buf.String()
	if !strings.Contains(log, "ubus registration did not become ready; components are not started") {
		t.Fatalf("startup log does not report refused partial registration: %s", log)
	}
	if strings.Contains(log, "daemon started in foreground") || strings.Contains(log, "ubus transport ready") {
		t.Fatalf("daemon reported startup after partial registration: %s", log)
	}
	fake.waitClosed(t, 2*time.Second)
	assertNoActivation(t, probe)
	assertSettingsUnchanged(t, l, settings)
}

func TestTask204RegistrationTimeoutPreventsStartup(t *testing.T) {
	l := newLayout(t)
	env := testEnvironment(t)
	const settings = `{"schema_version":1,"intent":"enabled"}`
	writeSettings(t, l, settings)
	fake := newFakeUbusd(t)
	fake.setBehavior("", true)
	probe := newActivationProbe()
	opts := probe.options()
	opts.readyTimeout = 120 * time.Millisecond
	opts.newUbusServer = testUbusServer
	h := startDaemon(layoutArgs(l, fake.path), env, opts)
	defer h.stop()
	fake.waitEvent(t, func(ev fakeAddOutcome) bool {
		return ev.outcome == "silent"
	}, 2*time.Second)
	if code := h.wait(t, 3*time.Second); code != 1 {
		t.Fatalf("exit code = %d, want 1: %s", code, h.buf.String())
	}
	log := h.buf.String()
	if !strings.Contains(log, "ubus registration did not become ready; components are not started") {
		t.Fatalf("startup log does not report registration timeout: %s", log)
	}
	if strings.Contains(log, "daemon started in foreground") || strings.Contains(log, "ubus transport ready") {
		t.Fatalf("daemon reported startup after registration timeout: %s", log)
	}
	fake.waitClosed(t, 2*time.Second)
	assertNoActivation(t, probe)
	assertSettingsUnchanged(t, l, settings)
}

func TestTask204CancellationDuringRegistrationPreventsStartup(t *testing.T) {
	l := newLayout(t)
	env := testEnvironment(t)
	const settings = `{"schema_version":1,"intent":"enabled"}`
	writeSettings(t, l, settings)
	fake := newFakeUbusd(t)
	fake.setBehavior("", true)
	probe := newActivationProbe()
	opts := probe.options()
	opts.readyTimeout = 2 * time.Second
	opts.newUbusServer = testUbusServer
	h := startDaemon(layoutArgs(l, fake.path), env, opts)
	defer h.stop()
	fake.waitEvent(t, func(ev fakeAddOutcome) bool {
		return ev.outcome == "silent"
	}, 2*time.Second)
	h.stop()
	if code := h.wait(t, 3*time.Second); code != 1 {
		t.Fatalf("exit code = %d, want 1: %s", code, h.buf.String())
	}
	log := h.buf.String()
	if !strings.Contains(log, "ubus registration cancelled; components are not started") {
		t.Fatalf("startup log does not report cancelled registration: %s", log)
	}
	if strings.Contains(log, "daemon started in foreground") || strings.Contains(log, "ubus transport ready") {
		t.Fatalf("daemon reported startup after registration cancellation: %s", log)
	}
	fake.waitClosed(t, 2*time.Second)
	assertNoActivation(t, probe)
	assertSettingsUnchanged(t, l, settings)
}

func TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown(t *testing.T) {
	cases := []struct {
		name      string
		intent    string
		wantState state.State
	}{
		{name: "disabled", intent: "disabled", wantState: state.StateDisabledByUser},
		{name: "enabled", intent: "enabled", wantState: state.StateStarting},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l := newLayout(t)
			env := testEnvironment(t)
			settings := fmt.Sprintf(`{"schema_version":1,"intent":%q}`, tc.intent)
			writeSettings(t, l, settings)
			fake := newFakeUbusd(t)
			probe := newActivationProbe()
			opts := probe.options()
			opts.readyTimeout = 2 * time.Second
			opts.newUbusServer = testUbusServer
			h := startDaemon(layoutArgs(l, fake.path), env, opts)
			defer h.stop()

			paths := fake.waitRegistered(t, len(ubus.Registry()), 3*time.Second)
			if len(paths) != len(ubus.Registry()) {
				t.Fatalf("registered %d objects, want %d", len(paths), len(ubus.Registry()))
			}
			waitProbeDone(t, h, probe, 3*time.Second)
			h.stop()
			if code := h.wait(t, 3*time.Second); code != 0 {
				t.Fatalf("exit code = %d, want 0: %s", code, h.buf.String())
			}
			log := h.buf.String()
			for _, want := range []string{
				"ubus transport ready",
				"daemon started in foreground",
				"daemon stopped",
			} {
				if !strings.Contains(log, want) {
					t.Fatalf("startup log does not contain %q: %s", want, log)
				}
			}
			coreStarts, vpnStarts := probe.snapshot()
			if coreStarts != 1 || vpnStarts != 1 {
				t.Fatalf("component calls: core=%d vpn=%d, want 1/1",
					coreStarts, vpnStarts)
			}
			fake.waitRemoved(t, len(ubus.Registry()), 2*time.Second)

			body, err := os.ReadFile(filepath.Join(l.runtimeDir, "runtime.json"))
			if err != nil {
				t.Fatalf("runtime snapshot not written: %v", err)
			}
			if !strings.Contains(string(body), string(tc.wantState)) {
				t.Fatalf("runtime snapshot state = %s, want %s", body, tc.wantState)
			}
			assertSettingsUnchanged(t, l, settings)
		})
	}
}

// TestTask224RecoveryGateKeepsDiagnosticDaemonAndUbusAvailable verifies the
// real daemon composition: an unreadable transaction journal closes the VPN
// startup gate even with persisted intent=enabled, while ubus registration and
// the diagnostic daemon stay available until an explicit stop.
func TestTask224RecoveryGateKeepsDiagnosticDaemonAndUbusAvailable(t *testing.T) {
	l := newLayout(t)
	env := testEnvironment(t)
	settings := `{"schema_version":1,"intent":"enabled"}`
	writeSettings(t, l, settings)
	if err := os.MkdirAll(filepath.Join(l.dir, "tx"), 0o755); err != nil {
		t.Fatal(err)
	}
	journalPath := filepath.Join(l.dir, "tx", "journal.json")
	corrupt := []byte("{not-json")
	if err := os.WriteFile(journalPath, corrupt, 0o600); err != nil {
		t.Fatal(err)
	}
	fake := newFakeUbusd(t)
	probe := newActivationProbe()
	opts := probe.options()
	opts.readyTimeout = 2 * time.Second
	opts.newUbusServer = testUbusServer
	h := startDaemon(layoutArgs(l, fake.path), env, opts)
	defer h.stop()

	paths := fake.waitRegistered(t, len(ubus.Registry()), 3*time.Second)
	if len(paths) != len(ubus.Registry()) {
		t.Fatalf("registered %d objects, want %d", len(paths), len(ubus.Registry()))
	}
	waitProbeDone(t, h, probe, 3*time.Second)
	select {
	case code := <-h.codeCh:
		t.Fatalf("daemon exited instead of staying in diagnostic mode: code=%d log=%s", code, h.buf.String())
	default:
	}
	if coreStarts, vpnStarts := probe.snapshot(); coreStarts != 1 || vpnStarts != 0 {
		t.Fatalf("component calls: core=%d vpn=%d, want 1/0", coreStarts, vpnStarts)
	}
	if body, err := os.ReadFile(journalPath); err != nil || !bytes.Equal(body, corrupt) {
		t.Fatalf("recovery diagnostics/journal not preserved: %q err=%v", body, err)
	}
	// The core probe signals when Core.Start returns, before the daemon logs
	// the diagnostic result. Wait for that log with a bounded deadline so the
	// assertion is not scheduler-dependent under the race detector.
	logDeadline := time.Now().Add(2 * time.Second)
	for !strings.Contains(h.buf.String(), "core is not ready: diagnostic mode") && time.Now().Before(logDeadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !strings.Contains(h.buf.String(), "core is not ready: diagnostic mode") {
		t.Fatalf("diagnostic startup not logged: %s", h.buf.String())
	}
	assertSettingsUnchanged(t, l, settings)

	h.stop()
	if code := h.wait(t, 3*time.Second); code != 0 {
		t.Fatalf("exit code = %d, want 0: %s", code, h.buf.String())
	}
	fake.waitRemoved(t, len(ubus.Registry()), 2*time.Second)
	if body, err := os.ReadFile(filepath.Join(l.runtimeDir, "runtime.json")); err != nil || !strings.Contains(string(body), string(state.StateDegraded)) {
		t.Fatalf("diagnostic runtime snapshot does not report DEGRADED: %q err=%v", body, err)
	}
}
