// Command obs-client calls the native Observatory through the daemon's own
// loopback gRPC client (internal/xray). It is a test harness, not a product
// binary.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

func main() {
	addr := flag.String("addr", xray.DefaultAPIListen, "loopback gRPC address")
	timeout := flag.Duration("timeout", 2*time.Second, "RPC deadline")
	flag.Parse()

	client := xray.NewObservatory(*addr)
	client.Timeout = *timeout
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	res, err := client.Get(ctx)

	out := struct {
		State    string                `json:"state"`
		Error    string                `json:"error_code,omitempty"`
		Count    int                   `json:"count"`
		Statuses []xray.OutboundStatus `json:"status,omitempty"`
	}{State: res.State, Error: res.ErrorCode, Count: len(res.Statuses), Statuses: res.Statuses}
	body, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(body))
	if err != nil {
		fmt.Fprintln(os.Stderr, "observatory:", err)
		os.Exit(1)
	}
}
