//go:build linux

package xray

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// Linux pidfd syscall numbers are identical on the supported target
// architectures (amd64, arm64, riscv64, loong64, 386, arm). Unsupported kernels
// return ENOSYS and readiness becomes unknown; no capability is added.
const (
	sysPidfdOpen  = 434
	sysPidfdGetFD = 438
	// ipTransparentOpt is IP_TRANSPARENT (linux/in.h).
	ipTransparentOpt = 19
	soAcceptConn     = 30
	// IPv6_V6ONLY is 26 (linux/in6.h).
	ipv6V6Only = 26
)

func pidfdOpen(pid int) (int, error) {
	fd, _, errno := syscall.Syscall(sysPidfdOpen, uintptr(pid), 0, 0)
	if errno != 0 {
		return -1, errno
	}
	return int(fd), nil
}

func pidfdGetFD(pidfd, targetFD int) (int, error) {
	fd, _, errno := syscall.Syscall(sysPidfdGetFD, uintptr(pidfd), uintptr(targetFD), 0)
	if errno != 0 {
		return -1, errno
	}
	return int(fd), nil
}

type procNetSocket struct {
	inode      string
	wildcard   bool
	listedPort int
}

func parseProcNetSockets(pid int, proto string, port int) ([]procNetSocket, error) {
	dir := fmt.Sprintf("/proc/%d/net", pid)
	entries := make([]procNetSocket, 0)
	for _, suffix := range []string{"", "6"} {
		raw, err := os.Open(filepath.Join(dir, proto+suffix))
		if err != nil {
			if suffix == "6" && (errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOENT)) {
				continue
			}
			return nil, err
		}
		wantPort := port
		scanner := bufio.NewScanner(raw)
		first := true
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if first {
				first = false
				continue
			}
			fields := strings.Fields(line)
			if len(fields) < 10 {
				continue
			}
			local := fields[1]
			state := fields[3]
			inode := fields[9]
			colon := strings.IndexByte(local, ':')
			if colon < 0 {
				continue
			}
			addrHex := strings.ToLower(local[:colon])
			portVal, err := strconv.ParseUint(local[colon+1:], 16, 16)
			if err != nil || int(portVal) != wantPort {
				continue
			}
			if proto == "tcp" && !strings.EqualFold(state, "0A") {
				continue
			}
			if proto == "udp" && strings.EqualFold(state, "01") {
				// UDP state 01 is ESTABLISHED (connected); a bound unconnected
				// listener uses 07. Accept only unconnected wildcard sockets.
				continue
			}
			wildcard := addrHex == "00000000" || addrHex == strings.Repeat("0", 32)
			entries = append(entries, procNetSocket{inode: inode, wildcard: wildcard, listedPort: wantPort})
		}
		if err := scanner.Err(); err != nil {
			raw.Close()
			return nil, err
		}
		raw.Close()
	}
	return entries, nil
}

// processSocketFDs maps socket inode numbers to descriptor numbers of pid.
func processSocketFDs(pid int) (map[string]int, error) {
	dir := fmt.Sprintf("/proc/%d/fd", pid)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make(map[string]int)
	for _, entry := range entries {
		fd, convErr := strconv.Atoi(entry.Name())
		if convErr != nil || fd < 0 {
			continue
		}
		target, err := os.Readlink(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		if strings.HasPrefix(target, "socket:[") && strings.HasSuffix(target, "]") {
			inode := strings.TrimSuffix(strings.TrimPrefix(target, "socket:["), "]")
			if inode == "" {
				continue
			}
			if _, exists := out[inode]; !exists {
				out[inode] = fd
			}
		}
	}
	return out, nil
}

func inspectProcSocket(pid int, proto string, port int, owned map[string]int) (SocketReadiness, string) {
	sr := SocketReadiness{Address: TProxyListenAddress, Port: port}
	entries, err := parseProcNetSockets(pid, proto, port)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
			return sr, "process_gone"
		}
		if errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM) {
			return sr, "permission_denied"
		}
		return sr, "socket_inspection_failed"
	}
	var matches []procNetSocket
	for _, e := range entries {
		if e.wildcard {
			matches = append(matches, e)
		}
	}
	if len(matches) == 0 {
		sr.Error = proto + "_socket_missing"
		return sr, ""
	}
	if len(matches) > 1 {
		sr.Error = "ambiguous_" + proto + "_socket"
		return sr, ""
	}
	inode := matches[0].inode
	fd, ok := owned[inode]
	if !ok {
		sr.Error = proto + "_socket_not_owned"
		return sr, ""
	}
	pidfd, err := pidfdOpen(pid)
	if err != nil {
		if errors.Is(err, syscall.ENOSYS) || errors.Is(err, syscall.EINVAL) {
			return sr, "pidfd_open_unsupported"
		}
		return sr, classifyErrno(err)
	}
	defer syscall.Close(pidfd)
	dup, err := pidfdGetFD(pidfd, fd)
	if err != nil {
		if errors.Is(err, syscall.ENOSYS) || errors.Is(err, syscall.EINVAL) {
			return sr, "pidfd_getfd_unsupported"
		}
		return sr, classifyErrno(err)
	}
	defer syscall.Close(dup)
	sa, err := syscall.Getsockname(dup)
	if err != nil {
		sr.Error = "getsockname_failed"
		return sr, ""
	}
	in4, ok := sa.(*syscall.SockaddrInet4)
	if ok {
		sr.Port = in4.Port
		sr.Address = net.IPv4(in4.Addr[0], in4.Addr[1], in4.Addr[2], in4.Addr[3]).String()
		if in4.Port != port || sr.Address != TProxyListenAddress {
			sr.Error = "socket_address_mismatch"
			return sr, ""
		}
	} else {
		// The pinned Xray binds a wildcard dual-stack (AF_INET6) socket even
		// for listen 0.0.0.0. It is an IPv4 wildcard listener only when the
		// address is :: and IPV6_V6ONLY is 0; otherwise it cannot receive
		// IPv4 TPROXY deliveries and must not be accepted.
		in6, ok6 := sa.(*syscall.SockaddrInet6)
		if !ok6 {
			sr.Error = "unexpected_socket_family"
			return sr, ""
		}
		sr.Port = in6.Port
		v6only, optErr := syscall.GetsockoptInt(dup, syscall.IPPROTO_IPV6, ipv6V6Only)
		if optErr != nil {
			sr.Error = "getsockopt_ipv6_v6only_failed"
			return sr, ""
		}
		if v6only != 0 || in6.Addr != [16]byte{} || in6.Port != port {
			sr.Error = "socket_not_ipv4_wildcard"
			return sr, ""
		}
		sr.Address = TProxyListenAddress
	}
	transparent, err := syscall.GetsockoptInt(dup, syscall.IPPROTO_IP, ipTransparentOpt)
	if err != nil {
		sr.Error = "getsockopt_ip_transparent_failed"
		return sr, ""
	}
	sr.IPTransparent = transparent == 1
	if !sr.IPTransparent {
		sr.Error = "ip_transparent_not_set"
		return sr, ""
	}
	if proto == "tcp" {
		listening, err := syscall.GetsockoptInt(dup, syscall.SOL_SOCKET, soAcceptConn)
		if err != nil {
			sr.Error = "getsockopt_acceptconn_failed"
			return sr, ""
		}
		if listening != 1 {
			sr.Error = "tcp_socket_not_listening"
			return sr, ""
		}
	}
	sr.Verified = true
	return sr, ""
}

// platformInspectTProxySockets verifies that the expected wildcard IPv4 TCP and
// UDP sockets belong to pid and have IP_TRANSPARENT=1. Socket descriptors are
// duplicated with pidfd_getfd, so ownership and socket options are proven by
// the kernel for this exact process. Permission-denied or unsupported pidfd
// behavior is reported as unknown; no capability is added and no fallback
// silently replaces the contract.
func platformInspectTProxySockets(pid, port int) socketInspection {
	res := socketInspection{evidence: "pidfd_getfd+getsockname+getsockopt(IP_TRANSPARENT)"}
	owned, err := processSocketFDs(pid)
	if err != nil {
		switch {
		case errors.Is(err, syscall.EPERM), errors.Is(err, syscall.EACCES):
			res.reason = "permission_denied"
		case errors.Is(err, os.ErrNotExist), errors.Is(err, syscall.ESRCH):
			res.reason = "process_gone"
		default:
			res.reason = "socket_inspection_failed"
		}
		res.tcp = SocketReadiness{Address: TProxyListenAddress, Port: port, Error: res.reason}
		res.udp = res.tcp
		return res
	}
	if tcp, reason := inspectProcSocket(pid, "tcp", port, owned); reason != "" {
		res.reason = reason
		res.tcp = tcp
		res.udp = SocketReadiness{Address: TProxyListenAddress, Port: port, Error: reason}
		return res
	} else {
		res.tcp = tcp
	}
	if udp, reason := inspectProcSocket(pid, "udp", port, owned); reason != "" {
		res.reason = reason
		res.tcp = SocketReadiness{Address: TProxyListenAddress, Port: port, Error: reason}
		res.udp = udp
		return res
	} else {
		res.udp = udp
	}
	return res
}
