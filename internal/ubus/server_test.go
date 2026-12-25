package ubus

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
)

// mockUbusd — минимальный стенд ubusd: HELLO, ADD_OBJECT, REMOVE_OBJECT,
// LOOKUP, INVOKE и приём ответов клиента. Формат сообщений тот же, что у
// закреплённого ubus (проверяется тестами кодека).
type mockUbusd struct {
	t    *testing.T
	ln   net.Listener
	path string

	wmu sync.Mutex

	mu       sync.Mutex
	clients  uint32
	conns    []net.Conn
	objIDs   map[string]uint32
	nextID   uint32
	lastPeer uint32

	adds     chan addSeen
	attempts chan string
	rejects  chan string
	removes  chan uint32
	replies  chan *Message
	closed   chan struct{}

	addHook func(path string, index int) addAction
	addSeq  int

	// invokeFn позволяет тестам E3 подменить ответ rpcd; nil — access:true.
	invokeFn    func(mockInvoke) ([]*msgTable, int32)
	invokeAsync bool
	calls       chan mockInvoke
}

// addAction controls one ADD_OBJECT reply for failure-path tests.
type addAction struct {
	status int32
	silent bool
}

// mockInvoke — разобранный исходящий INVOKE демона.
type mockInvoke struct {
	Object string
	Method string
	ObjID  uint32
	Data   map[string]msgValue
}

type addSeen struct {
	path string
	sig  []byte
}

func newMockUbusd(t *testing.T) *mockUbusd {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "ubus.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Skipf("unix sockets are unavailable: %v", err)
	}
	m := &mockUbusd{
		t:        t,
		ln:       ln,
		path:     path,
		objIDs:   make(map[string]uint32),
		nextID:   100,
		adds:     make(chan addSeen, 128),
		attempts: make(chan string, 256),
		rejects:  make(chan string, 128),
		removes:  make(chan uint32, 128),
		replies:  make(chan *Message, 256),
		calls:    make(chan mockInvoke, 512),
		closed:   make(chan struct{}, 64),
	}
	t.Cleanup(func() { _ = ln.Close() })
	go m.acceptLoop()
	return m
}

func (m *mockUbusd) acceptLoop() {
	for {
		c, err := m.ln.Accept()
		if err != nil {
			return
		}
		m.mu.Lock()
		m.clients++
		peer := m.clients + 10
		m.conns = append(m.conns, c)
		m.mu.Unlock()
		go m.serveClient(c, peer)
	}
}

func (m *mockUbusd) serveClient(c net.Conn, peer uint32) {
	defer func() {
		_ = c.Close()
		select {
		case m.closed <- struct{}{}:
		default:
		}
	}()

	m.write(c, MsgHello, 0, peer)

	for {
		msg, err := readMessage(c)
		if err != nil {
			return
		}
		switch msg.Type {
		case MsgAddObject:
			path, _ := messageAttrString(msg, AttrObjPath)
			sig, _ := msg.attr(AttrSignature)
			select {
			case m.attempts <- path:
			default:
			}
			m.mu.Lock()
			m.addSeq++
			index := m.addSeq
			hook := m.addHook
			m.mu.Unlock()
			action := addAction{}
			if hook != nil {
				action = hook(path, index)
			}
			if action.silent {
				continue
			}
			if action.status != StatusOK {
				m.write(c, MsgStatus, msg.Seq, msg.Peer,
					encodeBlobAttr(AttrObjID, encodeUint32(0)),
					encodeBlobAttr(AttrStatus, encodeUint32(uint32(action.status))))
				select {
				case m.rejects <- path:
				default:
				}
				continue
			}
			id := m.register(path)
			m.write(c, MsgData, msg.Seq, msg.Peer,
				encodeBlobAttr(AttrObjID, encodeUint32(id)),
				encodeBlobAttr(AttrObjType, encodeUint32(id+1000)))
			m.write(c, MsgStatus, msg.Seq, msg.Peer,
				encodeBlobAttr(AttrObjID, encodeUint32(id)),
				encodeBlobAttr(AttrStatus, encodeUint32(uint32(StatusOK))))
			select {
			case m.adds <- addSeen{path: path, sig: sig}:
			default:
			}
		case MsgRemoveObject:
			id, _ := messageAttrUint32(msg, AttrObjID)
			m.write(c, MsgData, msg.Seq, msg.Peer,
				encodeBlobAttr(AttrObjID, encodeUint32(id)))
			m.write(c, MsgStatus, msg.Seq, msg.Peer,
				encodeBlobAttr(AttrObjID, encodeUint32(id)),
				encodeBlobAttr(AttrStatus, encodeUint32(uint32(StatusOK))))
			select {
			case m.removes <- id:
			default:
			}
		case MsgLookup:
			path, _ := messageAttrString(msg, AttrObjPath)
			id, ok := m.lookup(path)
			if !ok {
				m.write(c, MsgStatus, msg.Seq, msg.Peer,
					encodeBlobAttr(AttrObjID, encodeUint32(0)),
					encodeBlobAttr(AttrStatus, encodeUint32(uint32(StatusNotFound))))
				continue
			}
			m.write(c, MsgData, msg.Seq, msg.Peer,
				encodeBlobAttr(AttrObjID, encodeUint32(id)),
				encodeBlobAttr(AttrObjPath, []byte(path+"\x00")),
				encodeBlobAttr(AttrObjType, encodeUint32(id+1000)))
			m.write(c, MsgStatus, msg.Seq, msg.Peer,
				encodeBlobAttr(AttrObjID, encodeUint32(id)),
				encodeBlobAttr(AttrStatus, encodeUint32(uint32(StatusOK))))
		case MsgInvoke:
			id, _ := messageAttrUint32(msg, AttrObjID)
			method, _ := messageAttrString(msg, AttrMethod)
			call := mockInvoke{Object: m.objectName(id), Method: method, ObjID: id}
			if payload, ok := msg.attr(AttrData); ok {
				call.Data, _ = parseMsgTable(payload)
			}
			select {
			case m.calls <- call:
			default:
			}
			m.mu.Lock()
			fn := m.invokeFn
			async := m.invokeAsync
			m.mu.Unlock()
			if async {
				go m.replyInvoke(c, msg, call, fn)
			} else {
				m.replyInvoke(c, msg, call, fn)
			}
		case MsgData, MsgStatus:
			select {
			case m.replies <- msg:
			default:
			}
		}
	}
}

// replyInvoke формирует ответ на INVOKE так, как это делает libubus: DATA с
// таблицей, затем STATUS. Оба сообщения несут OBJID объекта.
func (m *mockUbusd) replyInvoke(c net.Conn, msg *Message, call mockInvoke, fn func(mockInvoke) ([]*msgTable, int32)) {
	tables := []*msgTable{}
	status := int32(StatusOK)
	if fn != nil {
		tables, status = fn(call)
	} else {
		t := &msgTable{}
		t.SetBool("access", true)
		tables = append(tables, t)
	}
	for _, t := range tables {
		m.write(c, MsgData, msg.Seq, msg.Peer,
			encodeBlobAttr(AttrObjID, encodeUint32(call.ObjID)),
			encodeBlobAttr(AttrData, t.marshal()))
	}
	m.write(c, MsgStatus, msg.Seq, msg.Peer,
		encodeBlobAttr(AttrObjID, encodeUint32(call.ObjID)),
		encodeBlobAttr(AttrStatus, encodeUint32(uint32(status))))
}

func (m *mockUbusd) setInvoke(fn func(mockInvoke) ([]*msgTable, int32), async bool) {
	m.mu.Lock()
	m.invokeFn = fn
	m.invokeAsync = async
	m.mu.Unlock()
}

func (m *mockUbusd) setAddHook(fn func(path string, index int) addAction) {
	m.mu.Lock()
	m.addHook = fn
	m.mu.Unlock()
}

func (m *mockUbusd) objectName(id uint32) string {
	if id == 5000 {
		return "session"
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for name, oid := range m.objIDs {
		if oid == id {
			return name
		}
	}
	return ""
}

func (m *mockUbusd) write(c net.Conn, typ uint8, seq uint16, peer uint32, attrs ...[]byte) {
	m.wmu.Lock()
	defer m.wmu.Unlock()
	_ = c.SetWriteDeadline(time.Now().Add(2 * time.Second))
	_ = writeMessage(c, typ, seq, peer, attrs...)
	_ = c.SetWriteDeadline(time.Time{})
}

func (m *mockUbusd) register(path string) uint32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	id := m.nextID
	if path != "" {
		m.objIDs[path] = id
	}
	return id
}

func (m *mockUbusd) lookup(path string) (uint32, bool) {
	if path == "session" {
		return 5000, true
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if path == "" {
		return 0, false
	}
	id, ok := m.objIDs[path]
	return id, ok
}

func (m *mockUbusd) activeConn() net.Conn {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.conns) == 0 {
		return nil
	}
	return m.conns[len(m.conns)-1]
}

func (m *mockUbusd) closeListener() { _ = m.ln.Close() }

func (m *mockUbusd) closeActiveConn() {
	if c := m.activeConn(); c != nil {
		_ = c.Close()
	}
}

// sendInvoke отправляет демону вызов метода и возвращает seq.
func (m *mockUbusd) sendInvoke(path, method string, data *msgTable) (uint16, uint32) {
	m.mu.Lock()
	id := m.objIDs[path]
	peer := m.clients + 10
	m.lastPeer = peer
	m.mu.Unlock()

	seq := m.nextSeq()
	c := m.activeConn()
	attrs := [][]byte{
		encodeBlobAttr(AttrObjID, encodeUint32(id)),
		encodeBlobAttr(AttrMethod, []byte(method+"\x00")),
		encodeBlobAttr(AttrData, data.marshal()),
	}
	m.wmu.Lock()
	_ = c.SetWriteDeadline(time.Now().Add(2 * time.Second))
	err := writeMessage(c, MsgInvoke, seq, peer, attrs...)
	_ = c.SetWriteDeadline(time.Time{})
	m.wmu.Unlock()
	if err != nil {
		m.t.Fatalf("send invoke: %v", err)
	}
	return seq, peer
}

func (m *mockUbusd) nextSeq() uint16 {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextID++
	return uint16(m.nextID)
}

func (m *mockUbusd) waitReply(seq uint16, typ uint8, timeout time.Duration) *Message {
	m.t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case msg := <-m.replies:
			if msg.Seq == seq && msg.Type == typ {
				return msg
			}
		case <-deadline:
			m.t.Fatalf("no reply type %d for seq %d", typ, seq)
			return nil
		}
	}
}

func collectAdds(t *testing.T, m *mockUbusd, n int, timeout time.Duration) []addSeen {
	t.Helper()
	out := make([]addSeen, 0, n)
	deadline := time.After(timeout)
	for len(out) < n {
		select {
		case a := <-m.adds:
			out = append(out, a)
		case <-deadline:
			t.Fatalf("registrations: got %d of %d", len(out), n)
		}
	}
	return out
}

func testConfig(path string) Config {
	logger := logging.New(io.Discard, logging.LevelError)
	if testing.Verbose() {
		logger = logging.New(os.Stderr, logging.LevelDebug)
	}
	return Config{
		SocketPath:         path,
		Logger:             logger,
		DialTimeout:        time.Second,
		RequestTimeout:     time.Second,
		BackoffMin:         20 * time.Millisecond,
		BackoffMax:         50 * time.Millisecond,
		ShutdownGrace:      200 * time.Millisecond,
		HandlerConcurrency: 4,
	}
}

type testServer struct {
	srv     *Server
	cancel  context.CancelFunc
	done    chan error
	stopped chan struct{}
}

func startServer(t *testing.T, cfg Config) *testServer {
	t.Helper()
	srv, err := NewServer(cfg)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ts := &testServer{
		srv:     srv,
		cancel:  cancel,
		done:    make(chan error, 1),
		stopped: make(chan struct{}),
	}
	go func() {
		ts.done <- srv.Run(ctx)
		close(ts.stopped)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-ts.stopped:
		case <-time.After(5 * time.Second):
			t.Error("server did not stop")
		}
	})
	return ts
}

func TestServerRegistersAllObjects(t *testing.T) {
	m := newMockUbusd(t)
	startServer(t, testConfig(m.path))

	adds := collectAdds(t, m, 13, 5*time.Second)

	got := make(map[string]bool, len(adds))
	for _, a := range adds {
		got[a.path] = true
	}
	for _, obj := range Registry() {
		if !got[obj.Name] {
			t.Fatalf("object %q was not registered", obj.Name)
		}
	}

	// Сигнатура каждого объекта содержит ровно его методы.
	byPath := map[string]addSeen{}
	for _, a := range adds {
		byPath[a.path] = a
	}
	for _, obj := range Registry() {
		sig := byPath[obj.Name].sig
		parsed, err := parseMsgTable(sig)
		if err != nil {
			t.Fatalf("%s: signature is not a table: %v", obj.Name, err)
		}
		if len(parsed) != len(obj.Methods) {
			t.Fatalf("%s: signature has %d methods, want %d", obj.Name, len(parsed), len(obj.Methods))
		}
		for _, method := range obj.Methods {
			v, ok := parsed[method.Name]
			if !ok {
				t.Fatalf("%s: signature has no method %q", obj.Name, method.Name)
			}
			if v.typ != TypeTable {
				t.Fatalf("%s.%s: signature entry is not a table", obj.Name, method.Name)
			}
			if len(v.table) != len(method.Args) {
				t.Fatalf("%s.%s: signature args = %d, want %d", obj.Name, method.Name, len(v.table), len(method.Args))
			}
		}
	}
}

func TestServerDeniesProtectedCall(t *testing.T) {
	m := newMockUbusd(t)
	ts := startServer(t, testConfig(m.path))
	<-ts.srv.Ready()
	collectAdds(t, m, 13, 5*time.Second)

	data := &msgTable{}
	data.SetString(sidField, validTestSID)
	seq, _ := m.sendInvoke("vpnmanager", "status", data)

	reply := m.waitReply(seq, MsgData, 3*time.Second)
	payload, ok := reply.attr(AttrData)
	if !ok {
		t.Fatal("DATA reply has no DATA attribute")
	}
	tbl, err := parseMsgTable(payload)
	if err != nil {
		t.Fatalf("reply table: %v", err)
	}
	code, ok := tbl["code"].string()
	if !ok || code != CodeForbidden {
		t.Fatalf("reply code = %q ok=%t, want %q", code, ok, CodeForbidden)
	}

	statusMsg := m.waitReply(seq, MsgStatus, 3*time.Second)
	code32, ok := messageAttrUint32(statusMsg, AttrStatus)
	if !ok || int32(code32) != StatusOK {
		t.Fatalf("status = %d ok=%t", code32, ok)
	}
	if id, ok := messageAttrUint32(statusMsg, AttrObjID); !ok || id == 0 {
		t.Fatalf("status reply has no object id")
	}
}

func TestServerUnknownMethodReturnsStatus3(t *testing.T) {
	m := newMockUbusd(t)
	ts := startServer(t, testConfig(m.path))
	<-ts.srv.Ready()
	collectAdds(t, m, 13, 5*time.Second)

	data := &msgTable{}
	data.SetString(sidField, validTestSID)
	seq, _ := m.sendInvoke("vpnmanager", "nonexistent", data)

	statusMsg := m.waitReply(seq, MsgStatus, 3*time.Second)
	code, ok := messageAttrUint32(statusMsg, AttrStatus)
	if !ok || int32(code) != StatusMethodNotFound {
		t.Fatalf("status = %d ok=%t, want %d", code, ok, StatusMethodNotFound)
	}
}

func TestServerReconnectsAndReregisters(t *testing.T) {
	m := newMockUbusd(t)
	ts := startServer(t, testConfig(m.path))
	<-ts.srv.Ready()
	collectAdds(t, m, 13, 5*time.Second)

	m.closeActiveConn()

	// После переподключения объекты регистрируются заново.
	collectAdds(t, m, 13, 5*time.Second)
}

func TestServerRemovesObjectsOnShutdown(t *testing.T) {
	m := newMockUbusd(t)
	ts := startServer(t, testConfig(m.path))
	<-ts.srv.Ready()
	collectAdds(t, m, 13, 5*time.Second)

	ts.cancel()
	select {
	case err := <-ts.done:
		if err != nil {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after cancel")
	}

	removed := 0
	deadline := time.After(2 * time.Second)
	for removed < 13 {
		select {
		case <-m.removes:
			removed++
		case <-deadline:
			t.Fatalf("removed %d of 13 objects", removed)
		}
	}
}

func TestServerRejectsDoubleRegistration(t *testing.T) {
	m := newMockUbusd(t)
	srv, err := NewServer(testConfig(m.path))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	c, err := srv.connect(ctx)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer func() { _ = c.Close() }()
	collectAdds(t, m, 13, 5*time.Second)

	if err := c.registerObjects(ctx, srv.objects); !errors.Is(err, ErrAlreadyRegistered) {
		t.Fatalf("second registration error = %v, want ErrAlreadyRegistered", err)
	}
}

func TestServerLookupAndCallPrimitives(t *testing.T) {
	m := newMockUbusd(t)
	srv, err := NewServer(testConfig(m.path))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	c, err := srv.connect(ctx)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer func() { _ = c.Close() }()
	collectAdds(t, m, 13, 5*time.Second)

	id, err := c.Lookup(ctx, "session")
	if err != nil || id != 5000 {
		t.Fatalf("lookup = %d, %v", id, err)
	}

	msgs, status, err := c.Call(ctx, id, "access", (&msgTable{}).marshal())
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if status != StatusOK {
		t.Fatalf("call status = %d", status)
	}
	if len(msgs) != 1 {
		t.Fatalf("call returned %d data messages", len(msgs))
	}
	payload, ok := msgs[0].attr(AttrData)
	if !ok {
		t.Fatal("call reply has no DATA")
	}
	tbl, err := parseMsgTable(payload)
	if err != nil {
		t.Fatalf("call reply table: %v", err)
	}
	if v, ok := tbl["access"].boolValue(); !ok || !v {
		t.Fatalf("access = %t ok=%t", v, ok)
	}
}

func TestServerNoSIDInLogs(t *testing.T) {
	var logBuf bytes.Buffer
	m := newMockUbusd(t)
	cfg := testConfig(m.path)
	cfg.Logger = logging.New(&logBuf, logging.LevelInfo)
	ts := startServer(t, cfg)
	<-ts.srv.Ready()
	collectAdds(t, m, 13, 5*time.Second)

	data := &msgTable{}
	data.SetString(sidField, validTestSID)
	seq, _ := m.sendInvoke("vpnmanager", "status", data)
	reply := m.waitReply(seq, MsgData, 3*time.Second)
	if reply == nil {
		t.Fatal("no reply")
	}

	if out := logBuf.String(); bytes.Contains([]byte(out), []byte(validTestSID)) {
		t.Fatalf("full SID leaked into the log: %q", out)
	}
}

func makeMessage(t *testing.T, typ uint8, seq uint16, peer uint32, attrs ...[]byte) *Message {
	t.Helper()
	raw := buildMessage(t, typ, seq, peer, attrs...)
	msg, err := readMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("readMessage: %v", err)
	}
	return msg
}

func newPipeConn(t *testing.T) (*conn, net.Conn) {
	t.Helper()
	cfg := Config{
		Logger:             logging.New(io.Discard, logging.LevelError),
		RequestTimeout:     time.Second,
		HandlerConcurrency: 1,
	}
	local, remote := net.Pipe()
	t.Cleanup(func() { _ = remote.Close() })
	c := newConn(local, cfg, newDispatcher(DenyAuthorizer{}, cfg.Logger))
	t.Cleanup(func() { _ = c.Close() })
	return c, remote
}

func TestHandleInvokeWithoutMethod(t *testing.T) {
	c, remote := newPipeConn(t)
	msg := makeMessage(t, MsgInvoke, 7, 11, encodeBlobAttr(AttrObjID, encodeUint32(101)))

	go c.handleInvoke(context.Background(), msg)

	_ = remote.SetReadDeadline(time.Now().Add(2 * time.Second))
	reply, err := readMessage(remote)
	if err != nil {
		t.Fatalf("reply: %v", err)
	}
	code, ok := messageAttrUint32(reply, AttrStatus)
	if reply.Type != MsgStatus || !ok || int32(code) != StatusInvalidArgument {
		t.Fatalf("reply type=%d status=%d ok=%t, want STATUS %d", reply.Type, code, ok, StatusInvalidArgument)
	}
}

func TestHandleInvokeUnknownObject(t *testing.T) {
	c, remote := newPipeConn(t)
	data := &msgTable{}
	msg := makeMessage(t, MsgInvoke, 8, 11,
		encodeBlobAttr(AttrObjID, encodeUint32(999)),
		encodeBlobAttr(AttrMethod, []byte("status\x00")),
		encodeBlobAttr(AttrData, data.marshal()))

	go c.handleInvoke(context.Background(), msg)

	_ = remote.SetReadDeadline(time.Now().Add(2 * time.Second))
	reply, err := readMessage(remote)
	if err != nil {
		t.Fatalf("reply: %v", err)
	}
	code, ok := messageAttrUint32(reply, AttrStatus)
	if reply.Type != MsgStatus || !ok || int32(code) != StatusNotFound {
		t.Fatalf("reply type=%d status=%d ok=%t, want STATUS %d", reply.Type, code, ok, StatusNotFound)
	}
}

func TestNullLoggerDoesNotPanic(t *testing.T) {
	srv, err := NewServer(Config{SocketPath: "/nonexistent/ubus.sock"})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := srv.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
}
