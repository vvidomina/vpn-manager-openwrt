package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/geodata"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/subscriptions"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

// task259Process delegates production build/validate to the real ProcessManager
// and refuses to start or stop Xray. It records any accidental activation.
type task259Process struct {
	real    *xray.ProcessManager
	started bool
	stopped bool
}

func (p *task259Process) Build(ctx context.Context, cfg any) (xray.BuildResult, error) {
	return p.real.Build(ctx, cfg)
}

func (p *task259Process) Validate(ctx context.Context, body []byte) error {
	return p.real.Validate(ctx, body)
}

func (p *task259Process) Start(context.Context, []byte) (xray.Status, error) {
	p.started = true
	return xray.Status{}, fmt.Errorf("unexpected Xray start during configuration validation")
}

func (p *task259Process) Stop(context.Context) error {
	p.stopped = true
	return fmt.Errorf("unexpected Xray stop during configuration validation")
}

func (p *task259Process) Status(context.Context) (xray.Status, error) {
	return p.real.Status(context.Background())
}

// The payload is the saved model shape produced by the Profiles Builder. It
// uses only reserved example hostnames, documentation IP ranges and a
// synthetic test UUID.
const task259BuilderProfileJSON = `{
  "name": "Task 259 Representative Builder Profile",
  "mode": "selective",
  "default_action": "direct",
  "domain_strategy": "IPOnDemand",
  "rules": [
    {
      "id": "rule_ads",
      "action": "block",
      "exact_domains": ["track.ads.example", "banner.ads.example"],
      "domain_suffixes": ["ads.example"],
      "ports": [{"from": 443, "to": 443}, {"from": 8443, "to": 8444}]
    },
    {
      "id": "rule_video",
      "action": "proxy",
      "exact_domains": ["video.example", "stream.example"],
      "ips": ["10.0.0.0/8"],
      "geoip": {"dataset_id": "system_geoip", "category": "PRIVATE"},
      "ports": [{"from": 80, "to": 80}, {"from": 443, "to": 443}]
    },
    {
      "id": "rule_google",
      "action": "direct",
      "geosite": {"dataset_id": "system_geosite", "category": "GOOGLE"}
    }
  ]
}`

func TestTask259SavedBuilderProfileValidatedByPinnedXrayWithoutActivation(t *testing.T) {
	bin := strings.TrimSpace(os.Getenv("XRAY_HOST_TEST_BIN"))
	if bin == "" {
		t.Skip("XRAY_HOST_TEST_BIN is not set; Task 259 host Xray validation test skipped")
	}
	if st, err := os.Stat(bin); err != nil || st.IsDir() {
		t.Fatalf("XRAY_HOST_TEST_BIN %q is not executable file: %v", bin, err)
	}
	realAssets := strings.TrimSpace(os.Getenv("GEODATA_REAL_ASSETS_DIR"))
	if realAssets == "" {
		t.Skip("GEODATA_REAL_ASSETS_DIR is not set; Task 259 real asset validation test skipped")
	}
	ctx := context.Background()
	root := t.TempDir()
	store, err := storage.New(root)
	if err != nil {
		t.Fatalf("storage.New: %v", err)
	}
	if err := store.EnsureRoot(storage.DirMode); err != nil {
		t.Fatalf("EnsureRoot: %v", err)
	}
	assetsDir := filepath.Join(root, "usr", "share", "xray")
	for _, item := range []struct {
		source string
		kind   geodata.Kind
		id     string
	}{
		{"geoip.dat", geodata.KindGeoIP, profiles.DefaultGeoIPDatasetID},
		{"geosite.dat", geodata.KindGeoSite, profiles.DefaultGeoSiteDatasetID},
	} {
		data, readErr := os.ReadFile(filepath.Join(realAssets, item.source))
		if readErr != nil {
			t.Fatalf("read real %s: %v", item.source, readErr)
		}
		if err := os.MkdirAll(assetsDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(assetsDir, geodata.OwnedFileName(item.kind, item.id)), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	geoLib, err := geodata.New(geodata.Options{Store: store, Root: root, AssetsDir: assetsDir})
	if err != nil {
		t.Fatalf("geodata.New: %v", err)
	}
	if err := geoLib.Start(ctx); err != nil {
		t.Fatalf("geodata.Start: %v", err)
	}
	mgrs, err := profiles.New(profiles.Options{Store: store})
	if err != nil {
		t.Fatalf("profiles.New: %v", err)
	}
	if err := mgrs.Start(ctx); err != nil {
		t.Fatalf("profiles.Start: %v", err)
	}

	parsed, err := profiles.ParseProfileJSON([]byte(task259BuilderProfileJSON))
	if err != nil {
		t.Fatalf("ParseProfileJSON: %v", err)
	}
	saved, err := mgrs.Save(ctx, parsed, 0)
	if err != nil {
		t.Fatalf("profiles.Save: %v", err)
	}

	servers := []subscriptions.Server{{
		ID: "srv_representative", Name: "Representative server", Protocol: "vless",
		Host: "a.example", Port: 443, Transport: "tcp", Security: "none",
		UUID: "11111111-1111-4111-8111-111111111111", Enabled: true,
	}}
	cfg := config.Default()
	cfg.Intent = config.IntentDisabled
	cfg.ActiveProfileID = saved.ID
	body, err := config.Marshal(cfg)
	if err != nil {
		t.Fatalf("config.Marshal: %v", err)
	}
	if _, err := store.WriteAtomicOutcome(config.SettingsFileName, body, storage.FileMode); err != nil {
		t.Fatalf("write settings: %v", err)
	}
	settingsBefore, err := store.Read(config.SettingsFileName)
	if err != nil {
		t.Fatalf("read settings before: %v", err)
	}
	profilesBefore, err := store.Read("profiles.json")
	if err != nil {
		t.Fatalf("read profiles before: %v", err)
	}
	candidateBefore, err := store.Exists(config.CandidateFileName)
	if err != nil {
		t.Fatalf("candidate existence before: %v", err)
	}
	configArtifactBefore, err := store.Exists(ConfigFile)
	if err != nil {
		t.Fatalf("config artifact existence before: %v", err)
	}

	realProc := xray.NewProcessManager(xray.ProcessOptions{BinaryPath: bin, AssetsDir: assetsDir})
	spy := &task259Process{real: realProc}
	eng, err := New(Options{
		Store: store, Profiles: mgrs, Servers: &fakeServers{items: servers},
		Process: spy, GeoData: geoLib, AssetsDir: assetsDir,
		APIListen: "127.0.0.1:18085", ProbeURL: "http://127.0.0.1:1/generate_204",
		ProbeInterval: "300s",
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	view, err := eng.GetConfig(ctx)
	if err != nil {
		t.Fatalf("GetConfig: %v", err)
	}
	if view.Settings.ActiveProfileID != saved.ID {
		t.Fatalf("active profile = %q, want saved Builder profile %q", view.Settings.ActiveProfileID, saved.ID)
	}
	prepared, err := eng.PrepareCandidate(ctx, view.Settings)
	if err != nil {
		t.Fatalf("PrepareCandidate: %v", err)
	}
	if len(prepared.ConfigJSON) == 0 {
		t.Fatal("PrepareCandidate returned an empty configuration")
	}
	digest := sha256.Sum256(prepared.ConfigJSON)
	sum := hex.EncodeToString(digest[:])
	if !strings.EqualFold(prepared.Record.ConfigSHA256, sum) {
		t.Fatalf("record config hash %q does not match generated bytes %q", prepared.Record.ConfigSHA256, sum)
	}
	if prepared.Record.ProfileID != saved.ID {
		t.Fatalf("record profile = %q, want %q", prepared.Record.ProfileID, saved.ID)
	}

	// Material semantics: ordering, actions, combined matchers and domainStrategy.
	var doc struct {
		Routing struct {
			DomainStrategy string `json:"domainStrategy"`
			Rules          []struct {
				Domain      []string `json:"domain"`
				IP          []string `json:"ip"`
				Port        string   `json:"port"`
				OutboundTag string   `json:"outboundTag"`
				BalancerTag string   `json:"balancerTag"`
			} `json:"rules"`
		} `json:"routing"`
	}
	if err := json.Unmarshal(prepared.ConfigJSON, &doc); err != nil {
		t.Fatalf("decode generated config: %v", err)
	}
	if doc.Routing.DomainStrategy != profiles.StrategyIPOnDemand {
		t.Fatalf("domainStrategy = %q, want %q", doc.Routing.DomainStrategy, profiles.StrategyIPOnDemand)
	}
	if len(doc.Routing.Rules) != 4 {
		t.Fatalf("rules = %d, want 3 profile rules + catch-all", len(doc.Routing.Rules))
	}
	rule0 := doc.Routing.Rules[0]
	if rule0.OutboundTag != xray.BlackholeTag || len(rule0.Domain) != 2 || rule0.Port != "443,8443-8444" {
		t.Fatalf("first BLOCK rule mismatch: %+v", rule0)
	}
	// Exact domains are ANDed with the suffix family; the compiled intersection
	// keeps only the two exact domains (the suffix is not a separate OR branch).
	if !containsString(rule0.Domain, "full:track.ads.example") || !containsString(rule0.Domain, "full:banner.ads.example") {
		t.Fatalf("first rule domains mismatch: %v", rule0.Domain)
	}
	rule1 := doc.Routing.Rules[1]
	if rule1.BalancerTag != xray.BalancerTag || len(rule1.Domain) != 2 || len(rule1.IP) != 1 || rule1.IP[0] != "10.0.0.0/8" || rule1.Port != "80,443" {
		t.Fatalf("second PROXY rule mismatch: %+v", rule1)
	}
	rule2 := doc.Routing.Rules[2]
	if rule2.OutboundTag != xray.DirectTag || len(rule2.Domain) != 1 ||
		rule2.Domain[0] != "ext:ovpnmngr_geosite_system_geosite.dat:GOOGLE" {
		t.Fatalf("third DIRECT GeoSite rule mismatch: %+v", rule2)
	}
	if doc.Routing.Rules[3].OutboundTag != xray.DirectTag || len(doc.Routing.Rules[3].Domain) != 0 || len(doc.Routing.Rules[3].IP) != 0 {
		t.Fatalf("catch-all default DIRECT rule mismatch: %+v", doc.Routing.Rules[3])
	}

	// The same generated bytes must be accepted by the pinned binary's
	// non-activating test mode. Capture the output for the Task 259 report.
	directConfig := filepath.Join(t.TempDir(), "task259-generated.json")
	if err := os.WriteFile(directConfig, prepared.ConfigJSON, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, bin, "run", "-test", "-config", directConfig)
	cmd.Env = append(os.Environ(), "XRAY_LOCATION_ASSET="+assetsDir)
	out, outErr := cmd.CombinedOutput()
	validationOutput := strings.TrimSpace(string(out))
	if outErr != nil || !strings.Contains(validationOutput, "Configuration OK.") {
		t.Fatalf("pinned Xray rejected generated configuration: err=%v output=%s", outErr, validationOutput)
	}
	versionOut, versionErr := exec.CommandContext(ctx, bin, "version").CombinedOutput()
	if versionErr != nil {
		t.Fatalf("read pinned Xray version: %v output=%s", versionErr, strings.TrimSpace(string(versionOut)))
	}
	versionFirstLine := strings.SplitN(strings.TrimSpace(string(versionOut)), "\n", 2)[0]
	t.Logf("Task 259 validation: saved_profile=%s profile_revision=%d config_sha256=%s xray_version=%q validation_output=%q",
		saved.ID, saved.Revision, sum, versionFirstLine, validationOutput)

	// Non-activation and no side effects.
	if spy.started || spy.stopped {
		t.Fatalf("validation attempted activation: started=%t stopped=%t", spy.started, spy.stopped)
	}
	status, err := spy.Status(ctx)
	if err != nil || status.Running {
		t.Fatalf("Xray must not be running: status=%+v err=%v", status, err)
	}
	settingsAfter, err := store.Read(config.SettingsFileName)
	if err != nil {
		t.Fatalf("read settings after: %v", err)
	}
	if !bytes.Equal(settingsBefore, settingsAfter) {
		t.Fatal("PrepareCandidate changed persistent settings")
	}
	profilesAfter, err := store.Read("profiles.json")
	if err != nil {
		t.Fatalf("read profiles after: %v", err)
	}
	if !bytes.Equal(profilesBefore, profilesAfter) {
		t.Fatal("PrepareCandidate changed saved profiles")
	}
	candidateAfter, err := store.Exists(config.CandidateFileName)
	if err != nil || candidateAfter != candidateBefore {
		t.Fatalf("candidate file changed: before=%t after=%t err=%v", candidateBefore, candidateAfter, err)
	}
	configArtifactAfter, err := store.Exists(ConfigFile)
	if err != nil || configArtifactAfter != configArtifactBefore {
		t.Fatalf("persistent Xray configuration artifact changed: before=%t after=%t err=%v", configArtifactBefore, configArtifactAfter, err)
	}
	reloaded, found, err := config.Load(store, config.SettingsFileName)
	if err != nil || !found {
		t.Fatalf("reload settings after validation: found=%t err=%v", found, err)
	}
	if reloaded.Intent != config.IntentDisabled || reloaded.ActiveProfileID != saved.ID {
		t.Fatalf("VPN intent or active profile changed: intent=%q active=%q", reloaded.Intent, reloaded.ActiveProfileID)
	}
	if _, err := os.Stat(filepath.Join(root, "xray", "config.json")); !os.IsNotExist(err) {
		t.Fatalf("runtime config was written under persistent root: %v", err)
	}
}

func containsString(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}
