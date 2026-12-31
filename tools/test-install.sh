#!/bin/sh
# Test Build installer (non-APK, no autostart, no service start, no firewall
# activation). Compatible with POSIX sh / BusyBox ash.
set -u

SCRIPT_DIR=$(CDPATH= cd -P -- "$(dirname -- "$0")" && pwd)
. "$SCRIPT_DIR/lib/common.sh"

usage() {
	cat <<'EOF'
usage: tools/test-install.sh [--dry-run|--help]
  --dry-run  print the complete plan and change nothing
  --help     show this help
EOF
}

DRY=0
case "${1:-}" in
	--help) usage; exit 0 ;;
	--dry-run) DRY=1; shift ;;
	'') ;;
	*) die 2 "unknown argument: $1" ;;
esac
[ "$#" -eq 0 ] || die 2 "unexpected extra arguments"

require_root
require_commands cp mv rm mkdir chmod sha256sum sync awk sed grep sort mktemp find cut wc dirname cmp uniq date readlink ls head
is_test_root || require_commands chown apk flock pidof sleep

SRC="${VPNM_TEST_SRC:-build/test}"
BUILD_FILE="$SRC/BUILD"
LIST_FILE="$SRC/install-manifest.txt"
ROOT_SRC="$SRC/root"
is_real_dir "$SRC" || die 3 "Test Build source is missing or is a symlink: $SRC"
is_regular "$BUILD_FILE" || die 3 "BUILD is missing or is not a regular file: $BUILD_FILE"
is_regular "$LIST_FILE" || die 3 "install-manifest.txt is missing or is not a regular file: $LIST_FILE"
is_real_dir "$ROOT_SRC" || die 3 "source root is missing or is a symlink: $ROOT_SRC"

# The helper that parses the manifest is part of the source payload, so it is
# available before the first installation on a clean router.
if [ -n "${VPNM_TEST_HELPER:-}" ]; then
	HELPER="$VPNM_TEST_HELPER"
elif is_regular "$ROOT_SRC/usr/libexec/vpnmanager/vpmtestctl" && [ -x "$ROOT_SRC/usr/libexec/vpnmanager/vpmtestctl" ]; then
	HELPER="$ROOT_SRC/usr/libexec/vpnmanager/vpmtestctl"
else
	HELPER="$(rp /usr/libexec/vpnmanager/vpmtestctl)"
fi
helper_ready || die 3 "manifest helper is unavailable: $HELPER"

# ---------- validate BUILD ----------
BUILD_ID=""; VERSION=""; SOURCE_COMMIT=""; BUILT_AT=""
BUILD_GOOS=""; BUILD_GOARCH=""; BUILD_CGO=""
seen=" "
while IFS='=' read -r key value || [ -n "$key" ]; do
	[ -n "$key" ] || continue
	case "$key" in
		'#'*) continue ;;
	esac
	case "$seen" in
		*" $key "*) die 3 "duplicate BUILD field: $key" ;;
	esac
	seen="$seen$key "
	case "$key" in
		BUILD_ID) BUILD_ID="$value" ;;
		VERSION) VERSION="$value" ;;
		SOURCE_COMMIT) SOURCE_COMMIT="$value" ;;
		BUILT_AT) BUILT_AT="$value" ;;
		GOOS) BUILD_GOOS="$value" ;;
		GOARCH) BUILD_GOARCH="$value" ;;
		CGO_ENABLED) BUILD_CGO="$value" ;;
		*) die 3 "unknown BUILD field: $key" ;;
	esac
	case "$value" in
		*' '*|*'"'*|*"'"*|*'$'*|*'`'*) die 3 "invalid BUILD value for $key" ;;
	esac
done < "$BUILD_FILE"
printf '%s' "$BUILD_ID" | grep -Eq '^[A-Za-z0-9._-]{8,64}$' || die 3 "invalid BUILD_ID"
printf '%s' "$VERSION" | grep -Eq '^[0-9A-Za-z.+~_-]{1,64}$' || die 3 "invalid VERSION"
printf '%s' "$SOURCE_COMMIT" | grep -Eq '^[0-9a-f]{40}$' || die 3 "invalid SOURCE_COMMIT"
printf '%s' "$BUILT_AT" | grep -Eq '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$' || die 3 "invalid BUILT_AT"
[ -z "$BUILD_GOOS" ] || printf '%s' "$BUILD_GOOS" | grep -Eq '^[a-z0-9]{2,16}$' || die 3 "invalid GOOS"
[ -z "$BUILD_GOARCH" ] || printf '%s' "$BUILD_GOARCH" | grep -Eq '^[a-z0-9]{2,16}$' || die 3 "invalid GOARCH"
[ -z "$BUILD_CGO" ] || [ "$BUILD_CGO" = 0 ] || [ "$BUILD_CGO" = 1 ] || die 3 "invalid CGO_ENABLED"

if ! is_test_root; then
	[ -f /etc/openwrt_release ] || die 3 "OpenWrt release file is missing"
	if [ -n "$BUILD_GOARCH" ]; then
		case "$(uname -m)" in
			aarch64) host_goarch=arm64 ;;
			x86_64) host_goarch=amd64 ;;
			armv7l) host_goarch=arm ;;
			*) host_goarch=unknown ;;
		esac
		[ "$host_goarch" = "$BUILD_GOARCH" ] || die 3 "build architecture $BUILD_GOARCH does not match router architecture $host_goarch"
	fi
fi

WORK=$(mktemp -d "${TMPDIR:-/tmp}/vpm-install.XXXXXX") || die 3 "cannot create temporary work directory"
cleanup() { rm -rf "$WORK"; }
trap cleanup EXIT HUP INT TERM
: > "$WORK/old-dirs"

# ---------- validate install-manifest.txt and source payload ----------
: > "$WORK/plan"
: > "$WORK/paths"
: > "$WORK/sources"
line_no=0
while IFS= read -r line || [ -n "$line" ]; do
	line_no=$((line_no + 1))
	case "$line" in
		''|'#'*) continue ;;
	esac
	[ "$(printf '%s\n' "$line" | awk -F'|' '{print NF}')" = 6 ] || die 3 "install-manifest.txt line $line_no: expected 6 fields"
	path=$(printf '%s\n' "$line" | cut -d'|' -f1)
	mode=$(printf '%s\n' "$line" | cut -d'|' -f2)
	uid=$(printf '%s\n' "$line" | cut -d'|' -f3)
	gid=$(printf '%s\n' "$line" | cut -d'|' -f4)
	sha=$(printf '%s\n' "$line" | cut -d'|' -f5)
	rel=$(printf '%s\n' "$line" | cut -d'|' -f6)
	logical_path_valid "$path" || die 3 "invalid target path: $path"
	case "$rel" in
		/*|*..*|*//*|*/|*'|'*) die 3 "invalid source path: $rel" ;;
	esac
	payload_source_allowed "$rel" || die 3 "source is outside the Test Build allowlist: $rel"
	[ "$path" = "/$rel" ] || die 3 "target does not match the Test Build allowlist: $path"
	[ "$mode" = "$(payload_mode_for "$rel")" ] || die 3 "unexpected mode for $path: $mode"
	[ "$uid" = 0 ] && [ "$gid" = 0 ] || die 3 "only uid/gid 0:0 is supported: $path"
	printf '%s' "$sha" | grep -Eq '^[0-9a-f]{64}$' || die 3 "invalid SHA-256 for $path"
	source_file="$ROOT_SRC/$rel"
	is_regular "$source_file" || die 3 "source is missing or is not a regular file: $rel"
	[ "$(file_hash "$source_file")" = "$sha" ] || die 3 "source SHA-256 does not match the list: $rel"
	printf '%s\n' "$rel" >> "$WORK/sources"
	printf '%s\n' "$path" >> "$WORK/paths"
	printf '%s|%s|%s|%s|%s|%s|pending\n' "$path" "$mode" "$uid" "$gid" "$sha" "$rel" >> "$WORK/plan"
done < "$LIST_FILE"
[ -s "$WORK/plan" ] || die 3 "install-manifest.txt is empty"
[ -z "$(sort "$WORK/paths" | uniq -d)" ] || die 3 "duplicate target path in install-manifest.txt"
[ -z "$(sort "$WORK/sources" | uniq -d)" ] || die 3 "duplicate source in install-manifest.txt"
find "$ROOT_SRC" -type l -print | grep -q . && die 3 "symlink in source root is not allowed"
find "$ROOT_SRC" ! -type d ! -type f -print | grep -q . && die 3 "unsupported file type in source root"
find "$ROOT_SRC" -type f -print | sed "s#^$ROOT_SRC/##" | sort > "$WORK/root-files"
sort "$WORK/sources" > "$WORK/sources-sorted"
cmp -s "$WORK/sources-sorted" "$WORK/root-files" || die 3 "source root contains files not listed in install-manifest.txt"
payload_sources > "$WORK/all-sources"
find "$ROOT_SRC" -mindepth 1 -type d -print | sed "s#^$ROOT_SRC/##" | LC_ALL=C sort > "$WORK/root-dirs"
while IFS= read -r dir; do
	[ -n "$dir" ] || continue
	expected=0
	while IFS= read -r rel; do
		case "$rel" in "$dir"/*) expected=1; break ;; esac
	done < "$WORK/all-sources"
	[ "$expected" -eq 1 ] || die 3 "unexpected directory in source root: $dir"
done < "$WORK/root-dirs"

while IFS='|' read -r path mode uid gid sha rel state; do
	path_parents_safe "$path" || die 4 "symlink in a parent directory of target: $path"
done < "$WORK/plan"

# Deterministic build identity covers BUILD, the file list and every payload SHA.
{
	printf 'BUILD\n'
	cat "$BUILD_FILE"
	printf 'LIST\n'
	cat "$LIST_FILE"
	sort "$WORK/plan" | while IFS='|' read -r path mode uid gid sha rel state; do
		printf '%s|%s|%s|%s|%s\n' "$path" "$mode" "$uid" "$gid" "$sha"
	done
} > "$WORK/build-input"
BUILD_SHA=$(sha256sum "$WORK/build-input" | awk '{print $1}')

MANIFEST="$(rp /etc/vpnmanager-test/manifest.json)"
MANIFEST_DIR="$(rp /etc/vpnmanager-test)"
NOOP=0
RECOVERY=0

if path_exists "$MANIFEST" || [ -L "$MANIFEST" ] || path_exists "$MANIFEST_DIR"; then
	if path_exists "$MANIFEST_DIR" || [ -L "$MANIFEST_DIR" ]; then
		is_real_dir "$MANIFEST_DIR" || die 4 "/etc/vpnmanager-test exists but is not a real directory"
	fi
	if path_exists "$MANIFEST" || [ -L "$MANIFEST" ]; then
		is_regular "$MANIFEST" || die 6 "manifest is not a regular file: /etc/vpnmanager-test/manifest.json"
		manifest_validate "$MANIFEST"
		manifest_status_consistent "$MANIFEST" || die 6 "manifest status and file states are inconsistent"
		old_id=$(manifest_get "$MANIFEST" build_id)
		old_sha=$(manifest_get "$MANIFEST" build_sha256)
		old_status=$(manifest_get "$MANIFEST" status)
		[ "$old_id" = "$BUILD_ID" ] || die 4 "a different Test Build is installed: $old_id"
		[ "$old_sha" = "$BUILD_SHA" ] || die 4 "installed build_sha256 does not match this Test Build"
		case "$old_status" in
			installed)
				while IFS='|' read -r path mode uid gid sha rel state; do
					target="$(rp "$path")"
					is_regular "$target" || die 4 "installed file is missing or is not regular: $path"
					[ "$(file_hash "$target")" = "$sha" ] || die 4 "same build is installed but the file changed: $path; use test-remove.sh"
					reject_apk_owned "$target" "$path"
				done < "$WORK/plan"
				awk -F'|' 'BEGIN{OFS="|"} {$7="installed"; print}' "$WORK/plan" > "$WORK/plan.new" && mv "$WORK/plan.new" "$WORK/plan"
				NOOP=1
				;;
			installing|partial-install)
				RECOVERY=1
				manifest_dirs "$MANIFEST" > "$WORK/old-dirs"
				: > "$WORK/plan.recovered"
				while IFS='|' read -r path mode uid gid sha rel state; do
					target="$(rp "$path")"
					if path_exists "$target" || [ -L "$target" ]; then
						path_parents_safe "$path" || die 4 "symlink in a parent directory of target: $path"
						is_regular "$target" || die 4 "existing target is not a regular file during recovery: $path"
						[ "$(file_hash "$target")" = "$sha" ] || die 4 "existing target differs from this build during recovery: $path"
						reject_apk_owned "$target" "$path"
						state=installed
					else
						state=pending
					fi
					printf '%s|%s|%s|%s|%s|%s|%s\n' "$path" "$mode" "$uid" "$gid" "$sha" "$rel" "$state" >> "$WORK/plan.recovered"
				done < "$WORK/plan"
				mv "$WORK/plan.recovered" "$WORK/plan"
				;;
			*)
				die 4 "manifest status $old_status requires removal before installation"
				;;
		esac
	else
		# Manifest absent but its directory exists: only an empty real directory is harmless.
		for item in "$MANIFEST_DIR"/* "$MANIFEST_DIR"/.[!.]* "$MANIFEST_DIR"/..?*; do
			path_exists "$item" && die 4 "/etc/vpnmanager-test contains entries without a manifest"
		done
		if ! [ -e "$MANIFEST" ]; then
			while IFS='|' read -r path mode uid gid sha rel state; do
				path_exists "$(rp "$path")" && die 4 "target exists without a manifest: $path"
			done < "$WORK/plan"
		fi
	fi
fi
if ! path_exists "$MANIFEST" && ! path_exists "$MANIFEST_DIR"; then
	while IFS='|' read -r path mode uid gid sha rel state; do
		path_exists "$(rp "$path")" && die 4 "target exists without a manifest: $path"
	done < "$WORK/plan"
fi

# ---------- global preflight before the first mutation ----------
reject_apk_packages
reject_rc_autostart
geodata_preflight
while IFS='|' read -r path mode uid gid sha rel state; do
	target="$(rp "$path")"
	if path_exists "$target" || [ -L "$target" ]; then
		reject_apk_owned "$target" "$path"
	fi
done < "$WORK/plan"
require_install_inactive
crontab_preflight
policy_residuals_state
[ "$?" -eq 0 ] || die 8 "pre-existing Policy Manager resources remain or cannot be inspected; install refuses"
fw4_admission_state
rc=$?
case "$rc" in
	1) ;;
	0) die 8 "the owned firewall4 admission rule is still loaded; request an authorized firewall reload before installing" ;;
	*) die 8 "cannot inspect the owned firewall4 admission rule" ;;
esac

: > "$WORK/dirs"
: > "$WORK/allowed-dirs"
while IFS='|' read -r path mode uid gid sha rel state; do
	cur=${path%/*}
	while [ -n "$cur" ] && [ "$cur" != "/" ]; do
		printf '%s\n' "$cur" >> "$WORK/allowed-dirs"
		full="$(rp "$cur")"
		if path_exists "$full" || [ -L "$full" ]; then
			is_real_dir "$full" || die 4 "parent path is not a real directory: $cur"
		else
			printf '%s\n' "$cur" >> "$WORK/dirs"
		fi
		cur=${cur%/*}
	done
done < "$WORK/plan"
sort -u "$WORK/allowed-dirs" > "$WORK/allowed-dirs.sorted" && mv "$WORK/allowed-dirs.sorted" "$WORK/allowed-dirs"
# Recovery keeps the created_dirs recorded by the interrupted installation,
# but only exact payload parent directories from the allowlist are carried.
if [ -s "$WORK/old-dirs" ]; then
	while IFS= read -r old_dir; do
		[ -n "$old_dir" ] || continue
		grep -Fxq "$old_dir" "$WORK/allowed-dirs" || continue
		printf '%s\n' "$old_dir" >> "$WORK/dirs"
	done < "$WORK/old-dirs"
fi
sort -u "$WORK/dirs" > "$WORK/dirs.sorted" && mv "$WORK/dirs.sorted" "$WORK/dirs"

log "Test Build: $BUILD_ID ($VERSION), build_sha256=$BUILD_SHA"
log "payload: $(rows "$WORK/plan") file(s)"
while IFS='|' read -r path mode uid gid sha rel state; do
	if [ "$state" = installed ]; then
		log "  already $path"
	else
		log "  install $path mode=$mode sha=$sha"
	fi
done < "$WORK/plan"
log "cron: exactly one owned logrotate line in /etc/crontabs/root (other lines preserved)"
log "firewall: no fw4 reload/activation is performed; the admission rule stays inactive until an authorized reload or reboot"
log "GeoData: existing /etc/vpnmanager/geodata.json and /etc/vpnmanager/geodata/ data are preserved; GeoData assets are not part of the Test Build payload"
if [ "$DRY" -eq 1 ]; then
	log "dry-run: no changes were made"
	exit 0
fi

if [ "$NOOP" -eq 1 ]; then
	if ! ensure_logrotate_cron; then
		die 8 "cannot verify the owned logrotate cron line"
	fi
	reject_rc_autostart
	log "Test Build $BUILD_ID is already installed; no payload changes"
	exit 0
fi

# ---------- mutation ----------
if ! path_exists "$MANIFEST_DIR"; then
	mkdir -p "$MANIFEST_DIR" || die 8 "cannot create /etc/vpnmanager-test"
fi
is_real_dir "$MANIFEST_DIR" || die 8 "/etc/vpnmanager-test is not a real directory"
chmod 0700 "$MANIFEST_DIR" 2>/dev/null || die 8 "cannot set mode 0700 on /etc/vpnmanager-test"

write_manifest() {
	status="$1"
	tmp="$MANIFEST.tmp.$$"
	{
		printf '{\n'
		printf '  "manifest_version": 1,\n'
		printf '  "build_id": "%s",\n' "$BUILD_ID"
		printf '  "build_sha256": "%s",\n' "$BUILD_SHA"
		printf '  "version": "%s",\n' "$VERSION"
		printf '  "installed_at": "%s",\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
		printf '  "status": "%s",\n' "$status"
		printf '  "created_dirs": ['
		first=1
		while IFS= read -r d; do
			[ -n "$d" ] || continue
			[ "$first" -eq 1 ] || printf ', '
			printf '"%s"' "$d"
			first=0
		done < "$WORK/dirs"
		printf '],\n  "files": [\n'
		first=1
		while IFS='|' read -r path mode uid gid sha rel state; do
			[ -n "$path" ] || continue
			[ "$first" -eq 1 ] || printf ',\n'
			printf '    {"path": "%s", "mode": "%s", "uid": %s, "gid": %s, "sha256": "%s", "source": "%s", "state": "%s"}' \
				"$path" "$mode" "$uid" "$gid" "$sha" "$rel" "$state"
			first=0
		done < "$WORK/plan"
		printf '\n  ]\n}\n'
	} > "$tmp" || { rm -f "$tmp"; return 1; }
	chmod 0600 "$tmp" 2>/dev/null || { rm -f "$tmp"; return 1; }
	is_test_root || chown 0:0 "$tmp" 2>/dev/null || { rm -f "$tmp"; return 1; }
	sync "$tmp" 2>/dev/null || true
	mv "$tmp" "$MANIFEST" || { rm -f "$tmp"; return 1; }
	sync "$MANIFEST_DIR" 2>/dev/null || true
	return 0
}

mark_installed() {
	awk -F'|' -v p="$1" 'BEGIN{OFS="|"} $1==p {$7="installed"} {print}' "$WORK/plan" > "$WORK/plan.new" || return 1
	mv "$WORK/plan.new" "$WORK/plan" || return 1
	return 0
}

install_one() {
	path="$1"; mode="$2"; sha="$3"; rel="$4"
	target="$(rp "$path")"
	dir=${target%/*}
	mkdir -p "$dir" 2>/dev/null || return 1
	is_real_dir "$dir" || return 1
	path_parents_safe "$path" || return 1
	if path_exists "$target" || [ -L "$target" ]; then
		return 1
	fi
	tmp="$dir/.vpmtmp.$$"
	cp "$ROOT_SRC/$rel" "$tmp" 2>/dev/null || { rm -f "$tmp"; return 1; }
	if [ "$(file_hash "$tmp" 2>/dev/null)" != "$sha" ]; then
		rm -f "$tmp"
		return 1
	fi
	chmod "$mode" "$tmp" 2>/dev/null || { rm -f "$tmp"; return 1; }
	if ! is_test_root; then
		chown 0:0 "$tmp" 2>/dev/null || { rm -f "$tmp"; return 1; }
	fi
	sync "$tmp" 2>/dev/null || true
	if path_exists "$target" || [ -L "$target" ]; then
		rm -f "$tmp"
		return 1
	fi
	mv "$tmp" "$target" 2>/dev/null || { rm -f "$tmp"; return 1; }
	sync "$dir" 2>/dev/null || true
	return 0
}

write_manifest installing || die 8 "cannot write manifest in installing state"

install_pass() {
	pass="$1"
	while IFS='|' read -r path mode uid gid sha rel state; do
		[ "$state" = installed ] && continue
		skip=0
		case "$pass" in
			1)
				case "$path" in
					/etc/init.d/vpnmanager|/usr/sbin/vpnmand|/usr/bin/xray) skip=1 ;;
				esac ;;
			2)
				[ "$path" = /etc/init.d/vpnmanager ] || skip=1 ;;
			3)
				case "$path" in
					/usr/sbin/vpnmand|/usr/bin/xray) ;;
					*) skip=1 ;;
				esac ;;
		esac
		[ "$skip" -eq 1 ] && continue
		if ! install_one "$path" "$mode" "$sha" "$rel"; then
			write_manifest partial-install || true
			die 8 "installation interrupted at $path; manifest is partial-install and a rerun recovers matching files"
		fi
		mark_installed "$path" || { write_manifest partial-install || true; die 8 "cannot update manifest state for $path"; }
		write_manifest installing || { write_manifest partial-install || true; die 8 "cannot update manifest after installing $path"; }
	done < "$WORK/plan"
}

install_pass 1
install_pass 2
install_pass 3

if ! ensure_logrotate_cron; then
	write_manifest partial-install || true
	die 8 "cannot install the owned logrotate cron line; manifest is partial-install"
fi

write_manifest installed || die 8 "cannot write final manifest"
sync 2>/dev/null || true
reject_rc_autostart
log "Test Build installed; service was not started, autostart was not enabled, firewall was not reloaded"
exit 0
