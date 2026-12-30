#!/bin/sh
# Test Build remover. Совместим с BusyBox ash.
# Обычный режим требует действительный manifest и сохраняет данные.
# --all удаляет известные файлы данных и allowlist payload; неизвестные объекты
# и symlinks сохраняются, каталоги удаляются только пустыми через rmdir.
set -u

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
. "$SCRIPT_DIR/lib/common.sh"

usage() {
	cat <<'EOF'
usage: tools/test-remove.sh [--dry-run] [--all [--confirm-delete-data]] [--help]
  --dry-run              показать план и ничего не менять
  --all                  полная очистка Test Build и данных приложения
  --confirm-delete-data  подтверждение --all без TTY
  --help                 эта справка
EOF
}

DRY=0; ALL=0; CONFIRM=0
while [ "$#" -gt 0 ]; do
	case "$1" in
		--dry-run) DRY=1; shift ;;
		--all) ALL=1; shift ;;
		--confirm-delete-data) CONFIRM=1; shift ;;
		--help) usage; exit 0 ;;
		*) fail 2 "неизвестный аргумент: $1" ;;
	esac
done
[ "$CONFIRM" -eq 0 ] || [ "$ALL" -eq 1 ] || fail 2 "--confirm-delete-data допустим только с --all"

require_root
for cmd in cp mv rm rmdir mkdir chmod sha256sum sync awk sed grep sort mktemp find readlink ls cmp; do
	require_cmd "$cmd"
done
is_test_root || require_cmd apk
is_test_root || require_cmd flock
is_test_root || require_cmd pidof

ROOTS="/etc/vpnmanager /etc/vpnmanager-test /tmp/vpnmanager-test /var/log/vpnmanager /tmp/vpnmanager /var/run/vpn-manager"
DATA_ROOTS="/etc/vpnmanager /var/log/vpnmanager /tmp/vpnmanager-test /tmp/vpnmanager /var/run/vpn-manager"
MANIFEST="$(manifest_path)"
MANIFEST_DIR="$(manifest_dir)"
INCLUDE_PATH="/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft"

WORK="$(mktemp -d "${TMPDIR:-/tmp}/vpm-remove.XXXXXX")" || fail 3 "mktemp недоступен"
cleanup() { rm -rf "$WORK"; }
trap cleanup EXIT HUP INT TERM

confirm_delete_data() {
	note "ВНИМАНИЕ: известные файлы данных в /etc/vpnmanager/ будут удалены, включая"
	note "настройки, подписки, профили, устройства, audit, backup, снимки last-good"
	note "и конфигурацию Xray. Неизвестные объекты и symlinks сохраняются."
	note "Если неизвестные объекты остаются, очистка завершается с кодом 8. Это необратимо."
	if [ "$CONFIRM" -eq 0 ]; then
		[ -t 0 ] || fail 7 "--all без TTY требует --confirm-delete-data"
		printf 'Введите фразу DELETE /etc/vpnmanager: '
		IFS= read -r answer || fail 7 "подтверждение не получено"
		[ "$answer" = "DELETE /etc/vpnmanager" ] || fail 7 "неверная фраза подтверждения"
	fi
}

admission_absent() {
	fw4_admission_loaded
	case "$?" in
		0) note "остаток: owned fw4 admission rule is still loaded"; return 1 ;;
		1) return 0 ;;
		*) note "состояние неизвестно: не удалось проверить owned fw4 admission rule"; return 1 ;;
	esac
}

check_managed_roots() {
	for root in $ROOTS; do
		target="$(p "$root")"
		if [ -e "$target" ] || [ -L "$target" ]; then
			[ -L "$target" ] && fail 4 "корневой путь является symlink: $root"
			[ -d "$target" ] || fail 4 "корневой путь не каталог: $root"
			# Ownership is verified before any deletion. `stat` is absent on the
			# target firmware, so the uid comes from the platform-native BusyBox
			# `ls -n` fallback in common.sh; an unreadable owner is a refusal,
			# never an implicit pass.
			root_uid=$(managed_root_uid "$root") || fail 4 "cannot resolve the owner of managed root: $root"
			[ "$root_uid" = "0" ] || fail 4 "managed root is not owned by uid 0: $root (uid $root_uid)"
		fi
	done
}

# The two ID formats produced by newSnapshotID() in internal/txn/workflow.go:
# lg-<32 lowercase hex> and lg-<signed decimal ns>-<signed decimal s>. The broader
# config.ValidSnapshotID() grammar is not used as a deletion rule.
snapshot_name_owned() {
	case "$1" in
		*.json) ;;
		*) return 1 ;;
	esac
	printf '%s\n' "$1" | grep -Eq '^lg-([0-9a-f]{32}\.json|-?(0|[1-9][0-9]*)--?(0|[1-9][0-9]*)\.json)$'
}

# Enumerate only direct regular child files of last-good/ that match the narrow
# rule. Never recurse; symlinks, directories and near-match names are preserved.
lastgood_snapshot_candidates() {
	local dir item name
	dir="$(p /etc/vpnmanager/last-good)"
	is_real_dir "$dir" || return 0
	for item in "$dir"/lg-*.json; do
		[ -e "$item" ] || [ -L "$item" ] || continue
		name=${item##*/}
		snapshot_name_owned "$name" || continue
		[ -L "$item" ] && continue
		[ -f "$item" ] || continue
		printf '/etc/vpnmanager/last-good/%s\n' "$name"
	done
}

# Fixed persistent, runtime, log and lock files from the current storage
# contract. schema.json is not created by the current Go storage code and is not
# part of this inventory.
fixed_data_files() {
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
/etc/vpnmanager/audit.jsonl
/etc/vpnmanager/audit.jsonl.1
/etc/vpnmanager/xray/config.json
/etc/vpnmanager/backup/config.json.pre-migration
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

fixed_data_dirs() {
	cat <<'EOF'
/etc/vpnmanager/xray
/etc/vpnmanager/backup
/etc/vpnmanager/last-good
/etc/vpnmanager
/tmp/vpnmanager/tx
/tmp/vpnmanager
/var/run/vpn-manager
/var/log/vpnmanager/xray
/var/log/vpnmanager
EOF
}

staging_files() {
	testbuild_sources | while IFS= read -r rel; do
		[ -n "$rel" ] || continue
		printf '/tmp/vpnmanager-test/%s\n' "$rel"
	done
}

staging_dirs() {
	testbuild_sources | while IFS= read -r rel; do
		[ -n "$rel" ] || continue
		d=${rel%/*}
		while [ -n "$d" ] && [ "$d" != "$rel" ]; do
			printf '/tmp/vpnmanager-test/%s\n' "$d"
			[ "$d" = "${d%/*}" ] && break
			d=${d%/*}
		done
	done
	printf '%s\n' /tmp/vpnmanager-test
}

# Preflight every candidate regular file before destructive mutation: parent
# components must not be symlinks and APK ownership must be conclusively absent.
# Symlinks and non-regular objects are preserved and are reported as leftovers
# by the later rmdir step.
collect_owned_files() {
	local raw out label logical target rc
	raw="$1"; out="$2"; label="$3"
	: > "$out"
	while IFS= read -r logical; do
		[ -n "$logical" ] || continue
		target="$(p "$logical")"
		[ -e "$target" ] || [ -L "$target" ] || continue
		[ -L "$target" ] && continue
		[ -f "$target" ] || continue
		testbuild_parents_safe "$logical" || continue
		apk_owner "$target"
		rc=$?
		[ "$rc" -eq 1 ] || fail 4 "$label: $logical"
		printf '%s\n' "$logical" >> "$out"
	done < "$raw"
}

prepare_data_cleanup() {
	: > "$WORK/data-files.raw"
	fixed_data_files >> "$WORK/data-files.raw"
	staging_files >> "$WORK/data-files.raw"
	lastgood_snapshot_candidates >> "$WORK/data-files.raw"
	collect_owned_files "$WORK/data-files.raw" "$WORK/data-files.txt" "файл данных принадлежит APK или ownership неизвестен"
	{ fixed_data_dirs; staging_dirs; } | LC_ALL=C sort -r -u > "$WORK/data-dirs.txt"
}

prepare_staging_cleanup() {
	staging_files > "$WORK/staging-files.raw"
	collect_owned_files "$WORK/staging-files.raw" "$WORK/staging-files.txt" "staging-файл принадлежит APK или ownership неизвестен"
	staging_dirs | LC_ALL=C sort -r -u > "$WORK/staging-dirs.txt"
}

remove_planned_files() {
	local files leftovers logical target
	files="$1"; leftovers="$2"
	: > "$leftovers"
	while IFS= read -r logical; do
		[ -n "$logical" ] || continue
		target="$(p "$logical")"
		[ -e "$target" ] || [ -L "$target" ] || continue
		if [ -L "$target" ] || [ ! -f "$target" ] || ! testbuild_parents_safe "$logical"; then
			printf '%s\n' "$logical" >> "$leftovers"
			continue
		fi
		require_not_apk_owned "$target"
		rm -f "$target" || printf '%s\n' "$logical" >> "$leftovers"
	done < "$files"
}

remove_planned_dirs() {
	local dirs leftovers logical target
	dirs="$1"; leftovers="$2"
	while IFS= read -r logical; do
		[ -n "$logical" ] || continue
		target="$(p "$logical")"
		[ -e "$target" ] || [ -L "$target" ] || continue
		if [ -L "$target" ] || [ ! -d "$target" ]; then
			printf '%s\n' "$logical" >> "$leftovers"
			continue
		fi
		rmdir "$target" 2>/dev/null || printf '%s\n' "$logical" >> "$leftovers"
	done < "$dirs"
}

remove_known_data() {
	remove_planned_files "$WORK/data-files.txt" "$WORK/data-leftovers.txt"
	remove_planned_dirs "$WORK/data-dirs.txt" "$WORK/data-leftovers.txt"
}

remove_known_staging() {
	remove_planned_files "$WORK/staging-files.txt" "$WORK/staging-leftovers.txt"
	remove_planned_dirs "$WORK/staging-dirs.txt" "$WORK/staging-leftovers.txt"
}

# Direct entries of the manifest directory other than manifest.json are unknown
# temporary artifacts and are preserved. No recursive scan is used.
manifest_dir_has_other_entries() {
	local dir manifest item
	dir="$1"; manifest="$2"
	[ -e "$dir" ] || [ -L "$dir" ] || return 1
	is_real_dir "$dir" || return 0
	for item in "$dir"/* "$dir"/.[!.]* "$dir"/..?*; do
		[ -e "$item" ] || [ -L "$item" ] || continue
		[ "$item" = "$manifest" ] && continue
		return 0
	done
	return 1
}

# Validate the fixed allowlist payload paths without a manifest. This is a
# limited ownership assumption, not proof of historical file provenance: an
# allowlisted regular file with safe non-symlink parents, root owner and no APK
# owner is eligible for --all cleanup.
plan_missing_manifest_payload() {
	local rel t target_logical target uid
	testbuild_sources > "$WORK/allowlist.txt"
	while IFS= read -r rel; do
		[ -n "$rel" ] || continue
		target_logical=$(testbuild_target_for "$rel") || fail 6 "source вне allowlist Test Build: $rel"
		safe_abs_path "$target_logical" || fail 4 "недопустимый путь allowlist: $target_logical"
		testbuild_parents_safe "$target_logical" || fail 4 "symlink в родительском каталоге цели: $target_logical"
		target="$(p "$target_logical")"
		[ -e "$target" ] || [ -L "$target" ] || continue
		[ -L "$target" ] && fail 4 "payload-путь является symlink: $target_logical"
		[ -f "$target" ] || fail 4 "payload-путь не является обычным файлом: $target_logical"
		uid=$(managed_root_uid "$target_logical") || fail 4 "cannot resolve the owner of payload path: $target_logical"
		[ "$uid" = "0" ] || fail 4 "payload path is not owned by uid 0: $target_logical (uid $uid)"
		require_not_apk_owned "$target"
		printf '%s\n' "$target_logical" >> "$WORK/all-payload.txt"
	done < "$WORK/allowlist.txt"
}

# Remove the manifest last. Unknown direct entries in its directory keep the
# manifest (recovery information) and return exit 8. Only rmdir removes the
# directory itself.
remove_manifest_last() {
	local mark_partial
	mark_partial="$1"
	if manifest_dir_has_other_entries "$MANIFEST_DIR" "$MANIFEST"; then
		if [ "$mark_partial" -eq 1 ]; then
			"$helper" set-status "$MANIFEST" partial-remove 2>/dev/null || true
		fi
		note "  остаток: каталог manifest содержит неизвестные объекты"
		fail 8 "неполная очистка: каталог manifest сохранён"
	fi
	if [ -e "$MANIFEST" ] || [ -L "$MANIFEST" ]; then
		rm -f "$MANIFEST" || fail 8 "не удалён manifest"
	fi
	if [ -e "$MANIFEST_DIR" ] || [ -L "$MANIFEST_DIR" ]; then
		{ is_real_dir "$MANIFEST_DIR" && rmdir "$MANIFEST_DIR" 2>/dev/null; } || fail 8 "не удалён каталог manifest"
	fi
}

# Full cleanup with a missing or unusable manifest. Uses only the explicit fixed
# data inventory, the fixed Test Build payload allowlist and the exact cron line.
remove_all_without_valid_manifest() {
	local root target item include_present admission_state admission_present
	require_no_apk_package
	require_no_rc_autostart
	crontab_preflight_check
	check_managed_roots
	prepare_data_cleanup
	process_state_check
	verify_no_policy_residuals
	policy_state=$?
	[ "$policy_state" -eq 0 ] || fail 8 "owned Policy Manager resources remain or cannot be inspected without a valid manifest; removal refuses without broad cleanup"

	: > "$WORK/all-plan.txt"
	: > "$WORK/all-roots.txt"
	: > "$WORK/all-payload.txt"
	for root in $ROOTS; do
		target="$(p "$root")"
		[ -e "$target" ] || [ -L "$target" ] || continue
		printf '%s\n' "$root" >> "$WORK/all-roots.txt"
	done
	while IFS= read -r item; do
		[ -n "$item" ] || continue
		printf '%s\n' "$item" >> "$WORK/all-plan.txt"
	done < "$WORK/data-files.txt"
	plan_missing_manifest_payload

	include_present=0
	if [ -e "$(p "$INCLUDE_PATH")" ] || [ -L "$(p "$INCLUDE_PATH")" ]; then
		include_present=1
	fi
	admission_present=0
	fw4_admission_loaded
	admission_state=$?
	case "$admission_state" in
		0)
			admission_present=1
			if [ "$include_present" -eq 0 ]; then
				# Without the owned include the rule may be a stale effect of a
				# failed reload. Only a clean state (no other roots or payload)
				# may reload and verify it away; data is never deleted first.
				for root in $DATA_ROOTS; do
					if [ -e "$(p "$root")" ] || [ -L "$(p "$root")" ]; then
						fail 8 "owned fw4 admission rule is loaded without an owned include or manifest; removal refuses without adopting it"
					fi
				done
				[ -s "$WORK/all-payload.txt" ] && fail 8 "owned fw4 admission rule is loaded without an owned include or manifest; removal refuses without adopting it"
			fi
			;;
		1) ;;
		*) fail 8 "cannot inspect the owned fw4 admission rule without a valid manifest; removal refuses (state unknown)" ;;
	esac

	note "Режим: ПОЛНАЯ ОЧИСТКА"
	if [ -s "$WORK/all-roots.txt" ] || [ -s "$WORK/all-payload.txt" ]; then
		note "Будут удалены управляемые корни (только известные файлы; неизвестные объекты сохраняются):"
		while IFS= read -r root; do note "  $root"; done < "$WORK/all-roots.txt"
		while IFS= read -r item; do note "  $item"; done < "$WORK/all-plan.txt"
		note "Будут удалены allowlist payload-файлы:"
		while IFS= read -r item; do note "  $item"; done < "$WORK/all-payload.txt"
	else
		note "удалять нечего; будет удалена только строка $VPNM_CRON_MARKER, если она есть"
	fi
	if [ "$DRY" -eq 1 ]; then
		note "dry-run: изменения не выполнялись"
		exit 0
	fi

	confirm_delete_data

	# 1. Данные, логи, staging и runtime. Каталог manifest сохраняется до конца.
	remove_known_data
	: > "$WORK/all-orphans.txt"
	while IFS= read -r item; do
		[ -n "$item" ] || continue
		printf '%s\n' "$item" >> "$WORK/all-orphans.txt"
	done < "$WORK/data-leftovers.txt"
	# 2. Payload вне корней строго по allowlist.
	while IFS= read -r item; do
		testbuild_parents_safe "$item" || fail 4 "symlink в родительском каталоге цели: $item"
		target="$(p "$item")"
		[ -e "$target" ] || [ -L "$target" ] || continue
		[ -L "$target" ] && fail 4 "payload-путь стал symlink: $item"
		[ -f "$target" ] || fail 4 "payload-путь не является обычным файлом: $item"
		require_not_apk_owned "$target"
		rm -f "$target" || printf '%s\n' "$item" >> "$WORK/all-orphans.txt"
	done < "$WORK/all-payload.txt"
	# 3. Firewall admission effect: after the allowlisted include removal, reload
	# the native firewall and verify the exact owned admission rule is absent.
	if [ "$include_present" -eq 1 ] || [ "$admission_present" -eq 1 ]; then
		if ! reload_firewall; then
			note "остаток: native firewall reload failed after include removal"
			fail 8 "native firewall reload failed; owned admission effect may remain"
		fi
		admission_absent || fail 8 "owned fw4 admission rule remains or cannot be inspected after reload"
	fi
	if manifest_dir_has_other_entries "$MANIFEST_DIR" "$MANIFEST"; then
		printf '%s\n' /etc/vpnmanager-test >> "$WORK/all-orphans.txt"
	fi
	if [ -s "$WORK/all-orphans.txt" ]; then
		while IFS= read -r item; do note "  остаток: $item"; done < "$WORK/all-orphans.txt"
		fail 8 "полная очистка не завершена"
	fi
	# 4. Remove only the exact owned cron line before the manifest directory is
	# removed. Cron failure exits here and keeps the unusable manifest marker
	# available for a safe retry.
	remove_logrotate_cron
	# 5. Final residual checks for every managed root except the manifest
	# directory, which still holds the recovery marker at this point.
	for root in $ROOTS; do
		[ "$root" = /etc/vpnmanager-test ] && continue
		if [ -e "$(p "$root")" ] || [ -L "$(p "$root")" ]; then
			fail 8 "после полной очистки остался корень: $root"
		fi
	done
	# 6. Manifest (possibly unusable) and its directory last, only after all
	# other cleanup and verification succeeded.
	remove_manifest_last 0
	sync
	for root in $ROOTS; do
		if [ -e "$(p "$root")" ] || [ -L "$(p "$root")" ]; then
			fail 8 "после полной очистки остался корень: $root"
		fi
	done
	note "полная очистка Test Build и данных завершена"
	exit 0
}

MANIFEST_KIND=missing
if [ -e "$MANIFEST" ] || [ -L "$MANIFEST" ]; then
	if ! is_regular "$MANIFEST"; then
		fail 6 "manifest не является обычным файлом: $MANIFEST"
	fi
	helper="$(helper_path)"
	if [ -x "$helper" ] && "$helper" validate-manifest "$MANIFEST" >/dev/null 2>&1; then
		MANIFEST_KIND=valid
	else
		if [ "$ALL" -eq 1 ]; then
			MANIFEST_KIND=unusable
		else
			fail 6 "manifest некорректен: $MANIFEST"
		fi
	fi
elif [ "$ALL" -eq 0 ]; then
	fail 6 "manifest Test Build отсутствует: $MANIFEST"
fi

if [ "$MANIFEST_KIND" != "valid" ]; then
	remove_all_without_valid_manifest
fi

STATUS=$(manifest_get "$MANIFEST" status)
case "$STATUS" in
	installing) fail 6 "manifest в состоянии installing; сначала завершите установку" ;;
	partial-remove)
		[ "$ALL" -eq 1 ] || fail 8 "manifest partial-remove: сохранённые файлы требуют решения владельца"
		;;
esac

require_no_apk_package
require_no_rc_autostart
crontab_preflight_check

# Проверка корней до любых удалений.
check_managed_roots

: > "$WORK/plan.txt"
: > "$WORK/payload.txt"
: > "$WORK/preserved.txt"
: > "$WORK/orphans.txt"

helper="$(helper_path)"
[ -x "$helper" ] || fail 6 "helper manifest недоступен"
"$helper" files "$MANIFEST" > "$WORK/manifest-files.txt" || fail 6 "не удалось прочитать manifest"
"$helper" dirs "$MANIFEST" > "$WORK/created-dirs.txt" || fail 6 "не удалось прочитать created_dirs"

is_under_root() {
	case "$1" in
		/etc/vpnmanager/*|/etc/vpnmanager-test/*|/tmp/vpnmanager-test/*|/var/log/vpnmanager/*|/tmp/vpnmanager/*|/var/run/vpn-manager/*) return 0 ;;
	esac
	return 1
}

# Payload: проверка типа, ownership и SHA до первого удаления.
while IFS='|' read -r path mode uid gid sha source state; do
	safe_abs_path "$path" || fail 6 "недопустимый путь в manifest: $path"
	# Удаление не доверяет путям манифеста: пара source/target обязана
	# совпасть с разрешённой раскладкой Test Build.
	expected_target=$(testbuild_target_for "$source") || fail 6 "manifest: source вне allowlist: $source"
	[ "$path" = "$expected_target" ] || fail 6 "manifest: цель вне allowlist: $path"
	# Symlink в любом существующем родительском каталоге цели запрещён до
	# первого удаления: иначе rm -f прошёл бы по ссылке в чужой каталог.
	testbuild_parents_safe "$path" || fail 4 "symlink в родительском каталоге цели: $path"
	target="$(p "$path")"
	if [ ! -e "$target" ] && [ ! -L "$target" ]; then
		printf '%s\n' "$path" >> "$WORK/payload.txt"
		continue
	fi
	[ -L "$target" ] && fail 4 "payload-путь является symlink: $path"
	[ -f "$target" ] || fail 4 "payload-путь не является обычным файлом: $path"
	require_not_apk_owned "$target"
	actual=$(sha256_file "$target")
	if [ "$actual" = "$sha" ]; then
		printf '%s|delete\n' "$path" >> "$WORK/payload.txt"
	elif [ "$ALL" -eq 1 ]; then
		printf '%s|delete-changed\n' "$path" >> "$WORK/payload.txt"
	else
		printf '%s|preserve\n' "$path" >> "$WORK/payload.txt"
		printf '%s\n' "$path" >> "$WORK/preserved.txt"
	fi
done < "$WORK/manifest-files.txt"

if [ "$ALL" -eq 1 ]; then
	prepare_data_cleanup
	cp "$WORK/data-files.txt" "$WORK/plan.txt"
else
	prepare_staging_cleanup
fi

# Admission inspection is fail-closed before any destructive change. PRESENT is
# allowed here because removal deletes the owned include and reloads fw4;
# UNKNOWN blocks both ordinary and full removal before payload/data deletion.
fw4_admission_loaded
[ "$?" -eq 2 ] && fail 8 "cannot inspect the owned fw4 admission rule; removal refuses (state unknown)"

# Проверка init-файла перед его исполнением.
init_line=$(awk -F'|' '$1 == "/etc/init.d/vpnmanager" {print; exit}' "$WORK/manifest-files.txt")
init="$(p /etc/init.d/vpnmanager)"
if [ -n "$init_line" ] && [ -e "$init" ]; then
	old_sha=$(printf '%s\n' "$init_line" | cut -d'|' -f5)
	[ "$(sha256_file "$init")" = "$old_sha" ] || fail 4 "Test Build init изменён; остановка через него запрещена"
fi

orphan_state_check

note "Режим: $([ "$ALL" -eq 1 ] && echo 'ПОЛНАЯ ОЧИСТКА' || echo 'обычное удаление')"
if [ "$ALL" -eq 1 ]; then
	note "Будут удалены известные файлы данных; неизвестные объекты сохраняются:"
	for root in $ROOTS; do
		[ -e "$(p "$root")" ] || [ -L "$(p "$root")" ] || continue
		note "  $root/"
	done
	if [ "$DRY" -eq 1 ]; then
		while IFS= read -r item; do note "  $item"; done < "$WORK/plan.txt"
	fi
else
	note "Данные /etc/vpnmanager/ сохраняются."
fi
while IFS='|' read -r path action; do
	[ -n "$path" ] || continue
	note "  payload $action: $path"
done < "$WORK/payload.txt"

if [ "$DRY" -eq 1 ]; then
	note "dry-run: изменения не выполнялись"
	exit 0
fi

if [ "$ALL" -eq 1 ]; then
	note "Изменённые файлы Test Build из manifest также будут удалены."
	confirm_delete_data
fi

stop_test_service
orphan_state_check
verify_no_policy_residuals
policy_state=$?
[ "$policy_state" -eq 0 ] || fail 8 "owned Policy Manager resources remain or cannot be inspected after the service stop; removal refuses without broad cleanup"

if [ "$ALL" -eq 1 ]; then
	# Родители payload могли измениться, пока сервис останавливался: до смены
	# статуса и до первого удаления все цели плана проверяются заново. Это
	# дополнение к проверке непосредственно перед каждым rm -f ниже.
	while IFS='|' read -r path _action; do
		[ -n "$path" ] || continue
		testbuild_parents_safe "$path" || fail 4 "symlink в родительском каталоге цели: $path"
	done < "$WORK/payload.txt"
	"$helper" set-status "$MANIFEST" removing || fail 8 "не записан статус removing"
	# 1. Известные данные приложения, логи, staging и runtime.
	remove_known_data
	while IFS= read -r x; do
		[ -n "$x" ] || continue
		printf '%s\n' "$x" >> "$WORK/orphans.txt"
	done < "$WORK/data-leftovers.txt"
	# 2. Payload вне корней.
	while IFS='|' read -r path action; do
		is_under_root "$path" && continue
		# Повторная проверка непосредственно перед удалением: родитель мог
		# стать symlink после предпроверки.
		testbuild_parents_safe "$path" || fail 4 "symlink в родительском каталоге цели: $path"
		target="$(p "$path")"
		[ -e "$target" ] || [ -L "$target" ] || continue
		[ -L "$target" ] && fail 4 "payload-путь стал symlink: $path"
		require_not_apk_owned "$target"
		rm -f "$target" || printf '%s\n' "$path" >> "$WORK/orphans.txt"
	done < "$WORK/payload.txt"
	# 3. Firewall admission include effect: remove the owned file first
	# (done in step 2), then reload the native firewall and verify the
	# owned admission rule is gone. Unrelated firewall state is untouched.
	if [ -e "$(p "$INCLUDE_PATH")" ]; then
		printf '%s\n' "$INCLUDE_PATH" >> "$WORK/orphans.txt"
	fi
	if ! reload_firewall; then
		"$helper" set-status "$MANIFEST" partial-remove || true
		note "остаток: native firewall reload failed after include removal"
		fail 8 "native firewall reload failed; owned admission effect may remain"
	fi
	if ! admission_absent; then
		"$helper" set-status "$MANIFEST" partial-remove || true
		fail 8 "owned fw4 admission rule remains or cannot be inspected after reload"
	fi
	if manifest_dir_has_other_entries "$MANIFEST_DIR" "$MANIFEST"; then
		printf '%s\n' /etc/vpnmanager-test >> "$WORK/orphans.txt"
	fi
	# 4. Manifest последним.
	[ -s "$WORK/orphans.txt" ] && {
		"$helper" set-status "$MANIFEST" partial-remove || true
		while IFS= read -r x; do note "  остаток: $x"; done < "$WORK/orphans.txt"
		fail 8 "полная очистка не завершена"
	}
	# Удалить только пустые каталоги, созданные установщиком; системные
	# родительские каталоги не трогаются.
	sort -r "$WORK/created-dirs.txt" | while IFS= read -r d; do
		case "$d" in
			/etc|/usr|/lib|/var|/tmp) continue ;;
		esac
		rmdir "$(p "$d")" 2>/dev/null || true
	done
	remove_logrotate_cron
	if manifest_dir_has_other_entries "$MANIFEST_DIR" "$MANIFEST"; then
		"$helper" set-status "$MANIFEST" partial-remove || true
		note "  остаток: каталог manifest содержит неизвестные объекты"
		fail 8 "полная очистка не завершена"
	fi
	rm -f "$MANIFEST" || fail 8 "не удалён manifest"
	if [ -e "$MANIFEST_DIR" ] || [ -L "$MANIFEST_DIR" ]; then
		{ is_real_dir "$MANIFEST_DIR" && rmdir "$MANIFEST_DIR" 2>/dev/null; } || fail 8 "не удалён каталог manifest"
	fi
	sync
	for root in $ROOTS; do
		if [ -e "$(p "$root")" ] || [ -L "$(p "$root")" ]; then
			fail 8 "после полной очистки остался корень: $root"
		fi
	done
	note "полная очистка Test Build и данных завершена"
	exit 0
fi

# Обычное удаление: только payload с совпадающим SHA.
while IFS='|' read -r path action; do
	[ "$action" = "delete" ] || continue
	# Повторная проверка непосредственно перед удалением.
	testbuild_parents_safe "$path" || fail 4 "symlink в родительском каталоге цели: $path"
	rm -f "$(p "$path")" || fail 8 "не удалён payload: $path"
done < "$WORK/payload.txt"
# Unowned rc.d links were refused in the preflight and are never deleted.
if ! reload_firewall; then
	"$helper" set-status "$MANIFEST" partial-remove || true
	fail 8 "native firewall reload failed; owned admission effect may remain"
fi
if ! admission_absent; then
	"$helper" set-status "$MANIFEST" partial-remove || true
	fail 8 "owned fw4 admission rule remains or cannot be inspected after reload"
fi
if [ -s "$WORK/preserved.txt" ]; then
	while IFS= read -r path; do
		"$helper" set-file-state "$MANIFEST" "$path" preserved || true
		note "сохранён изменённый файл: $path"
	done < "$WORK/preserved.txt"
	"$helper" set-status "$MANIFEST" partial-remove || true
	note "manifest сохранён: изменённые файлы требуют решения владельца"
	fail 8 "обычное удаление частично; данные не тронуты"
fi
remove_known_staging
if manifest_dir_has_other_entries "$MANIFEST_DIR" "$MANIFEST"; then
	printf '%s\n' /etc/vpnmanager-test >> "$WORK/staging-leftovers.txt"
fi
if [ -s "$WORK/staging-leftovers.txt" ]; then
	while IFS= read -r path; do note "  остаток: $path"; done < "$WORK/staging-leftovers.txt"
	"$helper" set-status "$MANIFEST" partial-remove || true
	note "manifest сохранён: неизвестные объекты в каталогах очистки требуют решения владельца"
	fail 8 "обычное удаление частично; данные не тронуты"
fi
remove_logrotate_cron
remove_manifest_last 1
sync
note "Test Build удалена; /etc/vpnmanager/, логи и runtime сохранены"
note "payload keep.d удалён: sysupgrade больше не защищает данные без APK/Test Build"
exit 0
