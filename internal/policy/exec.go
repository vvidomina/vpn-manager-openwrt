package policy

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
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
// Optional path and filesystem overrides exist only for focused unit tests;
// zero-value OSProbe always uses production kernel paths and os functions.
type OSProbe struct {
	sysClassNetDir      string
	sysModuleDir        string
	osReleasePath       string
	modulesRoot         string
	bridgeNetfilterPath string
	firewallConfigPath  string
	statFn              func(string) (os.FileInfo, error)
	readFileFn          func(string) ([]byte, error)
	readDirFn           func(string) ([]os.DirEntry, error)
}

func (p OSProbe) stat(path string) (os.FileInfo, error) {
	if p.statFn != nil {
		return p.statFn(path)
	}
	return os.Stat(path)
}

func (p OSProbe) readFile(path string) ([]byte, error) {
	if p.readFileFn != nil {
		return p.readFileFn(path)
	}
	return os.ReadFile(path)
}

func (p OSProbe) readDir(path string) ([]os.DirEntry, error) {
	if p.readDirFn != nil {
		return p.readDirFn(path)
	}
	return os.ReadDir(path)
}

func (p OSProbe) pathOr(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

// pathExists distinguishes confirmed absence from an unreadable or otherwise
// failed path. Only fs.ErrNotExist means the path is absent.
func (p OSProbe) pathExists(path string) (bool, error) {
	_, err := p.stat(path)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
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
func (p OSProbe) InterfaceInfo(name string) (bool, bool, error) {
	if !safeIfaceName(name) {
		return false, false, fmt.Errorf("invalid interface name %q", name)
	}
	if _, err := net.InterfaceByName(name); err != nil {
		if errors.Is(err, os.ErrNotExist) || strings.Contains(strings.ToLower(err.Error()), "no such device") || strings.Contains(strings.ToLower(err.Error()), "no such file") {
			return false, false, nil
		}
		return false, false, err
	}
	base := filepath.Join(p.pathOr(p.sysClassNetDir, "/sys/class/net"), name)
	sysfsExists, err := p.pathExists(base)
	if err != nil {
		return true, false, err
	}
	if sysfsExists {
		bridge, err := p.pathExists(filepath.Join(base, "bridge"))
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
// available in the running kernel's module tree. Permission, I/O and parse
// errors are returned as errors and never collapsed into "unavailable".
func (p OSProbe) TProxyModule() (bool, bool, error) {
	sysModuleDir := p.pathOr(p.sysModuleDir, "/sys/module")
	loaded1, err := p.pathExists(filepath.Join(sysModuleDir, "nft_tproxy"))
	if err != nil {
		return false, false, fmt.Errorf("probe nft_tproxy sysfs module: %w", err)
	}
	loaded2, err := p.pathExists(filepath.Join(sysModuleDir, "nf_tproxy_ipv4"))
	if err != nil {
		return false, false, fmt.Errorf("probe nf_tproxy_ipv4 sysfs module: %w", err)
	}
	loaded := loaded1 && loaded2
	if loaded {
		return true, true, nil
	}
	relBytes, err := p.readFile(p.pathOr(p.osReleasePath, "/proc/sys/kernel/osrelease"))
	if err != nil {
		return false, false, fmt.Errorf("read kernel osrelease: %w", err)
	}
	rel := strings.TrimSpace(string(relBytes))
	if rel == "" || strings.ContainsAny(rel, "/\\") {
		return false, false, fmt.Errorf("malformed kernel osrelease value %q", rel)
	}
	modulesRoot := p.pathOr(p.modulesRoot, "/lib/modules")
	modRoot := filepath.Join(modulesRoot, rel, "kernel")
	nftOK, err := p.moduleFileExists(filepath.Join(modRoot, "net/netfilter"), "nft_tproxy.ko")
	if err != nil {
		return false, false, fmt.Errorf("probe nft_tproxy module tree: %w", err)
	}
	v4OK, err := p.moduleFileExists(filepath.Join(modRoot, "net/ipv4/netfilter"), "nf_tproxy_ipv4.ko")
	if err != nil {
		return false, false, fmt.Errorf("probe nf_tproxy_ipv4 module tree: %w", err)
	}
	if nftOK && v4OK {
		return false, true, nil
	}
	builtinPath := filepath.Join(modulesRoot, rel, "modules.builtin")
	builtin, err := p.readFile(builtinPath)
	if err != nil {
		return false, false, fmt.Errorf("read %s: %w", builtinPath, err)
	}
	text := string(builtin)
	if strings.Contains(text, "/nft_tproxy.ko") && strings.Contains(text, "/nf_tproxy_ipv4.ko") {
		return false, true, nil
	}
	return false, false, nil
}

func (p OSProbe) moduleFileExists(dir, base string) (bool, error) {
	entries, err := p.readDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), base) {
			return true, nil
		}
	}
	return false, nil
}

// BridgeNetfilter reads the IPv4 bridge-netfilter sysctl without changing it.
// An absent sysctl is confirmed absence; unreadable or malformed state is an
// error and is not treated as disabled.
func (p OSProbe) BridgeNetfilter() (bool, bool, error) {
	path := p.pathOr(p.bridgeNetfilterPath, "/proc/sys/net/bridge/bridge-nf-call-iptables")
	data, err := p.readFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, false, nil
		}
		return false, false, fmt.Errorf("read %s: %w", path, err)
	}
	value := strings.TrimSpace(string(data))
	switch value {
	case "0":
		return true, false, nil
	case "1":
		return true, true, nil
	default:
		return false, false, fmt.Errorf("malformed bridge-netfilter sysctl %s value %q", path, value)
	}
}

// FlowOffloadConfig reports software and hardware Flow Offload settings from
// /etc/config/firewall. If the file is absent, no OpenWrt Flow Offload config
// is present. It never edits the file; malformed values are errors.
func (p OSProbe) FlowOffloadConfig() (bool, bool, error) {
	path := p.pathOr(p.firewallConfigPath, "/etc/config/firewall")
	data, err := p.readFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, false, nil
		}
		return false, false, fmt.Errorf("read %s: %w", path, err)
	}
	var software, hardware bool
	scanner := bufio.NewScanner(bytes.NewReader(data))
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		fields := strings.Fields(scanner.Text())
		if len(fields) < 3 || fields[0] != "option" {
			continue
		}
		value := strings.Trim(fields[2], "'\"")
		switch fields[1] {
		case "flow_offloading":
			parsed, err := uciBool(value)
			if err != nil {
				return false, false, fmt.Errorf("%s line %d flow_offloading: %w", path, lineNo, err)
			}
			software = parsed
		case "flow_offloading_hw":
			parsed, err := uciBool(value)
			if err != nil {
				return false, false, fmt.Errorf("%s line %d flow_offloading_hw: %w", path, lineNo, err)
			}
			hardware = parsed
		}
	}
	if err := scanner.Err(); err != nil {
		return false, false, fmt.Errorf("scan %s: %w", path, err)
	}
	return software, hardware, nil
}

func uciBool(v string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "on", "true", "yes", "enabled":
		return true, nil
	case "0", "off", "false", "no", "disabled":
		return false, nil
	default:
		return false, fmt.Errorf("malformed UCI boolean value %q", v)
	}
}
