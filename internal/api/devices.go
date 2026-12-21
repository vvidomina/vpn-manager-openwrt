package api

import (
	"context"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/devices"
	"github.com/vvidomina/vpn-manager-openwrt/internal/requestctx"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// DeviceFeatures is the Device Manager surface used by the ubus handler.
type DeviceFeatures interface {
	List(ctx context.Context) (devices.ListResult, error)
	Rename(ctx context.Context, mac, label string, meta devices.Meta) (devices.Item, error)
	SetMode(ctx context.Context, mac, mode string, meta devices.Meta) (devices.Item, error)
	Delete(ctx context.Context, mac string, meta devices.Meta) error
}

// SetDevices registers the Device Manager implementation.
func (s *Service) SetDevices(d DeviceFeatures) { s.devices = d }

// SetDeviceAuditActor registers the verified session actor lookup used in the
// settings audit. Without it, a SID actor falls back to the redacted form.
func (s *Service) SetDeviceAuditActor(fn func(ctx context.Context, sid string) string) {
	s.deviceActor = fn
}

// SetDeviceAccessChecker reports whether the current session holds a device
// permission. It drives which controls the page may render; the dispatcher
// remains the authoritative authorization boundary for every call.
func (s *Service) SetDeviceAccessChecker(fn func(ctx context.Context, sid, method string) bool) {
	s.deviceAllow = fn
}

func (s *Service) devicesCall(ctx context.Context, method string, args map[string]any) (map[string]any, error) {
	if s.devices == nil {
		return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.devices."+method,
			"device storage is not available")
	}
	switch method {
	case "list":
		if err := rejectUnknownArgs(args, "ubus_rpc_session"); err != nil {
			return nil, deviceArgError("vpnmanager.devices.list", err.Error())
		}
		res, err := s.devices.List(ctx)
		if err != nil {
			return nil, err
		}
		items := make([]any, 0, len(res.Items))
		for _, item := range res.Items {
			items = append(items, deviceItemMap(item))
		}
		sources := make([]any, 0, len(res.Discovery.Sources))
		for _, src := range res.Discovery.Sources {
			m := map[string]any{"name": src.Name, "status": src.Status}
			if src.Reason != "" {
				m["reason"] = src.Reason
			}
			sources = append(sources, m)
		}
		disc := map[string]any{
			"state":         res.Discovery.State,
			"max_devices":   int64(res.Discovery.MaxDevices),
			"limit_reached": res.Discovery.LimitReached,
			"sources":       sources,
		}
		if res.Discovery.LimitError != "" {
			disc["limit_error"] = res.Discovery.LimitError
		} else {
			disc["limit_error"] = nil
		}
		control, admin := s.devicePermissions(ctx)
		return map[string]any{
			"discovery":   disc,
			"items":       items,
			"permissions": map[string]any{"control": control, "admin": admin},
		}, nil

	case "rename":
		if err := rejectUnknownArgs(args, "ubus_rpc_session", "mac", "label"); err != nil {
			return nil, deviceArgError("vpnmanager.devices.rename", err.Error())
		}
		mac, err := requiredStringArg(args, "mac", "vpnmanager.devices.rename")
		if err != nil {
			return nil, err
		}
		label, err := requiredStringArg(args, "label", "vpnmanager.devices.rename")
		if err != nil {
			return nil, err
		}
		item, err := s.devices.Rename(ctx, mac, label, s.deviceMeta(ctx))
		if err != nil {
			return nil, err
		}
		return map[string]any{"item": deviceItemMap(item)}, nil

	case "set_mode":
		if err := rejectUnknownArgs(args, "ubus_rpc_session", "mac", "mode"); err != nil {
			return nil, deviceArgError("vpnmanager.devices.set_mode", err.Error())
		}
		mac, err := requiredStringArg(args, "mac", "vpnmanager.devices.set_mode")
		if err != nil {
			return nil, err
		}
		mode, err := requiredStringArg(args, "mode", "vpnmanager.devices.set_mode")
		if err != nil {
			return nil, err
		}
		item, err := s.devices.SetMode(ctx, mac, mode, s.deviceMeta(ctx))
		if err != nil {
			return nil, err
		}
		return map[string]any{"item": deviceItemMap(item)}, nil

	case "delete":
		if err := rejectUnknownArgs(args, "ubus_rpc_session", "mac", "confirm"); err != nil {
			return nil, deviceArgError("vpnmanager.devices.delete", err.Error())
		}
		mac, err := requiredStringArg(args, "mac", "vpnmanager.devices.delete")
		if err != nil {
			return nil, err
		}
		raw, present := args["confirm"]
		confirm, ok := raw.(bool)
		if !present || !ok || !confirm {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.devices.delete", "confirm:true is required")
		}
		if err := s.devices.Delete(ctx, mac, s.deviceMeta(ctx)); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	}
	return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.devices."+method,
		"method is not implemented in this phase")
}

func (s *Service) devicePermissions(ctx context.Context) (control, admin bool) {
	sid, ok := requestctx.SessionSID(ctx)
	if !ok || s.deviceAllow == nil {
		return false, false
	}
	return s.deviceAllow(ctx, sid, "rename") || s.deviceAllow(ctx, sid, "set_mode"),
		s.deviceAllow(ctx, sid, "delete")
}

func (s *Service) deviceMeta(ctx context.Context) devices.Meta {
	sid, ok := requestctx.SessionSID(ctx)
	if !ok {
		return devices.Meta{Actor: "api", Source: "api"}
	}
	actor := ""
	if s.deviceActor != nil {
		actor = s.deviceActor(ctx, sid)
	}
	if strings.TrimSpace(actor) == "" {
		actor = "sid:" + firstEight(sid)
	}
	return devices.Meta{Actor: actor, Source: "luci"}
}

func firstEight(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}

func deviceItemMap(item devices.Item) map[string]any {
	m := map[string]any{
		"mac":          item.MAC,
		"label":        item.Label,
		"display_name": item.DisplayName,
		"mode":         string(item.Mode),
		"presence":     item.Presence,
		"section":      item.Section,
		"deletable":    item.Deletable,
	}
	if item.Hostname != "" {
		m["hostname"] = item.Hostname
	} else {
		m["hostname"] = nil
	}
	if item.IP != "" {
		m["ip"] = item.IP
	} else {
		m["ip"] = nil
	}
	return m
}

type deviceArgErrorText string

func (e deviceArgErrorText) Error() string { return string(e) }

func deviceArgError(op, msg string) error {
	return vmerrors.New(vmerrors.CodeInvalidArgument, op, msg)
}

func rejectUnknownArgs(args map[string]any, allowed ...string) error {
	set := make(map[string]bool, len(allowed))
	for _, name := range allowed {
		set[name] = true
	}
	for name := range args {
		if !set[name] {
			return deviceArgErrorText("unknown argument: " + name)
		}
	}
	return nil
}

func requiredStringArg(args map[string]any, name, op string) (string, error) {
	raw, ok := args[name]
	if !ok {
		return "", vmerrors.New(vmerrors.CodeInvalidArgument, op, name+" is required")
	}
	s, ok := raw.(string)
	if !ok {
		return "", vmerrors.New(vmerrors.CodeInvalidArgument, op, name+" must be a string")
	}
	return s, nil
}
