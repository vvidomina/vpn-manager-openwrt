package subscriptions

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// syncCron keeps exactly one marked auto-update line in the standard OpenWrt
// crontab. No other line is modified, and no project-owned scheduler exists.
func (m *Manager) syncCron(policy config.Autoupdate) error {
	return updateCrontab(m.crontabPath, m.binaryPath, policy)
}

// cronSchedule returns the standard five-field schedule for an interval. The
// fixed minute avoids the top of the hour and midnight load.
func cronSchedule(intervalHours int) string {
	switch intervalHours {
	case 6:
		return "15 */6 * * *"
	case 12:
		return "15 */12 * * *"
	default:
		return "15 4 * * *"
	}
}

// cronLine builds the single managed line. The command runs the same download
// code in one-shot mode; it does not use the ubus API and needs no session.
func cronLine(binaryPath string, intervalHours int) string {
	return fmt.Sprintf("%s %s -autoupdate >/dev/null 2>&1 %s",
		cronSchedule(intervalHours), binaryPath, cronMarker)
}

// updateCrontab rewrites the crontab file with the managed line added or
// removed. The write is atomic inside the crontab directory.
func updateCrontab(path, binaryPath string, policy config.Autoupdate) error {
	if strings.TrimSpace(path) == "" {
		return vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.cron", "empty crontab path")
	}
	dir := filepath.Dir(path)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return vmerrors.New(vmerrors.CodeStorage, "subscriptions.cron", "crontab directory is not available")
	}

	var lines []string
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
			if strings.Contains(line, cronMarker) {
				continue
			}
			if strings.TrimSpace(line) == "" {
				continue
			}
			lines = append(lines, line)
		}
	case os.IsNotExist(err):
		lines = nil
	default:
		return vmerrors.Wrap(vmerrors.CodeStorage, "subscriptions.cron", err)
	}

	if policy.Enabled {
		lines = append(lines, cronLine(binaryPath, policy.IntervalHours))
	}

	body := ""
	if len(lines) > 0 {
		body = strings.Join(lines, "\n") + "\n"
	}
	if err := writeCrontab(path, []byte(body)); err != nil {
		return err
	}
	return nil
}

// writeCrontab publishes the file with the documented mode. A temporary file in
// the same directory keeps the replacement atomic.
func writeCrontab(path string, body []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".vpnmanager-cron-*")
	if err != nil {
		return vmerrors.Wrap(vmerrors.CodeStorage, "subscriptions.cron.temp", err)
	}
	name := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(name)
	}
	if _, err := tmp.Write(body); err != nil {
		cleanup()
		return vmerrors.Wrap(vmerrors.CodeStorage, "subscriptions.cron.write", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return vmerrors.Wrap(vmerrors.CodeStorage, "subscriptions.cron.chmod", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return vmerrors.Wrap(vmerrors.CodeStorage, "subscriptions.cron.sync", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return vmerrors.Wrap(vmerrors.CodeStorage, "subscriptions.cron.close", err)
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return vmerrors.Wrap(vmerrors.CodeStorage, "subscriptions.cron.rename", err)
	}
	return nil
}

// isTimeout reports a bounded-operation timeout from the HTTP client.
func isTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return netErr.Timeout()
	}
	return false
}
