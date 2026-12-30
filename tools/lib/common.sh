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
	local m helper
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
	local path logical out rc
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

# Numeric owner uid of an existing path, or non-zero when it cannot be
# established. OpenWrt 25.12.6 on AX3000T has no `stat` (analysis/80, B-6),
# so the BusyBox `ls -n` output is used as the fallback. Output is accepted
# only when the command exited successfully and printed a numeric uid.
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

# Owner uid of a managed root or allowlisted payload path. An isolated test root
# has no meaningful real owner, so VPNM_TEST_ROOT_UID injects the expected (0),
# unexpected (other numeric uid) and unreadable (non-numeric) cases there.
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

# 0 — process name is running, 1 — no such process, 2 — cannot inspect.
process_lookup_present() {
	local name out rc
	name="$1"
	command -v pidof >/dev/null 2>&1 || return 2
	out=$(pidof "$name" 2>/dev/null)
	rc=$?
	case "$rc" in
		0) [ -n "$out" ] && return 0; return 2 ;;
		1) return 1 ;;
		*) return 2 ;;
	esac
}

lock_is_free() {
	local lock
	lock="$(p /var/run/vpn-manager/xray.lock)"
	if [ ! -e "$lock" ] && [ ! -L "$lock" ]; then
		return 0
	fi
	[ -L "$lock" ] && return 1
	[ -f "$lock" ] || return 1
	command -v flock >/dev/null 2>&1 || return 1
	flock -n "$lock" true >/dev/null 2>&1
}

# List symlinks in /etc/rc.d that point at the VPN Manager init script. The
# Test Build installer never creates such links, so every match is unowned and
# must never be adopted or deleted (D-60).
rc_autostart_links() {
	rc_dir="$(p /etc/rc.d)"
	[ -d "$rc_dir" ] || return 0
	[ -L "$rc_dir" ] && return 2
	out=$(find "$rc_dir" -type l -print 2>&1) || return 2
	[ -n "$out" ] || return 0
	while IFS= read -r link; do
		[ -n "$link" ] || continue
		target=$(readlink "$link" 2>&1) || return 2
		case "$target" in
			/etc/init.d/vpnmanager|../init.d/vpnmanager) printf '%s\n' "$link" ;;
		esac
	done <<EOF
$out
EOF
	return 0
}

require_no_rc_autostart() {
	links=$(rc_autostart_links)
	rc=$?
	[ "$rc" -eq 0 ] || fail 4 "cannot inspect /etc/rc.d for unowned VPN Manager autostart links"
	[ -z "$links" ] && return 0
	first=$(printf '%s\n' "$links" | head -1)
	fail 4 "unowned VPN Manager autostart link exists: $first; the Test Build never creates autostart and does not adopt or delete it"
}

# Tri-state resource inspection: 0 PRESENT, 1 ABSENT, 2 UNKNOWN. UNKNOWN fails
# closed in every caller. Native `nft -j` / `ip -j` output is filtered by the
# target-present OpenWrt `jsonfilter` utility; a failed command, malformed JSON,
# missing tool or parser failure returns UNKNOWN. Diagnostic text is never
# printed.

# Test-only command selection. In an isolated test root without VPNM_TEST_POLICY_BIN
# the policy commands are treated as conclusively absent, so ordinary scenarios
# never depend on host tools. With VPNM_TEST_POLICY_BIN the deterministic test
# stubs (nft, ip, jsonfilter) are used.
policy_cmd_available() {
	if is_test_root && [ -n "${VPNM_TEST_POLICY_BIN:-}" ]; then
		[ -x "$VPNM_TEST_POLICY_BIN/$1" ] && [ ! -d "$VPNM_TEST_POLICY_BIN/$1" ]
		return $?
	fi
	command -v "$1" >/dev/null 2>&1
}

policy_cmd_run() {
	cmd="$1"
	shift
	if is_test_root && [ -n "${VPNM_TEST_POLICY_BIN:-}" ]; then
		"$VPNM_TEST_POLICY_BIN/$cmd" "$@"
		return $?
	fi
	command "$cmd" "$@"
}

# Structural checks use only the native jsonfilter -t type output. They accept
# unrelated records and extra fields, and return 2 on parser failure or an
# unexpected shape so it can never be read as ABSENT.
json_collection_shape() {
	local json expected_root collection types rc t
	json="$1"; expected_root="$2"; collection="$3"
	types=$(printf '%s' "$json" | policy_cmd_run jsonfilter -t '@' 2>/dev/null)
	rc=$?
	[ "$rc" -eq 0 ] && [ "$expected_root" = "$types" ] || return 2
	types=$(printf '%s' "$json" | policy_cmd_run jsonfilter -t "$collection" 2>/dev/null)
	rc=$?
	[ "$rc" -eq 0 ] && [ "$types" = array ] || return 2
	types=$(printf '%s' "$json" | policy_cmd_run jsonfilter -t "$collection[*]" 2>/dev/null)
	rc=$?
	case "$rc" in
		0)
			types=$(printf '%s' "$types" | tr '\' ' ')
			[ -n "$types" ] || return 2
			for t in $types; do [ "$t" = object ] || return 2; done ;;
		1) ;;
		*) return 2 ;;
	esac
	return 0
}

json_field_types() {
	local json pattern allowed types rc t
	json="$1"; pattern="$2"; allowed="$3"
	types=$(printf '%s' "$json" | policy_cmd_run jsonfilter -t "$pattern" 2>/dev/null)
	rc=$?
	case "$rc" in
		0)
			types=$(printf '%s' "$types" | tr '\' ' ')
			[ -n "$types" ] || return 2
			for t in $types; do
				case " $allowed " in
					*" $t "*) ;;
					*) return 2 ;;
				esac
			done ;;
		1) ;;
		*) return 2 ;;
	esac
	return 0
}

# Run one fixed native jsonfilter equality query. rc 0 means PRESENT, rc 1 means
# ABSENT, every other result (including malformed JSON) is UNKNOWN (2).
json_query_state() {
	local rc
	printf '%s' "$1" | policy_cmd_run jsonfilter -e "$2" >/dev/null 2>&1
	rc=$?
	case "$rc" in
		0) return 0 ;;
		1) return 1 ;;
		*) return 2 ;;
	esac
}

# inet vpnmanager table.
nft_table_state() {
	local out rc
	is_test_root && [ -z "${VPNM_TEST_POLICY_BIN:-}" ] && return 1
	policy_cmd_available nft || return 2
	policy_cmd_available jsonfilter || return 2
	out=$(policy_cmd_run nft -j list tables 2>/dev/null)
	rc=$?
	[ "$rc" -eq 0 ] || return 2
	json_collection_shape "$out" object '@.nftables' || return 2
	json_field_types "$out" '@.nftables[*].table' 'object' || return 2
	json_query_state "$out" '@.nftables[@.table.family="inet" && @.table.name="vpnmanager"].table.name'
}

# Owned IPv4 policy rule: routing table 1000.
ip_rule_table_state() {
	local out rc
	is_test_root && [ -z "${VPNM_TEST_POLICY_BIN:-}" ] && return 1
	policy_cmd_available ip || return 2
	policy_cmd_available jsonfilter || return 2
	out=$(policy_cmd_run ip -j -4 rule show 2>/dev/null)
	rc=$?
	[ "$rc" -eq 0 ] || return 2
	json_collection_shape "$out" array '@' || return 2
	json_field_types "$out" '@[*].table' 'string int' || return 2
	json_query_state "$out" '@[@.table="1000" || @.table=1000]'
}

# Owned routing table 1000 entries. The complete `table all` dump is used because
# iproute2 6.18.0 reports a missing FIB table as a failed dump, which would
# remain UNKNOWN forever under the fail-closed contract.
ip_route_table_state() {
	local out rc
	is_test_root && [ -z "${VPNM_TEST_POLICY_BIN:-}" ] && return 1
	policy_cmd_available ip || return 2
	policy_cmd_available jsonfilter || return 2
	out=$(policy_cmd_run ip -j -4 route show table all 2>/dev/null)
	rc=$?
	[ "$rc" -eq 0 ] || return 2
	json_collection_shape "$out" array '@' || return 2
	json_field_types "$out" '@[*].table' 'string int' || return 2
	json_query_state "$out" '@[@.table="1000" || @.table=1000]'
}

# Compound check over all dynamic Policy Manager resources. UNKNOWN propagates
# as UNKNOWN and is never collapsed into ABSENT.
verify_no_policy_residuals() {
	local present unknown rc
	present=""
	unknown=""

	nft_table_state
	rc=$?
	case "$rc" in
		0) present="$present nft-table-inet-vpnmanager" ;;
		1) ;;
		*) unknown="$unknown nft-table-inet-vpnmanager" ;;
	esac
	ip_rule_table_state
	rc=$?
	case "$rc" in
		0) present="$present ip-rule-table-1000" ;;
		1) ;;
		*) unknown="$unknown ip-rule-table-1000" ;;
	esac
	ip_route_table_state
	rc=$?
	case "$rc" in
		0) present="$present route-table-1000" ;;
		1) ;;
		*) unknown="$unknown route-table-1000" ;;
	esac
	if [ -n "$unknown" ]; then
		printf 'vpnmanager: cannot inspect owned dynamic policy resources; refusing (state unknown):\n' >&2
		for item in $unknown; do printf '  %s\n' "$item" >&2; done
		if [ -n "$present" ]; then
			printf 'vpnmanager: owned dynamic policy resources also remain:\n' >&2
			for item in $present; do printf '  %s\n' "$item" >&2; done
		fi
		return 2
	fi
	if [ -n "$present" ]; then
		printf 'vpnmanager: owned dynamic policy resources remain after stop:\n' >&2
		for item in $present; do printf '  %s\n' "$item" >&2; done
		return 1
	fi
	return 0
}

# Firewall4 admission rule from the owned include: 0 PRESENT, 1 ABSENT,
# 2 UNKNOWN. Only an exact rule-level `comment` field identifies the owned rule;
# the same text in an unrelated log string or chain comment is ignored.
fw4_admission_loaded() {
	local out rc
	is_test_root && [ -z "${VPNM_TEST_POLICY_BIN:-}" ] && return 1
	policy_cmd_available nft || return 2
	policy_cmd_available jsonfilter || return 2
	out=$(policy_cmd_run nft -j list chain inet fw4 input 2>/dev/null)
	rc=$?
	[ "$rc" -eq 0 ] || return 2
	json_collection_shape "$out" object '@.nftables' || return 2
	json_field_types "$out" '@.nftables[*].rule' 'object' || return 2
	json_query_state "$out" '@.nftables[@.rule.comment="vpnmanager:tproxy-input"].rule.comment'
}

# Installer preflight: refuse residual or unknown dynamic policy resources and
# admission rule before any crontab, manifest, payload or service change.
require_no_policy_resources_for_install() {
	local policy_state admission_state
	verify_no_policy_residuals
	policy_state=$?
	[ "$policy_state" -eq 0 ] || fail 8 "pre-existing Policy Manager resources remain or cannot be inspected; install refuses without adopting or deleting them"
	fw4_admission_loaded
	admission_state=$?
	case "$admission_state" in
		0) fail 8 "pre-existing owned fw4 admission rule is loaded; install refuses without adopting or deleting it" ;;
		1) ;;
		*) fail 8 "cannot inspect the owned fw4 admission rule; install refuses (state unknown)" ;;
	esac
}

# Reload the native OpenWrt firewall after removing the owned include. In the
# isolated test root /etc/init.d/firewall models the reload effect.
reload_firewall() {
	local fw_init
	if is_test_root; then
		fw_init="$(p /etc/init.d/firewall)"
		if [ -x "$fw_init" ]; then
			"$fw_init" reload || return 1
		else
			rm -f "$(p /tmp/vpm-fw4-admission)"
		fi
		return 0
	fi
	command -v fw4 >/dev/null 2>&1 || return 1
	fw4 check >/dev/null 2>&1 || return 1
	fw4 reload >/dev/null 2>&1 || return 1
	return 0
}

# One fail-closed process and lock check. Mode `all` refuses a live vpnmand or
# unknown-owner Xray; mode `xray` is the pre-stop check for a manifest-verified
# service. Nothing is killed, adopted or unlinked.
process_safety_check() {
	local mode rc
	mode="$1"
	command -v pidof >/dev/null 2>&1 || fail 5 "cannot inspect running processes: pidof unavailable"
	if [ "$mode" = "all" ]; then
		process_lookup_present vpnmand
		rc=$?
		case "$rc" in
			0) fail 5 "vpnmand уже запущен" ;;
			1) ;;
			*) fail 5 "cannot inspect running vpnmand processes" ;;
		esac
	fi
	process_lookup_present xray
	rc=$?
	case "$rc" in
		0) fail 5 "обнаружен Xray с неизвестным владельцем; требуется вмешательство" ;;
		1) ;;
		*) fail 5 "cannot inspect running Xray processes" ;;
	esac
	command -v flock >/dev/null 2>&1 || fail 5 "cannot inspect Xray lock: flock unavailable"
	lock_is_free || fail 5 "блокировка Xray удерживается или не может быть проверена"
}

process_state_check() { process_safety_check all; }
orphan_state_check() { process_safety_check xray; }

stop_test_service() {
	local init i
	init="$(p /etc/init.d/vpnmanager)"
	[ -x "$init" ] || return 0
	is_test_root && return 0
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
		usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft) printf '%s' /usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft ;;
		usr/share/vpnmanager/defaults/settings.json) printf '%s' /usr/share/vpnmanager/defaults/settings.json ;;
		lib/upgrade/keep.d/vpnmanager) printf '%s' /lib/upgrade/keep.d/vpnmanager ;;
		usr/share/rpcd/acl.d/luci-app-vpnmanager.json) printf '%s' /usr/share/rpcd/acl.d/luci-app-vpnmanager.json ;;
		usr/share/luci/menu.d/luci-app-vpnmanager.json) printf '%s' /usr/share/luci/menu.d/luci-app-vpnmanager.json ;;
		www/luci-static/resources/view/vpnmanager/overview.js) printf '%s' /www/luci-static/resources/view/vpnmanager/overview.js ;;
		www/luci-static/resources/view/vpnmanager/profiles.js) printf '%s' /www/luci-static/resources/view/vpnmanager/profiles.js ;;
		www/luci-static/resources/view/vpnmanager/subscriptions.js) printf '%s' /www/luci-static/resources/view/vpnmanager/subscriptions.js ;;
		www/luci-static/resources/view/vpnmanager/server.js) printf '%s' /www/luci-static/resources/view/vpnmanager/server.js ;;
		www/luci-static/resources/view/vpnmanager/devices.js) printf '%s' /www/luci-static/resources/view/vpnmanager/devices.js ;;
		www/luci-static/resources/view/vpnmanager/logs.js) printf '%s' /www/luci-static/resources/view/vpnmanager/logs.js ;;
		www/luci-static/resources/view/vpnmanager/datetime.js) printf '%s' /www/luci-static/resources/view/vpnmanager/datetime.js ;;
		*) return 1 ;;
	esac
}

# Все source разрешённой раскладки, по одному в строке. Каталоги Test Build
# обязаны быть предками одного из них.
testbuild_sources() {
	cat <<'EOF'
usr/bin/xray
usr/sbin/vpnmand
usr/libexec/vpnmanager/vpmtestctl
etc/init.d/vpnmanager
etc/logrotate.d/vpnmanager
usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft
usr/share/vpnmanager/defaults/settings.json
lib/upgrade/keep.d/vpnmanager
usr/share/rpcd/acl.d/luci-app-vpnmanager.json
usr/share/luci/menu.d/luci-app-vpnmanager.json
www/luci-static/resources/view/vpnmanager/overview.js
www/luci-static/resources/view/vpnmanager/profiles.js
www/luci-static/resources/view/vpnmanager/subscriptions.js
www/luci-static/resources/view/vpnmanager/server.js
www/luci-static/resources/view/vpnmanager/devices.js
www/luci-static/resources/view/vpnmanager/logs.js
www/luci-static/resources/view/vpnmanager/datetime.js
EOF
}

# Ожидаемый режим для source из той же таблицы: исполняемые файлы 0755,
# данные 0644.
testbuild_mode_for() {
	case "$1" in
		usr/bin/xray | usr/sbin/vpnmand | usr/libexec/vpnmanager/vpmtestctl | etc/init.d/vpnmanager)
			printf '%s' 0755 ;;
		*)
			printf '%s' 0644 ;;
	esac
}

# Отказ, если существующий родительский компонент цели — symlink.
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
# Возвращает 0, если корень удалён или отсутствовал; 8 при остатках или
# неожиданном типе объекта (fifo/socket/device).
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
	while IFS= read -r path; do
		if [ ! -L "$path" ] && [ ! -d "$path" ] && [ ! -f "$path" ]; then
			rm -f "$list"
			return 8
		fi
	done < "$list"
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

# --- Standard OpenWrt crond integration for log rotation ---------------------
# The package and the Test Build installer own exactly one marked line in the
# system crontab. Every other line is preserved byte for byte.
VPNM_CRON_MARKER='# vpnmanager-logrotate'
VPNM_CRON_LINE='0 4 * * * /usr/sbin/logrotate /etc/logrotate.d/vpnmanager >/dev/null 2>&1 # vpnmanager-logrotate'

crontab_path() { p /etc/crontabs/root; }

crontab_preflight_check() {
	path="$(crontab_path)"
	[ -L "$path" ] && fail 4 "crontab path is a symlink: $path"
	if [ -e "$path" ]; then
		is_regular "$path" || fail 4 "crontab path is not a regular file: $path"
	fi
	dir=$(dirname "$path")
	[ -L "$dir" ] && fail 4 "crontab directory is a symlink: $dir"
	if [ -e "$dir" ] && [ ! -d "$dir" ]; then
		fail 4 "crontab directory is not a directory: $dir"
	fi
	return 0
}

cron_line_owned() {
	case "$1" in
		*'/usr/sbin/logrotate'*'/etc/logrotate.d/vpnmanager'*"$VPNM_CRON_MARKER") return 0 ;;
	esac
	return 1
}

# Reload the standard cron service only when it is already running.
reload_cron_if_running() {
	local init
	init="$(p /etc/init.d/cron)"
	[ -x "$init" ] || return 0
	"$init" running >/dev/null 2>&1 || return 0
	"$init" reload >/dev/null 2>&1 || "$init" restart >/dev/null 2>&1 || true
}

# Add or repair the single VPN Manager rotation entry. Existing unrelated lines
# are preserved; duplicate owned lines are collapsed to one.
ensure_logrotate_cron() {
	local path dir tmp line
	path="$(crontab_path)"
	dir=$(dirname "$path")
	[ -L "$path" ] && fail 4 "crontab path is a symlink: $path"
	if [ -e "$path" ] && [ ! -f "$path" ]; then
		fail 4 "crontab path is not a regular file: $path"
	fi
	if [ ! -d "$dir" ]; then
		mkdir -p "$dir" || fail 8 "cannot create crontab directory: $dir"
		chmod 0755 "$dir" || fail 8 "cannot set mode on crontab directory: $dir"
	fi
	[ -d "$dir" ] && [ ! -L "$dir" ] || fail 4 "crontab directory is not a real directory: $dir"
	tmp="$dir/.vpnmanager-cron.$$"
	: > "$tmp" || fail 8 "cannot create temporary crontab: $tmp"
	if [ -f "$path" ]; then
		while IFS= read -r line || [ -n "$line" ]; do
			cron_line_owned "$line" && continue
			printf '%s\n' "$line" >> "$tmp" || { rm -f "$tmp"; fail 8 "cannot write temporary crontab"; }
		done < "$path"
	fi
	printf '%s\n' "$VPNM_CRON_LINE" >> "$tmp" || { rm -f "$tmp"; fail 8 "cannot write temporary crontab"; }
	if [ -f "$path" ] && cmp -s "$path" "$tmp"; then
		rm -f "$tmp"
		return 0
	fi
	chmod 0600 "$tmp" || { rm -f "$tmp"; fail 8 "cannot set mode 0600 on crontab"; }
	is_test_root || chown 0:0 "$tmp" || { rm -f "$tmp"; fail 8 "cannot set owner root on crontab"; }
	sync "$tmp" 2>/dev/null || true
	mv "$tmp" "$path" || { rm -f "$tmp"; fail 8 "cannot publish crontab: $path"; }
	sync "$dir" 2>/dev/null || true
	reload_cron_if_running
	return 0
}

# Remove only the VPN Manager-owned line. Unrelated entries are preserved; an
# empty crontab file is kept, because it is a system file.
remove_logrotate_cron() {
	local path dir tmp line found
	path="$(crontab_path)"
	[ -e "$path" ] || [ -L "$path" ] || return 0
	[ -L "$path" ] && fail 4 "crontab path is a symlink: $path"
	[ -f "$path" ] || fail 4 "crontab path is not a regular file: $path"
	dir=$(dirname "$path")
	tmp="$dir/.vpnmanager-cron.$$"
	: > "$tmp" || fail 8 "cannot create temporary crontab: $tmp"
	found=0
	while IFS= read -r line || [ -n "$line" ]; do
		if cron_line_owned "$line"; then
			found=1
			continue
		fi
		printf '%s\n' "$line" >> "$tmp" || { rm -f "$tmp"; fail 8 "cannot write temporary crontab"; }
	done < "$path"
	if [ "$found" -eq 0 ]; then
		rm -f "$tmp"
		return 0
	fi
	chmod 0600 "$tmp" || { rm -f "$tmp"; fail 8 "cannot set mode 0600 on crontab"; }
	is_test_root || chown 0:0 "$tmp" || { rm -f "$tmp"; fail 8 "cannot set owner root on crontab"; }
	sync "$tmp" 2>/dev/null || true
	mv "$tmp" "$path" || { rm -f "$tmp"; fail 8 "cannot publish crontab: $path"; }
	sync "$dir" 2>/dev/null || true
	reload_cron_if_running
	return 0
}
