package ubus

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

// actorCaller — Caller с ответами session.get по конкретному SID. Разные
// ответы для конкурентных SID позволяют проверить, что идентичность не
// смешивается между запросами.
type actorCaller struct {
	mu     sync.Mutex
	msgs   map[string][]*Message
	errs   map[string]error
	status map[string]int32
	delay  time.Duration

	calls  []authRequest
	tables []map[string]msgValue
}

func newActorCaller() *actorCaller {
	return &actorCaller{
		msgs:   make(map[string][]*Message),
		errs:   make(map[string]error),
		status: make(map[string]int32),
	}
}

func (f *actorCaller) Lookup(_ context.Context, _ string) (uint32, error) {
	return 5000, nil
}

func (f *actorCaller) Call(ctx context.Context, objID uint32, method string, payload []byte) ([]*Message, int32, error) {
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
	f.calls = append(f.calls, req)
	f.tables = append(f.tables, table)
	delay := f.delay
	f.mu.Unlock()

	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		}
	}

	f.mu.Lock()
	callErr := f.errs[req.sid]
	status := f.status[req.sid]
	msgs := f.msgs[req.sid]
	f.mu.Unlock()

	if callErr != nil {
		return nil, 0, callErr
	}
	return msgs, status, nil
}

func (f *actorCaller) Caller() Caller { return f }

func (f *actorCaller) lastCall(t *testing.T) (authRequest, map[string]msgValue) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) == 0 {
		t.Fatal("session.get was not called")
	}
	return f.calls[len(f.calls)-1], f.tables[len(f.tables)-1]
}

func (f *actorCaller) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

// valuesReply строит ответ session.get: DATA с таблицей values.
func valuesReply(t *testing.T, fill func(values *msgTable)) *Message {
	t.Helper()
	outer := &msgTable{}
	fill(outer.SetTable("values"))
	return dataMessage(t, outer)
}

func TestTask69C11ActorUsernameFromSessionGet(t *testing.T) {
	f := newActorCaller()
	f.msgs[validTestSID] = []*Message{valuesReply(t, func(v *msgTable) {
		v.SetString("username", "alice")
	})}

	got := NewSessionAuthorizer(f).Actor(context.Background(), validTestSID)
	if got != "alice" {
		t.Fatalf("actor = %q, want alice", got)
	}

	req, table := f.lastCall(t)
	if req.method != sessionGetMethod {
		t.Fatalf("method = %q, want %q", req.method, sessionGetMethod)
	}
	if req.sid != validTestSID {
		t.Fatalf("session.get sid mismatch")
	}
	for _, field := range []string{"user", "username", "actor", "uid"} {
		if _, ok := table[field]; ok {
			t.Fatalf("session.get request must not contain identity field %q", field)
		}
	}
}

func TestTask69C11ActorFallbackWithoutUsername(t *testing.T) {
	f := newActorCaller()
	f.msgs[validTestSID] = []*Message{valuesReply(t, func(v *msgTable) {
		v.SetString("acl", "{}")
	})}

	got := NewSessionAuthorizer(f).Actor(context.Background(), validTestSID)
	if got != "sid:01234567" {
		t.Fatalf("actor = %q, want sid:01234567", got)
	}
	if got == validTestSID {
		t.Fatal("full SID leaked as actor")
	}
}

func TestTask69C11ActorFallbackEmptyValues(t *testing.T) {
	f := newActorCaller()
	f.msgs[validTestSID] = []*Message{valuesReply(t, func(*msgTable) {})}

	if got := NewSessionAuthorizer(f).Actor(context.Background(), validTestSID); got != "sid:01234567" {
		t.Fatalf("actor = %q, want sid:01234567", got)
	}
}

func TestTask69C11ActorFallbackEmptyUsername(t *testing.T) {
	f := newActorCaller()
	f.msgs[validTestSID] = []*Message{valuesReply(t, func(v *msgTable) {
		v.SetString("username", "")
	})}

	if got := NewSessionAuthorizer(f).Actor(context.Background(), validTestSID); got != "sid:01234567" {
		t.Fatalf("actor = %q, want sid:01234567", got)
	}
}

func TestTask69C11ActorFallbackWrongUsernameType(t *testing.T) {
	f := newActorCaller()
	f.msgs[validTestSID] = []*Message{valuesReply(t, func(v *msgTable) {
		v.SetBool("username", true)
	})}

	if got := NewSessionAuthorizer(f).Actor(context.Background(), validTestSID); got != "sid:01234567" {
		t.Fatalf("actor = %q, want sid:01234567", got)
	}
}

func TestTask69C11ActorFallbackOnCallError(t *testing.T) {
	f := newActorCaller()
	f.errs[validTestSID] = errors.New("boom")

	if got := NewSessionAuthorizer(f).Actor(context.Background(), validTestSID); got != "sid:01234567" {
		t.Fatalf("actor = %q, want sid:01234567", got)
	}
}

func TestTask69C11ActorFallbackOnRPCDStatus(t *testing.T) {
	f := newActorCaller()
	f.status[validTestSID] = StatusNotFound
	f.msgs[validTestSID] = []*Message{valuesReply(t, func(v *msgTable) {
		v.SetString("username", "alice")
	})}

	if got := NewSessionAuthorizer(f).Actor(context.Background(), validTestSID); got != "sid:01234567" {
		t.Fatalf("actor = %q, want sid:01234567", got)
	}
}

func TestTask69C11ActorFallbackOnBadReply(t *testing.T) {
	f := newActorCaller()
	f.msgs[validTestSID] = []*Message{brokenDataMessage(t)}

	if got := NewSessionAuthorizer(f).Actor(context.Background(), validTestSID); got != "sid:01234567" {
		t.Fatalf("actor = %q, want sid:01234567", got)
	}
}

func TestTask69C11ActorTimeoutHonoured(t *testing.T) {
	f := newActorCaller()
	f.delay = 3 * time.Second
	f.msgs[validTestSID] = []*Message{valuesReply(t, func(v *msgTable) {
		v.SetString("username", "alice")
	})}

	start := time.Now()
	got := NewSessionAuthorizer(f).Actor(context.Background(), validTestSID)
	elapsed := time.Since(start)

	if got != "sid:01234567" {
		t.Fatalf("actor = %q, want fallback", got)
	}
	if elapsed > 2500*time.Millisecond {
		t.Fatalf("timeout not honoured: %v", elapsed)
	}
}

func TestTask69C11ActorCapsLongerParentDeadline(t *testing.T) {
	f := newActorCaller()
	f.delay = 3 * time.Second
	f.msgs[validTestSID] = []*Message{valuesReply(t, func(v *msgTable) {
		v.SetString("username", "alice")
	})}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	start := time.Now()
	got := NewSessionAuthorizer(f).Actor(ctx, validTestSID)
	elapsed := time.Since(start)

	if got != "sid:01234567" {
		t.Fatalf("actor = %q, want fallback", got)
	}
	if elapsed > 2500*time.Millisecond {
		t.Fatalf("2 s cap not honoured for longer parent deadline: %v", elapsed)
	}
}

func TestTask69C11ActorInvalidSIDNoCall(t *testing.T) {
	f := newActorCaller()
	got := NewSessionAuthorizer(f).Actor(context.Background(), "NOT-A-SID")
	if got != "sid:<invalid>" {
		t.Fatalf("actor = %q, want sid:<invalid>", got)
	}
	if f.callCount() != 0 {
		t.Fatal("session.get must not be called for invalid SID")
	}
}

func TestTask69C11ActorNilProvider(t *testing.T) {
	var a *SessionAuthorizer
	if got := a.Actor(context.Background(), validTestSID); got != "sid:01234567" {
		t.Fatalf("actor = %q, want fallback", got)
	}
}

func TestTask69C11ActorConcurrentSIDsDoNotMix(t *testing.T) {
	const n = 32
	f := newActorCaller()
	want := make(map[string]string, n)
	for i := 0; i < n; i++ {
		sid := fmt.Sprintf("%032x", i+1)
		name := fmt.Sprintf("user-%02d", i)
		want[sid] = name
		f.msgs[sid] = []*Message{valuesReply(t, func(v *msgTable) {
			v.SetString("username", name)
		})}
	}

	a := NewSessionAuthorizer(f)
	var wg sync.WaitGroup
	errs := make(chan string, n)
	for sid, name := range want {
		wg.Add(1)
		go func(sid, name string) {
			defer wg.Done()
			if got := a.Actor(context.Background(), sid); got != name {
				errs <- fmt.Sprintf("sid:%.8s actor = %q, want %q", sid, got, name)
			}
		}(sid, name)
	}
	wg.Wait()
	close(errs)
	for msg := range errs {
		t.Error(msg)
	}
}

func TestTask69C11ActorRejectsUsernameOutsideValues(t *testing.T) {
	f := newActorCaller()
	outer := &msgTable{}
	outer.SetString("username", "bob")
	f.msgs[validTestSID] = []*Message{dataMessage(t, outer)}

	if got := NewSessionAuthorizer(f).Actor(context.Background(), validTestSID); got != "sid:01234567" {
		t.Fatalf("actor = %q, want fallback for username outside values", got)
	}
}
