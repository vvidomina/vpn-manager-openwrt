#!/bin/sh
# Shared safety primitives for the Test Build lifecycle scripts.
# POSIX sh / BusyBox ash compatible. No APK, UCI or firewall activation here.
# VPNM_TEST_* variables are test-only hooks for an isolated root.

LC_ALL=C
export LC_ALL

ROOT="${VPNM_TEST_ROOT:-}"
TEST_ROOT="$ROOT"

rp() { printf '%s%s' "$ROOT" "$1"; }
is_test_root() { [ -n "$TEST_ROOT" ]; }

log() { printf 'vpnmanager-test: %s\n' "$*"; }
warn() { printf 'vpnmanager-test: WARN: %s\n' "$*" >&2; }
die() {
	code="$1"
	shift
	printf 'vpnmanager-test: ERROR: %s\n' "$*" >&2
	exit "$code"
}

require_root() {
	is_test_root || [ "$(id -u)" = 0 ] || die 3 "root is required"
}

require_commands() {
	for cmd in "$@"; do
		command -v "$cmd" >/dev/null 2>&1 || die 3 "required utility is missing: $cmd"
	done
}

path_exists() { [ -e "$1" ] || [ -L "$1" ]; }
is_real_dir() { [ -d "$1" ] && [ ! -L "$1" ]; }
is_regular() { [ -f "$1" ] && [ ! -L "$1" ]; }
file_hash() { sha256sum "$1" | awk '{print $1}'; }

rows() { wc -l < "$1" | tr -d ' '; }

# Absolute logical path without traversal, duplicate slashes or control chars.
logical_path_valid() {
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

# Known system symlinks on OpenWrt. All other parent symlinks are refused.
# /var -> tmp is the standard relative link; its parent is /, so it maps to /tmp.
system_symlink_allowed() {
	case "$1:$2" in
		/var:/tmp|/var:tmp) return 0 ;;
		/var/run:/tmp/run) return 0 ;;
	esac
	return 1
}

# Return 0 when no parent component of the logical absolute path is a symlink,
# except the approved OpenWrt /var and /var/run system links.
path_parents_safe() {
	_pps_cur="$1"
	while :; do
		_pps_parent=${_pps_cur%/*}
		[ -n "$_pps_parent" ] || _pps_parent=/
		[ "$_pps_parent" = "$_pps_cur" ] && break
		[ "$_pps_parent" = "/" ] && break
		_pps_full="$(rp "$_pps_parent")"
		if [ -L "$_pps_full" ]; then
			_pps_target=$(readlink "$_pps_full" 2>/dev/null) || return 1
			system_symlink_allowed "$_pps_parent" "$_pps_target" || return 1
		fi
		_pps_cur="$_pps_parent"
	done
	return 0
}

# Numeric owner uid of an existing real path; nonzero return when unknown.
# OpenWrt 25.12.6 on AX3000T may lack stat, so ls -lnd is the fallback.
path_uid() {
	if is_test_root; then
		_pu_injected="${VPNM_TEST_ROOT_UID:-0}"
		case "$_pu_injected" in
			''|*[!0-9]*) return 1 ;;
		esac
		printf '%s\n' "$_pu_injected"
		return 0
	fi
	_pu_path="$1"
	_pu_uid=""
	_pu_status=1
	if command -v stat >/dev/null 2>&1; then
		_pu_uid=$(stat -c '%u' "$_pu_path" 2>/dev/null)
		_pu_status=$?
		if [ "$_pu_status" -ne 0 ]; then
			_pu_uid=$(stat -f '%u' "$_pu_path" 2>/dev/null)
			_pu_status=$?
		fi
	fi
	if [ "$_pu_status" -ne 0 ] || [ -z "$_pu_uid" ]; then
		_pu_out=$(ls -lnd "$_pu_path" 2>/dev/null) || return 1
		_pu_uid=$(printf '%s\n' "$_pu_out" | awk '{print $3}')
	fi
	case "$_pu_uid" in
		''|*[!0-9]*) return 1 ;;
	esac
	printf '%s\n' "$_pu_uid"
}

# ---------- Test Build payload allowlist (matches tools/build-test.sh) ----------

payload_sources() {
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

payload_source_allowed() {
	case "$1" in
		usr/bin/xray|usr/sbin/vpnmand|usr/libexec/vpnmanager/vpmtestctl|\
		etc/init.d/vpnmanager|etc/logrotate.d/vpnmanager|\
		usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft|\
		usr/share/vpnmanager/defaults/settings.json|lib/upgrade/keep.d/vpnmanager|\
		usr/share/rpcd/acl.d/luci-app-vpnmanager.json|\
		usr/share/luci/menu.d/luci-app-vpnmanager.json|\
		www/luci-static/resources/view/vpnmanager/overview.js|\
		www/luci-static/resources/view/vpnmanager/profiles.js|\
		www/luci-static/resources/view/vpnmanager/subscriptions.js|\
		www/luci-static/resources/view/vpnmanager/server.js|\
		www/luci-static/resources/view/vpnmanager/devices.js|\
		www/luci-static/resources/view/vpnmanager/logs.js|\
		www/luci-static/resources/view/vpnmanager/datetime.js) return 0 ;;
	esac
	return 1
}

payload_target_for() { printf '/%s' "$1"; }

payload_mode_for() {
	case "$1" in
		usr/bin/xray|usr/sbin/vpnmand|usr/libexec/vpnmanager/vpmtestctl|etc/init.d/vpnmanager)
			printf '0755' ;;
		*) printf '0644' ;;
	esac
}

# ---------- manifest access (vpmtestctl is the sole manifest parser) ----------

helper_ready() {
	[ -n "${HELPER:-}" ] && [ -x "$HELPER" ] && [ -f "$HELPER" ] && [ ! -L "$HELPER" ]
}

manifest_validate() {
	helper_ready || die 6 "manifest helper is unavailable: ${HELPER:-unset}"
	"$HELPER" validate-manifest "$1" >/dev/null 2>&1 || die 6 "manifest is invalid: $1"
}

manifest_get() {
	helper_ready || die 6 "manifest helper is unavailable"
	"$HELPER" get "$1" "$2" 2>/dev/null || die 6 "manifest field unavailable: $2"
}

manifest_files() {
	helper_ready || die 6 "manifest helper is unavailable"
	"$HELPER" files "$1" || die 6 "cannot read manifest files: $1"
}

manifest_dirs() {
	helper_ready || die 6 "manifest helper is unavailable"
	"$HELPER" dirs "$1" || die 6 "cannot read manifest directories: $1"
}

manifest_set_status() {
	helper_ready || return 1
	"$HELPER" set-status "$1" "$2" >/dev/null 2>&1
}

manifest_set_file_state() {
	helper_ready || return 1
	"$HELPER" set-file-state "$1" "$2" "$3" >/dev/null 2>&1
}

# Enforce status/file-state invariants that the helper schema permits but the
# approved lifecycle contract forbids for an installed build.
manifest_status_consistent() {
	m="$1"
	status=$(manifest_get "$m" status) || return 1
	files=$(manifest_files "$m") || return 1
	bad=0
	: > /dev/null
	while IFS='|' read -r path mode uid gid sha source state; do
		[ -n "$path" ] || continue
		case "$status:$state" in
			installed:pending|installed:removed|installed:installing)
				bad=1 ;;
			installing:preserved|installing:removed|\
			partial-install:preserved|partial-install:removed|\
			removing:pending|partial-remove:pending)
				bad=1 ;;
		esac
	done <<EOF
$files
EOF
	[ "$bad" -eq 0 ]
}

# ---------- APK ownership checks ----------

apk_available() { command -v apk >/dev/null 2>&1; }

# 0 installed, 1 absent, 2 unknown.
apk_package_state() {
	name="$1"
	if ! apk_available; then
		is_test_root && return 1
		return 2
	fi
	apk info -e "$name" >/dev/null 2>&1
	rc=$?
	[ "$rc" -eq 0 ] && return 0
	[ "$rc" -eq 1 ] && return 1
	return 2
}

# 0 owned by an APK, 1 not owned, 2 unknown.
# Uses prefixed variables so callers can safely keep their own path variables.
apk_owner_state() {
	_apk_path="$1"
	_apk_logical="$_apk_path"
	if is_test_root; then
		case "$_apk_path" in
			"$ROOT"/*) _apk_logical="/${_apk_path#"$ROOT"/}" ;;
		esac
		if [ -n "${VPNM_TEST_APK_OWNED:-}" ] && [ "$_apk_logical" = "$VPNM_TEST_APK_OWNED" ]; then
			return 0
		fi
		if [ -n "${VPNM_TEST_APK_UNKNOWN:-}" ] && [ "$_apk_logical" = "$VPNM_TEST_APK_UNKNOWN" ]; then
			return 2
		fi
	fi
	if ! apk_available; then
		is_test_root && return 1
		return 2
	fi
	_apk_out=$(apk info -W "$_apk_path" 2>/dev/null)
	_apk_rc=$?
	if [ "$_apk_rc" -eq 0 ] && [ -n "$_apk_out" ]; then
		return 0
	fi
	[ "$_apk_rc" -eq 1 ] && return 1
	return 2
}

reject_apk_packages() {
	apk_package_state vpnmanager
	rc=$?
	[ "$rc" -eq 1 ] || die 4 "APK vpnmanager is installed or its state is unknown; use the APK lifecycle"
	apk_package_state xray-core
	rc=$?
	[ "$rc" -eq 1 ] || die 4 "APK xray-core is installed or its state is unknown; refuse coexisting Test Build"
}

reject_apk_owned() {
	apk_owner_state "$1"
	rc=$?
	[ "$rc" -eq 1 ] || die 4 "path is APK-owned or ownership is unknown: $2"
}

# ---------- autostart links (the Test Build never creates or adopts them) ----------

rc_autostart_links() {
	rc_dir="$(rp /etc/rc.d)"
	if ! path_exists "$rc_dir"; then
		return 0
	fi
	if [ -L "$rc_dir" ] || [ ! -d "$rc_dir" ]; then
		return 2
	fi
	for link in "$rc_dir"/*; do
		[ -L "$link" ] || continue
		target=$(readlink "$link" 2>/dev/null) || return 2
		case "$target" in
			/etc/init.d/vpnmanager|../init.d/vpnmanager)
				printf '%s\n' "/etc/rc.d/${link##*/}" ;;
		esac
	done
	return 0
}

reject_rc_autostart() {
	links=$(rc_autostart_links)
	rc=$?
	[ "$rc" -eq 0 ] || die 4 "cannot inspect /etc/rc.d for VPN Manager autostart links"
	[ -z "$links" ] || die 4 "unexpected VPN Manager autostart link exists: $(printf '%s\n' "$links" | head -n 1)"
}

# ---------- policy and firewall state (read-only, fail-closed) ----------

policy_cmd_available() {
	if is_test_root; then
		[ -n "${VPNM_TEST_POLICY_BIN:-}" ] && [ -x "$VPNM_TEST_POLICY_BIN/$1" ] && [ ! -d "$VPNM_TEST_POLICY_BIN/$1" ]
		return $?
	fi
	command -v "$1" >/dev/null 2>&1
}

policy_run() {
	cmd="$1"
	shift
	if is_test_root && [ -n "${VPNM_TEST_POLICY_BIN:-}" ]; then
		"$VPNM_TEST_POLICY_BIN/$cmd" "$@"
		return $?
	fi
	command "$cmd" "$@"
}

json_shape_ok() {
	json="$1"
	root_type="$2"
	collection="$3"
	types=$(printf '%s' "$json" | policy_run jsonfilter -t '@' 2>/dev/null) || return 2
	[ "$types" = "$root_type" ] || return 2
	types=$(printf '%s' "$json" | policy_run jsonfilter -t "$collection" 2>/dev/null) || return 2
	[ "$types" = array ] || return 2
	types=$(printf '%s' "$json" | policy_run jsonfilter -t "$collection[*]" 2>/dev/null)
	rc=$?
	# OpenWrt jsonfilter returns 1 for an empty collection; some host builds
	# return 0 with empty output. Both mean a valid empty array.
	case "$rc" in
		0)
			[ -n "$types" ] || return 0
			for t in $(printf '%s' "$types" | tr '\\' ' '); do
				[ "$t" = object ] || return 2
			done ;;
		1) ;;
		*) return 2 ;;
	esac
	return 0
}

json_field_types_ok() {
	json="$1"
	pattern="$2"
	allowed="$3"
	types=$(printf '%s' "$json" | policy_run jsonfilter -t "$pattern" 2>/dev/null)
	rc=$?
	case "$rc" in
		0)
			[ -n "$types" ] || return 0
			for t in $(printf '%s' "$types" | tr '\\' ' '); do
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

# 0 match, 1 no match, 2 unknown.
json_match_state() {
	json="$1"
	expr="$2"
	out=$(printf '%s' "$json" | policy_run jsonfilter -e "$expr" 2>/dev/null)
	rc=$?
	case "$rc" in
		0)
			# OpenWrt jsonfilter returns 1 on no match; some host builds
			# return 0 with empty output. Never treat empty output as a match.
			[ -n "$out" ] && return 0
			return 1 ;;
		1) return 1 ;;
		*) return 2 ;;
	esac
}

nft_table_state() {
	is_test_root && [ -z "${VPNM_TEST_POLICY_BIN:-}" ] && return 1
	policy_cmd_available nft || return 2
	policy_cmd_available jsonfilter || return 2
	out=$(policy_run nft -j list tables 2>/dev/null) || return 2
	json_shape_ok "$out" object '@.nftables' || return 2
	json_field_types_ok "$out" '@.nftables[*].table' 'object' || return 2
	json_match_state "$out" '@.nftables[@.table.family="inet" && @.table.name="vpnmanager"].table.name'
}

ip_rule_state() {
	is_test_root && [ -z "${VPNM_TEST_POLICY_BIN:-}" ] && return 1
	policy_cmd_available ip || return 2
	policy_cmd_available jsonfilter || return 2
	out=$(policy_run ip -j -4 rule show 2>/dev/null) || return 2
	json_shape_ok "$out" array '@' || return 2
	json_field_types_ok "$out" '@[*].table' 'string int' || return 2
	json_match_state "$out" '@[@.table="1000" || @.table=1000]'
}

ip_route_state() {
	is_test_root && [ -z "${VPNM_TEST_POLICY_BIN:-}" ] && return 1
	policy_cmd_available ip || return 2
	policy_cmd_available jsonfilter || return 2
	out=$(policy_run ip -j -4 route show table all 2>/dev/null) || return 2
	json_shape_ok "$out" array '@' || return 2
	json_field_types_ok "$out" '@[*].table' 'string int' || return 2
	json_match_state "$out" '@[@.table="1000" || @.table=1000]'
}

# 0 clean, 1 present, 2 unknown. Messages go to stderr only.
policy_residuals_state() {
	present=""
	unknown=""
	nft_table_state
	rc=$?
	[ "$rc" -eq 0 ] && present="$present nft-table-inet-vpnmanager"
	[ "$rc" -eq 2 ] && unknown="$unknown nft-table-inet-vpnmanager"
	ip_rule_state
	rc=$?
	[ "$rc" -eq 0 ] && present="$present ip-rule-table-1000"
	[ "$rc" -eq 2 ] && unknown="$unknown ip-rule-table-1000"
	ip_route_state
	rc=$?
	[ "$rc" -eq 0 ] && present="$present route-table-1000"
	[ "$rc" -eq 2 ] && unknown="$unknown route-table-1000"
	if [ -n "$unknown" ]; then
		printf 'vpnmanager-test: ERROR: cannot inspect dynamic policy resources (state unknown):%s\n' "$unknown" >&2
		[ -z "$present" ] || printf 'vpnmanager-test: ERROR: owned dynamic policy resources remain:%s\n' "$present" >&2
		return 2
	fi
	if [ -n "$present" ]; then
		printf 'vpnmanager-test: ERROR: owned dynamic policy resources remain:%s\n' "$present" >&2
		return 1
	fi
	return 0
}

# 0 present, 1 absent, 2 unknown. Only an exact rule-level comment matches.
fw4_admission_state() {
	is_test_root && [ -z "${VPNM_TEST_POLICY_BIN:-}" ] && return 1
	policy_cmd_available nft || return 2
	policy_cmd_available jsonfilter || return 2
	out=$(policy_run nft -j list chain inet fw4 input 2>/dev/null) || return 2
	json_shape_ok "$out" object '@.nftables' || return 2
	json_field_types_ok "$out" '@.nftables[*].rule' 'object' || return 2
	json_match_state "$out" '@.nftables[@.rule.comment="vpnmanager:tproxy-input"].rule.comment'
}

# ---------- processes and Xray lock ----------

pid_state() {
	command -v pidof >/dev/null 2>&1 || return 2
	out=$(pidof "$1" 2>/dev/null)
	rc=$?
	case "$rc" in
		0) [ -n "$out" ] && return 0; return 2 ;;
		1) return 1 ;;
		*) return 2 ;;
	esac
}

lock_is_free() {
	lock="$(rp /var/run/vpn-manager/xray.lock)"
	if ! path_exists "$lock"; then
		return 0
	fi
	if [ -L "$lock" ] || [ ! -f "$lock" ]; then
		return 1
	fi
	command -v flock >/dev/null 2>&1 || return 1
	flock -n "$lock" true >/dev/null 2>&1
}

# Installer preflight: no vpnmand, no Xray, lock free.
require_install_inactive() {
	pid_state vpnmand
	rc=$?
	[ "$rc" -eq 1 ] || die 5 "vpnmand is running or cannot be inspected"
	pid_state xray
	rc=$?
	[ "$rc" -eq 1 ] || die 5 "Xray is running or cannot be inspected"
	lock_is_free || die 5 "Xray lock is held or cannot be inspected"
}

# Removal preflight: Xray and lock must be free; vpnmand may be stopped only
# through the manifest-verified init script. Sets VPNMAND_PRESENT.
require_removal_ready_for_stop() {
	pid_state vpnmand
	rc=$?
	case "$rc" in
		0) VPNMAND_PRESENT=1 ;;
		1) VPNMAND_PRESENT=0 ;;
		*) die 5 "cannot inspect running vpnmand processes" ;;
	esac
	pid_state xray
	rc=$?
	[ "$rc" -eq 1 ] || die 5 "Xray is running or cannot be inspected"
	lock_is_free || die 5 "Xray lock is held or cannot be inspected"
}

# Post-stop verification: nothing owned may remain running or locked.
require_all_inactive() {
	pid_state vpnmand
	rc=$?
	[ "$rc" -eq 1 ] || die 5 "vpnmand is still running or cannot be inspected"
	pid_state xray
	rc=$?
	[ "$rc" -eq 1 ] || die 5 "Xray is still running or cannot be inspected"
	lock_is_free || die 5 "Xray lock is still held or cannot be inspected"
}

# Stop only through the verified Test Build init script. In the isolated test
# root the stop action is modelled as a no-op and stubs control liveness.
stop_verified_service() {
	expected_sha="${1:-}"
	if is_test_root; then
		return 0
	fi
	init="$(rp /etc/init.d/vpnmanager)"
	if path_exists "$init"; then
		is_regular "$init" || die 4 "Test Build init is not a regular file: /etc/init.d/vpnmanager"
		if [ -n "$expected_sha" ]; then
			[ "$(file_hash "$init")" = "$expected_sha" ] || die 4 "Test Build init changed; refusing to execute it"
		fi
		"$init" stop >/dev/null 2>&1 || true
		i=0
		while [ "$i" -lt 20 ]; do
			pid_state vpnmand
			rc=$?
			[ "$rc" -eq 1 ] && return 0
			[ "$rc" -eq 2 ] && die 5 "cannot inspect vpnmand after stop"
			sleep 1
			i=$((i + 1))
		done
		die 5 "vpnmand did not stop within 20 seconds"
	fi
	pid_state vpnmand
	rc=$?
	[ "$rc" -eq 0 ] && die 5 "vpnmand is running but the Test Build init is absent"
	[ "$rc" -eq 1 ] || die 5 "cannot inspect running vpnmand processes"
	return 0
}

# ---------- shared crontab integration (exact owned lines only) ----------

VPNM_CRON_LINE='0 4 * * * /usr/sbin/logrotate /etc/logrotate.d/vpnmanager >/dev/null 2>&1 # vpnmanager-logrotate'
VPNM_AUTOUPDATE_MARKER='# vpnmanager-autoupdate'

crontab_path() { rp /etc/crontabs/root; }

crontab_preflight() {
	path="$(crontab_path)"
	dir=${path%/*}
	[ -L "$path" ] && die 4 "crontab path is a symlink: /etc/crontabs/root"
	if path_exists "$path" && ! is_regular "$path"; then
		die 4 "crontab path is not a regular file: /etc/crontabs/root"
	fi
	[ -L "$dir" ] && die 4 "crontab directory is a symlink: /etc/crontabs"
	if path_exists "$dir" && ! is_real_dir "$dir"; then
		die 4 "crontab directory is not a real directory: /etc/crontabs"
	fi
	return 0
}

cron_logrotate_owned_line() {
	[ "$1" = "$VPNM_CRON_LINE" ]
}

cron_autoupdate_owned_line() {
	case "$1" in
		*" $VPNM_AUTOUPDATE_MARKER") ;;
		*) return 1 ;;
	esac
	case "$1" in
		*"-autoupdate"*"'/etc/vpnmanager/settings.json'"*) return 0 ;;
	esac
	return 1
}

# The exact logrotate line is Test Build integration owned by both ordinary and
# full removal. The exact autoupdate line belongs to subscription settings and
# is preserved by ordinary removal; only full removal deletes it.
cron_owned_line() {
	cron_logrotate_owned_line "$1" && return 0
	cron_autoupdate_owned_line "$1"
}

cron_lines_matching() {
	_cm_func="$1"
	_cm_path="$(crontab_path)"
	[ -f "$_cm_path" ] && [ ! -L "$_cm_path" ] || return 0
	while IFS= read -r _cm_line || [ -n "$_cm_line" ]; do
		"$_cm_func" "$_cm_line" && printf '%s\n' "$_cm_line"
	done < "$_cm_path"
	return 0
}

cron_logrotate_lines() {
	cron_lines_matching cron_logrotate_owned_line
}

cron_owned_lines() {
	cron_lines_matching cron_owned_line
}

reload_cron_if_running() {
	init="$(rp /etc/init.d/cron)"
	[ -x "$init" ] && [ ! -L "$init" ] || return 0
	"$init" running >/dev/null 2>&1 || return 0
	"$init" reload >/dev/null 2>&1 || warn "running cron reload failed; the crontab file is already updated"
	return 0
}

# Publish a rewritten crontab atomically in the same directory. Mode 0600.
cron_publish() {
	tmp_path="$1"
	path="$(crontab_path)"
	dir=${path%/*}
	if [ -f "$path" ] && cmp -s "$path" "$tmp_path"; then
		rm -f "$tmp_path"
		return 0
	fi
	chmod 0600 "$tmp_path" 2>/dev/null || { rm -f "$tmp_path"; warn "cannot set crontab mode 0600"; return 1; }
	is_test_root || chown 0:0 "$tmp_path" 2>/dev/null || { rm -f "$tmp_path"; warn "cannot set crontab owner"; return 1; }
	sync "$tmp_path" 2>/dev/null || true
	mv "$tmp_path" "$path" || { rm -f "$tmp_path"; warn "cannot publish crontab"; return 1; }
	sync "$dir" 2>/dev/null || true
	reload_cron_if_running
	return 0
}

# Add or repair exactly one owned logrotate line; preserve every other line.
ensure_logrotate_cron() {
	crontab_preflight || return 1
	path="$(crontab_path)"
	dir=${path%/*}
	if ! is_real_dir "$dir"; then
		mkdir -p "$dir" 2>/dev/null || { warn "cannot create crontab directory"; return 1; }
		chmod 0755 "$dir" 2>/dev/null || { warn "cannot set crontab directory mode"; return 1; }
	fi
	[ -L "$dir" ] && { warn "crontab directory is a symlink"; return 1; }
	tmp="$dir/.vpnmanager-cron.$$"
	: > "$tmp" 2>/dev/null || { warn "cannot create temporary crontab"; return 1; }
	if [ -f "$path" ]; then
		while IFS= read -r line || [ -n "$line" ]; do
			cron_logrotate_owned_line "$line" && continue
			printf '%s\n' "$line" >> "$tmp" || { rm -f "$tmp"; warn "cannot write temporary crontab"; return 1; }
		done < "$path"
	fi
	printf '%s\n' "$VPNM_CRON_LINE" >> "$tmp" || { rm -f "$tmp"; warn "cannot write temporary crontab"; return 1; }
	cron_publish "$tmp"
}

# Ordinary removal: remove only the exact Test Build logrotate line. Preserve
# the autoupdate schedule line, unrelated lines and the crontab file itself.
remove_logrotate_cron() {
	crontab_preflight || return 1
	path="$(crontab_path)"
	dir=${path%/*}
	if ! path_exists "$path"; then
		return 0
	fi
	tmp="$dir/.vpnmanager-cron.$$"
	: > "$tmp" 2>/dev/null || { warn "cannot create temporary crontab"; return 1; }
	found=0
	while IFS= read -r line || [ -n "$line" ]; do
		if cron_logrotate_owned_line "$line"; then
			found=1
			continue
		fi
		printf '%s\n' "$line" >> "$tmp" || { rm -f "$tmp"; warn "cannot write temporary crontab"; return 1; }
	done < "$path"
	if [ "$found" -eq 0 ]; then
		rm -f "$tmp"
		return 0
	fi
	cron_publish "$tmp"
}

# Full removal: remove exact owned logrotate and autoupdate lines; keep
# unrelated lines and the crontab file itself. No write when none is present.
remove_owned_cron() {
	crontab_preflight || return 1
	path="$(crontab_path)"
	dir=${path%/*}
	if ! path_exists "$path"; then
		return 0
	fi
	tmp="$dir/.vpnmanager-cron.$$"
	: > "$tmp" 2>/dev/null || { warn "cannot create temporary crontab"; return 1; }
	found=0
	while IFS= read -r line || [ -n "$line" ]; do
		if cron_owned_line "$line"; then
			found=1
			continue
		fi
		printf '%s\n' "$line" >> "$tmp" || { rm -f "$tmp"; warn "cannot write temporary crontab"; return 1; }
	done < "$path"
	if [ "$found" -eq 0 ]; then
		rm -f "$tmp"
		return 0
	fi
	cron_publish "$tmp"
}

# ---------- data and snapshot ownership ----------

# Fixed persistent/runtime/log/lock files from the verified storage contract.
data_files() {
	cat <<'EOF'
/etc/vpnmanager/settings.json
/etc/vpnmanager/settings.candidate.json
/etc/vpnmanager/settings.confirmed.json
/etc/vpnmanager/settings.candidate.lock
/etc/vpnmanager/config.json
/etc/vpnmanager/devices.json
/etc/vpnmanager/devices.json.pre-migration
/etc/vpnmanager/subscriptions.json
/etc/vpnmanager/servers.json
/etc/vpnmanager/profiles.json
/etc/vpnmanager/assignments.json
/etc/vpnmanager/geodata.json
/etc/vpnmanager/audit.jsonl
/etc/vpnmanager/audit.jsonl.1
/etc/vpnmanager/xray/config.json
/etc/vpnmanager/backup/config.json.pre-migration
/etc/vpnmanager/tx/journal.json
/etc/vpnmanager/tx/previous-settings.json
/etc/vpnmanager/tx/previous-xray.json
/etc/vpnmanager/tx/previous-marker.json
/tmp/vpnmanager/runtime.json
/tmp/vpnmanager/tx/journal.json
/tmp/vpnmanager/tx/previous-settings.json
/tmp/vpnmanager/tx/previous-xray.json
/tmp/vpnmanager/tx/previous-marker.json
/var/run/vpn-manager/xray.lock
/var/run/vpn-manager/xray.pid
/var/run/vpn-manager/subscriptions.lock
/var/log/vpnmanager/vpnmanager.log
/var/log/vpnmanager/vpnmanager.log.1.gz
/var/log/vpnmanager/xray/access.log
/var/log/vpnmanager/xray/access.log.1.gz
/var/log/vpnmanager/xray/error.log
/var/log/vpnmanager/xray/error.log.1.gz
EOF
}

data_dirs() {
	cat <<'EOF'
/etc/vpnmanager/geodata
/etc/vpnmanager/xray
/etc/vpnmanager/backup
/etc/vpnmanager/last-good
/etc/vpnmanager/tx
/etc/vpnmanager
/tmp/vpnmanager/tx
/tmp/vpnmanager
/var/run/vpn-manager
/var/log/vpnmanager/xray
/var/log/vpnmanager
EOF
}

# Known installer staging paths from earlier Test Build layouts.
staging_files() {
	payload_sources | while IFS= read -r rel; do
		[ -n "$rel" ] || continue
		printf '/tmp/vpnmanager-test/%s\n' "$rel"
	done
}

staging_dirs() {
	payload_sources | while IFS= read -r rel; do
		d=${rel%/*}
		while [ -n "$d" ] && [ "$d" != "$rel" ]; do
			printf '/tmp/vpnmanager-test/%s\n' "$d"
			prev=$d
			d=${d%/*}
			[ "$d" = "$prev" ] && break
		done
	done | LC_ALL=C sort -r -u
	printf '/tmp/vpnmanager-test\n'
}

# Narrow generator rule from internal/txn/workflow.go, with both the legacy
# lg- prefix and the Task 237 ovpnmngr_ prefixed filename.
snapshot_name_owned() {
	case "$1" in
		lg-*.json) base="$1" ;;
		ovpnmngr_lg-*.json) base=${1#ovpnmngr_} ;;
		*) return 1 ;;
	esac
	printf '%s\n' "$base" | grep -Eq '^lg-([0-9a-f]{32}|-?(0|[1-9][0-9]*)--?(0|[1-9][0-9]*))\.json$'
}

# Only regular direct child files with an owned snapshot name. Symlinks,
# directories and near-match names are intentionally not listed.
snapshot_candidates() {
	dir="$(rp /etc/vpnmanager/last-good)"
	is_real_dir "$dir" || return 0
	for item in "$dir"/lg-*.json "$dir"/ovpnmngr_lg-*.json; do
		path_exists "$item" || continue
		name=${item##*/}
		snapshot_name_owned "$name" || continue
		[ -L "$item" ] && continue
		[ -f "$item" ] || continue
		printf '/etc/vpnmanager/last-good/%s\n' "$name"
	done
	return 0
}

# ---------- GeoData filename ownership and preflight ----------

GEODATA_REGISTRY_LOGICAL=/etc/vpnmanager/geodata.json
GEODATA_DIR_LOGICAL=/etc/vpnmanager/geodata

# Exact approved owned GeoIP/GeoSite asset pattern inside the GeoData directory.
geodata_owned_asset_name() {
	printf '%s\n' "$1" | grep -Eq '^ovpnmngr_(geoip|geosite)_[A-Za-z0-9_-]{1,64}\.dat$'
}

geodata_legacy_builtin_name() {
	case "$1" in
		geoip.dat|geosite.dat) return 0 ;;
	esac
	return 1
}

# Print registered legacy dataset filenames from the existing registry using
# the native OpenWrt jsonfilter utility. 0 ok, 2 registry unreadable/invalid.
geodata_registered_legacy_files() {
	_grf_reg="$(rp "$GEODATA_REGISTRY_LOGICAL")"
	if [ ! -f "$_grf_reg" ] || [ -L "$_grf_reg" ]; then
		return 0
	fi
	if [ -n "${VPNM_TEST_POLICY_BIN:-}" ]; then
		policy_cmd_available jsonfilter || return 2
	elif ! command -v jsonfilter >/dev/null 2>&1; then
		return 2
	fi
	_grf_types=$(policy_run jsonfilter -t '@' < "$_grf_reg" 2>/dev/null) || return 2
	[ "$_grf_types" = object ] || return 2
	_grf_types=$(policy_run jsonfilter -t '@.datasets' < "$_grf_reg" 2>/dev/null) || return 2
	[ "$_grf_types" = array ] || return 2
	_grf_out=$(policy_run jsonfilter -e '@.datasets[*].file' < "$_grf_reg" 2>/dev/null)
	_grf_rc=$?
	case "$_grf_rc" in
		0) ;;
		1) return 0 ;;
		*) return 2 ;;
	esac
	[ -n "$_grf_out" ] || return 0
	while IFS= read -r _grf_name; do
		[ -n "$_grf_name" ] || continue
		case "$_grf_name" in
			*/*|*..*|*' '*) return 2 ;;
		esac
		if geodata_owned_asset_name "$_grf_name" || geodata_legacy_builtin_name "$_grf_name"; then
			continue
		fi
		printf '%s\n' "$_grf_name" | grep -Eq '^[A-Za-z0-9][A-Za-z0-9_.-]{0,95}\.dat$' || return 2
		printf '%s/%s\n' "$GEODATA_DIR_LOGICAL" "$_grf_name"
	done <<EOF
$_grf_out
EOF
}

# Print all demonstrably owned GeoData candidate paths (full removal only).
geodata_owned_candidates() {
	_goc_dir="$(rp "$GEODATA_DIR_LOGICAL")"
	if is_real_dir "$_goc_dir"; then
		for _goc_name in geoip.dat geosite.dat; do
			[ -f "$_goc_dir/$_goc_name" ] && [ ! -L "$_goc_dir/$_goc_name" ] || continue
			printf '%s/%s\n' "$GEODATA_DIR_LOGICAL" "$_goc_name"
		done
		for _goc_item in "$_goc_dir"/ovpnmngr_geoip_*.dat "$_goc_dir"/ovpnmngr_geosite_*.dat; do
			[ -f "$_goc_item" ] && [ ! -L "$_goc_item" ] || continue
			_goc_name=${_goc_item##*/}
			geodata_owned_asset_name "$_goc_name" || continue
			printf '%s/%s\n' "$GEODATA_DIR_LOGICAL" "$_goc_name"
		done
	fi
	geodata_registered_legacy_files
}

# Preflight for every lifecycle mode: registry/dir/owned object types, owners,
# safe parents and non-APK ownership. Unknown files are neither inspected nor
# claimed. A matching prefixed symlink/directory or unsafe legacy object is a
# refusal before any mutation.
geodata_preflight() {
	_gp_reglog="$GEODATA_REGISTRY_LOGICAL"
	_gp_reg="$(rp "$_gp_reglog")"
	if path_exists "$_gp_reg" || [ -L "$_gp_reg" ]; then
		path_parents_safe "$_gp_reglog" || die 4 "symlink in a parent directory of GeoData registry: $_gp_reglog"
		[ -L "$_gp_reg" ] && die 4 "GeoData registry is a symlink: $_gp_reglog"
		[ -f "$_gp_reg" ] || die 4 "GeoData registry is not a regular file: $_gp_reglog"
		_gp_uid=$(path_uid "$_gp_reg") || die 4 "cannot resolve the owner of GeoData registry: $_gp_reglog"
		[ "$_gp_uid" = 0 ] || die 4 "GeoData registry is not owned by uid 0: $_gp_reglog (uid $_gp_uid)"
		apk_owner_state "$_gp_reg"
		[ "$?" -eq 1 ] || die 4 "GeoData registry is APK-owned or ownership is unknown: $_gp_reglog"
	fi
	_gp_dirlog="$GEODATA_DIR_LOGICAL"
	_gp_dir="$(rp "$_gp_dirlog")"
	if path_exists "$_gp_dir" || [ -L "$_gp_dir" ]; then
		path_parents_safe "$_gp_dirlog" || die 4 "symlink in a parent directory of GeoData directory: $_gp_dirlog"
		[ -L "$_gp_dir" ] && die 4 "GeoData directory is a symlink: $_gp_dirlog"
		[ -d "$_gp_dir" ] || die 4 "GeoData directory is not a real directory: $_gp_dirlog"
		_gp_uid=$(path_uid "$_gp_dir") || die 4 "cannot resolve the owner of GeoData directory: $_gp_dirlog"
		[ "$_gp_uid" = 0 ] || die 4 "GeoData directory is not owned by uid 0: $_gp_dirlog (uid $_gp_uid)"
		for _gp_name in geoip.dat geosite.dat; do
			_gp_item="$_gp_dir/$_gp_name"
			path_exists "$_gp_item" || [ -L "$_gp_item" ] || continue
			path_parents_safe "$_gp_dirlog/$_gp_name" || die 4 "symlink in a parent directory of legacy GeoData asset: $_gp_dirlog/$_gp_name"
			[ -L "$_gp_item" ] && die 4 "legacy GeoData asset is a symlink: $_gp_dirlog/$_gp_name"
			[ -f "$_gp_item" ] || die 4 "legacy GeoData asset is not a regular file: $_gp_dirlog/$_gp_name"
			_gp_uid=$(path_uid "$_gp_item") || die 4 "cannot resolve the owner of legacy GeoData asset: $_gp_dirlog/$_gp_name"
			[ "$_gp_uid" = 0 ] || die 4 "legacy GeoData asset is not owned by uid 0: $_gp_dirlog/$_gp_name (uid $_gp_uid)"
			apk_owner_state "$_gp_item"
			[ "$?" -eq 1 ] || die 4 "legacy GeoData asset is APK-owned or ownership is unknown: $_gp_dirlog/$_gp_name"
		done
		for _gp_item in "$_gp_dir"/ovpnmngr_geoip_*.dat "$_gp_dir"/ovpnmngr_geosite_*.dat; do
			path_exists "$_gp_item" || [ -L "$_gp_item" ] || continue
			_gp_name=${_gp_item##*/}
			geodata_owned_asset_name "$_gp_name" || continue
			path_parents_safe "$_gp_dirlog/$_gp_name" || die 4 "symlink in a parent directory of GeoData asset: $_gp_dirlog/$_gp_name"
			[ -L "$_gp_item" ] && die 4 "GeoData asset is a symlink: $_gp_dirlog/$_gp_name"
			[ -f "$_gp_item" ] || die 4 "GeoData asset is not a regular file: $_gp_dirlog/$_gp_name"
			_gp_uid=$(path_uid "$_gp_item") || die 4 "cannot resolve the owner of GeoData asset: $_gp_dirlog/$_gp_name"
			[ "$_gp_uid" = 0 ] || die 4 "GeoData asset is not owned by uid 0: $_gp_dirlog/$_gp_name (uid $_gp_uid)"
			apk_owner_state "$_gp_item"
			[ "$?" -eq 1 ] || die 4 "GeoData asset is APK-owned or ownership is unknown: $_gp_dirlog/$_gp_name"
		done
	fi
	return 0
}

# ---------- confirmation for irreversible full removal ----------

confirm_full_removal() {
	log "WARNING: known VPN Manager data files under /etc/vpnmanager/ will be deleted,"
	log "including settings, subscriptions, servers, profiles, devices, assignments,"
	log "audit, backups, Xray configuration, GeoData and last-good snapshots."
	log "Unknown files and symlinks are preserved. This operation is irreversible."
	if [ "${CONFIRM_DELETE_DATA:-0}" -eq 1 ]; then
		return 0
	fi
	[ -t 0 ] || die 7 "--all without a TTY requires --confirm-delete-data"
	printf 'Type the exact phrase DELETE /etc/vpnmanager: '
	IFS= read -r answer || die 7 "confirmation was not received"
	[ "$answer" = "DELETE /etc/vpnmanager" ] || die 7 "confirmation phrase does not match"
	return 0
}
