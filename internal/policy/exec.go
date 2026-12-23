package policy

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Command is a single argv-based command. No shell is involved.
type Command struct {
	Name  string
	Args  []string
	Stdin []byte
}

// Runner is the narrow command execution seam used by the kernel backend.
type Runner interface {
	LookPath(name string) (string, error)
	Run(ctx context.Context, cmd Command) (stdout, stderr []byte, err error)
}

// ExecRunner executes commands directly without shell interpolation.
type ExecRunner struct{}

// LookPath resolves a required tool.
func (ExecRunner) LookPath(name string) (string, error) { return exec.LookPath(name) }

// Run executes one argv-based command and returns stdout/stderr separately.
func (ExecRunner) Run(ctx context.Context, spec Command) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, spec.Name, spec.Args...)
	if len(spec.Stdin) > 0 {
		cmd.Stdin = bytes.NewReader(spec.Stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

// HostProbe is the narrow platform capability seam. The production probe only
// reads existing kernel/OpenWrt state; it never changes sysctls, modules,
// Flow Offload or firewall configuration.
type HostProbe interface {
	InterfaceInfo(name string) (exists bool, isBridge bool, err error)
	TProxyModule() (loaded bool, available bool, err error)
	BridgeNetfilter() (present bool, enabled bool, err error)
	FlowOffloadConfig() (software bool, hardware bool, err error)
}

// OSProbe reads platform state from sysfs, procfs and /etc/config/firewall.
type OSProbe struct{}

func pathExists(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) {
		return false, nil
	}
	return false, err
}

func safeIfaceName(name string) bool {
	if name == "" || name == "." || name == ".." || len(name) > 15 {
		return false
	}
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.' {
			continue
		}
		return false
	}
	return true
}

// InterfaceInfo reports whether a Linux interface exists and is a bridge.
// It uses net.Interfaces (netns-aware) and sysfs, with an iproute2 detail
// fallback when sysfs is mounted for a different network namespace.
func (OSProbe) InterfaceInfo(name string) (bool, bool, error) {
	if !safeIfaceName(name) {
		return false, false, fmt.Errorf("invalid interface name %q", name)
	}
	if _, err := net.InterfaceByName(name); err != nil {
		if errors.Is(err, os.ErrNotExist) || strings.Contains(strings.ToLower(err.Error()), "no such device") || strings.Contains(strings.ToLower(err.Error()), "no such file") {
			return false, false, nil
		}
		return false, false, err
	}
	base := "/sys/class/net/" + name
	sysfsExists, err := pathExists(base)
	if err != nil {
		return true, false, err
	}
	if sysfsExists {
		bridge, err := pathExists(base + "/bridge")
		if err != nil {
			return true, false, err
		}
		return true, bridge, nil
	}
	out, err := exec.Command("ip", "-d", "link", "show", "dev", name).CombinedOutput()
	if err != nil {
		return true, false, fmt.Errorf("detect bridge kind for %s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "bridge" || strings.HasPrefix(line, "bridge ") {
			return true, true, nil
		}
	}
	return true, false, nil
}

// TProxyModule reports whether nft_tproxy/nf_tproxy_ipv4 are loaded or
// available in the running kernel's module tree.
func (OSProbe) TProxyModule() (bool, bool, error) {
	loaded1, err := pathExists("/sys/module/nft_tproxy")
	if err != nil {
		return false, false, err
	}
	loaded2, err := pathExists("/sys/module/nf_tproxy_ipv4")
	if err != nil {
		return false, false, err
	}
	loaded := loaded1 && loaded2
	if loaded {
		return true, true, nil
	}
	relBytes, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return false, false, err
	}
	rel := strings.TrimSpace(string(relBytes))
	if rel == "" {
		return false, false, nil
	}
	modRoot := filepath.Join("/lib/modules", rel, "kernel")
	nftOK, err := moduleFileExists(filepath.Join(modRoot, "net/netfilter"), "nft_tproxy.ko")
	if err != nil {
		return false, false, err
	}
	v4OK, err := moduleFileExists(filepath.Join(modRoot, "net/ipv4/netfilter"), "nf_tproxy_ipv4.ko")
	if err != nil {
		return false, false, err
	}
	if nftOK && v4OK {
		return false, true, nil
	}
	builtin, err := os.ReadFile(filepath.Join("/lib/modules", rel, "modules.builtin"))
	if err == nil {
		text := string(builtin)
		if strings.Contains(text, "/nft_tproxy.ko") && strings.Contains(text, "/nf_tproxy_ipv4.ko") {
			return false, true, nil
		}
	}
	return false, false, nil
}

func moduleFileExists(dir, base string) (bool, error) {
	matches, err := filepath.Glob(filepath.Join(dir, base+"*"))
	if err != nil {
		return false, err
	}
	return len(matches) > 0, nil
}

// BridgeNetfilter reads the IPv4 bridge-netfilter sysctl without changing it.
func (OSProbe) BridgeNetfilter() (bool, bool, error) {
	const path = "/proc/sys/net/bridge/bridge-nf-call-iptables"
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) {
			return false, false, nil
		}
		return false, false, err
	}
	return true, strings.TrimSpace(string(data)) == "1", nil
}

// FlowOffloadConfig reports software and hardware Flow Offload settings from
// /etc/config/firewall. If the file is absent, no OpenWrt Flow Offload config
// is present. It never edits the file.
func (OSProbe) FlowOffloadConfig() (bool, bool, error) {
	data, err := os.ReadFile("/etc/config/firewall")
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, false, nil
		}
		return false, false, err
	}
	var software, hardware bool
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 3 || fields[0] != "option" {
			continue
		}
		value := strings.Trim(fields[2], "'\"")
		switch fields[1] {
		case "flow_offloading":
			software = uciBool(value)
		case "flow_offloading_hw":
			hardware = uciBool(value)
		}
	}
	if err := scanner.Err(); err != nil {
		return false, false, err
	}
	return software, hardware, nil
}

func uciBool(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "on", "true", "yes", "enabled":
		return true
	default:
		return false
	}
}
