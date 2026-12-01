// Package paths содержит утверждённые пути VPN Manager.
// Значения не вычисляются из окружения: это единый источник для кода,
// init-скрипта и документации.
package paths

const (
	// Settings — постоянные пользовательские настройки.
	Settings = "/etc/vpnmanager/settings.json"
	// DataDir — постоянные данные приложения.
	DataDir = "/etc/vpnmanager"
	// Defaults — встроенные defaults из пакета.
	Defaults = "/usr/share/vpnmanager/defaults/settings.json"
	// XrayConfig — постоянная конфигурация Xray.
	XrayConfig = "/etc/vpnmanager/xray/config.json"
	// RuntimeDir — временное runtime-состояние.
	RuntimeDir = "/tmp/vpnmanager"
	// LogDir — журналы приложения.
	LogDir = "/var/log/vpnmanager"
	// LockDir — блокировки процессов.
	LockDir = "/var/run/vpn-manager"
	// XrayLock — lock singleton Xray.
	XrayLock = "/var/run/vpn-manager/xray.lock"
	// InitScript — init-скрипт procd.
	InitScript = "/etc/init.d/vpnmanager"
	// TestManifest — единственный runtime-манифест Test Build.
	TestManifest = "/etc/vpnmanager-test/manifest.json"
	// TestDir — метаданные Test Build.
	TestDir = "/etc/vpnmanager-test"
	// TestStaging — staging Test Build.
	TestStaging = "/tmp/vpnmanager-test"
	// KeepFile — сохранение данных при sysupgrade.
	KeepFile = "/lib/upgrade/keep.d/vpnmanager"
	// XrayBinary — управляемый Xray.
	XrayBinary = "/usr/bin/xray"
	// DaemonBinary — демон.
	DaemonBinary = "/usr/sbin/vpnmand"
)
