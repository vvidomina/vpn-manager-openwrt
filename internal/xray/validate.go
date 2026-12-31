package xray

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// DefaultValidateTimeout bounds one `xray run -test` execution. A timeout is a
// validation failure, not a reason to publish the configuration.
const DefaultValidateTimeout = 15 * time.Second

// Validate runs the exact pinned Xray binary with `run -test` on the generated
// configuration. The temporary file is removed in every path. The returned
// error never contains Xray stderr: it can echo configuration content.
func (m *ProcessManager) Validate(ctx context.Context, configJSON []byte) error {
	if len(configJSON) == 0 {
		return vmerrors.New(vmerrors.CodeInvalidArgument, "xray.validate", "empty configuration")
	}
	if err := m.checkBinary(); err != nil {
		return err
	}
	timeout := DefaultValidateTimeout
	if deadline, ok := ctx.Deadline(); ok {
		if left := time.Until(deadline); left > 0 && left < timeout {
			timeout = left
		}
	}
	if timeout <= 0 {
		return vmerrors.New(vmerrors.CodeTimeout, "xray.validate", "validation deadline already exceeded")
	}

	tmp, err := os.CreateTemp("", "vpnmanager-xray-test-*.json")
	if err != nil {
		return vmerrors.Wrap(vmerrors.CodeStorage, "xray.validate", err)
	}
	name := tmp.Name()
	defer func() { _ = os.Remove(name) }()
	if _, err := tmp.Write(configJSON); err != nil {
		_ = tmp.Close()
		return vmerrors.Wrap(vmerrors.CodeStorage, "xray.validate", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return vmerrors.Wrap(vmerrors.CodeStorage, "xray.validate", err)
	}
	if err := tmp.Close(); err != nil {
		return vmerrors.Wrap(vmerrors.CodeStorage, "xray.validate", err)
	}

	vctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(vctx, m.binary, "run", "-test", "-config", name)
	cmd.Env = m.commandEnv()
	cmd.Stdout = nil
	cmd.Stderr = nil
	runErr := cmd.Run()
	if errors.Is(vctx.Err(), context.DeadlineExceeded) {
		return vmerrors.New(vmerrors.CodeTimeout, "xray.validate",
			fmt.Sprintf("xray run -test did not finish within %s", timeout))
	}
	if runErr != nil {
		var ee *exec.ExitError
		if errors.As(runErr, &ee) {
			return vmerrors.New(vmerrors.CodeValidation, "xray.validate",
				fmt.Sprintf("xray run -test rejected the configuration (exit code %d)", ee.ExitCode()))
		}
		return vmerrors.Wrap(vmerrors.CodeInternal, "xray.validate", runErr)
	}
	return nil
}
