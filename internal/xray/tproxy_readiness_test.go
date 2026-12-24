package xray

import (
	"errors"
	"strings"
	"syscall"
	"testing"
	"time"
)

func fakeReadinessInput(t *testing.T, inspect func(pid, port int) socketInspection) readinessInput {
	t.Helper()
	return readinessInput{
		running:          true,
		pid:              4242,
		childStart:       77,
		procRoot:         "/proc",
		binary:           "/usr/bin/xray",
		configHash:       strings.Repeat("b", 64),
		configGeneration: 1,
		cfgPath:          "/tmp/config.json",
		port:             TProxyListenPort,
		readStat: func(string, int) (procInfo, bool, error) {
			return procInfo{PID: 4242, StartTime: 77}, true, nil
		},
		isXray: func(string, int, string) (bool, error) { return true, nil },
		readConfig: func(string) ([]byte, error) {
			return []byte("x"), nil
		},
		inspect: inspect,
		now:     func() time.Time { return time.Unix(1_800_000_000, 0).UTC() },
		newID:   func() string { return "snap" },
	}
}

func TestEvaluateReadinessPositive(t *testing.T) {
	// configHash must match the bytes returned by readConfig.
	sock := SocketReadiness{Verified: true, Address: TProxyListenAddress, Port: TProxyListenPort, IPTransparent: true}
	in := fakeReadinessInput(t, func(int, int) socketInspection {
		return socketInspection{tcp: sock, udp: sock, evidence: "test"}
	})
	in.configHash = configHash([]byte("x"))
	snap := evaluateReadiness(in)
	if snap.State != ReadinessReady || snap.Reason != "" {
		t.Fatalf("positive readiness = %+v", snap)
	}
	if !snap.TCP.Verified || !snap.UDP.Verified || !snap.TCP.IPTransparent || !snap.UDP.IPTransparent {
		t.Fatalf("socket evidence missing: %+v", snap)
	}
	if snap.PID != 4242 || snap.StartTime != 77 || snap.ConfigGeneration != 1 || snap.SnapshotID == "" || snap.ObservedAt.IsZero() {
		t.Fatalf("identity/freshness fields missing: %+v", snap)
	}
}

func TestEvaluateReadinessNegativeCases(t *testing.T) {
	sock := SocketReadiness{Verified: true, Address: TProxyListenAddress, Port: TProxyListenPort, IPTransparent: true}
	goodInspect := func(pid, port int) socketInspection {
		return socketInspection{tcp: sock, udp: sock, evidence: "test"}
	}
	base := func() readinessInput {
		in := fakeReadinessInput(t, goodInspect)
		in.configHash = configHash([]byte("x"))
		return in
	}

	cases := []struct {
		name       string
		mut        func(*readinessInput)
		wantState  string
		wantReason string
	}{
		{"not running", func(in *readinessInput) { in.running = false }, ReadinessNotReady, "xray_not_running"},
		{"stale process identity", func(in *readinessInput) { in.childStart = 99 }, ReadinessNotReady, "stale_process_identity"},
		{"process gone", func(in *readinessInput) {
			in.readStat = func(string, int) (procInfo, bool, error) { return procInfo{}, false, nil }
		}, ReadinessNotReady, "process_gone"},
		{"process inspection error", func(in *readinessInput) {
			in.readStat = func(string, int) (procInfo, bool, error) { return procInfo{}, false, errors.New("io error") }
		}, ReadinessUnknown, "process_inspection_failed"},
		{"process identity mismatch", func(in *readinessInput) {
			in.isXray = func(string, int, string) (bool, error) { return false, nil }
		}, ReadinessNotReady, "process_identity_mismatch"},
		{"missing config identity", func(in *readinessInput) { in.configGeneration = 0 }, ReadinessUnknown, "config_identity_unavailable"},
		{"config read error", func(in *readinessInput) {
			in.readConfig = func(string) ([]byte, error) { return nil, errors.New("gone") }
		}, ReadinessUnknown, "config_identity_unavailable"},
		{"config identity mismatch", func(in *readinessInput) { in.configHash = strings.Repeat("c", 64) }, ReadinessUnknown, "config_identity_mismatch"},
		{"listener port conflict", func(in *readinessInput) { in.port = TProxyListenPort + 1 }, ReadinessNotReady, "listener_port_mismatch"},
		{"permission denied pidfd", func(in *readinessInput) {
			in.inspect = func(int, int) socketInspection {
				return socketInspection{evidence: "test", reason: "permission_denied"}
			}
		}, ReadinessUnknown, "permission_denied"},
		{"pidfd_getfd unsupported", func(in *readinessInput) {
			in.inspect = func(int, int) socketInspection {
				return socketInspection{evidence: "test", reason: "pidfd_getfd_unsupported"}
			}
		}, ReadinessUnknown, "pidfd_getfd_unsupported"},
		{"tcp only", func(in *readinessInput) {
			in.inspect = func(int, int) socketInspection {
				return socketInspection{tcp: sock, udp: SocketReadiness{Address: TProxyListenAddress, Port: TProxyListenPort, Error: "udp_socket_missing"}, evidence: "test"}
			}
		}, ReadinessNotReady, "udp_socket_not_ready"},
		{"udp only", func(in *readinessInput) {
			in.inspect = func(int, int) socketInspection {
				return socketInspection{udp: sock, tcp: SocketReadiness{Address: TProxyListenAddress, Port: TProxyListenPort, Error: "tcp_socket_missing"}, evidence: "test"}
			}
		}, ReadinessNotReady, "tcp_socket_not_ready"},
		{"tcp ip_transparent false", func(in *readinessInput) {
			bad := sock
			bad.IPTransparent = false
			bad.Verified = false
			bad.Error = "ip_transparent_not_set"
			in.inspect = func(int, int) socketInspection {
				return socketInspection{tcp: bad, udp: sock, evidence: "test"}
			}
		}, ReadinessNotReady, "tcp_socket_not_ready"},
		{"udp ip_transparent false", func(in *readinessInput) {
			bad := sock
			bad.IPTransparent = false
			bad.Verified = false
			bad.Error = "ip_transparent_not_set"
			in.inspect = func(int, int) socketInspection {
				return socketInspection{tcp: sock, udp: bad, evidence: "test"}
			}
		}, ReadinessNotReady, "udp_socket_not_ready"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := base()
			tc.mut(&in)
			snap := evaluateReadiness(in)
			if snap.State != tc.wantState || snap.Reason != tc.wantReason {
				t.Fatalf("readiness = state %q reason %q, want %q %q", snap.State, snap.Reason, tc.wantState, tc.wantReason)
			}
		})
	}
}

func TestPidfdErrorClassification(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{syscall.ENOSYS, "pidfd_getfd_unsupported"},
		{syscall.EINVAL, "pidfd_getfd_unsupported"},
		{syscall.EPERM, "permission_denied"},
		{syscall.EACCES, "permission_denied"},
		{syscall.ESRCH, "process_gone"},
		{syscall.EIO, "socket_inspection_failed"},
	}
	for _, tc := range cases {
		if got := classifyErrno(tc.err); got != tc.want {
			t.Fatalf("classifyErrno(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
}
