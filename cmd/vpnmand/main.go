// Command vpnmand — демон VPN Manager (этап 1: каркас).
// Работает в foreground, управление процессами оставлено procd.
// Сетевые функции, Xray и nftables не реализуются.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/api"
	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/core"
	"github.com/vvidomina/vpn-manager-openwrt/internal/devices"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/policy"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/subscriptions"
	"github.com/vvidomina/vpn-manager-openwrt/internal/txn"
	"github.com/vvidomina/vpn-manager-openwrt/internal/ubus"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

// Version — версия каркаса.
const Version = "0.2.0-lifecycle"

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

// run — обычный запуск демона с обработкой реальных сигналов.
func run(args []string, stderr io.Writer) int {
	return runWith(args, stderr, nil)
}

// runWith выполняет запуск. done != nil используется тестами: закрытие канала
// завершает ожидание вместо SIGINT/SIGTERM. Демон остаётся в foreground.
func runWith(args []string, stderr io.Writer, done <-chan struct{}) int {
	fs := flag.NewFlagSet("vpnmand", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", "/etc/vpnmanager/settings.json", "путь к файлу настроек")
	stateDir := fs.String("state-dir", "/etc/vpnmanager", "каталог постоянных данных")
	runtimeDir := fs.String("runtime-dir", "/tmp/vpnmanager", "каталог временного runtime-состояния")
	logDir := fs.String("log-dir", "/var/log/vpnmanager", "каталог журналов")
	lockDir := fs.String("lock-dir", "/var/run/vpn-manager", "каталог блокировок")
	defaultsPath := fs.String("defaults", "/usr/share/vpnmanager/defaults/settings.json", "путь к defaults")
	xrayBinary := fs.String("xray-bin", "/usr/bin/xray", "путь к исполняемому Xray")
	xrayConfig := fs.String("xray-config", "/etc/vpnmanager/xray/config.json", "путь к конфигурации Xray")
	logLevel := fs.String("log-level", "info", "уровень логирования: debug|info|warn|error")
	ubusSocket := fs.String("ubus-socket", ubus.DefaultSocketPath, "путь к Unix-сокету ubusd; пустое значение отключает регистрацию объектов")
	showVersion := fs.Bool("version", false, "показать версию и выйти")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *showVersion {
		fmt.Fprintf(stderr, "vpnmand %s\n", Version)
		return 0
	}
	if filepath.Dir(*cfgPath) != filepath.Clean(*stateDir) {
		fmt.Fprintf(stderr, "vpnmand: -config должен находиться в -state-dir: %s\n", *cfgPath)
		return 2
	}

	level, err := logging.ParseLevel(*logLevel)
	if err != nil {
		fmt.Fprintf(stderr, "vpnmand: %v\n", err)
		return 2
	}
	logWriter := io.Writer(stderr)
	logFile, logErr := openLogFile(*logDir)
	if logErr != nil {
		fmt.Fprintf(stderr, "vpnmand: журнал недоступен: %v\n", logErr)
		return 1
	}
	if logFile != nil {
		defer logFile.Close()
		logWriter = io.MultiWriter(stderr, logFile)
	}
	log := logging.New(logWriter, level).With("daemon", "vpnmand", "version", Version)
	for _, dir := range []struct {
		path string
		perm os.FileMode
	}{{*runtimeDir, 0o700}, {*logDir, 0o755}, {*lockDir, 0o700}} {
		if err := ensureDirectory(dir.path, dir.perm); err != nil {
			log.Error("каталог lifecycle недоступен", "path", dir.path, "error", err)
			return 1
		}
	}

	// Конфигурация читается через границу Storage: каталог файла — корень
	// хранилища, имя файла — его относительное имя.
	cfgStore, err := storage.New(*stateDir)
	if err != nil {
		log.Error("каталог конфигурации недоступен", "dir", filepath.Dir(*cfgPath), "error", err)
		return 1
	}
	created, err := cfgStore.EnsureSettings(filepath.Base(*cfgPath), *defaultsPath)
	if err != nil {
		log.Error("настройки не подготовлены", "path", *cfgPath, "defaults", *defaultsPath, "error", err)
		return 1
	}
	if created {
		log.Info("созданы настройки из defaults", "path", *cfgPath)
	}
	cfg, found, cfgErr := config.Load(cfgStore, filepath.Base(*cfgPath))
	cfgState := state.ConfigSaved
	cfgErrText := ""
	if cfgErr != nil {
		// Невалидная конфигурация не завершает демон: он остаётся запущенным
		// и отдаёт причину через Snapshot/Report (№44 §4.1 п.3).
		cfgState = state.ConfigInvalid
		cfgErrText = cfgErr.Error()
		log.Error("конфигурация невалидна, демон останется в диагностическом режиме",
			"path", *cfgPath, "error", cfgErr)
	} else if !found {
		log.Warn("файл конфигурации не найден, используются значения по умолчанию", "path", *cfgPath)
	}

	st := state.NewStore()
	c := core.New(cfg, log, st, core.WithConfigState(cfgState, cfgErrText))
	for _, comp := range []core.Component{
		policy.NewStub(),
		devices.NewStub(),
		subscriptions.NewStub(),
		profiles.NewStub(),
		txn.NewStub(),
	} {
		if err := c.Register(comp); err != nil {
			log.Error("компонент не зарегистрирован", "error", err)
			return 1
		}
	}
	if *xrayBinary != "" {
		xrayManager, err := xray.NewProcessManager(xray.ProcessConfig{
			Binary: *xrayBinary, ConfigPath: *xrayConfig, LockPath: filepath.Join(*lockDir, "xray.lock"),
			LogDir: *logDir, StopTimeout: 10 * time.Second,
		}, nil, logWriter)
		if err != nil {
			log.Error("Xray Manager не создан", "error", err)
			return 1
		}
		if err := c.Register(&xray.Component{Manager: xrayManager, Enabled: cfg.Intent == config.IntentEnabled, Log: logWriter}); err != nil {
			log.Error("Xray lifecycle не зарегистрирован", "error", err)
			return 1
		}
	} else {
		log.Warn("Xray lifecycle отключён пустым -xray-bin", "reason", "тестовый режим")
	}

	ctx, stop := daemonContext(done)
	defer stop()

	if err := c.Start(ctx); err != nil {
		// Диагностический режим: процесс не завершается, состояние DEGRADED
		// уже опубликовано, API остаётся доступным.
		log.Error("ядро не готово, демон остаётся в диагностическом режиме",
			"error", err, "state", string(c.Status().State))
	}
	log.Info("демон запущен в foreground",
		"state_dir", cfgStore.Root(), "runtime_dir", *runtimeDir, "state", string(c.Status().State), "ready", c.Ready())

	svc := api.New(c)
	if health, hErr := svc.Health(ctx); hErr == nil {
		log.Debug("внутренний health-ping", "ok", health.OK, "state", health.State, "ready", health.Ready)
	}

	// ubus-транспорт регистрирует 13 объектов реестра и обслуживает вызовы.
	// E3: право на объект и метод проверяется через rpcd session.access;
	// бизнес-обработчиков по-прежнему нет.
	ubusCtx, stopUbus := context.WithCancel(ctx)
	defer stopUbus()
	ubusDone := make(chan struct{})
	if *ubusSocket != "" {
		srv, sErr := ubus.NewServer(ubus.Config{SocketPath: *ubusSocket, Logger: log})
		if sErr != nil {
			log.Error("ubus-сервер не создан", "error", sErr)
			return 1
		}
		// Единственная точка авторизации: реальный вызов rpcd session.access
		// с дедлайном 2 с. Без соединения авторизатор отказывает.
		srv.SetAuthorizer(ubus.NewSessionAuthorizer(srv))
		go func() {
			defer close(ubusDone)
			if runErr := srv.Run(ubusCtx); runErr != nil {
				log.Error("ubus-транспорт завершился с ошибкой", "error", runErr)
			}
		}()
		log.Info("ubus-транспорт запущен", "socket", *ubusSocket)
	} else {
		log.Info("ubus-транспорт отключён параметром -ubus-socket")
		close(ubusDone)
	}

	waitForSignals(ctx, log, hupChannel(done))
	log.Info("получен сигнал завершения")

	stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.Stop(stopCtx); err != nil {
		log.Error("завершение с ошибкой", "error", err)
		return 1
	}

	// Объекты снимаются в ubus-транспорте; ожидание ограничено, чтобы
	// недоступный ubusd не задерживал завершение демона.
	stopUbus()
	select {
	case <-ubusDone:
	case <-time.After(5 * time.Second):
		log.Warn("ubus-транспорт не завершился за 5 с")
	}
	log.Info("демон остановлен")
	return 0
}

// daemonContext возвращает контекст завершения: SIGINT/SIGTERM в обычном
// режиме или закрытие done в тестах.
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

// hupChannel подписывается на SIGHUP в обычном режиме. В тестах сигналы
// реальному процессу не отправляются, поэтому канал не создаётся.
func hupChannel(done <-chan struct{}) <-chan os.Signal {
	if done != nil {
		return nil
	}
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGHUP)
	return ch
}

// waitForSignals ждёт завершения демона. SIGHUP не завершает и не
// перезапускает демон: на этапе 1 конфигурация не перезагружается, событие
// только журналируется (№44 §4.1 п.6). Перезагрузка — через procd reload.
func waitForSignals(ctx context.Context, log logging.Logger, hup <-chan os.Signal) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-hup:
			log.Info("получен SIGHUP: конфигурация на этапе 1 не перезагружается",
				"action", "ignored", "hint", "используйте procd reload")
		}
	}
}

func ensureDirectory(path string, perm os.FileMode) error {
	info, err := os.Lstat(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		if err := os.MkdirAll(path, perm); err != nil {
			return err
		}
		return os.Chmod(path, perm)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("путь является символической ссылкой: %s", path)
	}
	if !info.IsDir() {
		return fmt.Errorf("путь не является каталогом: %s", path)
	}
	return nil
}

func openLogFile(dir string) (*os.File, error) {
	if err := ensureDirectory(dir, 0o755); err != nil {
		return nil, err
	}
	return os.OpenFile(filepath.Join(dir, "vpnmanager.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
}
