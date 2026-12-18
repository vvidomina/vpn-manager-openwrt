package xray

import (
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func appendVarint(dst []byte, v uint64) []byte {
	for v >= 0x80 {
		dst = append(dst, byte(v)|0x80)
		v >>= 7
	}
	return append(dst, byte(v))
}

func appendBytesField(dst []byte, field int, body []byte) []byte {
	dst = appendVarint(dst, uint64(field<<3|2))
	dst = appendVarint(dst, uint64(len(body)))
	return append(dst, body...)
}

func appendVarintField(dst []byte, field int, v uint64) []byte {
	dst = appendVarint(dst, uint64(field<<3))
	return appendVarint(dst, v)
}

func observationResponse(t *testing.T) []byte {
	t.Helper()
	status := appendVarintField(nil, 1, 1) // alive
	status = appendVarintField(status, 2, 120)
	status = appendBytesField(status, 4, []byte("srv-a"))
	status = appendVarintField(status, 5, 1000)
	status = appendVarintField(status, 6, 2000)
	result := appendBytesField(nil, 1, status)
	return appendBytesField(nil, 1, result)
}

func TestParseObservationResult(t *testing.T) {
	statuses, err := parseObservationResult(observationResponse(t))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(statuses) != 1 {
		t.Fatalf("expected one status, got %d", len(statuses))
	}
	st := statuses[0]
	if !st.Alive || st.DelayMS != 120 || st.Tag != "srv-a" || st.LastSeen != 1000 || st.LastTry != 2000 {
		t.Fatalf("unexpected status: %+v", st)
	}
}

func TestParseMalformedResponse(t *testing.T) {
	if _, err := parseObservationResult([]byte{0x0a, 0x05, 0x08}); err == nil {
		t.Fatal("truncated message accepted")
	}
	if _, err := parseObservationResult([]byte{0x00}); err == nil {
		t.Fatal("invalid field number accepted")
	}
}

func TestFreshnessTTL(t *testing.T) {
	now := time.Now()
	fresh := OutboundStatus{LastTry: now.Add(-time.Minute).UnixNano() / int64(time.Millisecond)}
	if !fresh.Fresh(now) {
		t.Fatal("a one-minute-old record must be fresh")
	}
	stale := OutboundStatus{LastTry: now.Add(-10*time.Minute).UnixNano() / int64(time.Millisecond)}
	if stale.Fresh(now) {
		t.Fatal("a ten-minute-old record must be stale")
	}
	if (OutboundStatus{}).Fresh(now) {
		t.Fatal("a record without a try time is not fresh")
	}
	// The pinned source reports Unix seconds; both units must be understood.
	seconds := OutboundStatus{LastTry: now.Add(-time.Minute).Unix()}
	if !seconds.Fresh(now) {
		t.Fatalf("a one-minute-old record in seconds must be fresh: %d", seconds.LastTry)
	}
	staleSeconds := OutboundStatus{LastTry: now.Add(-10 * time.Minute).Unix()}
	if staleSeconds.Fresh(now) {
		t.Fatal("a ten-minute-old record in seconds must be stale")
	}
}

func TestFreshnessTTLIs312Seconds(t *testing.T) {
	if FreshnessTTL != 312*time.Second {
		t.Fatalf("FreshnessTTL = %s, want 312s (300s + 2*5s + 2s)", FreshnessTTL)
	}
	now := time.Unix(1800000000, 0)
	cases := []struct {
		name  string
		age   time.Duration
		fresh bool
	}{
		{"before TTL", 307 * time.Second, true},
		{"delayed observation cycle", 311 * time.Second, true},
		{"boundary at 312s", 312 * time.Second, true},
		{"one second after TTL", 313 * time.Second, false},
	}
	for _, tc := range cases {
		if got := (OutboundStatus{LastTry: now.Add(-tc.age).Unix()}).Fresh(now); got != tc.fresh {
			t.Errorf("%s (seconds): Fresh = %v, want %v", tc.name, got, tc.fresh)
		}
		if got := (OutboundStatus{LastTry: now.Add(-tc.age).UnixMilli()}).Fresh(now); got != tc.fresh {
			t.Errorf("%s (milliseconds): Fresh = %v, want %v", tc.name, got, tc.fresh)
		}
	}
	if (OutboundStatus{}).Fresh(now) {
		t.Fatal("no observation yet must not be fresh")
	}
	if !(OutboundStatus{LastTry: now.Add(time.Second).Unix()}).Fresh(now) {
		t.Fatal("clock skew forward must not make an observation stale")
	}
}

func TestClassifyErrorCodes(t *testing.T) {
	cases := []struct {
		code codes.Code
		want string
	}{
		{codes.Unimplemented, ErrorUnimplemented},
		{codes.DeadlineExceeded, ErrorDeadlineExceeded},
		{codes.Canceled, ErrorAPI},
		{codes.Unavailable, ErrorAPI},
		{codes.Internal, ErrorAPI},
		{codes.Aborted, ErrorAPI},
	}
	for _, tc := range cases {
		res, err := classifyError(status.Error(tc.code, "test"))
		if err == nil {
			t.Fatalf("%s: expected an error", tc.code)
		}
		if res.State != ObservabilityError || res.ErrorCode != tc.want {
			t.Fatalf("%s: state=%q error_code=%q, want error/%s", tc.code, res.State, res.ErrorCode, tc.want)
		}
	}
}

func TestObservatoryDefaults(t *testing.T) {
	o := NewObservatory("")
	if o.Addr != DefaultAPIListen || o.Timeout != DefaultObservatoryTimeout {
		t.Fatalf("unexpected defaults: %+v", o)
	}
}
