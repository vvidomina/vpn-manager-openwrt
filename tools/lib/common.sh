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

# Owner uid of a managed root or allowlisted payload path. An isolated test root
# has no meaningful real owner, so VPNM_TEST_ROOT_UID injects the expected (0),
# unexpected (another numeric uid) and unreadable (non-numeric) cases there; a
# real root always uses the filesystem.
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

pidfile_path() {
	if is_test_root && [ -n "${VPNM_TEST_PIDFILE_PATH:-}" ]; then
		printf '%s' "$VPNM_TEST_PIDFILE_PATH"
		return 0
	fi
	p /var/run/vpn-manager/xray.pid
}

lock_path() {
	if is_test_root && [ -n "${VPNM_TEST_LOCK_PATH:-}" ]; then
		printf '%s' "$VPNM_TEST_LOCK_PATH"
		return 0
	fi
	p /var/run/vpn-manager/xray.lock
}

proc_dir_path() {
	if is_test_root && [ -n "${VPNM_TEST_PROC_DIR:-}" ]; then
		printf '%s' "$VPNM_TEST_PROC_DIR"
		return 0
	fi
	printf '%s' /proc
}

# A PID file is only useful when /proc itself is a real, readable directory.
# A missing, symlinked, unreadable or deliberately ambiguous /proc is an
# inspection failure, never proof that no process exists.
proc_inspection_ok() {
	local proc
	if is_test_root; then
		case "${VPNM_TEST_PROC_STATE:-ok}" in
			ok) ;;
			*) return 1 ;;
		esac
	fi
	proc=$(proc_dir_path)
	[ -n "$proc" ] && [ -d "$proc" ] && [ ! -L "$proc" ] && [ -r "$proc" ] && [ -x "$proc" ]
}

# 0 — process name is running, 1 — no such process, 2 — cannot inspect.
# A pidof failure or a successful pidof with empty output is UNKNOWN, never
# ABSENT. The isolated test root models the same states explicitly.
process_lookup_present() {
	local name out rc
	name="$1"
	if is_test_root; then
		case "${VPNM_TEST_PIDOF_STATE:-ok}" in
			ok) return 1 ;;
			present) return 0 ;;
			missing|error|unknown) return 2 ;;
			*) return 2 ;;
		esac
	fi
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
	if is_test_root; then
		[ "${VPNM_TEST_LOCK_TOOL_MISSING:-0}" = "1" ] && return 1
		[ "${VPNM_TEST_LOCK_UNKNOWN:-0}" = "1" ] && return 1
	fi
	lock=$(lock_path)
	if [ ! -e "$lock" ] && [ ! -L "$lock" ]; then
		if ! is_test_root; then
			command -v flock >/dev/null 2>&1 || return 1
		fi
		return 0
	fi
	[ -L "$lock" ] && return 1
	[ -f "$lock" ] || return 1
	if is_test_root; then
		[ "${VPNM_TEST_LOCK_HELD:-0}" = "1" ] && return 1
		return 0
	fi
	command -v flock >/dev/null 2>&1 || return 1
	flock -n "$lock" true >/dev/null 2>&1
}

# List symlinks in /etc/rc.d that point at the VPN Manager init script. The
# Test Build installer never creates such links, so every match is unowned and
# must never be adopted or deleted (Task 226).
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

# Tri-state resource inspection contract (Task 227):
#   0 — PRESENT: inspection succeeded and the owned resource was found.
#   1 — ABSENT:  inspection succeeded and proved the owned resource is absent.
#   2 — UNKNOWN: inspection failed, a required tool is missing, or the output
#                could not be reliably classified. Callers must fail closed.
#
# Task 230 uses native machine-readable output (`nft -j`, `ip -j`) parsed by the
# OpenWrt `jsonfilter` utility. Only the exact fields needed to prove presence or
# absence are queried; unrelated foreign fields and entries are not validated.
# A failed command, malformed JSON, wrong document shape or a parser failure is
# UNKNOWN, never ABSENT. Diagnostic text is never printed.

# Test-only fault injection: VPNM_TEST_POLICY_RESIDUAL lists owned resources to
# report as PRESENT, VPNM_TEST_POLICY_UNKNOWN lists resources to report as
# UNKNOWN. VPNM_TEST_POLICY_BIN uses command stubs in that directory instead of
# the isolated test root default (conclusive absence).
policy_injected_state() {
	case "${VPNM_TEST_POLICY_UNKNOWN:-}" in
		*"$1"*) return 2 ;;
	esac
	case "${VPNM_TEST_POLICY_RESIDUAL:-}" in
		*"$1"*) return 0 ;;
	esac
	return 3
}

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

# In the isolated test root, VPNM_TEST_POLICY_BIN models the available native
# tools, including jsonfilter, so a missing jsonfilter can be tested. A real
# root always uses the platform jsonfilter from PATH.
json_tool_available() {
	if is_test_root && [ -n "${VPNM_TEST_POLICY_BIN:-}" ]; then
		[ -x "$VPNM_TEST_POLICY_BIN/jsonfilter" ] && [ ! -d "$VPNM_TEST_POLICY_BIN/jsonfilter" ]
		return $?
	fi
	command -v jsonfilter >/dev/null 2>&1
}

json_tool_run() {
	if is_test_root && [ -n "${VPNM_TEST_POLICY_BIN:-}" ]; then
		"$VPNM_TEST_POLICY_BIN/jsonfilter" "$@"
	else
		jsonfilter "$@"
	fi
}

# Check that JSON text $1 has the expected value type at path $2. Malformed JSON
# or a wrong shape returns non-zero (the caller maps it to UNKNOWN).
json_shape_is() {
	local out rc
	out=$(printf '%s' "$1" | json_tool_run -t "$2" 2>/dev/null)
	rc=$?
	[ "$rc" -eq 0 ] && [ "$out" = "$3" ]
}

# Run one fixed jsonfilter equality query. rc 0 means the required object was
# found, rc 1 means it was absent, and every other result (including malformed
# JSON) is UNKNOWN (2).
json_query_state() {
	local rc
	printf '%s' "$1" | json_tool_run -e "$2" >/dev/null 2>&1
	rc=$?
	case "$rc" in
		0) return 0 ;;
		1) return 1 ;;
		*) return 2 ;;
	esac
}

# One native jsonfilter type pass over labeled paths. $1 is JSON text and $2
# is a newline-separated list of label|allowed-types|json-path specs. Matched
# values must have allowed types (space-separated). Print one count per label in
# spec order. No match is count 0. Malformed JSON, parser/tool failure, unknown
# labels or wrong types return 2 (the caller maps it to UNKNOWN).
json_type_pass() {
	local _json _specs _spec _label _rest _path _out _rc
	_json=$1
	_specs=$2
	shift 2
	local _oldifs _noglob
	_oldifs=$IFS
	set -f
	IFS='
'
	for _spec in $_specs; do
		_label=${_spec%%|*}
		_rest=${_spec#*|}
		_path=${_rest#*|}
		set -- "$@" -t "$_label=$_path"
	done
	IFS=$_oldifs
	set +f
	_out=$(printf '%s' "$_json" | json_tool_run "$@" 2>/dev/null)
	_rc=$?
	case "$_rc" in
		0|1) ;;
		*) return 2 ;;
	esac
	printf '%s\n' "$_out" | awk -v specs="$_specs" '
		BEGIN {
			ns = split(specs, sp, "\n")
			for (i = 1; i <= ns; i++) {
				split(sp[i], f, "|")
				label = f[1]; order[i] = label; labels[label] = 1
				na = split(f[2], a, " ")
				for (j = 1; j <= na; j++) ok[label, a[j]] = 1
			}
		}
		{
			n = split($0, parts, ";")
			for (i = 1; i <= n; i++) {
				s = parts[i]
				gsub(/^[ \t]+|[ \t]+$/, "", s)
				if (s == "") continue
				if (s !~ /^export [A-Za-z_][A-Za-z0-9_]*=/) { bad = 1; exit }
				eq = index(s, "=")
				label = substr(s, 8, eq - 8)
				if (!(label in labels)) { bad = 1; exit }
				nt = split(substr(s, eq + 1), t, /\\ /)
				for (j = 1; j <= nt; j++) {
					if (!((label SUBSEP t[j]) in ok)) { bad = 1; exit }
					cnt[label]++
				}
			}
		}
		END {
			if (bad) exit 2
			for (i = 1; i <= ns; i++) printf "%s%s", (i > 1 ? " " : ""), cnt[order[i]] + 0
			printf "\n"
		}
	'
}

# inet vpnmanager table: list all tables as JSON and query the exact owned name
# and family. Unrelated tables, sets or extra fields are ignored.
nft_table_state() {
	local out rc total tables family name handle specs counts
	if is_test_root; then
		policy_injected_state nft-table-inet-vpnmanager
		rc=$?
		[ "$rc" -ne 3 ] && return "$rc"
		[ -n "${VPNM_TEST_POLICY_BIN:-}" ] || return 1
	fi
	policy_cmd_available nft || return 2
	json_tool_available || return 2
	out=$(policy_cmd_run nft -j list tables 2>/dev/null)
	rc=$?
	[ "$rc" -eq 0 ] || return 2
	specs='root|object|@
list|array|@.nftables
total|object|@.nftables[*]
tables|object|@.nftables[*].table
family|string|@.nftables[*].table.family
name|string|@.nftables[*].table.name
handle|int|@.nftables[*].table.handle'
	counts=$(json_type_pass "$out" "$specs") || return 2
	set -- $counts
	[ "$#" -eq 7 ] || return 2
	root=$1; list=$2; total=$3; tables=$4; family=$5; name=$6; handle=$7
	[ "$root" -eq 1 ] && [ "$list" -eq 1 ] && [ "$tables" -le "$total" ] && [ "$family" -eq "$tables" ] && [ "$name" -eq "$tables" ] && [ "$handle" -eq "$tables" ] || return 2
	json_query_state "$out" '@.nftables[@.table.family="inet" && @.table.name="vpnmanager"].table.name'
}

# Owned IPv4 policy rule: the rule whose lookup is routing table 1000.
ip_rule_table_state() {
	local out rc total priority src tables specs counts
	if is_test_root; then
		policy_injected_state ip-rule-table-1000
		rc=$?
		[ "$rc" -ne 3 ] && return "$rc"
		[ -n "${VPNM_TEST_POLICY_BIN:-}" ] || return 1
	fi
	policy_cmd_available ip || return 2
	json_tool_available || return 2
	out=$(policy_cmd_run ip -j -4 rule show 2>/dev/null)
	rc=$?
	[ "$rc" -eq 0 ] || return 2
	specs='root|array|@
total|object|@[*]
priority|int|@[*].priority
src|string|@[*].src
tables|string int|@[*].table'
	counts=$(json_type_pass "$out" "$specs") || return 2
	set -- $counts
	[ "$#" -eq 5 ] || return 2
	root=$1; total=$2; priority=$3; src=$4; tables=$5
	[ "$root" -eq 1 ] && [ "$priority" -eq "$total" ] && [ "$src" -eq "$total" ] && [ "$tables" -le "$total" ] || return 2
	json_query_state "$out" '@[@.table="1000" || @.table=1000]'
}

# Owned routing table 1000 entries. The complete `table all` dump is used because
# iproute2 6.18.0 reports a missing FIB table as a failed dump, which would
# remain UNKNOWN forever under the fail-closed contract.
ip_route_table_state() {
	local out rc total dst tables specs counts
	if is_test_root; then
		policy_injected_state route-table-1000
		rc=$?
		[ "$rc" -ne 3 ] && return "$rc"
		[ -n "${VPNM_TEST_POLICY_BIN:-}" ] || return 1
	fi
	policy_cmd_available ip || return 2
	json_tool_available || return 2
	out=$(policy_cmd_run ip -j -4 route show table all 2>/dev/null)
	rc=$?
	[ "$rc" -eq 0 ] || return 2
	specs='root|array|@
total|object|@[*]
dst|string|@[*].dst
tables|string int|@[*].table'
	counts=$(json_type_pass "$out" "$specs") || return 2
	set -- $counts
	[ "$#" -eq 4 ] || return 2
	root=$1; total=$2; dst=$3; tables=$4
	[ "$root" -eq 1 ] && [ "$dst" -eq "$total" ] && [ "$tables" -le "$total" ] || return 2
	json_query_state "$out" '@[@.table="1000" || @.table=1000]'
}

# Compound check over all dynamic Policy Manager resources. UNKNOWN from any
# sub-check propagates as UNKNOWN and is never collapsed into ABSENT; PRESENT is
# reported even when another sub-check is UNKNOWN. ABSENT only when every
# required query succeeded and established absence.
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
# 2 UNKNOWN. OpenWrt 25.12.6 firewall4 depends on nftables-json, so
# `nft -j list chain inet fw4 input` is the target-guaranteed machine-readable
# form. Only an exact rule-level `comment` field identifies the owned rule; the
# same text in an unrelated log string or chain comment is ignored.
fw4_admission_loaded() {
	local out rc total chains chain_family chain_table chain_name chain_handle rules rule_family rule_table rule_chain rule_handle comments exprs specs counts
	if is_test_root; then
		policy_injected_state fw4-admission-rule
		rc=$?
		[ "$rc" -ne 3 ] && return "$rc"
		if [ -z "${VPNM_TEST_POLICY_BIN:-}" ]; then
			[ -e "$(p /tmp/vpm-fw4-admission)" ]
			return $?
		fi
	fi
	policy_cmd_available nft || return 2
	json_tool_available || return 2
	out=$(policy_cmd_run nft -j list chain inet fw4 input 2>/dev/null)
	rc=$?
	[ "$rc" -eq 0 ] || return 2
	specs='root|object|@
list|array|@.nftables
total|object|@.nftables[*]
chains|object|@.nftables[*].chain
chain_family|string|@.nftables[*].chain.family
chain_table|string|@.nftables[*].chain.table
chain_name|string|@.nftables[*].chain.name
chain_handle|int|@.nftables[*].chain.handle
rules|object|@.nftables[*].rule
rule_family|string|@.nftables[*].rule.family
rule_table|string|@.nftables[*].rule.table
rule_chain|string|@.nftables[*].rule.chain
rule_handle|int|@.nftables[*].rule.handle
exprs|array|@.nftables[*].rule.expr
expr_items|object|@.nftables[*].rule.expr[*]
comments|string|@.nftables[*].rule.comment'
	counts=$(json_type_pass "$out" "$specs") || return 2
	set -- $counts
	[ "$#" -eq 16 ] || return 2
	root=$1; list=$2; total=$3; chains=$4
	chain_family=$5; chain_table=$6; chain_name=$7; chain_handle=$8
	rules=$9; shift 9
	rule_family=$1; rule_table=$2; rule_chain=$3; rule_handle=$4
	exprs=$5; expr_items=$6; comments=$7
	[ "$root" -eq 1 ] && [ "$list" -eq 1 ] && [ "$chains" -le "$total" ] && [ "$rules" -le "$total" ] && [ "$chain_family" -eq "$chains" ] && [ "$chain_table" -eq "$chains" ] && [ "$chain_name" -eq "$chains" ] && [ "$chain_handle" -eq "$chains" ] && [ "$rule_family" -eq "$rules" ] && [ "$rule_table" -eq "$rules" ] && [ "$rule_chain" -eq "$rules" ] && [ "$rule_handle" -eq "$rules" ] && [ "$exprs" -eq "$rules" ] && [ "$comments" -le "$rules" ] || return 2
	json_query_state "$out" '@.nftables[@.rule.comment="vpnmanager:tproxy-input"].rule.comment'
}

# Installer preflight contract for owned dynamic resources and fw4 admission.
# Calls fail 8 unless every required query succeeded and conclusively proved
# absence. Both the normal install path and the already-installed path must use
# this check before any crontab, manifest, payload or service change.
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
# isolated test root the stub /etc/init.d/firewall models the reload effect.
reload_firewall() {
	if is_test_root; then
		[ "${VPNM_TEST_FW4_RELOAD_FAIL:-0}" = 1 ] && return 1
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

# One fail-closed process/PID/lock check for every lifecycle path. Mode `all`
# refuses a live vpnmand or unknown-owner Xray; mode `xray` is the pre-stop check
# for a manifest-verified service, where the owned vpnmand may still be running
# and is stopped through its verified init script. Both modes share /proc, lock
# and PID inspection. Nothing is killed, adopted or unlinked.
process_safety_check() {
	local mode rc
	mode="$1"
	proc_inspection_ok || fail 5 "cannot inspect /proc for live processes; refusing without stopping anything"
	if is_test_root; then
		case "${VPNM_TEST_PIDOF_STATE:-ok}" in
			ok) ;;
			present) fail 5 "running vpnmand or unknown-owner Xray process detected; refusing without stopping it" ;;
			*) fail 5 "cannot inspect running processes: pidof unavailable or failed" ;;
		esac
		[ "$mode" = "all" ] && [ "${VPNM_TEST_ACTIVE:-0}" = "1" ] && fail 5 "тестовый активный процесс"
		[ "${VPNM_TEST_ORPHAN:-0}" = "1" ] && fail 5 "тестовый осиротевший Xray"
		lock_is_free || fail 5 "блокировка Xray удерживается или не может быть проверена"
		pidfile_state_check || fail 5 "PID-файл Xray указывает на живой или неоднозначный процесс"
		return 0
	fi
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
	pidfile_state_check || fail 5 "PID-файл Xray указывает на живой или неоднозначный процесс"
}

process_state_check() { process_safety_check all; }

# The PID file is diagnostics only, not proof of ownership. It must never name
# a live or ambiguous process during removal/install checks: invalid syntax,
# symlink, directory, leading zero or a live /proc entry all refuse. A stale PID
# file naming a dead process is harmless and does not by itself block removal.
pidfile_state_check() {
	local pidfile pid proc
	pidfile=$(pidfile_path)
	if [ -L "$pidfile" ] || { [ -e "$pidfile" ] && [ ! -f "$pidfile" ]; }; then
		return 1
	fi
	[ -e "$pidfile" ] || return 0
	proc_inspection_ok || return 1
	proc=$(proc_dir_path)
	pid=$(cat "$pidfile" 2>/dev/null) || return 1
	case "$pid" in
		''|0*|*[!0-9]*) return 1 ;;
	esac
	[ "${#pid}" -le 7 ] || return 1
	[ "$pid" -le 4194304 ] || return 1
	[ ! -d "$proc/$pid" ]
}

orphan_state_check() { process_safety_check xray; }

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
# обязаны быть предками одного из них, поэтому посторонний каталог недопустим.
# usr/bin/xray обязателен в производственной сборке с Task 140 (M-07).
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

# Path of the kernel mount table. The isolated test root may point at a fixture
# to model the target /proc/self/mountinfo entry format without real mounts.
mountinfo_path() {
	if is_test_root && [ -n "${VPNM_TEST_MOUNTINFO:-}" ]; then
		printf '%s' "$VPNM_TEST_MOUNTINFO"
	else
		printf '%s' /proc/self/mountinfo
	fi
}

# 0 — no mount point at or below $1; 1 — a mount point is present; 2 — cannot
# inspect. Bind mounts appear as separate mountinfo entries, so this check does
# not depend on device numbers or `find -xdev`. The mount point is field 5;
# octal escapes are decoded with POSIX printf %b. A malformed or unavailable
# mount table is UNKNOWN and must stop recursive cleanup.
tree_mount_state() {
	local root mi points mp decoded
	root="$1"
	case "$root" in
		/*) ;;
		*) return 2 ;;
	esac
	[ "$root" != "/" ] || return 1
	mi="$(mountinfo_path)"
	[ -r "$mi" ] || return 2
	points=$(awk '
		BEGIN { bad = 0 }
		NF < 10 || $1 !~ /^[0-9]+$/ || $2 !~ /^[0-9]+$/ || $3 !~ /^[0-9]+:[0-9]+$/ || substr($4, 1, 1) != "/" || substr($5, 1, 1) != "/" { bad = 1; next }
		{
			sep = 0
			for (i = 7; i <= NF; i++) if ($i == "-") { sep = i; break }
			if (!sep || sep == NF) { bad = 1; next }
			print $5
		}
		END { if (bad) exit 2 }
	' "$mi") || return 2
	printf '%s\n' "$points" | {
		while IFS= read -r mp; do
			[ -n "$mp" ] || continue
			decoded=$(printf '%b' "$mp") || exit 2
			if [ "$decoded" = "$root" ]; then
				exit 1
			fi
			case "$decoded" in
				"$root"/*) exit 1 ;;
			esac
		done
		exit 0
	}
	rc=$?
	case "$rc" in
		0) return 0 ;;
		1) return 1 ;;
		*) return 2 ;;
	esac
}

# Удаление строго внутри разрешённого корня без перехода по symlink.
# Возвращает 0, если корень удалён или отсутствовал; 8 при остатках,
# неожиданном типе объекта (fifo/socket/device) или mount point в дереве:
# такие объекты и смонтированные файловые системы не удаляются.
remove_tree() {
	local root list rc path mount_state
	root="$1"
	[ -e "$root" ] || [ -L "$root" ] || return 0
	if [ -L "$root" ]; then
		rm -f "$root" || return 8
		return 0
	fi
	[ -d "$root" ] || return 8
	tree_mount_state "$root"
	mount_state=$?
	case "$mount_state" in
		0) ;;
		1) printf 'vpnmanager: mount point at or below %s; refusing recursive cleanup\n' "$root" >&2; return 8 ;;
		*) printf 'vpnmanager: cannot inspect mount points for %s; refusing recursive cleanup\n' "$root" >&2; return 8 ;;
	esac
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

# --- Standard OpenWrt crond integration for log rotation (M-06) -------------
# The package and the Test Build installer own exactly one marked line in the
# system crontab. No project scheduler, daemon or timer exists. Every other
# line is preserved byte for byte, and the entry is never duplicated.
VPNM_CRON_MARKER='# vpnmanager-logrotate'
VPNM_CRON_LINE='0 4 * * * /usr/sbin/logrotate /etc/logrotate.d/vpnmanager >/dev/null 2>&1 # vpnmanager-logrotate'

crontab_path() { p "${VPNM_CRONTAB_PATH:-/etc/crontabs/root}"; }

# Validate the crontab location before an install changes any file. A symlink
# or non-regular crontab/directory is never adopted or repaired.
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

# Reload the standard cron service only when it is already running. The package
# never starts, stops, enables or disables a system service it does not own.
reload_cron_if_running() {
	local init
	init="$(p /etc/init.d/cron)"
	[ -x "$init" ] || return 0
	"$init" running >/dev/null 2>&1 || return 0
	"$init" reload >/dev/null 2>&1 || "$init" restart >/dev/null 2>&1 || true
}

# Add or repair the single VPN Manager rotation entry. Existing unrelated lines
# are preserved; duplicate owned lines are collapsed to one. The write is
# atomic inside the crontab directory and keeps mode 0600 / owner root.
ensure_logrotate_cron() {
	local path dir tmp line found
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
	if is_test_root && [ "${VPNM_TEST_CRON_REMOVE_FAIL:-0}" = 1 ]; then
		fail 8 "injected crontab cleanup failure"
	fi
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
