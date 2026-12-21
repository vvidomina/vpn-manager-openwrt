package devices

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ObservationKind identifies how an observation was obtained.
type ObservationKind string

const (
	KindDHCP         ObservationKind = "dhcp_lease"
	KindNeighbor     ObservationKind = "neighbor"
	KindNeighborHint ObservationKind = "neighbor_hint"
	KindWiFi         ObservationKind = "wifi"
	KindFDB          ObservationKind = "bridge_fdb"
)

// Observation is one normalized observation from a discovery source. Fresh is
// true only for evidence that proves current presence: a REACHABLE neighbour or
// an associated, authorized Wi-Fi client. Dynamic bridge FDB entries age out
// after a kernel-dependent interval and are therefore supporting evidence only,
// never Fresh.
type Observation struct {
	MAC      string
	IP       string
	Hostname string
	Kind     ObservationKind
	Fresh    bool
}

// SourceResult is the bounded result of one read-only source query.
type SourceResult struct {
	Name         string
	Status       string
	Reason       string
	Observations []Observation
}

// Source is one read-only discovery source.
type Source interface {
	Name() string
	Collect(ctx context.Context) (SourceResult, error)
}

// Discovery is the sanitized discovery summary returned by list.
type Discovery struct {
	State        string         `json:"state"`
	MaxDevices   int            `json:"max_devices"`
	LimitReached bool           `json:"limit_reached"`
	LimitError   string         `json:"limit_error,omitempty"`
	Sources      []SourceStatus `json:"sources"`
}

// SourceStatus is the sanitized state of one source.
type SourceStatus struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

// Item is one device returned by the API.
type Item struct {
	MAC         string `json:"mac"`
	Label       string `json:"label"`
	DisplayName string `json:"display_name"`
	Hostname    string `json:"hostname,omitempty"`
	IP          string `json:"ip,omitempty"`
	Mode        Mode   `json:"mode"`
	Presence    string `json:"presence"`
	Section     string `json:"section"`
	Deletable   bool   `json:"deletable"`
}

// ListResult is the device list and its discovery summary.
type ListResult struct {
	Discovery Discovery `json:"discovery"`
	Items     []Item    `json:"items"`
}

// Assignment is the desired device state passed to Policy Manager.
type Assignment struct {
	MAC  string `json:"mac"`
	Mode Mode   `json:"mode"`
}

const sourceTimeout = 2 * time.Second
const outputLimit = 256 * 1024

// WiFiCaller is the read-only ubus call surface used by Wi-Fi discovery. The
// daemon adapts the existing pure-Go ubus caller to this interface.
type WiFiCaller interface {
	Call(ctx context.Context, object, method string, args map[string]any) (map[string]any, error)
}

// NewDefaultSources creates the production read-only source set for OpenWrt
// 25.12.6. The Wi-Fi source uses the existing pure-Go ubus caller.
func NewDefaultSources(wifiCaller func() WiFiCaller) []Source {
	return []Source{
		&DHCPLeasesSource{Path: "/tmp/dhcp.leases"},
		&NeighborsSource{IPPath: "/sbin/ip", BridgePath: "/sys/class/net/br-lan"},
		NewWiFiSource(wifiCaller),
		&BridgeFDBSource{BridgeBinary: "/sbin/bridge", BridgePath: "/sys/class/net/br-lan"},
	}
}

// ---- DHCP leases ----------------------------------------------------------

// DHCPLeasesSource reads /tmp/dhcp.leases. A lease is metadata and a hint; it
// never proves current presence.
type DHCPLeasesSource struct {
	Path string
}

func (*DHCPLeasesSource) Name() string { return "dhcp_leases" }

func (s *DHCPLeasesSource) Collect(ctx context.Context) (SourceResult, error) {
	res := SourceResult{Name: s.Name(), Status: SourceOK}
	path := s.Path
	if path == "" {
		path = "/tmp/dhcp.leases"
	}
	info, err := os.Lstat(path)
	if err != nil {
		return SourceResult{Name: s.Name(), Status: SourceUnavailable, Reason: "read_failed"}, nil
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return SourceResult{Name: s.Name(), Status: SourceUnavailable, Reason: "read_failed"}, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return SourceResult{Name: s.Name(), Status: SourceUnavailable, Reason: "read_failed"}, nil
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, outputLimit+1))
	if err != nil {
		return SourceResult{Name: s.Name(), Status: SourceUnavailable, Reason: "read_failed"}, nil
	}
	if len(data) > outputLimit {
		return SourceResult{Name: s.Name(), Status: SourceUnavailable, Reason: "size_limit"}, nil
	}
	if err := ctx.Err(); err != nil {
		return SourceResult{Name: s.Name(), Status: SourceUnavailable, Reason: "timeout"}, nil
	}
	obs := parseDHCPLeases(string(data))
	res.Observations = obs
	return res, nil
}

func parseDHCPLeases(text string) []Observation {
	out := make([]Observation, 0)
	seen := map[string]bool{}
	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 4 {
			continue
		}
		if _, err := strconv.ParseInt(fields[0], 10, 64); err != nil {
			continue
		}
		mac, err := CanonicalMAC(fields[1])
		if err != nil {
			continue
		}
		if _, ok := validIPv4(fields[2]); !ok {
			continue
		}
		host := normalizeDynamicHostname(fields[3])
		key := mac + "|" + fields[2] + "|" + host
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, Observation{
			MAC: mac, IP: strings.TrimSpace(fields[2]), Hostname: host,
			Kind: KindDHCP, Fresh: false,
		})
	}
	return out
}

// ---- Neighbour table ------------------------------------------------------

// NeighborsSource reads `ip neigh show` for LAN interfaces. Only a REACHABLE
// entry proves current presence; all other states are hints.
type NeighborsSource struct {
	IPPath     string
	BridgePath string
}

func (*NeighborsSource) Name() string { return "neighbors" }

func (s *NeighborsSource) Collect(ctx context.Context) (SourceResult, error) {
	name := s.Name()
	bridgePath := s.BridgePath
	if bridgePath == "" {
		bridgePath = "/sys/class/net/br-lan"
	}
	lanSet, ok := lanScope(bridgePath)
	if !ok {
		return SourceResult{Name: name, Status: SourceUnavailable, Reason: "lan_scope_unavailable"}, nil
	}
	ipPath := s.IPPath
	if ipPath == "" {
		ipPath = "/sbin/ip"
	}
	out, err := runBounded(ctx, ipPath, "neigh", "show")
	if err != nil {
		return SourceResult{Name: name, Status: SourceUnavailable, Reason: classifyExecError(ctx, err)}, nil
	}
	obs, err := parseNeighbors(string(out), lanSet)
	if err != nil {
		return SourceResult{Name: name, Status: SourceUnavailable, Reason: "parse_error"}, nil
	}
	return SourceResult{Name: name, Status: SourceOK, Observations: obs}, nil
}

func lanScope(bridgePath string) (map[string]bool, bool) {
	if !lanBridgeDir(bridgePath) {
		return nil, false
	}
	set := map[string]bool{"br-lan": true}
	entries, err := os.ReadDir(filepath.Join(bridgePath, "brif"))
	if err != nil {
		return nil, false
	}
	for _, e := range entries {
		if e.Name() != "" && e.Name() != "." && e.Name() != ".." {
			set[e.Name()] = true
		}
	}
	return set, true
}

func parseNeighbors(text string, lanSet map[string]bool) ([]Observation, error) {
	out := make([]Observation, 0)
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		dev, lladdr, state, ip := "", "", "", ""
		if _, ok := validIPv4(fields[0]); ok {
			ip = fields[0]
		}
		for i := 0; i < len(fields)-1; i++ {
			switch fields[i] {
			case "dev":
				dev = fields[i+1]
			case "lladdr":
				lladdr = fields[i+1]
			}
		}
		if len(fields) > 0 {
			state = strings.ToUpper(fields[len(fields)-1])
		}
		if dev == "" {
			return nil, errors.New("neighbor line has no device")
		}
		switch state {
		case "REACHABLE", "DELAY", "PROBE", "STALE", "PERMANENT", "NOARP", "FAILED", "INCOMPLETE":
		default:
			return nil, errors.New("neighbor line has unknown state")
		}
		if !lanSet[dev] {
			continue
		}
		if lladdr == "" {
			continue
		}
		mac, err := CanonicalMAC(lladdr)
		if err != nil {
			continue
		}
		if state == "FAILED" || state == "INCOMPLETE" {
			continue
		}
		kind := KindNeighborHint
		fresh := false
		if state == "REACHABLE" {
			kind = KindNeighbor
			fresh = true
		}
		key := mac + "|" + ip + "|" + string(kind)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, Observation{MAC: mac, IP: ip, Kind: kind, Fresh: fresh})
	}
	return out, nil
}

// ---- Bridge FDB -----------------------------------------------------------

// BridgeFDBSource reads optional `bridge fdb show` output. Dynamic FDB entries
// can remain until the bridge ageing timer expires; their existence is recent
// activity/supporting evidence only and is never treated as proof of current
// presence.
type BridgeFDBSource struct {
	BridgeBinary string
	BridgePath   string
}

func (*BridgeFDBSource) Name() string { return "bridge_fdb" }

func (s *BridgeFDBSource) Collect(ctx context.Context) (SourceResult, error) {
	name := s.Name()
	bridgePath := s.BridgePath
	if bridgePath == "" {
		bridgePath = "/sys/class/net/br-lan"
	}
	if !lanBridgeDir(bridgePath) {
		return SourceResult{Name: name, Status: SourceUnavailable, Reason: "lan_scope_unavailable"}, nil
	}
	binary := s.BridgeBinary
	if binary == "" {
		binary = "/sbin/bridge"
	}
	info, err := os.Stat(binary)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || info.Mode().IsDir() {
		return SourceResult{Name: name, Status: SourceNotInstalled, Reason: "optional_tool_absent"}, nil
	}
	out, err := runBounded(ctx, binary, "fdb", "show")
	if err != nil {
		return SourceResult{Name: name, Status: SourceUnavailable, Reason: classifyExecError(ctx, err)}, nil
	}
	obs, err := parseBridgeFDB(string(out))
	if err != nil {
		return SourceResult{Name: name, Status: SourceUnavailable, Reason: "parse_error"}, nil
	}
	return SourceResult{Name: name, Status: SourceOK, Observations: obs}, nil
}

func parseBridgeFDB(text string) ([]Observation, error) {
	out := make([]Observation, 0)
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		mac, err := CanonicalMAC(fields[0])
		if err != nil {
			// Real bridge output includes multicast/broadcast and malformed
			// rows. Invalid observations are discarded, not treated as a
			// source failure.
			continue
		}
		tokens := map[string]bool{}
		masterLAN := false
		for i := 1; i < len(fields); i++ {
			tokens[fields[i]] = true
			if fields[i] == "master" && i+1 < len(fields) && fields[i+1] == "br-lan" {
				masterLAN = true
			}
		}
		if !masterLAN || !tokens["dynamic"] {
			continue
		}
		if tokens["self"] || tokens["local"] || tokens["permanent"] || tokens["static"] || tokens["router"] {
			continue
		}
		if !seen[mac] {
			seen[mac] = true
			out = append(out, Observation{MAC: mac, Kind: KindFDB, Fresh: false})
		}
	}
	return out, nil
}

// lanBridgeDir follows the path like sysfs does: on OpenWrt
// /sys/class/net/br-lan is a symlink to the real bridge device directory.
func lanBridgeDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// ---- Wi-Fi ----------------------------------------------------------------

// WiFiSource reads hostapd get_clients and iwinfo assoclist through the
// existing pure-Go ubus caller. It never runs a shell or CLI iwinfo.
type WiFiSource struct {
	Caller func() WiFiCaller
	Sysfs  string
}

// NewWiFiSource creates the production Wi-Fi source.
func NewWiFiSource(caller func() WiFiCaller) *WiFiSource {
	return &WiFiSource{Caller: caller, Sysfs: "/sys/class/net"}
}

func (*WiFiSource) Name() string { return "wifi" }

func (s *WiFiSource) Collect(ctx context.Context) (SourceResult, error) {
	name := s.Name()
	var caller WiFiCaller
	if s.Caller != nil {
		caller = s.Caller()
	}
	if caller == nil {
		return SourceResult{Name: name, Status: SourceUnavailable, Reason: "ubus_unavailable"}, nil
	}
	ifaces := map[string]bool{}
	iwinfoDevicesOK := false
	if res, err := caller.Call(ctx, "iwinfo", "devices", nil); err == nil {
		iwinfoDevicesOK = true
		devices, _ := res["devices"].([]any)
		for _, v := range devices {
			if iface, ok := v.(string); ok && iface != "" {
				ifaces[iface] = true
			}
		}
	}
	for _, iface := range sysfsWirelessIfaces(s.Sysfs) {
		ifaces[iface] = true
	}
	names := make([]string, 0, len(ifaces))
	for iface := range ifaces {
		names = append(names, iface)
	}
	sort.Strings(names)

	hostapdClients := map[string]struct {
		assoc      bool
		authorized bool
		hasAuth    bool
	}{}
	hostapdSuccess := false
	assocSuccess := false
	iwinfoMACs := map[string]bool{}
	for _, iface := range names {
		hostapdOK := false
		assocOK := false
		if res, err := caller.Call(ctx, "hostapd."+iface, "get_clients", nil); err == nil {
			hostapdOK = true
			hostapdSuccess = true
			parseHostapdClients(res, hostapdClients)
		}
		if res, err := caller.Call(ctx, "iwinfo", "assoclist", map[string]any{"device": iface}); err == nil {
			assocOK = true
			assocSuccess = true
			parseIwinfoAssoc(res, iwinfoMACs)
		}
		// An interface whose both Wi-Fi calls fail is a partial source
		// failure: do not classify its clients offline from the other AP.
		if !hostapdOK && !assocOK {
			return SourceResult{Name: name, Status: SourceUnavailable, Reason: "call_failed"}, nil
		}
	}
	if len(names) > 0 && !hostapdSuccess && !assocSuccess {
		return SourceResult{Name: name, Status: SourceUnavailable, Reason: "call_failed"}, nil
	}
	if len(names) == 0 && !iwinfoDevicesOK {
		return SourceResult{Name: name, Status: SourceUnavailable, Reason: "call_failed"}, nil
	}

	out := make([]Observation, 0)
	seen := map[string]string{} // mac -> evidence class: fresh or hint
	for rawMAC, client := range hostapdClients {
		mac, err := CanonicalMAC(rawMAC)
		if err != nil {
			continue
		}
		if !client.assoc {
			continue
		}
		if client.hasAuth && !client.authorized {
			if _, exists := seen[mac]; !exists {
				seen[mac] = "hint"
			}
			continue
		}
		seen[mac] = "fresh"
	}
	for rawMAC := range iwinfoMACs {
		mac, err := CanonicalMAC(rawMAC)
		if err != nil {
			continue
		}
		if c, ok := hostapdClients[mac]; ok && c.hasAuth && !c.authorized {
			if _, exists := seen[mac]; !exists {
				seen[mac] = "hint"
			}
			continue
		}
		seen[mac] = "fresh"
	}
	macs := make([]string, 0, len(seen))
	for mac := range seen {
		macs = append(macs, mac)
	}
	sort.Strings(macs)
	for _, mac := range macs {
		out = append(out, Observation{MAC: mac, Kind: KindWiFi, Fresh: seen[mac] == "fresh"})
	}
	return SourceResult{Name: name, Status: SourceOK, Observations: out}, nil
}

func sysfsWirelessIfaces(root string) []string {
	if root == "" {
		root = "/sys/class/net"
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	out := make([]string, 0)
	for _, e := range entries {
		name := e.Name()
		if name == "" || strings.HasPrefix(name, "br-") || name == "lo" {
			continue
		}
		if _, err := os.Lstat(filepath.Join(root, name, "phy80211")); err == nil {
			out = append(out, name)
			continue
		}
		if _, err := os.Lstat(filepath.Join(root, name, "wireless")); err == nil {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func parseHostapdClients(res map[string]any, out map[string]struct {
	assoc      bool
	authorized bool
	hasAuth    bool
}) {
	clients := res
	if c, ok := res["clients"].(map[string]any); ok {
		clients = c
	}
	for rawMAC, rawClient := range clients {
		mac, err := CanonicalMAC(rawMAC)
		if err != nil {
			continue
		}
		cm, ok := rawClient.(map[string]any)
		if !ok {
			continue
		}
		assoc, _ := cm["assoc"].(bool)
		auth := true
		hasAuth := false
		if v, ok := cm["authorized"]; ok {
			if b, isBool := v.(bool); isBool {
				auth = b
				hasAuth = true
			}
		}
		out[mac] = struct {
			assoc      bool
			authorized bool
			hasAuth    bool
		}{assoc: assoc, authorized: auth, hasAuth: hasAuth}
	}
}

func parseIwinfoAssoc(res map[string]any, out map[string]bool) {
	items, _ := res["results"].([]any)
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if mac, ok := item["mac"].(string); ok {
			out[mac] = true
		}
	}
}

func runBounded(ctx context.Context, binary string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, binary, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(stdout, outputLimit+1))
	waitErr := cmd.Wait()
	if readErr != nil {
		return nil, readErr
	}
	if waitErr != nil {
		return nil, waitErr
	}
	if len(data) > outputLimit {
		return nil, errOutputTooLarge
	}
	return data, nil
}

var errOutputTooLarge = errors.New("command output exceeds limit")

func classifyExecError(ctx context.Context, err error) string {
	if ctx.Err() != nil {
		return "timeout"
	}
	if errors.Is(err, errOutputTooLarge) {
		return "size_limit"
	}
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		return "not_installed"
	}
	return "exec_failed"
}

// formatSourceReason keeps only a fixed sanitized short code.
func formatSourceReason(reason string) string {
	if reason == "" {
		return "unavailable"
	}
	for _, r := range reason {
		if (r < 'a' || r > 'z') && r != '_' {
			return "unavailable"
		}
	}
	if len(reason) > 40 {
		return "unavailable"
	}
	return fmt.Sprintf("%s", reason)
}
