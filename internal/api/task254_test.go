package api

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/geodata"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func TestHAPPPendingGeoDataDistinguishesNotFoundFromOperationalError(t *testing.T) {
	svc, _, store, _ := realProfileService(t)
	ctx := context.Background()
	profile := profiles.Profile{ID: "prf_pending", Name: "Pending", Mode: profiles.ModeSelective,
		DefaultAction: profiles.ActionDirect, DomainStrategy: profiles.StrategyAsIs,
		Rules: []profiles.Rule{{ID: "r1", Action: profiles.ActionBlock,
			GeoSite: &profiles.GeoRef{DatasetID: "missing_dataset", Category: "youtube"}}}}

	// CodeNotFound is a genuinely missing/unregistered dataset and remains a
	// normal pending item.
	pending, err := svc.happPendingGeoData(ctx, profile)
	if err != nil {
		t.Fatalf("not-found pending error = %v", err)
	}
	if len(pending) != 1 {
		t.Fatalf("not-found pending items = %+v", pending)
	}
	item := pending[0].(map[string]any)
	if item["dataset_id"] != "missing_dataset" || item["available"] != false ||
		item["reason"] != "GeoData dataset is not registered in the shared library" {
		t.Fatalf("not-found pending item = %+v", item)
	}

	// A corrupt registry is an operational storage error, not a missing
	// dataset. It must propagate and must not be converted into pending state.
	registryPath := filepath.Join(store.Root(), geodata.RegistryFile)
	if err := os.WriteFile(registryPath, []byte("{broken"), 0o600); err != nil {
		t.Fatalf("corrupt test registry: %v", err)
	}
	if got, err := svc.happPendingGeoData(ctx, profile); err == nil || len(got) != 0 {
		t.Fatalf("operational error was converted into pending state: pending=%+v err=%v", got, err)
	} else if !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("operational pending error code = %v, want storage: %v", vmerrors.CodeOf(err), err)
	}
}
