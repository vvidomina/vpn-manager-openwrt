package subscriptions

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// syncCron keeps exactly one marked auto-update line in the standard OpenWrt
// crontab. No other line is modified, and no project-owned scheduler exists.
func (m *Manager) syncCron(policy config.Autoupdate, anchor time.Time) error {
	return updateCrontab(m.crontabPath, m.binaryPath, m.configPath, m.lockDir, m.logDir, policy, anchor)
}

// cronWindow is the range scanned by autoupdateSchedule.next. Two days cover
// every approved interval with a day to spare.
const cronWindow = 48 * 60

// autoupdateSchedule is the single managed crontab entry. It is anchored to the
// enable minute plus one interval, and the hour list repeats every interval in
// router local time. Standard crond therefore performs no run before that
// anchor and then keeps the interval, without a guard process or a retry loop.
type autoupdateSchedule struct {
	Minute int
	Hours  []int
}

// scheduleFor derives the minute and hour fields from the anchor. Every
// approved interval divides a day, so the hour list is the anchor hour plus
// each interval step, taken modulo 24 and sorted.
func scheduleFor(anchor time.Time, intervalHours int) autoupdateSchedule {
	if intervalHours <= 0 || intervalHours > 24 || 24%intervalHours != 0 {
		intervalHours = 24
	}
	hours := make([]int, 0, 24/intervalHours)
	for h := anchor.Hour(); len(hours) < 24/intervalHours; h += intervalHours {
		hours = append(hours, h%24)
	}
	sort.Ints(hours)
	return autoupdateSchedule{Minute: anchor.Minute(), Hours: hours}
}

// String renders the standard five-field schedule.
func (s autoupdateSchedule) String() string {
	parts := make([]string, 0, len(s.Hours))
	for _, h := range s.Hours {
		parts = append(parts, fmt.Sprintf("%d", h))
	}
	return fmt.Sprintf("%d %s * * *", s.Minute, strings.Join(parts, ","))
}

// next returns the first execution of this schedule after t, using the same
// wall-clock fields that crond matches. The zero time means no execution was
// found inside the scan window.
func (s autoupdateSchedule) next(after time.Time) time.Time {
	if len(s.Hours) == 0 {
		return time.Time{}
	}
	start := after.Truncate(time.Minute).Add(time.Minute)
	for i := 0; i < cronWindow; i++ {
		candidate := start.Add(time.Duration(i) * time.Minute)
		if candidate.Minute() != s.Minute {
			continue
		}
		for _, h := range s.Hours {
			if candidate.Hour() == h {
				return candidate
			}
		}
	}
	return time.Time{}
}

// anchorMinute drops the seconds of t. crond matches whole minutes only, so the
// anchor is the whole minute that contains the enable instant: the rotation
// then has no execution between the enable instant and the anchor plus one
// interval, and the first run is one interval after enabling within the
// one-minute resolution of crond. A later rounding would place the previous
// rotation point inside the waiting window and cause an immediate run.
func anchorMinute(t time.Time) time.Time { return t.Truncate(time.Minute) }

// firstRun returns the anchored first execution for an interval.
func firstRun(now time.Time, intervalHours int) time.Time {
	return anchorMinute(now).Add(time.Duration(intervalHours) * time.Hour)
}

// shellCronQuote quotes one argument for the POSIX shell that crond runs.
// Single quotes protect spaces, quotes, backslashes and shell metacharacters.
// BusyBox crond (OpenWrt 25.12.6, BusyBox 1.37.0) ends the command at a '#'
// before the shell runs it and has no '%' expansion, while other crons treat
// '%' as a newline. Both characters are therefore emitted through a printf
// command substitution, so the command line never contains a raw '%' or '#'.
func shellCronQuote(value string) (string, error) {
	if strings.ContainsAny(value, "\r\n") {
		return "", vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.cron",
			"cron argument cannot contain a line break")
	}
	var b strings.Builder
	b.WriteByte('\'')
	for i := 0; i < len(value); i++ {
		c := value[i]
		switch c {
		case '\'':
			// Close the quoted string, add an escaped quote, reopen it.
			b.WriteString(`'\''`)
		case '%', '#':
			// Close the quoted string, expand the byte with printf and reopen.
			b.WriteByte('\'')
			b.WriteString(`"$(printf '\`)
			b.WriteString(fmt.Sprintf("%03o", c))
			b.WriteString(`')"`)
			b.WriteByte('\'')
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('\'')
	return b.String(), nil
}

// cronCommand builds the quoted one-shot command. The configured settings path
// and the lock and log directory overrides are passed explicitly so the
// scheduled process uses the same persistent root, candidate lock,
// subscription lock and log directory as the daemon.
func cronCommand(binaryPath, configPath, lockDir, logDir string) (string, error) {
	args := []string{"-autoupdate", "-config", configPath}
	if lockDir != "" {
		args = append(args, "-lock-dir", lockDir)
	}
	if logDir != "" {
		args = append(args, "-log-dir", logDir)
	}
	parts := make([]string, 0, len(args)+1)
	quoted, err := shellCronQuote(binaryPath)
	if err != nil {
		return "", err
	}
	parts = append(parts, quoted)
	for _, arg := range args {
		quoted, err := shellCronQuote(arg)
		if err != nil {
			return "", err
		}
		parts = append(parts, quoted)
	}
	return strings.Join(parts, " "), nil
}

// cronLine builds the single managed line. The command runs the same download
// code in one-shot mode; it does not use the ubus API and needs no session.
func cronLine(binaryPath, configPath, lockDir, logDir string, policy config.Autoupdate, anchor time.Time) (string, error) {
	command, err := cronCommand(binaryPath, configPath, lockDir, logDir)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s %s >/dev/null 2>&1 %s",
		scheduleFor(anchor, policy.IntervalHours).String(), command, cronMarker), nil
}

// updateCrontab rewrites the crontab file with the managed line added or
// removed. The write is atomic inside the crontab directory.
func updateCrontab(path, binaryPath, configPath, lockDir, logDir string, policy config.Autoupdate, anchor time.Time) error {
	if strings.TrimSpace(path) == "" {
		return vmerrors.New(vmerrors.CodeInvalidArgument, "subscriptions.cron", "empty crontab path")
	}
	dir := filepath.Dir(path)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return vmerrors.New(vmerrors.CodeStorage, "subscriptions.cron", "crontab directory is not available")
	}

	var lines []string
	data, err := os.ReadFile(path)
	exists := err == nil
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
		line, lineErr := cronLine(binaryPath, configPath, lockDir, logDir, policy, anchor)
		if lineErr != nil {
			return lineErr
		}
		lines = append(lines, line)
	}

	body := ""
	if len(lines) > 0 {
		body = strings.Join(lines, "\n") + "\n"
	}
	// An unchanged file is not rewritten. A daemon start with auto-update
	// disabled must not touch the OpenWrt crontab, and an installation without
	// a crontab file must not gain an empty one.
	if !exists && body == "" {
		return nil
	}
	if exists && bytes.Equal(data, []byte(body)) {
		return nil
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
