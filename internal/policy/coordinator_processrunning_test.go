package policy

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

const procRunningCoordPort = 18081

func TestCoordinatorStartupProcessRunningTransitionsToCapture(t *testing.T) {
	ctx := context.Background()
	b, _, _, l := newTestBackend(t)
	l.ready = true
	c := NewCoordinator(CoordinatorOptions{
		Backend:         b,
		Listener:        l,
		TProxyPort:      procRunningCoordPort,
		AlwaysDirect:    func(context.Context) ([]string, error) { return []string{"aa:bb:cc:dd:ee:ff"}, nil },
		WaitTimeout:     100 * time.Millisecond,
		WaitInterval:    time.Millisecond,
		ProcessRunning:  func(context.Context) (bool, error) { return true, nil },
		IntentEnabled:   func(context.Context) (bool, error) { return true, nil },
		DirectOnFailure: func(context.Context) (bool, error) { return false, nil },
	})
	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if c.mode != ModeCapture {
		t.Fatalf("mode = %q, want CAPTURE after ProcessRunning=true", c.mode)
	}
	if !c.Applied() {
		t.Fatal("interception must be applied")
	}
}

func TestCoordinatorStartupProcessRunningErrorPreservesFallback(t *testing.T) {
	ctx := context.Background()
	b, _, _, l := newTestBackend(t)
	l.ready = true
	procErr := errors.New("proc boom")
	c := NewCoordinator(CoordinatorOptions{
		Backend:         b,
		Listener:        l,
		TProxyPort:      procRunningCoordPort,
		AlwaysDirect:    func(context.Context) ([]string, error) { return []string{"aa:bb:cc:dd:ee:ff"}, nil },
		WaitTimeout:     100 * time.Millisecond,
		WaitInterval:    time.Millisecond,
		ProcessRunning:  func(context.Context) (bool, error) { return false, procErr },
		IntentEnabled:   func(context.Context) (bool, error) { return true, nil },
		DirectOnFailure: func(context.Context) (bool, error) { return false, nil },
	})
	err := c.Start(ctx)
	if err == nil || !strings.Contains(err.Error(), "proc boom") {
		t.Fatalf("expected proc error, got %v", err)
	}
	if c.mode != ModeBlock {
		t.Fatalf("fallback mode = %q, want BLOCK", c.mode)
	}
}

func TestCoordinatorStartupProcessStoppedKeepsFallback(t *testing.T) {
	ctx := context.Background()
	b, _, _, l := newTestBackend(t)
	l.ready = true
	c := NewCoordinator(CoordinatorOptions{
		Backend:         b,
		Listener:        l,
		TProxyPort:      procRunningCoordPort,
		AlwaysDirect:    func(context.Context) ([]string, error) { return []string{"aa:bb:cc:dd:ee:ff"}, nil },
		WaitTimeout:     100 * time.Millisecond,
		WaitInterval:    time.Millisecond,
		ProcessRunning:  func(context.Context) (bool, error) { return false, nil },
		IntentEnabled:   func(context.Context) (bool, error) { return true, nil },
		DirectOnFailure: func(context.Context) (bool, error) { return true, nil },
	})
	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if c.mode != ModeDirect {
		t.Fatalf("fallback mode = %q, want DIRECT", c.mode)
	}
	if !c.Applied() {
		t.Fatal("fallback must be applied")
	}
}
