//go:build linux

package policy

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

// helperLANPeer runs in the second client namespace and answers LAN-to-LAN
// traffic from the first client through the shared bridge.
func helperLANPeer() {
	const port = 7777
	ln, err := net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		fmt.Fprintln(os.Stderr, "lan-peer tcp bind:", err)
		os.Exit(2)
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				_, _ = r.ReadString('\n')
				_ = c.SetWriteDeadline(time.Now().Add(time.Second))
				_, _ = io.WriteString(c, "lan-peer-tcp\n")
			}(conn)
		}
	}()
	pc, err := net.ListenPacket("udp4", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		fmt.Fprintln(os.Stderr, "lan-peer udp bind:", err)
		os.Exit(2)
	}
	go func() {
		buf := make([]byte, 2048)
		for {
			n, src, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			_, _ = pc.WriteTo([]byte("lan-peer-udp:"+strings.TrimSpace(string(buf[:n]))), src)
		}
	}()
	fmt.Println("READY")
	select {}
}

func (f *nsFixture) startLANPeer() {
	f.t.Helper()
	cmd := exec.Command("nsenter", "-t", strconv.Itoa(f.client2PID), "-n", "--", f.exe, "-test.run=^TestNamespaceHelper$")
	cmd.Env = append(os.Environ(), "POLICY_NS_HELPER=1", "POLICY_HELPER_MODE=lan-peer")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		f.t.Fatalf("lan peer stdout pipe: %v", err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		f.t.Fatalf("start lan peer: %v", err)
	}
	events := make(chan string, 8)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			if line := strings.TrimSpace(scanner.Text()); line != "" {
				events <- line
			}
		}
	}()
	f.helperProcs = append(f.helperProcs, cmd)
	if line, ok := waitChannel(events, "READY", 5*time.Second); !ok {
		f.t.Fatalf("lan peer did not become ready (last=%q)", line)
	}
}

// TestNamespaceTask214Exclusions proves two exclusion invariants in an
// isolated namespace with real packet paths: bridged LAN-to-LAN traffic is not
// intercepted when bridge netfilter is disabled, and router-originated TCP/UDP
// (the same path used by Xray upstreams, Hysteria2 UDP/QUIC and Observatory
// probes) bypasses TPROXY even for proxied TCP and allowlisted UDP.
func TestNamespaceTask214Exclusions(t *testing.T) {
	f := newNSFixture(t)
	f.startListeners(nsTProxyPort)
	f.applyPlan(t, desiredMode(ModeCapture, 1, nil, []string{nsClientMAC}, []PortRange{{From: 7777, To: 7777}, {From: 9999, To: 9999}}))
	f.assertHealthy(t, 1)

	f.startLANPeer()
	f.mustRunNS(f.client2PID, "ip", "neigh", "show")
	drainChannel(f.tcpEvents)
	drainChannel(f.udpEvents)

	// Client 1 is the proxied MAC and UDP port 7777 is allowlisted, but the
	// frame is L2-switched on br-lan and must reach client 2 without entering
	// inet prerouting.
	out := f.clientTCPNS(f.clientPID, nsClient2IP, 7777, 1500)
	if !strings.HasPrefix(out, "OK ") || !strings.Contains(out, "lan-peer-tcp") {
		t.Fatalf("LAN-to-LAN TCP was not delivered directly: %s", out)
	}
	out = f.clientUDPNS(f.clientPID, nsClient2IP, 7777, 1500, "lan-udp")
	if !strings.HasPrefix(out, "OK ") || !strings.Contains(out, "lan-peer-udp:lan-udp") {
		t.Fatalf("LAN-to-LAN UDP was not delivered directly: %s", out)
	}
	assertNoEvents(t, f.tcpEvents, "tcp ")
	assertNoEvents(t, f.udpEvents, "udp ")

	// Router-originated traffic stays on the OUTPUT path, outside prerouting.
	drainChannel(f.tcpEvents)
	drainChannel(f.udpEvents)
	drainChannel(f.upstream.events)
	tcpConn, err := net.DialTimeout("tcp4", net.JoinHostPort(nsUpstreamIP, "8080"), 2*time.Second)
	if err != nil {
		t.Fatalf("router-originated TCP dial: %v", err)
	}
	_ = tcpConn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.WriteString(tcpConn, "router\n"); err != nil {
		t.Fatalf("router-originated TCP write: %v", err)
	}
	line, err := bufio.NewReader(tcpConn).ReadString('\n')
	_ = tcpConn.Close()
	if err != nil || !strings.Contains(line, "upstream:8080") {
		t.Fatalf("router-originated TCP did not reach upstream directly: %q err=%v", line, err)
	}
	udpConn, err := net.DialTimeout("udp4", net.JoinHostPort(nsUpstreamIP, "9999"), 2*time.Second)
	if err != nil {
		t.Fatalf("router-originated UDP dial: %v", err)
	}
	_ = udpConn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := udpConn.Write([]byte("router-udp")); err != nil {
		t.Fatalf("router-originated UDP write: %v", err)
	}
	buf := make([]byte, 256)
	n, err := udpConn.Read(buf)
	_ = udpConn.Close()
	if err != nil || !strings.Contains(string(buf[:n]), "upstream:9999") {
		t.Fatalf("router-originated UDP did not reach upstream directly: %q err=%v", string(buf[:n]), err)
	}
	if ev, ok := waitChannel(f.upstream.events, "tcp 8080", 2*time.Second); !ok {
		t.Fatalf("upstream did not observe router-originated TCP: %q", ev)
	}
	if ev, ok := waitChannel(f.upstream.events, "udp 9999", 2*time.Second); !ok {
		t.Fatalf("upstream did not observe router-originated UDP: %q", ev)
	}
	assertNoEvents(t, f.tcpEvents, "tcp ")
	assertNoEvents(t, f.udpEvents, "udp ")
}

// TestNamespaceTask214UDPProxyRetainedOnAllowlistRemoval proves that an
// established UDP PROXY flow keeps its class after the allowlist is removed,
// while a new UDP flow follows the new DIRECT default.
func TestNamespaceTask214UDPProxyRetainedOnAllowlistRemoval(t *testing.T) {
	f := newNSFixture(t)
	f.startListeners(nsTProxyPort)
	f.applyPlan(t, desiredMode(ModeCapture, 1, nil, []string{nsClientMAC}, []PortRange{{From: 9999, To: 9999}}))
	f.assertHealthy(t, 1)

	proxyUDP := mustHold(t, f, f.clientPID, "udp", nsUpstreamIP, 9999)
	if err := proxyUDP.fire("before"); err != nil {
		t.Fatalf("proxy UDP fire: %v", err)
	}
	if ev, ok := waitChannel(f.udpEvents, "before", 2*time.Second); !ok || !strings.Contains(ev, nsUpstreamIP+":9999") {
		t.Fatalf("established UDP flow was not proxied: %q ok=%v", ev, ok)
	}

	// Same proxy device, allowlist removed: existing PROXY UDP keeps PROXY.
	f.applyPlan(t, desiredMode(ModeCapture, 2, nil, []string{nsClientMAC}, nil))
	f.assertHealthy(t, 2)
	drainChannel(f.upstream.events)
	drainChannel(f.udpEvents)
	if err := proxyUDP.fire("after"); err != nil {
		t.Fatalf("proxy UDP fire after allowlist removal: %v", err)
	}
	if ev, ok := waitChannel(f.udpEvents, "after", 2*time.Second); !ok || !strings.Contains(ev, nsUpstreamIP+":9999") {
		t.Fatalf("established PROXY UDP lost PROXY after allowlist removal: %q ok=%v", ev, ok)
	}
	assertNoEvents(t, f.upstream.events, "after")

	// A new UDP flow uses the new DIRECT default.
	drainChannel(f.upstream.events)
	drainChannel(f.udpEvents)
	out := f.clientUDP(nsUpstreamIP, 9999, 1500, "newdirect")
	if !strings.Contains(out, "upstream:9999") {
		t.Fatalf("new UDP flow after allowlist removal was not DIRECT: %s", out)
	}
	if ev, ok := waitChannel(f.upstream.events, "newdirect", 2*time.Second); !ok {
		t.Fatalf("new UDP flow did not reach upstream directly: %q", ev)
	}
	assertNoEvents(t, f.udpEvents, "newdirect")
}
