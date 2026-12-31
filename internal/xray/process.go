package xray

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// Runtime file names and limits of the single launcher (document 52 section
// 8.2, document 71 section 4.7).
const (
	// LockFileName is the singleton lock inside /var/run/vpn-manager.
	LockFileName = "xray.lock"
	// PIDFileName is diagnostics only: it is neither a lock nor proof that the
	// process is alive.
	PIDFileName = "xray.pid"
	// runtimeConfigPattern names the temporary runtime configuration of one run.
	// A unique name per run keeps two racing launchers from sharing a file.
	runtimeConfigPattern = ".xray-*.json"

	// DefaultBinaryPath is the approved Xray path of the package layout.
	DefaultBinaryPath = "/usr/bin/xray"

	// DefaultConfigPath is the approved persistent engine configuration (Q-3,
	// document 52 section 9.3). The daemon starts the child from this file only;
	// it never generates a configuration here.
	DefaultConfigPath = "/etc/vpnmanager/xray/config.json"

	// DefaultStopTimeout bounds the graceful termination of the owned child.
	DefaultStopTimeout = 5 * time.Second
	// DefaultKillTimeout bounds the wait after the single SIGKILL escalation.
	DefaultKillTimeout = 2 * time.Second
	// DefaultStartupWait is the window in which an immediate child exit is
	// reported as a start failure instead of RUNNING.
	DefaultStartupWait = 300 * time.Millisecond

	// EngineDownReason is the published reason of D-16.
	EngineDownReason = "DEGRADED/ENGINE_DOWN"

	// defaultProcRoot is the kernel process file system used to prove process
	// identity. It is a field of the manager only so tests can substitute an
	// isolated tree.
	defaultProcRoot = "/proc"
)

// procInfo identifies a live process as the kernel sees it: a PID alone is
// reusable, the pair (PID, start time) is not.
type procInfo struct {
	PID       int
	StartTime uint64
}

// ExitInfo describes the observed termination of the child process. It is the
// diagnostic evidence D-16 requires; it never carries configuration content.
type ExitInfo struct {
	PID        int
	Code       int
	Err        string
	Unexpected bool
	At         time.Time
}

// ProcessOptions configures the process manager. Paths are fixed by the caller:
// the daemon uses the approved lock directory and the runtime directory.
type ProcessOptions struct {
	BinaryPath string
	// AssetsDir is passed as XRAY_LOCATION_ASSET to validation and runtime
	// commands so the managed Xray resolves shared GeoData files consistently.
	AssetsDir string
	// ConfigPath is the persistent configuration the component starts the child
	// from. It is read, never written, by this package.
	ConfigPath  string
	RuntimeDir  string
	LockPath    string
	PIDPath     string
	StopTimeout time.Duration
	KillTimeout time.Duration
	StartupWait time.Duration
	// Output receives the child's stdout and stderr. The daemon passes its own
	// stderr, which procd forwards to syslog; no separate Xray log file and no
	// log manager are created.
	Output io.Writer
	Log    logging.Logger
}

// ProcessManager is the real Xray Manager for process ownership: it starts the
// child only through the single launcher, detects its exit, stops it within a
// bounded time and reports status. Configuration generation (Build) and
// `xray run -test` validation (Validate) belong to a later task.
type ProcessManager struct {
	binary      string
	assetsDir   string
	configPath  string
	runtimeDir  string
	lockPath    string
	pidPath     string
	stopT       time.Duration
	killT       time.Duration
	startupWait time.Duration
	output      io.Writer
	log         logging.Logger
	procRoot    string

	// Active configuration identity of the running child. The generation is
	// monotonic for this manager instance; the hash is the exact bytes the
	// running child was started from. TProxyReadiness requires both.
	configHash    string
	configGen     uint64
	lastConfigGen uint64
	cfgPath       string

	// inspectSockets is nil in production (kernel probe); focused tests
	// replace it to model socket results deterministically.
	inspectSockets func(pid, port int) socketInspection

	// OnExit is called from the wait goroutine after the child terminated
	// without a Stop request (D-16). It must not call back into the manager.
	OnExit func(ExitInfo)

	opMu sync.Mutex // serializes Start and Stop

	mu         sync.Mutex
	cmd        *exec.Cmd
	pid        int
	childStart uint64
	startedAt  time.Time
	done       chan struct{}
	stopping   bool
	exit       ExitInfo
}

// NewProcessManager creates the manager. No files are created and no process is
// started until Start is called.
func NewProcessManager(opts ProcessOptions) *ProcessManager {
	m := &ProcessManager{
		binary:      opts.BinaryPath,
		assetsDir:   opts.AssetsDir,
		configPath:  opts.ConfigPath,
		runtimeDir:  opts.RuntimeDir,
		lockPath:    opts.LockPath,
		pidPath:     opts.PIDPath,
		stopT:       opts.StopTimeout,
		killT:       opts.KillTimeout,
		startupWait: opts.StartupWait,
		output:      opts.Output,
		log:         opts.Log,
		procRoot:    defaultProcRoot,
	}
	if m.binary == "" {
		m.binary = DefaultBinaryPath
	}
	if m.configPath == "" {
		m.configPath = DefaultConfigPath
	}
	if m.stopT <= 0 {
		m.stopT = DefaultStopTimeout
	}
	if m.killT <= 0 {
		m.killT = DefaultKillTimeout
	}
	if m.startupWait < 0 {
		m.startupWait = 0
	}
	if m.output == nil {
		m.output = os.Stderr
	}
	return m
}

// Name implements core.Component through Component.
func (m *ProcessManager) Name() string { return "xray" }

// Build delegates to the deterministic configuration compiler.
func (m *ProcessManager) Build(ctx context.Context, cfg any) (BuildResult, error) {
	return NewCompiler().Build(ctx, cfg)
}

// Start launches the child through the single launcher. One launch path only:
// the lock is taken with flock(LOCK_EX|LOCK_NB), the descriptor is passed across
// execve, and the launcher never terminates or adopts a foreign process.
func (m *ProcessManager) Start(ctx context.Context, configJSON []byte) (Status, error) {
	if len(configJSON) == 0 {
		return Status{}, vmerrors.New(vmerrors.CodeInvalidArgument, "xray.start", "empty configuration")
	}
	if err := m.checkPaths(); err != nil {
		return Status{}, err
	}
	if err := ctx.Err(); err != nil {
		return Status{}, vmerrors.Wrap(vmerrors.CodeTimeout, "xray.start", err)
	}

	m.opMu.Lock()
	defer m.opMu.Unlock()

	m.mu.Lock()
	running := m.cmd != nil
	pid := m.pid
	m.mu.Unlock()
	if running {
		return Status{}, vmerrors.New(vmerrors.CodeConflict, "xray.start",
			fmt.Sprintf("xray is already running (pid %d)", pid))
	}

	if err := m.checkBinary(); err != nil {
		return Status{}, err
	}

	cfgPath, err := m.writeConfig(configJSON)
	if err != nil {
		return Status{}, err
	}

	// The lock file decides the singleton. A held lock means an engine whose
	// ownership this launcher cannot prove: refuse, do not adopt, do not kill.
	lock, err := acquireLock(m.lockPath)
	if err != nil {
		return Status{}, m.refuseStart(err, cfgPath)
	}

	// The lock is ours, so no engine launched through this launcher is running.
	// Any live Xray process is therefore one this manager does not own: an
	// orphan of a previous generation, or a process started by hand. Refuse
	// without adopting, signalling or overwriting anything (Q-8, document 71
	// section 4.7). A scan that cannot complete also refuses the launch.
	if err := m.checkForeignProcess(); err != nil {
		_ = lock.Close()
		return Status{}, m.refuseStart(err, cfgPath)
	}

	cmd := exec.Command(m.binary, "run", "-config", cfgPath)
	cmd.Env = m.commandEnv()
	cmd.Stdout = m.output
	cmd.Stderr = m.output
	// ExtraFiles maps the lock to the child's own descriptor. The parent's
	// descriptor stays close-on-exec, so unrelated helper processes never
	// inherit the singleton lock.
	cmd.ExtraFiles = []*os.File{lock}

	if err := cmd.Start(); err != nil {
		_ = lock.Close()
		// No child was created, so the private configuration of this attempt
		// must not outlive it. A cleanup failure is reported, never allowed to
		// replace the start error that explains the failure.
		return Status{}, m.refuseStart(
			vmerrors.Wrap(vmerrors.CodeInternal, "xray.start", err), cfgPath)
	}

	done := make(chan struct{})
	m.mu.Lock()
	m.cmd = cmd
	m.pid = cmd.Process.Pid
	m.childStart = readStartTime(m.procRoot, cmd.Process.Pid)
	m.startedAt = time.Now()
	m.done = done
	m.stopping = false
	m.exit = ExitInfo{}
	m.lastConfigGen++
	m.configGen = m.lastConfigGen
	m.configHash = configHash(configJSON)
	m.cfgPath = cfgPath
	m.mu.Unlock()

	pid = cmd.Process.Pid
	go m.wait(cmd, lock, done, cfgPath)
	m.writePIDFile(pid)

	// Bounded startup window: an exit inside it is a failed start, never a
	// running engine, so a broken configuration cannot yield RUNNING.
	if m.startupWait > 0 {
		timer := time.NewTimer(m.startupWait)
		defer timer.Stop()
		select {
		case <-done:
			m.mu.Lock()
			exit := m.exit
			m.mu.Unlock()
			return Status{}, vmerrors.New(vmerrors.CodeInternal, "xray.start",
				fmt.Sprintf("xray (pid %d) exited during startup with code %d", exit.PID, exit.Code))
		case <-timer.C:
		}
	}

	m.logInfo("xray started", "pid", pid, "config", cfgPath)
	return Status{Running: true, PID: pid, StartedAt: m.startedAt.Format(time.RFC3339)}, nil
}

// Stop terminates the owned child: SIGTERM, a bounded graceful wait, one SIGKILL
// escalation and a bounded second wait. A timeout is reported, never hidden.
// Stop is idempotent and never touches a process this manager did not start.
func (m *ProcessManager) Stop(ctx context.Context) error {
	m.opMu.Lock()
	defer m.opMu.Unlock()

	m.mu.Lock()
	cmd, done := m.cmd, m.done
	if cmd == nil || cmd.Process == nil {
		m.mu.Unlock()
		return nil
	}
	m.stopping = true
	pid := cmd.Process.Pid
	m.mu.Unlock()

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		m.logWarn("xray did not accept SIGTERM", "pid", pid, "error", err)
	}

	grace := m.stopT
	if deadline, ok := ctx.Deadline(); ok {
		if left := time.Until(deadline); left < grace {
			grace = left
		}
	}
	if grace <= 0 {
		grace = time.Millisecond
	}

	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case <-done:
		return m.verifyLockReleased(pid)
	case <-ctx.Done():
	case <-timer.C:
	}

	// Graceful termination failed: escalate once and report the failure instead
	// of leaving an owned child behind.
	if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		m.logWarn("xray did not accept SIGKILL", "pid", pid, "error", err)
	}
	killTimer := time.NewTimer(m.killT)
	defer killTimer.Stop()
	select {
	case <-done:
	case <-killTimer.C:
		return vmerrors.New(vmerrors.CodeTimeout, "xray.stop",
			fmt.Sprintf("xray (pid %d) did not terminate after SIGTERM and SIGKILL", pid))
	}
	if err := m.verifyLockReleased(pid); err != nil {
		return err
	}
	return vmerrors.New(vmerrors.CodeTimeout, "xray.stop",
		fmt.Sprintf("xray (pid %d) did not stop gracefully within %s; SIGKILL was used", pid, grace))
}

// verifyLockReleased proves through the kernel lock state that the managed
// child no longer holds the singleton after it was reaped. A held or
// unverifiable lock is an explicit failure; Stop never returns success while a
// subsequent Start would observe lock_held.
func (m *ProcessManager) verifyLockReleased(pid int) error {
	held, err := lockIsHeld(m.lockPath)
	if err != nil {
		return vmerrors.Wrap(vmerrors.CodeInternal, "xray.stop",
			fmt.Errorf("cannot verify the Xray lock after pid %d exited: %w", pid, err))
	}
	if held {
		return vmerrors.New(vmerrors.CodeConflict, "xray.stop",
			fmt.Sprintf("xray (pid %d) exited but the singleton lock %s is still held", pid, m.lockPath))
	}
	return nil
}

// commandEnv builds the child environment with XRAY_LOCATION_ASSET pointing at
// the VPN Manager-owned geodata directory when configured.
func (m *ProcessManager) commandEnv() []string {
	env := os.Environ()
	if strings.TrimSpace(m.assetsDir) == "" {
		return env
	}
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if strings.HasPrefix(kv, "XRAY_LOCATION_ASSET=") {
			continue
		}
		out = append(out, kv)
	}
	return append(out, "XRAY_LOCATION_ASSET="+m.assetsDir)
}

// Status reports the observed child, not an assumption: Running is true only
// while the started child is tracked by this manager.
func (m *ProcessManager) Status(ctx context.Context) (Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cmd == nil || m.cmd.Process == nil {
		return Status{Running: false}, nil
	}
	return Status{
		Running:   true,
		PID:       m.pid,
		StartedAt: m.startedAt.Format(time.RFC3339),
	}, nil
}

// wait reaps the child, releases the lock descriptor, removes the runtime
// artefacts of the run and reports an unexpected exit (D-16). The state is
// cleared only after the cleanup, so a new Start cannot collide with it.
func (m *ProcessManager) wait(cmd *exec.Cmd, lock *os.File, done chan struct{}, cfgPath string) {
	err := cmd.Wait()

	m.mu.Lock()
	pid := m.pid
	stopping := m.stopping
	m.mu.Unlock()

	// The kernel releases the lock when the last descriptor is closed: ours
	// here, the child's when it terminated.
	_ = lock.Close()
	m.removePIDFile(pid)
	_ = m.removeRuntimeConfig(cfgPath)

	info := ExitInfo{
		PID:        pid,
		Code:       exitCode(err),
		Err:        errText(err),
		Unexpected: !stopping,
		At:         time.Now(),
	}

	m.mu.Lock()
	m.cmd = nil
	m.pid = 0
	m.childStart = 0
	m.done = nil
	m.stopping = false
	m.exit = info
	m.configHash = ""
	m.configGen = 0
	m.cfgPath = ""
	m.mu.Unlock()

	close(done)

	if info.Unexpected {
		m.logError("xray exited unexpectedly; no automatic restart",
			"pid", pid, "exit_code", info.Code, "reason", info.Err)
		if m.OnExit != nil {
			m.OnExit(info)
		}
	}
}

// checkPaths verifies that the caller supplied the approved paths.
func (m *ProcessManager) checkPaths() error {
	if strings.TrimSpace(m.runtimeDir) == "" {
		return vmerrors.New(vmerrors.CodeInvalidArgument, "xray.start", "empty runtime directory")
	}
	if strings.TrimSpace(m.lockPath) == "" {
		return vmerrors.New(vmerrors.CodeInvalidArgument, "xray.start", "empty lock path")
	}
	return nil
}

// checkBinary reports a missing or unusable binary before any lock is taken.
func (m *ProcessManager) checkBinary() error {
	info, err := os.Stat(m.binary)
	if err != nil {
		switch {
		case os.IsNotExist(err):
			return vmerrors.Wrap(vmerrors.CodeNotFound, "xray.start", err)
		case os.IsPermission(err):
			return vmerrors.Wrap(vmerrors.CodeForbidden, "xray.start", err)
		default:
			return vmerrors.Wrap(vmerrors.CodeInternal, "xray.start", err)
		}
	}
	if info.IsDir() {
		return vmerrors.New(vmerrors.CodeInvalidArgument, "xray.start",
			"xray binary path is a directory: "+m.binary)
	}
	return nil
}

// findForeignXray returns live Xray processes that this manager does not own.
// The PID file is not consulted: it is diagnostics only and proves nothing about
// ownership. The manager's own child is excluded by its PID, and the kernel
// start time is carried with every match so a reused PID is not mistaken for a
// live process. An inspection failure is returned as an error.
func (m *ProcessManager) findForeignXray() ([]procInfo, error) {
	found, err := scanXrayProcesses(m.procRoot, m.binary)
	if err != nil {
		return nil, err
	}
	self := os.Getpid()
	m.mu.Lock()
	ownPID, ownStart := m.pid, m.childStart
	m.mu.Unlock()
	foreign := make([]procInfo, 0, len(found))
	for _, p := range found {
		if p.PID == self {
			continue
		}
		// The own child is identified by PID and start time; an unknown start
		// time falls back to the PID alone, which errs towards the manager's
		// own child rather than towards a false refusal.
		if ownPID > 0 && p.PID == ownPID && (ownStart == 0 || p.StartTime == ownStart) {
			continue
		}
		foreign = append(foreign, p)
	}
	return foreign, nil
}

// checkForeignProcess refuses a launch when an Xray process that this manager
// does not own is alive. An incomplete or failed inspection refuses as well:
// it is not evidence that no Xray process exists.
func (m *ProcessManager) checkForeignProcess() error {
	foreign, err := m.findForeignXray()
	if err != nil {
		return vmerrors.New(vmerrors.CodeInternal, "xray.start",
			"cannot verify that no Xray process is running: "+err.Error())
	}
	if len(foreign) == 0 {
		return nil
	}
	pids := make([]string, 0, len(foreign))
	for _, p := range foreign {
		pids = append(pids, strconv.Itoa(p.PID))
	}
	return vmerrors.New(vmerrors.CodeConflict, "xray.start",
		"orphan_xray: an Xray process this manager does not own is running without the launcher's lock (pid "+
			strings.Join(pids, ",")+"); it is neither adopted nor terminated")
}

// writeConfig publishes the runtime configuration that the child reads. The
// file is a temporary runtime artefact with a unique name per run, not the
// persistent last-good file, and it is written with mode 0600.
func (m *ProcessManager) writeConfig(body []byte) (string, error) {
	tmp, err := os.CreateTemp(m.runtimeDir, runtimeConfigPattern)
	if err != nil {
		return "", vmerrors.Wrap(vmerrors.CodeStorage, "xray.config", err)
	}
	name := tmp.Name()
	fail := func(cause error) (string, error) {
		_ = tmp.Close()
		_ = os.Remove(name)
		return "", vmerrors.Wrap(vmerrors.CodeStorage, "xray.config", cause)
	}
	if _, err := tmp.Write(body); err != nil {
		return fail(err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return "", vmerrors.Wrap(vmerrors.CodeStorage, "xray.config", err)
	}
	return name, nil
}

// removeRuntimeConfig removes the temporary configuration of one launch attempt.
// A failure is logged and returned, never hidden; an already absent file is a
// successful cleanup.
func (m *ProcessManager) removeRuntimeConfig(cfgPath string) error {
	if err := os.Remove(cfgPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		m.logWarn("xray runtime configuration was not removed",
			"path", cfgPath, "error", err)
		return err
	}
	return nil
}

// refuseStart reports a launch that did not create a child. The primary error
// stays the reason for the refusal; a failed configuration removal is added as
// diagnostic context instead of replacing it.
func (m *ProcessManager) refuseStart(primary error, cfgPath string) error {
	cleanupErr := m.removeRuntimeConfig(cfgPath)
	if cleanupErr == nil {
		return primary
	}
	code := vmerrors.CodeOf(primary)
	if code == "" {
		code = vmerrors.CodeInternal
	}
	op := "xray.start"
	if ve, ok := primary.(*vmerrors.Error); ok && ve.Op != "" {
		op = ve.Op
	}
	return vmerrors.Wrap(code, op,
		fmt.Errorf("%w; the temporary configuration %s could not be removed: %v",
			primary, cfgPath, cleanupErr))
}

// writePIDFile records the child PID for diagnostics only. A failure is logged
// and never changes the ownership decision.
func (m *ProcessManager) writePIDFile(pid int) {
	if m.pidPath == "" {
		return
	}
	body := strconv.Itoa(pid) + "\n"
	if err := os.WriteFile(m.pidPath, []byte(body), 0o600); err != nil {
		m.logWarn("xray pid file not written (diagnostics only)", "path", m.pidPath, "error", err)
	}
}

// removePIDFile removes the diagnostics file only when it still describes this
// run; deleting it never releases the lock, and its absence never permits a
// second process.
func (m *ProcessManager) removePIDFile(pid int) {
	if m.pidPath == "" || pid <= 0 {
		return
	}
	raw, err := os.ReadFile(m.pidPath)
	if err != nil {
		return
	}
	if strings.TrimSpace(string(raw)) != strconv.Itoa(pid) {
		return
	}
	_ = os.Remove(m.pidPath)
}

// exitCode converts the wait result into a process exit code. A signal death is
// reported as 128+signal, the shell convention.
func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok {
			if ws.Signaled() {
				return 128 + int(ws.Signal())
			}
			return ws.ExitStatus()
		}
		return ee.ExitCode()
	}
	return -1
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (m *ProcessManager) logInfo(msg string, kv ...any) {
	if m.log != nil {
		m.log.Info(msg, kv...)
	}
}

func (m *ProcessManager) logWarn(msg string, kv ...any) {
	if m.log != nil {
		m.log.Warn(msg, kv...)
	}
}

func (m *ProcessManager) logError(msg string, kv ...any) {
	if m.log != nil {
		m.log.Error(msg, kv...)
	}
}

// Component exposes the manager to the daemon core. The daemon registers it so
// that startup launches the engine from the approved persistent configuration
// and shutdown stops the Xray child it owns (document 52 sections 7, 8.2 and
// 10.2), and so that a lock held by another process is discovered at startup
// (Q-8, document 71 section 4.7).
type Component struct {
	m      *ProcessManager
	intent func() (bool, error)
}

// NewComponent wraps a manager as a core component.
func NewComponent(m *ProcessManager) *Component { return &Component{m: m} }

// NewComponentWithIntent wraps a manager and supplies the persistent engine
// intent. The intent is checked after the ownership safety probes and before
// any configuration is read or started, so a saved configuration alone can
// never start Xray while the user has disabled the manager. An intent that
// cannot be verified is an error, never treated as enabled or disabled.
func NewComponentWithIntent(m *ProcessManager, intent func() (bool, error)) *Component {
	return &Component{m: m, intent: intent}
}

// Name implements core.Component.
func (c *Component) Name() string { return "xray" }

// Start launches the engine from the approved persistent configuration, or
// leaves it stopped when no configuration exists.
//
// The ownership probe comes first: a held lock, or a live Xray process that does
// not hold the lock and that this manager does not own, is reported as a
// diagnostic degraded state by the core; neither is adopted or killed. The probe
// releases the lock because the lock belongs to a running Xray, not to an idle
// daemon.
//
// An absent configuration is not an error: an installation without a generated
// configuration has nothing to run, so the daemon stays ready and the engine
// stays stopped. A present but unreadable or empty configuration is a start
// failure, reported to the core (DEGRADED) rather than hidden. Generation and
// `xray run -test` validation belong to the configuration phase (document 52
// section 10.2) and are not performed here.
func (c *Component) Start(ctx context.Context) error {
	if err := c.m.checkPaths(); err != nil {
		return err
	}
	lock, err := acquireLock(c.m.lockPath)
	if err != nil {
		return err
	}
	if err := c.m.checkForeignProcess(); err != nil {
		_ = lock.Close()
		return err
	}
	if err := lock.Close(); err != nil {
		return err
	}

	if c.intent != nil {
		enabled, err := c.intent()
		if err != nil {
			c.m.logError("engine intent cannot be verified: xray is not started", "error", err)
			return vmerrors.New(vmerrors.CodeStorage, "xray.intent",
				"engine intent cannot be verified; xray is not started")
		}
		if !enabled {
			c.m.logInfo("intent=disabled: xray is not started")
			return nil
		}
	}

	body, err := os.ReadFile(c.m.configPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			c.m.logInfo("engine configuration is absent: xray is not started",
				"path", c.m.configPath)
			return nil
		}
		return vmerrors.Wrap(vmerrors.CodeInternal, "xray.start", err)
	}
	if _, err := c.m.Start(ctx, body); err != nil {
		return err
	}
	return nil
}

// Stop stops the owned child within the manager's bounded timeout.
func (c *Component) Stop(ctx context.Context) error { return c.m.Stop(ctx) }
