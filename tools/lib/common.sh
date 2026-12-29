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
# Diagnostic commands are run with their status preserved and their combined
# output captured for validation. Output is never treated as proof of absence
# unless the command exited successfully and every non-empty line matched the
# expected format. Diagnostic text is not printed (it is not needed and must
# never leak sensitive data); only the resource name and state are reported.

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

# inet vpnmanager table: list all tables and classify the exact owned name.
# `nft list table` returns a generic error both when the table is missing and
# when inspection fails, so it cannot distinguish ABSENT from UNKNOWN.
# Supported output (nftables 1.1.6 `do_list_tables`, OpenWrt 25.12.6): zero or
# more exact lines `table <family> <name>`. Any other non-empty line is UNKNOWN.
nft_table_state() {
	local out rc state
	if is_test_root; then
		policy_injected_state nft-table-inet-vpnmanager
		rc=$?
		[ "$rc" -ne 3 ] && return "$rc"
		[ -n "${VPNM_TEST_POLICY_BIN:-}" ] || return 1
	fi
	policy_cmd_available nft || return 2
	out=$(policy_cmd_run nft list tables 2>&1)
	rc=$?
	[ "$rc" -eq 0 ] || return 2
	state=$(printf '%s\n' "$out" | awk '
		BEGIN { found = 0; bad = 0 }
		/^[[:space:]]*$/ { next }
		{
			if ($0 == "table inet vpnmanager") found = 1
			if ($0 !~ /^table (ip|ip6|inet|arp|bridge|netdev) [A-Za-z0-9_.-]+$/) bad = 1
		}
		END { if (bad) print "bad"; else if (found) print "present"; else print "absent" }')
	case "$state" in
		present) return 0 ;;
		absent) return 1 ;;
		*) return 2 ;;
	esac
}

# Owned IPv4 policy rule: the rule whose lookup is routing table 1000.
# Supported output (iproute2 6.18.0 `print_rule`, OpenWrt 25.12.6): every
# non-empty line must be a complete rule in the emitted field order. A line is
# only classified after the whole output has been validated; malformed or
# truncated lines outside table 1000 still make the result UNKNOWN.
ip_rule_table_state() {
	local out rc state
	if is_test_root; then
		policy_injected_state ip-rule-table-1000
		rc=$?
		[ "$rc" -ne 3 ] && return "$rc"
		[ -n "${VPNM_TEST_POLICY_BIN:-}" ] || return 1
	fi
	policy_cmd_available ip || return 2
	out=$(policy_cmd_run ip -4 rule show 2>&1)
	rc=$?
	[ "$rc" -eq 0 ] || return 2
	state=$(printf '%s\n' "$out" | awk '
		function valid_value(s) { return s ~ /^[A-Za-z0-9_.:\/@%+-]+$/ }
		function valid_cidr(s, allow_all,    parts, n, octets, j) {
			if (allow_all && s == "all") return 1
			if (s == "0") return 1
			n = split(s, parts, "/")
			if (n > 2) return 0
			if (n == 2) {
				if (parts[2] !~ /^[0-9]+$/) return 0
				if ((parts[2] + 0) > 32) return 0
			}
			if (parts[1] == "0") return 1
			if (parts[1] !~ /^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$/) return 0
			split(parts[1], octets, ".")
			for (j = 1; j <= 4; j++) if ((octets[j] + 0) > 255) return 0
			return 1
		}
		function valid_ports(s) { return s ~ /^[0-9a-fA-Fx]+([-\/][0-9a-fA-Fx]+)?$/ }
		function valid_mark(s) { return s ~ /^(0x[0-9a-fA-F]+|0)(\/0x[0-9a-fA-F]+)?$/ }
		{
			line = $0
			if (line ~ /\r/) { bad = 1; next }
			if (line ~ /^[ \t]*$/) next
			if (line !~ /^[0-9]+:[ \t]+/) { bad = 1; next }
			sub(/^[0-9]+:[ \t]+/, "", line)
			sub(/[ \t]+$/, "", line)
			if (line == "") { bad = 1; next }
			n = split(line, t, /[ \t]+/)
			i = 1
			if (t[i] == "not") i++
			if (t[i] != "from") { bad = 1; next }
			i++
			if (i > n || !valid_cidr(t[i], 1)) { bad = 1; next }
			i++
			found_action = 0; found_1000 = 0
			if (i <= n && t[i] == "to") {
				i++
				if (i > n || !valid_cidr(t[i], 0)) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "tos") {
				i++
				if (i > n || !valid_value(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "fwmark") {
				i++
				if (i > n || !valid_mark(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "iif") {
				i++
				if (i > n || !valid_value(t[i])) { bad = 1; next }
				i++
				if (i <= n && t[i] == "[detached]") i++
			}
			if (i <= n && t[i] == "oif") {
				i++
				if (i > n || !valid_value(t[i])) { bad = 1; next }
				i++
				if (i <= n && t[i] == "[detached]") i++
			}
			if (i + 1 <= n && t[i] == "lookup" && t[i + 1] == "[l3mdev-table]") {
				found_action = 1
				i += 2
			}
			if (i <= n && t[i] == "uidrange") {
				i++
				if (i > n || t[i] !~ /^[0-9]+-[0-9]+$/) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "ipproto") {
				i++
				if (i > n || !valid_value(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "sport") {
				i++
				if (i > n || !valid_ports(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "dport") {
				i++
				if (i > n || !valid_ports(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "tun_id") {
				i++
				if (i > n || t[i] !~ /^[0-9]+$/) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "lookup") {
				i++
				if (i > n || (t[i] != "[l3mdev-table]" && !valid_value(t[i]))) { bad = 1; next }
				if (t[i] == "1000") found_1000 = 1
				found_action = 1
				i++
				if (i <= n && t[i] == "suppress_prefixlength") {
					i++
					if (i > n || t[i] !~ /^-?[0-9]+$/) { bad = 1; next }
					i++
				}
				if (i <= n && t[i] == "suppress_ifgroup") {
					i++
					if (i > n || !valid_value(t[i])) { bad = 1; next }
					i++
				}
			}
			if (i <= n && t[i] == "realms") {
				i++
				if (i > n || !valid_value(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n) {
				if (t[i] == "map-to") {
					i++
					if (i > n || !valid_value(t[i])) { bad = 1; next }
					found_action = 1
					i++
				} else if (t[i] == "masquerade" || t[i] == "nop" || t[i] == "blackhole" || t[i] == "unreachable" || t[i] == "prohibit") {
					found_action = 1
					i++
				} else if (t[i] == "goto") {
					i++
					if (i > n || t[i] !~ /^(none|[0-9]+)$/) { bad = 1; next }
					found_action = 1
					i++
					if (i <= n && t[i] == "[unresolved]") i++
				}
			}
			if (i <= n && t[i] == "proto") {
				i++
				if (i > n || !valid_value(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "dscp") {
				i++
				if (i > n || !valid_value(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "flowlabel") {
				i++
				if (i > n || !valid_value(t[i])) { bad = 1; next }
				i++
			}
			if (!found_action || i <= n) bad = 1
			else if (found_1000) found = 1
		}
		END { if (bad) print "bad"; else if (found) print "present"; else print "absent" }')
	case "$state" in
		present) return 0 ;;
		absent) return 1 ;;
		*) return 2 ;;
	esac
}

# Owned routing table 1000 contents. `ip -4 route show table 1000` cannot prove
# absence on the supported iproute2 6.18.0: a missing FIB table is reported as
# an error (and a non-zero exit) by the kernel dump, which would be UNKNOWN
# forever. `ip -4 route show table all` exits successfully and prints the full
# route dump; every line is validated and only an explicit `table 1000` entry
# is classified as PRESENT.
ip_route_table_state() {
	local out rc state
	if is_test_root; then
		policy_injected_state route-table-1000
		rc=$?
		[ "$rc" -ne 3 ] && return "$rc"
		[ -n "${VPNM_TEST_POLICY_BIN:-}" ] || return 1
	fi
	policy_cmd_available ip || return 2
	out=$(policy_cmd_run ip -4 route show table all 2>&1)
	rc=$?
	[ "$rc" -eq 0 ] || return 2
	state=$(printf '%s\n' "$out" | awk '
		function valid_token(s) { return s ~ /^[A-Za-z0-9_.:\/@%+-]+$/ }
		function valid_dst(s, allow_default,    parts, n, octets, j) {
			if (allow_default && s == "default") return 1
			n = split(s, parts, "/")
			if (n > 2) return 0
			if (n == 2) {
				if (parts[2] !~ /^[0-9]+$/) return 0
				if ((parts[2] + 0) > 32) return 0
			}
			if (parts[1] !~ /^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$/) return 0
			split(parts[1], octets, ".")
			for (j = 1; j <= 4; j++) if ((octets[j] + 0) > 255) return 0
			return 1
		}
		function is_type(s) {
			return s == "unicast" || s == "local" || s == "broadcast" || s == "anycast" || s == "multicast" || s == "blackhole" || s == "unreachable" || s == "prohibit" || s == "throw" || s == "nat"
		}
		function is_field(s) {
			return s == "via" || s == "dev" || s == "table" || s == "proto" || s == "scope" || s == "metric" || s == "src" || s == "pref" || s == "realm" || s == "mtu" || s == "advmss" || s == "hoplimit" || s == "initcwnd" || s == "initrwnd" || s == "cwnd" || s == "rto_min" || s == "quickack" || s == "congctl" || s == "features" || s == "weight" || s == "expires" || s == "type" || s == "rtt" || s == "rttvar" || s == "window" || s == "ssthresh" || s == "mark" || s == "tos" || s == "dsfield" || s == "encap" || s == "nhid" || s == "from" || s == "groups"
		}
		function is_flag(s) {
			return s == "onlink" || s == "linkdown" || s == "offload" || s == "trap" || s == "pervasive" || s == "dead" || s == "notify"
		}
		{
			line = $0
			if (line ~ /\r/) { bad = 1; next }
			if (line ~ /^[ \t]*$/) next
			leading = (line ~ /^[ \t]/) ? 1 : 0
			sub(/^[ \t]+/, "", line)
			sub(/[ \t]+$/, "", line)
			if (line == "") { bad = 1; next }
			n = split(line, t, /[ \t]+/)
			found_1000 = 0; saw_field = 0; no_field_ok = 0
			i = 1
			if (t[i] == "nexthop") {
				if (!leading) { bad = 1; next }
				i++
				if (i > n) { bad = 1; next }
			} else {
				if (leading) { bad = 1; next }
				if (is_type(t[i])) {
					if (t[i] == "blackhole" || t[i] == "unreachable" || t[i] == "prohibit" || t[i] == "throw") no_field_ok = 1
					i++
					if (i > n || !valid_dst(t[i], 1)) { bad = 1; next }
					i++
				} else {
					if (!valid_dst(t[i], 1)) { bad = 1; next }
					i++
				}
			}
			while (i <= n) {
				if (!valid_token(t[i])) { bad = 1; break }
				if (is_field(t[i])) {
					saw_field = 1
					if (t[i] == "table" && i + 1 <= n && t[i + 1] == "1000") found_1000 = 1
					i++
					if (i > n || !valid_token(t[i])) { bad = 1; break }
					i++
				} else if (t[i] == "nexthop") {
					if (i == n) { bad = 1; break }
					i++
				} else if (is_flag(t[i])) {
					i++
				} else {
					bad = 1; break
				}
			}
			if (!bad && !saw_field && !no_field_ok) bad = 1
			if (!bad && found_1000) found = 1
		}
		END { if (bad) print "bad"; else if (found) print "present"; else print "absent" }')
	case "$state" in
		present) return 0 ;;
		absent) return 1 ;;
		*) return 2 ;;
	esac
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
# 2 UNKNOWN. Supported output (nftables 1.1.6 `do_list_chain`, OpenWrt
# 25.12.6): one complete `table inet fw4 { ... }` block with one complete
# `chain input { ... }` block. The full output is validated (balanced braces
# outside quoted strings, correct nesting, no trailing data) before a missing
# admission rule can be treated as conclusive absence.
fw4_admission_loaded() {
	local out rc valid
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
	out=$(policy_cmd_run nft list chain inet fw4 input 2>&1)
	rc=$?
	[ "$rc" -eq 0 ] || return 2
	valid=$(printf '%s\n' "$out" | awk '
		BEGIN { depth = 0; table = 0; chain = 0; chain_closed = 0; table_closed = 0; bad = 0 }
		{
			line = $0
			if (line ~ /\r/) { bad = 1; next }
			trim = line
			sub(/^[ \t]+/, "", trim)
			sub(/[ \t]+$/, "", trim)
			if (trim == "") next
			if (bad) next
			if (!table) {
				if (trim != "table inet fw4 {") { bad = 1; next }
				table = 1
			} else if (depth == 1) {
				if (!chain) {
					if (trim == "chain input {") chain = 1
					else if (trim ~ /^comment ".*"$/) { }
					else if (trim == "}") table_closed = 1
					else { bad = 1; next }
				} else if (!chain_closed) { bad = 1; next }
				else if (trim == "}") table_closed = 1
				else { bad = 1; next }
			} else if (depth == 2) {
				if (!chain || chain_closed) { bad = 1; next }
				if (trim == "}") chain_closed = 1
			} else if (depth > 2) {
				if (!chain || chain_closed) { bad = 1; next }
			} else {
				bad = 1
				next
			}
			q = 0
			len = length(line)
			for (i = 1; i <= len; i++) {
				c = substr(line, i, 1)
				if (q) {
					if (c == "\\") { i++; continue }
					if (c == "\"") q = 0
				} else if (c == "\"") q = 1
				else if (c == "{") depth++
				else if (c == "}") { depth--; if (depth < 0) bad = 1 }
			}
			if (q) bad = 1
			if (trim == "table inet fw4 {" && depth != 1) bad = 1
			if (trim == "chain input {" && depth != 2) bad = 1
			if (!table && depth != 0) bad = 1
			if (table && !chain && depth != 1) bad = 1
			if (chain && !chain_closed && depth < 2) bad = 1
			if (chain_closed && !table_closed && depth != 1) bad = 1
			if (table_closed && depth != 0) bad = 1
		}
		END {
			if (!bad && table && chain && chain_closed && table_closed && depth == 0) print "ok"
		}')
	[ "$valid" = "ok" ] || return 2
	case "$out" in
		*'comment "vpnmanager:tproxy-input"'*) return 0 ;;
	esac
	return 1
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

# Remover preflight contract when the manifest is absent and all managed roots
# are already absent. A clean state may only be reported after every owned
# dynamic resource, the fw4 admission rule and the owned firewall include are
# conclusively proved absent. Behavior is read-only; callers decide whether
# crontab cleanup or dry-run reporting follows.
require_clean_no_manifest_removal_state() {
	local policy_state admission_state include
	verify_no_policy_residuals
	policy_state=$?
	[ "$policy_state" -eq 0 ] || fail 8 "owned Policy Manager resources remain or cannot be inspected without a manifest; removal refuses without broad cleanup"
	fw4_admission_loaded
	admission_state=$?
	case "$admission_state" in
		0) fail 8 "owned fw4 admission rule is loaded without a manifest; removal refuses without adopting or deleting it" ;;
		1) ;;
		*) fail 8 "cannot inspect the owned fw4 admission rule without a manifest; removal refuses (state unknown)" ;;
	esac
	include=$(p /usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft)
	if [ -e "$include" ] || [ -L "$include" ]; then
		fail 8 "owned fw4 admission include remains without a manifest; removal refuses without adopting or deleting it"
	fi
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
