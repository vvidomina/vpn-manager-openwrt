package ubus

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// A missing ubusd must never close Ready: components that require the
// management API stay blocked until a complete registration succeeds.
func TestTask204ConnectionFailureDoesNotCloseReady(t *testing.T) {
	cfg := testConfig(filepath.Join(t.TempDir(), "missing-ubus.sock"))
	cfg.BackoffMin = 20 * time.Millisecond
	cfg.BackoffMax = 40 * time.Millisecond
	srv, err := NewServer(cfg)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Run(ctx) }()

	select {
	case <-srv.Ready():
		t.Fatal("Ready must not close without a ubusd connection")
	case <-time.After(150 * time.Millisecond):
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
	select {
	case <-srv.Ready():
		t.Fatal("Ready closed on a failed connection")
	default:
	}
}

// A rejected ADD_OBJECT must not close Ready, and the failed connection is
// closed before the reconnect attempt.
func TestTask204ObjectRegistrationRejectionPreventsReady(t *testing.T) {
	m := newMockUbusd(t)
	m.setAddHook(func(path string, index int) addAction {
		return addAction{status: StatusPermissionDenied}
	})
	ts := startServer(t, testConfig(m.path))

	select {
	case <-m.rejects:
	case <-time.After(2 * time.Second):
		t.Fatal("registration attempt was not rejected")
	}
	select {
	case <-ts.srv.Ready():
		t.Fatal("Ready closed although registration was rejected")
	default:
	}
	select {
	case <-m.closed:
	case <-time.After(2 * time.Second):
		t.Fatal("connection was not closed after rejected registration")
	}
	select {
	case <-ts.srv.Ready():
		t.Fatal("Ready closed after rejected registration")
	default:
	}
}

// A failure after some objects were registered must not close Ready or expose
// a usable partial object set.
func TestTask204PartialRegistrationPreventsReady(t *testing.T) {
	m := newMockUbusd(t)
	objects := Registry()
	rejectPath := objects[1].Name
	m.setAddHook(func(path string, index int) addAction {
		if path == rejectPath {
			return addAction{status: StatusPermissionDenied}
		}
		return addAction{}
	})
	ts := startServer(t, testConfig(m.path))

	var registered []string
	deadline := time.After(2 * time.Second)
	for rejected := false; !rejected; {
		select {
		case a := <-m.adds:
			if a.path == rejectPath {
				t.Fatalf("object %q was registered before rejection", rejectPath)
			}
			registered = append(registered, a.path)
		case path := <-m.rejects:
			if path != rejectPath {
				t.Fatalf("rejected %q, want %q", path, rejectPath)
			}
			rejected = true
		case <-deadline:
			t.Fatal("no partial registration failure was observed")
		}
	}
	if len(registered) == 0 || registered[0] != objects[0].Name {
		t.Fatalf("registered = %v, want %q before rejection", registered, objects[0].Name)
	}
	select {
	case <-ts.srv.Ready():
		t.Fatal("Ready closed after partial registration failure")
	default:
	}
	select {
	case <-m.closed:
	case <-time.After(2 * time.Second):
		t.Fatal("connection was not closed after partial registration failure")
	}
	select {
	case <-ts.srv.Ready():
		t.Fatal("Ready closed after partial registration failure")
	default:
	}
}

// A registration request that receives no reply times out without closing
// Ready; the connection is closed and the server does not report success.
func TestTask204RegistrationTimeoutDoesNotCloseReady(t *testing.T) {
	m := newMockUbusd(t)
	m.setAddHook(func(path string, index int) addAction {
		return addAction{silent: true}
	})
	cfg := testConfig(m.path)
	cfg.RequestTimeout = 100 * time.Millisecond
	cfg.BackoffMin = 20 * time.Millisecond
	cfg.BackoffMax = 40 * time.Millisecond
	ts := startServer(t, cfg)

	select {
	case <-m.attempts:
	case <-time.After(2 * time.Second):
		t.Fatal("no registration request reached ubusd")
	}
	select {
	case <-ts.srv.Ready():
		t.Fatal("Ready closed before a registration reply")
	default:
	}
	select {
	case <-m.closed:
	case <-time.After(2 * time.Second):
		t.Fatal("connection was not closed after the request timeout")
	}
	select {
	case <-ts.srv.Ready():
		t.Fatal("Ready closed after a timed-out registration request")
	default:
	}
}
