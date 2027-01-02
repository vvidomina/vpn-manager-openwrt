// Command vpnmand is the VPN Manager daemon. It runs in the foreground; procd
// owns the process lifecycle.
//
// Since stage R3 the daemon uses the canonical storage layout: persistent
// settings in /etc/vpnmanager/settings.json, runtime state in
// /tmp/vpnmanager. Xray, policy and network changes remain out of scope.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/api"
	"github.com/vvidomina/vpn-manager-openwrt/internal/audit"
	"github.com/vvidomina/vpn-manager-openwrt/internal/bootstrap"
	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/core"
	"github.com/vvidomina/vpn-manager-openwrt/internal/devices"
	"github.com/vvidomina/vpn-manager-openwrt/internal/engine"
	"github.com/vvidomina/vpn-manager-openwrt/internal/geodata"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logs"
	"github.com/vvidomina/vpn-manager-openwrt/internal/policy"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/subscriptions"
	"github.com/vvidomina/vpn-manager-openwrt/internal/txn"
	"github.com/vvidomina/vpn-manager-openwrt/internal/ubus"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

// Version is the daemon version.
const Version = "0.2.0-r3"

// defaultUbusReadyTimeout bounds the wait for complete ubus registration
// before startup refuses to activate any component.
const defaultUbusReadyTimeout = 5 * time.Second

// ubusShutdownTimeout bounds the wait for the ubus transport to release its
// connection and goroutine during startup refusal and shutdown.
const ubusShutdownTimeout = 5 * time.Second

// startupOptions carries the narrow startup seams used by tests. Zero values
// select the production implementation and the approved registration deadline.
type startupOptions struct {
	readyTimeout  time.Duration
	newUbusServer func(ubus.Config) (*ubus.Server, error)
	startCore     func(*core.Core, context.Context) error
	vpnComponent  func(*xray.ProcessManager, func() (bool, error), *policy.Coordinator) core.Component
}

// Approved package paths (document 52 section 9.3).
const (
	defaultConfigPath   = "/etc/vpnmanager/settings.json"
	defaultRuntimeDir   = "/tmp/vpnmanager"
	defaultDefaultsPath = "/usr/share/vpnmanager/defaults/settings.json"
	defaultLockDir      = "/var/run/vpn-manager"
	defaultLogDir       = "/var/log/vpnmanager"
)

// environment carries the package paths. The daemon uses the approved defaults
// unless -crontab-path, -lock-dir or -log-dir overrides them; tests substitute
// temporary directories.
type environment struct {
	defaultsPath string
	lockDir      string
	logDir       string
	crontabPath  string
}

func packageEnvironment() environment {
	return environment{
		defaultsPath: defaultDefaultsPath,
		lockDir:      defaultLockDir,
		logDir:       defaultLogDir,
		crontabPath:  subscriptions.DefaultCrontabPath,
	}
}

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

// run starts the daemon with real signal handling.
func run(args []string, stderr io.Writer) int {
	return runWith(args, stderr, nil, packageEnvironment())
}

// runWith starts the daemon. A non-nil done channel is used by tests: closing
// it ends the wait instead of SIGINT/SIGTERM. The daemon stays in the
// foreground.
func runWith(args []string, stderr io.Writer, done <-chan struct{}, env environment) int {
	return runWithOptions(args, stderr, done, env, startupOptions{})
}

// runWithOptions is runWith with explicit startup seams for failure-path tests.
func runWithOptions(args []string, stderr io.Writer, done <-chan struct{}, env environment, startup startupOptions) int {
	if startup.readyTimeout <= 0 {
		startup.readyTimeout = defaultUbusReadyTimeout
	}
	if startup.newUbusServer == nil {
		startup.newUbusServer = ubus.NewServer
	}
	if startup.startCore == nil {
		startup.startCore = func(c *core.Core, ctx context.Context) error { return c.Start(ctx) }
	}
	if startup.vpnComponent == nil {
		startup.vpnComponent = func(m *xray.ProcessManager, intent func() (bool, error), coord *policy.Coordinator) core.Component {
			return newVPNComponent(m, intent, coord)
		}
	}

	fs := flag.NewFlagSet("vpnmand", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", defaultConfigPath, "path to the settings file")
	runtimeDir := fs.String("runtime-dir", defaultRuntimeDir, "runtime directory")
	crontabPath := fs.String("crontab-path", env.crontabPath, "crontab file updated for subscription auto-update")
	lockDir := fs.String("lock-dir", env.lockDir, "directory for the lock and PID files")
	logDir := fs.String("log-dir", env.logDir, "directory for the logs")
	logLevel := fs.String("log-level", "info", "log level: debug|info|warn|error")
	ubusSocket := fs.String("ubus-socket", ubus.DefaultSocketPath, "ubusd socket path; an empty value disables the management API and refuses startup when intent is enabled")
	xrayBinary := fs.String("xray-binary", xray.DefaultBinaryPath, "path to the Xray binary owned by the daemon")
	autoupdate := fs.Bool("autoupdate", false, "run one scheduled subscription update and exit")
	showVersion := fs.Bool("version", false, "print the version and exit")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Fprintf(stderr, "vpnmand %s\n", Version)
		return 0
	}

	// The three path overrides keep an isolated deployment inside one root.
	// A refused value is a startup error: the daemon never falls back to a
	// package path.
	resolved, rErr := resolveEnvironment(env, *crontabPath, *lockDir, *logDir)
	if rErr != nil {
		fmt.Fprintf(stderr, "vpnmand: %v\n", rErr)
		return 2
	}
	env = resolved
	paths := pathsFor(env)

	level, err := logging.ParseLevel(*logLevel)
	if err != nil {
		fmt.Fprintf(stderr, "vpnmand: %v\n", err)
		return 2
	}
	log := logging.New(stderr, level).With("daemon", "vpnmand", "version", Version)
	// Persist application logs to the approved path while keeping stderr for
	// OpenWrt system logging. A logging failure never stops the daemon or
	// suppresses system logging.
	logFile, logErr := logging.AttachFile(log, paths.appLog)
	if logErr != nil {
		log.Warn("application log file is not available; using system logging only",
			"path", paths.appLog, "error", logErr)
	}
	if logFile != nil {
		defer func() { _ = logFile.Close() }()
	}

	// Persistent storage: the directory of the settings file is the storage
	// root. Storage creates the layout and publishes settings.json from the
	// packaged defaults or migrates the legacy config.json exactly once.
	cfgDir := filepath.Dir(*cfgPath)
	cfg := config.Default()
	cfgState := state.ConfigSaved
	cfgErrText := ""
	persistent, err := bootstrap.InitPersistent(bootstrap.Options{
		Root:         cfgDir,
		DefaultsPath: env.defaultsPath,
	})
	if err != nil {
		// The daemon stays reachable for diagnostics but never claims
		// readiness and never enables VPN.
		cfgState = state.ConfigInvalid
		cfgErrText = err.Error()
		log.Error("persistent storage is not ready: diagnostic mode",
			"root", cfgDir, "error", err)
	} else {
		cfg = persistent.Settings
		if persistent.CreatedSettings {
			log.Info("settings file published", "path", *cfgPath, "migrated", persistent.Migrated)
		}
		if persistent.Migrated {
			log.Info("legacy configuration migrated",
				"from", filepath.Join(cfgDir, bootstrap.LegacyConfigFile),
				"backup", filepath.Join(cfgDir, bootstrap.BackupDir, bootstrap.MigrationBackupFile))
		}
	}

	// Device Manager owns devices.json logically; Storage is the only writer.
	// The Wi-Fi source uses the same ubus connection created later for the API.
	var ubusSrv *ubus.Server
	var deviceMgr *devices.Manager
	if persistent != nil {
		var auditWriter *audit.Writer
		auditWriter, aErr := audit.NewWriter(persistent.Store)
		if aErr != nil {
			log.Error("settings audit writer not created", "error", aErr)
		}
		dmg, dErr := devices.New(devices.Options{
			Store:  persistent.Store,
			Logger: log,
			Sources: devices.NewDefaultSources(func() devices.WiFiCaller {
				if ubusSrv == nil {
					return nil
				}
				return ubusWiFiCaller{provider: ubusSrv}
			}),
			Audit: func(ctx context.Context, entry devices.AuditEntry) error {
				if auditWriter == nil {
					return fmt.Errorf("settings audit is not available")
				}
				return auditWriter.Append(audit.Entry{
					Actor:  entry.Actor,
					Source: entry.Source,
					Object: entry.Object,
					Field:  entry.Field,
					Old:    entry.Old,
					New:    entry.New,
				})
			},
		})
		if dErr != nil {
			log.Error("device manager not created", "error", dErr)
		} else {
			deviceMgr = dmg
		}
	}

	// One candidate owner per persistent root serializes candidate edits from
	// the subscription manager, engine and API-facing mutations.
	var candidateStore *config.CandidateStore
	if persistent != nil {
		candidateStore = config.NewCandidateStore(persistent.Store, persistent.Store.Root())
	}

	// Profiles own profiles.json and assignments.json. The manager is created
	// before the subscription manager so that a replaced server set can
	// reconcile stale assignments immediately.
	var profileMgr *profiles.Manager
	if persistent != nil {
		mgr, pErr := profiles.New(profiles.Options{Store: persistent.Store, Logger: log})
		if pErr != nil {
			log.Error("profile manager not created", "error", pErr)
		} else {
			profileMgr = mgr
		}
	}

	// Shared GeoData library: one library for every routing profile. The
	// registry stays at /etc/vpnmanager/geodata.json; owned assets are published
	// directly into the shared Xray resource directory /usr/share/xray. No
	// initial .dat is embedded or materialized; Xray's native updater owns
	// scheduled refreshes of existing registered URL sources.
	var geoLib *geodata.Library
	if persistent != nil {
		gl, gErr := geodata.New(geodata.Options{
			Store: persistent.Store, Root: persistent.Store.Root(),
			AssetsDir: geodata.DefaultAssetsDir, Logger: log,
		})
		if gErr != nil {
			log.Error("GeoData library not created", "error", gErr)
		} else {
			geoLib = gl
		}
	}

	// Subscription import and the server registry use the persistent store as
	// the only writer. Without persistent storage the diagnostic stub keeps
	// every feature method unsupported.
	var subComponent core.Component = subscriptions.NewStub()
	var subFeatures api.Features
	var subMgr *subscriptions.Manager
	if persistent != nil {
		subOpts := subscriptions.Options{
			Store:       persistent.Store,
			Candidate:   candidateStore,
			Logger:      log,
			CrontabPath: env.crontabPath,
			ConfigPath:  *cfgPath,
			LockDir:     env.lockDir,
			LogDir:      env.logDir,
			LockPath:    paths.subscriptionLock,
		}
		if profileMgr != nil {
			subOpts.OnServerSetReplaced = func(ctx context.Context, serverIDs []string) error {
				_, rErr := profileMgr.ReconcileServers(ctx, serverIDs)
				return rErr
			}
		}
		mgr, mErr := subscriptions.New(subOpts)
		if mErr != nil {
			log.Error("subscription manager not created", "error", mErr)
		} else {
			subMgr = mgr
			subComponent = mgr
			subFeatures = mgr
		}
	}

	// The scheduled entry point runs the same download code once and exits. It
	// is started by the standard crond line, not by a project scheduler.
	if *autoupdate {
		if subMgr == nil {
			fmt.Fprintln(stderr, "vpnmand: subscription storage is not available")
			return 1
		}
		autoCtx, cancelAuto := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancelAuto()
		if err := subMgr.AutoupdateAll(autoCtx); err != nil {
			log.Error("scheduled subscription update failed", "error", err)
			return 1
		}
		log.Info("scheduled subscription update finished")
		return 0
	}

	// Runtime storage is separate and disposable. An unavailable runtime
	// directory is never replaced by /var/lib or by the persistent root.
	runtimeStore, runtimeErr := bootstrap.InitRuntime(*runtimeDir, env.lockDir, env.logDir)
	if runtimeErr != nil {
		log.Error("runtime storage is not available", "dir", *runtimeDir, "error", runtimeErr)
	}

	opts := []core.Option{core.WithConfigState(cfgState, cfgErrText)}
	if runtimeErr != nil {
		opts = append(opts, core.WithRuntimeError(runtimeErr.Error()))
	}

	st := state.NewStore()
	c := core.New(cfg, log, st, opts...)

	// The daemon owns the single Xray child process; procd owns only vpnmand.
	// The lock and the PID file live in the resolved lock directory, and nothing
	// starts Xray except the manager's launcher.
	procOpts := processOptions(env, cfgDir, *runtimeDir, *xrayBinary)
	if geoLib != nil {
		procOpts.AssetsDir = geoLib.AssetsDir()
	}
	procOpts.Output = os.Stderr
	procOpts.Log = log
	xrayMgr := xray.NewProcessManager(procOpts)

	// The Phase 4 engine compiles, validates and publishes the configuration
	// and owns no process of its own: it drives the existing ProcessManager.
	var eng *engine.Engine
	if persistent != nil && profileMgr != nil && subMgr != nil {
		e, eErr := engine.New(engine.Options{
			Store:         persistent.Store,
			Candidates:    candidateStore,
			Profiles:      profileMgr,
			Servers:       subMgr,
			GeoData:       geoLib,
			Process:       xrayMgr,
			Observatory:   xray.NewObservatory(xray.DefaultAPIListen),
			Log:           log,
			APIListen:     xray.DefaultAPIListen,
			ProbeURL:      xray.DefaultProbeURL,
			ProbeInterval: xray.DefaultProbeInterval,
			AccessLog:     paths.accessLog,
			ErrorLog:      paths.errorLog,
		})
		if eErr != nil {
			log.Error("engine not created", "error", eErr)
		} else {
			eng = e
		}
	}

	// Persistent intent is authoritative for starting Xray at daemon startup.
	// The intent reader also refuses to report enabled when the Profile
	// Manager or persistent storage is not initialized, so Xray can never be
	// started without the preflight state required by the lifecycle model.
	xrayIntent := func() (bool, error) {
		if persistent == nil || profileMgr == nil {
			return false, fmt.Errorf("profile manager is not initialized")
		}
		loaded, found, err := config.Load(persistent.Store, config.SettingsFileName)
		if err != nil {
			return false, err
		}
		if !found {
			return false, fmt.Errorf("settings.json is missing")
		}
		return loaded.Intent == config.IntentEnabled, nil
	}
	// Policy Manager integration: the real IPv4 backend validates fresh Xray
	// listener readiness before Apply. vpnmand registers one composite vpn
	// component. That component applies and verifies the protective fallback
	// before Xray starts, starts Xray only afterwards, and replaces the
	// fallback with Capture only after fresh TPROXY readiness. Shutdown removes
	// policy before stopping Xray. vpnmand owns neither the Xray process nor
	// kernel policy state.
	listener := xrayTProxyListener{mgr: xrayMgr}
	policyBackend := policy.NewPlatformBackend(listener)
	coordOpts := policy.CoordinatorOptions{
		Backend:    policyBackend,
		Listener:   listener,
		TProxyPort: xray.TProxyListenPort,
		ProcessRunning: func(ctx context.Context) (bool, error) {
			st, err := xrayMgr.Status(ctx)
			if err != nil {
				return false, err
			}
			return st.Running, nil
		},
	}
	if deviceMgr != nil {
		dm := deviceMgr
		coordOpts.AlwaysDirect = func(ctx context.Context) ([]string, error) {
			assignments, err := dm.Resolve(ctx)
			if err != nil {
				return nil, err
			}
			macs := make([]string, 0)
			for _, a := range assignments {
				if a.Mode == devices.ModeAlwaysDirect {
					macs = append(macs, a.MAC)
				}
			}
			return macs, nil
		}
	} else {
		coordOpts.AlwaysDirect = func(context.Context) ([]string, error) {
			return nil, fmt.Errorf("device manager is not initialized")
		}
	}
	coordOpts.UDPAllowlist = func(context.Context) ([]policy.PortRange, error) {
		if persistent == nil {
			return nil, fmt.Errorf("persistent storage is not initialized")
		}
		loaded, found, err := config.Load(persistent.Store, config.SettingsFileName)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, fmt.Errorf("settings.json is missing")
		}
		ranges := make([]policy.PortRange, 0, len(loaded.UDP.Allowlist))
		for _, r := range loaded.UDP.Allowlist {
			ranges = append(ranges, policy.PortRange{From: r.From, To: r.To})
		}
		return ranges, nil
	}
	coordOpts.ProcessPID = func(ctx context.Context) (int, error) {
		st, err := xrayMgr.Status(ctx)
		if err != nil {
			return 0, err
		}
		return st.PID, nil
	}
	coordOpts.DirectOnFailure = func(context.Context) (bool, error) {
		if persistent == nil {
			return false, fmt.Errorf("persistent storage is not initialized")
		}
		loaded, found, err := config.Load(persistent.Store, config.SettingsFileName)
		if err != nil {
			return false, err
		}
		if !found {
			return false, fmt.Errorf("settings.json is missing")
		}
		return loaded.DirectOnFail, nil
	}
	coordOpts.IntentEnabled = func(context.Context) (bool, error) { return xrayIntent() }
	policyCoord := policy.NewCoordinator(coordOpts)
	// D-16/D-22/D-26: an unexpected Xray exit preserves vpnmand, revokes
	// readiness in the ProcessManager and never restarts Xray. Policy Manager
	// applies or verifies the effective engine-down policy without any
	// implicit bypass; manual stop has its own lifecycle and no exit callback.
	xrayMgr.OnExit = func(info xray.ExitInfo) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		handleUnexpectedXrayExit(ctx, policyCoord, info, c.Degrade, log)
		log.Error("xray is down: explicit administrative recovery required",
			"pid", info.PID, "exit_code", info.Code, "state", string(c.Status().State))
	}

	// Production D-06 Transaction Manager. It coordinates P0–P8 using the
	// existing Engine, Xray Manager and Policy Manager owners; no A second
	// operation lock or competing owner is introduced.
	var txnMgr *txn.Manager
	if persistent != nil && candidateStore != nil && eng != nil {
		mgr, tErr := txn.NewManager(txn.Options{
			Store:            persistent.Store,
			Candidates:       candidateStore,
			Engine:           txnEngineAdapter{eng: eng, xray: xrayMgr},
			Xray:             xrayMgr,
			Policy:           policyCoord,
			Log:              log,
			OnDegraded:       func(reason string) { _ = c.Degrade(reason) },
			OnRecoveryFailed: func(reason string) { _ = c.RecoveryFail(reason) },
		})
		if tErr != nil {
			log.Error("transaction manager not created", "error", tErr)
		} else {
			txnMgr = mgr
		}
	}

	components := make([]core.Component, 0, 6)
	if deviceMgr != nil {
		components = append(components, deviceMgr)
	}
	components = append(components, subComponent)
	if profileMgr != nil {
		components = append(components, profileMgr)
	}
	if geoLib != nil {
		components = append(components, geoLib)
	}
	if txnMgr != nil {
		components = append(components, txnMgr)
	}
	components = append(components, startup.vpnComponent(xrayMgr, xrayIntent, policyCoord))
	for _, comp := range components {
		if err := c.Register(comp); err != nil {
			log.Error("component not registered", "error", err)
			return 1
		}
	}

	ctx, stop := daemonContext(done)
	defer stop()

	// Build the API and register the ubus transport before any component can
	// start Xray or apply interception. A failed or unavailable API must leave
	// the router non-intercepting, and an administrator must have a normal
	// management path before persisted intent can activate policy.
	svc := api.New(c)
	svc.SetFeatures(subFeatures)
	svc.SetFlowOffload(policyBackend)
	svc.SetPolicy(policyCoord)
	if txnMgr != nil {
		svc.SetTransactions(txnMgr)
	}
	// Policy-dependent API mutations use the Policy Coordinator's single
	// serialization boundary so device mode/delete, UDP allowlist saves,
	// Enable/Disable and transaction staging/rollback cannot interleave.
	if deviceMgr != nil {
		svc.SetDevices(&policyDeviceFeatures{
			DeviceFeatures: deviceMgr,
			resolver:       deviceMgr,
			setter:         deviceMgr,
			coord:          policyCoord,
			mutation:       policyCoord,
		})
	}
	if profileMgr != nil {
		svc.SetProfiles(api.NewProfileFeatures(profileMgr))
	}
	if geoLib != nil {
		svc.SetGeoData(geoLib)
	}
	if logSvc, lErr := logs.New(logs.Options{LogDir: env.logDir}); lErr != nil {
		log.Error("logs API not created", "error", lErr)
	} else {
		svc.SetLogs(logSvc)
	}
	if eng != nil {
		svc.SetRuntime(&policyRuntime{Runtime: eng, coord: policyCoord, mutation: policyCoord})
		svc.SetProfilePreviewer(eng)
	}
	// A long operation runs on the daemon context, not on the request context
	// of the ubus call that started it.
	svc.SetBaseContext(ctx)
	if health, hErr := svc.Health(ctx); hErr == nil {
		log.Debug("internal health ping", "ok", health.OK, "state", health.State, "ready", health.Ready)
	}

	// The ubus transport registers the 13 registry objects. Authorization is
	// performed through rpcd session.access; business handlers are out of
	// scope for R3. No component capable of starting Xray or applying
	// interception may start before complete registration, and an explicitly
	// disabled transport is not a successful registration.
	ubusCtx, stopUbus := context.WithCancel(ctx)
	defer stopUbus()
	ubusDone := make(chan struct{})
	waitTransportStop := func() {
		select {
		case <-ubusDone:
		case <-time.After(ubusShutdownTimeout):
			log.Warn("ubus transport did not stop within 5 s")
		}
	}
	intentEnabled := cfgState != state.ConfigInvalid && cfg.Intent == config.IntentEnabled
	if *ubusSocket != "" {
		srv, sErr := startup.newUbusServer(ubus.Config{SocketPath: *ubusSocket, Logger: log})
		if sErr != nil {
			log.Error("ubus server not created; components are not started", "error", sErr)
			return 1
		}
		ubusSrv = srv
		auth := ubus.NewSessionAuthorizer(srv)
		srv.SetAuthorizer(auth)
		svc.SetDeviceAuditActor(func(ctx context.Context, sid string) string {
			return auth.Actor(ctx, sid)
		})
		svc.SetDeviceAccessChecker(func(ctx context.Context, sid, method string) bool {
			return auth.Authorize(ctx, sid, "vpnmanager.devices", method).Kind == ubus.DecisionAllow
		})
		// The application handler stays unset until complete registration:
		// objects added before a failure or timeout answer UNSUPPORTED and
		// cannot run any API side effect before the startup gate passes.
		go func() {
			defer close(ubusDone)
			if runErr := srv.Run(ubusCtx); runErr != nil {
				log.Error("ubus transport stopped with an error", "error", runErr)
			}
		}()
		readyTimer := time.NewTimer(startup.readyTimeout)
		select {
		case <-srv.Ready():
			readyTimer.Stop()
			if err := ctx.Err(); err != nil {
				stopUbus()
				waitTransportStop()
				log.Error("ubus registration cancelled; components are not started")
				return 1
			}
			srv.SetHandler(svc)
			log.Info("ubus transport ready", "socket", *ubusSocket)
		case <-ctx.Done():
			readyTimer.Stop()
			stopUbus()
			waitTransportStop()
			log.Error("ubus registration cancelled; components are not started")
			return 1
		case <-readyTimer.C:
			stopUbus()
			waitTransportStop()
			log.Error("ubus registration did not become ready; components are not started",
				"socket", *ubusSocket)
			return 1
		}
	} else if intentEnabled {
		log.Error("ubus transport is disabled by -ubus-socket but intent is enabled; components are not started")
		return 1
	} else {
		log.Info("ubus transport disabled by -ubus-socket")
		close(ubusDone)
	}

	// Core runs final runtime reconciliation as its startup finalizer before
	// publishing readiness. A finalization failure preserves component
	// ownership and the diagnostic management plane; no second reconciliation
	// is attempted here because explicit administrator recover owns retries.
	if err := startup.startCore(c, ctx); err != nil {
		// Diagnostic mode: the process keeps running, DEGRADED is already
		// published and the API stays available.
		log.Error("core is not ready: diagnostic mode",
			"error", err, "state", string(c.Status().State))
	}

	// The runtime snapshot is a computed view, never a source of truth and
	// never evidence of an active VPN.
	if runtimeStore != nil {
		if err := writeRuntimeSnapshot(runtimeStore, c.Status()); err != nil {
			log.Error("runtime snapshot not written", "dir", *runtimeDir, "error", err)
		}
	}

	log.Info("daemon started in foreground",
		"config", *cfgPath, "runtime_dir", *runtimeDir,
		"lock_dir", env.lockDir, "log_dir", env.logDir, "crontab_path", env.crontabPath,
		"state", string(c.Status().State), "ready", c.Ready())

	waitForSignals(ctx, log, hupChannel(done))
	log.Info("termination signal received")

	// Drain the management transport before stopping Core so active handlers
	// (including administrative recovery) complete or cancel before component
	// cleanup begins.
	stopUbus()
	waitTransportStop()

	stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.Stop(stopCtx); err != nil {
		log.Error("shutdown failed", "error", err)
		return 1
	}
	log.Info("daemon stopped")
	return 0
}

// ubusWiFiCaller adapts the daemon's existing ubus connection to the
// read-only device discovery interface without giving Device Manager any
// method registration or authorization power.
type ubusWiFiCaller struct{ provider ubus.CallerProvider }

func (u ubusWiFiCaller) Call(ctx context.Context, object, method string, args map[string]any) (map[string]any, error) {
	if u.provider == nil {
		return nil, fmt.Errorf("ubus is not available")
	}
	caller := u.provider.Caller()
	if caller == nil {
		return nil, fmt.Errorf("ubus is not available")
	}
	return ubus.CallFunction(ctx, caller, object, method, args)
}

// derivedPaths are the file paths the Manager and the engine build from the
// resolved lock and log directories. They are computed in one place, so an
// override cannot leave a consumer on a package path.
type derivedPaths struct {
	subscriptionLock string
	xrayLock         string
	xrayPID          string
	appLog           string
	accessLog        string
	errorLog         string
}

func pathsFor(env environment) derivedPaths {
	return derivedPaths{
		subscriptionLock: filepath.Join(env.lockDir, "subscriptions.lock"),
		xrayLock:         filepath.Join(env.lockDir, xray.LockFileName),
		xrayPID:          filepath.Join(env.lockDir, xray.PIDFileName),
		appLog:           filepath.Join(env.logDir, "vpnmanager.log"),
		accessLog:        filepath.Join(env.logDir, "xray", "access.log"),
		errorLog:         filepath.Join(env.logDir, "xray", "error.log"),
	}
}

// processOptions returns the ProcessManager options for the resolved paths.
// Output and Log are set by the caller, so the helper performs no I/O.
//
// ConfigPath is the same file the engine publishes: the generated
// configuration under the storage root of the settings file. A fixed package
// path would make a daemon started with -config read a different file than the
// one it publishes, so the path follows the selected settings root.
func processOptions(env environment, cfgRoot, runtimeDir, binary string) xray.ProcessOptions {
	paths := pathsFor(env)
	return xray.ProcessOptions{
		BinaryPath: binary,
		ConfigPath: filepath.Join(cfgRoot, engine.ConfigFile),
		RuntimeDir: runtimeDir,
		LockPath:   paths.xrayLock,
		PIDPath:    paths.xrayPID,
	}
}

// resolveEnvironment applies the three path overrides to the fixed package
// paths. An empty or relative value is refused, and so is a crontab path whose
// directory is missing or that is itself a directory. A refused value is never
// replaced by a package path.
func resolveEnvironment(env environment, crontabPath, lockDir, logDir string) (environment, error) {
	for _, p := range []struct {
		flag string
		raw  string
		dst  *string
	}{
		{"-lock-dir", lockDir, &env.lockDir},
		{"-log-dir", logDir, &env.logDir},
		{"-crontab-path", crontabPath, &env.crontabPath},
	} {
		value := strings.TrimSpace(p.raw)
		if value == "" {
			return environment{}, fmt.Errorf("%s: empty path", p.flag)
		}
		if !filepath.IsAbs(value) {
			return environment{}, fmt.Errorf("%s: %q is not an absolute path", p.flag, value)
		}
		*p.dst = filepath.Clean(value)
	}

	// The Subscription Manager rewrites the crontab file inside its directory,
	// so that directory must already exist. The lock and log directories are
	// created by the runtime bootstrap instead.
	dir := filepath.Dir(env.crontabPath)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return environment{}, fmt.Errorf("-crontab-path: directory %s is not available", dir)
	}
	if info, err := os.Stat(env.crontabPath); err == nil && info.IsDir() {
		return environment{}, fmt.Errorf("-crontab-path: %s is a directory", env.crontabPath)
	}
	return env, nil
}

// writeRuntimeSnapshot stores the computed snapshot in the runtime directory.
func writeRuntimeSnapshot(store *storage.Store, snap state.Snapshot) error {
	if store == nil {
		return fmt.Errorf("runtime storage is not initialized")
	}
	body, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteAtomic(bootstrap.RuntimeFile, append(body, '\n'), storage.FileMode)
}

// daemonContext returns the shutdown context: SIGINT/SIGTERM in normal mode or
// closing done in tests.
func daemonContext(done <-chan struct{}) (context.Context, context.CancelFunc) {
	if done == nil {
		return signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		select {
		case <-done:
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, cancel
}

// hupChannel subscribes to SIGHUP in normal mode. Tests never send signals to a
// real process, so no channel is created there.
func hupChannel(done <-chan struct{}) <-chan os.Signal {
	if done != nil {
		return nil
	}
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGHUP)
	return ch
}

// waitForSignals waits for shutdown. SIGHUP neither stops nor restarts the
// daemon: it is logged and ignored, and reload is performed by procd.
func waitForSignals(ctx context.Context, log logging.Logger, hup <-chan os.Signal) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-hup:
			log.Info("SIGHUP received: configuration is not reloaded in place",
				"action", "ignored", "hint", "use procd reload")
		}
	}
}
