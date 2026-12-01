package xray

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// ProcessConfig — параметры единственного управляемого процесса Xray.
type ProcessConfig struct {
	Binary      string
	ConfigPath  string
	LockPath    string
	LogDir      string
	StopTimeout time.Duration
}

// Locker — non-blocking flock. Реализация должна вернуть CodeBusy, если
// блокировка уже удерживается.
type Locker interface {
	TryLock(path string) (Lock, error)
}

// Lock — удерживаемая блокировка; Close освобождает её.
type Lock interface {
	SetPID(pid int) error
	Close() error
}

// ProcessManager управляет ровно одним дочерним Xray.
// PID в lock-файле — диагностика, не доказательство владения.
type ProcessManager struct {
	cfg    ProcessConfig
	locker Locker
	log    io.Writer
	newCmd func(context.Context, string, ...string) *exec.Cmd

	mu      sync.Mutex
	cmd     *exec.Cmd
	pid     int
	started time.Time
	done    chan struct{}
	exitErr error
	lock    Lock
	lastErr string
}

// NewProcessManager создаёт менеджер.
func NewProcessManager(cfg ProcessConfig, locker Locker, log io.Writer) (*ProcessManager, error) {
	if cfg.Binary == "" || cfg.ConfigPath == "" || cfg.LockPath == "" {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "xray.process", "binary, config и lock обязательны")
	}
	if cfg.StopTimeout <= 0 {
		cfg.StopTimeout = 10 * time.Second
	}
	if locker == nil {
		locker = FileLocker{}
	}
	if log == nil {
		log = io.Discard
	}
	return &ProcessManager{cfg: cfg, locker: locker, log: log, newCmd: exec.CommandContext}, nil
}

// Start запускает Xray. Второй экземпляр запрещён.
func (m *ProcessManager) Start(ctx context.Context) (Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cmd != nil {
		return Status{Running: true, PID: m.pid, StartedAt: m.started.UTC().Format(time.RFC3339)}, vmerrors.New(vmerrors.CodeConflict, "xray.start", "Xray уже запущен")
	}
	if info, err := os.Lstat(m.cfg.ConfigPath); err != nil {
		return Status{}, vmerrors.Wrap(vmerrors.CodeNotFound, "xray.config", err)
	} else if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return Status{}, vmerrors.New(vmerrors.CodeStorage, "xray.config", "конфигурация Xray не является обычным файлом")
	}
	if info, err := os.Lstat(m.cfg.Binary); err != nil {
		return Status{}, vmerrors.Wrap(vmerrors.CodeNotFound, "xray.binary", err)
	} else if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return Status{}, vmerrors.New(vmerrors.CodeStorage, "xray.binary", "Xray не является обычным файлом")
	}

	lock, err := m.locker.TryLock(m.cfg.LockPath)
	if err != nil {
		return Status{}, err
	}
	if err := os.MkdirAll(m.cfg.LogDir, 0o755); err != nil {
		_ = lock.Close()
		return Status{}, vmerrors.Wrap(vmerrors.CodeStorage, "xray.logdir", err)
	}
	logFile, err := os.OpenFile(filepath.Join(m.cfg.LogDir, "xray.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		_ = lock.Close()
		return Status{}, vmerrors.Wrap(vmerrors.CodeStorage, "xray.log", err)
	}

	newCmd := m.newCmd
	if newCmd == nil {
		newCmd = exec.CommandContext
	}
	cmd := newCmd(ctx, m.cfg.Binary, "run", "-config", m.cfg.ConfigPath)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	setProcessAttrs(cmd)
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		_ = lock.Close()
		return Status{}, vmerrors.Wrap(vmerrors.CodeInternal, "xray.start", err)
	}
	if err := lock.SetPID(cmd.Process.Pid); err != nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		_ = logFile.Close()
		_ = lock.Close()
		return Status{}, vmerrors.Wrap(vmerrors.CodeStorage, "xray.lock.pid", err)
	}

	m.cmd = cmd
	m.pid = cmd.Process.Pid
	m.started = time.Now()
	m.done = make(chan struct{})
	m.exitErr = nil
	m.lastErr = ""
	m.lock = lock
	go m.wait(cmd, logFile, lock)
	fmt.Fprintf(m.log, "xray: started pid=%d config=%s\n", m.pid, m.cfg.ConfigPath)
	return Status{Running: true, PID: m.pid, StartedAt: m.started.UTC().Format(time.RFC3339)}, nil
}

func (m *ProcessManager) wait(cmd *exec.Cmd, logFile *os.File, lock Lock) {
	err := cmd.Wait()
	_ = logFile.Close()
	_ = lock.Close()

	m.mu.Lock()
	if m.cmd == cmd {
		m.cmd = nil
		m.lock = nil
		m.exitErr = err
		if err != nil {
			m.lastErr = err.Error()
		}
		close(m.done)
	}
	m.mu.Unlock()
	fmt.Fprintf(m.log, "xray: exited pid=%d error=%v\n", cmd.Process.Pid, err)
}

// Stop завершает процесс: SIGTERM, ожидание, затем SIGKILL.
func (m *ProcessManager) Stop(ctx context.Context) error {
	m.mu.Lock()
	cmd := m.cmd
	done := m.done
	timeout := m.cfg.StopTimeout
	m.mu.Unlock()
	if cmd == nil {
		return nil
	}
	if cmd.Process == nil {
		return vmerrors.New(vmerrors.CodeInternal, "xray.stop", "процесс не создан")
	}
	if err := cmd.Process.Signal(terminateSignal()); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return vmerrors.Wrap(vmerrors.CodeInternal, "xray.stop.signal", err)
	}
	wait := time.NewTimer(timeout)
	defer wait.Stop()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return vmerrors.Wrap(vmerrors.CodeTimeout, "xray.stop", ctx.Err())
	case <-wait.C:
	}
	_ = cmd.Process.Kill()
	killWait := time.NewTimer(2 * time.Second)
	defer killWait.Stop()
	select {
	case <-done:
		return vmerrors.New(vmerrors.CodeTimeout, "xray.stop", "Xray не завершился по SIGTERM; отправлен SIGKILL")
	case <-killWait.C:
		return vmerrors.New(vmerrors.CodeTimeout, "xray.stop", "Xray не завершился после SIGKILL")
	}
}

// Status сообщает наблюдаемое состояние, а не предположение.
func (m *ProcessManager) Status(context.Context) (Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cmd != nil {
		return Status{Running: true, PID: m.pid, StartedAt: m.started.UTC().Format(time.RFC3339)}, nil
	}
	st := Status{Running: false, PID: m.pid}
	if m.lastErr != "" {
		st.Version = "" // версия не вычисляется
	}
	return st, nil
}

// Component — core.Component, запускающий Xray только при intent=enabled.
type Component struct {
	Manager *ProcessManager
	Enabled bool
	Log     io.Writer
}

func (c *Component) Name() string { return "xray" }

func (c *Component) Start(ctx context.Context) error {
	if !c.Enabled {
		if c.Log != nil {
			fmt.Fprintln(c.Log, "xray: intent=disabled, процесс не запускается")
		}
		return nil
	}
	_, err := c.Manager.Start(ctx)
	return err
}

func (c *Component) Stop(ctx context.Context) error {
	if c.Manager == nil {
		return nil
	}
	return c.Manager.Stop(ctx)
}

// PIDFromLock читает диагностический PID; ошибка не означает владение.
func PIDFromLock(path string) (int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	pid, err := strconv.Atoi(string(bytesTrimSpace(data)))
	if err != nil || pid <= 0 {
		return 0, fmt.Errorf("некорректный PID в %s", path)
	}
	return pid, nil
}

func bytesTrimSpace(b []byte) []byte {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\t' || b[0] == '\n' || b[0] == '\r') {
		b = b[1:]
	}
	for len(b) > 0 {
		c := b[len(b)-1]
		if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
			break
		}
		b = b[:len(b)-1]
	}
	return b
}
