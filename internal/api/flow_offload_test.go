package api

import (
	"context"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/policy"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
)

type fakeFlowOffload struct {
	state policy.FlowOffloadState
}

func (f fakeFlowOffload) FlowOffload(context.Context) policy.FlowOffloadState {
	return f.state
}

func TestStatusFlowOffloadMatchesCapabilityResult(t *testing.T) {
	now := fixedTime()
	cases := []struct {
		name     string
		provider FlowOffloadProvider
		software string
		hardware string
		warning  bool
		detail   bool
	}{
		{
			name:     "missing provider is unknown and warns",
			provider: nil,
			software: "unknown",
			hardware: "unknown",
			warning:  true,
			detail:   true,
		},
		{
			name: "both disabled",
			provider: fakeFlowOffload{state: policy.FlowOffloadState{
				Software: policy.OffloadDisabled, Hardware: policy.OffloadDisabled,
			}},
			software: "disabled",
			hardware: "disabled",
			warning:  false,
		},
		{
			name: "software enabled warns",
			provider: fakeFlowOffload{state: policy.FlowOffloadState{
				Software: policy.OffloadEnabled, Hardware: policy.OffloadDisabled, Warning: true,
			}},
			software: "enabled",
			hardware: "disabled",
			warning:  true,
		},
		{
			name: "hardware enabled warns",
			provider: fakeFlowOffload{state: policy.FlowOffloadState{
				Software: policy.OffloadDisabled, Hardware: policy.OffloadEnabled, Warning: true,
			}},
			software: "disabled",
			hardware: "enabled",
			warning:  true,
		},
		{
			name: "unknown is never shown disabled",
			provider: fakeFlowOffload{state: policy.FlowOffloadState{
				Software: policy.OffloadUnknown, Hardware: policy.OffloadUnknown, Warning: true,
				Detail: "Flow Offload configuration probe failed: permission denied",
			}},
			software: "unknown",
			hardware: "unknown",
			warning:  true,
			detail:   true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := New(&fakeCore{snap: state.Derive(false, now), ready: true})
			svc.SetFlowOffload(tc.provider)
			res := svc.statusResult(context.Background())
			flow, ok := res["flow_offload"].(map[string]any)
			if !ok {
				t.Fatalf("flow_offload missing or wrong type: %T", res["flow_offload"])
			}
			if flow["software"] != tc.software || flow["hardware"] != tc.hardware || flow["warning"] != tc.warning {
				t.Fatalf("flow_offload = %v, want software=%s hardware=%s warning=%v", flow, tc.software, tc.hardware, tc.warning)
			}
			_, hasDetail := flow["detail"]
			if hasDetail != tc.detail {
				t.Fatalf("detail presence = %v, want %v (%v)", hasDetail, tc.detail, flow)
			}
		})
	}
}
