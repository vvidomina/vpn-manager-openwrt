//go:build linux

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	labRouterAddr  = "10.201.1.1"
	labClientAAddr = "10.201.1.2"
	labClientBAddr = "10.201.2.2"
	labServerAddr  = "10.201.3.2"
	labZone        = 7

	labUDPServerPort = 45000
	labTCPServerPort = 45100

	portTCPBasic  = 43100
	portUDPBasic  = 43101
	portUnrelA    = 43102
	portUnrelB    = 43202
	portDisappear = 43103
	portReplace   = 43104
	portWrongID   = 43105
	portPartial1  = 43106
	portPartial2  = 43107
	portRefusal   = 43108

	replacementAttempts = 200
	disappearAttempts   = 20
	wrongIDAttempts     = 20
	replacementDelay    = 5 * time.Millisecond
)

func writeReady(path string) {
	if path == "" {
		return
	}
	if err := os.WriteFile(path, []byte("ready\n"), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "write ready: %v\n", err)
		os.Exit(1)
	}
}

func helperFail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "helper: "+format+"\n", args...)
	os.Exit(1)
}

// TestTrafficHelper is not a normal test. The integration harness re-executes
// the test binary inside a network namespace to generate real TCP/UDP traffic.
func TestTrafficHelper(t *testing.T) {
	mode := os.Getenv("M05_HELPER")
	if mode == "" {
		return
	}
	ready := os.Getenv("M05_READY")
	switch mode {
	case "udp-server":
		pc, err := net.ListenPacket("udp4", os.Getenv("M05_BIND"))
		if err != nil {
			helperFail("udp-server bind: %v", err)
		}
		writeReady(ready)
		buf := make([]byte, 2048)
		for {
			if _, _, err := pc.ReadFrom(buf); err != nil {
				helperFail("udp-server read: %v", err)
			}
		}
	case "udp-client":
		laddr, err := net.ResolveUDPAddr("udp4", os.Getenv("M05_LOCAL"))
		if err != nil {
			helperFail("udp-client local: %v", err)
		}
		raddr, err := net.ResolveUDPAddr("udp4", os.Getenv("M05_REMOTE"))
		if err != nil {
			helperFail("udp-client remote: %v", err)
		}
		conn, err := net.DialUDP("udp4", laddr, raddr)
		if err != nil {
			helperFail("udp-client dial: %v", err)
		}
		writeReady(ready)
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			switch strings.TrimSpace(scanner.Text()) {
			case "send":
				if _, err := conn.Write([]byte("m05-probe")); err != nil {
					helperFail("udp-client write: %v", err)
				}
			case "close":
				return
			}
		}
	case "tcp-server":
		ln, err := net.Listen("tcp4", os.Getenv("M05_BIND"))
		if err != nil {
			helperFail("tcp-server listen: %v", err)
		}
		writeReady(ready)
		var conns []net.Conn
		for {
			c, err := ln.Accept()
			if err != nil {
				helperFail("tcp-server accept: %v", err)
			}
			conns = append(conns, c)
			go func(conn net.Conn) { _, _ = io.Copy(io.Discard, conn) }(c)
		}
	case "tcp-client":
		laddr, err := net.ResolveTCPAddr("tcp4", os.Getenv("M05_LOCAL"))
		if err != nil {
			helperFail("tcp-client local: %v", err)
		}
		raddr, err := net.ResolveTCPAddr("tcp4", os.Getenv("M05_REMOTE"))
		if err != nil {
			helperFail("tcp-client remote: %v", err)
		}
		d := net.Dialer{LocalAddr: laddr, Timeout: 5 * time.Second}
		conn, err := d.Dial("tcp4", raddr.String())
		if err != nil {
			helperFail("tcp-client dial: %v", err)
		}
		writeReady(ready)
		_, _ = io.Copy(io.Discard, conn)
	default:
		helperFail("unknown mode %q", mode)
	}
}

type helperProc struct {
	name    string
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	outPath string
	errPath string
	waitCh  chan error
	exited  bool
	waitErr error
}

func (h *helperProc) output() string {
	out, _ := os.ReadFile(h.outPath)
	errOut, _ := os.ReadFile(h.errPath)
	return fmt.Sprintf("stdout=%q stderr=%q", strings.TrimSpace(string(out)), strings.TrimSpace(string(errOut)))
}

func (h *helperProc) alive() bool {
	if h.exited {
		return false
	}
	if h.cmd.Process == nil {
		return false
	}
	return syscall.Kill(h.cmd.Process.Pid, 0) == nil
}

func (h *helperProc) stop() {
	if h.stdin != nil {
		_ = h.stdin.Close()
	}
	if !h.exited {
		_ = h.cmd.Process.Kill()
		h.waitErr = <-h.waitCh
		h.exited = true
	}
	if h.waitCh != nil {
		// Drain nothing: the single Wait result was received above or during start.
	}
}

type lab struct {
	t       *testing.T
	bin     string
	testBin string
	tmp     string

	router  string
	clientA string
	clientB string
	server  string

	helpers []*helperProc
}

func runCmd(t *testing.T, timeout time.Duration, name string, args ...string) (string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	if err != nil {
		t.Fatalf("command %s %s failed: %v\nstdout: %s\nstderr: %s", name, strings.Join(args, " "), err, out.String(), errb.String())
	}
	return out.String(), errb.String()
}

func (l *lab) ns(ns string, name string, args ...string) string {
	l.t.Helper()
	full := append([]string{"netns", "exec", ns, name}, args...)
	out, _ := runCmd(l.t, 15*time.Second, "ip", full...)
	return strings.TrimSpace(out)
}

func (l *lab) startHelper(ns, mode string, env ...string) *helperProc {
	l.t.Helper()
	idx := len(l.helpers) + 1
	ready := filepath.Join(l.tmp, fmt.Sprintf("helper-%d.ready", idx))
	outPath := filepath.Join(l.tmp, fmt.Sprintf("helper-%d.out", idx))
	errPath := filepath.Join(l.tmp, fmt.Sprintf("helper-%d.err", idx))
	outFile, err := os.Create(outPath)
	if err != nil {
		l.t.Fatalf("create helper stdout: %v", err)
	}
	errFile, err := os.Create(errPath)
	if err != nil {
		outFile.Close()
		l.t.Fatalf("create helper stderr: %v", err)
	}
	args := []string{"netns", "exec", ns, l.testBin, "-test.run=^TestTrafficHelper$", "-test.timeout=5m"}
	cmd := exec.Command("ip", args...)
	cmd.Env = append(os.Environ(), "M05_HELPER="+mode, "M05_READY="+ready)
	cmd.Env = append(cmd.Env, env...)
	cmd.Stdout = outFile
	cmd.Stderr = errFile

	var stdin io.WriteCloser
	if mode == "udp-client" {
		stdin, err = cmd.StdinPipe()
		if err != nil {
			outFile.Close()
			errFile.Close()
			l.t.Fatalf("stdin pipe: %v", err)
		}
	}
	if err := cmd.Start(); err != nil {
		outFile.Close()
		errFile.Close()
		if stdin != nil {
			stdin.Close()
		}
		l.t.Fatalf("start helper %s/%s: %v", ns, mode, err)
	}
	outFile.Close()
	errFile.Close()

	h := &helperProc{name: mode + "/" + ns, cmd: cmd, stdin: stdin, outPath: outPath, errPath: errPath, waitCh: make(chan error, 1)}
	l.helpers = append(l.helpers, h)
	go func() { h.waitCh <- cmd.Wait() }()

	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(ready); err == nil {
			return h
		}
		select {
		case werr := <-h.waitCh:
			h.exited = true
			h.waitErr = werr
			l.t.Fatalf("helper %s exited before ready (%v): %s", h.name, werr, h.output())
		default:
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			h.waitErr = <-h.waitCh
			h.exited = true
			l.t.Fatalf("helper %s did not become ready: %s", h.name, h.output())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (h *helperProc) send(l *lab) {
	l.t.Helper()
	if h.stdin == nil {
		l.t.Fatalf("helper %s has no stdin control", h.name)
	}
	if _, err := io.WriteString(h.stdin, "send\n"); err != nil {
		l.t.Fatalf("send command to helper %s: %v", h.name, err)
	}
}

func (l *lab) forTest(t *testing.T) *lab {
	cp := *l
	cp.t = t
	return &cp
}

func (l *lab) cleanup() {
	for _, h := range l.helpers {
		h.stop()
	}
	for _, ns := range []string{l.clientB, l.clientA, l.server, l.router} {
		if ns == "" {
			continue
		}
		_ = exec.Command("ip", "netns", "del", ns).Run()
	}
}

func newLab(t *testing.T) *lab {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("namespace integration tests require root (CAP_SYS_ADMIN/CAP_NET_ADMIN) in WSL2")
	}
	for _, tool := range []string{"ip", "nft", "go"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatalf("required tool %s not found: %v", tool, err)
		}
	}
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "m05ctnetlink")
	runCmd(t, 60*time.Second, "go", "build", "-o", bin, ".")
	testBin, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}

	pid := os.Getpid()
	l := &lab{
		t:       t,
		bin:     bin,
		testBin: testBin,
		tmp:     tmp,
		router:  fmt.Sprintf("m05r%d", pid),
		clientA: fmt.Sprintf("m05a%d", pid),
		clientB: fmt.Sprintf("m05b%d", pid),
		server:  fmt.Sprintf("m05s%d", pid),
	}
	existingOut, _ := runCmd(t, 10*time.Second, "ip", "netns", "list")
	for _, name := range []string{l.router, l.clientA, l.clientB, l.server} {
		for _, field := range strings.Fields(existingOut) {
			if field == name {
				t.Fatalf("namespace %s already exists; refusing to reuse or delete it", name)
			}
		}
	}
	t.Cleanup(l.cleanup)

	for _, ns := range []string{l.router, l.clientA, l.clientB, l.server} {
		runCmd(t, 10*time.Second, "ip", "netns", "add", ns)
	}

	linkSuffix := pid % 100000
	ca := fmt.Sprintf("ca%d", linkSuffix)
	ra := fmt.Sprintf("ra%d", linkSuffix)
	cb := fmt.Sprintf("cb%d", linkSuffix)
	rb := fmt.Sprintf("rb%d", linkSuffix)
	cs := fmt.Sprintf("cs%d", linkSuffix)
	rs := fmt.Sprintf("rs%d", linkSuffix)
	links := [][2]string{{ca, ra}, {cb, rb}, {cs, rs}}
	namespaces := []string{l.clientA, l.router, l.clientB, l.router, l.server, l.router}
	for i, pair := range links {
		runCmd(t, 10*time.Second, "ip", "link", "add", pair[0], "type", "veth", "peer", "name", pair[1])
		runCmd(t, 10*time.Second, "ip", "link", "set", pair[0], "netns", namespaces[i*2])
		runCmd(t, 10*time.Second, "ip", "link", "set", pair[1], "netns", namespaces[i*2+1])
	}

	for _, ns := range []string{l.router, l.clientA, l.clientB, l.server} {
		l.ns(ns, "ip", "link", "set", "lo", "up")
	}
	l.ns(l.clientA, "ip", "link", "set", ca, "up")
	l.ns(l.clientA, "ip", "addr", "add", labClientAAddr+"/24", "dev", ca)
	l.ns(l.clientA, "ip", "route", "add", "default", "via", labRouterAddr)

	l.ns(l.clientB, "ip", "link", "set", cb, "up")
	l.ns(l.clientB, "ip", "addr", "add", labClientBAddr+"/24", "dev", cb)
	l.ns(l.clientB, "ip", "route", "add", "default", "via", "10.201.2.1")

	l.ns(l.server, "ip", "link", "set", cs, "up")
	l.ns(l.server, "ip", "addr", "add", labServerAddr+"/24", "dev", cs)
	l.ns(l.server, "ip", "route", "add", "default", "via", "10.201.3.1")

	l.ns(l.router, "ip", "link", "set", ra, "up")
	l.ns(l.router, "ip", "addr", "add", labRouterAddr+"/24", "dev", ra)
	l.ns(l.router, "ip", "link", "set", rb, "up")
	l.ns(l.router, "ip", "addr", "add", "10.201.2.1/24", "dev", rb)
	l.ns(l.router, "ip", "link", "set", rs, "up")
	l.ns(l.router, "ip", "addr", "add", "10.201.3.1/24", "dev", rs)
	l.ns(l.router, "sysctl", "-qw", "net.ipv4.ip_forward=1")

	// Assign the non-default conntrack zone in the isolated router namespace
	// before conntrack lookup so CTA_ZONE is present in dumps.
	l.ns(l.router, "nft", "add", "table", "ip", "m05lab")
	l.ns(l.router, "nft", "add", "chain", "ip", "m05lab", "raw", "{", "type", "filter", "hook", "prerouting", "priority", "raw;", "policy", "accept;", "}")
	l.ns(l.router, "nft", "add", "rule", "ip", "m05lab", "raw", "ct", "zone", "set", strconv.Itoa(labZone))

	t.Logf("lab namespaces: router=%s clientA=%s clientB=%s server=%s; links=%s,%s,%s,%s,%s,%s",
		l.router, l.clientA, l.clientB, l.server, ca, ra, cb, rb, cs, rs)
	return l
}

type dumpOutputJSON struct {
	Family  uint8      `json:"family"`
	Entries []Identity `json:"entries"`
}

func (l *lab) cli(ns string, args ...string) (string, string, int) {
	l.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	full := append([]string{"netns", "exec", ns, l.bin}, args...)
	cmd := exec.CommandContext(ctx, "ip", full...)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	if err == nil {
		return out.String(), errb.String(), 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return out.String(), errb.String(), exitErr.ExitCode()
	}
	return out.String(), fmt.Sprintf("%v; %s", err, errb.String()), -1
}

func (l *lab) dump() []Identity {
	l.t.Helper()
	out, errOut, code := l.cli(l.router, "dump", "-family", "4", "-json")
	if code != 0 {
		l.t.Fatalf("dump failed code=%d stdout=%q stderr=%q", code, out, errOut)
	}
	var parsed dumpOutputJSON
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		l.t.Fatalf("parse dump JSON: %v\noutput: %s", err, out)
	}
	if parsed.Entries == nil {
		parsed.Entries = []Identity{}
	}
	return parsed.Entries
}

func (l *lab) waitEntry(desc string, timeout time.Duration, pred func(Identity) bool) Identity {
	l.t.Helper()
	deadline := time.Now().Add(timeout)
	var last []Identity
	for {
		last = l.dump()
		for _, e := range last {
			if pred(e) {
				return e
			}
		}
		if time.Now().After(deadline) {
			l.t.Fatalf("entry not found (%s); entries=%v", desc, last)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func tupleFor(proto uint8, src, dst string, sport, dport uint16) Tuple {
	return Tuple{
		Src:      netip.MustParseAddr(src),
		Dst:      netip.MustParseAddr(dst),
		SrcPort:  sport,
		DstPort:  dport,
		Protocol: proto,
	}
}

func matchesTuple(t Tuple) func(Identity) bool {
	return func(e Identity) bool {
		return e.Family == afInet && e.Orig == t && e.ZonePresent && e.Zone == labZone && e.IDPresent
	}
}

func (l *lab) findTuple(t Tuple) (Identity, bool) {
	l.t.Helper()
	for _, e := range l.dump() {
		if e.Family == afInet && e.Orig == t && e.ZonePresent && e.Zone == labZone {
			return e, true
		}
	}
	return Identity{}, false
}

func (l *lab) findExact(id Identity) bool {
	l.t.Helper()
	for _, e := range l.dump() {
		if exactIdentity(id, e) {
			return true
		}
	}
	return false
}

func deleteArgs(id Identity, apply bool) []string {
	args := []string{
		"delete",
		"-family", "4",
		"-proto", protoName(id.Orig.Protocol),
		"-orig-src", id.Orig.Src.String(),
		"-orig-sport", strconv.Itoa(int(id.Orig.SrcPort)),
		"-orig-dst", id.Orig.Dst.String(),
		"-orig-dport", strconv.Itoa(int(id.Orig.DstPort)),
		"-reply-src", id.Reply.Src.String(),
		"-reply-sport", strconv.Itoa(int(id.Reply.SrcPort)),
		"-reply-dst", id.Reply.Dst.String(),
		"-reply-dport", strconv.Itoa(int(id.Reply.DstPort)),
	}
	if id.ZonePresent {
		args = append(args, "-zone", strconv.Itoa(int(id.Zone)))
	}
	if id.IDPresent {
		args = append(args, "-id", strconv.FormatUint(uint64(id.ID), 10))
	}
	if apply {
		args = append(args, "-apply-test-delete")
	}
	args = append(args, "-json")
	return args
}

func (l *lab) deleteID(id Identity, apply bool) (DeleteReport, int, string, string) {
	l.t.Helper()
	out, errOut, code := l.cli(l.router, deleteArgs(id, apply)...)
	var rep DeleteReport
	if strings.TrimSpace(out) != "" {
		if err := json.Unmarshal([]byte(out), &rep); err != nil {
			l.t.Fatalf("parse delete JSON (code=%d): %v\nstdout=%s\nstderr=%s", code, err, out, errOut)
		}
	}
	return rep, code, out, errOut
}

func (l *lab) mustDelete(id Identity) DeleteReport {
	l.t.Helper()
	rep, code, out, errOut := l.deleteID(id, true)
	if code != 0 || rep.Outcome != "deleted" {
		l.t.Fatalf("delete failed code=%d outcome=%s stdout=%s stderr=%s", code, rep.Outcome, out, errOut)
	}
	if rep.ReadBack == nil || rep.ReadBack.ExactPresent {
		l.t.Fatalf("delete read-back did not confirm absence: %s", out)
	}
	return rep
}

type replacementResult struct {
	oldID, newID        uint32
	idEqual             bool
	staleErrno          int32
	staleSuccess        bool
	replacementSurvived bool
	replacementDeleted  bool
	anomaly             string
}

func (l *lab) runReplacement(client *helperProc, orig Tuple) replacementResult {
	l.t.Helper()
	client.send(l)
	old := l.waitEntry("replacement old entry", 3*time.Second, matchesTuple(orig))
	if !old.IDPresent || !old.ZonePresent {
		l.t.Fatalf("old entry missing ID or zone: %+v", old)
	}
	l.mustDelete(old)
	time.Sleep(replacementDelay)
	client.send(l)
	repl := l.waitEntry("replacement new entry", 3*time.Second, matchesTuple(orig))
	if !repl.IDPresent || !repl.ZonePresent {
		l.t.Fatalf("replacement entry missing ID or zone: %+v", repl)
	}

	// Issue the stale delete using the old entry identity (old CTA_ID).
	rep, code, out, errOut := l.deleteID(old, true)
	res := replacementResult{oldID: old.ID, newID: repl.ID, idEqual: old.ID == repl.ID}
	if rep.Ack != nil {
		res.staleErrno = rep.Ack.Errno
		res.staleSuccess = rep.Ack.Success
	}
	if code != 0 && code != 2 && code != 3 {
		l.t.Fatalf("unexpected stale delete exit code=%d stdout=%s stderr=%s", code, out, errOut)
	}
	if rep.Ack != nil && rep.Ack.Success {
		if rep.ReadBack != nil && rep.ReadBack.ExactPresent {
			res.anomaly = "stale ACK success but read-back still has exact identity"
		}
	}
	if rep.Ack != nil && !rep.Ack.Success && rep.Ack.Errno != -2 {
		res.anomaly = fmt.Sprintf("stale ACK returned errno %d, want -ENOENT (-2)", rep.Ack.Errno)
	}

	current, present := l.findTuple(orig)
	if present {
		if current.ID == repl.ID {
			res.replacementSurvived = true
		} else {
			res.anomaly = fmt.Sprintf("unexpected third entry after stale delete: ID=%d want old=%d new=%d", current.ID, old.ID, repl.ID)
		}
		// Clean up the surviving entry for the next attempt.
		l.mustDelete(current)
	} else {
		res.replacementDeleted = true
	}

	if res.staleSuccess && res.replacementSurvived {
		res.anomaly = "stale delete ACK success but replacement survived read-back"
	}
	if !res.staleSuccess && res.replacementDeleted {
		res.anomaly = "stale delete ACK failed but replacement disappeared"
	}
	if res.idEqual && !res.replacementDeleted {
		res.anomaly = "old and new CTA_ID are equal, but replacement was not deleted"
	}
	if !res.idEqual && res.replacementDeleted {
		res.anomaly = "old and new CTA_ID differ, but replacement was deleted"
	}
	return res
}

func TestNamespaceScenarios(t *testing.T) {
	l := newLab(t)

	// Start servers first, then client sockets bound to fixed source ports.
	udpServer := l.startHelper(l.server, "udp-server", "M05_BIND="+net.JoinHostPort(labServerAddr, strconv.Itoa(labUDPServerPort)))
	tcpServer := l.startHelper(l.server, "tcp-server", "M05_BIND="+net.JoinHostPort(labServerAddr, strconv.Itoa(labTCPServerPort)))
	_ = udpServer
	_ = tcpServer

	tcpClient := l.startHelper(l.clientA, "tcp-client",
		"M05_LOCAL="+net.JoinHostPort(labClientAAddr, strconv.Itoa(portTCPBasic)),
		"M05_REMOTE="+net.JoinHostPort(labServerAddr, strconv.Itoa(labTCPServerPort)))

	udpClients := map[int]*helperProc{}
	for _, p := range []int{portUDPBasic, portUnrelA, portDisappear, portReplace, portWrongID, portPartial1, portPartial2, portRefusal} {
		udpClients[p] = l.startHelper(l.clientA, "udp-client",
			"M05_LOCAL="+net.JoinHostPort(labClientAAddr, strconv.Itoa(p)),
			"M05_REMOTE="+net.JoinHostPort(labServerAddr, strconv.Itoa(labUDPServerPort)))
	}
	clientB := l.startHelper(l.clientB, "udp-client",
		"M05_LOCAL="+net.JoinHostPort(labClientBAddr, strconv.Itoa(portUnrelB)),
		"M05_REMOTE="+net.JoinHostPort(labServerAddr, strconv.Itoa(labUDPServerPort)))

	udpTuple := func(src string, sport int) Tuple {
		return tupleFor(protoUDP, src, labServerAddr, uint16(sport), labUDPServerPort)
	}

	t.Run("A_basic_tcp", func(t *testing.T) {
		l := l.forTest(t)
		orig := tupleFor(protoTCP, labClientAAddr, labServerAddr, portTCPBasic, labTCPServerPort)
		entry := l.waitEntry("basic TCP", 5*time.Second, matchesTuple(orig))
		t.Logf("A captured: %s", entry)
		if !entry.Reply.Src.Is4() || entry.Reply.SrcPort != labTCPServerPort || entry.Reply.DstPort != portTCPBasic {
			t.Fatalf("unexpected TCP reply tuple: %+v", entry.Reply)
		}

		// Default must be dry-run.
		dry, code, out, errOut := l.deleteID(entry, false)
		if code != 0 || dry.Outcome != "dry-run" || !dry.DryRun || dry.Applied || dry.Ack != nil {
			t.Fatalf("dry-run code=%d rep=%+v stdout=%s stderr=%s", code, dry, out, errOut)
		}
		if !l.findExact(entry) {
			t.Fatal("dry-run changed conntrack state")
		}

		rep, code, out, errOut := l.deleteID(entry, true)
		if code != 0 || rep.Outcome != "deleted" || rep.Ack == nil || !rep.Ack.Success {
			t.Fatalf("TCP delete code=%d rep=%+v stdout=%s stderr=%s", code, rep, out, errOut)
		}
		if rep.ReadBack == nil || rep.ReadBack.ExactPresent {
			t.Fatalf("TCP exact entry still present after delete: %s", out)
		}
		if l.findExact(entry) {
			t.Fatal("TCP entry still visible in dump after delete")
		}
		if !tcpClient.alive() {
			t.Fatal("TCP client helper died after conntrack deletion")
		}
		t.Logf("A PASS: entry deleted and exact identity absent; endpoint processes still alive")
	})

	t.Run("B_basic_udp", func(t *testing.T) {
		l := l.forTest(t)
		orig := udpTuple(labClientAAddr, portUDPBasic)
		udpClients[portUDPBasic].send(l)
		entry := l.waitEntry("basic UDP", 3*time.Second, matchesTuple(orig))
		dry, code, _, errOut := l.deleteID(entry, false)
		if code != 0 || dry.Outcome != "dry-run" || dry.Applied {
			t.Fatalf("dry-run code=%d rep=%+v stderr=%s", code, dry, errOut)
		}
		rep := l.mustDelete(entry)
		if !rep.Ack.Success || rep.ReadBack.ExactPresent {
			t.Fatalf("unexpected UDP delete report: %+v", rep)
		}
		if _, ok := l.findTuple(orig); ok {
			t.Fatal("UDP tuple still present after delete")
		}
		t.Logf("B PASS: UDP entry deleted and not present")
	})

	t.Run("C_unrelated_connection", func(t *testing.T) {
		l := l.forTest(t)
		origA := udpTuple(labClientAAddr, portUnrelA)
		origB := udpTuple(labClientBAddr, portUnrelB)
		udpClients[portUnrelA].send(l)
		clientB.send(l)
		entryA := l.waitEntry("C entry A", 3*time.Second, matchesTuple(origA))
		entryB := l.waitEntry("C entry B", 3*time.Second, matchesTuple(origB))
		l.mustDelete(entryA)
		if l.findExact(entryA) {
			t.Fatal("target entry A still present")
		}
		if !l.findExact(entryB) {
			t.Fatal("unrelated entry B disappeared")
		}
		l.mustDelete(entryB)
		t.Logf("C PASS: unrelated entry B remained present when entry A was deleted")
	})

	t.Run("D_entry_disappears_before_delete", func(t *testing.T) {
		l := l.forTest(t)
		orig := udpTuple(labClientAAddr, portDisappear)
		runOnce := func() Ack {
			udpClients[portDisappear].send(l)
			entry := l.waitEntry("D entry", 3*time.Second, matchesTuple(orig))
			l.mustDelete(entry)
			rep, code, out, errOut := l.deleteID(entry, true)
			if code != 2 || rep.Outcome != "ack-error" || rep.Ack == nil {
				t.Fatalf("stale delete after disappearance code=%d rep=%+v stdout=%s stderr=%s", code, rep, out, errOut)
			}
			if rep.Ack.Errno != -2 || rep.Ack.Success || !strings.Contains(rep.Ack.Error, "no such file") {
				t.Fatalf("unexpected ACK: %+v", rep.Ack)
			}
			if rep.ReadBack == nil || rep.ReadBack.ExactPresent {
				t.Fatalf("read-back after disappearance unexpected: %+v", rep.ReadBack)
			}
			if _, ok := l.findTuple(orig); ok {
				t.Fatal("disappeared entry reappeared")
			}
			return *rep.Ack
		}
		ack := runOnce()
		t.Logf("D PASS: stale delete ACK errno=%d (%s), read-back exact_present=false", ack.Errno, ack.Error)

		// J: repeat disappearance scenario.
		counts := map[string]int{}
		for i := 0; i < disappearAttempts; i++ {
			a := runOnce()
			counts["attempts"]++
			if a.Errno == -2 && !a.Success {
				counts["enoent"]++
			} else {
				counts["other"]++
			}
		}
		t.Logf("J_D attempts=%d enoent=%d other=%d", counts["attempts"], counts["enoent"], counts["other"])
		if counts["enoent"] != disappearAttempts {
			t.Fatalf("unexpected disappearance counts: %v", counts)
		}
	})

	t.Run("E_tuple_replacement_single", func(t *testing.T) {
		l := l.forTest(t)
		orig := udpTuple(labClientAAddr, portReplace)
		res := l.runReplacement(udpClients[portReplace], orig)
		t.Logf("E old_id=%d new_id=%d id_equal=%v stale_errno=%d stale_success=%v replacement_survived=%v replacement_deleted=%v anomaly=%q",
			res.oldID, res.newID, res.idEqual, res.staleErrno, res.staleSuccess, res.replacementSurvived, res.replacementDeleted, res.anomaly)
		if res.anomaly != "" {
			t.Fatalf("E anomaly: %s", res.anomaly)
		}
		// Both outcomes are valid observations: survival is expected when the
		// replacement gets a different CTA_ID; deletion is the ABA/collision
		// outcome that the experiment must record rather than hide.
		if res.replacementSurvived == res.replacementDeleted {
			t.Fatalf("E did not classify replacement survival: %+v", res)
		}
	})

	t.Run("F_wrong_cta_id", func(t *testing.T) {
		l := l.forTest(t)
		orig := udpTuple(labClientAAddr, portWrongID)
		udpClients[portWrongID].send(l)
		entry := l.waitEntry("F entry", 3*time.Second, matchesTuple(orig))
		wrong := entry
		wrong.ID = entry.ID ^ 0xffffffff
		rep, code, out, errOut := l.deleteID(wrong, true)
		if code != 2 || rep.Outcome != "ack-error" || rep.Ack == nil || rep.Ack.Errno != -2 {
			t.Fatalf("wrong-ID delete code=%d rep=%+v stdout=%s stderr=%s", code, rep, out, errOut)
		}
		if !l.findExact(entry) {
			t.Fatal("wrong CTA_ID deleted the entry")
		}
		l.mustDelete(entry)
		t.Logf("F PASS: wrong CTA_ID returned -ENOENT and the entry remained present")
	})

	t.Run("G_partial_failure", func(t *testing.T) {
		l := l.forTest(t)
		orig1 := udpTuple(labClientAAddr, portPartial1)
		orig2 := udpTuple(labClientAAddr, portPartial2)
		udpClients[portPartial1].send(l)
		udpClients[portPartial2].send(l)
		entry1 := l.waitEntry("G entry 1", 3*time.Second, matchesTuple(orig1))
		entry2 := l.waitEntry("G entry 2", 3*time.Second, matchesTuple(orig2))

		first := l.mustDelete(entry1)
		if first.ReadBack.ExactPresent {
			t.Fatal("first entry still present")
		}
		wrong2 := entry2
		wrong2.ID = entry2.ID ^ 0xffffffff
		second, code, out, errOut := l.deleteID(wrong2, true)
		if code != 2 || second.Outcome != "ack-error" || second.Ack == nil || second.Ack.Errno != -2 {
			t.Fatalf("second delete code=%d rep=%+v stdout=%s stderr=%s", code, second, out, errOut)
		}
		if l.findExact(entry1) {
			t.Fatal("first deleted entry was restored")
		}
		if !l.findExact(entry2) {
			t.Fatal("second entry disappeared after failed delete")
		}
		t.Logf("G PASS: partial completion irreversible: entry1 deleted, entry2 preserved, second ACK errno=%d", second.Ack.Errno)
		l.mustDelete(entry2)
	})

	t.Run("H_missing_attributes_refused", func(t *testing.T) {
		l := l.forTest(t)
		orig := udpTuple(labClientAAddr, portRefusal)
		udpClients[portRefusal].send(l)
		entry := l.waitEntry("H entry", 3*time.Second, matchesTuple(orig))

		noZone := entry
		noZone.ZonePresent = false
		out, errOut, code := l.cli(l.router, deleteArgs(noZone, true)...)
		if code != 64 || !strings.Contains(errOut, "refused") || !strings.Contains(errOut, "CTA_ZONE") {
			t.Fatalf("missing zone code=%d stdout=%q stderr=%q", code, out, errOut)
		}
		noID := entry
		noID.IDPresent = false
		out, errOut, code = l.cli(l.router, deleteArgs(noID, true)...)
		if code != 64 || !strings.Contains(errOut, "refused") || !strings.Contains(errOut, "CTA_ID") {
			t.Fatalf("missing ID code=%d stdout=%q stderr=%q", code, out, errOut)
		}
		if !l.findExact(entry) {
			t.Fatal("refused missing-attribute delete changed entry state")
		}
		t.Logf("H PASS: missing CTA_ZONE and missing CTA_ID refused before any request; entry unchanged")
	})

	t.Run("I_malformed_input_refused", func(t *testing.T) {
		l := l.forTest(t)
		orig := udpTuple(labClientAAddr, portRefusal)
		entry, ok := l.findTuple(orig)
		if !ok {
			t.Fatal("I entry not present")
		}
		base := deleteArgs(entry, true)
		replace := func(args []string, flag, value string) []string {
			out := append([]string(nil), args...)
			for i := 0; i+1 < len(out); i++ {
				if out[i] == flag {
					out[i+1] = value
					return out
				}
			}
			t.Fatalf("flag %s not found in %v", flag, args)
			return nil
		}
		cases := []struct {
			name string
			args []string
		}{
			{"malformed_ip", replace(base, "-orig-src", "not-an-ip")},
			{"unsupported_family", replace(base, "-family", "6")},
			{"invalid_protocol", replace(base, "-proto", "icmp")},
			{"invalid_port", replace(base, "-orig-sport", "0")},
			{"missing_orig_src", replace(base, "-orig-src", "")},
			{"missing_reply_src", replace(base, "-reply-src", "")},
			{"zone_out_of_range", replace(base, "-zone", "70000")},
		}
		for _, tc := range cases {
			out, errOut, code := l.cli(l.router, tc.args...)
			if code != 64 || !strings.Contains(errOut, "refused") {
				t.Fatalf("%s: code=%d stdout=%q stderr=%q", tc.name, code, out, errOut)
			}
			if !l.findExact(entry) {
				t.Fatalf("%s: malformed input changed entry state", tc.name)
			}
		}
		t.Logf("I PASS: %d malformed/unsupported inputs refused with exit 64; entry unchanged", len(cases))
		l.mustDelete(entry)
	})

	t.Run("J_repeated_runs", func(t *testing.T) {
		l := l.forTest(t)
		origReplace := udpTuple(labClientAAddr, portReplace)
		eCounts := map[string]int{}
		var firstEqual, firstDeleted *replacementResult
		for i := 0; i < replacementAttempts; i++ {
			res := l.runReplacement(udpClients[portReplace], origReplace)
			if res.anomaly != "" {
				t.Fatalf("replacement attempt %d anomaly: %s (res=%+v)", i+1, res.anomaly, res)
			}
			eCounts["attempts"]++
			if res.idEqual {
				eCounts["id_equal"]++
			} else {
				eCounts["id_diff"]++
			}
			if res.replacementDeleted {
				eCounts["replacement_deleted"]++
			}
			if res.replacementSurvived {
				eCounts["replacement_survived"]++
			}
			if res.staleSuccess {
				eCounts["stale_success"]++
			}
			if res.staleErrno == -2 {
				eCounts["stale_enoent"]++
			}
			if res.idEqual && firstEqual == nil {
				cp := res
				firstEqual = &cp
			}
			if res.replacementDeleted && firstDeleted == nil {
				cp := res
				firstDeleted = &cp
			}
		}
		t.Logf("J_E attempts=%d id_equal=%d id_diff=%d stale_success=%d stale_enoent=%d replacement_deleted=%d replacement_survived=%d",
			eCounts["attempts"], eCounts["id_equal"], eCounts["id_diff"], eCounts["stale_success"], eCounts["stale_enoent"], eCounts["replacement_deleted"], eCounts["replacement_survived"])
		if firstEqual != nil {
			t.Logf("J_E first id_equal: old=%d new=%d stale_success=%v replacement_deleted=%v", firstEqual.oldID, firstEqual.newID, firstEqual.staleSuccess, firstEqual.replacementDeleted)
		}
		if firstDeleted != nil {
			t.Logf("J_E first replacement_deleted: old=%d new=%d stale_success=%v", firstDeleted.oldID, firstDeleted.newID, firstDeleted.staleSuccess)
		}
		eCounts["first_id_equal"] = 0
		if firstEqual != nil {
			eCounts["first_id_equal"] = 1
		}
		if eCounts["stale_success"]+eCounts["stale_enoent"] != replacementAttempts {
			t.Fatalf("unexpected replacement stale outcomes: %v", eCounts)
		}

		// J: repeat wrong-ID mismatch scenario.
		fCounts := map[string]int{}
		origWrong := udpTuple(labClientAAddr, portWrongID)
		for i := 0; i < wrongIDAttempts; i++ {
			udpClients[portWrongID].send(l)
			entry := l.waitEntry("J-F entry", 3*time.Second, matchesTuple(origWrong))
			wrong := entry
			wrong.ID = entry.ID ^ 0xffffffff
			rep, code, out, errOut := l.deleteID(wrong, true)
			fCounts["attempts"]++
			if code == 2 && rep.Outcome == "ack-error" && rep.Ack != nil && rep.Ack.Errno == -2 {
				fCounts["wrong_id_enoent"]++
			} else {
				fCounts["unexpected"]++
				t.Fatalf("J-F attempt %d code=%d rep=%+v stdout=%s stderr=%s", i+1, code, rep, out, errOut)
			}
			if !l.findExact(entry) {
				t.Fatalf("J-F attempt %d wrong ID deleted entry", i+1)
			}
			l.mustDelete(entry)
		}
		t.Logf("J_F attempts=%d wrong_id_enoent=%d unexpected=%d", fCounts["attempts"], fCounts["wrong_id_enoent"], fCounts["unexpected"])
	})
}
