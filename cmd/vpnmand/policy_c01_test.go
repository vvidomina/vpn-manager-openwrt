package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/api"
	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/devices"
	"github.com/vvidomina/vpn-manager-openwrt/internal/engine"
	"github.com/vvidomina/vpn-manager-openwrt/internal/policy"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// ---- deterministic fakes with explicit publication outcomes ----------------

type c01ConfigRuntime struct {
	api.Runtime
	view             engine.ConfigView
	getCalls         int
	saveCalls        int
	failGetAt        map[int]error
	failSaveAt       map[int]error
	failSavePersists map[int]bool
	saveTransform    func(config.Config) config.Config
	enforceRevision  bool
}

func (c *c01ConfigRuntime) GetConfig(context.Context) (engine.ConfigView, error) {
	c.getCalls++
	if err := c.failGetAt[c.getCalls]; err != nil {
		return engine.ConfigView{}, err
	}
	return c.view, nil
}

func (c *c01ConfigRuntime) SaveConfig(_ context.Context, cfg config.Config, expectedRevision int64) (engine.ConfigView, error) {
	c.saveCalls++
	if c.enforceRevision && expectedRevision != c.view.Revision {
		return engine.ConfigView{}, vmerrors.New(vmerrors.CodeConflict, "config.save", "revision conflict")
	}
	err := c.failSaveAt[c.saveCalls]
	if err != nil && !c.failSavePersists[c.saveCalls] {
		return engine.ConfigView{}, err
	}
	if c.saveTransform != nil {
		cfg = c.saveTransform(cfg)
	}
	c.view.Settings = cfg
	c.view.Revision++
	if err != nil {
		return c.view, err
	}
	return c.view, nil
}

type c01Policy struct {
	active          bool
	reapplyCalls    int
	reapplyErr      error
	reapplyHook     func()
	applied         policy.PolicyProjection
	desiredFn       func() (policy.PolicyProjection, error)
	statusErr       error
	reconcileErr    string
	backendMismatch bool
	emergency       bool
}

func (p *c01Policy) Applied() bool { return p.active }

func (p *c01Policy) Reapply(context.Context) (policy.Applied, error) {
	p.reapplyCalls++
	if p.reapplyHook != nil {
		p.reapplyHook()
	}
	if !p.active {
		return policy.Applied{}, nil
	}
	if p.reapplyErr != nil {
		p.reconcileErr = p.reapplyErr.Error()
		return policy.Applied{}, p.reapplyErr
	}
	desired, err := p.desiredFn()
	if err != nil {
		p.reconcileErr = err.Error()
		return policy.Applied{}, err
	}
	p.applied = desired
	p.reconcileErr = ""
	return policy.Applied{Generation: uint64(p.reapplyCalls + 1)}, nil
}

func (p *c01Policy) Apply(context.Context) (policy.Applied, error) {
	return p.Reapply(context.Background())
}
func (p *c01Policy) Disable(context.Context) error { return nil }
func (p *c01Policy) Remove(context.Context) error  { return nil }

func (p *c01Policy) RecordReconcileError(err error) {
	if err != nil {
		p.reconcileErr = err.Error()
	}
}

func (p *c01Policy) ClearReconcileError() { p.reconcileErr = "" }

func (p *c01Policy) Status(context.Context) (policy.Status, error) {
	if p.statusErr != nil {
		return policy.Status{}, p.statusErr
	}
	st := policy.Status{Present: p.active, BackendMismatch: p.backendMismatch, Emergency: p.emergency}
	if p.desiredFn != nil {
		desired, err := p.desiredFn()
		if err != nil {
			st.SyncState = policy.SyncUnknown
			st.Mismatch = true
			st.RecoveryRequired = true
			st.ReconcileError = err.Error()
			return st, nil
		}
		st.DesiredPolicy = &desired
	}
	if !p.active {
		st.SyncState = policy.SyncInactive
		return st, nil
	}
	applied := p.applied
	st.AppliedPolicy = &applied
	equal := st.DesiredPolicy != nil && applied.Equal(*st.DesiredPolicy)
	st.DesiredAppliedMismatch = !equal
	st.ReconcileError = p.reconcileErr
	st.Mismatch = !equal || p.backendMismatch || p.emergency || p.reconcileErr != ""
	st.RecoveryRequired = st.Mismatch
	if equal && !p.backendMismatch && !p.emergency && p.reconcileErr == "" {
		st.Synchronized = true
		st.SyncState = policy.SyncSynchronized
	} else if !equal {
		st.SyncState = policy.SyncMismatch
	} else {
		st.SyncState = policy.SyncUnknown
	}
	return st, nil
}

type c01Device struct {
	assignments        []devices.Assignment
	resolveCalls       int
	failResolveAt      map[int]error
	setCalls           []string
	ifCurrentCalls     []string
	deleteCalls        []string
	setErr             error
	setErrAfter        bool
	ifCurrentErr       error
	ifCurrentErrAfter  bool
	deleteErr          error
	deleteErrAfter     bool
	setMutator         func(mac string, mode devices.Mode)
	noConditionalWrite bool
}

func (d *c01Device) Resolve(context.Context) ([]devices.Assignment, error) {
	d.resolveCalls++
	if err := d.failResolveAt[d.resolveCalls]; err != nil {
		return nil, err
	}
	return append([]devices.Assignment(nil), d.assignments...), nil
}

func (d *c01Device) modeFor(mac string) (devices.Mode, bool) {
	for _, a := range d.assignments {
		if strings.EqualFold(a.MAC, mac) {
			return a.Mode, true
		}
	}
	return "", false
}

func (d *c01Device) setAssignment(mac string, mode devices.Mode) {
	for i := range d.assignments {
		if strings.EqualFold(d.assignments[i].MAC, mac) {
			d.assignments[i].Mode = mode
			return
		}
	}
	d.assignments = append(d.assignments, devices.Assignment{MAC: strings.ToLower(mac), Mode: mode})
}

func (d *c01Device) SetMode(_ context.Context, mac, mode string, _ devices.Meta) (devices.Item, error) {
	d.setCalls = append(d.setCalls, mode)
	if d.setErr != nil && !d.setErrAfter {
		return devices.Item{}, d.setErr
	}
	if d.setMutator != nil {
		d.setMutator(mac, devices.Mode(mode))
	} else {
		d.setAssignment(mac, devices.Mode(mode))
	}
	item := devices.Item{MAC: strings.ToLower(mac), Mode: devices.Mode(mode)}
	if d.setErr != nil {
		return item, d.setErr
	}
	return item, nil
}

func (d *c01Device) SetModeIfCurrent(_ context.Context, mac, expected, newMode string, _ devices.Meta) (devices.Item, bool, error) {
	d.ifCurrentCalls = append(d.ifCurrentCalls, expected+"->"+newMode)
	current, ok := d.modeFor(mac)
	if !ok || string(current) != expected {
		return devices.Item{}, false, nil
	}
	if d.ifCurrentErr != nil && !d.ifCurrentErrAfter {
		return devices.Item{}, true, d.ifCurrentErr
	}
	d.setAssignment(mac, devices.Mode(newMode))
	item := devices.Item{MAC: strings.ToLower(mac), Mode: devices.Mode(newMode)}
	if d.ifCurrentErr != nil {
		return item, true, d.ifCurrentErr
	}
	return item, true, nil
}

func (d *c01Device) Delete(_ context.Context, mac string, _ devices.Meta) error {
	d.deleteCalls = append(d.deleteCalls, strings.ToLower(mac))
	if d.deleteErr != nil && !d.deleteErrAfter {
		return d.deleteErr
	}
	kept := d.assignments[:0]
	for _, a := range d.assignments {
		if !strings.EqualFold(a.MAC, mac) {
			kept = append(kept, a)
		}
	}
	d.assignments = kept
	if d.deleteErr != nil {
		return d.deleteErr
	}
	return nil
}

func (d *c01Device) List(context.Context) (devices.ListResult, error) {
	return devices.ListResult{}, nil
}

func (d *c01Device) Rename(context.Context, string, string, devices.Meta) (devices.Item, error) {
	return devices.Item{}, nil
}

func configProjection(view engine.ConfigView) policy.PolicyProjection {
	return policy.ProjectionFor(nil, policyUDP(view.Settings.UDP.Allowlist))
}

func appliedHasUDP(proj policy.PolicyProjection, ports ...int) bool {
	return proj.Equal(policy.ProjectionFor(nil, policyUDP(asUDP(ports...))))
}

func newConfigHarness(t *testing.T, initialUDP ...config.PortRange) (*c01ConfigRuntime, *c01Policy, *policyRuntime) {
	t.Helper()
	settings := config.Default()
	settings.UDP.Allowlist = append([]config.PortRange(nil), initialUDP...)
	eng := &c01ConfigRuntime{
		view:             engine.ConfigView{Revision: 3, Settings: settings, ConfigState: "Saved"},
		failGetAt:        map[int]error{},
		failSaveAt:       map[int]error{},
		failSavePersists: map[int]bool{},
	}
	pol := &c01Policy{active: true}
	pol.desiredFn = func() (policy.PolicyProjection, error) { return configProjection(eng.view), nil }
	pol.applied = configProjection(eng.view)
	r := &policyRuntime{Runtime: eng, coord: pol}
	return eng, pol, r
}

func newDeviceHarness(initial ...devices.Assignment) (*c01Device, *c01Policy, *policyDeviceFeatures) {
	dev := &c01Device{
		assignments:   append([]devices.Assignment(nil), initial...),
		failResolveAt: map[int]error{},
	}
	pol := &c01Policy{active: true}
	pol.desiredFn = func() (policy.PolicyProjection, error) {
		return alwaysDirectProjection(dev.assignments), nil
	}
	pol.applied = alwaysDirectProjection(dev.assignments)
	p := &policyDeviceFeatures{DeviceFeatures: dev, resolver: dev, setter: dev, coord: pol}
	return dev, pol, p
}

func asUDP(ports ...int) []config.PortRange {
	out := make([]config.PortRange, 0, len(ports))
	for _, p := range ports {
		out = append(out, config.PortRange{From: p, To: p})
	}
	return out
}

// ---- config / UDP allowlist C-01 tests -------------------------------------

func TestC01ConfigPersistenceAndReconciliation(t *testing.T) {
	ctx := context.Background()

	t.Run("pre-publication error does not regenerate policy", func(t *testing.T) {
		eng, pol, r := newConfigHarness(t, asUDP(443)...)
		preErr := vmerrors.New(vmerrors.CodeStorage, "config.save", "rename denied")
		eng.failSaveAt[1] = preErr
		cfg := eng.view.Settings
		cfg.UDP.Allowlist = asUDP(6000)
		if _, err := r.SaveConfig(ctx, cfg, eng.view.Revision); !errors.Is(err, preErr) {
			t.Fatalf("error = %v, want %v", err, preErr)
		}
		if pol.reapplyCalls != 0 {
			t.Fatalf("reapply calls = %d, want 0", pol.reapplyCalls)
		}
		if !sameUDPPorts(eng.view.Settings.UDP.Allowlist, asUDP(443)) {
			t.Fatalf("persisted UDP changed: %+v", eng.view.Settings.UDP.Allowlist)
		}
	})

	t.Run("post-publication error reapplies actual state and returns original error", func(t *testing.T) {
		eng, pol, r := newConfigHarness(t, asUDP(443)...)
		postErr := vmerrors.New(vmerrors.CodeStorage, "config.save", "directory sync failed")
		eng.failSaveAt[1] = postErr
		eng.failSavePersists[1] = true
		cfg := eng.view.Settings
		cfg.UDP.Allowlist = asUDP(6000)
		if _, err := r.SaveConfig(ctx, cfg, eng.view.Revision); !errors.Is(err, postErr) {
			t.Fatalf("error = %v, want original %v", err, postErr)
		}
		if pol.reapplyCalls != 1 {
			t.Fatalf("reapply calls = %d, want 1", pol.reapplyCalls)
		}
		if !appliedHasUDP(pol.applied, 6000) {
			t.Fatalf("applied UDP = %+v, want 6000", pol.applied.UDPAllowlist)
		}
		st, _ := pol.Status(ctx)
		if !st.Synchronized || st.Mismatch || st.RecoveryRequired {
			t.Fatalf("status after ambiguous save = %+v", st)
		}
	})

	t.Run("reconciles actual persisted value not caller value", func(t *testing.T) {
		eng, pol, r := newConfigHarness(t, asUDP(443)...)
		eng.saveTransform = func(c config.Config) config.Config {
			c.UDP.Allowlist = asUDP(8443)
			return c
		}
		cfg := eng.view.Settings
		cfg.UDP.Allowlist = asUDP(6000)
		if _, err := r.SaveConfig(ctx, cfg, eng.view.Revision); err != nil {
			t.Fatalf("SaveConfig: %v", err)
		}
		if !appliedHasUDP(pol.applied, 8443) {
			t.Fatalf("applied UDP = %+v, want persisted 8443 not caller 6000", pol.applied.UDPAllowlist)
		}
	})

	t.Run("reapply failure rolls back UDP and verifies old applied policy", func(t *testing.T) {
		eng, pol, r := newConfigHarness(t, asUDP(443)...)
		reapplyErr := vmerrors.New(vmerrors.CodePolicyEmergency, "policy.reapply", "nft apply failed")
		pol.reapplyErr = reapplyErr
		cfg := eng.view.Settings
		cfg.UDP.Allowlist = asUDP(6000)
		if _, err := r.SaveConfig(ctx, cfg, eng.view.Revision); !errors.Is(err, reapplyErr) {
			t.Fatalf("error = %v, want %v", err, reapplyErr)
		}
		if !sameUDPPorts(eng.view.Settings.UDP.Allowlist, asUDP(443)) {
			t.Fatalf("rollback did not restore UDP: %+v", eng.view.Settings.UDP.Allowlist)
		}
		if eng.view.Revision != 5 {
			t.Fatalf("revision = %d, want 5 after initial save and rollback", eng.view.Revision)
		}
		if pol.reapplyCalls != 1 {
			t.Fatalf("reapply calls = %d, want 1", pol.reapplyCalls)
		}
		st, _ := pol.Status(ctx)
		if !st.Synchronized || st.RecoveryRequired || st.ReconcileError != "" {
			t.Fatalf("status after verified rollback = %+v", st)
		}
	})

	t.Run("reapply failure with failed rollback exposes mismatch and recovery", func(t *testing.T) {
		eng, pol, r := newConfigHarness(t, asUDP(443)...)
		reapplyErr := errors.New("reapply failed")
		rollbackErr := vmerrors.New(vmerrors.CodeStorage, "config.save", "rollback rename failed")
		pol.reapplyErr = reapplyErr
		eng.failSaveAt[2] = rollbackErr
		cfg := eng.view.Settings
		cfg.UDP.Allowlist = asUDP(6000)
		if _, err := r.SaveConfig(ctx, cfg, eng.view.Revision); !errors.Is(err, reapplyErr) || !errors.Is(err, rollbackErr) {
			t.Fatalf("error = %v, want reapply and rollback errors", err)
		}
		if !sameUDPPorts(eng.view.Settings.UDP.Allowlist, asUDP(6000)) {
			t.Fatalf("failed rollback unexpectedly changed state: %+v", eng.view.Settings.UDP.Allowlist)
		}
		st, _ := pol.Status(ctx)
		if st.Synchronized || !st.Mismatch || !st.RecoveryRequired || st.ReconcileError == "" {
			t.Fatalf("status after failed rollback = %+v", st)
		}
	})

	t.Run("rollback post-publication error is not reported as confirmed rollback", func(t *testing.T) {
		eng, pol, r := newConfigHarness(t, asUDP(443)...)
		reapplyErr := errors.New("reapply failed")
		rollbackErr := errors.New("rollback dir sync unconfirmed")
		pol.reapplyErr = reapplyErr
		eng.failSaveAt[2] = rollbackErr
		eng.failSavePersists[2] = true
		cfg := eng.view.Settings
		cfg.UDP.Allowlist = asUDP(6000)
		if _, err := r.SaveConfig(ctx, cfg, eng.view.Revision); !errors.Is(err, rollbackErr) {
			t.Fatalf("error = %v, want rollback error", err)
		}
		if !sameUDPPorts(eng.view.Settings.UDP.Allowlist, asUDP(443)) {
			t.Fatalf("published rollback state = %+v, want old UDP", eng.view.Settings.UDP.Allowlist)
		}
		st, _ := pol.Status(ctx)
		if !st.RecoveryRequired || st.ReconcileError == "" {
			// The visible state is old, but unconfirmed rollback durability keeps
			// recovery diagnostics until a later verified operation.
			t.Fatalf("status after unconfirmed rollback = %+v", st)
		}
	})

	t.Run("readback failure produces unhealthy unknown state", func(t *testing.T) {
		eng, pol, r := newConfigHarness(t, asUDP(443)...)
		readErr := vmerrors.New(vmerrors.CodeStorage, "config.get", "settings unreadable")
		eng.failGetAt[2] = readErr
		cfg := eng.view.Settings
		cfg.UDP.Allowlist = asUDP(6000)
		if _, err := r.SaveConfig(ctx, cfg, eng.view.Revision); !errors.Is(err, readErr) {
			t.Fatalf("error = %v, want readback error", err)
		}
		if pol.reapplyCalls != 0 {
			t.Fatalf("reapply calls = %d, want 0 without readback", pol.reapplyCalls)
		}
		st, _ := pol.Status(ctx)
		if !st.Mismatch || !st.RecoveryRequired || st.ReconcileError == "" {
			t.Fatalf("status after readback failure = %+v", st)
		}
	})

	t.Run("newer concurrent UDP mutation survives stale rollback", func(t *testing.T) {
		eng, pol, r := newConfigHarness(t, asUDP(443)...)
		reapplyErr := errors.New("reapply failed")
		pol.reapplyErr = reapplyErr
		pol.reapplyHook = func() {
			// A newer successful mutation publishes another UDP value before
			// the older operation can roll back.
			eng.view.Settings.UDP.Allowlist = asUDP(7000)
			eng.view.Revision++
		}
		cfg := eng.view.Settings
		cfg.UDP.Allowlist = asUDP(6000)
		if _, err := r.SaveConfig(ctx, cfg, eng.view.Revision); err == nil {
			t.Fatal("SaveConfig succeeded despite reapply failure")
		}
		if !sameUDPPorts(eng.view.Settings.UDP.Allowlist, asUDP(7000)) {
			t.Fatalf("newer UDP mutation overwritten: %+v", eng.view.Settings.UDP.Allowlist)
		}
		st, _ := pol.Status(ctx)
		if st.Synchronized || !st.RecoveryRequired {
			t.Fatalf("status after superseded rollback = %+v", st)
		}
	})

	t.Run("rollback preserves unrelated newer settings and uses revision", func(t *testing.T) {
		eng, pol, r := newConfigHarness(t, asUDP(443)...)
		eng.enforceRevision = true
		pol.reapplyErr = errors.New("reapply failed")
		pol.reapplyHook = func() {
			eng.view.Settings.DirectOnFail = false // unrelated newer mutation
			eng.view.Revision++
		}
		cfg := eng.view.Settings
		cfg.UDP.Allowlist = asUDP(6000)
		if _, err := r.SaveConfig(ctx, cfg, eng.view.Revision); err == nil {
			t.Fatal("expected reapply error")
		}
		if !sameUDPPorts(eng.view.Settings.UDP.Allowlist, asUDP(443)) {
			t.Fatalf("UDP not restored: %+v", eng.view.Settings.UDP.Allowlist)
		}
		if eng.view.Settings.DirectOnFail {
			t.Fatal("rollback overwrote unrelated newer DirectOnFail setting")
		}
	})

	t.Run("idempotent SaveConfig repairs unsynchronized active policy", func(t *testing.T) {
		eng, pol, r := newConfigHarness(t, asUDP(443)...)
		// Persisted desired has already changed, but applied kernel policy is old.
		eng.view.Settings.UDP.Allowlist = asUDP(8080)
		eng.view.Revision++
		st, _ := pol.Status(ctx)
		if !st.Mismatch || st.Synchronized {
			t.Fatalf("precondition status = %+v", st)
		}
		preserved := eng.view.Settings
		if _, err := r.SaveConfig(ctx, preserved, eng.view.Revision); err != nil {
			t.Fatalf("idempotent SaveConfig: %v", err)
		}
		if pol.reapplyCalls != 1 {
			t.Fatalf("reapply calls = %d, want 1", pol.reapplyCalls)
		}
		st, _ = pol.Status(ctx)
		if !st.Synchronized || st.Mismatch || st.RecoveryRequired || st.ReconcileError != "" {
			t.Fatalf("status after idempotent repair = %+v", st)
		}
	})

	t.Run("unchanged synchronized inputs skip Reapply", func(t *testing.T) {
		eng, pol, r := newConfigHarness(t, asUDP(443)...)
		if _, err := r.SaveConfig(ctx, eng.view.Settings, eng.view.Revision); err != nil {
			t.Fatalf("SaveConfig: %v", err)
		}
		if pol.reapplyCalls != 0 {
			t.Fatalf("reapply calls = %d, want 0", pol.reapplyCalls)
		}
	})

	t.Run("inactive policy stays inactive without Reapply", func(t *testing.T) {
		eng, pol, r := newConfigHarness(t, asUDP(443)...)
		pol.active = false
		cfg := eng.view.Settings
		cfg.UDP.Allowlist = asUDP(6000)
		if _, err := r.SaveConfig(ctx, cfg, eng.view.Revision); err != nil {
			t.Fatalf("inactive SaveConfig: %v", err)
		}
		if pol.reapplyCalls != 0 {
			t.Fatalf("reapply calls = %d, want 0", pol.reapplyCalls)
		}
		st, _ := pol.Status(ctx)
		if st.SyncState != policy.SyncInactive || st.Mismatch || st.RecoveryRequired {
			t.Fatalf("inactive status = %+v", st)
		}
	})
}

// ---- device mode C-01 tests -------------------------------------------------

func TestC01DeviceModePersistenceAndReconciliation(t *testing.T) {
	ctx := context.Background()
	const mac = "aa:bb:cc:dd:ee:ff"
	initial := []devices.Assignment{{MAC: mac, Mode: devices.ModeFollow}}

	t.Run("pre-publication error does not reapply", func(t *testing.T) {
		dev, pol, p := newDeviceHarness(initial...)
		preErr := vmerrors.New(vmerrors.CodeStorage, "devices.set_mode", "rename denied")
		dev.setErr = preErr
		if _, err := p.SetMode(ctx, mac, string(devices.ModeAlwaysDirect), devices.Meta{}); !errors.Is(err, preErr) {
			t.Fatalf("error = %v, want %v", err, preErr)
		}
		if pol.reapplyCalls != 0 || dev.assignments[0].Mode != devices.ModeFollow {
			t.Fatalf("pre-publication error side effects: reapply=%d assignments=%+v", pol.reapplyCalls, dev.assignments)
		}
	})

	t.Run("post-publication error reapplies actual state and returns original error", func(t *testing.T) {
		dev, pol, p := newDeviceHarness(initial...)
		postErr := vmerrors.New(vmerrors.CodeStorage, "devices.set_mode", "directory sync failed")
		dev.setErr = postErr
		dev.setErrAfter = true
		if _, err := p.SetMode(ctx, mac, string(devices.ModeAlwaysDirect), devices.Meta{}); !errors.Is(err, postErr) {
			t.Fatalf("error = %v, want %v", err, postErr)
		}
		if pol.reapplyCalls != 1 {
			t.Fatalf("reapply calls = %d, want 1", pol.reapplyCalls)
		}
		if len(pol.applied.AlwaysDirect) != 1 || pol.applied.AlwaysDirect[0] != mac {
			t.Fatalf("applied = %+v, want actual published MAC", pol.applied)
		}
		st, _ := pol.Status(ctx)
		if !st.Synchronized || st.Mismatch || st.RecoveryRequired {
			t.Fatalf("status = %+v", st)
		}
	})

	t.Run("reconciles actual persisted assignment not caller assumption", func(t *testing.T) {
		other := "aa:bb:cc:dd:ee:02"
		dev, pol, p := newDeviceHarness(append(append([]devices.Assignment(nil), initial...), devices.Assignment{MAC: other, Mode: devices.ModeFollow})...)
		dev.setMutator = func(_ string, _ devices.Mode) {
			dev.setAssignment(other, devices.ModeAlwaysDirect)
		}
		if _, err := p.SetMode(ctx, mac, string(devices.ModeAlwaysDirect), devices.Meta{}); err != nil {
			t.Fatalf("SetMode: %v", err)
		}
		if len(pol.applied.AlwaysDirect) != 1 || pol.applied.AlwaysDirect[0] != other {
			t.Fatalf("applied = %+v, want actual persisted other MAC %s", pol.applied, other)
		}
		if pol.applied.AlwaysDirect[0] == mac {
			t.Fatal("applied caller-assumed MAC instead of readback state")
		}
	})

	t.Run("reapply failure rolls back mode and verifies old policy", func(t *testing.T) {
		dev, pol, p := newDeviceHarness(initial...)
		reapplyErr := vmerrors.New(vmerrors.CodePolicyEmergency, "policy.reapply", "nft apply failed")
		pol.reapplyErr = reapplyErr
		if _, err := p.SetMode(ctx, mac, string(devices.ModeAlwaysDirect), devices.Meta{}); !errors.Is(err, reapplyErr) {
			t.Fatalf("error = %v, want %v", err, reapplyErr)
		}
		if dev.assignments[0].Mode != devices.ModeFollow {
			t.Fatalf("mode after rollback = %s, want follow", dev.assignments[0].Mode)
		}
		if len(dev.ifCurrentCalls) != 1 {
			t.Fatalf("conditional rollback calls = %v, want 1", dev.ifCurrentCalls)
		}
		st, _ := pol.Status(ctx)
		if !st.Synchronized || st.RecoveryRequired || st.ReconcileError != "" {
			t.Fatalf("status after verified rollback = %+v", st)
		}
	})

	t.Run("failed rollback exposes mismatch and recovery", func(t *testing.T) {
		dev, pol, p := newDeviceHarness(initial...)
		reapplyErr := errors.New("reapply failed")
		rollbackErr := vmerrors.New(vmerrors.CodeStorage, "devices.set_mode_if_current", "rollback save failed")
		pol.reapplyErr = reapplyErr
		dev.ifCurrentErr = rollbackErr
		if _, err := p.SetMode(ctx, mac, string(devices.ModeAlwaysDirect), devices.Meta{}); !errors.Is(err, rollbackErr) {
			t.Fatalf("error = %v, want rollback error", err)
		}
		if dev.assignments[0].Mode != devices.ModeAlwaysDirect {
			t.Fatalf("failed rollback state = %s, want new mode", dev.assignments[0].Mode)
		}
		st, _ := pol.Status(ctx)
		if st.Synchronized || !st.Mismatch || !st.RecoveryRequired || st.ReconcileError == "" {
			t.Fatalf("status after failed rollback = %+v", st)
		}
	})

	t.Run("readback failure reports recovery and does not guess", func(t *testing.T) {
		dev, pol, p := newDeviceHarness(initial...)
		readErr := vmerrors.New(vmerrors.CodeStorage, "devices.resolve", "devices unreadable")
		dev.failResolveAt[2] = readErr
		if _, err := p.SetMode(ctx, mac, string(devices.ModeAlwaysDirect), devices.Meta{}); !errors.Is(err, readErr) {
			t.Fatalf("error = %v, want readback error", err)
		}
		if pol.reapplyCalls != 0 {
			t.Fatalf("reapply calls = %d, want 0 without readback", pol.reapplyCalls)
		}
		st, _ := pol.Status(ctx)
		if !st.Mismatch || !st.RecoveryRequired || st.ReconcileError == "" {
			t.Fatalf("status after readback failure = %+v", st)
		}
	})

	t.Run("newer device mutation prevents stale rollback", func(t *testing.T) {
		initialDirect := []devices.Assignment{{MAC: mac, Mode: devices.ModeAlwaysDirect}}
		dev, pol, p := newDeviceHarness(initialDirect...)
		pol.reapplyErr = errors.New("reapply failed")
		pol.reapplyHook = func() {
			// Newer mutation deletes the record while the older operation fails.
			dev.assignments = nil
		}
		if _, err := p.SetMode(ctx, mac, string(devices.ModeFollow), devices.Meta{}); err == nil {
			t.Fatal("SetMode succeeded despite reapply failure")
		}
		if len(dev.assignments) != 0 {
			t.Fatalf("stale rollback restored/overwrote newer state: %+v", dev.assignments)
		}
		if len(dev.ifCurrentCalls) != 0 {
			t.Fatalf("stale rollback write attempted: %v", dev.ifCurrentCalls)
		}
		st, _ := pol.Status(ctx)
		if st.Synchronized || !st.RecoveryRequired {
			t.Fatalf("status after superseded rollback = %+v", st)
		}
	})

	t.Run("idempotent SetMode repairs unsynchronized active policy", func(t *testing.T) {
		direct := []devices.Assignment{{MAC: mac, Mode: devices.ModeAlwaysDirect}}
		dev, pol, p := newDeviceHarness(direct...)
		pol.applied = policy.ProjectionFor(nil, nil) // active policy still old
		st, _ := pol.Status(ctx)
		if !st.Mismatch || st.Synchronized {
			t.Fatalf("precondition status = %+v", st)
		}
		if _, err := p.SetMode(ctx, mac, string(devices.ModeAlwaysDirect), devices.Meta{}); err != nil {
			t.Fatalf("idempotent SetMode: %v", err)
		}
		if pol.reapplyCalls != 1 || len(dev.assignments) != 1 || dev.assignments[0].Mode != devices.ModeAlwaysDirect {
			t.Fatalf("idempotent repair reapply=%d assignments=%+v", pol.reapplyCalls, dev.assignments)
		}
		st, _ = pol.Status(ctx)
		if !st.Synchronized || st.Mismatch || st.RecoveryRequired || st.ReconcileError != "" {
			t.Fatalf("status after idempotent repair = %+v", st)
		}
	})

	t.Run("unchanged synchronized inputs skip Reapply", func(t *testing.T) {
		direct := []devices.Assignment{{MAC: mac, Mode: devices.ModeAlwaysDirect}}
		dev, pol, p := newDeviceHarness(direct...)
		if _, err := p.SetMode(ctx, mac, string(devices.ModeAlwaysDirect), devices.Meta{}); err != nil {
			t.Fatalf("SetMode: %v", err)
		}
		if pol.reapplyCalls != 0 || dev.assignments[0].Mode != devices.ModeAlwaysDirect {
			t.Fatalf("unchanged SetMode reapply=%d assignments=%+v", pol.reapplyCalls, dev.assignments)
		}
	})

	t.Run("inactive policy does not resolve or reapply", func(t *testing.T) {
		dev, pol, p := newDeviceHarness(initial...)
		pol.active = false
		dev.failResolveAt[1] = errors.New("resolver unavailable")
		if _, err := p.SetMode(ctx, mac, string(devices.ModeAlwaysDirect), devices.Meta{}); err != nil {
			t.Fatalf("inactive SetMode: %v", err)
		}
		if pol.reapplyCalls != 0 || dev.assignments[0].Mode != devices.ModeAlwaysDirect {
			t.Fatalf("inactive SetMode reapply=%d assignments=%+v", pol.reapplyCalls, dev.assignments)
		}
		st, _ := pol.Status(ctx)
		if st.SyncState != policy.SyncInactive || st.Mismatch || st.RecoveryRequired {
			t.Fatalf("inactive status = %+v", st)
		}
	})
}

// ---- device deletion C-01 tests --------------------------------------------

func TestC01DeviceDeleteReconciliation(t *testing.T) {
	ctx := context.Background()
	const mac = "aa:bb:cc:dd:ee:ff"
	const other = "aa:bb:cc:dd:ee:02"
	initial := []devices.Assignment{
		{MAC: mac, Mode: devices.ModeAlwaysDirect},
		{MAC: other, Mode: devices.ModeFollow},
	}

	t.Run("successful delete of Always DIRECT device reconciles remaining set", func(t *testing.T) {
		_, pol, p := newDeviceHarness(initial...)
		if err := p.Delete(ctx, mac, devices.Meta{}); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		if pol.reapplyCalls != 1 {
			t.Fatalf("reapply calls = %d, want 1", pol.reapplyCalls)
		}
		if len(pol.applied.AlwaysDirect) != 0 {
			t.Fatalf("applied still contains deleted device: %+v", pol.applied)
		}
		st, _ := pol.Status(ctx)
		if !st.Synchronized || st.Mismatch || st.RecoveryRequired {
			t.Fatalf("status after delete = %+v", st)
		}
	})

	t.Run("delete error after publication reconciles actual state and returns original error", func(t *testing.T) {
		dev, pol, p := newDeviceHarness(initial...)
		delErr := vmerrors.New(vmerrors.CodeStorage, "devices.delete", "directory sync failed")
		dev.deleteErr = delErr
		dev.deleteErrAfter = true
		if err := p.Delete(ctx, mac, devices.Meta{}); !errors.Is(err, delErr) {
			t.Fatalf("error = %v, want %v", err, delErr)
		}
		if pol.reapplyCalls != 1 || len(pol.applied.AlwaysDirect) != 0 {
			t.Fatalf("reconcile reapply=%d applied=%+v", pol.reapplyCalls, pol.applied)
		}
		st, _ := pol.Status(ctx)
		if !st.Synchronized || st.RecoveryRequired {
			t.Fatalf("status = %+v", st)
		}
	})

	t.Run("delete error before publication keeps old state and skips Reapply", func(t *testing.T) {
		dev, pol, p := newDeviceHarness(initial...)
		delErr := vmerrors.New(vmerrors.CodeStorage, "devices.delete", "unlink failed")
		dev.deleteErr = delErr
		if err := p.Delete(ctx, mac, devices.Meta{}); !errors.Is(err, delErr) {
			t.Fatalf("error = %v, want %v", err, delErr)
		}
		if pol.reapplyCalls != 0 || len(dev.assignments) != 2 {
			t.Fatalf("pre-publication delete side effects: reapply=%d assignments=%+v", pol.reapplyCalls, dev.assignments)
		}
	})

	t.Run("delete readback failure exposes mismatch and recovery", func(t *testing.T) {
		dev, pol, p := newDeviceHarness(initial...)
		readErr := vmerrors.New(vmerrors.CodeStorage, "devices.resolve", "devices unreadable")
		dev.failResolveAt[2] = readErr
		if err := p.Delete(ctx, mac, devices.Meta{}); !errors.Is(err, readErr) {
			t.Fatalf("error = %v, want readback error", err)
		}
		if pol.reapplyCalls != 0 {
			t.Fatalf("reapply calls = %d, want 0 without readback", pol.reapplyCalls)
		}
		st, _ := pol.Status(ctx)
		if st.Synchronized || !st.Mismatch || !st.RecoveryRequired || st.ReconcileError == "" {
			t.Fatalf("status after deletion readback failure = %+v", st)
		}
	})

	t.Run("reapply failure after delete exposes recovery and never restores record", func(t *testing.T) {
		dev, pol, p := newDeviceHarness(initial...)
		reapplyErr := vmerrors.New(vmerrors.CodePolicyEmergency, "policy.reapply", "nft apply failed")
		pol.reapplyErr = reapplyErr
		if err := p.Delete(ctx, mac, devices.Meta{}); !errors.Is(err, reapplyErr) {
			t.Fatalf("error = %v, want %v", err, reapplyErr)
		}
		if len(dev.assignments) != 1 || dev.assignments[0].MAC != other {
			t.Fatalf("deleted record restored or remaining set changed: %+v", dev.assignments)
		}
		if len(dev.setCalls) != 0 || len(dev.deleteCalls) != 1 {
			t.Fatalf("unexpected restore/write calls: set=%v delete=%v", dev.setCalls, dev.deleteCalls)
		}
		st, _ := pol.Status(ctx)
		if st.Synchronized || !st.Mismatch || !st.RecoveryRequired || st.ReconcileError == "" {
			t.Fatalf("status after failed deletion reconcile = %+v", st)
		}
	})

	t.Run("concurrent device mutation during delete reconcile is preserved", func(t *testing.T) {
		dev, pol, p := newDeviceHarness(initial...)
		pol.reapplyErr = errors.New("reapply failed")
		pol.reapplyHook = func() {
			// A newer mutation grants Always DIRECT to the other device.
			dev.setAssignment(other, devices.ModeAlwaysDirect)
		}
		if err := p.Delete(ctx, mac, devices.Meta{}); err == nil {
			t.Fatal("Delete succeeded despite reapply failure")
		}
		if len(dev.assignments) != 1 || dev.assignments[0].MAC != other || dev.assignments[0].Mode != devices.ModeAlwaysDirect {
			t.Fatalf("concurrent newer mutation was overwritten: %+v", dev.assignments)
		}
		st, _ := pol.Status(ctx)
		if st.Synchronized || !st.RecoveryRequired {
			t.Fatalf("status = %+v", st)
		}
	})

	t.Run("deleting non-policy device does not regen policy", func(t *testing.T) {
		dev, pol, p := newDeviceHarness(initial...)
		if err := p.Delete(ctx, other, devices.Meta{}); err != nil {
			t.Fatalf("Delete: %v", err)
		}
		if pol.reapplyCalls != 0 {
			t.Fatalf("reapply calls = %d, want 0 for non-Always-DIRECT deletion", pol.reapplyCalls)
		}
		if len(dev.assignments) != 1 || dev.assignments[0].MAC != mac {
			t.Fatalf("assignments = %+v", dev.assignments)
		}
	})

	t.Run("inactive policy delete bypasses reconciliation", func(t *testing.T) {
		dev, pol, p := newDeviceHarness(initial...)
		pol.active = false
		dev.failResolveAt[1] = errors.New("resolver unavailable")
		if err := p.Delete(ctx, mac, devices.Meta{}); err != nil {
			t.Fatalf("inactive Delete: %v", err)
		}
		if pol.reapplyCalls != 0 || len(dev.assignments) != 1 {
			t.Fatalf("inactive Delete reapply=%d assignments=%+v", pol.reapplyCalls, dev.assignments)
		}
	})
}

type sharedMutationGuard struct {
	mu      sync.Mutex
	counted sync.Mutex
	calls   int
	second  chan struct{}
}

func (g *sharedMutationGuard) BeginMutation() (func(), error) {
	g.counted.Lock()
	g.calls++
	if g.calls == 2 {
		close(g.second)
	}
	g.counted.Unlock()
	g.mu.Lock()
	var once sync.Once
	return func() { once.Do(func() { g.mu.Unlock() }) }, nil
}

func TestC01SharedMutationLockSerializesDeviceModeAndUDP(t *testing.T) {
	ctx := context.Background()
	guard := &sharedMutationGuard{second: make(chan struct{})}
	dev, devPol, devFeatures := newDeviceHarness(devices.Assignment{MAC: "aa:bb:cc:dd:ee:ff", Mode: devices.ModeFollow})
	devFeatures.mutation = guard
	entered := make(chan struct{})
	gate := make(chan struct{})
	var once sync.Once
	devPol.reapplyHook = func() {
		once.Do(func() {
			close(entered)
			<-gate
		})
	}
	eng, cfgPol, cfgRuntime := newConfigHarness(t, asUDP(443)...)
	cfgRuntime.mutation = guard

	devDone := make(chan error, 1)
	go func() {
		_, err := devFeatures.SetMode(ctx, "aa:bb:cc:dd:ee:ff", string(devices.ModeAlwaysDirect), devices.Meta{})
		devDone <- err
	}()
	<-entered

	cfgDone := make(chan error, 1)
	go func() {
		cfg := eng.view.Settings
		cfg.UDP.Allowlist = asUDP(6000)
		_, err := cfgRuntime.SaveConfig(ctx, cfg, eng.view.Revision)
		cfgDone <- err
	}()
	// The UDP mutation must wait for the active device mutation, including
	// readback/reapply/verification, because both share one narrow boundary.
	// The guard signals deterministically when the second mutation enters.
	<-guard.second
	if eng.getCalls != 0 || eng.saveCalls != 0 {
		t.Fatalf("UDP mutation entered while device mutation was active: get=%d save=%d", eng.getCalls, eng.saveCalls)
	}
	close(gate)
	if err := <-devDone; err != nil {
		t.Fatalf("device mutation: %v", err)
	}
	if err := <-cfgDone; err != nil {
		t.Fatalf("UDP mutation: %v", err)
	}
	if !sameUDPPorts(eng.view.Settings.UDP.Allowlist, asUDP(6000)) || cfgPol.reapplyCalls != 1 {
		t.Fatalf("UDP result: settings=%+v reapply=%d", eng.view.Settings.UDP.Allowlist, cfgPol.reapplyCalls)
	}
	if dev.assignments[0].Mode != devices.ModeAlwaysDirect || devPol.reapplyCalls != 1 {
		t.Fatalf("device result: assignments=%+v reapply=%d", dev.assignments, devPol.reapplyCalls)
	}
}
