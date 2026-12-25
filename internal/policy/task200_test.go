package policy

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func TestReadinessValidationRejectsIncompleteOrStaleSnapshots(t *testing.T) {
	now := time.Now().UTC()
	port := 18081
	cases := []struct {
		name string
		mut  func(*ListenerReadiness)
	}{
		{"tcp only", func(r *ListenerReadiness) {
			r.UDP = SocketReadiness{Address: ListenerAddress, Port: port, Error: "udp_socket_missing"}
		}},
		{"udp only", func(r *ListenerReadiness) {
			r.TCP = SocketReadiness{Address: ListenerAddress, Port: port, Error: "tcp_socket_missing"}
		}},
		{"tcp not transparent", func(r *ListenerReadiness) { r.TCP.IPTransparent = false }},
		{"udp not transparent", func(r *ListenerReadiness) { r.UDP.IPTransparent = false }},
		{"tcp unverified", func(r *ListenerReadiness) { r.TCP.Verified = false }},
		{"udp unverified", func(r *ListenerReadiness) { r.UDP.Verified = false }},
		{"wrong port", func(r *ListenerReadiness) {
			r.Port++
			r.TCP.Port++
			r.UDP.Port++
		}},
		{"wrong address", func(r *ListenerReadiness) { r.Address = "127.0.0.1" }},
		{"missing pid", func(r *ListenerReadiness) { r.PID = 0 }},
		{"missing start time", func(r *ListenerReadiness) { r.StartTime = 0 }},
		{"missing config generation", func(r *ListenerReadiness) { r.ConfigGeneration = 0 }},
		{"missing config hash", func(r *ListenerReadiness) { r.ConfigHash = "" }},
		{"invalid config hash", func(r *ListenerReadiness) { r.ConfigHash = "not-a-hash" }},
		{"missing snapshot id", func(r *ListenerReadiness) { r.SnapshotID = "" }},
		{"missing evidence", func(r *ListenerReadiness) { r.Evidence = "" }},
		{"not ready state", func(r *ListenerReadiness) { r.State = ReadinessNotReady; r.Reason = "xray_not_running" }},
		{"unknown state", func(r *ListenerReadiness) { r.State = ReadinessUnknown; r.Reason = "permission_denied" }},
		{"missing observed time", func(r *ListenerReadiness) { r.ObservedAt = time.Time{} }},
		{"stale snapshot", func(r *ListenerReadiness) { r.ObservedAt = now.Add(-time.Minute) }},
		{"future snapshot", func(r *ListenerReadiness) { r.ObservedAt = now.Add(time.Minute) }},
		{"contradictory error", func(r *ListenerReadiness) { r.UDP.Error = "contradiction" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := readyReadiness(port, "snap")
			r.ObservedAt = now
			tc.mut(&r)
			if err := validateListenerReadiness(r, port, now.Add(-10*time.Millisecond), now); err == nil {
				t.Fatalf("snapshot accepted: %+v", r)
			}
		})
	}
	r := readyReadiness(port, "snap")
	r.ObservedAt = now
	if err := validateListenerReadiness(r, port, now.Add(-100*time.Millisecond), now); err != nil {
		t.Fatalf("valid fresh snapshot rejected: %v", err)
	}
}

func TestPolicyApplyRefusesNegativeReadiness(t *testing.T) {
	port := testDesired(1).TProxyPort
	cases := []struct {
		name string
		snap func() ListenerReadiness
	}{
		{"stale snapshot", func() ListenerReadiness {
			r := readyReadiness(port, "stale")
			r.ObservedAt = time.Now().UTC().Add(-time.Minute)
			return r
		}},
		{"tcp only", func() ListenerReadiness {
			r := readyReadiness(port, "tcp")
			r.UDP = SocketReadiness{Address: ListenerAddress, Port: port, Error: "udp_socket_missing"}
			return r
		}},
		{"udp only", func() ListenerReadiness {
			r := readyReadiness(port, "udp")
			r.TCP = SocketReadiness{Address: ListenerAddress, Port: port, Error: "tcp_socket_missing"}
			return r
		}},
		{"incorrect ip_transparent", func() ListenerReadiness {
			r := readyReadiness(port, "transparent")
			r.TCP.IPTransparent = false
			return r
		}},
		{"port conflict / mismatch", func() ListenerReadiness {
			return readyReadiness(port+1, "port")
		}},
		{"purported permission denial", func() ListenerReadiness {
			return ListenerReadiness{State: ReadinessUnknown, Reason: "permission_denied", Port: port, ObservedAt: time.Now().UTC()}
		}},
		{"pidfd unsupported", func() ListenerReadiness {
			return ListenerReadiness{State: ReadinessUnknown, Reason: "pidfd_getfd_unsupported", Port: port, ObservedAt: time.Now().UTC()}
		}},
		{"stale process identity reported by producer", func() ListenerReadiness {
			return ListenerReadiness{State: ReadinessNotReady, Reason: "stale_process_identity", Port: port, ObservedAt: time.Now().UTC()}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, f, _, l := newTestBackend(t)
			l.fn = func(_ int, _ int) (ListenerReadiness, error) { return tc.snap(), nil }
			p, err := b.Stage(context.Background(), testDesired(1))
			if err != nil {
				t.Fatalf("Stage: %v", err)
			}
			f.registerPlan(p)
			before := len(f.recorded())
			_, err = b.Apply(context.Background(), p)
			requireCode(t, err, vmerrors.CodeTProxyUnavailable)
			assertNoKernelMutation(t, f.recorded()[before:])
		})
	}
}

func TestFlowOffloadCapabilityStates(t *testing.T) {
	cases := []struct {
		name       string
		setup      func(*fakeRunner, *fakeHostProbe)
		sw         OffloadState
		hw         OffloadState
		warn       bool
		refuse     bool
		want       string
		wantDetail string
	}{
		{"both disabled", func(*fakeRunner, *fakeHostProbe) {}, OffloadDisabled, OffloadDisabled, false, false, "", ""},
		{"software enabled", func(_ *fakeRunner, h *fakeHostProbe) { h.flowSW = true }, OffloadEnabled, OffloadDisabled, true, true, "Flow Offload is enabled", ""},
		{"hardware enabled", func(_ *fakeRunner, h *fakeHostProbe) { h.flowHW = true }, OffloadDisabled, OffloadEnabled, true, true, "Flow Offload is enabled", ""},
		{"uci probe error unknown", func(_ *fakeRunner, h *fakeHostProbe) { h.flowErr = errors.New("permission denied") }, OffloadUnknown, OffloadUnknown, true, true, "Flow Offload state is unknown", "Flow Offload configuration probe failed"},
		{"runtime software flowtable", func(f *fakeRunner, _ *fakeHostProbe) { f.flowtable = true }, OffloadEnabled, OffloadEnabled, true, true, "Flow Offload is enabled", ""},
		{"nft inspect error unknown", func(f *fakeRunner, _ *fakeHostProbe) { f.failListRuleset = true }, OffloadUnknown, OffloadUnknown, true, true, "Flow Offload state is unknown", "Flow Offload runtime state probe failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, f, h, _ := newTestBackend(t)
			tc.setup(f, h)
			st := b.FlowOffload(context.Background())
			if st.Software != tc.sw || st.Hardware != tc.hw || st.Warning != tc.warn {
				t.Fatalf("FlowOffload = %+v, want software=%s hardware=%s warning=%v", st, tc.sw, tc.hw, tc.warn)
			}
			if tc.wantDetail != "" && !strings.Contains(st.Detail, tc.wantDetail) {
				t.Fatalf("detail %q lacks %q", st.Detail, tc.wantDetail)
			}
			_, err := b.Stage(context.Background(), testDesired(1))
			if tc.refuse {
				requireCode(t, err, vmerrors.CodeCapability)
				if !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("refusal %q lacks %q", err.Error(), tc.want)
				}
			} else if err != nil {
				t.Fatalf("Stage with both Flow Offload states disabled: %v", err)
			}
		})
	}
}

func TestCoordinatorLifecycleAndReadiness(t *testing.T) {
	ctx := context.Background()
	const coordPort = 18081
	registerCoordinatorPlan := func(t *testing.T, b *Backend, f *fakeRunner, gen uint64) {
		t.Helper()
		plan, err := b.Stage(ctx, Desired{
			Mode:         ModeCapture,
			Generation:   gen,
			AlwaysDirect: []string{"aa:bb:cc:dd:ee:ff"},
			TProxyPort:   coordPort,
			Ingress:      DefaultIngress,
		})
		if err != nil {
			t.Fatalf("pre-register coordinator plan gen %d: %v", gen, err)
		}
		f.registerPlan(plan)
	}
	newCoordinator := func(t *testing.T) (*Coordinator, *Backend, *fakeRunner, *fakeListener) {
		t.Helper()
		b, f, _, l := newTestBackend(t)
		c := NewCoordinator(CoordinatorOptions{
			Backend:         b,
			Listener:        l,
			TProxyPort:      coordPort,
			AlwaysDirect:    func(context.Context) ([]string, error) { return []string{"aa:bb:cc:dd:ee:ff"}, nil },
			WaitTimeout:     100 * time.Millisecond,
			WaitInterval:    time.Millisecond,
			ProcessRunning:  func(context.Context) (bool, error) { return false, nil },
			IntentEnabled:   func(context.Context) (bool, error) { return true, nil },
			DirectOnFailure: func(context.Context) (bool, error) { return false, nil },
		})
		return c, b, f, l
	}

	t.Run("apply then remove with ownership-safe ordering", func(t *testing.T) {
		c, b, f, _ := newCoordinator(t)
		registerCoordinatorPlan(t, b, f, 1)
		applied, err := c.Apply(ctx)
		if err != nil {
			t.Fatalf("Apply: %v", err)
		}
		if applied.Generation != 1 || !c.Applied() || f.ownEntries == nil {
			t.Fatalf("Apply did not apply/record generation: applied=%+v coordinatorApplied=%v", applied, c.Applied())
		}
		if len(f.rules) != 1 || len(f.routes) != 1 {
			t.Fatalf("routing support missing: rules=%v routes=%v", f.rules, f.routes)
		}
		if err := c.Remove(ctx); err != nil {
			t.Fatalf("Remove: %v", err)
		}
		if c.Applied() || f.ownEntries != nil || len(f.rules) != 0 || len(f.routes) != 0 {
			t.Fatal("Remove did not disable interception")
		}
		before := len(f.recorded())
		if err := c.Remove(ctx); err != nil {
			t.Fatalf("repeated Remove: %v", err)
		}
		assertNoKernelMutation(t, f.recorded()[before:])
	})

	t.Run("device resolver error refuses apply", func(t *testing.T) {
		b, f, _, l := newTestBackend(t)
		c := NewCoordinator(CoordinatorOptions{
			Backend:      b,
			Listener:     l,
			TProxyPort:   coordPort,
			AlwaysDirect: func(context.Context) ([]string, error) { return nil, errors.New("devices.json unreadable") },
		})
		before := len(f.recorded())
		_, err := c.Apply(ctx)
		requireCode(t, err, vmerrors.CodeCapability)
		assertNoKernelMutation(t, f.recorded()[before:])
	})

	t.Run("udp allowlist resolver feeds apply and errors refuse", func(t *testing.T) {
		b, f, _, l := newTestBackend(t)
		calls := 0
		c := NewCoordinator(CoordinatorOptions{
			Backend:      b,
			Listener:     l,
			TProxyPort:   coordPort,
			AlwaysDirect: func(context.Context) ([]string, error) { return []string{"aa:bb:cc:dd:ee:ff"}, nil },
			UDPAllowlist: func(context.Context) ([]PortRange, error) {
				calls++
				return []PortRange{{From: 6000, To: 6005}}, nil
			},
			WaitTimeout:  100 * time.Millisecond,
			WaitInterval: time.Millisecond,
		})
		plan, err := b.Stage(ctx, Desired{
			Mode:         ModeCapture,
			Generation:   1,
			AlwaysDirect: []string{"aa:bb:cc:dd:ee:ff"},
			UDPPorts:     []PortRange{{From: 6000, To: 6005}},
			TProxyPort:   coordPort,
			Ingress:      DefaultIngress,
		})
		if err != nil {
			t.Fatalf("stage expected plan: %v", err)
		}
		f.registerPlan(plan)
		if applied, err := c.Apply(ctx); err != nil || applied.Generation != 1 {
			t.Fatalf("Apply = %+v err=%v", applied, err)
		}
		if calls != 1 {
			t.Fatalf("udp allowlist resolver calls = %d, want 1", calls)
		}

		b2, f2, _, l2 := newTestBackend(t)
		c2 := NewCoordinator(CoordinatorOptions{
			Backend:      b2,
			Listener:     l2,
			TProxyPort:   coordPort,
			AlwaysDirect: func(context.Context) ([]string, error) { return nil, nil },
			UDPAllowlist: func(context.Context) ([]PortRange, error) { return nil, errors.New("settings.json unreadable") },
		})
		before := len(f2.recorded())
		_, err = c2.Apply(ctx)
		requireCode(t, err, vmerrors.CodeCapability)
		if !strings.Contains(err.Error(), "UDP allowlist") {
			t.Fatalf("refusal %q lacks UDP allowlist", err.Error())
		}
		assertNoKernelMutation(t, f2.recorded()[before:])
	})

	t.Run("listener loss keeps fail-closed policy and recovery needs fresh readiness", func(t *testing.T) {
		c, b, f, l := newCoordinator(t)
		registerCoordinatorPlan(t, b, f, 1)
		if _, err := c.Apply(ctx); err != nil {
			t.Fatalf("Apply: %v", err)
		}
		l.ready = false
		st, err := b.Status(ctx)
		if err != nil || !st.Mismatch || st.ListenerReady || !st.Owned {
			t.Fatalf("listener loss not reported while keeping policy: %+v err=%v", st, err)
		}
		if f.ownEntries == nil {
			t.Fatal("policy was removed after listener loss; selected PROXY traffic would fall through")
		}
		if _, err := c.Apply(ctx); err == nil {
			t.Fatal("Apply succeeded while listener was not ready")
		}
		l.ready = true
		registerCoordinatorPlan(t, b, f, 2)
		if applied, err := c.Apply(ctx); err != nil || applied.Generation != 2 {
			t.Fatalf("recovery Apply = %+v err=%v, want generation 2", applied, err)
		}
	})

	t.Run("waits for readiness to settle before apply", func(t *testing.T) {
		c, b, f, l := newCoordinator(t)
		registerCoordinatorPlan(t, b, f, 1)
		l.fn = func(call, port int) (ListenerReadiness, error) {
			if call < 3 {
				return notReadyReadiness(port, "listener_starting"), nil
			}
			return readyReadiness(port, "fresh"), nil
		}
		if _, err := c.Apply(ctx); err != nil {
			t.Fatalf("Apply did not wait for fresh readiness: %v", err)
		}
	})

	t.Run("startup applies fallback then capture", func(t *testing.T) {
		c, b, f, _ := newCoordinator(t)
		blockPlan, err := b.Stage(ctx, Desired{
			Mode:         ModeBlock,
			Generation:   1,
			Reason:       startupFailClosedReason,
			AlwaysDirect: []string{"aa:bb:cc:dd:ee:ff"},
			TProxyPort:   coordPort,
			Ingress:      DefaultIngress,
		})
		if err != nil {
			t.Fatalf("stage block: %v", err)
		}
		f.registerPlan(blockPlan)
		if err := c.Start(ctx); err != nil {
			t.Fatalf("Start with stopped process: %v", err)
		}
		if f.ownEntries == nil {
			t.Fatal("Start did not apply fallback policy while Xray process was not running")
		}
		c.procRunning = func(context.Context) (bool, error) { return true, nil }
		registerCoordinatorPlan(t, b, f, 2)
		if err := c.Start(ctx); err != nil {
			t.Fatalf("Start with running process: %v", err)
		}
		if f.ownEntries == nil {
			t.Fatal("Start did not apply policy after fresh readiness with running process")
		}
	})
}

func assertNoKernelMutation(t *testing.T, cmds []Command) {
	t.Helper()
	for _, c := range cmds {
		joined := c.Name + " " + strings.Join(c.Args, " ")
		if strings.Contains(joined, " add ") || strings.Contains(joined, " del ") ||
			strings.Contains(joined, "delete ") || strings.HasSuffix(joined, " -f -") {
			t.Fatalf("unexpected kernel mutation command: %s", joined)
		}
	}
}
