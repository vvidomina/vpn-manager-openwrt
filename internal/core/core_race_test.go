package core

import (
	"context"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
)

func raceCore(t *testing.T) (*Core, *[]string) {
	t.Helper()
	cfg := config.Default()
	cfg.Intent = config.IntentDisabled
	st := state.NewStore()
	order := &[]string{}
	c := New(cfg, logging.New(io.Discard, logging.LevelError), st, WithStopTimeout(200*time.Millisecond))
	if err := c.Register(&fakeComp{name: "a", order: order}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := c.Register(&fakeComp{name: "b", order: order}); err != nil {
		t.Fatalf("register: %v", err)
	}
	return c, order
}

func TestConcurrentSetIntentAndDegrade(t *testing.T) {
	c, _ := raceCore(t)
	if err := c.Start(context.Background()); err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(func() { _ = c.Stop(context.Background()) })

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(2)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				_ = c.SetIntent(context.Background(), (g+i)%2 == 0)
			}
		}(g)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				_ = c.Degrade("DEGRADED/ENGINE_DOWN")
			}
		}()
	}
	wg.Wait()
}

func TestConcurrentSetIntentAndStop(t *testing.T) {
	c, _ := raceCore(t)
	if err := c.Start(context.Background()); err != nil {
		t.Fatalf("start: %v", err)
	}
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				_ = c.SetIntent(context.Background(), (g+i)%2 == 0)
			}
		}(g)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = c.Stop(context.Background())
	}()
	wg.Wait()
}

func TestConcurrentOnExitDegradeAndSetIntent(t *testing.T) {
	c, _ := raceCore(t)
	if err := c.Start(context.Background()); err != nil {
		t.Fatalf("start: %v", err)
	}
	defer func() { _ = c.Stop(context.Background()) }()
	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(2)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				_ = c.SetIntent(context.Background(), g%2 == 0)
			}
		}(g)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				// Models the ProcessManager OnExit callback.
				_ = c.Degrade("DEGRADED/ENGINE_DOWN: xray exited unexpectedly")
			}
		}()
	}
	wg.Wait()
}

func TestRepeatedLifecycleTransitionsUnderRace(t *testing.T) {
	c, _ := raceCore(t)
	for i := 0; i < 20; i++ {
		if err := c.Start(context.Background()); err != nil {
			t.Fatalf("start %d: %v", i, err)
		}
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			_ = c.SetIntent(context.Background(), true)
		}()
		go func() {
			defer wg.Done()
			_ = c.Degrade("DEGRADED/ENGINE_DOWN")
		}()
		wg.Wait()
		if err := c.Stop(context.Background()); err != nil {
			t.Fatalf("stop %d: %v", i, err)
		}
	}
}
