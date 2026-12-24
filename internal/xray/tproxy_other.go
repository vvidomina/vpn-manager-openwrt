//go:build !linux

package xray

// platformInspectTProxySockets has no /proc or pidfd inspection on this
// platform. Readiness stays unknown; Policy Manager refuses activation.
func platformInspectTProxySockets(pid, port int) socketInspection {
	return socketInspection{
		tcp:      SocketReadiness{Address: TProxyListenAddress, Port: port, Error: "unsupported_platform"},
		udp:      SocketReadiness{Address: TProxyListenAddress, Port: port, Error: "unsupported_platform"},
		evidence: "unavailable",
		reason:   "unsupported_platform",
	}
}
