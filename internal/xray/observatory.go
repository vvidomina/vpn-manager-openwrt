package xray

import (
	"context"
	"errors"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

// The Observatory client speaks the upstream gRPC service of the pinned Xray
// version (v26.11.9, commit 676eaf66f8f05d4d558ee7a74b4736623d3feeb9):
//
//	service ObservatoryService {
//	  rpc GetOutboundStatus(GetOutboundStatusRequest)
//	      returns (GetOutboundStatusResponse) {}
//	}
//
// GetOutboundStatusResponse.status is ObservationResult; its repeated field 1
// is OutboundStatus: alive=1, delay=2, last_error_reason=3, outbound_tag=4,
// last_seen_time=5, last_try_time=6, health_ping=7. The message is decoded
// here with a small protobuf reader so the daemon does not link the whole Xray
// module. gRPC is the only transport added to the project.

// Observatory service states (document 12 section 4.1).
const (
	ObservabilityOK       = "ok"
	ObservabilityNoData   = "no_data"
	ObservabilityStale    = "stale"
	ObservabilityError    = "error"
	ErrorUnimplemented    = "unimplemented"
	ErrorDeadlineExceeded = "deadline_exceeded"
	ErrorAPI              = "api_error"
	ErrorEngineDown       = "engine_down"

	// DefaultObservatoryTimeout is the approved whole-RPC deadline.
	DefaultObservatoryTimeout = 2 * time.Second
	// FreshnessTTL bounds the age of an observation: 300 s probe interval +
	// 2 x 5 s maximum probe time + 2 s grace = 312 s (analysis/18 section 7.3).
	FreshnessTTL = 312 * time.Second
)

// OutboundStatus is one observed outbound. It is an observation, not stored
// health state.
type OutboundStatus struct {
	Tag       string
	Alive     bool
	DelayMS   int64
	LastError string
	LastSeen  int64
	LastTry   int64
}

// Fresh reports whether the record is inside the approved TTL at now.
//
// The pinned source reports last_try_time in Unix seconds. A value that is
// clearly in milliseconds is accepted too, so a future unit change cannot make
// every observation look stale.
func (s OutboundStatus) Fresh(now time.Time) bool {
	if s.LastTry <= 0 {
		return false
	}
	var tried time.Time
	if s.LastTry > 1e12 {
		tried = time.UnixMilli(s.LastTry)
	} else {
		tried = time.Unix(s.LastTry, 0)
	}
	if tried.After(now) {
		return true
	}
	return now.Sub(tried) <= FreshnessTTL
}

// Result is the application view of one Observatory call.
type Result struct {
	State      string
	ErrorCode  string
	LastOK     time.Time
	ObservedAt time.Time
	Statuses   []OutboundStatus
}

// Observatory is the minimal loopback gRPC client. It owns no timer and no
// probe loop: the caller polls on the normal cycle.
type Observatory struct {
	Addr    string
	Timeout time.Duration
}

// NewObservatory creates the client for the approved loopback endpoint.
func NewObservatory(addr string) *Observatory {
	if addr == "" {
		addr = DefaultAPIListen
	}
	return &Observatory{Addr: addr, Timeout: DefaultObservatoryTimeout}
}

// Get calls GetOutboundStatus with a bounded deadline and no retry.
func (o *Observatory) Get(ctx context.Context) (Result, error) {
	timeout := o.Timeout
	if timeout <= 0 {
		timeout = DefaultObservatoryTimeout
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	conn, err := grpc.NewClient(o.Addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return Result{State: ObservabilityError, ErrorCode: ErrorAPI, ObservedAt: time.Now()},
			fmt.Errorf("observatory: dial failed")
	}
	defer conn.Close()

	req := &rawMessage{}
	resp := &rawMessage{}
	err = conn.Invoke(callCtx,
		"/xray.core.app.observatory.command.ObservatoryService/GetOutboundStatus",
		req, resp, grpc.ForceCodec(rawCodec{}))
	if err != nil {
		return classifyError(err)
	}
	statuses, err := parseObservationResult(resp.data)
	if err != nil {
		return Result{State: ObservabilityError, ErrorCode: ErrorAPI, ObservedAt: time.Now()},
			fmt.Errorf("observatory: malformed response")
	}
	now := time.Now()
	if len(statuses) == 0 {
		return Result{State: ObservabilityNoData, ObservedAt: now, Statuses: []OutboundStatus{}}, nil
	}
	return Result{State: ObservabilityOK, LastOK: now, ObservedAt: now, Statuses: statuses}, nil
}

func classifyError(err error) (Result, error) {
	res := Result{State: ObservabilityError, ObservedAt: time.Now()}
	st, _ := status.FromError(err)
	switch st.Code() {
	case codes.Unimplemented:
		res.ErrorCode = ErrorUnimplemented
	case codes.DeadlineExceeded, codes.Canceled:
		res.ErrorCode = ErrorDeadlineExceeded
	default:
		res.ErrorCode = ErrorAPI
	}
	return res, fmt.Errorf("observatory: %s", res.ErrorCode)
}

// rawMessage carries protobuf bytes through the gRPC codec.
type rawMessage struct{ data []byte }

type rawCodec struct{}

func (rawCodec) Name() string { return "proto" }

func (rawCodec) Marshal(v any) ([]byte, error) {
	m, ok := v.(*rawMessage)
	if !ok {
		return nil, errors.New("rawCodec: unexpected message")
	}
	return m.data, nil
}

func (rawCodec) Unmarshal(data []byte, v any) error {
	m, ok := v.(*rawMessage)
	if !ok {
		return errors.New("rawCodec: unexpected message")
	}
	m.data = append([]byte(nil), data...)
	return nil
}

// parseObservationResult reads GetOutboundStatusResponse -> status(1) ->
// repeated OutboundStatus(1).
func parseObservationResult(data []byte) ([]OutboundStatus, error) {
	var statuses []OutboundStatus
	err := walkFields(data, func(field int, wire int, v uint64, b []byte) error {
		if field != 1 || wire != 2 {
			return nil
		}
		return walkFields(b, func(field int, wire int, v uint64, b []byte) error {
			if field != 1 || wire != 2 {
				return nil
			}
			st, err := parseOutboundStatus(b)
			if err != nil {
				return err
			}
			statuses = append(statuses, st)
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	return statuses, nil
}

func parseOutboundStatus(data []byte) (OutboundStatus, error) {
	var st OutboundStatus
	err := walkFields(data, func(field int, wire int, v uint64, b []byte) error {
		switch field {
		case 1:
			if wire != 0 {
				return errors.New("bad alive wire type")
			}
			st.Alive = v != 0
		case 2:
			if wire != 0 {
				return errors.New("bad delay wire type")
			}
			st.DelayMS = int64(v)
		case 3:
			if wire != 2 {
				return errors.New("bad error wire type")
			}
			st.LastError = string(b)
		case 4:
			if wire != 2 {
				return errors.New("bad tag wire type")
			}
			st.Tag = string(b)
		case 5:
			if wire != 0 {
				return errors.New("bad last_seen wire type")
			}
			st.LastSeen = int64(v)
		case 6:
			if wire != 0 {
				return errors.New("bad last_try wire type")
			}
			st.LastTry = int64(v)
		}
		return nil
	})
	return st, err
}

// walkFields iterates protobuf fields of one message.
func walkFields(data []byte, fn func(field int, wire int, value uint64, bytes []byte) error) error {
	for len(data) > 0 {
		tag, n := readVarint(data)
		if n <= 0 {
			return errors.New("truncated tag")
		}
		data = data[n:]
		field := int(tag >> 3)
		wire := int(tag & 7)
		if field == 0 {
			return errors.New("invalid field number")
		}
		switch wire {
		case 0:
			v, n := readVarint(data)
			if n <= 0 {
				return errors.New("truncated varint")
			}
			data = data[n:]
			if err := fn(field, wire, v, nil); err != nil {
				return err
			}
		case 1:
			if len(data) < 8 {
				return errors.New("truncated fixed64")
			}
			data = data[8:]
		case 2:
			length, n := readVarint(data)
			if n <= 0 || uint64(len(data)-n) < length {
				return errors.New("truncated length-delimited field")
			}
			body := data[n : n+int(length)]
			data = data[n+int(length):]
			if err := fn(field, wire, 0, body); err != nil {
				return err
			}
		case 5:
			if len(data) < 4 {
				return errors.New("truncated fixed32")
			}
			data = data[4:]
		default:
			return errors.New("unsupported wire type")
		}
	}
	return nil
}

func readVarint(data []byte) (uint64, int) {
	var value uint64
	for i := 0; i < len(data) && i < 10; i++ {
		b := data[i]
		value |= uint64(b&0x7f) << (7 * uint(i))
		if b < 0x80 {
			return value, i + 1
		}
	}
	return 0, 0
}
