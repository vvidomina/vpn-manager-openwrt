#!/bin/sh
# Test Build remover. Ordinary mode requires a valid manifest and preserves all
# user data. --all --confirm-delete-data removes the explicit owned data
# inventory and Test Build payload. No recursive cleanup, no symlink following,
# no autostart adoption. Ordinary removal never reloads the firewall; confirmed
# full removal reloads the native firewall only when the owned include or
# admission rule is present.
set -u

SCRIPT_DIR=$(CDPATH= cd -P -- "$(dirname -- "$0")" && pwd)
. "$SCRIPT_DIR/lib/common.sh"

usage() {
	cat <<'EOF'
usage: tools/test-remove.sh [--dry-run] [--all [--confirm-delete-data]] [--help]
  --dry-run              print the plan and change nothing
  --all                  remove the Test Build and all owned VPN Manager data
  --confirm-delete-data  non-interactive confirmation for --all
  --help                 show this help
EOF
}

DRY=0; ALL=0; CONFIRM_DELETE_DATA=0
while [ "$#" -gt 0 ]; do
	case "$1" in
		--dry-run) DRY=1; shift ;;
		--all) ALL=1; shift ;;
		--confirm-delete-data) CONFIRM_DELETE_DATA=1; shift ;;
		--help) usage; exit 0 ;;
		*) die 2 "unknown argument: $1" ;;
	esac
done
[ "$CONFIRM_DELETE_DATA" -eq 0 ] || [ "$ALL" -eq 1 ] || die 2 "--confirm-delete-data is only valid with --all"

require_root
require_commands rm rmdir mkdir chmod sha256sum sync awk sed grep sort mktemp readlink ls head cut wc dirname cmp
is_test_root || require_commands chown apk flock pidof sleep

ROOTS="/etc/vpnmanager /etc/vpnmanager-test /tmp/vpnmanager-test /var/log/vpnmanager /tmp/vpnmanager /var/run/vpn-manager"
HELPER_LOGICAL=/usr/libexec/vpnmanager/vpmtestctl
FIREWALL_INCLUDE=/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft
MANIFEST="$(rp /etc/vpnmanager-test/manifest.json)"
MANIFEST_DIR="$(rp /etc/vpnmanager-test)"
if [ -n "${VPNM_TEST_HELPER:-}" ]; then
	HELPER="$VPNM_TEST_HELPER"
else
	HELPER="$(rp /usr/libexec/vpnmanager/vpmtestctl)"
fi

WORK=$(mktemp -d "${TMPDIR:-/tmp}/vpm-remove.XXXXXX") || die 3 "cannot create temporary work directory"
cleanup() { rm -rf "$WORK"; }
trap cleanup EXIT HUP INT TERM

leftover_count() { [ -f "$WORK/leftovers" ] && wc -l < "$WORK/leftovers" | tr -d ' ' || printf '0'; }
add_leftover() { printf '%s\n' "$1" >> "$WORK/leftovers"; }

print_leftovers() {
	if [ -s "$WORK/leftovers" ]; then
		while IFS= read -r item; do
			[ -n "$item" ] || continue
			warn "leftover: $item"
		done < "$WORK/leftovers"
	fi
}

mark_partial() {
	# Preserve a valid manifest as recovery information when cleanup is incomplete.
	if [ -f "$MANIFEST" ] && [ ! -L "$MANIFEST" ] && helper_ready; then
		manifest_set_status "$MANIFEST" partial-remove 2>/dev/null || true
	fi
}

require_admission_absent() {
	fw4_admission_state
	rc=$?
	case "$rc" in
		1) return 0 ;;
		0) die 8 "the owned firewall4 admission rule is still loaded; an authorized firewall reload or reboot is required before removal; these scripts do not reload the firewall" ;;
		*) die 8 "cannot inspect the owned firewall4 admission rule" ;;
	esac
}

require_policy_clean() {
	policy_residuals_state
	[ "$?" -eq 0 ] || die 8 "owned Policy Manager resources remain or cannot be inspected; removal refuses"
}

firewall_include_exists() {
	_fw_include_full="$(rp "$FIREWALL_INCLUDE")"
	path_exists "$_fw_include_full"
}

# Reload the native OpenWrt firewall after the owned include is removed. In the
# isolated test root /etc/init.d/firewall models the native reload; on the
# target fw4 validates and reloads the native firewall.
reload_native_firewall() {
	if is_test_root; then
		_fw_init="$(rp /etc/init.d/firewall)"
		[ -x "$_fw_init" ] && [ ! -L "$_fw_init" ] || return 1
		"$_fw_init" reload >/dev/null 2>&1 || return 1
		return 0
	fi
	command -v fw4 >/dev/null 2>&1 || return 1
	fw4 check >/dev/null 2>&1 || return 1
	fw4 reload >/dev/null 2>&1 || return 1
	return 0
}

# Full-removal preflight: PRESENT and ABSENT are handled during cleanup;
# UNKNOWN fails closed before destructive mutation.
firewall_full_preflight() {
	fw4_admission_state
	_fw_rc=$?
	case "$_fw_rc" in
		0) VPNM_FW_ADMISSION_BEFORE=present ;;
		1) VPNM_FW_ADMISSION_BEFORE=absent ;;
		*) die 8 "cannot inspect the owned firewall4 admission rule; full removal refuses (state unknown)" ;;
	esac
}

full_firewall_failure() {
	_fw_mark="$1"
	_fw_msg="$2"
	if [ "$_fw_mark" -eq 1 ]; then
		mark_partial
	fi
	die 8 "$_fw_msg"
}

# Confirmed full-removal firewall cleanup. The owned include was removed as
# payload before this call. Reload only when the include was present before
# removal or the owned admission rule is present; never treat UNKNOWN as
# absence. $1=1 marks a valid manifest partial-remove on failure.
cleanup_full_firewall() {
	_fw_mark="${1:-0}"
	if firewall_include_exists; then
		full_firewall_failure "$_fw_mark" "owned firewall include remains after payload cleanup; native firewall reload skipped"
	fi
	_fw_need_reload=0
	[ "${VPNM_FW_INCLUDE_BEFORE:-0}" -eq 1 ] && _fw_need_reload=1
	[ "${VPNM_FW_ADMISSION_BEFORE:-absent}" = present ] && _fw_need_reload=1
	if [ "$_fw_need_reload" -eq 0 ]; then
		fw4_admission_state
		_fw_rc=$?
		case "$_fw_rc" in
			1) log "firewall: owned include and admission rule are absent; native firewall reload not needed"; return 0 ;;
			0) _fw_need_reload=1 ;;
			*) full_firewall_failure "$_fw_mark" "cannot inspect the owned firewall4 admission rule; owned admission absence is not proven" ;;
		esac
	fi
	if ! reload_native_firewall; then
		full_firewall_failure "$_fw_mark" "native firewall reload failed after owned include removal; owned admission effect may remain"
	fi
	fw4_admission_state
	_fw_rc=$?
	case "$_fw_rc" in
		1) log "firewall: native firewall reloaded; owned admission rule verified absent" ;;
		0) full_firewall_failure "$_fw_mark" "owned firewall4 admission rule remains after native firewall reload" ;;
		*) full_firewall_failure "$_fw_mark" "cannot verify the owned firewall4 admission rule after native firewall reload (state unknown)" ;;
	esac
}

check_managed_roots() {
	for root in $ROOTS; do
		full="$(rp "$root")"
		if path_exists "$full" || [ -L "$full" ]; then
			[ -L "$full" ] && die 4 "managed root is a symlink: $root"
			[ -d "$full" ] || die 4 "managed root is not a directory: $root"
			uid=$(path_uid "$full") || die 4 "cannot resolve the owner of managed root: $root"
			[ "$uid" = 0 ] || die 4 "managed root is not owned by uid 0: $root (uid $uid)"
		fi
	done
	return 0
}

manifest_dir_has_other_entries() {
	dir="$1"; manifest_file="$2"
	if ! path_exists "$dir" && ! [ -L "$dir" ]; then
		return 1
	fi
	is_real_dir "$dir" || return 0
	for item in "$dir"/* "$dir"/.[!.]* "$dir"/..?*; do
		path_exists "$item" || continue
		[ "$item" = "$manifest_file" ] && continue
		return 0
	done
	return 1
}

# ---------- preflight planners (no mutation) ----------

# Add fixed data files and owned snapshot candidates. Known fixed paths that
# exist as symlinks or non-regular objects are an ownership conflict (4).
plan_data_cleanup() {
	: > "$WORK/raw-data"
	data_files >> "$WORK/raw-data"
	snapshot_candidates >> "$WORK/raw-data"
	geodata_owned_candidates >> "$WORK/raw-data" || die 4 "cannot inspect GeoData registry for registered legacy dataset files; full removal refuses"
	sort -u "$WORK/raw-data" > "$WORK/data-raw"
	: > "$WORK/data-files"
	while IFS= read -r logical; do
		[ -n "$logical" ] || continue
		full="$(rp "$logical")"
		if ! path_exists "$full" && ! [ -L "$full" ]; then
			continue
		fi
		path_parents_safe "$logical" || die 4 "symlink in a parent directory of data path: $logical"
		[ -L "$full" ] && die 4 "known data path is a symlink: $logical"
		[ -f "$full" ] || die 4 "known data path is not a regular file: $logical"
		uid=$(path_uid "$full") || die 4 "cannot resolve the owner of data path: $logical"
		[ "$uid" = 0 ] || die 4 "known data path is not owned by uid 0: $logical (uid $uid)"
		apk_owner_state "$full"
		[ "$?" -eq 1 ] || die 4 "known data path is APK-owned or ownership is unknown: $logical"
		printf '%s\n' "$logical" >> "$WORK/data-files"
	done < "$WORK/data-raw"
	return 0
}

plan_staging_cleanup() {
	staging_files > "$WORK/raw-staging"
	: > "$WORK/staging-files"
	while IFS= read -r logical; do
		[ -n "$logical" ] || continue
		full="$(rp "$logical")"
		if ! path_exists "$full" && ! [ -L "$full" ]; then
			continue
		fi
		path_parents_safe "$logical" || die 4 "symlink in a parent directory of staging path: $logical"
		[ -L "$full" ] && die 4 "known staging path is a symlink: $logical"
		[ -f "$full" ] || die 4 "known staging path is not a regular file: $logical"
		uid=$(path_uid "$full") || die 4 "cannot resolve the owner of staging path: $logical"
		[ "$uid" = 0 ] || die 4 "known staging path is not owned by uid 0: $logical (uid $uid)"
		apk_owner_state "$full"
		[ "$?" -eq 1 ] || die 4 "known staging path is APK-owned or ownership is unknown: $logical"
		printf '%s\n' "$logical" >> "$WORK/staging-files"
	done < "$WORK/raw-staging"
	return 0
}

# Payload from the validated manifest. Fills payload actions:
# path|action (delete, delete-changed, preserve, gone)
plan_manifest_payload() {
	: > "$WORK/payload-plan"
	: > "$WORK/preserved"
	: > "$WORK/init-sha"
	while IFS='|' read -r path mode uid gid sha source state; do
		[ -n "$path" ] || continue
		logical_path_valid "$path" || die 6 "invalid path in manifest: $path"
		payload_source_allowed "$source" || die 6 "manifest source is outside the allowlist: $source"
		[ "$path" = "$(payload_target_for "$source")" ] || die 6 "manifest target is outside the allowlist: $path"
		[ "$mode" = "$(payload_mode_for "$source")" ] || die 6 "manifest mode does not match the allowlist: $path"
		[ "$uid" = 0 ] && [ "$gid" = 0 ] || die 6 "manifest uid/gid is invalid: $path"
		[ "$source" = etc/init.d/vpnmanager ] && printf '%s' "$sha" > "$WORK/init-sha"
		path_parents_safe "$path" || die 4 "symlink in a parent directory of payload path: $path"
		full="$(rp "$path")"
		if ! path_exists "$full" && ! [ -L "$full" ]; then
			printf '%s|gone\n' "$path" >> "$WORK/payload-plan"
			continue
		fi
		[ -L "$full" ] && die 4 "payload path is a symlink: $path"
		[ -f "$full" ] || die 4 "payload path is not a regular file: $path"
		uid_now=$(path_uid "$full") || die 4 "cannot resolve the owner of payload path: $path"
		[ "$uid_now" = 0 ] || die 4 "payload path is not owned by uid 0: $path (uid $uid_now)"
		apk_owner_state "$full"
		[ "$?" -eq 1 ] || die 4 "payload path is APK-owned or ownership is unknown: $path"
		actual=$(file_hash "$full")
		if [ "$path" = /etc/init.d/vpnmanager ] && [ "$actual" != "$sha" ]; then
			die 4 "Test Build init changed; refusing to execute or delete other files through it"
		fi
		if [ "$actual" = "$sha" ]; then
			printf '%s|delete\n' "$path" >> "$WORK/payload-plan"
			continue
		fi
		if [ "$ALL" -eq 1 ]; then
			printf '%s|delete-changed\n' "$path" >> "$WORK/payload-plan"
		else
			printf '%s|preserve\n' "$path" >> "$WORK/payload-plan"
			printf '%s\n' "$path" >> "$WORK/preserved"
		fi
	done < "$WORK/manifest-files"
	return 0
}

# Fixed payload allowlist for --all with a missing or unusable manifest.
plan_allowlist_payload() {
	: > "$WORK/allow-payload"
	payload_sources > "$WORK/allow-sources"
	while IFS= read -r source; do
		[ -n "$source" ] || continue
		logical=$(payload_target_for "$source")
		path_parents_safe "$logical" || die 4 "symlink in a parent directory of payload path: $logical"
		full="$(rp "$logical")"
		if ! path_exists "$full" && ! [ -L "$full" ]; then
			continue
		fi
		[ -L "$full" ] && die 4 "payload path is a symlink: $logical"
		[ -f "$full" ] || die 4 "payload path is not a regular file: $logical"
		uid=$(path_uid "$full") || die 4 "cannot resolve the owner of payload path: $logical"
		[ "$uid" = 0 ] || die 4 "payload path is not owned by uid 0: $logical (uid $uid)"
		apk_owner_state "$full"
		[ "$?" -eq 1 ] || die 4 "payload path is APK-owned or ownership is unknown: $logical"
		printf '%s\n' "$logical" >> "$WORK/allow-payload"
	done < "$WORK/allow-sources"
	return 0
}

prepare_dirs() {
	mode="$1"
	if [ "$mode" = all ]; then
		{ data_dirs; staging_dirs; } | LC_ALL=C sort -r -u > "$WORK/remove-dirs"
	else
		staging_dirs > "$WORK/remove-dirs.unsorted"
		LC_ALL=C sort -r -u "$WORK/remove-dirs.unsorted" > "$WORK/remove-dirs"
	fi
}

print_payload_plan() {
	while IFS='|' read -r path action; do
		[ -n "$path" ] || continue
		case "$action" in
			delete) log "  payload delete: $path" ;;
			delete-changed) log "  payload delete (changed in --all): $path" ;;
			preserve) log "  payload preserve (changed): $path" ;;
			gone) log "  payload already absent: $path" ;;
		esac
	done < "$WORK/payload-plan"
}

print_data_plan() {
	label="$1"; file="$2"
	if [ -s "$file" ]; then
		log "$label:"
		while IFS= read -r item; do
			[ -n "$item" ] || continue
			log "  $item"
		done < "$file"
	else
		log "$label: none present"
	fi
}

print_cron_plan() {
	if [ "${1:-ordinary}" = all ]; then
		lines=$(cron_owned_lines)
		label="owned cron lines to remove from /etc/crontabs/root (other lines preserved)"
	else
		lines=$(cron_logrotate_lines)
		label="owned logrotate cron line to remove from /etc/crontabs/root (other lines preserved)"
	fi
	if [ -n "$lines" ]; then
		log "$label:"
		printf '%s\n' "$lines" | while IFS= read -r line; do
			log "  $line"
		done
	else
		log "owned cron lines: none present"
	fi
}

# ---------- mutation helpers ----------

delete_regular_file() {
	logical="$1"
	full="$(rp "$logical")"
	if ! path_exists "$full" && ! [ -L "$full" ]; then
		return 0
	fi
	if ! path_parents_safe "$logical"; then
		warn "leftover (unsafe parent): $logical"
		add_leftover "$logical"
		return 1
	fi
	if [ -L "$full" ] || [ ! -f "$full" ]; then
		warn "leftover (type changed): $logical"
		add_leftover "$logical"
		return 1
	fi
	uid=$(path_uid "$full") || { warn "leftover (owner unknown): $logical"; add_leftover "$logical"; return 1; }
	if [ "$uid" != 0 ]; then
		warn "leftover (not owned by uid 0): $logical"
		add_leftover "$logical"
		return 1
	fi
	apk_owner_state "$full"
	if [ "$?" -ne 1 ]; then
		warn "leftover (APK-owned or ownership unknown): $logical"
		add_leftover "$logical"
		return 1
	fi
	if ! rm -f "$full" 2>/dev/null; then
		warn "leftover (delete failed): $logical"
		add_leftover "$logical"
		return 1
	fi
	return 0
}

delete_list() {
	while IFS= read -r item; do
		[ -n "$item" ] || continue
		delete_regular_file "$item"
	done < "$1"
}

remove_empty_dirs() {
	while IFS= read -r logical; do
		[ -n "$logical" ] || continue
		full="$(rp "$logical")"
		if ! path_exists "$full" && ! [ -L "$full" ]; then
			continue
		fi
		if [ -L "$full" ] || [ ! -d "$full" ]; then
			warn "leftover (directory type changed): $logical"
			add_leftover "$logical"
			continue
		fi
		if ! rmdir "$full" 2>/dev/null; then
			warn "leftover (directory not empty or cannot be removed): $logical"
			add_leftover "$logical"
		fi
	done < "$1"
}

remove_created_dirs() {
	[ -s "$WORK/created-dirs" ] || return 0
	LC_ALL=C sort -r -u "$WORK/created-dirs" > "$WORK/created-dirs.sorted"
	while IFS= read -r logical; do
		[ -n "$logical" ] || continue
		case "$logical" in
			/etc|/usr|/lib|/var|/tmp|/www) continue ;;
		esac
		full="$(rp "$logical")"
		if ! path_exists "$full" && ! [ -L "$full" ]; then
			continue
		fi
		if [ -L "$full" ] || [ ! -d "$full" ]; then
			warn "leftover (created directory type changed): $logical"
			add_leftover "$logical"
			continue
		fi
		if ! rmdir "$full" 2>/dev/null; then
			warn "leftover (created directory not empty): $logical"
			add_leftover "$logical"
		fi
	done < "$WORK/created-dirs.sorted"
	return 0
}

print_success_or_fail_after_mutation() {
	if [ "$(leftover_count)" -ne 0 ]; then
		print_leftovers
		mark_partial
		die 8 "cleanup is incomplete; recovery information was preserved"
	fi
}

finish_manifest_removal() {
	if manifest_dir_has_other_entries "$MANIFEST_DIR" "$MANIFEST"; then
		warn "leftover: /etc/vpnmanager-test contains entries other than manifest.json"
		add_leftover /etc/vpnmanager-test
		print_leftovers
		mark_partial
		die 8 "cleanup is incomplete; manifest directory was preserved"
	fi
	if path_exists "$MANIFEST" || [ -L "$MANIFEST" ]; then
		rm -f "$MANIFEST" 2>/dev/null || { warn "cannot remove manifest"; mark_partial; die 8 "cannot remove manifest"; }
	fi
	if path_exists "$MANIFEST_DIR" || [ -L "$MANIFEST_DIR" ]; then
		is_real_dir "$MANIFEST_DIR" || { warn "manifest directory is not a real directory"; die 8 "cannot remove manifest directory"; }
		rmdir "$MANIFEST_DIR" 2>/dev/null || { warn "cannot remove /etc/vpnmanager-test"; die 8 "cannot remove manifest directory"; }
	fi
	return 0
}

# ---------- mode: --all with missing or unusable manifest ----------

run_full_without_valid_manifest() {
	reject_apk_packages
	reject_rc_autostart
	crontab_preflight
	check_managed_roots
	geodata_preflight
	require_install_inactive
	require_policy_clean
	firewall_full_preflight
	plan_data_cleanup
	plan_staging_cleanup
	plan_allowlist_payload
	prepare_dirs all
	VPNM_FW_INCLUDE_BEFORE=0
	firewall_include_exists && VPNM_FW_INCLUDE_BEFORE=1

	: > "$WORK/leftovers"
	log "mode: full cleanup (explicit owned inventory; no usable manifest)"
	log "VPN Manager data and runtime files that will be removed:"
	if [ -s "$WORK/data-files" ]; then
		while IFS= read -r item; do log "  $item"; done < "$WORK/data-files"
	else
		log "  none present"
	fi
	print_data_plan "known installer staging files that will be removed" "$WORK/staging-files"
	print_data_plan "allowlisted Test Build payload that will be removed" "$WORK/allow-payload"
	print_cron_plan all
	log "unknown files, symlinks and symlink targets are preserved; directories are removed only with rmdir when empty"
	log "firewall: confirmed full removal reloads the native firewall only when the owned include or admission rule is present; /var/run/fw4.state is not edited"
	if [ "$DRY" -eq 1 ]; then
		log "dry-run: no changes were made"
		exit 0
	fi

	confirm_full_removal

	delete_list "$WORK/data-files"
	delete_list "$WORK/staging-files"
	delete_list "$WORK/allow-payload"
	cleanup_full_firewall 0
	remove_empty_dirs "$WORK/remove-dirs"

	if [ "$(leftover_count)" -ne 0 ]; then
		print_leftovers
		die 8 "cleanup is incomplete; unknown content was preserved"
	fi

	if ! remove_owned_cron; then
		die 8 "cannot remove owned cron lines"
	fi

	# Unusable manifest is preserved byte-for-byte while cleanup is incomplete and
	# removed last after all other owned cleanup succeeded.
	if manifest_dir_has_other_entries "$MANIFEST_DIR" "$MANIFEST"; then
		warn "leftover: /etc/vpnmanager-test contains entries other than manifest.json"
		die 8 "cleanup is incomplete; manifest directory was preserved"
	fi
	if path_exists "$MANIFEST" || [ -L "$MANIFEST" ]; then
		if [ -L "$MANIFEST" ] || [ ! -f "$MANIFEST" ]; then
			die 6 "manifest is not a regular file and is preserved"
		fi
		rm -f "$MANIFEST" 2>/dev/null || die 8 "cannot remove unusable manifest"
	fi
	if path_exists "$MANIFEST_DIR" || [ -L "$MANIFEST_DIR" ]; then
		is_real_dir "$MANIFEST_DIR" || die 8 "manifest directory is not a real directory"
		rmdir "$MANIFEST_DIR" 2>/dev/null || die 8 "cannot remove /etc/vpnmanager-test"
	fi

	sync 2>/dev/null || true
	for root in $ROOTS; do
		full="$(rp "$root")"
		if path_exists "$full" || [ -L "$full" ]; then
			warn "leftover after full cleanup: $root"
			die 8 "full cleanup is incomplete"
		fi
	done
	log "full cleanup complete; all owned resources were removed"
	exit 0
}

# ---------- classify manifest ----------

MANIFEST_KIND=missing
if path_exists "$MANIFEST" || [ -L "$MANIFEST" ]; then
	is_regular "$MANIFEST" || die 6 "manifest is not a regular file: /etc/vpnmanager-test/manifest.json"
	if helper_ready && "$HELPER" validate-manifest "$MANIFEST" >/dev/null 2>&1; then
		if manifest_status_consistent "$MANIFEST"; then
			MANIFEST_KIND=valid
		elif [ "$ALL" -eq 1 ]; then
			MANIFEST_KIND=unusable
		else
			die 6 "manifest status and file states are inconsistent: /etc/vpnmanager-test/manifest.json"
		fi
	else
		if [ "$ALL" -eq 1 ]; then
			MANIFEST_KIND=unusable
		else
			die 6 "manifest is invalid or the manifest helper is unavailable: /etc/vpnmanager-test/manifest.json"
		fi
	fi
elif [ "$ALL" -eq 0 ]; then
	die 6 "Test Build manifest is absent: /etc/vpnmanager-test/manifest.json"
fi

if [ "$MANIFEST_KIND" != valid ]; then
	if [ "$ALL" -ne 1 ]; then
		die 6 "manifest is invalid or absent; ordinary removal refuses"
	fi
	run_full_without_valid_manifest
fi

# ---------- valid manifest mode ----------
manifest_validate "$MANIFEST"
manifest_status_consistent "$MANIFEST" || die 6 "manifest status and file states are inconsistent"
STATUS=$(manifest_get "$MANIFEST" status)
case "$STATUS" in
	installing)
		die 6 "manifest is in installing state; finish the installation first"
		;;
	removing)
		if [ "$ALL" -ne 1 ]; then
			die 8 "a previous full cleanup was interrupted; use --all to continue"
		fi
		;;
	partial-remove)
		has_preserved=$(manifest_files "$MANIFEST" | awk -F'|' '$7=="preserved" {print $1; exit}')
		if [ -n "$has_preserved" ] && [ "$ALL" -ne 1 ]; then
			die 8 "manifest partial-remove has preserved files; use --all or resolve them manually"
		fi
		;;
	installed) ;;
	*) die 6 "unsupported manifest status: $STATUS" ;;
esac

manifest_files "$MANIFEST" > "$WORK/manifest-files"
manifest_dirs "$MANIFEST" > "$WORK/created-dirs"

reject_apk_packages
reject_rc_autostart
crontab_preflight

if [ "$ALL" -eq 1 ]; then
	check_managed_roots
fi
geodata_preflight
require_removal_ready_for_stop
require_policy_clean
if [ "$ALL" -eq 1 ]; then
	firewall_full_preflight
else
	require_admission_absent
fi

plan_manifest_payload
plan_staging_cleanup
if [ "$ALL" -eq 1 ]; then
	plan_data_cleanup
	prepare_dirs all
	VPNM_FW_INCLUDE_BEFORE=0
	firewall_include_exists && VPNM_FW_INCLUDE_BEFORE=1
else
	prepare_dirs staging
fi

: > "$WORK/leftovers"
if [ "$ALL" -eq 1 ]; then
	log "mode: full cleanup --all (Test Build and owned VPN Manager data)"
	print_payload_plan
	print_data_plan "VPN Manager data and runtime files that will be removed" "$WORK/data-files"
	print_data_plan "known installer staging files that will be removed" "$WORK/staging-files"
else
	log "mode: ordinary removal (Test Build payload; user data, logs, runtime and locks preserved)"
	print_payload_plan
	print_data_plan "known installer staging files that will be removed" "$WORK/staging-files"
	log "preserved user data: /etc/vpnmanager/, GeoData registry and assets, last-good snapshots, logs and runtime/locks"
	log "preserved subscription autoupdate cron line (if present)"
fi
if [ "$ALL" -eq 1 ]; then print_cron_plan all; else print_cron_plan ordinary; fi
if [ -s "$WORK/preserved" ]; then
	log "changed payload files will be preserved and reported (exit 8):"
	while IFS= read -r item; do [ -n "$item" ] && log "  $item"; done < "$WORK/preserved"
fi
log "unknown files, symlinks and symlink targets are preserved; directories are removed only with rmdir when empty"
if [ "$ALL" -eq 1 ]; then
	log "firewall: confirmed full removal reloads the native firewall only when the owned include or admission rule is present; /var/run/fw4.state is not edited"
else
	log "firewall: no fw4 reload/restart is performed; the admission rule was verified absent before removal"
fi
if [ "$DRY" -eq 1 ]; then
	log "dry-run: no changes were made"
	exit 0
fi

if [ "$ALL" -eq 1 ]; then
	confirm_full_removal
	if ! manifest_set_status "$MANIFEST" removing; then
		die 8 "cannot record removing status in manifest"
	fi
fi

# Stop the verified Test Build service. Never execute a changed init script.
init_sha=""
[ -f "$WORK/init-sha" ] && init_sha=$(cat "$WORK/init-sha")
stop_verified_service "$init_sha"
require_all_inactive
require_policy_clean

# Delete payload files with matching SHA (and changed files in --all).
# Keep the manifest helper until the manifest no longer needs status updates,
# so partial-remove can still be recorded after any later failure.
: > "$WORK/deferred-helper"
while IFS='|' read -r path action; do
	[ -n "$path" ] || continue
	case "$action" in
		delete|delete-changed)
			if [ "$path" = "$HELPER_LOGICAL" ]; then
				printf '%s\n' "$path" > "$WORK/deferred-helper"
			else
				delete_regular_file "$path"
			fi
			;;
	esac
done < "$WORK/payload-plan"

if [ "$ALL" -ne 1 ] && [ -s "$WORK/preserved" ]; then
	while IFS= read -r path; do
		[ -n "$path" ] || continue
		manifest_set_file_state "$MANIFEST" "$path" preserved 2>/dev/null || true
	done < "$WORK/preserved"
	mark_partial
	while IFS= read -r path; do
		[ -n "$path" ] || continue
		warn "preserved changed payload file: $path"
	done < "$WORK/preserved"
	die 8 "ordinary removal is partial; changed payload was preserved and data was not touched"
fi

if [ "$ALL" -eq 1 ]; then
	cleanup_full_firewall 1
fi

# Remove owned data/staging files and empty directories.
if [ "$ALL" -eq 1 ]; then
	delete_list "$WORK/data-files"
fi
delete_list "$WORK/staging-files"
remove_empty_dirs "$WORK/remove-dirs"

if [ "$(leftover_count)" -ne 0 ]; then
	print_leftovers
	mark_partial
	die 8 "cleanup is incomplete; recovery information was preserved"
fi

if [ "$ALL" -eq 1 ]; then
	if ! remove_owned_cron; then
		mark_partial
		die 8 "cannot remove owned cron lines; manifest was preserved for retry"
	fi
else
	if ! remove_logrotate_cron; then
		mark_partial
		die 8 "cannot remove owned logrotate cron line; manifest was preserved for retry"
	fi
fi

if manifest_dir_has_other_entries "$MANIFEST_DIR" "$MANIFEST"; then
	warn "leftover: /etc/vpnmanager-test contains entries other than manifest.json"
	add_leftover /etc/vpnmanager-test
	print_leftovers
	mark_partial
	die 8 "cleanup is incomplete; manifest directory was preserved"
fi

# All other cleanup succeeded. Record partial-remove before deleting the helper
# so any finalization failure still leaves valid recovery information.
manifest_set_status "$MANIFEST" partial-remove || die 8 "cannot record partial-remove status before finalization"
if [ -s "$WORK/deferred-helper" ]; then
	while IFS= read -r path; do
		[ -n "$path" ] || continue
		delete_regular_file "$path"
	done < "$WORK/deferred-helper"
fi
remove_created_dirs
if [ "$(leftover_count)" -ne 0 ]; then
	print_leftovers
	die 8 "cleanup is incomplete; the manifest helper or created directories could not be removed"
fi

finish_manifest_removal
sync 2>/dev/null || true

if [ "$ALL" -eq 1 ]; then
	for root in $ROOTS; do
		full="$(rp "$root")"
		if path_exists "$full" || [ -L "$full" ]; then
			warn "leftover after full cleanup: $root"
			die 8 "full cleanup is incomplete"
		fi
	done
	log "full cleanup complete; all owned resources were removed"
else
	log "Test Build removed; /etc/vpnmanager/, GeoData, logs, runtime and locks were preserved"
	log "keep.d was removed as payload: sysupgrade will not protect VPN Manager data until a Test Build or APK is installed again"
fi
exit 0
