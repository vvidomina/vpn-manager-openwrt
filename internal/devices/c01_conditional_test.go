package devices

import (
	"context"
	"testing"
)

func TestC01SetModeIfCurrentCompareBeforeRestore(t *testing.T) {
	ctx := context.Background()
	mac := "02:00:00:00:00:11"
	m, _ := newTestManager(t, fakeSource{name: "wifi", obs: []Observation{{MAC: mac, Kind: KindWiFi, Fresh: true}}})
	if _, err := m.List(ctx); err != nil {
		t.Fatalf("seed list: %v", err)
	}
	// Matching expected mode updates the record.
	item, matched, err := m.SetModeIfCurrent(ctx, mac, string(ModeFollow), string(ModeAlwaysDirect), Meta{Actor: "api"})
	if err != nil || !matched || item.Mode != ModeAlwaysDirect {
		t.Fatalf("SetModeIfCurrent = %+v matched=%v err=%v", item, matched, err)
	}
	// A stale expected mode is refused without overwriting the newer mode.
	item, matched, err = m.SetModeIfCurrent(ctx, mac, string(ModeFollow), string(ModeFollow), Meta{Actor: "api"})
	if err != nil || matched || item.Mode != ModeAlwaysDirect {
		t.Fatalf("stale SetModeIfCurrent = %+v matched=%v err=%v", item, matched, err)
	}
	// Missing record is reported as not matched, not as a write.
	_, matched, err = m.SetModeIfCurrent(ctx, "02:00:00:00:00:99", string(ModeFollow), string(ModeAlwaysDirect), Meta{Actor: "api"})
	if err != nil || matched {
		t.Fatalf("missing SetModeIfCurrent matched=%v err=%v", matched, err)
	}
	if _, matched, err = m.SetModeIfCurrent(ctx, "bad", string(ModeFollow), string(ModeAlwaysDirect), Meta{Actor: "api"}); err == nil || matched {
		t.Fatalf("invalid MAC accepted: matched=%v err=%v", matched, err)
	}
}
