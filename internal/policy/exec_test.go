package policy

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func testPathError(op, path string, err error) error {
	return &os.PathError{Op: op, Path: path, Err: err}
}

func writeProbeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestBridgeNetfilterProbeStates(t *testing.T) {
	dir := t.TempDir()
	absent := filepath.Join(dir, "missing-sysctl")
	p := OSProbe{bridgeNetfilterPath: absent}
	present, enabled, err := p.BridgeNetfilter()
	if err != nil || present || enabled {
		t.Fatalf("genuinely absent sysctl = present=%v enabled=%v err=%v, want false,false,nil", present, enabled, err)
	}

	enabledPath := filepath.Join(dir, "enabled")
	writeProbeFile(t, enabledPath, "1\n")
	p = OSProbe{bridgeNetfilterPath: enabledPath}
	present, enabled, err = p.BridgeNetfilter()
	if err != nil || !present || !enabled {
		t.Fatalf("enabled sysctl = present=%v enabled=%v err=%v, want true,true,nil", present, enabled, err)
	}

	disabledPath := filepath.Join(dir, "disabled")
	writeProbeFile(t, disabledPath, "0\n")
	p = OSProbe{bridgeNetfilterPath: disabledPath}
	present, enabled, err = p.BridgeNetfilter()
	if err != nil || !present || enabled {
		t.Fatalf("disabled sysctl = present=%v enabled=%v err=%v, want true,false,nil", present, enabled, err)
	}

	t.Run("permission denied", func(t *testing.T) {
		p := OSProbe{bridgeNetfilterPath: enabledPath, readFileFn: func(path string) ([]byte, error) {
			return nil, testPathError("open", path, os.ErrPermission)
		}}
		present, enabled, err := p.BridgeNetfilter()
		if err == nil || !errors.Is(err, os.ErrPermission) || present || enabled {
			t.Fatalf("permission denied = present=%v enabled=%v err=%v, want an error", present, enabled, err)
		}
	})

	t.Run("unexpected I/O error", func(t *testing.T) {
		p := OSProbe{bridgeNetfilterPath: enabledPath, readFileFn: func(string) ([]byte, error) {
			return nil, errors.New("input/output error")
		}}
		present, enabled, err := p.BridgeNetfilter()
		if err == nil || present || enabled {
			t.Fatalf("I/O error = present=%v enabled=%v err=%v, want an error", present, enabled, err)
		}
	})

	for _, value := range []string{"", "2", "yes", "1 0"} {
		t.Run("malformed value "+value, func(t *testing.T) {
			path := filepath.Join(dir, "malformed-"+value)
			writeProbeFile(t, path, value+"\n")
			p := OSProbe{bridgeNetfilterPath: path}
			present, enabled, err := p.BridgeNetfilter()
			if err == nil || present || enabled {
				t.Fatalf("malformed value %q = present=%v enabled=%v err=%v, want an error", value, present, enabled, err)
			}
		})
	}
}

func TestPathExistsDistinguishesAbsenceAndErrors(t *testing.T) {
	dir := t.TempDir()
	p := OSProbe{}
	exists, err := p.pathExists(filepath.Join(dir, "missing"))
	if err != nil || exists {
		t.Fatalf("absent path = exists=%v err=%v, want false,nil", exists, err)
	}
	exists, err = p.pathExists(dir)
	if err != nil || !exists {
		t.Fatalf("existing path = exists=%v err=%v, want true,nil", exists, err)
	}

	cases := []struct {
		name      string
		statErr   error
		wantErr   bool
		wantCheck func(error) bool
	}{
		{"permission denied", testPathError("stat", "/probe", os.ErrPermission), true, func(err error) bool { return errors.Is(err, os.ErrPermission) }},
		{"unexpected I/O error", errors.New("input/output error"), true, nil},
		{"genuinely absent", testPathError("stat", "/probe", os.ErrNotExist), false, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := OSProbe{statFn: func(string) (os.FileInfo, error) { return nil, tc.statErr }}
			exists, err := p.pathExists("/probe")
			if exists {
				t.Fatal("pathExists reported a path as existing after a stat error")
			}
			if tc.wantErr && err == nil {
				t.Fatal("pathExists collapsed an error into absence")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("pathExists returned an error for confirmed absence: %v", err)
			}
			if tc.wantCheck != nil && !tc.wantCheck(err) {
				t.Fatalf("pathExists error = %v, not the expected error", err)
			}
		})
	}
}

func newModuleProbeTree(t *testing.T) (root, sysDir, osRelease, builtin string, p OSProbe) {
	t.Helper()
	root = t.TempDir()
	sysDir = filepath.Join(root, "sys-module")
	if err := os.MkdirAll(sysDir, 0o755); err != nil {
		t.Fatalf("mkdir sys module dir: %v", err)
	}
	modulesRoot := filepath.Join(root, "lib-modules")
	relDir := filepath.Join(modulesRoot, "test-release")
	if err := os.MkdirAll(filepath.Join(relDir, "kernel"), 0o755); err != nil {
		t.Fatalf("mkdir modules tree: %v", err)
	}
	osRelease = filepath.Join(root, "osrelease")
	writeProbeFile(t, osRelease, "test-release\n")
	builtin = filepath.Join(relDir, "modules.builtin")
	writeProbeFile(t, builtin, "")
	p = OSProbe{sysModuleDir: sysDir, osReleasePath: osRelease, modulesRoot: modulesRoot}
	return root, sysDir, osRelease, builtin, p
}

func TestTProxyModuleProbeStates(t *testing.T) {
	t.Run("absent module path", func(t *testing.T) {
		_, _, _, _, p := newModuleProbeTree(t)
		loaded, available, err := p.TProxyModule()
		if err != nil || loaded || available {
			t.Fatalf("absent module path = loaded=%v available=%v err=%v, want false,false,nil", loaded, available, err)
		}
	})

	t.Run("loaded sysfs modules", func(t *testing.T) {
		_, sysDir, _, _, p := newModuleProbeTree(t)
		if err := os.MkdirAll(filepath.Join(sysDir, "nft_tproxy"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(sysDir, "nf_tproxy_ipv4"), 0o755); err != nil {
			t.Fatal(err)
		}
		loaded, available, err := p.TProxyModule()
		if err != nil || !loaded || !available {
			t.Fatalf("loaded modules = loaded=%v available=%v err=%v, want true,true,nil", loaded, available, err)
		}
	})

	t.Run("available module files", func(t *testing.T) {
		root, _, _, _, p := newModuleProbeTree(t)
		relDir := filepath.Join(root, "lib-modules", "test-release", "kernel")
		writeProbeFile(t, filepath.Join(relDir, "net/netfilter/nft_tproxy.ko"), "")
		writeProbeFile(t, filepath.Join(relDir, "net/ipv4/netfilter/nf_tproxy_ipv4.ko"), "")
		loaded, available, err := p.TProxyModule()
		if err != nil || loaded || !available {
			t.Fatalf("module files = loaded=%v available=%v err=%v, want false,true,nil", loaded, available, err)
		}
	})

	t.Run("built-in module list", func(t *testing.T) {
		_, _, _, builtin, p := newModuleProbeTree(t)
		writeProbeFile(t, builtin, "kernel/net/netfilter/nft_tproxy.ko\nkernel/net/ipv4/netfilter/nf_tproxy_ipv4.ko\n")
		loaded, available, err := p.TProxyModule()
		if err != nil || loaded || !available {
			t.Fatalf("built-in modules = loaded=%v available=%v err=%v, want false,true,nil", loaded, available, err)
		}
	})

	t.Run("inaccessible sysfs module path", func(t *testing.T) {
		_, _, _, _, p := newModuleProbeTree(t)
		p.statFn = func(path string) (os.FileInfo, error) {
			return nil, testPathError("stat", path, os.ErrPermission)
		}
		loaded, available, err := p.TProxyModule()
		if err == nil || !errors.Is(err, os.ErrPermission) || loaded || available {
			t.Fatalf("inaccessible sysfs path = loaded=%v available=%v err=%v, want an error", loaded, available, err)
		}
	})

	t.Run("inaccessible module tree", func(t *testing.T) {
		_, _, _, _, p := newModuleProbeTree(t)
		p.readDirFn = func(path string) ([]os.DirEntry, error) {
			return nil, testPathError("readdir", path, os.ErrPermission)
		}
		loaded, available, err := p.TProxyModule()
		if err == nil || !errors.Is(err, os.ErrPermission) || loaded || available {
			t.Fatalf("inaccessible module tree = loaded=%v available=%v err=%v, want an error", loaded, available, err)
		}
	})

	t.Run("unexpected module tree I/O error", func(t *testing.T) {
		_, _, _, _, p := newModuleProbeTree(t)
		p.readDirFn = func(string) ([]os.DirEntry, error) { return nil, errors.New("input/output error") }
		loaded, available, err := p.TProxyModule()
		if err == nil || loaded || available {
			t.Fatalf("module tree I/O error = loaded=%v available=%v err=%v, want an error", loaded, available, err)
		}
	})

	t.Run("missing modules.builtin is unknown", func(t *testing.T) {
		_, _, _, builtin, p := newModuleProbeTree(t)
		if err := os.Remove(builtin); err != nil {
			t.Fatal(err)
		}
		loaded, available, err := p.TProxyModule()
		if err == nil || loaded || available {
			t.Fatalf("missing modules.builtin = loaded=%v available=%v err=%v, want an error", loaded, available, err)
		}
	})

	t.Run("malformed kernel release", func(t *testing.T) {
		_, _, osRelease, _, p := newModuleProbeTree(t)
		writeProbeFile(t, osRelease, "../bad\n")
		loaded, available, err := p.TProxyModule()
		if err == nil || loaded || available {
			t.Fatalf("malformed osrelease = loaded=%v available=%v err=%v, want an error", loaded, available, err)
		}
	})
}

func TestFlowOffloadConfigProbeStates(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing-firewall")
	p := OSProbe{firewallConfigPath: missing}
	sw, hw, err := p.FlowOffloadConfig()
	if err != nil || sw || hw {
		t.Fatalf("absent firewall config = software=%v hardware=%v err=%v, want false,false,nil", sw, hw, err)
	}

	enabledPath := filepath.Join(dir, "firewall-enabled")
	writeProbeFile(t, enabledPath, "config defaults 'defaults'\n\toption flow_offloading '1'\n\toption flow_offloading_hw \"1\"\n")
	p = OSProbe{firewallConfigPath: enabledPath}
	sw, hw, err = p.FlowOffloadConfig()
	if err != nil || !sw || !hw {
		t.Fatalf("enabled Flow Offload = software=%v hardware=%v err=%v, want true,true,nil", sw, hw, err)
	}

	disabledPath := filepath.Join(dir, "firewall-disabled")
	writeProbeFile(t, disabledPath, "config defaults 'defaults'\n\toption flow_offloading '0'\n\toption flow_offloading_hw 'off'\n")
	p = OSProbe{firewallConfigPath: disabledPath}
	sw, hw, err = p.FlowOffloadConfig()
	if err != nil || sw || hw {
		t.Fatalf("disabled Flow Offload = software=%v hardware=%v err=%v, want false,false,nil", sw, hw, err)
	}

	malformedPath := filepath.Join(dir, "firewall-malformed")
	writeProbeFile(t, malformedPath, "config defaults 'defaults'\n\toption flow_offloading 'maybe'\n")
	p = OSProbe{firewallConfigPath: malformedPath}
	sw, hw, err = p.FlowOffloadConfig()
	if err == nil || sw || hw {
		t.Fatalf("malformed Flow Offload = software=%v hardware=%v err=%v, want an error", sw, hw, err)
	}

	t.Run("valid boolean values for both directives", func(t *testing.T) {
		enabledValues := []string{"1", "on", "true", "yes", "enabled", "'1'", "\"yes\"", "1 # comment"}
		disabledValues := []string{"0", "off", "false", "no", "disabled", "'0'", "\"false\"", "0 # comment"}
		for _, option := range []string{"flow_offloading", "flow_offloading_hw"} {
			for i, value := range enabledValues {
				path := filepath.Join(dir, "valid-enabled-"+option+"-"+strconv.Itoa(i))
				writeProbeFile(t, path, "option "+option+" "+value+"\n")
				p := OSProbe{firewallConfigPath: path}
				sw, hw, err := p.FlowOffloadConfig()
				wantSW := option == "flow_offloading"
				wantHW := option == "flow_offloading_hw"
				if err != nil || sw != wantSW || hw != wantHW {
					t.Fatalf("option %s value %q = software=%v hardware=%v err=%v, want software=%v hardware=%v,nil", option, value, sw, hw, err, wantSW, wantHW)
				}
			}
			for i, value := range disabledValues {
				path := filepath.Join(dir, "valid-disabled-"+option+"-"+strconv.Itoa(i))
				writeProbeFile(t, path, "option "+option+" "+value+"\n")
				p := OSProbe{firewallConfigPath: path}
				sw, hw, err := p.FlowOffloadConfig()
				if err != nil || sw || hw {
					t.Fatalf("option %s value %q = software=%v hardware=%v err=%v, want false,false,nil", option, value, sw, hw, err)
				}
			}
		}
	})

	t.Run("missing value for both directives", func(t *testing.T) {
		for _, option := range []string{"flow_offloading", "flow_offloading_hw"} {
			path := filepath.Join(dir, "missing-value-"+option)
			writeProbeFile(t, path, "config defaults 'defaults'\n\toption "+option+"\n")
			p := OSProbe{firewallConfigPath: path}
			sw, hw, err := p.FlowOffloadConfig()
			if err == nil || sw || hw {
				t.Fatalf("option %s missing value = software=%v hardware=%v err=%v, want an error", option, sw, hw, err)
			}
		}
	})

	t.Run("empty value for both directives", func(t *testing.T) {
		for _, option := range []string{"flow_offloading", "flow_offloading_hw"} {
			for i, value := range []string{"''", "\"\""} {
				path := filepath.Join(dir, "empty-value-"+option+"-"+strconv.Itoa(i))
				writeProbeFile(t, path, "option "+option+" "+value+"\n")
				p := OSProbe{firewallConfigPath: path}
				sw, hw, err := p.FlowOffloadConfig()
				if err == nil || sw || hw {
					t.Fatalf("option %s value %s = software=%v hardware=%v err=%v, want an error", option, value, sw, hw, err)
				}
			}
		}
	})

	t.Run("malformed values for both directives", func(t *testing.T) {
		for _, option := range []string{"flow_offloading", "flow_offloading_hw"} {
			for i, value := range []string{"'maybe'", "'1 0'", "'on", "'1' extra", "1 extra", "# comment", "'1'#comment"} {
				path := filepath.Join(dir, "malformed-"+option+"-"+strconv.Itoa(i))
				writeProbeFile(t, path, "option "+option+" "+value+"\n")
				p := OSProbe{firewallConfigPath: path}
				sw, hw, err := p.FlowOffloadConfig()
				if err == nil || sw || hw {
					t.Fatalf("option %s value %q = software=%v hardware=%v err=%v, want an error", option, value, sw, hw, err)
				}
			}
		}
	})

	t.Run("unrelated directives remain ignored", func(t *testing.T) {
		path := filepath.Join(dir, "unrelated")
		writeProbeFile(t, path, "config defaults 'defaults'\n\toption\n\toption foo\n\toption flow_offloading_vendor 'maybe'\n\toption flow_offloading_hw_extra '1'\n\tlist flow_offloading 'invalid'\n\toption flow_offloading '1'\n")
		p := OSProbe{firewallConfigPath: path}
		sw, hw, err := p.FlowOffloadConfig()
		if err != nil || !sw || hw {
			t.Fatalf("unrelated directives changed parsing = software=%v hardware=%v err=%v, want true,false,nil", sw, hw, err)
		}
	})

	t.Run("probe does not modify the firewall configuration", func(t *testing.T) {
		path := filepath.Join(dir, "read-only-firewall")
		content := "config defaults 'defaults'\n\toption flow_offloading '1'\n\toption flow_offloading_hw '1'\n"
		writeProbeFile(t, path, content)
		p := OSProbe{firewallConfigPath: path}
		if _, _, err := p.FlowOffloadConfig(); err != nil {
			t.Fatalf("FlowOffloadConfig: %v", err)
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != content {
			t.Fatalf("firewall configuration changed after probe: %q err=%v", got, err)
		}
	})

	t.Run("permission denied", func(t *testing.T) {
		p := OSProbe{firewallConfigPath: enabledPath, readFileFn: func(path string) ([]byte, error) {
			return nil, testPathError("open", path, os.ErrPermission)
		}}
		sw, hw, err := p.FlowOffloadConfig()
		if err == nil || !errors.Is(err, os.ErrPermission) || sw || hw {
			t.Fatalf("permission denied = software=%v hardware=%v err=%v, want an error", sw, hw, err)
		}
	})

	t.Run("unexpected I/O error", func(t *testing.T) {
		p := OSProbe{firewallConfigPath: enabledPath, readFileFn: func(string) ([]byte, error) {
			return nil, errors.New("input/output error")
		}}
		sw, hw, err := p.FlowOffloadConfig()
		if err == nil || sw || hw {
			t.Fatalf("I/O error = software=%v hardware=%v err=%v, want an error", sw, hw, err)
		}
	})
}
