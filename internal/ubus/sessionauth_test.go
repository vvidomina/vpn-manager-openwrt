package ubus

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
)

// authRequest — разобранный запрос session.access, полученный фейковым Caller.
type authRequest struct {
	objID    uint32
	method   string
	sid      string
	scope    string
	object   string
	function string
}

// fakeCaller — Caller без сокета: используется для матрицы исходов
// авторизации и для проверки точного содержимого запроса.
type fakeCaller struct {
	lookupErr error
	callErr   error
	status    int32
	msgs      []*Message
	delay     time.Duration

	mu       sync.Mutex
	lookups  []string
	requests []authRequest
}

func (f *fakeCaller) Lookup(_ context.Context, path string) (uint32, error) {
	f.mu.Lock()
	f.lookups = append(f.lookups, path)
	f.mu.Unlock()
	if f.lookupErr != nil {
		return 0, f.lookupErr
	}
	return 5000, nil
}

func (f *fakeCaller) Call(ctx context.Context, objID uint32, method string, payload []byte) ([]*Message, int32, error) {
	table, err := parseMsgTable(payload)
	if err != nil {
		return nil, 0, err
	}
	req := authRequest{objID: objID, method: method}
	req.sid, _ = table[sidField].string()
	req.scope, _ = table["scope"].string()
	req.object, _ = table["object"].string()
	req.function, _ = table["function"].string()

	f.mu.Lock()
	f.requests = append(f.requests, req)
	f.mu.Unlock()

	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		}
	}
	if f.callErr != nil {
		return nil, 0, f.callErr
	}
	return f.msgs, f.status, nil
}

// Caller делает fakeCaller одновременно провайдером: Authorizer получает его
// как текущее соединение.
func (f *fakeCaller) Caller() Caller { return f }

func (f *fakeCaller) lastRequest(t *testing.T) authRequest {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		t.Fatal("session.access was not called")
	}
	return f.requests[len(f.requests)-1]
}

func (f *fakeCaller) requestCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func boolTable(value bool) *msgTable {
	t := &msgTable{}
	t.SetBool("access", value)
	return t
}

func dataMessage(t *testing.T, table *msgTable) *Message {
	t.Helper()
	raw := buildMessage(t, MsgData, 1, 0,
		encodeBlobAttr(AttrObjID, encodeUint32(5000)),
		encodeBlobAttr(AttrData, table.marshal()))
	msg, err := readMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("readMessage: %v", err)
	}
	return msg
}

func brokenDataMessage(t *testing.T) *Message {
	t.Helper()
	raw := buildMessage(t, MsgData, 1, 0,
		encodeBlobAttr(AttrObjID, encodeUint32(5000)),
		encodeBlobAttr(AttrData, []byte{0, 0, 0, 0}))
	msg, err := readMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("readMessage: %v", err)
	}
	return msg
}

func stringAccessTable(value string) *msgTable {
	t := &msgTable{}
	t.SetString("access", value)
	return t
}

func TestSessionAuthorizerMatrix(t *testing.T) {
	allowMsg := dataMessage(t, boolTable(true))
	denyMsg := dataMessage(t, boolTable(false))

	cases := []struct {
		name       string
		configure  func(*fakeCaller)
		sid        string
		object     string
		method     string
		wantKind   DecisionKind
		wantReason string
		wantCall   bool
	}{
		{
			name:      "access_true",
			configure: func(f *fakeCaller) { f.msgs = []*Message{allowMsg} },
			sid:       validTestSID, object: "vpnmanager", method: "status",
			wantKind: DecisionAllow, wantCall: true,
		},
		{
			name:      "access_false",
			configure: func(f *fakeCaller) { f.msgs = []*Message{denyMsg} },
			sid:       validTestSID, object: "vpnmanager", method: "status",
			wantKind: DecisionDeny, wantReason: ReasonAccessDenied, wantCall: true,
		},
		{
			name:      "missing_access_field",
			configure: func(f *fakeCaller) { f.msgs = []*Message{dataMessage(t, &msgTable{})} },
			sid:       validTestSID, object: "vpnmanager", method: "status",
			wantKind: DecisionUnavailable, wantReason: ReasonBadReply, wantCall: true,
		},
		{
			name:      "access_not_bool",
			configure: func(f *fakeCaller) { f.msgs = []*Message{dataMessage(t, stringAccessTable("true"))} },
			sid:       validTestSID, object: "vpnmanager", method: "status",
			wantKind: DecisionUnavailable, wantReason: ReasonBadReply, wantCall: true,
		},
		{
			name:      "broken_data_payload",
			configure: func(f *fakeCaller) { f.msgs = []*Message{brokenDataMessage(t)} },
			sid:       validTestSID, object: "vpnmanager", method: "status",
			wantKind: DecisionUnavailable, wantReason: ReasonBadReply, wantCall: true,
		},
		{
			name: "contradictory_data_messages",
			configure: func(f *fakeCaller) {
				f.msgs = []*Message{allowMsg, dataMessage(t, boolTable(false))}
			},
			sid: validTestSID, object: "vpnmanager", method: "status",
			wantKind: DecisionUnavailable, wantReason: ReasonBadReply, wantCall: true,
		},
		{
			name:      "two_identical_data_messages",
			configure: func(f *fakeCaller) { f.msgs = []*Message{allowMsg, allowMsg} },
			sid:       validTestSID, object: "vpnmanager", method: "status",
			wantKind: DecisionUnavailable, wantReason: ReasonBadReply, wantCall: true,
		},
		{
			name:      "no_data_messages",
			configure: func(*fakeCaller) {},
			sid:       validTestSID, object: "vpnmanager", method: "status",
			wantKind: DecisionUnavailable, wantReason: ReasonBadReply, wantCall: true,
		},
		{
			name:      "status_2_missing_sid",
			configure: func(f *fakeCaller) { f.status = int32(StatusInvalidArgument) },
			sid:       validTestSID, object: "vpnmanager", method: "status",
			wantKind: DecisionDeny, wantReason: ReasonMalformedSID, wantCall: true,
		},
		{
			name:      "status_4_unknown_session",
			configure: func(f *fakeCaller) { f.status = int32(StatusNotFound) },
			sid:       validTestSID, object: "vpnmanager", method: "status",
			wantKind: DecisionDeny, wantReason: ReasonUnknownSession, wantCall: true,
		},
		{
			name:      "status_6_permission_denied",
			configure: func(f *fakeCaller) { f.status = 6 },
			sid:       validTestSID, object: "vpnmanager", method: "status",
			wantKind: DecisionUnavailable, wantReason: "rpcd_status_6", wantCall: true,
		},
		{
			name:      "lookup_error",
			configure: func(f *fakeCaller) { f.lookupErr = errors.New("no session object") },
			sid:       validTestSID, object: "vpnmanager", method: "status",
			wantKind: DecisionUnavailable, wantReason: ReasonLookupFailed,
		},
		{
			name:      "call_error",
			configure: func(f *fakeCaller) { f.callErr = errors.New("connection lost") },
			sid:       validTestSID, object: "vpnmanager", method: "status",
			wantKind: DecisionUnavailable, wantReason: ReasonCallFailed, wantCall: true,
		},
		{
			name:      "malformed_sid",
			configure: func(*fakeCaller) {},
			sid:       strings.ToUpper(validTestSID), object: "vpnmanager", method: "status",
			wantKind: DecisionDeny, wantReason: ReasonSIDInvalid,
		},
		{
			name:      "short_sid",
			configure: func(*fakeCaller) {},
			sid:       "0123456789abcdef", object: "vpnmanager", method: "status",
			wantKind: DecisionDeny, wantReason: ReasonSIDInvalid,
		},
		{
			name:      "empty_sid",
			configure: func(*fakeCaller) {},
			sid:       "", object: "vpnmanager", method: "status",
			wantKind: DecisionDeny, wantReason: ReasonSIDInvalid,
		},
		{
			name:      "empty_object",
			configure: func(*fakeCaller) {},
			sid:       validTestSID, object: "", method: "status",
			wantKind: DecisionDeny, wantReason: ReasonEmptyTarget,
		},
		{
			name:      "empty_method",
			configure: func(*fakeCaller) {},
			sid:       validTestSID, object: "vpnmanager", method: "",
			wantKind: DecisionDeny, wantReason: ReasonEmptyTarget,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeCaller{}
			tc.configure(f)
			a := NewSessionAuthorizer(f)

			got := a.Authorize(context.Background(), tc.sid, tc.object, tc.method)

			if got.Kind != tc.wantKind {
				t.Fatalf("kind = %s, want %s", got.Kind, tc.wantKind)
			}
			if tc.wantReason != "" && got.Reason != tc.wantReason {
				t.Fatalf("reason = %q, want %q", got.Reason, tc.wantReason)
			}
			if called := f.requestCount() > 0; called != tc.wantCall {
				t.Fatalf("session.access called = %t, want %t", called, tc.wantCall)
			}
			if tc.wantCall {
				req := f.lastRequest(t)
				if req.objID != 5000 || req.method != "access" {
					t.Fatalf("call = (%d,%q), want (5000,access)", req.objID, req.method)
				}
				if req.sid != tc.sid || req.scope != "ubus" ||
					req.object != tc.object || req.function != tc.method {
					t.Fatalf("payload = %+v, want sid=%q scope=ubus object=%q function=%q",
						req, tc.sid, tc.object, tc.method)
				}
			}
		})
	}
}

func TestSessionAuthorizerNilProvider(t *testing.T) {
	for name, a := range map[string]*SessionAuthorizer{
		"nil_authorizer":   nil,
		"empty_authorizer": {},
	} {
		t.Run(name, func(t *testing.T) {
			got := a.Authorize(context.Background(), validTestSID, "vpnmanager", "status")
			if got.Kind != DecisionUnavailable || got.Reason != ReasonRPCDUnavailable {
				t.Fatalf("decision = %+v, want unavailable/%s", got, ReasonRPCDUnavailable)
			}
		})
	}
}

func TestSessionAuthorizerNoCallerDenies(t *testing.T) {
	a := NewSessionAuthorizer(staticProvider{c: nil})
	got := a.Authorize(context.Background(), validTestSID, "vpnmanager", "status")
	if got.Kind != DecisionUnavailable || got.Reason != ReasonRPCDUnavailable {
		t.Fatalf("decision = %+v, want unavailable/%s", got, ReasonRPCDUnavailable)
	}
}

func TestSessionAuthorizerHonoursDeadline(t *testing.T) {
	f := &fakeCaller{delay: 2 * time.Second, msgs: []*Message{dataMessage(t, boolTable(true))}}
	a := NewSessionAuthorizer(f)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	got := a.Authorize(ctx, validTestSID, "vpnmanager", "status")
	elapsed := time.Since(start)

	if got.Kind != DecisionUnavailable || got.Reason != ReasonCallFailed {
		t.Fatalf("decision = %+v, want unavailable/%s", got, ReasonCallFailed)
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("authorizer ignored the deadline: %s", elapsed)
	}
}

func TestSessionAuthorizerTimeoutConstant(t *testing.T) {
	if AuthorizeTimeout != 2*time.Second {
		t.Fatalf("AuthorizeTimeout = %s, want 2s", AuthorizeTimeout)
	}
}

// staticProvider отдаёт фиксированный Caller.
type staticProvider struct{ c Caller }

func (p staticProvider) Caller() Caller { return p.c }

// safeBuffer — журнал, безопасный для чтения из теста при работающем сервере.
type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// e3Harness — сервер с mock ubusd и авторизатором, подключённым как в main.
type e3Harness struct {
	mock   *mockUbusd
	srv    *Server
	disp   *Dispatcher
	logBuf *safeBuffer
}

func newE3Harness(t *testing.T) *e3Harness {
	t.Helper()
	m := newMockUbusd(t)
	logBuf := &safeBuffer{}
	cfg := testConfig(m.path)
	cfg.Logger = logging.New(logBuf, logging.LevelDebug)

	ts := startServer(t, cfg)
	srv := ts.srv
	srv.SetAuthorizer(NewSessionAuthorizer(srv))

	select {
	case <-srv.Ready():
	case <-time.After(5 * time.Second):
		t.Fatal("server did not become ready")
	}
	return &e3Harness{mock: m, srv: srv, disp: srv.Dispatcher(), logBuf: logBuf}
}

func setArgValue(tbl *msgTable, a Arg) {
	switch a.Type {
	case TypeString:
		tbl.SetString(a.Name, "value")
	case TypeInt32:
		tbl.SetInt32(a.Name, 1)
	case TypeBool:
		tbl.SetBool(a.Name, true)
	case TypeTable:
		nested := tbl.SetTable(a.Name)
		nested.SetString("key", "value")
	case TypeArray:
		tbl.SetArray(a.Name).AddString("value")
	default:
		tbl.SetString(a.Name, "value")
	}
}

func findObject(t *testing.T, name string) Object {
	t.Helper()
	for _, o := range Registry() {
		if o.Name == name {
			return o
		}
	}
	t.Fatalf("object %q is not in the registry", name)
	return Object{}
}

// dispatchCall проходит полный путь Handle: объект, метод, формат, SID,
// SessionAuthorizer и заглушка. sid == "" означает отсутствующее поле.
func dispatchCall(t *testing.T, d *Dispatcher, object, method, sid string) *Reply {
	t.Helper()
	obj := findObject(t, object)
	m, ok := obj.FindMethod(method)
	if !ok {
		t.Fatalf("method %s.%s is not in the registry", object, method)
	}
	tbl := &msgTable{}
	for _, a := range m.Args {
		setArgValue(tbl, a)
	}
	if sid != "" {
		tbl.SetString(sidField, sid)
	}
	data, err := parseMsgTable(tbl.marshal())
	if err != nil {
		t.Fatalf("invoke data: %v", err)
	}
	return d.Handle(context.Background(), obj, Invoke{Method: method, Data: data, HasData: true})
}

func replyCode(t *testing.T, r *Reply) string {
	t.Helper()
	if r == nil {
		t.Fatal("nil reply")
	}
	if r.IsStatus {
		t.Fatalf("unexpected transport status %d", r.Status)
	}
	tbl, err := parseMsgTable(r.Data.marshal())
	if err != nil {
		t.Fatalf("reply table: %v", err)
	}
	v, ok := tbl["code"]
	if !ok {
		t.Fatal("reply has no code field")
	}
	code, ok := v.string()
	if !ok {
		t.Fatal("reply code is not a string")
	}
	return code
}

func allowHandler(check func(mockInvoke)) func(mockInvoke) ([]*msgTable, int32) {
	return func(inv mockInvoke) ([]*msgTable, int32) {
		if check != nil {
			check(inv)
		}
		return []*msgTable{boolTable(true)}, StatusOK
	}
}

func TestSessionAccessAllowReachesStub(t *testing.T) {
	h := newE3Harness(t)
	h.mock.setInvoke(allowHandler(nil), false)

	r := dispatchCall(t, h.disp, "vpnmanager", "status", validTestSID)
	if code := replyCode(t, r); code != CodeUnsupported {
		t.Fatalf("code = %q, want %q", code, CodeUnsupported)
	}

	select {
	case inv := <-h.mock.calls:
		if inv.Object != "session" || inv.Method != "access" {
			t.Fatalf("rpcd saw %s.%s, want session.access", inv.Object, inv.Method)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("session.access was not sent to ubusd")
	}
}

func TestSessionAccessDeniedReturnsForbidden(t *testing.T) {
	h := newE3Harness(t)
	h.mock.setInvoke(func(mockInvoke) ([]*msgTable, int32) {
		return []*msgTable{boolTable(false)}, StatusOK
	}, false)

	r := dispatchCall(t, h.disp, "vpnmanager", "status", validTestSID)
	if code := replyCode(t, r); code != CodeForbidden {
		t.Fatalf("code = %q, want %q", code, CodeForbidden)
	}
	if !strings.Contains(h.logBuf.String(), ReasonAccessDenied) {
		t.Fatalf("log does not contain %q", ReasonAccessDenied)
	}
}

func TestSessionAccessUnknownSessionStatus4(t *testing.T) {
	h := newE3Harness(t)
	h.mock.setInvoke(func(mockInvoke) ([]*msgTable, int32) {
		return nil, int32(StatusNotFound)
	}, false)

	r := dispatchCall(t, h.disp, "vpnmanager", "status", validTestSID)
	if code := replyCode(t, r); code != CodeForbidden {
		t.Fatalf("code = %q, want %q", code, CodeForbidden)
	}
}

func TestSessionAccessRPCDErrorStatus(t *testing.T) {
	h := newE3Harness(t)
	h.mock.setInvoke(func(mockInvoke) ([]*msgTable, int32) {
		return nil, int32(StatusParseError)
	}, false)

	r := dispatchCall(t, h.disp, "vpnmanager", "status", validTestSID)
	if code := replyCode(t, r); code != CodeForbidden {
		t.Fatalf("code = %q, want %q", code, CodeForbidden)
	}
}

func TestSessionAccessBadReplyDenies(t *testing.T) {
	cases := map[string]func() ([]*msgTable, int32){
		"missing_access": func() ([]*msgTable, int32) { return []*msgTable{{}}, StatusOK },
		"wrong_type": func() ([]*msgTable, int32) {
			return []*msgTable{stringAccessTable("true")}, StatusOK
		},
		"no_data": func() ([]*msgTable, int32) { return nil, StatusOK },
	}
	for name, mk := range cases {
		t.Run(name, func(t *testing.T) {
			h := newE3Harness(t)
			h.mock.setInvoke(func(mockInvoke) ([]*msgTable, int32) { return mk() }, false)
			r := dispatchCall(t, h.disp, "vpnmanager", "status", validTestSID)
			if code := replyCode(t, r); code != CodeForbidden {
				t.Fatalf("code = %q, want %q", code, CodeForbidden)
			}
		})
	}
}

func TestSessionAccessInvalidSIDSkipsRPCD(t *testing.T) {
	h := newE3Harness(t)

	for name, sid := range map[string]string{
		"uppercase": strings.ToUpper(validTestSID),
		"short":     "0123456789abcdef",
		"nonhex":    strings.Repeat("g", 32),
	} {
		t.Run(name, func(t *testing.T) {
			r := dispatchCall(t, h.disp, "vpnmanager", "status", sid)
			if code := replyCode(t, r); code != CodeForbidden {
				t.Fatalf("code = %q, want %q", code, CodeForbidden)
			}
		})
	}

	select {
	case inv := <-h.mock.calls:
		t.Fatalf("rpcd was called for an invalid SID: %s.%s", inv.Object, inv.Method)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestSessionAccessTimeoutDenies(t *testing.T) {
	h := newE3Harness(t)
	h.mock.setInvoke(func(mockInvoke) ([]*msgTable, int32) {
		time.Sleep(3 * time.Second)
		return []*msgTable{boolTable(true)}, StatusOK
	}, false)

	start := time.Now()
	r := dispatchCall(t, h.disp, "vpnmanager", "status", validTestSID)
	elapsed := time.Since(start)

	if code := replyCode(t, r); code != CodeForbidden {
		t.Fatalf("code = %q, want %q", code, CodeForbidden)
	}
	if elapsed < AuthorizeTimeout-200*time.Millisecond || elapsed > 3*time.Second {
		t.Fatalf("authorization took %s, want about %s", elapsed, AuthorizeTimeout)
	}
}

func TestSessionAccessDisconnectedDenies(t *testing.T) {
	h := newE3Harness(t)
	h.mock.setInvoke(allowHandler(nil), false)

	// ubusd недоступен полностью: соединение закрыто и новые не принимаются.
	h.mock.closeActiveConn()
	h.mock.closeListener()
	waitFor(t, 3*time.Second, func() bool { return h.srv.Caller() == nil })

	r := dispatchCall(t, h.disp, "vpnmanager", "status", validTestSID)
	if code := replyCode(t, r); code != CodeForbidden {
		t.Fatalf("code = %q, want %q", code, CodeForbidden)
	}
}

func TestSessionAccessReconnectRestoresAuthorization(t *testing.T) {
	h := newE3Harness(t)
	h.mock.setInvoke(allowHandler(nil), false)

	// Проверка до разрыва.
	if code := replyCode(t, dispatchCall(t, h.disp, "vpnmanager", "status", validTestSID)); code != CodeUnsupported {
		t.Fatalf("before reconnect code = %q, want %q", code, CodeUnsupported)
	}

	// Сразу после разрыва авторизация обязана отказывать: rpcd недоступен.
	h.mock.closeActiveConn()
	denied := 0
	for i := 0; i < 3; i++ {
		if code := replyCode(t, dispatchCall(t, h.disp, "vpnmanager", "status", validTestSID)); code == CodeForbidden {
			denied++
		}
	}
	if denied == 0 {
		t.Fatal("no authorization was denied while ubusd was unavailable")
	}

	// После переподключения объекты регистрируются заново, авторизация работает.
	waitFor(t, 5*time.Second, func() bool {
		return replyCode(t, dispatchCall(t, h.disp, "vpnmanager", "status", validTestSID)) == CodeUnsupported
	})
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition was not met in time")
}

func TestSessionAccessAllRegistryMethods(t *testing.T) {
	h := newE3Harness(t)

	type pair struct{ object, method string }
	var want []pair
	for _, o := range Registry() {
		for _, m := range o.Methods {
			want = append(want, pair{o.Name, m.Name})
		}
	}
	if len(want) != 48 {
		t.Fatalf("registry has %d methods, want 48", len(want))
	}

	h.mock.setInvoke(allowHandler(nil), false)
	for _, p := range want {
		r := dispatchCall(t, h.disp, p.object, p.method, validTestSID)
		if code := replyCode(t, r); code != CodeUnsupported {
			t.Fatalf("%s.%s: code = %q, want %q", p.object, p.method, code, CodeUnsupported)
		}
	}

	for _, p := range want {
		var inv mockInvoke
		select {
		case inv = <-h.mock.calls:
		case <-time.After(2 * time.Second):
			t.Fatalf("%s.%s: session.access was not sent", p.object, p.method)
		}
		if inv.Object != "session" || inv.Method != "access" {
			t.Fatalf("%s.%s: rpcd saw %s.%s", p.object, p.method, inv.Object, inv.Method)
		}
		object, _ := inv.Data["object"].string()
		function, _ := inv.Data["function"].string()
		scope, _ := inv.Data["scope"].string()
		sid, _ := inv.Data[sidField].string()
		if object != p.object || function != p.method {
			t.Fatalf("%s.%s: session.access got object=%q function=%q", p.object, p.method, object, function)
		}
		if scope != "ubus" || sid != validTestSID {
			t.Fatalf("%s.%s: scope=%q sid match=%t", p.object, p.method, scope, sid == validTestSID)
		}
	}
}

func TestSessionAccessConcurrentCallsDoNotMix(t *testing.T) {
	h := newE3Harness(t)

	// Чётные индексы разрешены, нечётные — нет. Задержка зависит от индекса,
	// поэтому ответы приходят не в порядке запросов.
	h.mock.setInvoke(func(inv mockInvoke) ([]*msgTable, int32) {
		sid, _ := inv.Data[sidField].string()
		var idx int
		if _, err := fmt.Sscanf(sid[24:], "%08x", &idx); err != nil {
			return []*msgTable{boolTable(false)}, StatusOK
		}
		time.Sleep(time.Duration(idx%5) * 3 * time.Millisecond)
		return []*msgTable{boolTable(idx%2 == 0)}, StatusOK
	}, true)

	const n = 40
	var wg sync.WaitGroup
	errs := make(chan error, n)

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sid := fmt.Sprintf("%024x%08x", 0, i)
			r := dispatchCall(t, h.disp, "vpnmanager", "status", sid)
			code := replyCode(t, r)
			want := CodeUnsupported
			if i%2 != 0 {
				want = CodeForbidden
			}
			if code != want {
				errs <- fmt.Errorf("call %d: code = %q, want %q", i, code, want)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestSessionAccessLogsRedactedSID(t *testing.T) {
	h := newE3Harness(t)
	h.mock.setInvoke(func(mockInvoke) ([]*msgTable, int32) {
		return []*msgTable{boolTable(false)}, StatusOK
	}, false)

	dispatchCall(t, h.disp, "vpnmanager", "status", validTestSID)

	out := h.logBuf.String()
	if strings.Contains(out, validTestSID) {
		t.Fatalf("full SID leaked into the log: %q", out)
	}
	if !strings.Contains(out, "sid:01234567") {
		t.Fatalf("log does not contain the redacted SID: %q", out)
	}
}
