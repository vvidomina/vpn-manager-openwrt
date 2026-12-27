package xray

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"sync/atomic"
	"syscall"
	"time"
)

// Xray Manager-owned transparent TPROXY listener contract (Task 200).
//
// The port is defined here once and supplied to Policy Manager through the
// component contract. The wildcard IPv4 bind is deliberate: the listener must
// receive TPROXY-delivered packets that preserve the original destination.
// Ordinary access to the port is prevented by firewall policy.
const (
	TProxyInboundTag    = "tproxy-in"
	TProxyListenAddress = "0.0.0.0"
	TProxyListenPort    = 18081
)

// Readiness vocabulary of the structured listener snapshot.
const (
	ReadinessReady    = "ready"
	ReadinessNotReady = "not_ready"
	ReadinessUnknown  = "unknown"
)

// SocketReadiness is the verification result for one transparent socket.
type SocketReadiness struct {
	Verified      bool   `json:"verified"`
	Address       string `json:"address"`
	Port          int    `json:"port"`
	IPTransparent bool   `json:"ip_transparent"`
	Error         string `json:"error,omitempty"`
}

// ReadinessSnapshot is the Xray Manager readiness evidence passed to Policy
// Manager. A running PID or an open port alone is never sufficient.
type ReadinessSnapshot struct {
	State            string          `json:"state"`
	Reason           string          `json:"reason,omitempty"`
	PID              int             `json:"pid"`
	StartTime        uint64          `json:"start_time"`
	ConfigGeneration uint64          `json:"config_generation"`
	ConfigHash       string          `json:"config_hash"`
	Address          string          `json:"address"`
	Port             int             `json:"port"`
	TCP              SocketReadiness `json:"tcp"`
	UDP              SocketReadiness `json:"udp"`
	Evidence         string          `json:"evidence"`
	SnapshotID       string          `json:"snapshot_id"`
	ObservedAt       time.Time       `json:"observed_at"`
}

// TProxyInbound returns the single approved native Xray transparent inbound.
func TProxyInbound() Inbound {
	return Inbound{
		Tag:      TProxyInboundTag,
		Listen:   TProxyListenAddress,
		Port:     TProxyListenPort,
		Protocol: "dokodemo-door",
		Settings: map[string]any{
			"network":        "tcp,udp",
			"followRedirect": true,
		},
		StreamSettings: &InboundStreamSettings{
			Sockopt: &SockoptConfig{TProxy: "tproxy"},
		},
		Sniffing: &SniffingConfig{
			Enabled:      true,
			DestOverride: []string{"http", "tls", "quic"},
			RouteOnly:    true,
		},
	}
}

// tproxySocketInspector verifies the TCP and UDP sockets of one process. It is
// a package variable only so focused tests can replace the kernel probe.
var inspectTProxySockets = platformInspectTProxySockets

var snapshotSeq atomic.Uint64

func newSnapshotID() string {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err == nil {
		return fmt.Sprintf("%d-%d-%s", os.Getpid(), snapshotSeq.Add(1), hex.EncodeToString(buf[:]))
	}
	return fmt.Sprintf("%d-%d-%d", os.Getpid(), snapshotSeq.Add(1), time.Now().UnixNano())
}

// classifyErrno maps pidfd/proc failures to the readiness reason vocabulary.
// Permission issues and unsupported kernels are unknown, never ready.
func classifyErrno(err error) string {
	switch {
	case errors.Is(err, syscall.ENOSYS), errors.Is(err, syscall.EINVAL):
		return "pidfd_getfd_unsupported"
	case errors.Is(err, syscall.EPERM), errors.Is(err, syscall.EACCES):
		return "permission_denied"
	case errors.Is(err, syscall.ESRCH), errors.Is(err, syscall.ENOENT):
		return "process_gone"
	default:
		return "socket_inspection_failed"
	}
}

func configHash(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// socketInspection is one raw socket acceptance result.
type socketInspection struct {
	tcp      SocketReadiness
	udp      SocketReadiness
	evidence string
	reason   string
}

type readinessInput struct {
	running          bool
	pid              int
	childStart       uint64
	procRoot         string
	binary           string
	configHash       string
	configGeneration uint64
	cfgPath          string
	port             int
	readStat         func(root string, pid int) (procInfo, bool, error)
	isXray           func(root string, pid int, binary string) (bool, error)
	readConfig       func(path string) ([]byte, error)
	inspect          func(pid, port int) socketInspection
	now              func() time.Time
	newID            func() string
}

// evaluateReadiness proves process identity, active configuration identity and
// both transparent sockets. Any missing, stale, contradictory or unverifiable
// evidence yields not_ready or unknown; only complete positive evidence yields
// ready.
func evaluateReadiness(in readinessInput) ReadinessSnapshot {
	now := in.now()
	snap := ReadinessSnapshot{
		State:            ReadinessUnknown,
		PID:              in.pid,
		StartTime:        in.childStart,
		ConfigGeneration: in.configGeneration,
		ConfigHash:       in.configHash,
		Address:          TProxyListenAddress,
		Port:             in.port,
		SnapshotID:       in.newID(),
		ObservedAt:       now,
	}
	if in.port != TProxyListenPort {
		snap.State = ReadinessNotReady
		snap.Reason = "listener_port_mismatch"
		return snap
	}
	if !in.running || in.pid <= 0 || in.childStart == 0 {
		snap.State = ReadinessNotReady
		snap.Reason = "xray_not_running"
		return snap
	}
	info, alive, err := in.readStat(in.procRoot, in.pid)
	if err != nil {
		snap.State = ReadinessUnknown
		snap.Reason = "process_inspection_failed"
		return snap
	}
	if !alive {
		snap.State = ReadinessNotReady
		snap.Reason = "process_gone"
		return snap
	}
	if info.StartTime != in.childStart {
		snap.State = ReadinessNotReady
		snap.Reason = "stale_process_identity"
		return snap
	}
	match, err := in.isXray(in.procRoot, in.pid, in.binary)
	if err != nil {
		snap.State = ReadinessUnknown
		snap.Reason = "process_inspection_failed"
		return snap
	}
	if !match {
		snap.State = ReadinessNotReady
		snap.Reason = "process_identity_mismatch"
		return snap
	}
	if in.configGeneration == 0 || in.configHash == "" || in.cfgPath == "" {
		snap.State = ReadinessUnknown
		snap.Reason = "config_identity_unavailable"
		return snap
	}
	body, err := in.readConfig(in.cfgPath)
	if err != nil {
		snap.State = ReadinessUnknown
		snap.Reason = "config_identity_unavailable"
		return snap
	}
	if configHash(body) != in.configHash {
		snap.State = ReadinessUnknown
		snap.Reason = "config_identity_mismatch"
		return snap
	}
	res := in.inspect(in.pid, in.port)
	snap.TCP = res.tcp
	snap.UDP = res.udp
	snap.Evidence = res.evidence
	if res.reason != "" {
		snap.State = ReadinessUnknown
		snap.Reason = res.reason
		return snap
	}
	if !res.tcp.Verified || res.tcp.Error != "" {
		snap.State = ReadinessNotReady
		snap.Reason = "tcp_socket_not_ready"
		return snap
	}
	if !res.udp.Verified || res.udp.Error != "" {
		snap.State = ReadinessNotReady
		snap.Reason = "udp_socket_not_ready"
		return snap
	}
	if !res.tcp.IPTransparent || !res.udp.IPTransparent {
		snap.State = ReadinessNotReady
		snap.Reason = "ip_transparent_not_set"
		return snap
	}
	snap.State = ReadinessReady
	snap.Reason = ""
	return snap
}
