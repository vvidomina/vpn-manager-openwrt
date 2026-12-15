#!/bin/sh
# Общие функции tools/test-install.sh и tools/test-remove.sh.
# Совместимо с BusyBox ash. VPNM_TEST_ROOT используется только тестовым
# harness; в обычном запуске он пуст и все пути абсолютные.

ROOT="${VPNM_TEST_ROOT:-}"
TEST_ROOT="$ROOT"

p() { printf '%s%s' "$ROOT" "$1"; }

fail() {
	code="$1"; shift
	printf 'vpnmanager: %s\n' "$*" >&2
	exit "$code"
}

note() { printf '%s\n' "$*"; }

is_test_root() { [ -n "$TEST_ROOT" ]; }

require_root() {
	if is_test_root; then
		return 0
	fi
	[ "$(id -u)" = "0" ] || fail 3 "требуется root"
}

require_cmd() {
	command -v "$1" >/dev/null 2>&1 || fail 3 "не найдена обязательная утилита: $1"
}

sha256_file() { sha256sum "$1" | awk '{print $1}'; }

is_real_dir() { [ -d "$1" ] && [ ! -L "$1" ]; }

is_regular() { [ -f "$1" ] && [ ! -L "$1" ]; }

manifest_path() { p /etc/vpnmanager-test/manifest.json; }
manifest_dir() { p /etc/vpnmanager-test; }
staging_dir() { p /tmp/vpnmanager-test; }

helper_path() {
	if [ -n "${VPNM_TEST_HELPER:-}" ]; then
		printf '%s' "$VPNM_TEST_HELPER"
		return 0
	fi
	printf '%s' "$(p /usr/libexec/vpnmanager/vpmtestctl)"
}

manifest_validate() {
	local m field helper
	m="$1"
	helper="$(helper_path)"
	[ -x "$helper" ] || fail 6 "helper manifest недоступен: $helper"
	"$helper" validate-manifest "$m" >/dev/null 2>&1 || fail 6 "manifest некорректен: $m"
}

manifest_get() {
	local m field helper
	m="$1"; field="$2"
	helper="$(helper_path)"
	[ -x "$helper" ] || fail 6 "helper manifest недоступен: $helper"
	"$helper" get "$m" "$field" 2>/dev/null || fail 6 "поле manifest недоступно: $field"
}

manifest_files() {
	local m helper
	m="$1"
	helper="$(helper_path)"
	[ -x "$helper" ] || fail 6 "helper manifest недоступен: $helper"
	"$helper" files "$m"
}

manifest_dirs() {
	local m helper
	m="$1"
	helper="$(helper_path)"
	[ -x "$helper" ] || fail 6 "helper manifest недоступен: $helper"
	"$helper" dirs "$m"
}

apk_available() { command -v apk >/dev/null 2>&1; }

# 0 — установлен, 1 — не установлен, 2 — определить нельзя.
apk_installed() {
	local name
	name="$1"
	if ! apk_available; then
		is_test_root && return 1
		return 2
	fi
	if apk info -e "$name" >/dev/null 2>&1; then
		return 0
	fi
	return 1
}

# 0 — принадлежит APK, 1 — не принадлежит, 2 — неизвестно.
# VPNM_TEST_APK_OWNED/UNKNOWN — только fault injection для изолированного
# тестового root. Это не реальная проверка APK.
apk_owner() {
	local path logical out
	path="$1"
	logical="$path"
	if is_test_root && [ -n "$ROOT" ]; then
		case "$path" in
			"$ROOT"/*) logical="/${path#"$ROOT"/}" ;;
		esac
		if [ -n "${VPNM_TEST_APK_OWNED:-}" ] && [ "$logical" = "$VPNM_TEST_APK_OWNED" ]; then
			return 0
		fi
		if [ -n "${VPNM_TEST_APK_UNKNOWN:-}" ] && [ "$logical" = "$VPNM_TEST_APK_UNKNOWN" ]; then
			return 2
		fi
	fi
	if ! apk_available; then
		is_test_root && return 1
		return 2
	fi
	out="$(apk info -W "$path" 2>/dev/null)"
	rc=$?
	[ "$rc" -eq 0 ] && [ -n "$out" ] && return 0
	[ "$rc" -eq 1 ] && return 1
	return 2
}

require_no_apk_package() {
	apk_installed vpnmanager
	rc=$?
	[ "$rc" -eq 1 ] || fail 4 "пакет vpnmanager установлен или ownership неизвестен; используйте APK lifecycle"
	apk_installed xray-core
	rc=$?
	[ "$rc" -eq 1 ] || fail 4 "пакет xray-core установлен или ownership неизвестен; совместная установка запрещена"
}

require_not_apk_owned() {
	local rc
	apk_owner "$1"
	rc=$?
	[ "$rc" -eq 1 ] || fail 4 "файл принадлежит APK или ownership неизвестен: $1"
}

# Numeric owner uid of an existing path, or a non-zero status when it cannot be
# established. OpenWrt 25.12.6 on the AX3000T ships no coreutils/BusyBox `stat`
# (analysis/80 section 5, B-6), so the platform-native BusyBox `ls -n` output is
# the fallback; both read the same inode metadata.
#
# A value is accepted only from a command that exited successfully and produced a
# non-empty numeric uid. Output alone never proves ownership: a failing tool can
# still print something, so its exit status is checked separately, before the
# value is accepted. `ls` is captured on its own because the exit status of a
# pipeline belongs to its last command (`awk`), not to `ls`. When neither method
# yields a valid uid the caller must refuse: ownership is never assumed.
owner_uid() {
	local path uid status
	path="$1"
	uid=""
	status=1
	if command -v stat >/dev/null 2>&1; then
		uid=$(stat -c '%u' "$path" 2>/dev/null)
		status=$?
	fi
	if [ "$status" -eq 0 ]; then
		case "$uid" in
			''|*[!0-9]*) uid="" ;;
		esac
	else
		uid=""
	fi
	if [ -z "$uid" ]; then
		uid=$(ls -lnd "$path" 2>/dev/null)
		status=$?
		if [ "$status" -eq 0 ]; then
			uid=$(printf '%s\n' "$uid" | awk '{print $3}')
		else
			uid=""
		fi
	fi
	case "$uid" in
		''|*[!0-9]*) return 1 ;;
	esac
	printf '%s\n' "$uid"
}

# Owner uid of a managed root. An isolated test root has no meaningful real
# owner, so VPNM_TEST_ROOT_UID injects the expected (0), unexpected (another
# numeric uid) and unreadable (non-numeric) cases there; a real root always uses
# the filesystem.
managed_root_uid() {
	local injected
	if is_test_root; then
		injected="${VPNM_TEST_ROOT_UID:-0}"
		case "$injected" in
			''|*[!0-9]*) return 1 ;;
		esac
		printf '%s\n' "$injected"
		return 0
	fi
	owner_uid "$(p "$1")"
}

lock_is_free() {
	local lock
	lock="$(p /var/run/vpn-manager/xray.lock)"
	[ -e "$lock" ] || return 0
	if is_test_root; then
		[ "${VPNM_TEST_LOCK_HELD:-0}" = "1" ] && return 1
		return 0
	fi
	command -v flock >/dev/null 2>&1 || return 1
	flock -n "$lock" true 2>/dev/null
}

process_state_check() {
	if is_test_root; then
		[ "${VPNM_TEST_ACTIVE:-0}" = "1" ] && fail 5 "тестовый активный процесс"
		[ "${VPNM_TEST_ORPHAN:-0}" = "1" ] && fail 5 "тестовый осиротевший Xray"
		[ "${VPNM_TEST_LOCK_HELD:-0}" = "1" ] && fail 5 "тестовая занятая блокировка"
		pidfile_state_check || fail 5 "PID-файл Xray указывает на живой или неоднозначный процесс"
		return 0
	fi
	if pidof vpnmand >/dev/null 2>&1; then
		fail 5 "vpnmand уже запущен"
	fi
	if pidof xray >/dev/null 2>&1; then
		fail 5 "обнаружен Xray с неизвестным владельцем; требуется вмешательство"
	fi
	lock_is_free || fail 5 "блокировка Xray удерживается"
	pidfile_state_check || fail 5 "PID-файл Xray указывает на живой или неоднозначный процесс"
}

# The PID file is diagnostics only, not proof of ownership. It must never name
# a live or ambiguous process during removal/install checks: invalid syntax,
# symlink, directory, leading zero or a live /proc entry all refuse. A stale PID
# file naming a dead process is harmless and does not by itself block removal.
pidfile_state_check() {
	local pidfile pid
	pidfile="$(p /var/run/vpn-manager/xray.pid)"
	if [ -L "$pidfile" ] || { [ -e "$pidfile" ] && [ ! -f "$pidfile" ]; }; then
		return 1
	fi
	[ -e "$pidfile" ] || return 0
	[ -d /proc ] || return 1
	pid=$(cat "$pidfile" 2>/dev/null) || return 1
	case "$pid" in
		''|0*|*[!0-9]*) return 1 ;;
	esac
	[ ! -d "/proc/$pid" ]
}

orphan_state_check() {
	if is_test_root; then
		[ "${VPNM_TEST_ORPHAN:-0}" = "1" ] && fail 5 "тестовый осиротевший Xray"
		[ "${VPNM_TEST_LOCK_HELD:-0}" = "1" ] && fail 5 "тестовая занятая блокировка"
		pidfile_state_check || fail 5 "PID-файл Xray указывает на живой или неоднозначный процесс"
		return 0
	fi
	if pidof xray >/dev/null 2>&1; then
		fail 5 "обнаружен Xray с неизвестным владельцем; требуется вмешательство"
	fi
	lock_is_free || fail 5 "блокировка Xray удерживается"
	pidfile_state_check || fail 5 "PID-файл Xray указывает на живой или неоднозначный процесс"
}

stop_test_service() {
	local init i
	init="$(p /etc/init.d/vpnmanager)"
	[ -x "$init" ] || return 0
	if is_test_root; then
		# Точка инъекции теста: путь payload может измениться, пока сервис
		# останавливается. Хук выполняется только на изолированном root и
		# заменяет реальную остановку.
		if [ -n "${VPNM_TEST_STOP_HOOK:-}" ]; then
			"$VPNM_TEST_STOP_HOOK" || fail 5 "тестовый хук остановки сервиса завершился ошибкой"
		fi
		return 0
	fi
	"$init" stop >/dev/null 2>&1 || true
	i=0
	while [ "$i" -lt 20 ]; do
		pidof vpnmand >/dev/null 2>&1 || return 0
		sleep 1
		i=$((i + 1))
	done
	fail 5 "vpnmand не завершился за 20 с"
}

# Единственная разрешённая раскладка Test Build: source (путь внутри root/)
# → target (путь на устройстве). Манифест не является разрешением: и установщик,
# и удаление сверяют пару source/target с этой таблицей, а не доверяют путям
# из файла. Таблица описывает ровно тот layout, который собирает
# tools/build-test.sh.
testbuild_target_for() {
	case "$1" in
		usr/bin/xray) printf '%s' /usr/bin/xray ;;
		usr/sbin/vpnmand) printf '%s' /usr/sbin/vpnmand ;;
		usr/libexec/vpnmanager/vpmtestctl) printf '%s' /usr/libexec/vpnmanager/vpmtestctl ;;
		etc/init.d/vpnmanager) printf '%s' /etc/init.d/vpnmanager ;;
		etc/logrotate.d/vpnmanager) printf '%s' /etc/logrotate.d/vpnmanager ;;
		usr/share/vpnmanager/defaults/settings.json) printf '%s' /usr/share/vpnmanager/defaults/settings.json ;;
		lib/upgrade/keep.d/vpnmanager) printf '%s' /lib/upgrade/keep.d/vpnmanager ;;
		usr/share/rpcd/acl.d/luci-app-vpnmanager.json) printf '%s' /usr/share/rpcd/acl.d/luci-app-vpnmanager.json ;;
		usr/share/luci/menu.d/luci-app-vpnmanager.json) printf '%s' /usr/share/luci/menu.d/luci-app-vpnmanager.json ;;
		www/luci-static/resources/view/vpnmanager/overview.js) printf '%s' /www/luci-static/resources/view/vpnmanager/overview.js ;;
		www/luci-static/resources/view/vpnmanager/profiles.js) printf '%s' /www/luci-static/resources/view/vpnmanager/profiles.js ;;
		www/luci-static/resources/view/vpnmanager/subscriptions.js) printf '%s' /www/luci-static/resources/view/vpnmanager/subscriptions.js ;;
		www/luci-static/resources/view/vpnmanager/server.js) printf '%s' /www/luci-static/resources/view/vpnmanager/server.js ;;
		*) return 1 ;;
	esac
}

# Все source разрешённой раскладки, по одному в строке. Каталоги Test Build
# обязаны быть предками одного из них, поэтому посторонний каталог недопустим.
# usr/bin/xray обязателен в производственной сборке с Task 140 (M-07).
testbuild_sources() {
	cat <<'EOF'
usr/bin/xray
usr/sbin/vpnmand
usr/libexec/vpnmanager/vpmtestctl
etc/init.d/vpnmanager
etc/logrotate.d/vpnmanager
usr/share/vpnmanager/defaults/settings.json
lib/upgrade/keep.d/vpnmanager
usr/share/rpcd/acl.d/luci-app-vpnmanager.json
usr/share/luci/menu.d/luci-app-vpnmanager.json
www/luci-static/resources/view/vpnmanager/overview.js
www/luci-static/resources/view/vpnmanager/profiles.js
www/luci-static/resources/view/vpnmanager/subscriptions.js
www/luci-static/resources/view/vpnmanager/server.js
EOF
}

# Ожидаемый режим для source из той же таблицы: исполняемые файлы 0755,
# данные 0644. Любой другой mode в манифесте не соответствует layout.
testbuild_mode_for() {
	case "$1" in
		usr/bin/xray | usr/sbin/vpnmand | usr/libexec/vpnmanager/vpmtestctl | etc/init.d/vpnmanager)
			printf '%s' 0755 ;;
		*)
			printf '%s' 0644 ;;
	esac
}

# Отказ, если существующий родительский компонент цели — symlink: установка
# не должна проходить по ссылке в чужой каталог.
testbuild_parents_safe() {
	parents_dir="$1"
	while [ "$parents_dir" != "/" ] && [ -n "$parents_dir" ]; do
		parents_dir=$(dirname "$parents_dir")
		[ "$parents_dir" = "/" ] && break
		[ -L "$(p "$parents_dir")" ] && return 1
	done
	return 0
}

safe_abs_path() {
	case "$1" in
		/*) ;;
		*) return 1 ;;
	esac
	case "$1" in
		*..*|*//*|*/|*'|'*|*'
'*) return 1 ;;
	esac
	return 0
}

safe_rel_path() {
	case "$1" in
		''|/*|*..*|*//*|*/|*'|'*) return 1 ;;
	esac
	return 0
}

# Удаление строго внутри разрешённого корня без перехода по symlink.
# Возвращает 0, если корень удалён или отсутствовал; 8 при остатках.
remove_tree() {
	local root list rc path
	root="$1"
	[ -e "$root" ] || [ -L "$root" ] || return 0
	if [ -L "$root" ]; then
		rm -f "$root" || return 8
		return 0
	fi
	[ -d "$root" ] || return 8
	list="$(mktemp "${TMPDIR:-/tmp}/vpm-rm.XXXXXX")" || return 8
	find "$root" -depth -print > "$list" 2>/dev/null || {
		rm -f "$list"
		return 8
	}
	rc=0
	while IFS= read -r path; do
		[ "$path" = "$root" ] && continue
		if [ -L "$path" ]; then
			rm -f "$path" || rc=8
		elif [ -d "$path" ]; then
			rmdir "$path" 2>/dev/null || rc=8
		else
			rm -f "$path" || rc=8
		fi
	done < "$list"
	rm -f "$list"
	rmdir "$root" 2>/dev/null || rc=8
	return "$rc"
}

json_escape() {
	printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g'
}
