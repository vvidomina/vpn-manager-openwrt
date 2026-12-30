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
		function strip0(s) { sub(/^0+/, "", s); return s == "" ? "0" : s }
		function dec_le(s, max,   t) {
			if (s !~ /^[0-9]+$/) return 0
			t = strip0(s)
			if (length(t) != length(max)) return length(t) < length(max)
			return (t "") <= (max "")
		}
		function dec_le_pair(a, b,   x, y) {
			if (a !~ /^[0-9]+$/ || b !~ /^[0-9]+$/) return 0
			x = strip0(a); y = strip0(b)
			if (length(x) != length(y)) return length(x) < length(y)
			return (x "") <= (y "")
		}
		function hex_val(s,   i, c, v, d) {
			v = 0
			for (i = 1; i <= length(s); i++) {
				c = substr(s, i, 1)
				d = index("0123456789abcdef", c) - 1
				if (d < 0) return -1
				v = v * 16 + d
			}
			return v
		}
		function valid_hex(s, max,   v) {
			if (s == "0") return 1
			if (s !~ /^0x[1-9a-f][0-9a-f]*$/) return 0
			v = hex_val(substr(s, 3))
			return v >= 0 && v <= max
		}
		function valid_ipv4(s,   a, n, j, o) {
			n = split(s, a, ".")
			if (n != 4) return 0
			for (j = 1; j <= 4; j++) {
				o = a[j]
				if (o !~ /^[0-9]+$/ || length(o) > 3) return 0
				if (length(o) > 1 && substr(o, 1, 1) == "0") return 0
				if (o + 0 > 255) return 0
			}
			return 1
		}
		function valid_cidr(s, allow_all,   a, n) {
			if (allow_all && s == "all") return 1
			if (s == "0") return 1
			n = split(s, a, "/")
			if (n > 2) return 0
			if (n == 1) return valid_ipv4(a[1])
			if (a[2] !~ /^[0-9]+$/ || length(a[2]) > 2) return 0
			if (length(a[2]) > 1 && substr(a[2], 1, 1) == "0") return 0
			if (a[2] + 0 > 32) return 0
			return valid_ipv4(a[1])
		}
		function valid_tos(s) {
			if (s ~ /^0x[0-9a-f][0-9a-f]$/) return 1
			return index(" default AF11 AF12 AF13 AF21 AF22 AF23 AF31 AF32 AF33 AF41 AF42 AF43 CS1 CS2 CS3 CS4 CS5 CS6 CS7 EF ", " " s " ") > 0
		}
		function valid_mark(s,   a, n) {
			n = split(s, a, "/")
			if (n < 1 || n > 2) return 0
			if (!valid_hex(a[1], 4294967295)) return 0
			if (n == 2 && !valid_hex(a[2], 4294967295)) return 0
			return 1
		}
		function valid_ifname(s) { return length(s) >= 1 && length(s) <= 15 && s ~ /^[A-Za-z0-9_.:@+-]+$/ }
		function valid_table(s) { return index(" unspec local main default prelocal ", " " s " ") > 0 || dec_le(s, "4294967295") }
		function valid_port_token(s,   a, n) {
			if (s ~ /^[0-9]+$/) return dec_le(s, "65535")
			n = split(s, a, "-")
			if (n == 2) return dec_le(a[1], "65535") && dec_le(a[2], "65535") && dec_le_pair(a[1], a[2])
			n = split(s, a, "/")
			if (n == 2) return valid_hex(a[1], 65535) && valid_hex(a[2], 65535)
			return 0
		}
		function valid_proto_name(s) {
			return index(" unspec redirect kernel boot static gated ra mrt zebra bird dnrouted xorp ntk dhcp babel keepalived bgp isis ospf rip eigrp ovn openr ", " " s " ") > 0
		}
		function valid_rtproto(s) { return valid_proto_name(s) || dec_le(s, "255") }
		function valid_ipproto(s,   n) {
			if (index(" ip icmp igmp ggp ipencap st tcp egp igp pup udp hmp xns-idp rdp iso-tp4 dccp xtp ddp idpr-cmtp ipv6 ipv6-route ipv6-frag idrp rsvp gre esp ah skip ipv6-icmp ipv6-nonxt ipv6-opts rspf vmtp eigrp ospf ax.25 ipip etherip encap pim ipcomp vrrp l2tp isis sctp fc ", " " s " ") > 0) return 1
			if (s ~ /^ipproto-[0-9]+$/) {
				n = substr(s, 9)
				return dec_le(n, "255")
			}
			return dec_le(s, "255")
		}
		function valid_uidrange(s,   a, n) {
			n = split(s, a, "-")
			if (n != 2) return 0
			return dec_le(a[1], "4294967295") && dec_le(a[2], "4294967295") && dec_le_pair(a[1], a[2])
		}
		function valid_realms(s,   a, n, j) {
			n = split(s, a, "/")
			if (n < 1 || n > 2) return 0
			for (j = 1; j <= n; j++) if (!dec_le(a[j], "65535")) return 0
			return 1
		}
		function valid_dscp(s,   a, n) {
			n = split(s, a, "/")
			if (n < 1 || n > 2) return 0
			if (n == 2) return valid_hex(a[1], 63) && valid_hex(a[2], 63)
			if (index(" default AF11 AF12 AF13 AF21 AF22 AF23 AF31 AF32 AF33 AF41 AF42 AF43 CS1 CS2 CS3 CS4 CS5 CS6 CS7 EF ", " " a[1] " ") > 0) return 1
			return dec_le(a[1], "63") || valid_hex(a[1], 63)
		}
		function valid_flowlabel(s,   a, n) {
			n = split(s, a, "/")
			if (n < 1 || n > 2) return 0
			if (!valid_hex(a[1], 1048575)) return 0
			if (n == 2 && !valid_hex(a[2], 1048575)) return 0
			return 1
		}
		{
			line = $0
			if (line ~ /\r/) { bad = 1; next }
			if (line ~ /^[ \t]*$/) next
			if (line !~ /^[0-9]+:[ \t]+/) { bad = 1; next }
			prio = line
			sub(/:.*/, "", prio)
			if (!dec_le(prio, "4294967295")) { bad = 1; next }
			sub(/^[0-9]+:[ \t]+/, "", line)
			sub(/[ \t]+$/, "", line)
			if (line == "") { bad = 1; next }
			n = split(line, t, /[ \t]+/)
			i = 1
			if (t[i] == "not") i++
			if (i > n || t[i] != "from") { bad = 1; next }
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
				if (i > n || !valid_tos(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "fwmark") {
				i++
				if (i > n || !valid_mark(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "iif") {
				i++
				if (i > n || !valid_ifname(t[i])) { bad = 1; next }
				i++
				if (i <= n && t[i] == "[detached]") i++
			}
			if (i <= n && t[i] == "oif") {
				i++
				if (i > n || !valid_ifname(t[i])) { bad = 1; next }
				i++
				if (i <= n && t[i] == "[detached]") i++
			}
			if (i + 1 <= n && t[i] == "lookup" && t[i + 1] == "[l3mdev-table]") {
				found_action = 1
				i += 2
			}
			if (i <= n && t[i] == "uidrange") {
				i++
				if (i > n || !valid_uidrange(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "ipproto") {
				i++
				if (i > n || !valid_ipproto(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "sport") {
				i++
				if (i > n || !valid_port_token(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "dport") {
				i++
				if (i > n || !valid_port_token(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "tun_id") {
				i++
				if (i > n || !dec_le(t[i], "18446744073709551615")) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "lookup") {
				i++
				if (i > n || !valid_table(t[i])) { bad = 1; next }
				if (t[i] == "1000") found_1000 = 1
				found_action = 1
				i++
				if (i <= n && t[i] == "suppress_prefixlength") {
					i++
					if (i > n || !dec_le(t[i], "32")) { bad = 1; next }
					i++
				}
				if (i <= n && t[i] == "suppress_ifgroup") {
					i++
					if (i > n || !dec_le(t[i], "2147483647")) { bad = 1; next }
					i++
				}
			}
			if (i <= n && t[i] == "realms") {
				i++
				if (i > n || !valid_realms(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n) {
				if (t[i] == "map-to") {
					i++
					if (i > n || !valid_ipv4(t[i])) { bad = 1; next }
					found_action = 1
					i++
				} else if (t[i] == "masquerade" || t[i] == "nop" || t[i] == "blackhole" || t[i] == "unreachable" || t[i] == "prohibit") {
					found_action = 1
					i++
				} else if (t[i] == "goto") {
					i++
					if (i > n || (t[i] != "none" && !dec_le(t[i], "4294967295"))) { bad = 1; next }
					found_action = 1
					i++
					if (i <= n && t[i] == "[unresolved]") i++
				}
			}
			if (i <= n && t[i] == "proto") {
				i++
				if (i > n || !valid_rtproto(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "dscp") {
				i++
				if (i > n || !valid_dscp(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "flowlabel") {
				i++
				if (i > n || !valid_flowlabel(t[i])) { bad = 1; next }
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
		function strip0(s) { sub(/^0+/, "", s); return s == "" ? "0" : s }
		function dec_le(s, max,   t) {
			if (s !~ /^[0-9]+$/) return 0
			t = strip0(s)
			if (length(t) != length(max)) return length(t) < length(max)
			return (t "") <= (max "")
		}
		function hex_val(s,   i, c, v, d) {
			v = 0
			for (i = 1; i <= length(s); i++) {
				c = substr(s, i, 1)
				d = index("0123456789abcdef", c) - 1
				if (d < 0) return -1
				v = v * 16 + d
			}
			return v
		}
		function valid_hex(s, max,   v) {
			if (s == "0") return 1
			if (s !~ /^0x[1-9a-f][0-9a-f]*$/) return 0
			v = hex_val(substr(s, 3))
			return v >= 0 && v <= max
		}
		function valid_ipv4(s,   a, n, j, o) {
			n = split(s, a, ".")
			if (n != 4) return 0
			for (j = 1; j <= 4; j++) {
				o = a[j]
				if (o !~ /^[0-9]+$/ || length(o) > 3) return 0
				if (length(o) > 1 && substr(o, 1, 1) == "0") return 0
				if (o + 0 > 255) return 0
			}
			return 1
		}
		function valid_ipv6(s,   a, p) {
			a = s
			if (index(a, "%") > 0) {
				p = index(a, "%")
				if (!valid_ifname(substr(a, p + 1))) return 0
				a = substr(a, 1, p - 1)
			}
			return a ~ /^[0-9a-fA-F:]+$/ && index(a, ":") > 0
		}
		function valid_dst(s,   a, n) {
			if (s == "default") return 1
			if (s ~ /^0\/[0-9]+$/) {
				n = substr(s, 3)
				return dec_le(n, "32") && n + 0 > 0
			}
			n = split(s, a, "/")
			if (n > 2) return 0
			if (n == 1) return valid_ipv4(a[1])
			if (a[2] !~ /^[0-9]+$/ || length(a[2]) > 2) return 0
			if (length(a[2]) > 1 && substr(a[2], 1, 1) == "0") return 0
			if (a[2] + 0 > 32) return 0
			return valid_ipv4(a[1])
		}
		function is_type(s) {
			return index(" none unicast local broadcast anycast multicast blackhole unreachable prohibit throw nat xresolve ", " " s " ") > 0 || dec_le(s, "255")
		}
		function valid_scope(s) { return index(" global nowhere host link site ", " " s " ") > 0 || dec_le(s, "255") }
		function valid_rtproto(s) {
			return index(" unspec redirect kernel boot static gated ra mrt zebra bird dnrouted xorp ntk dhcp babel keepalived bgp isis ospf rip eigrp ovn openr ", " " s " ") > 0 || dec_le(s, "255")
		}
		function valid_table(s) { return index(" unspec local main default prelocal ", " " s " ") > 0 || dec_le(s, "4294967295") }
		function valid_ifname(s) { return length(s) >= 1 && length(s) <= 15 && s ~ /^[A-Za-z0-9_.:@+-]+$/ }
		function valid_tos(s) {
			if (s ~ /^0x[0-9a-f][0-9a-f]$/) return 1
			return index(" default AF11 AF12 AF13 AF21 AF22 AF23 AF31 AF32 AF33 AF41 AF42 AF43 CS1 CS2 CS3 CS4 CS5 CS6 CS7 EF ", " " s " ") > 0
		}
		function flag_rank(s) {
			return index(" dead onlink pervasive offload trap notify linkdown unresolved rt_offload rt_trap rt_offload_failed ", " " s " ")
		}
		function valid_mark(s,   v) {
			if (s ~ /^[0-9]+$/) return dec_le(s, "15") && s + 0 > 0
			if (s !~ /^0x/) return 0
			v = valid_hex(s, 4294967295) ? hex_val(substr(s, 3)) : -1
			return v >= 16
		}
		function valid_realms(s, keyword,   a, n, j) {
			n = split(s, a, "/")
			if (n < 1 || n > 2) return 0
			if (keyword == "realm" && n != 1) return 0
			for (j = 1; j <= n; j++) if (!dec_le(a[j], "65535")) return 0
			return 1
		}
		function metric_index(s) {
			switch (s) {
			case "mtu": return 2
			case "window": return 3
			case "rtt": return 4
			case "rttvar": return 5
			case "ssthresh": return 6
			case "cwnd": return 7
			case "advmss": return 8
			case "reordering": return 9
			case "hoplimit": return 10
			case "initcwnd": return 11
			case "features": return 12
			case "rto_min": return 13
			case "initrwnd": return 14
			case "quickack": return 15
			case "congctl": return 16
			case "fastopen_no_cookie": return 17
			default: return 0
			}
		}
		function valid_metric(name, s) {
			if (name == "rtt" || name == "rttvar" || name == "rto_min") {
				return s ~ /^[0-9]+ms$/ || s ~ /^[0-9]+([.][0-9]+)?([eE][+-]?[0-9]+)?s$/
			}
			if (name == "hoplimit") return dec_le(s, "255")
			if (name == "quickack" || name == "fastopen_no_cookie") return s == "0" || s == "1"
			if (name == "congctl") return s ~ /^[A-Za-z0-9_]+$/
			return dec_le(s, "4294967295")
		}
		function valid_pref(s) { return s == "low" || s == "medium" || s == "high" || dec_le(s, "255") }
		function parse_via(idx, n, arr,   fam) {
			idx++
			if (idx > n) return 0
			if (arr[idx] == "inet" || arr[idx] == "inet6") {
				fam = arr[idx]; idx++
				if (idx > n) return 0
				if (fam == "inet" && !valid_ipv4(arr[idx])) return 0
				if (fam == "inet6" && !valid_ipv6(arr[idx])) return 0
				return idx + 1
			}
			if (!valid_ipv4(arr[idx])) return 0
			return idx + 1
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
			found_1000 = 0
			i = 1
			if (t[1] == "nexthop") {
				if (!leading) { bad = 1; next }
				i = 2
				if (i <= n && t[i] == "as" && i + 1 <= n && t[i + 1] == "to") {
					i += 2
					if (i > n || !valid_ipv4(t[i])) { bad = 1; next }
					i++
				}
				if (i <= n && t[i] == "via") {
					j = parse_via(i, n, t)
					if (!j) { bad = 1; next }
					i = j
				}
				if (i <= n && t[i] == "realms") {
					i++
					if (i > n || !valid_realms(t[i], "realms")) { bad = 1; next }
					i++
				}
				if (i <= n && t[i] == "dev") {
					i++
					if (i > n || !valid_ifname(t[i])) { bad = 1; next }
					i++
				}
				if (i <= n && t[i] == "weight") {
					i++
					if (i > n || !dec_le(t[i], "256") || t[i] + 0 < 1) { bad = 1; next }
					i++
				}
				last_rank = 0
				while (i <= n) {
					rank = flag_rank(t[i])
					if (!rank || rank <= last_rank) { bad = 1; break }
					last_rank = rank; i++
				}
				if (bad || i <= n) { bad = 1; next }
				next
			}
			if (leading) { bad = 1; next }
			if (is_type(t[i])) {
				i++
				if (i > n || !valid_dst(t[i])) { bad = 1; next }
				i++
			} else {
				if (!valid_dst(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "from") {
				i++
				if (i > n || t[i] == "default" || !valid_dst(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "nhid") {
				i++
				if (i > n || !dec_le(t[i], "4294967295")) { bad = 1; next }
				i++
			}
			if (i + 1 <= n && t[i] == "as" && t[i + 1] == "to") {
				i += 2
				if (i > n || !valid_ipv4(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "tos") {
				i++
				if (i > n || !valid_tos(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "via") {
				j = parse_via(i, n, t)
				if (!j) { bad = 1; next }
				i = j
			}
			if (i <= n && t[i] == "dev") {
				i++
				if (i > n || !valid_ifname(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "table") {
				i++
				if (i > n || !valid_table(t[i])) { bad = 1; next }
				if (t[i] == "1000") found_1000 = 1
				i++
			}
			if (i <= n && t[i] == "proto") {
				i++
				if (i > n || !valid_rtproto(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "scope") {
				i++
				if (i > n || !valid_scope(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "src") {
				i++
				if (i > n || !valid_ipv4(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "metric") {
				i++
				if (i > n || !dec_le(t[i], "4294967295")) { bad = 1; next }
				i++
			}
			last_rank = 0
			while (i <= n && flag_rank(t[i])) {
				rank = flag_rank(t[i])
				if (rank <= last_rank) { bad = 1; break }
				last_rank = rank; i++
			}
			if (bad) next
			if (i <= n && t[i] == "mark") {
				i++
				if (i > n || !valid_mark(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && (t[i] == "realm" || t[i] == "realms")) {
				keyword = t[i]; i++
				if (i > n || !valid_realms(t[i], keyword)) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "uid") {
				i++
				if (i > n || !dec_le(t[i], "4294967295")) { bad = 1; next }
				i++
			}
			last_metric = 0
			while (i <= n) {
				name = t[i]
				if (name == "features") {
					if (12 <= last_metric) { bad = 1; break }
					last_metric = 12; i++
					if (i <= n && t[i] == "lock") i++
					saw = 0
					while (i <= n && (t[i] == "ecn" || t[i] == "tcp_usec_ts" || t[i] ~ /^0x/)) {
						if (t[i] ~ /^0x/ && !valid_hex(t[i], 4294967295)) { bad = 1; break }
						saw = 1; i++
					}
					if (bad || !saw) { bad = 1; break }
					continue
				}
				if (name == "metric") {
					i++
					if (i > n || !dec_le(t[i], "255") || t[i] + 0 < 1) { bad = 1; break }
					mid = t[i] + 0
					if (mid <= last_metric) { bad = 1; break }
					last_metric = mid; i++
					if (i <= n && t[i] == "lock") i++
					if (i > n || !dec_le(t[i], "4294967295")) { bad = 1; break }
					i++; continue
				}
				mid = metric_index(name)
				if (!mid) break
				if (mid <= last_metric) { bad = 1; break }
				last_metric = mid; i++
				if (i <= n && t[i] == "lock") i++
				if (i > n || !valid_metric(name, t[i])) { bad = 1; break }
				i++
			}
			if (bad) next
			if (i <= n && t[i] == "iif") {
				i++
				if (i > n || !valid_ifname(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "pref") {
				i++
				if (i > n || !valid_pref(t[i])) { bad = 1; next }
				i++
			}
			if (i <= n && t[i] == "ttl-propogate") {
				i++
				if (i > n || (t[i] != "enabled" && t[i] != "disabled")) { bad = 1; next }
				i++
			}
			if (i <= n) { bad = 1; next }
			if (found_1000) found = 1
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
# 2 UNKNOWN. OpenWrt 25.12.6 firewall4 depends on nftables-json, so
# `nft -j list chain inet fw4 input` is the exact supported machine-readable
# form (nftables 1.1.6 `do_list_chain_json`): one metainfo object, one complete
# `chain` object, then zero or more complete `rule` objects, all inside the
# top-level `nftables` array. The complete JSON document and this schema are
# validated before classification; malformed JSON, duplicate keys, wrong order,
# trailing data, unknown object types or unknown rule statements are UNKNOWN.
# The owned rule is identified only by the exact rule-level `comment` field,
# never by marker text inside an unrelated string or statement.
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
	out=$(policy_cmd_run nft -j list chain inet fw4 input 2>&1)
	rc=$?
	[ "$rc" -eq 0 ] || return 2
	valid=$(printf '%s\n' "$out" | awk '
		BEGIN { SEP = "\034"; P = 1; L = 0; BAD = 0 }
		function mark_bad() { BAD = 1 }
		function skipws(   c) {
			while (P <= L) {
				c = substr(S, P, 1)
				if (c == " " || c == "\t" || c == "\n" || c == "\r") P++
				else break
			}
		}
		function pstring(   c, e, h) {
			STR = ""
			if (substr(S, P, 1) != "\"") { mark_bad(); return }
			P++
			while (P <= L) {
				c = substr(S, P, 1); P++
				if (c == "\"") return
				if (c == "\t" || c == "\r" || c == "\n") { mark_bad(); return }
				if (c == "\\") {
					if (P > L) { mark_bad(); return }
					e = substr(S, P, 1); P++
					if (e == "\"" || e == "\\" || e == "/" || e == "b" || e == "f" || e == "n" || e == "r" || e == "t") {
						STR = STR "\\" e
					} else if (e == "u") {
						h = substr(S, P, 4)
						if (h !~ /^[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]$/) { mark_bad(); return }
						P += 4
						STR = STR "?"
					} else { mark_bad(); return }
				} else {
					STR = STR c
				}
			}
			mark_bad()
		}
		function pnumber(   rest) {
			rest = substr(S, P)
			if (match(rest, /^-?(0|[1-9][0-9]*)([.][0-9]+)?([eE][+-]?[0-9]+)?/)) {
				NUM = substr(rest, 1, RLENGTH)
				P += RLENGTH
			} else mark_bad()
		}
		function addkey(path, key) {
			if (KCOUNT[path] == 0) KEYLIST[path] = key
			else KEYLIST[path] = KEYLIST[path] SEP key
			KCOUNT[path]++
		}
		function pvalue(path,   c, key, child, i) {
			if (BAD) return
			skipws()
			if (P > L) { mark_bad(); return }
			c = substr(S, P, 1)
			if (c == "{") {
				T[path] = "#obj"; P++; skipws()
				if (substr(S, P, 1) == "}") { P++; return }
				while (!BAD) {
					skipws()
					if (substr(S, P, 1) != "\"") { mark_bad(); return }
					pstring(); if (BAD) return
					key = STR
					child = path SEP key
					if (child in T) { mark_bad(); return }
					addkey(path, key)
					skipws()
					if (substr(S, P, 1) != ":") { mark_bad(); return }
					P++; skipws()
					pvalue(child); if (BAD) return
					skipws(); c = substr(S, P, 1)
					if (c == ",") { P++; continue }
					if (c == "}") { P++; return }
					mark_bad(); return
				}
			} else if (c == "[") {
				T[path] = "#arr"; P++; skipws()
				if (substr(S, P, 1) == "]") { P++; return }
				i = 0
				while (!BAD) {
					i++; child = path SEP i
					pvalue(child); if (BAD) return
					LEN[path] = i
					skipws(); c = substr(S, P, 1)
					if (c == ",") { P++; skipws(); continue }
					if (c == "]") { P++; return }
					mark_bad(); return
				}
			} else if (c == "\"") {
				pstring(); if (BAD) return
				T[path] = "#str"; V[path] = STR
			} else if (substr(S, P, 4) == "true") {
				T[path] = "#bool"; V[path] = "true"; P += 4
			} else if (substr(S, P, 5) == "false") {
				T[path] = "#bool"; V[path] = "false"; P += 5
			} else if (substr(S, P, 4) == "null") {
				T[path] = "#null"; V[path] = "null"; P += 4
			} else {
				pnumber(); if (BAD) return
				T[path] = "#num"; V[path] = NUM
			}
		}
		function is_int(path) { return T[path] == "#num" && V[path] ~ /^-?[0-9]+$/ }
		function keys_allowed(path, allowed,   a, n, i) {
			n = split(KEYLIST[path], a, SEP)
			for (i = 1; i <= n; i++)
				if (index(" " allowed " ", " " a[i] " ") == 0) return 0
			return 1
		}
		function is_string(path, value) { return T[path] == "#str" && V[path] == value }
		function valid_rule_array(ep,   j, e, el, k) {
			if (T[ep] != "#arr" || LEN[ep] < 1) return 0
			for (j = 1; j <= LEN[ep]; j++) {
				e = ep SEP j
				if (T[e] != "#obj" || KCOUNT[e] != 1) return 0
				split(KEYLIST[e], k, SEP)
				el = k[1]
				if (index(" match accept drop continue return jump goto queue reject counter quota limit log meta ct payload ip ip6 tcp udp udp-lite icmp icmpv6 sctp dccp th vlan arp bridge ether fib rt exthdr ipsec xfrm numgen hash symhash dynset lookup map vmap set concat prefix range <= >= != == < > & | ^ << >> + - * / % not and or typeof tproxy socket osf synproxy nat dup fwd notrack flow secmark ulog inner meter connlimit ct count ct helper ct timeout ct expectation tcp option dccp option ip option ip6 option sctp chunk raw last time mangle reset complete device tc ", " " el " ") == 0) return 0
			}
			return 1
		}
		function validate(   A, n, i, ep, p, cp, rp, r, epx, dp, j, el) {
			if (T["#"] != "#obj" || KCOUNT["#"] != 1) return 0
			A = "#" SEP "nftables"
			if (T[A] != "#arr" || LEN[A] < 2) return 0
			ep = A SEP 1
			if (T[ep] != "#obj" || KCOUNT[ep] != 1) return 0
			p = ep SEP "metainfo"
			if (T[p] != "#obj" || KCOUNT[p] != 3) return 0
			if (!keys_allowed(p, "version release_name json_schema_version")) return 0
			if (T[p SEP "version"] != "#str" || T[p SEP "release_name"] != "#str") return 0
			if (!is_int(p SEP "json_schema_version") || V[p SEP "json_schema_version"] != "1") return 0
			ep = A SEP 2
			if (T[ep] != "#obj" || KCOUNT[ep] != 1) return 0
			cp = ep SEP "chain"
			if (T[cp] != "#obj" || KCOUNT[cp] < 8) return 0
			if (!keys_allowed(cp, "family table name handle comment type hook prio policy dev")) return 0
			if (!is_string(cp SEP "family", "inet") || !is_string(cp SEP "table", "fw4") || !is_string(cp SEP "name", "input")) return 0
			if (!is_int(cp SEP "handle") || !is_int(cp SEP "prio")) return 0
			if (!is_string(cp SEP "type", "filter") || !is_string(cp SEP "hook", "input")) return 0
			if (!is_string(cp SEP "policy", "drop") && !is_string(cp SEP "policy", "accept")) return 0
			if ((cp SEP "comment") in T && T[cp SEP "comment"] != "#str") return 0
			if ((cp SEP "dev") in T) {
				dp = cp SEP "dev"
				if (T[dp] == "#str") { }
				else if (T[dp] == "#arr" && LEN[dp] >= 1) {
					for (j = 1; j <= LEN[dp]; j++) if (T[dp SEP j] != "#str") return 0
				} else return 0
			}
			for (i = 3; i <= LEN[A]; i++) {
				ep = A SEP i
				if (T[ep] != "#obj" || KCOUNT[ep] != 1) return 0
				rp = ep SEP "rule"
				if (T[rp] != "#obj") return 0
				if (!keys_allowed(rp, "family table chain handle comment expr")) return 0
				if (!is_string(rp SEP "family", "inet") || !is_string(rp SEP "table", "fw4") || !is_string(rp SEP "chain", "input")) return 0
				if (!is_int(rp SEP "handle")) return 0
				if (((rp SEP "comment") in T) && T[rp SEP "comment"] != "#str") return 0
				if (!((rp SEP "expr") in T) || !valid_rule_array(rp SEP "expr")) return 0
			}
			return 1
		}
		{
			if (NR == 1) S = $0
			else S = S "\n" $0
		}
		END {
			L = length(S)
			BAD = 0; P = 1
			pvalue("#")
			if (!BAD) {
				skipws()
				if (P <= L) mark_bad()
			}
			if (BAD || !validate()) { print "bad"; exit }
			A = "#" SEP "nftables"
			found = 0
			for (i = 3; i <= LEN[A]; i++) {
				rp = A SEP i SEP "rule"
				if (((rp SEP "comment") in T) && V[rp SEP "comment"] == "vpnmanager:tproxy-input") found = 1
			}
			print found ? "present" : "absent"
		}')
	case "$valid" in
		present) return 0 ;;
		absent) return 1 ;;
		*) return 2 ;;
	esac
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
	# A missing manifest and absent managed roots are not proof that no
	# daemon, child process, live PID or held kernel lock exists. This path is
	# read-only: it only inspects and refuses; it never stops or kills anything.
	process_state_check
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
	local rc
	if is_test_root; then
		proc_inspection_ok || fail 5 "cannot inspect /proc for live processes; refusing without stopping anything"
		case "${VPNM_TEST_PIDOF_STATE:-ok}" in
			ok) ;;
			present) fail 5 "running vpnmand or unknown-owner Xray process detected; refusing without stopping it" ;;
			*) fail 5 "cannot inspect running processes: pidof unavailable or failed" ;;
		esac
		[ "${VPNM_TEST_ACTIVE:-0}" = "1" ] && fail 5 "тестовый активный процесс"
		[ "${VPNM_TEST_ORPHAN:-0}" = "1" ] && fail 5 "тестовый осиротевший Xray"
		lock_is_free || fail 5 "блокировка Xray удерживается или не может быть проверена"
		pidfile_state_check || fail 5 "PID-файл Xray указывает на живой или неоднозначный процесс"
		return 0
	fi
	proc_inspection_ok || fail 5 "cannot inspect /proc for live processes; refusing without stopping anything"
	command -v pidof >/dev/null 2>&1 || fail 5 "cannot inspect running processes: pidof unavailable"
	process_lookup_present vpnmand
	rc=$?
	case "$rc" in
		0) fail 5 "vpnmand уже запущен" ;;
		1) ;;
		*) fail 5 "cannot inspect running vpnmand processes" ;;
	esac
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

orphan_state_check() {
	local rc
	if is_test_root; then
		proc_inspection_ok || fail 5 "cannot inspect /proc for live processes; refusing without stopping anything"
		case "${VPNM_TEST_PIDOF_STATE:-ok}" in
			ok) ;;
			present) fail 5 "running Xray process detected; refusing without stopping it" ;;
			*) fail 5 "cannot inspect running processes: pidof unavailable or failed" ;;
		esac
		[ "${VPNM_TEST_ORPHAN:-0}" = "1" ] && fail 5 "тестовый осиротевший Xray"
		lock_is_free || fail 5 "блокировка Xray удерживается или не может быть проверена"
		pidfile_state_check || fail 5 "PID-файл Xray указывает на живой или неоднозначный процесс"
		return 0
	fi
	proc_inspection_ok || fail 5 "cannot inspect /proc for live processes; refusing without stopping anything"
	command -v pidof >/dev/null 2>&1 || fail 5 "cannot inspect running processes: pidof unavailable"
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
