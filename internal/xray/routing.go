package xray

import (
	"context"
	"errors"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// The RoutingService client calls only the two owner-approved methods of the
// pinned Xray Core: GetBalancerInfo and OverrideBalancerTarget. AddRule and
// RemoveRule are never called. All messages are encoded/decoded with the small
// protobuf helpers in observatory.go, so the daemon does not link Xray.

const (
	routingGetBalancerInfoMethod = "/xray.core.app.router.command.RoutingService/GetBalancerInfo"
	routingOverrideMethod        = "/xray.core.app.router.command.RoutingService/OverrideBalancerTarget"
)

type BalancerInfo struct {
	Tag              string   `json:"tag"`
	OverrideTarget   string   `json:"override_target,omitempty"`
	PrincipleTargets []string `json:"principle_targets"`
}

type RoutingClient struct {
	Addr    string
	Timeout time.Duration
}

func NewRoutingClient(addr string) *RoutingClient {
	if addr == "" {
		addr = DefaultAPIListen
	}
	return &RoutingClient{Addr: addr, Timeout: DefaultObservatoryTimeout}
}

func (c *RoutingClient) dialContext(ctx context.Context) (context.Context, context.CancelFunc, *grpc.ClientConn, error) {
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = DefaultObservatoryTimeout
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	conn, err := grpc.NewClient(c.Addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		cancel()
		return nil, nil, nil, fmt.Errorf("routing: dial failed")
	}
	return callCtx, cancel, conn, nil
}

func appendRouteVarint(dst []byte, v uint64) []byte {
	for v >= 0x80 {
		dst = append(dst, byte(v)|0x80)
		v >>= 7
	}
	return append(dst, byte(v))
}

func appendStringField(dst []byte, field int, value string) []byte {
	if value == "" {
		return dst
	}
	dst = appendRouteVarint(dst, uint64(field<<3|2))
	dst = appendRouteVarint(dst, uint64(len(value)))
	return append(dst, value...)
}

// GetBalancerInfo reads the current override and principle target for one tag.
func (c *RoutingClient) GetBalancerInfo(ctx context.Context, tag string) (BalancerInfo, error) {
	callCtx, cancel, conn, err := c.dialContext(ctx)
	if err != nil {
		return BalancerInfo{Tag: tag}, err
	}
	defer cancel()
	defer conn.Close()
	req := &rawMessage{data: appendStringField(nil, 1, tag)}
	resp := &rawMessage{}
	if err := conn.Invoke(callCtx, routingGetBalancerInfoMethod, req, resp, grpc.ForceCodec(rawCodec{})); err != nil {
		return BalancerInfo{Tag: tag}, fmt.Errorf("routing: GetBalancerInfo failed")
	}
	info := BalancerInfo{Tag: tag, PrincipleTargets: []string{}}
	err = walkFields(resp.data, func(field int, wire int, _ uint64, body []byte) error {
		if field != 1 || wire != 2 {
			return nil
		}
		return walkFields(body, func(f int, w int, _ uint64, b []byte) error {
			switch {
			case f == 5 && w == 2: // OverrideInfo
				return walkFields(b, func(of int, ow int, _ uint64, ob []byte) error {
					if of == 2 && ow == 2 {
						info.OverrideTarget = string(ob)
					}
					return nil
				})
			case f == 6 && w == 2: // PrincipleTargetInfo
				return walkFields(b, func(pf int, pw int, _ uint64, pb []byte) error {
					if pf == 1 && pw == 2 {
						info.PrincipleTargets = append(info.PrincipleTargets, string(pb))
					}
					return nil
				})
			}
			return nil
		})
	})
	if err != nil {
		return BalancerInfo{Tag: tag}, fmt.Errorf("routing: malformed GetBalancerInfo response")
	}
	return info, nil
}

// SetOverride applies a runtime balancer target. The empty string is the
// source-confirmed clear operation. Xray does not validate the target and an
// override to an unavailable server can bypass fallbackTag until cleared.
func (c *RoutingClient) SetOverride(ctx context.Context, balancerTag, target string) error {
	callCtx, cancel, conn, err := c.dialContext(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	defer conn.Close()
	data := appendStringField(nil, 1, balancerTag)
	data = appendStringField(data, 2, target)
	req := &rawMessage{data: data}
	resp := &rawMessage{}
	if err := conn.Invoke(callCtx, routingOverrideMethod, req, resp, grpc.ForceCodec(rawCodec{})); err != nil {
		return fmt.Errorf("routing: OverrideBalancerTarget failed")
	}
	if len(resp.data) != 0 {
		return errors.New("routing: malformed OverrideBalancerTarget response")
	}
	return nil
}
