package xray

import (
	"os"
	"strings"
	"testing"
)

func TestCommandEnvPinsXrayLocationAsset(t *testing.T) {
	t.Setenv("XRAY_LOCATION_ASSET", "/stale/location")
	m := &ProcessManager{assetsDir: "/var/lib/vpnmanager/geodata"}
	var found []string
	for _, kv := range m.commandEnv() {
		if strings.HasPrefix(kv, "XRAY_LOCATION_ASSET=") {
			found = append(found, kv)
		}
	}
	if len(found) != 1 || found[0] != "XRAY_LOCATION_ASSET=/var/lib/vpnmanager/geodata" {
		t.Fatalf("XRAY_LOCATION_ASSET entries = %v", found)
	}
	// Without an assets directory the inherited environment is preserved.
	plain := &ProcessManager{}
	env := plain.commandEnv()
	matched := false
	for _, kv := range env {
		if kv == "XRAY_LOCATION_ASSET=/stale/location" {
			matched = true
		}
	}
	if !matched {
		t.Fatal("empty assetsDir must not rewrite the child environment")
	}
	_ = os.Getenv("XRAY_LOCATION_ASSET")
}
