package api

import (
	"context"
	"math"

	"github.com/vvidomina/vpn-manager-openwrt/internal/logs"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// LogsFeatures is the read-only logs surface used by the ubus handler.
type LogsFeatures interface {
	List(ctx context.Context) (logs.ListResult, error)
	Tail(ctx context.Context, source string, lines int) (logs.TailResult, error)
	Rotation(ctx context.Context) (logs.Rotation, error)
}

// SetLogs registers the logs implementation.
func (s *Service) SetLogs(l LogsFeatures) { s.logs = l }

func (s *Service) logsCall(ctx context.Context, method string, args map[string]any) (map[string]any, error) {
	if s.logs == nil {
		return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.logs."+method,
			"log storage is not available")
	}
	switch method {
	case "list":
		res, err := s.logs.List(ctx)
		if err != nil {
			return nil, err
		}
		files := make([]any, 0, len(res.Files))
		for _, f := range res.Files {
			entry := map[string]any{
				"name":      f.Name,
				"size":      f.Size,
				"available": f.Available,
			}
			if f.MTime > 0 {
				entry["mtime"] = f.MTime
			}
			files = append(files, entry)
		}
		return map[string]any{"files": files}, nil

	case "tail":
		source, ok := args["file"].(string)
		if !ok || source == "" {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.logs.tail", "file is required")
		}
		lines, err := logLinesArg(args)
		if err != nil {
			return nil, err
		}
		res, err := s.logs.Tail(ctx, source, lines)
		if err != nil {
			return nil, err
		}
		out := make([]any, 0, len(res.Lines))
		for _, line := range res.Lines {
			out = append(out, line)
		}
		return map[string]any{"lines": out}, nil

	case "get_rotation":
		res, err := s.logs.Rotation(ctx)
		if err != nil {
			return nil, err
		}
		out := map[string]any{"threshold_mb": int64(res.ThresholdMB)}
		if res.LastRun != "" {
			out["last_run"] = res.LastRun
		}
		return out, nil
	}
	return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.logs."+method,
		"method is not implemented in this phase")
}

func logLinesArg(args map[string]any) (int, error) {
	raw, present := args["lines"]
	if !present {
		return logs.DefaultLines, nil
	}
	var n int64
	switch v := raw.(type) {
	case int:
		n = int64(v)
	case int32:
		n = int64(v)
	case int64:
		n = v
	case float64:
		if math.Trunc(v) != v {
			return 0, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.logs.tail", "lines must be 20, 50 or 100")
		}
		n = int64(v)
	default:
		return 0, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.logs.tail", "lines must be 20, 50 or 100")
	}
	if n != 20 && n != 50 && n != 100 {
		return 0, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.logs.tail", "lines must be 20, 50 or 100")
	}
	return int(n), nil
}
