package policy

import (
	"context"
	"strings"
)

// FlowOffload evaluates the D-27/D-54 Flow Offload prerequisite from the same
// probes Policy Manager preflight uses: the OpenWrt firewall UCI settings and
// the live nftables flowtable state. It is read-only and never changes UCI,
// firewall, modules or sysctls. A setting is reported disabled only when both
// its persistent value and the runtime state prove it disabled; any probe
// error or incomplete inspection is reported as unknown and still warns.
func (b *Backend) FlowOffload(ctx context.Context) FlowOffloadState {
	var details []string
	uciSW, uciHW, uciErr := b.host.FlowOffloadConfig()
	uciKnown := uciErr == nil
	if uciErr != nil {
		details = append(details, "Flow Offload configuration probe failed: "+uciErr.Error())
	}
	runtimeKnown := false
	runtimeAny := false
	runtimeHW := false
	st, err := b.inspectNft(ctx)
	if err != nil {
		details = append(details, "Flow Offload runtime state probe failed: "+err.Error())
	} else {
		runtimeKnown = true
		for _, ft := range st.Flowtables {
			runtimeAny = true
			if hasStringFlag(ft.Flags, "offload") {
				runtimeHW = true
			}
		}
	}
	resolve := func(uci bool, runtimeEnabled bool) OffloadState {
		if uciKnown && uci {
			return OffloadEnabled
		}
		if runtimeEnabled {
			return OffloadEnabled
		}
		if !uciKnown || !runtimeKnown {
			return OffloadUnknown
		}
		return OffloadDisabled
	}
	state := FlowOffloadState{
		Software: resolve(uciSW, runtimeAny),
		Hardware: resolve(uciHW, runtimeHW),
		Detail:   strings.Join(details, "; "),
	}
	state.Warning = state.Software != OffloadDisabled || state.Hardware != OffloadDisabled
	return state
}
