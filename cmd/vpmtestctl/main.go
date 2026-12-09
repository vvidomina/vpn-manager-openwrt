// Command vpmtestctl — Test Build helper and E-05 lifecycle harness.
//
// Manifest commands validate and read the runtime manifest strictly; the
// manifest is never evaluated and is not permission to delete a path.
//
// Harness commands implement the contract of analysis/80 section 7 by calling
// the real xray.ProcessManager of this repository. They do not reimplement the
// launcher, the singleton lock, process inspection or cleanup, and they do not
// start Xray by any other path. There is one harness binary, not two.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/core"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
	"github.com/vvidomina/vpn-manager-openwrt/internal/testmanifest"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

// version is the harness identity recorded in the E-05 run log.
const version = "0.2.0-testbuild"

// Exit codes of the harness contract (analysis/80 section 7).
const (
	exitOK       = 0
	exitUsage    = 2
	exitStart    = 3
	exitStop     = 4
	exitIdentity = 5
)

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	if len(args) == 0 {
		usage()
		return exitUsage
	}
	switch args[0] {
	case "--version", "-version", "version":
		fmt.Printf("vpmtestctl %s\n", version)
		return exitOK
	case "serve":
		return harnessServe(args[1:])
	case "once":
		return harnessOnce(args[1:])
	case "cycle":
		return harnessCycle(args[1:])
	case "lockprobe":
		return harnessLockProbe(args[1:])
	}
	return manifestCmd(args)
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  vpmtestctl validate-manifest|get|files|dirs|set-status|set-file-state <manifest> [args]
  vpmtestctl once   --binary P --config P --runtime-dir D --lock P --pid P [--state P]
  vpmtestctl serve  <same options>
  vpmtestctl cycle  <same options> [--count N]
  vpmtestctl lockprobe --lock P [--hold DURATION]
  vpmtestctl --version`)
}

// ---------- manifest commands ----------

func manifestCmd(args []string) int {
	if len(args) < 2 {
		usage()
		return exitUsage
	}
	cmd, path := args[0], args[1]
	m, err := testmanifest.Load(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 6
	}
	switch cmd {
	case "validate-manifest":
		return exitOK
	case "get":
		if len(args) != 3 {
			return exitUsage
		}
		switch args[2] {
		case "build_id":
			fmt.Println(m.BuildID)
		case "build_sha256":
			fmt.Println(m.BuildSHA256)
		case "version":
			fmt.Println(m.Version)
		case "status":
			fmt.Println(m.Status)
		case "installed_at":
			fmt.Println(m.InstalledAt)
		default:
			fmt.Fprintln(os.Stderr, "unknown field")
			return exitUsage
		}
		return exitOK
	case "files":
		for _, f := range m.Files {
			fmt.Printf("%s|%s|%d|%d|%s|%s|%s\n", f.Path, f.Mode, f.UID, f.GID, f.SHA256, f.Source, f.State)
		}
		return exitOK
	case "dirs":
		for _, d := range m.CreatedDirs {
			fmt.Println(d)
		}
		return exitOK
	case "set-status":
		if len(args) != 3 {
			return exitUsage
		}
		m.Status = args[2]
		if err := testmanifest.Save(path, m); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 6
		}
		return exitOK
	case "set-file-state":
		if len(args) != 4 {
			return exitUsage
		}
		found := false
		for i := range m.Files {
			if m.Files[i].Path == args[2] {
				m.Files[i].State = args[3]
				found = true
			}
		}
		if !found {
			fmt.Fprintln(os.Stderr, "path not found")
			return 6
		}
		if err := testmanifest.Save(path, m); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 6
		}
		return exitOK
	default:
		fmt.Fprintln(os.Stderr, "unknown command")
		return exitUsage
	}
}

// ---------- harness options ----------

type procFlags struct {
	binary    string
	config    string
	runtimeD  string
	lock      string
	pid       string
	statePath string
	startup   time.Duration
	stop      time.Duration
}

func newProcFlags(name string) (*flag.FlagSet, *procFlags) {
	o := &procFlags{}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.StringVar(&o.binary, "binary", "", "Xray binary under test")
	fs.StringVar(&o.config, "config", "", "client configuration passed to the manager")
	fs.StringVar(&o.runtimeD, "runtime-dir", "", "runtime directory owned by the manager")
	fs.StringVar(&o.lock, "lock", "", "singleton lock path")
	fs.StringVar(&o.pid, "pid", "", "diagnostic PID file path")
	fs.StringVar(&o.statePath, "state", "", "path of the harness state file")
	fs.DurationVar(&o.startup, "startup-wait", xray.DefaultStartupWait, "startup window")
	fs.DurationVar(&o.stop, "stop-timeout", xray.DefaultStopTimeout, "graceful stop timeout")
	return fs, o
}

func (o *procFlags) validate() error {
	if o.binary == "" || o.config == "" || o.runtimeD == "" || o.lock == "" || o.pid == "" {
		return errors.New("--binary, --config, --runtime-dir, --lock and --pid are required")
	}
	return nil
}

// manager builds the repository's real process manager for this run.
func (o *procFlags) manager() *xray.ProcessManager {
	log := logging.New(os.Stderr, logging.LevelInfo)
	return xray.NewProcessManager(xray.ProcessOptions{
		BinaryPath: o.binary,
		// The component reads the same file the harness starts from, so the
		// serve path has one start path and not two.
		ConfigPath:  o.config,
		RuntimeDir:  o.runtimeD,
		LockPath:    o.lock,
		PIDPath:     o.pid,
		StopTimeout: o.stop,
		StartupWait: o.startup,
		Output:      os.Stderr,
		Log:         log,
	})
}

func readConfig(path string) ([]byte, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return nil, fmt.Errorf("empty configuration: %s", path)
	}
	return body, nil
}

// startExit maps a manager start error to a harness exit code.
func startExit(err error) int {
	if err == nil {
		return exitOK
	}
	// An inspection that cannot complete is an identity failure, not a conflict.
	if vmerrors.Is(err, vmerrors.CodeInternal) && strings.Contains(err.Error(), "verify") {
		return exitIdentity
	}
	return exitStart
}

// ---------- state file and events ----------

type harnessState struct {
	Running   bool   `json:"running"`
	PID       int    `json:"pid,omitempty"`
	StartedAt string `json:"started_at,omitempty"`
	State     string `json:"state,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

func writeState(path string, s harnessState) {
	if path == "" {
		return
	}
	data, err := json.Marshal(s)
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

type eventLog struct{ path string }

func (e eventLog) append(v map[string]any) {
	v["at"] = time.Now().UTC().Format(time.RFC3339)
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	if e.path == "" {
		fmt.Println(string(data))
		return
	}
	f, err := os.OpenFile(e.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(data, '\n'))
}

// ---------- once ----------

func harnessOnce(args []string) int {
	fs, o := newProcFlags("once")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if err := o.validate(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitUsage
	}
	body, err := readConfig(o.config)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitUsage
	}
	m := o.manager()
	ctx := context.Background()
	st, err := m.Start(ctx, body)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		writeState(o.statePath, harnessState{State: "START_FAILED", Reason: err.Error()})
		return startExit(err)
	}
	out, _ := json.Marshal(st)
	fmt.Println(string(out))
	writeState(o.statePath, harnessState{Running: true, PID: st.PID, StartedAt: st.StartedAt, State: "RUNNING"})
	if err := m.Stop(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		writeState(o.statePath, harnessState{State: "STOP_FAILED", Reason: err.Error()})
		return exitStop
	}
	writeState(o.statePath, harnessState{State: "STOPPED"})
	return exitOK
}

// ---------- serve ----------

func harnessServe(args []string) int {
	fs, o := newProcFlags("serve")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if err := o.validate(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitUsage
	}
	if _, err := readConfig(o.config); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitUsage
	}

	log := logging.New(os.Stderr, logging.LevelInfo)
	m := o.manager()
	c := core.New(config.Default(), log, state.NewStore())
	if err := c.Register(xray.NewComponent(m)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitStart
	}
	events := eventLog{path: o.statePath + ".events"}

	// D-16: the same wiring as cmd/vpnmand/main.go — an unexpected child exit
	// leaves the daemon alive and publishes DEGRADED/ENGINE_DOWN, with no restart.
	m.OnExit = func(info xray.ExitInfo) {
		reason := fmt.Sprintf("%s: xray exited unexpectedly (pid %d, exit code %d)",
			xray.EngineDownReason, info.PID, info.Code)
		if err := c.Degrade(reason); err != nil {
			log.Error("engine-down state not published", "error", err)
		}
		events.append(map[string]any{
			"event":      "child-exit",
			"pid":        info.PID,
			"code":       info.Code,
			"unexpected": info.Unexpected,
			"reason":     reason,
		})
		snap := c.Status()
		writeState(o.statePath, harnessState{State: string(snap.State), Reason: reason})
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	// The component is the start path, exactly as in cmd/vpnmand: it reads
	// --config and launches the child through the manager. A second direct
	// m.Start would only race the first one.
	if err := c.Start(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		writeState(o.statePath, harnessState{State: "START_FAILED", Reason: err.Error()})
		return exitStart
	}
	st, err := m.Status(ctx)
	if err != nil {
		_ = c.Stop(context.Background())
		fmt.Fprintln(os.Stderr, err)
		writeState(o.statePath, harnessState{State: "START_FAILED", Reason: err.Error()})
		return exitStart
	}
	if !st.Running {
		_ = c.Stop(context.Background())
		err := fmt.Errorf("the component did not start the engine from %s", o.config)
		fmt.Fprintln(os.Stderr, err)
		writeState(o.statePath, harnessState{State: "START_FAILED", Reason: err.Error()})
		return exitStart
	}
	events.append(map[string]any{"event": "start", "pid": st.PID})
	writeState(o.statePath, harnessState{
		Running: true, PID: st.PID, StartedAt: st.StartedAt,
		State: string(c.Status().State),
	})

	<-ctx.Done()
	stopErr := m.Stop(context.Background())
	_ = c.Stop(context.Background())
	if stopErr != nil {
		events.append(map[string]any{"event": "stop-failed", "error": stopErr.Error()})
		writeState(o.statePath, harnessState{State: "STOP_FAILED", Reason: stopErr.Error()})
		return exitStop
	}
	events.append(map[string]any{"event": "stopped"})
	writeState(o.statePath, harnessState{State: "STOPPED"})
	return exitOK
}

// ---------- cycle ----------

func harnessCycle(args []string) int {
	fs, o := newProcFlags("cycle")
	count := fs.Int("count", 1, "number of start/stop cycles")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if err := o.validate(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitUsage
	}
	if *count < 1 {
		fmt.Fprintln(os.Stderr, "--count must be at least 1")
		return exitUsage
	}
	body, err := readConfig(o.config)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitUsage
	}
	m := o.manager()
	ctx := context.Background()
	for i := 0; i < *count; i++ {
		st, err := m.Start(ctx, body)
		if err != nil {
			fmt.Fprintf(os.Stderr, "cycle %d: %v\n", i+1, err)
			return startExit(err)
		}
		fmt.Printf("cycle %d pid %d\n", i+1, st.PID)
		if err := m.Stop(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "cycle %d: %v\n", i+1, err)
			return exitStop
		}
	}
	fmt.Printf("residue %d\n", residue(o.runtimeD, o.pid))
	return exitOK
}

// residue counts files this harness must not leave behind: the manager's
// per-run runtime configurations and its diagnostic PID file.
func residue(runtimeDir, pidPath string) int {
	n := 0
	if m, err := filepath.Glob(filepath.Join(runtimeDir, ".xray-*.json")); err == nil {
		n += len(m)
	}
	if _, err := os.Stat(pidPath); err == nil {
		n++
	}
	return n
}

// ---------- lockprobe ----------

func harnessLockProbe(args []string) int {
	fs := flag.NewFlagSet("lockprobe", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	lock := fs.String("lock", "", "lock file to probe")
	hold := fs.Duration("hold", 0, "hold the lock this long instead of releasing it")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if *lock == "" {
		fmt.Fprintln(os.Stderr, "--lock is required")
		return exitUsage
	}
	release, err := acquireProbeLock(*lock)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer release()
	if *hold > 0 {
		time.Sleep(*hold)
	}
	return exitOK
}
