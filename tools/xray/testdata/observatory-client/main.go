// Calls the upstream ObservatoryService.GetOutboundStatus over gRPC.
//
// This uses the generated stubs from the pinned Xray source (module
// github.com/xtls/xray-core, app/observatory/command) — the project does not
// define an alternative API here. The listener is expected on 127.0.0.1 only.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	obs "github.com/xtls/xray-core/app/observatory/command"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:18085", "gRPC API address (loopback only)")
	timeout := flag.Duration("timeout", 5*time.Second, "call deadline")
	flag.Parse()

	conn, err := grpc.NewClient(*addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		fmt.Fprintf(os.Stderr, "dial: %v\n", err)
		os.Exit(1)
	}
	defer conn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	resp, err := obs.NewObservatoryServiceClient(conn).GetOutboundStatus(ctx, &obs.GetOutboundStatusRequest{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "GetOutboundStatus: %v\n", err)
		os.Exit(1)
	}

	type out struct {
		OutboundTag   string `json:"outbound_tag"`
		Alive         bool   `json:"alive"`
		DelayMS       int64  `json:"delay_ms"`
		LastError     string `json:"last_error_reason"`
		LastSeenTime  int64  `json:"last_seen_time"`
		LastTryTime   int64  `json:"last_try_time"`
		HealthPingAll int64  `json:"health_ping_all"`
	}
	result := struct {
		Statuses []out `json:"status"`
	}{}
	if resp.GetStatus() != nil {
		for _, s := range resp.GetStatus().GetStatus() {
			result.Statuses = append(result.Statuses, out{
				OutboundTag:   s.GetOutboundTag(),
				Alive:         s.GetAlive(),
				DelayMS:       s.GetDelay(),
				LastError:     s.GetLastErrorReason(),
				LastSeenTime:  s.GetLastSeenTime(),
				LastTryTime:   s.GetLastTryTime(),
				HealthPingAll: s.GetHealthPing().GetAll(),
			})
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(result); err != nil {
		fmt.Fprintf(os.Stderr, "encode: %v\n", err)
		os.Exit(1)
	}
}
