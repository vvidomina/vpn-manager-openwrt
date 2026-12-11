package api

import (
	"context"

	"github.com/vvidomina/vpn-manager-openwrt/internal/engine"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

// Runtime is the engine surface used by the ubus handler. A nil value keeps
// enable, disable and the observability block unavailable.
type Runtime interface {
	Enable(ctx context.Context, serverID, profileID string) (xray.Status, error)
	Disable(ctx context.Context) error
	Process(ctx context.Context) (xray.Status, error)
	Observe(ctx context.Context) engine.ObservatoryView
	GetStrategy(ctx context.Context) (strategy, mode, override string, err error)
	Selection(ctx context.Context) (engine.SelectionView, error)
	SetStrategy(ctx context.Context, strategy string) error
	SetOverride(ctx context.Context, serverID string) error
}

// SetRuntime registers the Phase 4 engine.
func (s *Service) SetRuntime(r Runtime) { s.runtime = r }

// startRuntime runs enable or disable as the Core's single long operation. The
// call returns op_id and the work uses the daemon context.
func (s *Service) startRuntime(opType, token string, work func(ctx context.Context) error) (string, error) {
	if s.core == nil {
		return "", vmerrors.New(vmerrors.CodeInvalidState, opType, "core is not available")
	}
	opID, started, err := s.core.SubmitOperation(opType, token)
	if err != nil {
		return "", err
	}
	if !started {
		return opID, nil
	}
	ctx := s.baseCtx
	if ctx == nil {
		ctx = context.Background()
	}
	_ = s.core.SetOperationProgress(opID, "validate", 20)
	go func() {
		opErr := work(ctx)
		if opErr == nil {
			_ = s.core.SetOperationProgress(opID, "apply", 100)
		}
		_ = s.core.FinishOperation(opID, opErr)
	}()
	return opID, nil
}
