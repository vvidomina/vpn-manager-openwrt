//go:build linux

package xray

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// deletedSuffix is appended by the kernel to the /proc/<pid>/exe target when the
// running binary was removed or replaced after the process started (an upgrade).
const deletedSuffix = " (deleted)"

// identityAttempts bounds how often a process is re-inspected when its kernel
// identity changes between the two stat reads. Exhausting it is an error, never
// an empty result: an identity that cannot be pinned down must not authorize a
// launch.
const identityAttempts = 3

// procInspector reads process facts from a process file system. Production uses
// the kernel inspector; tests substitute it to model an identity change
// deterministically.
type procInspector struct {
	readStat func(root string, pid int) (procInfo, bool, error)
	isXray   func(root string, pid int, binary string) (bool, error)
}

// kernelInspector inspects the real process file system.
var kernelInspector = procInspector{readStat: readProcessStat, isXray: processIsXray}

// stable returns the identity of pid and whether it runs Xray, but only when the
// kernel reports the same (pid, starttime) pair before and after the executable
// inspection. A process can exit and its PID be reused in between; the earlier
// inspection then describes a process that no longer exists and is never used as
// evidence about the new one. Such a process is re-inspected a bounded number of
// times, and an identity that does not settle is an error.
func (in procInspector) stable(root string, pid int, binary string) (procInfo, bool, error) {
	for attempt := 0; attempt < identityAttempts; attempt++ {
		before, alive, err := in.readStat(root, pid)
		if err != nil {
			return procInfo{}, false, err
		}
		if !alive {
			return procInfo{}, false, nil
		}
		match, err := in.isXray(root, pid, binary)
		if err != nil {
			return procInfo{}, false, err
		}
		after, alive, err := in.readStat(root, pid)
		if err != nil {
			return procInfo{}, false, err
		}
		if !alive {
			// The process exited while it was inspected.
			return procInfo{}, false, nil
		}
		if after.StartTime == before.StartTime {
			return before, match, nil
		}
		// The PID now names a different process. The inspection above belongs
		// to the earlier one and must not be applied to this identity.
	}
	return procInfo{}, false, fmt.Errorf("process %d changed identity while it was being inspected", pid)
}

// scanXrayProcesses enumerates the process file system under root and returns
// the live processes that are the Xray binary. Identity comes from the kernel,
// not from a PID file: /proc/<pid>/exe names the executable a process actually
// runs (the interpreter for a script), and /proc/<pid>/cmdline supplies the
// script path when the kernel reports an interpreter. A scan failure is
// returned as an error and is never reported as "no Xray process".
func scanXrayProcesses(root, binaryPath string) ([]procInfo, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("enumerate %s: %w", root, err)
	}
	binary := resolveBinary(binaryPath)
	found := make([]procInfo, 0)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, convErr := strconv.Atoi(entry.Name())
		if convErr != nil || pid <= 0 {
			continue
		}
		info, match, inspectErr := kernelInspector.stable(root, pid, binary)
		if inspectErr != nil {
			return nil, inspectErr
		}
		if match {
			found = append(found, info)
		}
	}
	return found, nil
}

// resolveBinary returns the absolute path of the configured binary with
// symbolic links resolved when possible.
func resolveBinary(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	return path
}

// readProcessStat returns the kernel start time of pid. The start time makes a
// process identity stable across PID reuse. alive is false when the process no
// longer exists, which is not an error.
func readProcessStat(root string, pid int) (procInfo, bool, error) {
	name := filepath.Join(root, strconv.Itoa(pid), "stat")
	raw, err := os.ReadFile(name)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
			return procInfo{}, false, nil
		}
		return procInfo{}, false, fmt.Errorf("read %s: %w", name, err)
	}
	// The command name is parenthesised and may itself contain spaces or
	// parentheses, so the fields start after the last ')'.
	text := string(raw)
	end := strings.LastIndex(text, ")")
	if end < 0 {
		return procInfo{}, false, fmt.Errorf("%s: no command field", name)
	}
	fields := strings.Fields(text[end+1:])
	// The fields continue at field 3 (state); starttime is field 22.
	const startTimeIndex = 22 - 3
	if len(fields) <= startTimeIndex {
		return procInfo{}, false, fmt.Errorf("%s: %d fields, starttime is missing", name, len(fields)+2)
	}
	start, convErr := strconv.ParseUint(fields[startTimeIndex], 10, 64)
	if convErr != nil {
		return procInfo{}, false, fmt.Errorf("%s: parse starttime %q: %w", name, fields[startTimeIndex], convErr)
	}
	return procInfo{PID: pid, StartTime: start}, true, nil
}

// readStartTime returns the start time of pid, or 0 when it cannot be read. The
// value is diagnostic identity evidence, not an ownership decision.
func readStartTime(root string, pid int) uint64 {
	info, alive, err := readProcessStat(root, pid)
	if err != nil || !alive {
		return 0
	}
	return info.StartTime
}

// processIsXray reports whether pid runs the Xray binary. The executable link is
// authoritative; the command line is used only to resolve the interpreter case
// of a script and as the fallback when the executable link is not readable.
func processIsXray(root string, pid int, binary string) (bool, error) {
	dir := filepath.Join(root, strconv.Itoa(pid))
	exe, err := os.Readlink(filepath.Join(dir, "exe"))
	switch {
	case err == nil:
		if executableIsXray(exe, binary) {
			return true, nil
		}
	case errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ESRCH):
		// The process disappeared, or it is a kernel thread with no executable
		// image. The command line decides.
	case errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM):
		// The executable of another user's process is not readable; the command
		// line is world-readable and decides.
	default:
		return false, fmt.Errorf("read %s/exe: %w", dir, err)
	}
	return argvIsXray(dir, binary)
}

// argvIsXray checks the kernel-provided argument vector. It matches an exact
// binary path or the approved executable name in argv[0]; it does not search the
// command line for substrings, so an unrelated process that merely mentions
// "xray" is not identified as one.
func argvIsXray(dir, binary string) (bool, error) {
	name := filepath.Join(dir, "cmdline")
	raw, err := os.ReadFile(name)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
			return false, nil
		}
		return false, fmt.Errorf("read %s: %w", name, err)
	}
	if len(raw) == 0 {
		return false, nil
	}
	args := strings.Split(strings.TrimRight(string(raw), "\x00"), "\x00")
	for i, arg := range args {
		clean := strings.TrimSuffix(arg, deletedSuffix)
		if clean == "" {
			continue
		}
		if i == 0 && (filepath.Base(clean) == "xray" || clean == binary) {
			return true, nil
		}
		if clean == binary {
			return true, nil
		}
	}
	return false, nil
}

// executableIsXray compares an /proc/<pid>/exe target with the configured binary.
func executableIsXray(exe, binary string) bool {
	clean := strings.TrimSuffix(exe, deletedSuffix)
	if clean == binary {
		return true
	}
	return filepath.Base(clean) == "xray"
}
