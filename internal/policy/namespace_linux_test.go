//go:build linux

package policy

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

const (
	nsClientMAC   = "02:00:00:00:00:02"
	nsClientIP    = "10.10.0.2"
	nsClient2MAC  = "02:00:00:00:00:03"
	nsClient2IP   = "10.10.0.3"
	nsRouterLANIP = "10.10.0.1"
	nsRouterWANIP = "10.20.0.1"
	nsUpstreamIP  = "10.20.0.2"
	nsTProxyPort  = 18080
	ipTransparent = 19
	ipRecvOrigDst = 20
)

// TestNamespaceHelper is not a normal test: it implements child helpers in
// isolated namespaces. It returns immediately in a normal test run.
func TestNamespaceHelper(t *testing.T) {
	if os.Getenv("POLICY_NS_HELPER") != "1" {
		return
	}
	mode := os.Getenv("POLICY_HELPER_MODE")
	switch mode {
	case "upstream-multi":
		helperUpstreamMulti()
	case "client-tcp":
		helperClientTCP()
	case "client-udp":
		helperClientUDP()
	case "hold-tcp":
		helperClientHoldTCP()
	case "hold-udp":
		helperClientHoldUDP()
	case "ftp-ctrl":
		helperClientFTPCtrl()
	case "send-invalid-udp":
		helperSendInvalidUDP()
	case "lan-peer":
		helperLANPeer()
	default:
		fmt.Fprintln(os.Stderr, "unknown helper mode:", mode)
		os.Exit(2)
	}
	os.Exit(0)
}

func helperUpstreamMulti() {
	const host = nsUpstreamIP
	tcpPorts := []int{8080, 53}
	udpPorts := []int{9999, 6000, 53}
	for _, port := range tcpPorts {
		ln, err := net.Listen("tcp4", net.JoinHostPort(host, strconv.Itoa(port)))
		if err != nil {
			fmt.Fprintln(os.Stderr, "upstream tcp bind:", err)
			os.Exit(2)
		}
		go func(port int, ln net.Listener) {
			for {
				conn, err := ln.Accept()
				if err != nil {
					return
				}
				fmt.Printf("EVENT tcp %d %s\n", port, conn.RemoteAddr().String())
				_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
				_, _ = conn.Write([]byte(fmt.Sprintf("upstream:%d\n", port)))
				_ = conn.Close()
			}
		}(port, ln)
	}
	for _, port := range udpPorts {
		conn, err := net.ListenPacket("udp4", net.JoinHostPort(host, strconv.Itoa(port)))
		if err != nil {
			fmt.Fprintln(os.Stderr, "upstream udp bind:", err)
			os.Exit(2)
		}
		go func(port int, conn net.PacketConn) {
			buf := make([]byte, 2048)
			for {
				n, src, err := conn.ReadFrom(buf)
				if err != nil {
					return
				}
				fmt.Printf("EVENT udp %d %s %s\n", port, src.String(), strings.TrimSpace(string(buf[:n])))
				_, _ = conn.WriteTo([]byte(fmt.Sprintf("upstream:%d\n", port)), src)
			}
		}(port, conn)
	}
	// Minimal FTP control/data servers for the related-flow test. The test
	// installs a foreign nft ct helper assignment for the control port.
	const ftpPort, ftpDataPort = 2121, 9000
	ftpDataLn, err := net.Listen("tcp4", net.JoinHostPort(host, strconv.Itoa(ftpDataPort)))
	if err != nil {
		fmt.Fprintln(os.Stderr, "upstream ftp data bind:", err)
		os.Exit(2)
	}
	go func() {
		for {
			conn, err := ftpDataLn.Accept()
			if err != nil {
				return
			}
			fmt.Printf("EVENT ftpdata %s\n", conn.RemoteAddr().String())
			_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
			_, _ = io.WriteString(conn, "ftp-data\n")
			_ = conn.Close()
		}
	}()
	ftpLn, err := net.Listen("tcp4", net.JoinHostPort(host, strconv.Itoa(ftpPort)))
	if err != nil {
		fmt.Fprintln(os.Stderr, "upstream ftp control bind:", err)
		os.Exit(2)
	}
	go func() {
		for {
			conn, err := ftpLn.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				fmt.Printf("EVENT ftpctrl %s\n", c.RemoteAddr().String())
				_, _ = io.WriteString(c, "220 ready\r\n")
				r := bufio.NewReader(c)
				line, err := r.ReadString('\n')
				if err != nil {
					return
				}
				fmt.Printf("EVENT ftpcmd %s\n", strings.TrimSpace(line))
				_, _ = io.WriteString(c, "200 ok\r\n")
				_, _ = io.Copy(io.Discard, r)
			}(conn)
		}
	}()

	// Persistent TCP echo endpoint for connection-affinity tests.
	const holdPort = 8081
	holdLn, err := net.Listen("tcp4", net.JoinHostPort(host, strconv.Itoa(holdPort)))
	if err != nil {
		fmt.Fprintln(os.Stderr, "upstream hold tcp bind:", err)
		os.Exit(2)
	}
	go func() {
		for {
			conn, err := holdLn.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					payload := strings.TrimSpace(line)
					fmt.Printf("EVENT holdtcp %d %s %s\n", holdPort, c.RemoteAddr().String(), payload)
					_ = c.SetWriteDeadline(time.Now().Add(2 * time.Second))
					_, _ = io.WriteString(c, "upstream-hold:"+payload+"\n")
				}
			}(conn)
		}
	}()
	fmt.Println("READY")
	select {}
}

func helperClientHoldTCP() {
	dst := net.JoinHostPort(os.Getenv("POLICY_HELPER_DST_IP"), os.Getenv("POLICY_HELPER_DST_PORT"))
	timeout := helperTimeout()
	conn, err := net.DialTimeout("tcp4", dst, 3*time.Second)
	if err != nil {
		fmt.Println("READY ERR", err)
		return
	}
	defer conn.Close()
	fmt.Printf("READY local=%s remote=%s\n", conn.LocalAddr(), conn.RemoteAddr())
	r := bufio.NewReader(conn)
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "CLOSE" {
			fmt.Println("CLOSED")
			return
		}
		if payload, ok := strings.CutPrefix(line, "FIRE "); ok {
			_ = conn.SetWriteDeadline(time.Now().Add(timeout))
			_, _ = io.WriteString(conn, payload+"\n")
			fmt.Printf("SENT %s\n", payload)
			continue
		}
		payload, ok := strings.CutPrefix(line, "SEND ")
		if !ok {
			continue
		}
		_ = conn.SetWriteDeadline(time.Now().Add(timeout))
		if _, err := io.WriteString(conn, payload+"\n"); err != nil {
			fmt.Printf("RESP %s ERR %v\n", payload, err)
			continue
		}
		_ = conn.SetReadDeadline(time.Now().Add(timeout))
		resp, err := r.ReadString('\n')
		if err != nil {
			fmt.Printf("RESP %s ERR %v\n", payload, err)
			continue
		}
		fmt.Printf("RESP %s %s\n", payload, strings.TrimSpace(resp))
	}
}

func helperSendInvalidUDP() {
	src := net.ParseIP(os.Getenv("POLICY_HELPER_SRC_IP")).To4()
	dst := net.ParseIP(os.Getenv("POLICY_HELPER_DST_IP")).To4()
	port, _ := strconv.Atoi(os.Getenv("POLICY_HELPER_DST_PORT"))
	payload := []byte("invalid-udp")
	if src == nil || dst == nil || port < 1 || port > 65535 {
		fmt.Println("ERR bad arguments")
		return
	}
	udp := make([]byte, 8+len(payload))
	binary.BigEndian.PutUint16(udp[0:2], 40001)
	binary.BigEndian.PutUint16(udp[2:4], uint16(port))
	binary.BigEndian.PutUint16(udp[4:6], uint16(len(udp)))
	binary.BigEndian.PutUint16(udp[6:8], 0x1234) // deliberately invalid UDP checksum
	copy(udp[8:], payload)
	ip := make([]byte, 20+len(udp))
	ip[0] = 0x45
	binary.BigEndian.PutUint16(ip[2:4], uint16(len(ip)))
	binary.BigEndian.PutUint16(ip[4:6], 0x4d05)
	ip[8] = 64
	ip[9] = 17
	copy(ip[12:16], src)
	copy(ip[16:20], dst)
	var sum uint32
	for i := 0; i < 20; i += 2 {
		sum += uint32(binary.BigEndian.Uint16(ip[i : i+2]))
	}
	for sum > 0xffff {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	binary.BigEndian.PutUint16(ip[10:12], ^uint16(sum))
	copy(ip[20:], udp)
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_RAW, syscall.IPPROTO_RAW)
	if err != nil {
		fmt.Println("ERR socket", err)
		return
	}
	defer syscall.Close(fd)
	if err := syscall.SetsockoptInt(fd, syscall.IPPROTO_IP, syscall.IP_HDRINCL, 1); err != nil {
		fmt.Println("ERR hdrincl", err)
		return
	}
	sa := &syscall.SockaddrInet4{Port: port}
	copy(sa.Addr[:], dst)
	for i := 0; i < 3; i++ {
		if err := syscall.Sendto(fd, ip, 0, sa); err != nil {
			fmt.Println("ERR sendto", err)
			return
		}
		time.Sleep(40 * time.Millisecond)
	}
	fmt.Println("SENT invalid-udp")
}

func helperClientFTPCtrl() {
	dst := net.JoinHostPort(os.Getenv("POLICY_HELPER_DST_IP"), os.Getenv("POLICY_HELPER_DST_PORT"))
	conn, err := net.DialTimeout("tcp4", dst, 3*time.Second)
	if err != nil {
		fmt.Println("READY ERR", err)
		return
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	r := bufio.NewReader(conn)
	greeting, err := r.ReadString('\n')
	if err != nil {
		fmt.Println("READY ERR", err)
		return
	}
	// 9000 = 35*256 + 40. The helper sniffed by the test translates this
	// PORT command into a related expectation for upstream:9000.
	if _, err := io.WriteString(conn, "PORT 10,20,0,2,35,40\r\n"); err != nil {
		fmt.Println("READY ERR", err)
		return
	}
	resp, err := r.ReadString('\n')
	if err != nil {
		fmt.Println("READY ERR", err)
		return
	}
	fmt.Printf("READY greeting=%s resp=%s\n", strings.TrimSpace(greeting), strings.TrimSpace(resp))
	_ = conn.SetReadDeadline(time.Time{})
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		if strings.TrimSpace(scanner.Text()) == "CLOSE" {
			fmt.Println("CLOSED")
			return
		}
	}
}

func helperClientHoldUDP() {
	dst := net.JoinHostPort(os.Getenv("POLICY_HELPER_DST_IP"), os.Getenv("POLICY_HELPER_DST_PORT"))
	timeout := helperTimeout()
	conn, err := net.DialTimeout("udp4", dst, 3*time.Second)
	if err != nil {
		fmt.Println("READY ERR", err)
		return
	}
	defer conn.Close()
	fmt.Printf("READY local=%s remote=%s\n", conn.LocalAddr(), conn.RemoteAddr())
	scanner := bufio.NewScanner(os.Stdin)
	buf := make([]byte, 1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "CLOSE" {
			fmt.Println("CLOSED")
			return
		}
		if payload, ok := strings.CutPrefix(line, "FIRE "); ok {
			_ = conn.SetWriteDeadline(time.Now().Add(timeout))
			_, _ = conn.Write([]byte(payload))
			fmt.Printf("SENT %s\n", payload)
			continue
		}
		payload, ok := strings.CutPrefix(line, "SEND ")
		if !ok {
			continue
		}
		_ = conn.SetWriteDeadline(time.Now().Add(timeout))
		if _, err := conn.Write([]byte(payload)); err != nil {
			fmt.Printf("RESP %s ERR %v\n", payload, err)
			continue
		}
		_ = conn.SetReadDeadline(time.Now().Add(timeout))
		n, err := conn.Read(buf)
		if err != nil {
			fmt.Printf("RESP %s ERR %v\n", payload, err)
			continue
		}
		fmt.Printf("RESP %s %s\n", payload, strings.TrimSpace(string(buf[:n])))
	}
}

func helperClientTCP() {
	dst := net.JoinHostPort(os.Getenv("POLICY_HELPER_DST_IP"), os.Getenv("POLICY_HELPER_DST_PORT"))
	timeout := helperTimeout()
	conn, err := net.DialTimeout("tcp4", dst, timeout)
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	_, _ = io.WriteString(conn, "hello\n")
	r := bufio.NewReader(conn)
	resp, err := r.ReadString('\n')
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	fmt.Printf("OK local=%s remote=%s resp=%s\n", conn.LocalAddr(), conn.RemoteAddr(), strings.TrimSpace(resp))
}

func helperClientUDP() {
	dst := net.JoinHostPort(os.Getenv("POLICY_HELPER_DST_IP"), os.Getenv("POLICY_HELPER_DST_PORT"))
	timeout := helperTimeout()
	conn, err := net.DialTimeout("udp4", dst, timeout)
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	defer conn.Close()
	payload := os.Getenv("POLICY_HELPER_PAYLOAD")
	if payload == "" {
		payload = "ping"
	}
	if _, err := conn.Write([]byte(payload)); err != nil {
		fmt.Println("ERR", err)
		return
	}
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	if err != nil {
		fmt.Println("ERR", err)
		return
	}
	fmt.Printf("OK resp=%s\n", strings.TrimSpace(string(buf[:n])))
}

func helperTimeout() time.Duration {
	ms, err := strconv.Atoi(os.Getenv("POLICY_HELPER_TIMEOUT_MS"))
	if err != nil || ms <= 0 {
		ms = 1500
	}
	return time.Duration(ms) * time.Millisecond
}

type nsHelperProc struct {
	cmd    *exec.Cmd
	events chan string
}

type fixtureListenerChecker struct {
	mu    sync.Mutex
	ready bool
	port  int
	seq   int
}

func (c *fixtureListenerChecker) TProxyReadiness(_ context.Context, port int) (ListenerReadiness, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seq++
	if !c.ready || c.port != port || port == 0 {
		return notReadyReadiness(port, "fixture_listener_not_ready"), nil
	}
	snap := readyReadiness(port, fmt.Sprintf("fixture-%d", c.seq))
	snap.Evidence = "namespace-test"
	return snap, nil
}

func (c *fixtureListenerChecker) set(port int, ready bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.port = port
	c.ready = ready
}

type nsHoldProc struct {
	cmd    *exec.Cmd
	in     io.WriteCloser
	events chan string
}

func (h *nsHoldProc) send(payload string, timeout time.Duration) (string, error) {
	if h.in == nil {
		return "", errors.New("hold helper stdin closed")
	}
	if _, err := fmt.Fprintf(h.in, "SEND %s\n", payload); err != nil {
		return "", err
	}
	line, ok := waitChannel(h.events, "RESP "+payload, timeout)
	if !ok {
		return "", fmt.Errorf("no response for payload %q", payload)
	}
	if strings.Contains(line, " ERR ") {
		return "", errors.New(line)
	}
	return line, nil
}

func (h *nsHoldProc) fire(payload string) error {
	if h.in == nil {
		return errors.New("hold helper stdin closed")
	}
	if _, err := fmt.Fprintf(h.in, "FIRE %s\n", payload); err != nil {
		return err
	}
	line, ok := waitChannel(h.events, "SENT "+payload, time.Second)
	if !ok {
		return fmt.Errorf("no send confirmation for payload %q", payload)
	}
	if strings.Contains(line, " ERR ") {
		return errors.New(line)
	}
	return nil
}

func (h *nsHoldProc) close() {
	if h.in != nil {
		_, _ = io.WriteString(h.in, "CLOSE\n")
		_ = h.in.Close()
		h.in = nil
	}
}

type nsFixture struct {
	t             *testing.T
	exe           string
	clientPID     int
	client2PID    int
	upstreamPID   int
	helperProcs   []*exec.Cmd
	holds         []*nsHoldProc
	upstream      *nsHelperProc
	checker       *fixtureListenerChecker
	backend       *Backend
	tcpLn         net.Listener
	udpConn       *net.UDPConn
	tcpEvents     chan string
	udpEvents     chan string
	foreignTables []string
}

func commandOutput(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (f *nsFixture) run(args ...string) (string, error) {
	return commandOutput(args[0], args[1:]...)
}

func (f *nsFixture) mustRun(args ...string) string {
	f.t.Helper()
	out, err := f.run(args...)
	if err != nil {
		f.t.Fatalf("command %q failed: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

func (f *nsFixture) runNS(pid int, args ...string) (string, error) {
	nsArgs := append([]string{"-t", strconv.Itoa(pid), "-n", "--"}, args...)
	return f.run(append([]string{"nsenter"}, nsArgs...)...)
}

func (f *nsFixture) mustRunNS(pid int, args ...string) {
	f.t.Helper()
	out, err := f.runNS(pid, args...)
	if err != nil {
		f.t.Fatalf("nsenter %d command %q failed: %v\n%s", pid, strings.Join(args, " "), err, out)
	}
}

func newNSFixture(t *testing.T) *nsFixture {
	t.Helper()
	for _, tool := range []string{"nft", "ip", "unshare", "nsenter"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("namespace test requires %s in PATH: %v", tool, err)
		}
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	f := &nsFixture{
		t:       t,
		exe:     exe,
		checker: &fixtureListenerChecker{},
	}
	f.backend = NewPlatformBackend(f.checker)
	if err := f.setup(); err != nil {
		cleanupOutput := f.cleanup()
		if strings.Contains(err.Error(), "Operation not permitted") || strings.Contains(err.Error(), "Permission denied") || strings.Contains(cleanupOutput, "Operation not permitted") {
			t.Skipf("namespace test requires CAP_NET_ADMIN/CAP_SYS_ADMIN in an isolated user/network namespace: %v", err)
		}
		t.Fatalf("namespace fixture setup failed: %v\ncleanup: %s", err, cleanupOutput)
	}
	t.Cleanup(func() {
		f.cleanup()
	})
	return f
}

func (f *nsFixture) startSleepNamespace() (int, error) {
	cmd := exec.Command("unshare", "-n", "sleep", "600")
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	f.helperProcs = append(f.helperProcs, cmd)
	return cmd.Process.Pid, nil
}

func (f *nsFixture) setup() error {
	clientPID, err := f.startSleepNamespace()
	if err != nil {
		return fmt.Errorf("start client namespace: %w", err)
	}
	client2PID, err := f.startSleepNamespace()
	if err != nil {
		return fmt.Errorf("start second client namespace: %w", err)
	}
	upstreamPID, err := f.startSleepNamespace()
	if err != nil {
		return fmt.Errorf("start upstream namespace: %w", err)
	}
	f.clientPID, f.client2PID, f.upstreamPID = clientPID, client2PID, upstreamPID

	steps := [][]string{
		{"ip", "link", "add", "veth-cli", "type", "veth", "peer", "name", "cli0"},
		{"ip", "link", "set", "cli0", "netns", strconv.Itoa(clientPID)},
		{"ip", "link", "add", "veth-cli2", "type", "veth", "peer", "name", "cli20"},
		{"ip", "link", "set", "cli20", "netns", strconv.Itoa(client2PID)},
		{"ip", "link", "add", "r-wan", "type", "veth", "peer", "name", "up0"},
		{"ip", "link", "set", "up0", "netns", strconv.Itoa(upstreamPID)},
		{"ip", "link", "add", "br-lan", "type", "bridge"},
		{"ip", "link", "set", "veth-cli", "master", "br-lan"},
		{"ip", "link", "set", "veth-cli2", "master", "br-lan"},
		{"ip", "link", "set", "veth-cli2", "up"},
		{"ip", "addr", "add", nsRouterLANIP + "/24", "dev", "br-lan"},
		{"ip", "link", "set", "br-lan", "up"},
		{"ip", "link", "set", "veth-cli", "up"},
		{"ip", "addr", "add", nsRouterWANIP + "/24", "dev", "r-wan"},
		{"ip", "link", "set", "r-wan", "up"},
	}
	for _, step := range steps {
		if out, err := f.run(step...); err != nil {
			return fmt.Errorf("%s: %w: %s", strings.Join(step, " "), err, out)
		}
	}
	clientSteps := [][]string{
		{"ip", "link", "set", "lo", "up"},
		{"ip", "link", "set", "cli0", "address", nsClientMAC},
		{"ip", "addr", "add", nsClientIP + "/24", "dev", "cli0"},
		{"ip", "link", "set", "cli0", "up"},
		{"ip", "route", "add", "default", "via", nsRouterLANIP},
	}
	for _, step := range clientSteps {
		if out, err := f.runNS(clientPID, step...); err != nil {
			return fmt.Errorf("client %s: %w: %s", strings.Join(step, " "), err, out)
		}
	}
	client2Steps := [][]string{
		{"ip", "link", "set", "lo", "up"},
		{"ip", "link", "set", "cli20", "address", nsClient2MAC},
		{"ip", "addr", "add", nsClient2IP + "/24", "dev", "cli20"},
		{"ip", "link", "set", "cli20", "up"},
		{"ip", "route", "add", "default", "via", nsRouterLANIP},
	}
	for _, step := range client2Steps {
		if out, err := f.runNS(client2PID, step...); err != nil {
			return fmt.Errorf("client2 %s: %w: %s", strings.Join(step, " "), err, out)
		}
	}
	upstreamSteps := [][]string{
		{"ip", "link", "set", "lo", "up"},
		{"ip", "addr", "add", nsUpstreamIP + "/24", "dev", "up0"},
		{"ip", "link", "set", "up0", "up"},
		{"ip", "route", "add", "default", "via", nsRouterWANIP},
	}
	for _, step := range upstreamSteps {
		if out, err := f.runNS(upstreamPID, step...); err != nil {
			return fmt.Errorf("upstream %s: %w: %s", strings.Join(step, " "), err, out)
		}
	}

	// These sysctls live only in this isolated test network namespace. Disable
	// bridge netfilter so the routed br-lan test traffic uses normal IP
	// prerouting TPROXY delivery; enabled br_netfilter orphans the TPROXY
	// socket association (known kernel interaction, refused by production
	// preflight). The host namespace setting is never touched.
	for _, path := range []string{
		"/proc/sys/net/ipv4/ip_forward",
		"/proc/sys/net/ipv4/conf/all/rp_filter",
		"/proc/sys/net/ipv4/conf/default/rp_filter",
		"/proc/sys/net/ipv4/conf/br-lan/rp_filter",
		"/proc/sys/net/ipv4/conf/r-wan/rp_filter",
		"/proc/sys/net/bridge/bridge-nf-call-iptables",
		"/proc/sys/net/bridge/bridge-nf-call-ip6tables",
	} {
		value := "1\n"
		if strings.HasSuffix(path, "rp_filter") || strings.Contains(path, "/bridge/") {
			value = "0\n"
		}
		if err := os.WriteFile(path, []byte(value), 0o644); err != nil {
			if strings.HasSuffix(path, "ip_forward") {
				return fmt.Errorf("enable isolated forwarding: %w", err)
			}
			if strings.Contains(path, "/bridge/") && !os.IsNotExist(err) {
				return fmt.Errorf("disable isolated bridge netfilter: %w", err)
			}
		}
	}

	// Start one upstream helper that listens on the fixed test ports.
	cmd := exec.Command("nsenter", "-t", strconv.Itoa(upstreamPID), "-n", "--", f.exe, "-test.run=^TestNamespaceHelper$")
	cmd.Env = append(os.Environ(), "POLICY_NS_HELPER=1", "POLICY_HELPER_MODE=upstream-multi")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("upstream stdout pipe: %w", err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start upstream helper: %w", err)
	}
	events := make(chan string, 512)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line != "" {
				events <- line
			}
		}
	}()
	f.upstream = &nsHelperProc{cmd: cmd, events: events}
	if line, ok := waitChannel(events, "READY", 5*time.Second); !ok {
		return fmt.Errorf("upstream helper did not become ready (last=%q)", line)
	}

	// Warm the direct path and ARP/bridge/upstream forwarding before policy.
	out := f.clientUDP(nsUpstreamIP, 9999, 2000, "warmup")
	if !strings.HasPrefix(out, "OK ") || !strings.Contains(out, "upstream:9999") {
		return fmt.Errorf("baseline client UDP direct warmup failed: %s", out)
	}
	if _, ok := waitChannel(events, "udp 9999", 2*time.Second); !ok {
		return fmt.Errorf("baseline upstream UDP event missing")
	}
	out = f.clientTCP(nsUpstreamIP, 8080, 2000)
	if !strings.HasPrefix(out, "OK ") || !strings.Contains(out, "upstream:8080") {
		return fmt.Errorf("baseline client TCP direct warmup failed: %s", out)
	}
	if _, ok := waitChannel(events, "tcp 8080", 2*time.Second); !ok {
		return fmt.Errorf("baseline upstream TCP event missing")
	}
	// Warm client2 ARP/bridge/upstream forwarding as well.
	out = f.clientUDPNS(client2PID, nsUpstreamIP, 9999, 2000, "warmup2")
	if !strings.HasPrefix(out, "OK ") || !strings.Contains(out, "upstream:9999") {
		return fmt.Errorf("baseline client2 UDP direct warmup failed: %s", out)
	}
	if _, ok := waitChannel(events, "udp 9999", 2*time.Second); !ok {
		return fmt.Errorf("baseline upstream UDP event for client2 missing")
	}
	out = f.clientTCPNS(client2PID, nsUpstreamIP, 8080, 2000)
	if !strings.HasPrefix(out, "OK ") || !strings.Contains(out, "upstream:8080") {
		return fmt.Errorf("baseline client2 TCP direct warmup failed: %s", out)
	}
	if _, ok := waitChannel(events, "tcp 8080", 2*time.Second); !ok {
		return fmt.Errorf("baseline upstream TCP event for client2 missing")
	}
	drainChannel(events)
	return nil
}

func (f *nsFixture) cleanup() string {
	var out []string
	for _, h := range f.holds {
		h.close()
		if h.cmd != nil && h.cmd.Process != nil {
			_ = h.cmd.Process.Kill()
			_, _ = h.cmd.Process.Wait()
		}
	}
	f.closeListeners()
	if f.upstream != nil && f.upstream.cmd != nil && f.upstream.cmd.Process != nil {
		_ = f.upstream.cmd.Process.Kill()
		_, _ = f.upstream.cmd.Process.Wait()
	}
	for _, p := range f.helperProcs {
		if p.Process != nil {
			_ = p.Process.Kill()
			_, _ = p.Process.Wait()
		}
	}
	for _, table := range []string{TableName, "fw4", "foreign_keep", "foreign_hook", "foreign_mark", "foreign_ct", "foreign_test"} {
		if o, err := f.run("nft", "delete", "table", "inet", table); err != nil {
			out = append(out, fmt.Sprintf("nft delete %s: %v %s", table, err, o))
		}
	}
	_, _ = f.run("nft", "delete", "table", "ip", "ns_nat")
	for _, table := range f.foreignTables {
		if o, err := f.run("nft", "delete", "table", "inet", table); err != nil {
			out = append(out, fmt.Sprintf("nft delete %s: %v %s", table, err, o))
		}
	}
	for _, args := range [][]string{
		{"ip", "-4", "rule", "del", "fwmark", "0x1000", "lookup", "1000"},
		{"ip", "-4", "route", "del", "local", "default", "dev", "lo", "table", "1000"},
		{"ip", "-4", "rule", "del", "fwmark", "0x2000", "lookup", "200"},
		{"ip", "-4", "route", "del", "blackhole", "192.0.2.0/24", "table", "200"},
		{"ip", "link", "del", "br-lan"},
		{"ip", "link", "del", "r-wan"},
		{"ip", "link", "del", "veth-cli2"},
		{"ip", "link", "del", "veth-cli"},
	} {
		_, _ = f.run(args...)
	}
	return strings.Join(out, "\n")
}

func (f *nsFixture) runClientHelper(mode string, env ...string) string {
	return f.runClientHelperNS(f.clientPID, mode, env...)
}

func (f *nsFixture) runClientHelperNS(pid int, mode string, env ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "nsenter", "-t", strconv.Itoa(pid), "-n", "--", f.exe, "-test.run=^TestNamespaceHelper$")
	cmd.Env = append(os.Environ(), "POLICY_NS_HELPER=1", "POLICY_HELPER_MODE="+mode)
	cmd.Env = append(cmd.Env, env...)
	out, _ := cmd.CombinedOutput()
	return strings.TrimSpace(string(out))
}

func (f *nsFixture) clientTCP(dst string, port int, timeoutMs int) string {
	return f.runClientHelper("client-tcp",
		"POLICY_HELPER_DST_IP="+dst,
		"POLICY_HELPER_DST_PORT="+strconv.Itoa(port),
		"POLICY_HELPER_TIMEOUT_MS="+strconv.Itoa(timeoutMs),
	)
}

func (f *nsFixture) clientUDP(dst string, port int, timeoutMs int, payload string) string {
	return f.runClientHelper("client-udp",
		"POLICY_HELPER_DST_IP="+dst,
		"POLICY_HELPER_DST_PORT="+strconv.Itoa(port),
		"POLICY_HELPER_TIMEOUT_MS="+strconv.Itoa(timeoutMs),
		"POLICY_HELPER_PAYLOAD="+payload,
	)
}

func (f *nsFixture) clientTCPNS(pid int, dst string, port int, timeoutMs int) string {
	return f.runClientHelperNS(pid, "client-tcp",
		"POLICY_HELPER_DST_IP="+dst,
		"POLICY_HELPER_DST_PORT="+strconv.Itoa(port),
		"POLICY_HELPER_TIMEOUT_MS="+strconv.Itoa(timeoutMs),
	)
}

func (f *nsFixture) clientUDPNS(pid int, dst string, port int, timeoutMs int, payload string) string {
	return f.runClientHelperNS(pid, "client-udp",
		"POLICY_HELPER_DST_IP="+dst,
		"POLICY_HELPER_DST_PORT="+strconv.Itoa(port),
		"POLICY_HELPER_TIMEOUT_MS="+strconv.Itoa(timeoutMs),
		"POLICY_HELPER_PAYLOAD="+payload,
	)
}

func (f *nsFixture) sendInvalidUDP(src, dst string, port int) string {
	return f.runClientHelperNS(f.clientPID, "send-invalid-udp",
		"POLICY_HELPER_SRC_IP="+src, "POLICY_HELPER_DST_IP="+dst,
		"POLICY_HELPER_DST_PORT="+strconv.Itoa(port))
}

func (f *nsFixture) startFTPCtrl() (*nsHoldProc, error) {
	cmd := exec.Command("nsenter", "-t", strconv.Itoa(f.clientPID), "-n", "--", f.exe, "-test.run=^TestNamespaceHelper$")
	cmd.Env = append(os.Environ(), "POLICY_NS_HELPER=1", "POLICY_HELPER_MODE=ftp-ctrl",
		"POLICY_HELPER_DST_IP="+nsUpstreamIP, "POLICY_HELPER_DST_PORT=2121")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	events := make(chan string, 64)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line != "" {
				events <- line
			}
		}
	}()
	h := &nsHoldProc{cmd: cmd, in: stdin, events: events}
	line, ok := waitChannel(events, "READY", 3*time.Second)
	if !ok || strings.Contains(line, "READY ERR") {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		return nil, fmt.Errorf("ftp control helper not ready: %q", line)
	}
	f.holds = append(f.holds, h)
	return h, nil
}

func (f *nsFixture) startHold(pid int, proto, dst string, port int) (*nsHoldProc, error) {
	mode := "hold-" + proto
	cmd := exec.Command("nsenter", "-t", strconv.Itoa(pid), "-n", "--", f.exe, "-test.run=^TestNamespaceHelper$")
	cmd.Env = append(os.Environ(), "POLICY_NS_HELPER=1", "POLICY_HELPER_MODE="+mode,
		"POLICY_HELPER_DST_IP="+dst, "POLICY_HELPER_DST_PORT="+strconv.Itoa(port), "POLICY_HELPER_TIMEOUT_MS=3000")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	events := make(chan string, 64)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line != "" {
				events <- line
			}
		}
	}()
	h := &nsHoldProc{cmd: cmd, in: stdin, events: events}
	line, ok := waitChannel(events, "READY", 3*time.Second)
	if !ok || strings.Contains(line, "READY ERR") {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		return nil, fmt.Errorf("hold helper %s not ready: %q", proto, line)
	}
	f.holds = append(f.holds, h)
	return h, nil
}

func (f *nsFixture) startListeners(port int) {
	f.t.Helper()
	f.closeListeners()
	lcTCP := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		var setErr error
		if err := c.Control(func(fd uintptr) {
			setErr = syscall.SetsockoptInt(int(fd), syscall.SOL_IP, ipTransparent, 1)
		}); err != nil {
			return err
		}
		return setErr
	}}
	ln, err := lcTCP.Listen(context.Background(), "tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		f.t.Fatalf("start transparent TCP listener: %v", err)
	}
	lcUDP := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		var setErr error
		if err := c.Control(func(fd uintptr) {
			if err := syscall.SetsockoptInt(int(fd), syscall.SOL_IP, ipTransparent, 1); err != nil {
				setErr = err
				return
			}
			setErr = syscall.SetsockoptInt(int(fd), syscall.SOL_IP, ipRecvOrigDst, 1)
		}); err != nil {
			return err
		}
		return setErr
	}}
	pc, err := lcUDP.ListenPacket(context.Background(), "udp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		_ = ln.Close()
		f.t.Fatalf("start transparent UDP listener: %v", err)
	}
	udpConn, ok := pc.(*net.UDPConn)
	if !ok {
		_ = ln.Close()
		_ = pc.Close()
		f.t.Fatalf("unexpected UDP listener type %T", pc)
	}
	f.tcpLn = ln
	f.udpConn = udpConn
	f.tcpEvents = make(chan string, 128)
	f.udpEvents = make(chan string, 128)

	go func(ln net.Listener, events chan string) {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			events <- fmt.Sprintf("tcp %s %s", conn.RemoteAddr().String(), conn.LocalAddr().String())
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					payload := strings.TrimSpace(line)
					if payload == "" {
						continue
					}
					events <- "PROXYDATA " + payload
					_ = c.SetWriteDeadline(time.Now().Add(time.Second))
					_, _ = io.WriteString(c, "proxy-tcp:"+payload+"\n")
				}
			}(conn)
		}
	}(ln, f.tcpEvents)
	go func(conn *net.UDPConn, events chan string) {
		buf := make([]byte, 2048)
		oob := make([]byte, 128)
		for {
			n, oobn, _, src, err := conn.ReadMsgUDP(buf, oob)
			if err != nil {
				return
			}
			dst := origDstFromOOB(oob[:oobn])
			events <- fmt.Sprintf("udp %s %s %s", src.String(), dst, strings.TrimSpace(string(buf[:n])))
		}
	}(udpConn, f.udpEvents)
	f.checker.set(port, true)
}

func (f *nsFixture) closeListeners() {
	f.checker.set(0, false)
	if f.tcpLn != nil {
		_ = f.tcpLn.Close()
		f.tcpLn = nil
	}
	if f.udpConn != nil {
		_ = f.udpConn.Close()
		f.udpConn = nil
	}
}

func origDstFromOOB(oob []byte) string {
	msgs, err := syscall.ParseSocketControlMessage(oob)
	if err != nil {
		return "unknown"
	}
	for _, m := range msgs {
		if m.Header.Level == syscall.SOL_IP && m.Header.Type == ipRecvOrigDst && len(m.Data) >= 8 {
			port := int(binary.BigEndian.Uint16(m.Data[2:4]))
			ip := net.IPv4(m.Data[4], m.Data[5], m.Data[6], m.Data[7])
			return fmt.Sprintf("%s:%d", ip.String(), port)
		}
	}
	return "unknown"
}

func waitChannel(ch <-chan string, substr string, timeout time.Duration) (string, bool) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case line, ok := <-ch:
			if !ok {
				return "", false
			}
			if strings.Contains(line, substr) {
				return line, true
			}
		case <-timer.C:
			return "", false
		}
	}
}

func drainChannel(ch <-chan string) []string {
	var out []string
	for {
		select {
		case line, ok := <-ch:
			if !ok {
				return out
			}
			out = append(out, line)
		default:
			return out
		}
	}
}

func assertNoChannelEvent(t *testing.T, ch <-chan string, substr string, wait time.Duration) {
	t.Helper()
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		select {
		case line := <-ch:
			if strings.Contains(line, substr) {
				t.Fatalf("unexpected event %q (substring %q)", line, substr)
			}
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func (f *nsFixture) assertNoProjectResources(t *testing.T) {
	t.Helper()
	if out, err := f.run("nft", "list", "table", "inet", "vpnmanager"); err == nil {
		t.Fatalf("project table unexpectedly present: %s", out)
	}
	rulesOut, err := f.run("ip", "-4", "rule", "show")
	if err != nil {
		t.Fatalf("ip rule show: %v %s", err, rulesOut)
	}
	if strings.Contains(rulesOut, "fwmark 0x1000 lookup 1000") {
		t.Fatalf("project ip rule unexpectedly present:\n%s", rulesOut)
	}
	routesOut, _ := f.run("ip", "-4", "route", "show", "table", "1000")
	if strings.Contains(routesOut, "local default dev lo") {
		t.Fatalf("project route unexpectedly present:\n%s", routesOut)
	}
}

func (f *nsFixture) addForeignNft(t *testing.T, name, script string) {
	t.Helper()
	cmd := exec.Command("nft", "-f", "-")
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("install foreign nft table %s: %v\n%s", name, err, out)
	}
	f.foreignTables = append(f.foreignTables, name)
}

func (f *nsFixture) addForeignRouting(t *testing.T) {
	t.Helper()
	f.mustRun("ip", "-4", "rule", "add", "fwmark", "0x2000", "lookup", "200")
	f.mustRun("ip", "-4", "route", "add", "blackhole", "192.0.2.0/24", "table", "200")
}

func (f *nsFixture) foreignSnapshot(t *testing.T) string {
	t.Helper()
	nftOut, err := f.run("nft", "-j", "list", "table", "inet", "foreign_keep")
	if err != nil {
		t.Fatalf("snapshot foreign nft table: %v %s", err, nftOut)
	}
	rulesOut := f.mustRun("ip", "-4", "rule", "show")
	var keepRules []string
	for _, line := range strings.Split(rulesOut, "\n") {
		if strings.Contains(line, "fwmark 0x2000") && strings.Contains(line, "lookup 200") {
			keepRules = append(keepRules, strings.TrimSpace(line))
		}
	}
	routesOut := f.mustRun("ip", "-4", "route", "show", "table", "200")
	return nftOut + "\n" + strings.Join(keepRules, "\n") + "\n" + routesOut
}

func (f *nsFixture) applyPlan(t *testing.T, d Desired) (Plan, Applied) {
	t.Helper()
	plan, err := f.backend.Stage(context.Background(), d)
	if err != nil {
		t.Fatalf("Stage generation %d: %v", d.Generation, err)
	}
	applied, err := f.backend.Apply(context.Background(), plan)
	if err != nil {
		t.Fatalf("Apply generation %d: %v", d.Generation, err)
	}
	return plan, applied
}

func (f *nsFixture) assertHealthy(t *testing.T, gen uint64) {
	t.Helper()
	st, err := f.backend.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Mismatch || !st.Present || !st.Owned || st.Generation != gen || st.ExpectedGeneration != gen || (st.Mode == ModeCapture && !st.ListenerReady) {
		t.Fatalf("unhealthy status after generation %d: %+v", gen, st)
	}
}

func timeAfter(ms int) time.Duration { return time.Duration(ms) * time.Millisecond }

func TestNamespaceTPROXYPacketPath(t *testing.T) {
	f := newNSFixture(t)
	f.addForeignNft(t, "foreign_keep", `table inet foreign_keep {
	chain input {
		type filter hook input priority 10; policy accept;
	}
}`)
	f.addForeignRouting(t)
	foreignBefore := f.foreignSnapshot(t)

	f.startListeners(nsTProxyPort)
	ctx := context.Background()
	d1 := Desired{
		Mode:       ModeCapture,
		Generation: 1,
		UDPPorts:   []PortRange{{From: 6000, To: 6000}},
		ProxyMACs:  []string{nsClientMAC},
		TProxyPort: nsTProxyPort,
	}
	plan1, err := f.backend.Stage(ctx, d1)
	if err != nil {
		t.Fatalf("Stage generation 1: %v", err)
	}
	f.assertNoProjectResources(t)
	if _, err := f.backend.Apply(ctx, plan1); err != nil {
		t.Fatalf("Apply generation 1: %v", err)
	}
	f.assertHealthy(t, 1)

	// 0. Router-local management destinations bypass TPROXY. Bind local
	// services on the router bridge address; client traffic to them must
	// arrive locally even for selected TCP and allowlisted UDP ports.
	localTCP := func(port int) {
		ln, err := net.Listen("tcp4", net.JoinHostPort(nsRouterLANIP, strconv.Itoa(port)))
		if err != nil {
			t.Fatalf("router-local TCP bind %d: %v", port, err)
		}
		t.Cleanup(func() { _ = ln.Close() })
		go func() {
			for {
				conn, err := ln.Accept()
				if err != nil {
					return
				}
				_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
				_, _ = conn.Write([]byte(fmt.Sprintf("router-local:%d\n", port)))
				_ = conn.Close()
			}
		}()
	}
	localTCP(22)
	localTCP(80)
	localUDP, err := net.ListenPacket("udp4", net.JoinHostPort(nsRouterLANIP, "6000"))
	if err != nil {
		t.Fatalf("router-local UDP bind: %v", err)
	}
	t.Cleanup(func() { _ = localUDP.Close() })
	go func() {
		buf := make([]byte, 2048)
		for {
			n, src, err := localUDP.ReadFrom(buf)
			if err != nil {
				return
			}
			_, _ = localUDP.WriteTo([]byte("router-local-udp:"+strings.TrimSpace(string(buf[:n]))), src)
		}
	}()
	drainChannel(f.tcpEvents)
	drainChannel(f.udpEvents)
	for _, port := range []int{22, 80} {
		out := f.clientTCP(nsRouterLANIP, port, 1500)
		if !strings.HasPrefix(out, "OK ") || !strings.Contains(out, fmt.Sprintf("router-local:%d", port)) {
			t.Fatalf("router-local TCP port %d did not reach local service: %s", port, out)
		}
	}
	localOut := f.clientUDP(nsRouterLANIP, 6000, 1500, "local-u")
	if !strings.HasPrefix(localOut, "OK ") || !strings.Contains(localOut, "router-local-udp:local-u") {
		t.Fatalf("router-local UDP did not reach local service: %s", localOut)
	}
	assertNoChannelEvent(t, f.tcpEvents, "tcp ", 250*time.Millisecond)
	assertNoChannelEvent(t, f.udpEvents, "udp ", 250*time.Millisecond)

	// 1. Selected TCP is intercepted and original destination is preserved.
	drainChannel(f.upstream.events)
	drainChannel(f.tcpEvents)
	out := f.clientTCP(nsUpstreamIP, 8080, 1500)
	if !strings.HasPrefix(out, "OK ") || !strings.Contains(out, "proxy-tcp") {
		t.Fatalf("selected TCP was not intercepted: %s", out)
	}
	ev, ok := waitChannel(f.tcpEvents, "tcp ", 2*time.Second)
	if !ok {
		t.Fatal("transparent TCP listener did not receive selected connection")
	}
	if !strings.Contains(ev, nsUpstreamIP+":8080") {
		t.Fatalf("original destination was not preserved in listener local address: %q", ev)
	}
	if !strings.Contains(ev, nsClientIP+":") {
		t.Fatalf("client source address missing in listener event: %q", ev)
	}
	assertNoChannelEvent(t, f.upstream.events, "tcp 8080", 250*time.Millisecond)

	// 2. Allowlisted UDP is intercepted with original destination preserved.
	drainChannel(f.upstream.events)
	drainChannel(f.udpEvents)
	out = f.clientUDP(nsUpstreamIP, 6000, 500, "allow-u")
	if strings.HasPrefix(out, "OK ") {
		t.Fatalf("allowlisted UDP unexpectedly received a direct reply: %s", out)
	}
	ev, ok = waitChannel(f.udpEvents, "udp ", 2*time.Second)
	if !ok {
		t.Fatal("transparent UDP listener did not receive allowlisted datagram")
	}
	if !strings.Contains(ev, nsUpstreamIP+":6000") || !strings.Contains(ev, "allow-u") {
		t.Fatalf("UDP interception/original destination mismatch: %q", ev)
	}
	assertNoChannelEvent(t, f.upstream.events, "udp 6000", 250*time.Millisecond)

	// 3. Non-allowlisted UDP stays DIRECT.
	drainChannel(f.upstream.events)
	drainChannel(f.udpEvents)
	out = f.clientUDP(nsUpstreamIP, 9999, 1500, "direct-u")
	if !strings.HasPrefix(out, "OK ") || !strings.Contains(out, "upstream:9999") {
		t.Fatalf("non-allowlisted UDP was not DIRECT: %s", out)
	}
	if _, ok = waitChannel(f.upstream.events, "udp 9999", 2*time.Second); !ok {
		t.Fatal("upstream did not receive non-allowlisted UDP")
	}
	assertNoChannelEvent(t, f.udpEvents, "udp ", 250*time.Millisecond)

	// 4. DNS (UDP/53 and TCP/53) is not intercepted by this slice.
	drainChannel(f.upstream.events)
	drainChannel(f.udpEvents)
	out = f.clientUDP(nsUpstreamIP, 53, 1500, "dns-u")
	if !strings.HasPrefix(out, "OK ") || !strings.Contains(out, "upstream:53") {
		t.Fatalf("DNS UDP was not DIRECT: %s", out)
	}
	if _, ok = waitChannel(f.upstream.events, "udp 53", 2*time.Second); !ok {
		t.Fatal("upstream did not receive DNS UDP")
	}
	assertNoChannelEvent(t, f.udpEvents, "udp ", 250*time.Millisecond)

	drainChannel(f.upstream.events)
	drainChannel(f.tcpEvents)
	out = f.clientTCP(nsUpstreamIP, 53, 1500)
	if !strings.HasPrefix(out, "OK ") || !strings.Contains(out, "upstream:53") {
		t.Fatalf("DNS TCP was not DIRECT: %s", out)
	}
	if _, ok = waitChannel(f.upstream.events, "tcp 53", 2*time.Second); !ok {
		t.Fatal("upstream did not receive DNS TCP")
	}
	assertNoChannelEvent(t, f.tcpEvents, "tcp ", 250*time.Millisecond)

	// 5. Router-originated traffic is excluded from interception.
	drainChannel(f.upstream.events)
	drainChannel(f.tcpEvents)
	conn, err := net.DialTimeout("tcp4", net.JoinHostPort(nsUpstreamIP, "8080"), time.Second)
	if err != nil {
		t.Fatalf("router-originated TCP dial failed: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	data, _ := io.ReadAll(io.LimitReader(conn, 128))
	_ = conn.Close()
	if !strings.Contains(string(data), "upstream:8080") {
		t.Fatalf("router-originated TCP did not reach upstream: %q", data)
	}
	if _, ok = waitChannel(f.upstream.events, "tcp 8080", 2*time.Second); !ok {
		t.Fatal("upstream did not receive router-originated TCP")
	}
	assertNoChannelEvent(t, f.tcpEvents, "tcp ", 250*time.Millisecond)

	drainChannel(f.upstream.events)
	drainChannel(f.udpEvents)
	rc, err := net.DialTimeout("udp4", net.JoinHostPort(nsUpstreamIP, "6000"), time.Second)
	if err != nil {
		t.Fatalf("router-originated UDP dial failed: %v", err)
	}
	_, _ = rc.Write([]byte("router-u"))
	_ = rc.Close()
	if _, ok = waitChannel(f.upstream.events, "udp 6000", 2*time.Second); !ok {
		t.Fatal("upstream did not receive router-originated UDP")
	}
	assertNoChannelEvent(t, f.udpEvents, "udp ", 250*time.Millisecond)

	// 6. Non-selected client traffic is not accidentally intercepted.
	d2 := d1
	d2.Generation = 2
	d2.ProxyMACs = []string{"aa:bb:cc:dd:ee:01"}
	f.applyPlan(t, d2)
	f.assertHealthy(t, 2)
	drainChannel(f.upstream.events)
	drainChannel(f.tcpEvents)
	out = f.clientTCP(nsUpstreamIP, 8080, 1500)
	if !strings.HasPrefix(out, "OK ") || !strings.Contains(out, "upstream:8080") {
		t.Fatalf("non-selected TCP was not DIRECT: %s", out)
	}
	if _, ok = waitChannel(f.upstream.events, "tcp 8080", 2*time.Second); !ok {
		t.Fatal("upstream did not receive non-selected TCP")
	}
	assertNoChannelEvent(t, f.tcpEvents, "tcp ", 250*time.Millisecond)
	drainChannel(f.upstream.events)
	drainChannel(f.udpEvents)
	out = f.clientUDP(nsUpstreamIP, 6000, 1500, "nonselect-u")
	if !strings.HasPrefix(out, "OK ") || !strings.Contains(out, "upstream:6000") {
		t.Fatalf("non-selected allowlisted UDP was not DIRECT: %s", out)
	}
	if _, ok = waitChannel(f.upstream.events, "udp 6000", 2*time.Second); !ok {
		t.Fatal("upstream did not receive non-selected UDP")
	}
	assertNoChannelEvent(t, f.udpEvents, "udp ", 250*time.Millisecond)

	// 7. Always DIRECT overrides both TCP proxy selection and UDP allowlist.
	d3 := d1
	d3.Generation = 3
	d3.AlwaysDirect = []string{nsClientMAC}
	f.applyPlan(t, d3)
	f.assertHealthy(t, 3)
	drainChannel(f.upstream.events)
	drainChannel(f.tcpEvents)
	out = f.clientTCP(nsUpstreamIP, 8080, 1500)
	if !strings.HasPrefix(out, "OK ") || !strings.Contains(out, "upstream:8080") {
		t.Fatalf("Always DIRECT TCP was not DIRECT: %s", out)
	}
	if _, ok = waitChannel(f.upstream.events, "tcp 8080", 2*time.Second); !ok {
		t.Fatal("upstream did not receive Always DIRECT TCP")
	}
	assertNoChannelEvent(t, f.tcpEvents, "tcp ", 250*time.Millisecond)
	drainChannel(f.upstream.events)
	drainChannel(f.udpEvents)
	out = f.clientUDP(nsUpstreamIP, 6000, 1500, "always-u")
	if !strings.HasPrefix(out, "OK ") || !strings.Contains(out, "upstream:6000") {
		t.Fatalf("Always DIRECT did not override UDP allowlist: %s", out)
	}
	if _, ok = waitChannel(f.upstream.events, "udp 6000", 2*time.Second); !ok {
		t.Fatal("upstream did not receive Always DIRECT UDP")
	}
	assertNoChannelEvent(t, f.udpEvents, "udp ", 250*time.Millisecond)

	// 8. Terminal failure when the transparent listener disappears: selected
	// PROXY traffic is dropped, never falling through to DIRECT.
	d4 := d1
	d4.Generation = 4
	plan4, _ := f.applyPlan(t, d4)
	f.assertHealthy(t, 4)
	f.closeListeners()
	drainChannel(f.upstream.events)
	drainChannel(f.tcpEvents)
	out = f.clientTCP(nsUpstreamIP, 8080, 700)
	if strings.HasPrefix(out, "OK ") || strings.Contains(out, "upstream:8080") {
		t.Fatalf("listener loss fell through to DIRECT on TCP: %s", out)
	}
	assertNoChannelEvent(t, f.upstream.events, "tcp 8080", 300*time.Millisecond)
	drainChannel(f.upstream.events)
	drainChannel(f.udpEvents)
	out = f.clientUDP(nsUpstreamIP, 6000, 700, "loss-u")
	if strings.HasPrefix(out, "OK ") || strings.Contains(out, "upstream:6000") {
		t.Fatalf("listener loss fell through to DIRECT on UDP: %s", out)
	}
	assertNoChannelEvent(t, f.upstream.events, "udp 6000", 300*time.Millisecond)
	st, err := f.backend.Status(ctx)
	if err != nil || !st.Mismatch || st.ListenerReady || len(st.Details) == 0 {
		t.Fatalf("Status did not detect listener loss: %+v err=%v", st, err)
	}

	// Restart listener and verify Status is healthy again.
	f.startListeners(nsTProxyPort)
	f.assertHealthy(t, 4)

	// 9. Repeated Apply is idempotent; repeated Remove is idempotent; foreign
	// resources and unrelated traffic state remain unchanged.
	if _, err := f.backend.Apply(ctx, plan4); err != nil {
		t.Fatalf("repeated Apply: %v", err)
	}
	nftOut := f.mustRun("nft", "list", "table", "inet", "vpnmanager")
	if strings.Count(nftOut, "chain tproxy_tcp") != 1 || strings.Count(nftOut, "chain prerouting") != 1 {
		t.Fatalf("repeated Apply duplicated chains:\n%s", nftOut)
	}
	rulesOut := f.mustRun("ip", "-4", "rule", "show")
	if strings.Count(rulesOut, "fwmark 0x1000 lookup 1000") != 1 {
		t.Fatalf("repeated Apply duplicated ip rules:\n%s", rulesOut)
	}
	if err := f.backend.Remove(ctx); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	f.assertNoProjectResources(t)
	if got := f.foreignSnapshot(t); got != foreignBefore {
		t.Fatalf("foreign resources changed:\nbefore:\n%s\nafter:\n%s", foreignBefore, got)
	}
	st, err = f.backend.Status(ctx)
	if err != nil || st.Present || st.Mismatch || st.Emergency {
		t.Fatalf("Status after Remove: %+v err=%v", st, err)
	}
	if err := f.backend.Remove(ctx); err != nil {
		t.Fatalf("repeated Remove: %v", err)
	}
}

type failOnceRunner struct {
	base     Runner
	mu       sync.Mutex
	active   bool
	name     string
	exactArg string
	wrapped  Runner
}

func newFailOnceRunner() *failOnceRunner {
	r := &failOnceRunner{base: ExecRunner{}, name: "nft", exactArg: "-f -"}
	r.wrapped = r
	return r
}

func (r *failOnceRunner) LookPath(name string) (string, error) { return r.base.LookPath(name) }

func (r *failOnceRunner) arm() {
	r.mu.Lock()
	r.active = true
	r.mu.Unlock()
}

func (r *failOnceRunner) Run(ctx context.Context, cmd Command) ([]byte, []byte, error) {
	r.mu.Lock()
	fail := r.active && cmd.Name == r.name && strings.Join(cmd.Args, " ") == r.exactArg
	if fail {
		r.active = false
	}
	r.mu.Unlock()
	if fail {
		return nil, []byte("injected command failure"), errors.New("exit status 1")
	}
	return r.base.Run(ctx, cmd)
}

func newFailureFixture(t *testing.T) (*nsFixture, *failOnceRunner) {
	t.Helper()
	// Build a fixture with a custom runner for controlled single-command failure.
	// newNSFixture creates NewPlatformBackend; replace it before any policy call.
	f := newNSFixture(t)
	fr := newFailOnceRunner()
	f.backend = NewBackend(fr, OSProbe{}, f.checker)
	return f, fr
}

func TestNamespaceTPROXYListenerGatingStalePartialFailureAndRollback(t *testing.T) {
	f, fr := newFailureFixture(t)
	ctx := context.Background()
	d1 := Desired{
		Mode:       ModeCapture,
		Generation: 1,
		UDPPorts:   []PortRange{{From: 6000, To: 6000}},
		ProxyMACs:  []string{nsClientMAC},
		TProxyPort: nsTProxyPort,
	}

	// Listener readiness is a hard prerequisite for Apply.
	plan1, err := f.backend.Stage(ctx, d1)
	if err != nil {
		t.Fatalf("Stage generation 1: %v", err)
	}
	_, err = f.backend.Apply(ctx, plan1)
	requireCode(t, err, vmerrors.CodeTProxyUnavailable)
	f.assertNoProjectResources(t)

	// Stale plan is rejected after a newer generation is staged.
	d2 := d1
	d2.Generation = 2
	plan2, err := f.backend.Stage(ctx, d2)
	if err != nil {
		t.Fatalf("Stage generation 2: %v", err)
	}
	_, err = f.backend.Apply(ctx, plan1)
	requireCode(t, err, vmerrors.CodeInvalidState)
	f.assertNoProjectResources(t)

	f.startListeners(nsTProxyPort)
	a2, err := f.backend.Apply(ctx, plan2)
	if err != nil {
		t.Fatalf("Apply generation 2: %v", err)
	}
	f.assertHealthy(t, 2)

	// Generation 3, then successful rollback to generation 2.
	d3 := d1
	d3.Generation = 3
	_, a3 := f.applyPlan(t, d3)
	f.assertHealthy(t, 3)
	if err := f.backend.Rollback(ctx, a2); err != nil {
		t.Fatalf("Rollback to generation 2: %v", err)
	}
	f.assertHealthy(t, 2)
	_ = a3

	// Apply failure preserves the previous generation.
	d4 := d1
	d4.Generation = 4
	plan4, err := f.backend.Stage(ctx, d4)
	if err != nil {
		t.Fatalf("Stage generation 4: %v", err)
	}
	fr.arm()
	_, err = f.backend.Apply(ctx, plan4)
	requireCode(t, err, vmerrors.CodeNft)
	f.assertHealthy(t, 2)
	rulesOut := f.mustRun("ip", "-4", "rule", "show")
	if strings.Count(rulesOut, "fwmark 0x1000 lookup 1000") != 1 {
		t.Fatalf("rule state duplicated after failed Apply:\n%s", rulesOut)
	}

	// Apply generation 5, then failed rollback enters explicit emergency and
	// preserves current protective resources. Remove recovers.
	d5 := d1
	d5.Generation = 5
	_, a5 := f.applyPlan(t, d5)
	f.assertHealthy(t, 5)
	fr.arm()
	err = f.backend.Rollback(ctx, a2)
	requireCode(t, err, vmerrors.CodePolicyEmergency)
	st, err := f.backend.Status(ctx)
	if err != nil || !st.Emergency || !st.Mismatch {
		t.Fatalf("failed rollback did not report emergency: %+v err=%v", st, err)
	}
	// Current generation resources remain present.
	nftOut := f.mustRun("nft", "list", "table", "inet", "vpnmanager")
	if !strings.Contains(nftOut, ownerComment(5)) {
		t.Fatalf("protective generation 5 was removed on failed rollback:\n%s", nftOut)
	}
	if err := f.backend.Remove(ctx); err != nil {
		t.Fatalf("Remove after failed rollback: %v", err)
	}
	f.assertNoProjectResources(t)
	st, err = f.backend.Status(ctx)
	if err != nil || st.Emergency || st.Mismatch || st.Present {
		t.Fatalf("status after recovery Remove: %+v err=%v", st, err)
	}
	_ = a5

	// Partial initial Apply failure removes only created resources, then a
	// retry of the still-staged generation succeeds.
	d6 := d1
	d6.Generation = 6
	plan6, err := f.backend.Stage(ctx, d6)
	if err != nil {
		t.Fatalf("Stage generation 6: %v", err)
	}
	fr.arm()
	_, err = f.backend.Apply(ctx, plan6)
	requireCode(t, err, vmerrors.CodeNft)
	f.assertNoProjectResources(t)
	if _, err := f.backend.Apply(ctx, plan6); err != nil {
		t.Fatalf("retry Apply generation 6: %v", err)
	}
	f.assertHealthy(t, 6)
	if err := f.backend.Remove(ctx); err != nil {
		t.Fatalf("final Remove: %v", err)
	}
	f.assertNoProjectResources(t)
}

func TestNamespaceTPROXYForeignAndFW4Refusal(t *testing.T) {
	f := newNSFixture(t)
	ctx := context.Background()
	d := Desired{
		Mode:       ModeCapture,
		Generation: 1,
		UDPPorts:   []PortRange{{From: 6000, To: 6000}},
		ProxyMACs:  []string{nsClientMAC},
		TProxyPort: nsTProxyPort,
	}

	// fw4 INPUT policy drop: TPROXY activation is refused, fw4 is not modified.
	f.addForeignNft(t, "fw4", `table inet fw4 {
	chain input {
		type filter hook input priority filter; policy drop;
	}
}`)
	_, err := f.backend.Stage(ctx, d)
	requireCode(t, err, vmerrors.CodeCapability)
	f.assertNoProjectResources(t)
	if out := f.mustRun("nft", "list", "table", "inet", "fw4"); !strings.Contains(out, "policy drop") {
		t.Fatalf("fw4 table was modified: %s", out)
	}
	f.mustRun("nft", "delete", "table", "inet", "fw4")

	// Empty fw4 INPUT without the VPN Manager admission rule is refused:
	// acceptance of TPROXY-delivered packets is not proven.
	f.addForeignNft(t, "fw4", `table inet fw4 {
	chain input {
		type filter hook input priority filter; policy accept;
	}
}`)
	_, err = f.backend.Stage(ctx, d)
	requireCode(t, err, vmerrors.CodeCapability)
	f.assertNoProjectResources(t)
	f.mustRun("nft", "delete", "table", "inet", "fw4")

	// Supported fw4 extension: chain-prepend admission for TPROXY-marked LAN
	// traffic in an fw4 INPUT drop chain permits Stage without touching fw4.
	// chain-prepend admission for TPROXY-marked LAN
	// traffic in an fw4 INPUT drop chain permits Stage without touching fw4.
	f.addForeignNft(t, "fw4", `table inet fw4 {
	chain input {
		type filter hook input priority filter; policy drop;
		iif "lo" accept
		meta mark 0x1000 iifname "br-lan" meta l4proto { tcp, udp } accept comment "vpnmanager:tproxy-input"
		ct state vmap { established : accept, related : accept, invalid : drop }
		jump handle_reject
	}
	chain handle_reject {
		reject
	}
}`)
	if _, err := f.backend.Stage(ctx, d); err != nil {
		t.Fatalf("Stage with supported fw4 admission rule: %v", err)
	}
	f.assertNoProjectResources(t)
	if out := f.mustRun("nft", "list", "table", "inet", "fw4"); !strings.Contains(out, "vpnmanager:tproxy-input") {
		t.Fatalf("fw4 admission rule lost: %s", out)
	}
	f.mustRun("nft", "delete", "table", "inet", "fw4")

	// Foreign unmarked inet vpnmanager table ownership is never assumed.
	f.addForeignNft(t, "foreign_test", `table inet vpnmanager {
	chain prerouting {
		type filter hook prerouting priority -145; policy accept;
	}
}`)
	_, err = f.backend.Stage(ctx, d)
	requireCode(t, err, vmerrors.CodeTableBusy)
	if out := f.mustRun("nft", "list", "table", "inet", "vpnmanager"); !strings.Contains(out, "chain prerouting") {
		t.Fatalf("foreign vpnmanager table was modified: %s", out)
	}
	f.mustRun("nft", "delete", "table", "inet", "vpnmanager")

	// Foreign hook priority -145 conflict.
	f.addForeignNft(t, "foreign_hook", `table inet foreign_hook {
	chain pre {
		type filter hook prerouting priority -145; policy accept;
	}
}`)
	_, err = f.backend.Stage(ctx, d)
	requireCode(t, err, vmerrors.CodeTableBusy)
	f.assertNoProjectResources(t)
	f.mustRun("nft", "delete", "table", "inet", "foreign_hook")

	// Foreign nftables fwmark 0x1000 conflict.
	f.addForeignNft(t, "foreign_mark", `table inet foreign_mark {
	chain out {
		type filter hook output priority 0; policy accept;
		meta mark set 0x1000
	}
}`)
	_, err = f.backend.Stage(ctx, d)
	requireCode(t, err, vmerrors.CodeMarkBusy)
	f.assertNoProjectResources(t)
	f.mustRun("nft", "delete", "table", "inet", "foreign_mark")

	// Foreign nftables conntrack-mark writer conflict (whole ct mark namespace).
	f.addForeignNft(t, "foreign_ct", `table inet foreign_ct {
	chain pre {
		type filter hook prerouting priority -110; policy accept;
		ct mark set 0x10000000
	}
}`)
	_, err = f.backend.Stage(ctx, d)
	requireCode(t, err, vmerrors.CodeMarkBusy)
	f.assertNoProjectResources(t)
	if out := f.mustRun("nft", "list", "table", "inet", "foreign_ct"); !strings.Contains(out, "ct mark set") {
		t.Fatalf("foreign ct mark table was modified: %s", out)
	}
	f.mustRun("nft", "delete", "table", "inet", "foreign_ct")

	// Foreign ip rule using project fwmark and routing table occupied.
	f.mustRun("ip", "-4", "rule", "add", "fwmark", "0x1000", "lookup", "200")
	_, err = f.backend.Stage(ctx, d)
	requireCode(t, err, vmerrors.CodeMarkBusy)
	f.mustRun("ip", "-4", "rule", "del", "fwmark", "0x1000", "lookup", "200")

	f.mustRun("ip", "-4", "route", "add", "blackhole", "192.0.2.0/24", "table", "1000")
	_, err = f.backend.Stage(ctx, d)
	requireCode(t, err, vmerrors.CodeTableBusy)
	f.mustRun("ip", "-4", "route", "del", "blackhole", "192.0.2.0/24", "table", "1000")

	// Stage still has no kernel resources after all refusals.
	f.assertNoProjectResources(t)
}

// TestNamespaceTask202DirectFallbackAndRecovery proves on an isolated kernel
// packet path that an explicit ModeDirect generation carries VPN-intended TCP
// and UDP over WAN DIRECT after listener loss, keeps DNS/direct exceptions
// working, and that a later capture generation restores TPROXY delivery.
func TestNamespaceTask202DirectFallbackAndRecovery(t *testing.T) {
	f := newNSFixture(t)
	f.addForeignNft(t, "foreign_keep", `table inet foreign_keep {
	chain input {
		type filter hook input priority 10; policy accept;
	}
}`)
	f.addForeignRouting(t)
	foreignBefore := f.foreignSnapshot(t)
	f.startListeners(nsTProxyPort)
	ctx := context.Background()

	capture := Desired{
		Mode:       ModeCapture,
		Generation: 1,
		UDPPorts:   []PortRange{{From: 6000, To: 6000}},
		ProxyMACs:  []string{nsClientMAC},
		TProxyPort: nsTProxyPort,
	}
	_, _ = f.applyPlan(t, capture)
	f.assertHealthy(t, 1)
	drainChannel(f.upstream.events)
	drainChannel(f.tcpEvents)
	out := f.clientTCP(nsUpstreamIP, 8080, 1500)
	if !strings.HasPrefix(out, "OK ") || !strings.Contains(out, "proxy-tcp") {
		t.Fatalf("initial capture TCP was not proxied: %s", out)
	}

	// Unexpected engine exit: listener disappears and the explicit DIRECT
	// policy generation is applied through the same backend transaction.
	f.closeListeners()
	st, err := f.backend.Status(ctx)
	if err != nil || !st.Mismatch || st.ListenerReady {
		t.Fatalf("capture listener loss not detected: %+v err=%v", st, err)
	}
	direct := Desired{
		Mode:       ModeDirect,
		Generation: 2,
		Reason:     xrayDirectFallbackReason,
		UDPPorts:   []PortRange{{From: 6000, To: 6000}},
		ProxyMACs:  []string{nsClientMAC},
		TProxyPort: nsTProxyPort,
	}
	f.applyPlan(t, direct)
	st, err = f.backend.Status(ctx)
	if err != nil || st.Mismatch || !st.Owned || st.Generation != 2 || st.Mode != ModeDirect || st.ListenerReady {
		t.Fatalf("DIRECT generation status = %+v err=%v", st, err)
	}
	if got := f.mustRun("nft", "list", "table", "inet", "vpnmanager"); !strings.Contains(got, ownerComment(2)) || !strings.Contains(got, "| 0x10000000 return") || !strings.Contains(got, "== 0x20000000 meta l4proto tcp goto tproxy_tcp") {
		t.Fatalf("DIRECT generation kernel table lacks D-56 direct marks or saved PROXY dispatch:\n%s", got)
	}

	drainChannel(f.upstream.events)
	drainChannel(f.tcpEvents)
	out = f.clientTCP(nsUpstreamIP, 8080, 1500)
	if !strings.HasPrefix(out, "OK ") || !strings.Contains(out, "upstream:8080") {
		t.Fatalf("DIRECT fallback TCP did not use WAN DIRECT: %s", out)
	}
	if _, ok := waitChannel(f.upstream.events, "tcp 8080", 2*time.Second); !ok {
		t.Fatal("upstream did not receive DIRECT fallback TCP")
	}
	assertNoChannelEvent(t, f.tcpEvents, "tcp ", 200*time.Millisecond)

	drainChannel(f.upstream.events)
	drainChannel(f.udpEvents)
	out = f.clientUDP(nsUpstreamIP, 6000, 1500, "fallback-u")
	if !strings.HasPrefix(out, "OK ") || !strings.Contains(out, "upstream:6000") {
		t.Fatalf("DIRECT fallback allowlisted UDP did not use WAN DIRECT: %s", out)
	}
	if _, ok := waitChannel(f.upstream.events, "udp 6000", 2*time.Second); !ok {
		t.Fatal("upstream did not receive DIRECT fallback UDP")
	}
	assertNoChannelEvent(t, f.udpEvents, "udp ", 200*time.Millisecond)

	drainChannel(f.upstream.events)
	drainChannel(f.udpEvents)
	out = f.clientUDP(nsUpstreamIP, 53, 1500, "fallback-dns")
	if !strings.HasPrefix(out, "OK ") || !strings.Contains(out, "upstream:53") {
		t.Fatalf("DIRECT fallback DNS UDP failed: %s", out)
	}
	assertNoChannelEvent(t, f.udpEvents, "udp ", 200*time.Millisecond)

	if after := f.foreignSnapshot(t); after != foreignBefore {
		t.Fatalf("foreign firewall/routing state changed by DIRECT fallback:\nbefore:\n%s\nafter:\n%s", foreignBefore, after)
	}

	// Explicit recovery: fresh listener and a new capture generation restore PROXY.
	f.startListeners(nsTProxyPort)
	recovery := capture
	recovery.Generation = 3
	f.applyPlan(t, recovery)
	f.assertHealthy(t, 3)
	drainChannel(f.upstream.events)
	drainChannel(f.tcpEvents)
	out = f.clientTCP(nsUpstreamIP, 8080, 1500)
	if !strings.HasPrefix(out, "OK ") || !strings.Contains(out, "proxy-tcp") {
		t.Fatalf("recovery capture TCP was not proxied: %s", out)
	}
	if after := f.foreignSnapshot(t); after != foreignBefore {
		t.Fatalf("foreign state changed during recovery:\nbefore:\n%s\nafter:\n%s", foreignBefore, after)
	}
}
