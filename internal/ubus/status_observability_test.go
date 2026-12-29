package ubus

import (
	"context"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/api"
	"github.com/vvidomina/vpn-manager-openwrt/internal/core"
	"github.com/vvidomina/vpn-manager-openwrt/internal/engine"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

type statusCore struct {
	snap  state.Snapshot
	ready bool
}

func (c statusCore) Status() state.Snapshot        { return c.snap }
func (c statusCore) Ready() bool                   { return c.ready }
func (c statusCore) ActiveOperation() string       { return "" }
func (c statusCore) Submit(string) (string, error) { return "", nil }
func (c statusCore) Complete(string) error         { return nil }
func (c statusCore) SubmitOperation(string, string) (string, bool, error) {
	return "", false, nil
}
func (c statusCore) SetOperationProgress(string, string, int) error { return nil }
func (c statusCore) FinishOperation(string, error) error            { return nil }
func (c statusCore) Operation(string) (core.OperationStatus, error) {
	return core.OperationStatus{}, nil
}
func (c statusCore) SetIntent(context.Context, bool) error { return nil }
func (c statusCore) RetryStart(context.Context) error      { return nil }

type statusRuntime struct {
	process   xray.Status
	view      engine.ObservatoryView
	selection engine.SelectionView
}

func (r statusRuntime) Enable(context.Context, string, string) (xray.Status, error) {
	return xray.Status{}, nil
}
func (r statusRuntime) Disable(context.Context) error { return nil }
func (r statusRuntime) Process(context.Context) (xray.Status, error) {
	return r.process, nil
}
func (r statusRuntime) Observe(context.Context) engine.ObservatoryView { return r.view }
func (r statusRuntime) GetStrategy(context.Context) (string, string, string, error) {
	return "", "", "", nil
}
func (r statusRuntime) Selection(context.Context) (engine.SelectionView, error) {
	return r.selection, nil
}
func (r statusRuntime) SetStrategy(context.Context, string) error { return nil }
func (r statusRuntime) SetOverride(context.Context, string) error { return nil }

func statusSnapshot() statusCore {
	return statusCore{
		snap: state.Snapshot{
			State:      state.StateActive,
			Config:     state.ConfigApplied,
			ObservedAt: time.Date(2026, 12, 17, 6, 19, 32, 0, time.UTC),
		},
		ready: true,
	}
}

// invokeStatus runs vpnmanager.status through the real api.Service and ubus
// dispatcher, then decodes the serialized blobmsg reply into plain values.
func invokeStatus(t *testing.T, rt api.Runtime) map[string]any {
	t.Helper()
	svc := api.New(statusSnapshot())
	svc.SetRuntime(rt)
	d := newTestDispatcher(t, allowAll(), nil)
	d.SetHandler(svc)
	inv := invoke(t, "status", func(tbl *msgTable) {
		tbl.SetString(sidField, validTestSID)
	})
	reply := d.Handle(context.Background(), vpnmanagerObject(t), inv)
	if reply == nil || reply.IsStatus || reply.Data == nil {
		t.Fatalf("status reply = %+v", reply)
	}
	parsed, err := parseMsgTable(reply.Data.marshal())
	if err != nil {
		t.Fatalf("parse status reply: %v", err)
	}
	return argsToMap(parsed)
}

func observabilityOf(t *testing.T, res map[string]any) map[string]any {
	t.Helper()
	obs, ok := res["observability"].(map[string]any)
	if !ok {
		t.Fatalf("status reply has no observability table: %#v", res)
	}
	return obs
}

func TestStatusObservabilitySerializedAtUbusBoundary(t *testing.T) {
	t.Run("cold start with empty servers and direct fallback", func(t *testing.T) {
		res := invokeStatus(t, statusRuntime{
			process: xray.Status{Running: true, PID: 4211},
			view: engine.ObservatoryView{
				State:      xray.ObservabilityNoData,
				ObservedAt: 1797488372000,
				ColdStart:  true,
				Strategy:   "leastPing",
				Servers:    []engine.Observation{},
				Fallback: &engine.Fallback{
					Active: true, Mode: "direct", Source: "derived", Basis: "cold_start",
				},
			},
		})
		obs := observabilityOf(t, res)
		if obs["state"] != xray.ObservabilityNoData || obs["error_code"] != "" ||
			obs["last_ok_ts"] != int64(0) || obs["observed_at"] != int64(1797488372000) ||
			obs["cold_start"] != true || obs["strategy"] != "leastPing" ||
			obs["engine_down"] != false {
			t.Fatalf("observability = %#v", obs)
		}
		servers, ok := obs["servers"].([]any)
		if !ok || len(servers) != 0 {
			t.Fatalf("servers = %#v, want an empty array", obs["servers"])
		}
		fb, ok := obs["fallback"].(map[string]any)
		if !ok || fb["active"] != true || fb["mode"] != "direct" ||
			fb["source"] != "derived" || fb["basis"] != "cold_start" {
			t.Fatalf("fallback = %#v", obs["fallback"])
		}
		proc, ok := res["process"].(map[string]any)
		if !ok || proc["running"] != true || proc["pid"] != int64(4211) {
			t.Fatalf("process = %#v", res["process"])
		}
	})

	t.Run("fresh server observations", func(t *testing.T) {
		res := invokeStatus(t, statusRuntime{
			process: xray.Status{Running: true, PID: 4212},
			view: engine.ObservatoryView{
				State:      xray.ObservabilityOK,
				LastOKTS:   1797488371000,
				ObservedAt: 1797488373000,
				Strategy:   "roundRobin",
				Servers: []engine.Observation{
					{
						ServerID: "srv_a", OutboundTag: "srv-srv_a", Alive: true,
						DelayMS: 212, LastSeen: 1797488370, LastTry: 1797488370,
						Fresh: true, Selected: true,
					},
					{
						ServerID: "srv_b", OutboundTag: "srv-srv_b", Alive: false,
						DelayMS: 99999999, LastSeen: 0, LastTry: 1797488369,
						Fresh: true, Selected: true,
					},
				},
			},
		})
		obs := observabilityOf(t, res)
		if obs["state"] != xray.ObservabilityOK || obs["error_code"] != "" ||
			obs["last_ok_ts"] != int64(1797488371000) ||
			obs["observed_at"] != int64(1797488373000) ||
			obs["cold_start"] != false || obs["strategy"] != "roundRobin" ||
			obs["engine_down"] != false {
			t.Fatalf("observability = %#v", obs)
		}
		if _, exists := obs["fallback"]; exists {
			t.Fatalf("fallback must be omitted when not derived: %#v", obs["fallback"])
		}
		servers, ok := obs["servers"].([]any)
		if !ok || len(servers) != 2 {
			t.Fatalf("servers = %#v", obs["servers"])
		}
		first, ok := servers[0].(map[string]any)
		if !ok {
			t.Fatalf("servers[0] = %#v", servers[0])
		}
		if first["server_id"] != "srv_a" || first["outbound_tag"] != "srv-srv_a" ||
			first["alive"] != true || first["delay_ms"] != int64(212) ||
			first["last_seen_ts"] != int64(1797488370) ||
			first["last_try_ts"] != int64(1797488370) ||
			first["fresh"] != true || first["selected"] != true {
			t.Fatalf("servers[0] = %#v", first)
		}
		second, ok := servers[1].(map[string]any)
		if !ok || second["server_id"] != "srv_b" || second["alive"] != false ||
			second["delay_ms"] != int64(99999999) || second["fresh"] != true ||
			second["selected"] != true {
			t.Fatalf("servers[1] = %#v", servers[1])
		}
	})

	t.Run("stale observations", func(t *testing.T) {
		res := invokeStatus(t, statusRuntime{
			process: xray.Status{Running: true, PID: 4213},
			view: engine.ObservatoryView{
				State:      xray.ObservabilityStale,
				ObservedAt: 1797488800000,
				Strategy:   "leastPing",
				Servers: []engine.Observation{
					{
						ServerID: "srv_a", OutboundTag: "srv-srv_a", Alive: true,
						DelayMS: 215, LastSeen: 1797488400, LastTry: 1797488400,
						Fresh: false, Selected: true,
					},
				},
			},
		})
		obs := observabilityOf(t, res)
		if obs["state"] != xray.ObservabilityStale || obs["cold_start"] != false ||
			obs["engine_down"] != false {
			t.Fatalf("observability = %#v", obs)
		}
		if _, exists := obs["fallback"]; exists {
			t.Fatalf("stale observations must not claim fallback: %#v", obs["fallback"])
		}
		servers := obs["servers"].([]any)
		rec := servers[0].(map[string]any)
		if rec["fresh"] != false || rec["selected"] != true || rec["alive"] != true {
			t.Fatalf("stale server row = %#v", rec)
		}
	})

	t.Run("API error while engine is alive", func(t *testing.T) {
		res := invokeStatus(t, statusRuntime{
			process: xray.Status{Running: true, PID: 4214},
			view: engine.ObservatoryView{
				State:      xray.ObservabilityError,
				ErrorCode:  xray.ErrorDeadlineExceeded,
				ObservedAt: 1797488810000,
				Servers:    []engine.Observation{},
			},
		})
		obs := observabilityOf(t, res)
		if obs["state"] != xray.ObservabilityError ||
			obs["error_code"] != xray.ErrorDeadlineExceeded ||
			obs["engine_down"] != false || obs["cold_start"] != false {
			t.Fatalf("observability = %#v", obs)
		}
		servers, ok := obs["servers"].([]any)
		if !ok || len(servers) != 0 {
			t.Fatalf("servers = %#v, want an empty array", obs["servers"])
		}
		if _, exists := obs["fallback"]; exists {
			t.Fatalf("API error must not claim fallback: %#v", obs["fallback"])
		}
		proc := res["process"].(map[string]any)
		if proc["running"] != true {
			t.Fatalf("process = %#v, want running", proc)
		}
	})

	t.Run("engine down", func(t *testing.T) {
		res := invokeStatus(t, statusRuntime{
			process: xray.Status{Running: false},
			view: engine.ObservatoryView{
				State:      xray.ObservabilityError,
				ObservedAt: 1797488820000,
				Servers:    []engine.Observation{},
				EngineDown: true,
			},
		})
		obs := observabilityOf(t, res)
		if obs["state"] != xray.ObservabilityError || obs["engine_down"] != true ||
			obs["error_code"] != "" || obs["cold_start"] != false {
			t.Fatalf("observability = %#v", obs)
		}
		if _, exists := obs["fallback"]; exists {
			t.Fatalf("engine down must not claim fallback: %#v", obs["fallback"])
		}
		proc := res["process"].(map[string]any)
		if proc["running"] != false || proc["pid"] != int64(0) {
			t.Fatalf("process = %#v, want stopped", proc)
		}
	})

	t.Run("all-dead block fallback", func(t *testing.T) {
		res := invokeStatus(t, statusRuntime{
			process: xray.Status{Running: true, PID: 4215},
			view: engine.ObservatoryView{
				State:      xray.ObservabilityOK,
				LastOKTS:   1797488830000,
				ObservedAt: 1797488831000,
				Strategy:   "leastPing",
				Servers: []engine.Observation{
					{
						ServerID: "srv_a", OutboundTag: "srv-srv_a", Alive: false,
						DelayMS: 99999999, LastTry: 1797488830, Fresh: true, Selected: true,
					},
					{
						ServerID: "srv_b", OutboundTag: "srv-srv_b", Alive: false,
						DelayMS: 99999999, LastTry: 1797488830, Fresh: true, Selected: true,
					},
				},
				Fallback: &engine.Fallback{
					Active: true, Mode: "block", Source: "derived", Basis: "no_alive_outbound",
				},
			},
		})
		obs := observabilityOf(t, res)
		fb, ok := obs["fallback"].(map[string]any)
		if !ok || fb["active"] != true || fb["mode"] != "block" ||
			fb["source"] != "derived" || fb["basis"] != "no_alive_outbound" {
			t.Fatalf("fallback = %#v", obs["fallback"])
		}
		if servers := obs["servers"].([]any); len(servers) != 2 {
			t.Fatalf("servers = %#v", obs["servers"])
		}
	})

	t.Run("nil server slice and zero optional fields", func(t *testing.T) {
		res := invokeStatus(t, statusRuntime{
			process: xray.Status{Running: true, PID: 4216},
			view: engine.ObservatoryView{
				State:      xray.ObservabilityNoData,
				ObservedAt: 1797488840000,
			},
		})
		obs := observabilityOf(t, res)
		if obs["error_code"] != "" || obs["last_ok_ts"] != int64(0) ||
			obs["cold_start"] != false || obs["strategy"] != "" ||
			obs["engine_down"] != false {
			t.Fatalf("observability = %#v", obs)
		}
		servers, ok := obs["servers"].([]any)
		if !ok || len(servers) != 0 {
			t.Fatalf("servers = %#v, want an empty array", obs["servers"])
		}
		if _, exists := obs["fallback"]; exists {
			t.Fatalf("fallback must be omitted for a nil fallback: %#v", obs["fallback"])
		}
	})
}
