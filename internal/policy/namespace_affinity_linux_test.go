//go:build linux

package policy

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func mustHold(t *testing.T, f *nsFixture, pid int, proto, dst string, port int) *nsHoldProc {
	t.Helper()
	h, err := f.startHold(pid, proto, dst, port)
	if err != nil {
		t.Fatalf("start %s hold on pid %d: %v", proto, pid, err)
	}
	return h
}

func mustSend(t *testing.T, h *nsHoldProc, payload, want string) {
	t.Helper()
	line, err := h.send(payload, 1500*time.Millisecond)
	if err != nil {
		t.Fatalf("hold send %q: %v", payload, err)
	}
	if want != "" && !strings.Contains(line, want) {
		t.Fatalf("hold response %q does not contain %q", line, want)
	}
}

func desiredMode(mode Mode, gen uint64, always, proxy []string, udp []PortRange) Desired {
	return Desired{
		Mode:         mode,
		Generation:   gen,
		AlwaysDirect: always,
		ProxyMACs:    proxy,
		UDPPorts:     udp,
		TProxyPort:   nsTProxyPort,
	}
}

func assertNoEvents(t *testing.T, ch <-chan string, forbidden ...string) {
	t.Helper()
	for _, line := range drainChannel(ch) {
		for _, f := range forbidden {
			if strings.Contains(line, f) {
				t.Fatalf("unexpected event %q (forbidden %q)", line, f)
			}
		}
	}
}

func TestNamespaceAffinityDirectToProxyAndProxyToDirect(t *testing.T) {
	f := newNSFixture(t)
	f.startListeners(nsTProxyPort)

	// DIRECT generation: establish persistent TCP and UDP flows.
	f.applyPlan(t, desiredMode(ModeDirect, 1, nil, []string{nsClientMAC}, []PortRange{{From: 9999, To: 9999}}))
	f.assertHealthy(t, 1)
	directTCP := mustHold(t, f, f.clientPID, "tcp", nsUpstreamIP, 8081)
	directUDP := mustHold(t, f, f.clientPID, "udp", nsUpstreamIP, 9999)
	mustSend(t, directTCP, "d1", "upstream-hold:d1")
	mustSend(t, directUDP, "du1", "upstream:9999")
	drainChannel(f.upstream.events)
	drainChannel(f.tcpEvents)
	drainChannel(f.udpEvents)

	// DIRECT -> PROXY (capture): established flows stay DIRECT; new flows PROXY.
	f.applyPlan(t, desiredMode(ModeCapture, 2, nil, []string{nsClientMAC}, []PortRange{{From: 9999, To: 9999}}))
	f.assertHealthy(t, 2)
	mustSend(t, directTCP, "d2", "upstream-hold:d2")
	mustSend(t, directUDP, "du2", "upstream:9999")
	if ev, ok := waitChannel(f.upstream.events, "holdtcp 8081", 2*time.Second); !ok || !strings.Contains(ev, "d2") {
		t.Fatalf("established DIRECT TCP did not stay DIRECT: event=%q ok=%v", ev, ok)
	}
	if ev, ok := waitChannel(f.upstream.events, "udp 9999", 2*time.Second); !ok || !strings.Contains(ev, "du2") {
		t.Fatalf("established DIRECT UDP did not stay DIRECT: event=%q ok=%v", ev, ok)
	}
	assertNoEvents(t, f.tcpEvents, "PROXYDATA d2")
	assertNoEvents(t, f.udpEvents, "du2")

	// New TCP connection uses PROXY.
	drainChannel(f.upstream.events)
	drainChannel(f.tcpEvents)
	out := f.clientTCP(nsUpstreamIP, 8081, 1500)
	if !strings.Contains(out, "proxy-tcp:hello") {
		t.Fatalf("new TCP after DIRECT->PROXY was not proxied: %s", out)
	}
	if ev, ok := waitChannel(f.tcpEvents, "tcp ", 2*time.Second); !ok || !strings.Contains(ev, nsUpstreamIP+":8081") {
		t.Fatalf("new TCP proxy event missing original destination: %q ok=%v", ev, ok)
	}
	assertNoEvents(t, f.upstream.events, "holdtcp 8081 hello")

	// New UDP flow uses PROXY.
	drainChannel(f.upstream.events)
	drainChannel(f.udpEvents)
	out = f.clientUDP(nsUpstreamIP, 9999, 400, "newprox")
	if strings.HasPrefix(out, "OK ") && strings.Contains(out, "upstream:9999") {
		t.Fatalf("new UDP after DIRECT->PROXY fell through to DIRECT: %s", out)
	}
	if ev, ok := waitChannel(f.udpEvents, "newprox", 2*time.Second); !ok || !strings.Contains(ev, nsUpstreamIP+":9999") {
		t.Fatalf("new UDP after DIRECT->PROXY was not proxied: %q ok=%v", ev, ok)
	}
	assertNoEvents(t, f.upstream.events, "newprox")

	// Establish persistent PROXY flows for the PROXY -> DIRECT direction.
	drainChannel(f.tcpEvents)
	drainChannel(f.udpEvents)
	proxyTCP := mustHold(t, f, f.clientPID, "tcp", nsUpstreamIP, 8081)
	proxyUDP := mustHold(t, f, f.clientPID, "udp", nsUpstreamIP, 9999)
	mustSend(t, proxyTCP, "p1", "proxy-tcp:p1")
	if err := proxyUDP.fire("pu1"); err != nil {
		t.Fatalf("proxy UDP fire: %v", err)
	}
	if ev, ok := waitChannel(f.udpEvents, "pu1", 2*time.Second); !ok || !strings.Contains(ev, nsUpstreamIP+":9999") {
		t.Fatalf("established PROXY UDP was not proxied: %q ok=%v", ev, ok)
	}

	// PROXY -> DIRECT: established flows stay PROXY; new connections DIRECT.
	f.applyPlan(t, desiredMode(ModeDirect, 3, nil, []string{nsClientMAC}, []PortRange{{From: 9999, To: 9999}}))
	f.assertHealthy(t, 3)
	drainChannel(f.upstream.events)
	mustSend(t, proxyTCP, "p2", "proxy-tcp:p2")
	if err := proxyUDP.fire("pu2"); err != nil {
		t.Fatalf("proxy UDP fire after switch: %v", err)
	}
	if ev, ok := waitChannel(f.udpEvents, "pu2", 2*time.Second); !ok || !strings.Contains(ev, nsUpstreamIP+":9999") {
		t.Fatalf("established PROXY UDP did not stay PROXY: %q ok=%v", ev, ok)
	}
	assertNoEvents(t, f.upstream.events, "holdtcp 8081 p2", "pu2")
	mustSend(t, directTCP, "d3", "upstream-hold:d3")
	mustSend(t, directUDP, "du3", "upstream:9999")

	drainChannel(f.tcpEvents)
	drainChannel(f.upstream.events)
	out = f.clientTCP(nsUpstreamIP, 8081, 1500)
	if !strings.Contains(out, "upstream-hold:hello") {
		t.Fatalf("new TCP after PROXY->DIRECT was not DIRECT: %s", out)
	}
	assertNoEvents(t, f.tcpEvents, "PROXYDATA")
	drainChannel(f.udpEvents)
	drainChannel(f.upstream.events)
	out = f.clientUDP(nsUpstreamIP, 9999, 1500, "newdirect")
	if !strings.Contains(out, "upstream:9999") {
		t.Fatalf("new UDP after PROXY->DIRECT was not DIRECT: %s", out)
	}
	if ev, ok := waitChannel(f.upstream.events, "udp 9999", 2*time.Second); !ok || !strings.Contains(ev, "newdirect") {
		t.Fatalf("new UDP after PROXY->DIRECT did not reach upstream: %q ok=%v", ev, ok)
	}
	assertNoEvents(t, f.udpEvents, "newdirect")
}

func TestNamespaceAffinityDeviceChangesAndMultipleDevices(t *testing.T) {
	f := newNSFixture(t)
	f.startListeners(nsTProxyPort)

	// Both devices PROXY: establish persistent flows for A (client1) and B (client2).
	f.applyPlan(t, desiredMode(ModeCapture, 1, nil, []string{nsClientMAC, nsClient2MAC}, []PortRange{{From: 9999, To: 9999}}))
	f.assertHealthy(t, 1)
	aTCP := mustHold(t, f, f.clientPID, "tcp", nsUpstreamIP, 8081)
	bTCP := mustHold(t, f, f.client2PID, "tcp", nsUpstreamIP, 8081)
	mustSend(t, aTCP, "a1", "proxy-tcp:a1")
	mustSend(t, bTCP, "b1", "proxy-tcp:b1")
	drainChannel(f.tcpEvents)

	// Change only device A to Always DIRECT. B keeps its policy and established flow.
	f.applyPlan(t, desiredMode(ModeCapture, 2, []string{nsClientMAC}, []string{nsClient2MAC}, []PortRange{{From: 9999, To: 9999}}))
	f.assertHealthy(t, 2)
	mustSend(t, aTCP, "a2", "proxy-tcp:a2")
	mustSend(t, bTCP, "b2", "proxy-tcp:b2")
	drainChannel(f.upstream.events)
	drainChannel(f.tcpEvents)

	// New A connection uses DIRECT; new B connection uses PROXY.
	outA := f.clientTCPNS(f.clientPID, nsUpstreamIP, 8081, 1500)
	if !strings.Contains(outA, "upstream-hold:hello") {
		t.Fatalf("new connection of device A did not use new DIRECT policy: %s", outA)
	}
	if ev, ok := waitChannel(f.upstream.events, "holdtcp 8081", 2*time.Second); !ok || !strings.Contains(ev, "hello") {
		t.Fatalf("device A new DIRECT connection did not reach upstream: %q ok=%v", ev, ok)
	}
	outB := f.clientTCPNS(f.client2PID, nsUpstreamIP, 8081, 1500)
	if !strings.Contains(outB, "proxy-tcp:hello") {
		t.Fatalf("device B new connection did not use its PROXY policy: %s", outB)
	}
	if ev, ok := waitChannel(f.tcpEvents, "tcp ", 2*time.Second); !ok || !strings.Contains(ev, nsClient2IP+":") {
		t.Fatalf("device B new PROXY connection missing: %q ok=%v", ev, ok)
	}

	// Change only device B to Always DIRECT too; B established PROXY flow stays PROXY,
	// A established PROXY flow also stays PROXY (unchanged).
	f.applyPlan(t, desiredMode(ModeCapture, 3, []string{nsClientMAC, nsClient2MAC}, []string{nsClientMAC, nsClient2MAC}, []PortRange{{From: 9999, To: 9999}}))
	f.assertHealthy(t, 3)
	drainChannel(f.upstream.events)
	mustSend(t, aTCP, "a3", "proxy-tcp:a3")
	mustSend(t, bTCP, "b3", "proxy-tcp:b3")
	assertNoEvents(t, f.upstream.events, "a3", "b3")
	outA = f.clientTCPNS(f.clientPID, nsUpstreamIP, 8081, 1500)
	if !strings.Contains(outA, "upstream-hold:hello") {
		t.Fatalf("device A new connection after Always DIRECT change was not DIRECT: %s", outA)
	}
	outB = f.clientTCPNS(f.client2PID, nsUpstreamIP, 8081, 1500)
	if !strings.Contains(outB, "upstream-hold:hello") {
		t.Fatalf("device B new connection after Always DIRECT change was not DIRECT: %s", outB)
	}
}

func TestNamespaceAffinityBlockTransitions(t *testing.T) {
	f := newNSFixture(t)
	f.startListeners(nsTProxyPort)

	// Start in Capture with PROXY persistent flows plus a DIRECT UDP flow.
	f.applyPlan(t, desiredMode(ModeCapture, 1, nil, []string{nsClientMAC}, []PortRange{{From: 6000, To: 6000}}))
	f.assertHealthy(t, 1)
	proxyTCP := mustHold(t, f, f.clientPID, "tcp", nsUpstreamIP, 8081)
	proxyUDP := mustHold(t, f, f.clientPID, "udp", nsUpstreamIP, 6000)
	mustSend(t, proxyTCP, "b1", "proxy-tcp:b1")
	if err := proxyUDP.fire("bu1"); err != nil {
		t.Fatalf("proxy UDP fire: %v", err)
	}
	if _, ok := waitChannel(f.udpEvents, "bu1", 2*time.Second); !ok {
		t.Fatal("initial PROXY UDP not proxied")
	}
	directUDP := mustHold(t, f, f.clientPID, "udp", nsUpstreamIP, 9999)
	mustSend(t, directUDP, "du1", "upstream:9999")

	// Switch to BLOCK: new selected TCP and allowlisted UDP are dropped, never DIRECT.
	f.applyPlan(t, desiredMode(ModeBlock, 2, nil, []string{nsClientMAC}, []PortRange{{From: 6000, To: 6000}}))
	f.assertHealthy(t, 2)
	drainChannel(f.upstream.events)
	drainChannel(f.tcpEvents)
	drainChannel(f.udpEvents)
	out := f.clientTCP(nsUpstreamIP, 8081, 700)
	if strings.Contains(out, "upstream") || strings.Contains(out, "proxy-tcp") || strings.HasPrefix(out, "OK ") {
		t.Fatalf("BLOCK new TCP was not dropped: %s", out)
	}
	out = f.clientUDP(nsUpstreamIP, 6000, 500, "block-new")
	if strings.HasPrefix(out, "OK ") {
		t.Fatalf("BLOCK new allowlisted UDP was not dropped: %s", out)
	}
	assertNoEvents(t, f.upstream.events, "tcp 8081", "block-new", "holdtcp 8081")
	assertNoEvents(t, f.tcpEvents, "PROXYDATA")
	assertNoEvents(t, f.udpEvents, "block-new")

	// Existing PROXY flows remain PROXY in BLOCK; existing DIRECT UDP stays DIRECT.
	mustSend(t, proxyTCP, "b2", "proxy-tcp:b2")
	if err := proxyUDP.fire("bu2"); err != nil {
		t.Fatalf("proxy UDP fire in BLOCK: %v", err)
	}
	if _, ok := waitChannel(f.udpEvents, "bu2", 2*time.Second); !ok {
		t.Fatal("established PROXY UDP dropped in BLOCK mode")
	}
	mustSend(t, directUDP, "du2", "upstream:9999")

	// Establish a blocked same-tuple UDP flow while in BLOCK.
	drainChannel(f.upstream.events)
	drainChannel(f.udpEvents)
	blockedUDP := mustHold(t, f, f.clientPID, "udp", nsUpstreamIP, 6000)
	if err := blockedUDP.fire("stuck1"); err != nil {
		t.Fatalf("blocked UDP fire: %v", err)
	}
	time.Sleep(150 * time.Millisecond)
	assertNoEvents(t, f.upstream.events, "stuck1")
	assertNoEvents(t, f.udpEvents, "stuck1")

	// BLOCK drops occur in prerouting before conntrack confirmation, so a
	// blocked flow has no confirmed saved entry. After leaving BLOCK the same
	// socket is a new classification under PROXY (never DIRECT).
	f.applyPlan(t, desiredMode(ModeCapture, 3, nil, []string{nsClientMAC}, []PortRange{{From: 6000, To: 6000}}))
	f.assertHealthy(t, 3)
	if err := blockedUDP.fire("stuck2"); err != nil {
		t.Fatalf("blocked UDP fire after leaving BLOCK: %v", err)
	}
	if ev, ok := waitChannel(f.udpEvents, "stuck2", 2*time.Second); !ok || !strings.Contains(ev, nsUpstreamIP+":6000") {
		t.Fatalf("same-tuple packet after BLOCK->PROXY was not proxied (or fell to DIRECT): %q ok=%v", ev, ok)
	}
	assertNoEvents(t, f.upstream.events, "stuck2")
	// New UDP flow uses PROXY.
	out = f.clientUDP(nsUpstreamIP, 6000, 400, "newproxy")
	if ev, ok := waitChannel(f.udpEvents, "newproxy", 2*time.Second); !ok || !strings.Contains(ev, nsUpstreamIP+":6000") {
		t.Fatalf("new UDP after BLOCK->PROXY was not proxied: %q ok=%v", ev, ok)
	}
	assertNoEvents(t, f.upstream.events, "newproxy")
	// New TCP uses PROXY.
	drainChannel(f.tcpEvents)
	out = f.clientTCP(nsUpstreamIP, 8081, 1500)
	if !strings.Contains(out, "proxy-tcp:hello") {
		t.Fatalf("new TCP after BLOCK->PROXY was not proxied: %s", out)
	}
	// Existing PROXY flows are still PROXY after Block->Capture.
	mustSend(t, proxyTCP, "b3", "proxy-tcp:b3")
}

func TestNamespaceAffinityTransactionFailureAndRollback(t *testing.T) {
	f, fr := newFailureFixture(t)
	ctx := context.Background()
	f.startListeners(nsTProxyPort)
	f.applyPlan(t, desiredMode(ModeDirect, 1, nil, []string{nsClientMAC}, []PortRange{{From: 9999, To: 9999}}))
	f.assertHealthy(t, 1)
	directTCP := mustHold(t, f, f.clientPID, "tcp", nsUpstreamIP, 8081)
	mustSend(t, directTCP, "t1", "upstream-hold:t1")
	drainChannel(f.upstream.events)
	drainChannel(f.tcpEvents)

	// Failed staging changes nothing: apply must not mutate kernel and flows stay DIRECT.
	d2 := desiredMode(ModeCapture, 2, nil, []string{nsClientMAC}, []PortRange{{From: 9999, To: 9999}})
	fr.exactArg = "-c -f -"
	fr.arm()
	plan2, err := f.backend.Stage(ctx, d2)
	if err == nil {
		t.Fatalf("Stage unexpectedly succeeded with injected failure: %+v", plan2)
	}
	requireCode(t, err, vmerrors.CodeNft)
	f.assertHealthy(t, 1)
	mustSend(t, directTCP, "t2", "upstream-hold:t2")
	drainChannel(f.upstream.events)
	out := f.clientTCP(nsUpstreamIP, 8081, 1500)
	if !strings.Contains(out, "upstream-hold:hello") {
		t.Fatalf("new TCP after failed staging did not keep DIRECT policy: %s", out)
	}
	if _, ok := waitChannel(f.upstream.events, "holdtcp 8081", 2*time.Second); !ok {
		t.Fatal("new DIRECT TCP missing upstream after failed staging")
	}
	assertNoEvents(t, f.tcpEvents, "PROXYDATA")

	// Failed apply/rollback restores previous DIRECT generation; existing and new stay DIRECT.
	fr.exactArg = "-f -"
	fr.arm()
	plan2, err = f.backend.Stage(ctx, d2)
	if err != nil {
		t.Fatalf("Stage generation 2: %v", err)
	}
	if _, err := f.backend.Apply(ctx, plan2); err == nil {
		t.Fatal("Apply succeeded with injected failure")
	} else {
		requireCode(t, err, vmerrors.CodeNft)
	}
	f.assertHealthy(t, 1)
	mustSend(t, directTCP, "t3", "upstream-hold:t3")
	drainChannel(f.upstream.events)
	drainChannel(f.tcpEvents)
	out = f.clientTCP(nsUpstreamIP, 8081, 1500)
	if !strings.Contains(out, "upstream-hold:hello") {
		t.Fatalf("new TCP after failed apply did not keep DIRECT policy: %s", out)
	}
	assertNoEvents(t, f.tcpEvents, "PROXYDATA")

	// Retry succeeds: existing DIRECT flow keeps class, new connection uses PROXY.
	if _, err := f.backend.Apply(ctx, plan2); err != nil {
		t.Fatalf("retry Apply generation 2: %v", err)
	}
	f.assertHealthy(t, 2)
	drainChannel(f.upstream.events)
	mustSend(t, directTCP, "t4", "upstream-hold:t4")
	if ev, ok := waitChannel(f.upstream.events, "holdtcp 8081", 2*time.Second); !ok || !strings.Contains(ev, "t4") {
		t.Fatalf("existing DIRECT flow lost after successful retry: %q ok=%v", ev, ok)
	}
	drainChannel(f.tcpEvents)
	out = f.clientTCP(nsUpstreamIP, 8081, 1500)
	if !strings.Contains(out, "proxy-tcp:hello") {
		t.Fatalf("new TCP after successful retry was not proxied: %s", out)
	}

	// Failed apply from BLOCK must remain fail-closed (never fall back to DIRECT).
	f.applyPlan(t, desiredMode(ModeBlock, 3, nil, []string{nsClientMAC}, []PortRange{{From: 9999, To: 9999}}))
	f.assertHealthy(t, 3)
	d4 := desiredMode(ModeCapture, 4, nil, []string{nsClientMAC}, []PortRange{{From: 9999, To: 9999}})
	plan4, err := f.backend.Stage(ctx, d4)
	if err != nil {
		t.Fatalf("Stage generation 4: %v", err)
	}
	fr.arm()
	if _, err := f.backend.Apply(ctx, plan4); err == nil {
		t.Fatal("Apply generation 4 succeeded with injected failure")
	} else {
		requireCode(t, err, vmerrors.CodeNft)
	}
	f.assertHealthy(t, 3)
	drainChannel(f.upstream.events)
	drainChannel(f.tcpEvents)
	out = f.clientTCP(nsUpstreamIP, 8081, 700)
	if strings.Contains(out, "upstream") || strings.Contains(out, "proxy-tcp") || strings.HasPrefix(out, "OK ") {
		t.Fatalf("failed apply from BLOCK fell back to non-blocked traffic: %s", out)
	}
	assertNoEvents(t, f.upstream.events, "tcp 8081", "holdtcp 8081")
	assertNoEvents(t, f.tcpEvents, "PROXYDATA")
}

func TestNamespaceAffinityNATAndUntrackedTraffic(t *testing.T) {
	f := newNSFixture(t)
	f.startListeners(nsTProxyPort)

	// Isolated test-only NAT table: masquerade client traffic to WAN.
	f.addForeignNft(t, "ns_nat", `table ip ns_nat {
	chain post {
		type nat hook postrouting priority srcnat; policy accept;
		oifname "r-wan" masquerade
	}
}`)
	f.startListeners(nsTProxyPort)

	f.applyPlan(t, desiredMode(ModeDirect, 1, nil, []string{nsClientMAC}, []PortRange{{From: 9999, To: 9999}}))
	f.assertHealthy(t, 1)
	natTCP := mustHold(t, f, f.clientPID, "tcp", nsUpstreamIP, 8081)
	natUDP := mustHold(t, f, f.clientPID, "udp", nsUpstreamIP, 9999)
	mustSend(t, natTCP, "n1", "upstream-hold:n1")
	mustSend(t, natUDP, "nu1", "upstream:9999")
	if ev, ok := waitChannel(f.upstream.events, "holdtcp 8081", 2*time.Second); !ok || !strings.Contains(ev, "10.20.0.1:") {
		t.Fatalf("NAT masquerade not applied to established DIRECT TCP: %q ok=%v", ev, ok)
	}

	// Change to PROXY: established NAT DIRECT flows retain class; new flows proxy.
	f.applyPlan(t, desiredMode(ModeCapture, 2, nil, []string{nsClientMAC}, []PortRange{{From: 9999, To: 9999}}))
	f.assertHealthy(t, 2)
	drainChannel(f.upstream.events)
	drainChannel(f.tcpEvents)
	mustSend(t, natTCP, "n2", "upstream-hold:n2")
	mustSend(t, natUDP, "nu2", "upstream:9999")
	assertNoEvents(t, f.tcpEvents, "PROXYDATA n2")

	proxyTCP := mustHold(t, f, f.clientPID, "tcp", nsUpstreamIP, 8081)
	mustSend(t, proxyTCP, "np1", "proxy-tcp:np1")
	// Switch back to DIRECT: existing NAT DIRECT stays DIRECT; existing PROXY stays PROXY.
	f.applyPlan(t, desiredMode(ModeDirect, 3, nil, []string{nsClientMAC}, []PortRange{{From: 9999, To: 9999}}))
	f.assertHealthy(t, 3)
	drainChannel(f.upstream.events)
	mustSend(t, natTCP, "n3", "upstream-hold:n3")
	mustSend(t, natUDP, "nu3", "upstream:9999")
	mustSend(t, proxyTCP, "np2", "proxy-tcp:np2")
	if ev, ok := waitChannel(f.upstream.events, "holdtcp 8081", 2*time.Second); !ok || !strings.Contains(ev, "n3") {
		t.Fatalf("NAT DIRECT TCP did not retain class: %q ok=%v", ev, ok)
	}
	assertNoEvents(t, f.upstream.events, "np2")

	// Untracked UDP (foreign raw notrack) has no conntrack state in which a
	// connection class can be stored. After universal exclusions it is dropped
	// fail-closed in every policy mode, including Capture and BLOCK, instead of
	// falling through to DIRECT when ct mark writes are a no-op.
	f.addForeignNft(t, "ns_notrack", `table inet ns_notrack {
	chain raw {
		type filter hook prerouting priority -300; policy accept;
		udp dport 7777 notrack
	}
}`)
	f.startListeners(nsTProxyPort)
	f.applyPlan(t, desiredMode(ModeCapture, 4, nil, []string{nsClientMAC}, []PortRange{{From: 7777, To: 7777}}))
	f.assertHealthy(t, 4)
	drainChannel(f.udpEvents)
	drainChannel(f.upstream.events)
	out := f.clientUDP(nsUpstreamIP, 7777, 500, "untracked-capture")
	if strings.HasPrefix(out, "OK ") || strings.Contains(out, "upstream") {
		t.Fatalf("untracked UDP in capture was not dropped fail-closed: %s", out)
	}
	assertNoEvents(t, f.udpEvents, "untracked-capture")
	assertNoEvents(t, f.upstream.events, "untracked-capture")

	f.applyPlan(t, desiredMode(ModeBlock, 5, nil, []string{nsClientMAC}, []PortRange{{From: 7777, To: 7777}}))
	f.assertHealthy(t, 5)
	drainChannel(f.udpEvents)
	drainChannel(f.upstream.events)
	out = f.clientUDP(nsUpstreamIP, 7777, 500, "untracked-block")
	if strings.Contains(out, "upstream") || strings.HasPrefix(out, "OK ") {
		t.Fatalf("untracked UDP in BLOCK was not dropped: %s", out)
	}
	assertNoEvents(t, f.udpEvents, "untracked-block")
	assertNoEvents(t, f.upstream.events, "untracked-block")
	// A BLOCK policy with no implicit DIRECT also drops selected tracked TCP.
	drainChannel(f.tcpEvents)
	out = f.clientTCP(nsUpstreamIP, 8081, 700)
	if strings.Contains(out, "upstream") || strings.Contains(out, "proxy-tcp") || strings.HasPrefix(out, "OK ") {
		t.Fatalf("BLOCK TCP was not dropped: %s", out)
	}

	// Invalid conntrack traffic (raw UDP with a bad checksum) is dropped in
	// Capture mode before the allowlist/proxy path, even though its port is
	// allowlisted. It must not reach upstream directly or the proxy listener.
	f.applyPlan(t, desiredMode(ModeCapture, 6, nil, []string{nsClientMAC}, []PortRange{{From: 8888, To: 8888}}))
	f.assertHealthy(t, 6)
	drainChannel(f.udpEvents)
	drainChannel(f.upstream.events)
	out = f.sendInvalidUDP(nsClientIP, nsUpstreamIP, 8888)
	if !strings.Contains(out, "SENT invalid-udp") {
		t.Fatalf("invalid UDP helper failed: %s", out)
	}
	time.Sleep(250 * time.Millisecond)
	assertNoEvents(t, f.udpEvents, "invalid-udp")
	assertNoEvents(t, f.upstream.events, "invalid-udp")
}

func TestNamespaceAffinityRelatedFTPFlow(t *testing.T) {
	f := newNSFixture(t)
	f.startListeners(nsTProxyPort)
	// Isolated test-only FTP conntrack helper assignment on the control port.
	f.addForeignNft(t, "ns_ftp", `table inet ns_ftp {
	ct helper ftp {
		type "ftp" protocol tcp;
	}
	chain pre {
		type filter hook prerouting priority -200; policy accept;
		tcp dport 2121 ct helper set "ftp"
	}
}`)

	// Establish the FTP control connection under DIRECT; PORT creates a related
	// expectation for upstream:9000 while the master class is DIRECT.
	f.applyPlan(t, desiredMode(ModeDirect, 1, nil, []string{nsClientMAC}, []PortRange{{From: 9999, To: 9999}}))
	f.assertHealthy(t, 1)
	ctrl, err := f.startFTPCtrl()
	if err != nil {
		t.Fatalf("start FTP control: %v", err)
	}
	defer ctrl.close()
	if ev, ok := waitChannel(f.upstream.events, "ftpcmd PORT", 2*time.Second); !ok {
		t.Fatalf("upstream did not observe FTP PORT command: %q", ev)
	}

	// Switch to capture PROXY. The related data flow must be classified as a
	// separate conntrack entry under the current policy (PROXY), not inherit the
	// parent connection's DIRECT class.
	f.applyPlan(t, desiredMode(ModeCapture, 2, nil, []string{nsClientMAC}, []PortRange{{From: 9999, To: 9999}}))
	f.assertHealthy(t, 2)
	drainChannel(f.tcpEvents)
	drainChannel(f.upstream.events)
	out := f.clientTCP(nsUpstreamIP, 9000, 1500)
	if !strings.Contains(out, "proxy-tcp:hello") {
		t.Fatalf("related FTP data flow did not follow current PROXY policy: %s", out)
	}
	if ev, ok := waitChannel(f.tcpEvents, "tcp ", 2*time.Second); !ok || !strings.Contains(ev, nsUpstreamIP+":9000") {
		t.Fatalf("related FTP data flow was not TPROXY-delivered: %q ok=%v", ev, ok)
	}
	assertNoEvents(t, f.upstream.events, "ftpdata")
	// The established DIRECT control connection keeps its class.
	if out := f.clientTCP(nsUpstreamIP, 2121, 1500); !strings.Contains(out, "upstream") && !strings.Contains(out, "proxy") {
		t.Fatalf("unexpected FTP control probe result: %s", out)
	}
}

func TestNamespaceAffinityRepeatedChangesNoStaleInheritance(t *testing.T) {
	f := newNSFixture(t)
	f.startListeners(nsTProxyPort)

	// Generation 1 BLOCK: new selected TCP is blocked.
	f.applyPlan(t, desiredMode(ModeBlock, 1, nil, []string{nsClientMAC}, []PortRange{{From: 9999, To: 9999}}))
	out := f.clientTCP(nsUpstreamIP, 8081, 600)
	if strings.HasPrefix(out, "OK ") || strings.Contains(out, "upstream-hold") || strings.Contains(out, "proxy-tcp") {
		t.Fatalf("generation 1 BLOCK did not block TCP: %s", out)
	}

	// Generation 2 DIRECT: establish a DIRECT TCP hold.
	f.applyPlan(t, desiredMode(ModeDirect, 2, nil, []string{nsClientMAC}, []PortRange{{From: 9999, To: 9999}}))
	g2 := mustHold(t, f, f.clientPID, "tcp", nsUpstreamIP, 8081)
	mustSend(t, g2, "g2", "upstream-hold:g2")

	// Generation 3 PROXY: new hold is PROXY; g2 stays DIRECT.
	f.applyPlan(t, desiredMode(ModeCapture, 3, nil, []string{nsClientMAC}, []PortRange{{From: 9999, To: 9999}}))
	g3 := mustHold(t, f, f.clientPID, "tcp", nsUpstreamIP, 8081)
	mustSend(t, g3, "g3", "proxy-tcp:g3")
	mustSend(t, g2, "g2b", "upstream-hold:g2b")

	// Generation 4 BLOCK: any new connection is blocked; old DIRECT/PROXY retain class.
	f.applyPlan(t, desiredMode(ModeBlock, 4, nil, []string{nsClientMAC}, []PortRange{{From: 9999, To: 9999}}))
	drainChannel(f.tcpEvents)
	drainChannel(f.upstream.events)
	out = f.clientTCP(nsUpstreamIP, 8081, 600)
	if strings.HasPrefix(out, "OK ") || strings.Contains(out, "upstream-hold") || strings.Contains(out, "proxy-tcp") {
		t.Fatalf("generation 4 BLOCK did not block new TCP: %s", out)
	}
	mustSend(t, g2, "g2c", "upstream-hold:g2c")
	if ev, ok := waitChannel(f.upstream.events, "g2c", 2*time.Second); !ok {
		t.Fatalf("established DIRECT flow lost class in BLOCK: %q", ev)
	}
	mustSend(t, g3, "g3b", "proxy-tcp:g3b")
	assertNoEvents(t, f.upstream.events, "g3b", "g3")

	// Generation 5 DIRECT again: new hold is DIRECT; old classes unchanged;
	// a new tuple does not inherit any stale class from an earlier blocked flow.
	f.applyPlan(t, desiredMode(ModeDirect, 5, nil, []string{nsClientMAC}, []PortRange{{From: 9999, To: 9999}}))
	drainChannel(f.upstream.events)
	g5 := mustHold(t, f, f.clientPID, "tcp", nsUpstreamIP, 8081)
	mustSend(t, g5, "g5", "upstream-hold:g5")
	mustSend(t, g2, "g2d", "upstream-hold:g2d")
	mustSend(t, g3, "g3c", "proxy-tcp:g3c")
	if ev, ok := waitChannel(f.upstream.events, "g5", 2*time.Second); !ok {
		t.Fatalf("generation 5 new DIRECT connection missing: %q", ev)
	}
	if ev, ok := waitChannel(f.upstream.events, "g2d", 2*time.Second); !ok {
		t.Fatalf("established DIRECT flow missing after generation 5: %q", ev)
	}
	assertNoEvents(t, f.upstream.events, "g3c")
}
