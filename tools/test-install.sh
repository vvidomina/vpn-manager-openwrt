#!/bin/sh
# Test Build installer. Совместим с BusyBox ash. Не использует APK/UCI/autostart.
set -u

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
. "$SCRIPT_DIR/lib/common.sh"

usage() {
	cat <<'EOF'
usage: tools/test-install.sh [--dry-run|--help]
  --dry-run  показать полный план и ничего не менять
  --help     эта справка
EOF
}

DRY=0
case "${1:-}" in
	--help) usage; exit 0 ;;
	--dry-run) DRY=1; shift ;;
	'') ;;
	*) fail 2 "неизвестный аргумент: $1" ;;
esac
[ "$#" -eq 0 ] || fail 2 "лишние аргументы"

require_root
for cmd in cp mv rm mkdir chmod sha256sum sync awk sed grep sort mktemp find cut wc dirname cmp uniq date; do
	require_cmd "$cmd"
done
is_test_root || require_cmd chown
is_test_root || require_cmd apk
is_test_root || require_cmd flock
is_test_root || require_cmd pidof

SRC="${VPNM_TEST_SRC:-build/test}"
BUILD_FILE="$SRC/BUILD"
LIST_FILE="$SRC/install-manifest.txt"
ROOT_SRC="$SRC/root"
[ -d "$SRC" ] || fail 3 "источник Test Build не найден: $SRC"
is_regular "$BUILD_FILE" || fail 3 "BUILD не является обычным файлом: $BUILD_FILE"
is_regular "$LIST_FILE" || fail 3 "install-manifest.txt не является обычным файлом: $LIST_FILE"
is_real_dir "$ROOT_SRC" || fail 3 "root источника отсутствует или является symlink: $ROOT_SRC"

HELPER="$(helper_path)"
[ -x "$HELPER" ] || fail 3 "helper manifest не найден: $HELPER"

BUILD_ID=""; VERSION=""; SOURCE_COMMIT=""; BUILT_AT=""
# Необязательные поля сборки: их отсутствие допустимо (совместимость со старыми
# Test Build), но при наличии они обязаны называть целевую платформу.
BUILD_GOOS=""; BUILD_GOARCH=""; BUILD_CGO=""
while IFS='=' read -r key value; do
	case "$key" in
		''|\#*) continue ;;
		BUILD_ID) BUILD_ID="$value" ;;
		VERSION) VERSION="$value" ;;
		SOURCE_COMMIT) SOURCE_COMMIT="$value" ;;
		BUILT_AT) BUILT_AT="$value" ;;
		GOOS) BUILD_GOOS="$value" ;;
		GOARCH) BUILD_GOARCH="$value" ;;
		CGO_ENABLED) BUILD_CGO="$value" ;;
		*) fail 3 "неизвестное поле BUILD: $key" ;;
	esac
	case "$value" in
		*' '*|*'"'*|*"'"*|*'$'*|*'`'*|*'
'*) fail 3 "недопустимое значение BUILD для $key" ;;
	esac
done < "$BUILD_FILE"
printf '%s' "$BUILD_ID" | grep -Eq '^[A-Za-z0-9._-]{8,64}$' || fail 3 "недопустимый BUILD_ID"
printf '%s' "$VERSION" | grep -Eq '^[0-9A-Za-z.+~_-]{1,64}$' || fail 3 "недопустимый VERSION"
printf '%s' "$SOURCE_COMMIT" | grep -Eq '^[0-9a-f]{40}$' || fail 3 "недопустимый SOURCE_COMMIT"
printf '%s' "$BUILT_AT" | grep -Eq '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$' || fail 3 "недопустимый BUILT_AT"
[ -z "$BUILD_GOOS" ] || printf '%s' "$BUILD_GOOS" | grep -Eq '^[a-z0-9]{2,16}$' || fail 3 "недопустимый GOOS"
[ -z "$BUILD_GOARCH" ] || printf '%s' "$BUILD_GOARCH" | grep -Eq '^[a-z0-9]{2,16}$' || fail 3 "недопустимый GOARCH"
[ -z "$BUILD_CGO" ] || [ "$BUILD_CGO" = 0 ] || [ "$BUILD_CGO" = 1 ] || fail 3 "недопустимый CGO_ENABLED"

WORK="$(mktemp -d "${TMPDIR:-/tmp}/vpm-install.XXXXXX")" || fail 3 "mktemp недоступен"
cleanup() { rm -rf "$WORK"; }
trap cleanup EXIT HUP INT TERM

# План: path|mode|uid|gid|sha256|source|state
: > "$WORK/files.txt"
: > "$WORK/sources.txt"
: > "$WORK/dirs.txt"

line_no=0
while IFS= read -r line; do
	line_no=$((line_no + 1))
	case "$line" in
		''|\#*) continue ;;
	esac
	count=$(printf '%s\n' "$line" | awk -F'|' '{print NF}')
	[ "$count" = "6" ] || fail 3 "install-manifest.txt: строка $line_no: ожидается 6 полей"
	path=$(printf '%s\n' "$line" | cut -d'|' -f1)
	mode=$(printf '%s\n' "$line" | cut -d'|' -f2)
	uid=$(printf '%s\n' "$line" | cut -d'|' -f3)
	gid=$(printf '%s\n' "$line" | cut -d'|' -f4)
	sha=$(printf '%s\n' "$line" | cut -d'|' -f5)
	rel=$(printf '%s\n' "$line" | cut -d'|' -f6)
	safe_abs_path "$path" || fail 3 "недопустимый целевой путь: $path"
	safe_rel_path "$rel" || fail 3 "недопустимый source: $path"
	# Пути из манифеста не считаются доверенными: пара source/target обязана
	# совпасть с единственной разрешённой раскладкой Test Build.
	expected_target=$(testbuild_target_for "$rel") || fail 3 "source вне allowlist Test Build: $rel"
	[ "$path" = "$expected_target" ] || fail 3 "целевой путь вне allowlist Test Build: $path (для $rel ожидается $expected_target)"
	expected_mode=$(testbuild_mode_for "$rel")
	[ "$mode" = "$expected_mode" ] || fail 3 "недопустимый mode для $path: $mode (ожидается $expected_mode)"
	printf '%s' "$mode" | grep -Eq '^[0-7]{4}$' || fail 3 "недопустимый mode: $path"
	[ "$uid" = "0" ] && [ "$gid" = "0" ] || fail 3 "поддерживается только 0:0: $path"
	printf '%s' "$sha" | grep -Eq '^[0-9a-f]{64}$' || fail 3 "недопустимый SHA: $path"
	source_file="$ROOT_SRC/$rel"
	is_regular "$source_file" || fail 3 "source не является обычным файлом: $rel"
	actual=$(sha256_file "$source_file")
	[ "$actual" = "$sha" ] || fail 3 "SHA источника не совпадает: $rel"
	printf '%s\n' "$rel" >> "$WORK/sources.txt"
	printf '%s\n' "$path" >> "$WORK/paths.txt"
	printf '%s|%s|%s|%s|%s|%s|pending\n' "$path" "$mode" "$uid" "$gid" "$sha" "$rel" >> "$WORK/files.txt"
done < "$LIST_FILE"

[ -s "$WORK/files.txt" ] || fail 3 "install-manifest.txt пуст"
sort "$WORK/paths.txt" | uniq -d | grep -q . && fail 3 "повторяющийся целевой путь в install-manifest"
sort "$WORK/sources.txt" | uniq -d | grep -q . && fail 3 "повторяющийся source в install-manifest"
find "$ROOT_SRC" -type f -print | sed "s#^$ROOT_SRC/##" | sort > "$WORK/root-files.txt"
find "$ROOT_SRC" -type l -print | grep -q . && fail 3 "symlink в root источника запрещён"
# Только обычные файлы и каталоги: fifo/socket/устройство установить нельзя.
find "$ROOT_SRC" ! -type d ! -type f -print | grep -q . && fail 3 "неподдерживаемый тип файла в root источника"
sort "$WORK/sources.txt" > "$WORK/sources-sorted.txt"
cmp -s "$WORK/sources-sorted.txt" "$WORK/root-files.txt" || fail 3 "root содержит файлы, не перечисленные в install-manifest"
# В root не должно быть каталогов, не являющихся предками ни одного source
# разрешённой раскладки (пустой необязательный каталог допустим).
cat "$WORK/sources.txt" > "$WORK/dir-sources.txt"
testbuild_sources >> "$WORK/dir-sources.txt"
find "$ROOT_SRC" -mindepth 1 -type d -print | sed "s#^$ROOT_SRC/##" | LC_ALL=C sort > "$WORK/root-dirs.txt"
while IFS= read -r dir; do
	[ -n "$dir" ] || continue
	expected_dir=0
	while IFS= read -r src_rel; do
		case "$src_rel" in "$dir"/*) expected_dir=1; break ;; esac
	done < "$WORK/dir-sources.txt"
	[ "$expected_dir" -eq 1 ] || fail 3 "неожиданный каталог в root источника: $dir"
done < "$WORK/root-dirs.txt"
# Symlink в существующем родительском каталоге цели запрещён до любых изменений.
while IFS= read -r path; do
	testbuild_parents_safe "$path" || fail 4 "symlink в родительском каталоге цели: $path"
done < "$WORK/paths.txt"

# build_sha256 детерминированно покрывает BUILD, список и все payload-файлы.
{
	printf 'BUILD\n'; cat "$BUILD_FILE"
	printf 'LIST\n'; cat "$LIST_FILE"
	while IFS= read -r line; do
		printf '%s\n' "$line"
	done < "$WORK/files.txt" | sort | while IFS='|' read -r path mode uid gid sha rel state; do
		printf '%s|%s|%s|%s|%s\n' "$path" "$mode" "$uid" "$gid" "$sha"
	done
} > "$WORK/build-input.txt"
BUILD_SHA=$(sha256sum "$WORK/build-input.txt" | awk '{print $1}')

MANIFEST="$(manifest_path)"
MANIFEST_DIR="$(manifest_dir)"
RECOVERY=0
if [ -e "$MANIFEST" ] || [ -L "$MANIFEST" ]; then
	is_regular "$MANIFEST" || fail 6 "manifest не является обычным файлом: $MANIFEST"
	manifest_validate "$MANIFEST"
	old_id=$(manifest_get "$MANIFEST" build_id)
	old_sha=$(manifest_get "$MANIFEST" build_sha256)
	old_status=$(manifest_get "$MANIFEST" status)
	[ "$old_id" = "$BUILD_ID" ] || fail 4 "установлена другая Test Build: $old_id"
	[ "$old_sha" = "$BUILD_SHA" ] || fail 4 "build_sha256 не совпадает с установленной Test Build"
	case "$old_status" in
		installed)
			changed=0
			while IFS='|' read -r path mode uid gid sha rel state; do
				target="$(p "$path")"
				if ! is_regular "$target" || [ "$(sha256_file "$target")" != "$sha" ]; then
					changed=1
				fi
			done < "$WORK/files.txt"
			[ "$changed" -eq 0 ] || fail 4 "та же сборка установлена, но файлы изменены; требуется test-remove.sh"
			# A repeated install repairs a missing or duplicated rotation entry
			# without touching any unrelated crontab line.
			ensure_logrotate_cron
			note "Test Build $BUILD_ID уже установлена; изменений нет"
			exit 0
			;;
		installing|partial-install)
			RECOVERY=1
			;;
		*) fail 4 "manifest в состоянии $old_status; сначала завершите удаление" ;;
	esac
	# Восстановление: уже установленные файлы обязаны совпадать.
	if [ "$RECOVERY" -eq 1 ]; then
		helper="$(helper_path)"
		"$helper" files "$MANIFEST" > "$WORK/old-files.txt" || fail 6 "не удалось прочитать manifest"
		tmp_new="$WORK/files.new"
		: > "$tmp_new"
		while IFS='|' read -r path mode uid gid sha rel state; do
			old_state=$(awk -F'|' -v p="$path" '$1 == p {print $7}' "$WORK/old-files.txt")
			target="$(p "$path")"
			if [ -e "$target" ] || [ -L "$target" ]; then
				is_regular "$target" || fail 6 "целевой путь не является обычным файлом: $path"
				[ "$(sha256_file "$target")" = "$sha" ] || fail 6 "файл не совпадает с manifest: $path"
				state=installed
			else
				state=pending
			fi
			printf '%s|%s|%s|%s|%s|%s|%s\n' "$path" "$mode" "$uid" "$gid" "$sha" "$rel" "$state" >> "$tmp_new"
		done < "$WORK/files.txt"
		mv "$tmp_new" "$WORK/files.txt"
	fi
else
	# Целевые файлы без manifest не имеют доказанного владельца.
	while IFS='|' read -r path mode uid gid sha rel state; do
		target="$(p "$path")"
		if [ -e "$target" ] || [ -L "$target" ]; then
			fail 4 "целевой файл существует без manifest: $path"
		fi
	done < "$WORK/files.txt"
fi

require_no_apk_package
require_no_rc_autostart
while IFS='|' read -r path mode uid gid sha rel state; do
	target="$(p "$path")"
	if [ -e "$target" ] || [ -L "$target" ]; then
		require_not_apk_owned "$target"
		[ "$RECOVERY" -eq 1 ] || fail 4 "целевой файл уже существует: $path"
	fi
done < "$WORK/files.txt"
process_state_check
crontab_preflight_check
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

# Созданные установщиком каталоги (только отсутствующие до операции).
while IFS='|' read -r path mode uid gid sha rel state; do
	dir=$(dirname "$path")
	while [ "$dir" != "/" ] && [ "$dir" != "." ]; do
		target="$(p "$dir")"
		if [ ! -e "$target" ]; then
			printf '%s\n' "$dir" >> "$WORK/dirs.txt"
		fi
		dir=$(dirname "$dir")
	done
done < "$WORK/files.txt"
# BusyBox 1.37 sort has no -o option: sort to a separate file and move it
# back. Several payload files can share one newly created directory, so the
# manifest must not contain duplicate created_dirs.
sort -u "$WORK/dirs.txt" > "$WORK/dirs.sorted" || fail 3 "cannot sort created_dirs"
mv "$WORK/dirs.sorted" "$WORK/dirs.txt" || fail 3 "cannot write created_dirs"

note "Test Build: $BUILD_ID ($VERSION), build_sha256=$BUILD_SHA"
note "Payload: $(wc -l < "$WORK/files.txt") файл(ов)"
while IFS='|' read -r path mode uid gid sha rel state; do
	if [ "$state" = "installed" ]; then
		note "  already $path"
	else
		note "  install $path mode=$mode sha=$sha"
	fi
done < "$WORK/files.txt"
if [ "$DRY" -eq 1 ]; then
	note "cron: $(crontab_path) получит одну строку: $VPNM_CRON_LINE"
	note "dry-run: изменения не выполнялись"
	exit 0
fi

MANIFEST_DIR_CREATED=0
if [ ! -e "$MANIFEST" ]; then
	# Remember whether this run is the one that creates the directory: only then
	# may a failed chmod remove it again, and only while it is still empty.
	if [ ! -e "$MANIFEST_DIR" ] && [ ! -L "$MANIFEST_DIR" ]; then
		MANIFEST_DIR_CREATED=1
	fi
	mkdir -p "$MANIFEST_DIR" || fail 3 "не создан $MANIFEST_DIR"
fi
is_real_dir "$MANIFEST_DIR" || fail 3 "$MANIFEST_DIR не является реальным каталогом"
# A manifest directory readable by others is a silently weakened state: stop
# before anything is recorded, and do not leave the directory this run created.
if ! chmod 0700 "$MANIFEST_DIR" 2>/dev/null; then
	[ "$MANIFEST_DIR_CREATED" -eq 1 ] && rmdir "$MANIFEST_DIR" 2>/dev/null || true
	fail 8 "cannot set mode 0700 on $MANIFEST_DIR"
fi
STAGE="$(staging_dir)"
remove_tree "$STAGE" || fail 8 "не очищен staging $STAGE"
mkdir -p "$STAGE" || fail 3 "не создан staging $STAGE"
if ! chmod 0700 "$STAGE" 2>/dev/null; then
	remove_tree "$STAGE" || true
	fail 8 "cannot set mode 0700 on $STAGE"
fi

write_manifest() {
	status="$1"
	tmp="$MANIFEST.tmp.$$"
	{
		printf '{\n'
		printf '  "manifest_version": 1,\n'
		printf '  "build_id": "%s",\n' "$(json_escape "$BUILD_ID")"
		printf '  "build_sha256": "%s",\n' "$BUILD_SHA"
		printf '  "version": "%s",\n' "$(json_escape "$VERSION")"
		printf '  "installed_at": "%s",\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
		printf '  "status": "%s",\n' "$status"
		printf '  "created_dirs": ['
		first=1
		while IFS= read -r d; do
			[ -n "$d" ] || continue
			[ "$first" -eq 1 ] || printf ', '
			printf '"%s"' "$(json_escape "$d")"
			first=0
		done < "$WORK/dirs.txt"
		printf '],\n  "files": [\n'
		first=1
		while IFS='|' read -r path mode uid gid sha rel state; do
			[ "$first" -eq 1 ] || printf ',\n'
			printf '    {"path": "%s", "mode": "%s", "uid": %s, "gid": %s, "sha256": "%s", "source": "%s", "state": "%s"}' \
				"$(json_escape "$path")" "$mode" "$uid" "$gid" "$sha" "$(json_escape "$rel")" "$state"
			first=0
		done < "$WORK/files.txt"
		printf '\n  ]\n}\n'
	} > "$tmp" || { rm -f "$tmp"; return 1; }
	# The manifest mode is part of the contract: never publish a manifest whose
	# mode could not be set, and leave the previous status in place so a rerun
	# still recognises the installation as recoverable.
	if ! chmod 0600 "$tmp" 2>/dev/null; then
		printf 'vpnmanager: cannot set mode 0600 on %s\n' "$tmp" >&2
		rm -f "$tmp"
		return 1
	fi
	mv "$tmp" "$MANIFEST" || { rm -f "$tmp"; return 1; }
}

write_manifest installing || fail 8 "не записан manifest installing"
rc=0
while IFS='|' read -r path mode uid gid sha rel state; do
	[ "$state" = "installed" ] && continue
	source_file="$ROOT_SRC/$rel"
	stage_file="$STAGE/$rel"
	mkdir -p "$(dirname "$stage_file")" || { rc=8; break; }
	cp "$source_file" "$stage_file" || { rc=8; break; }
	[ "$(sha256_file "$stage_file")" = "$sha" ] || { rc=8; break; }
	target="$(p "$path")"
	dir=$(dirname "$target")
	mkdir -p "$dir" || { rc=8; break; }
	is_real_dir "$dir" || { rc=8; break; }
	tmp="$dir/.vpmtmp.$$"
	cp "$stage_file" "$tmp" || { rc=8; break; }
	chmod "$mode" "$tmp" || { rm -f "$tmp"; rc=8; break; }
	is_test_root || chown 0:0 "$tmp" || { rm -f "$tmp"; rc=8; break; }
	sync "$tmp" 2>/dev/null || true
	mv "$tmp" "$target" || { rm -f "$tmp"; rc=8; break; }
	sync "$dir" 2>/dev/null || true
done < "$WORK/files.txt"
remove_tree "$STAGE" || true
if [ "$rc" -ne 0 ]; then
	# Состояние pending не доказывает завершение; файл мог быть создан.
	write_manifest partial-install || true
	fail 8 "установка прервана; manifest переведён в partial-install"
fi
# The rotation schedule is part of the installation contract. A failure here
# leaves a recoverable partial-install manifest; a rerun repairs the entry.
if ! ensure_logrotate_cron; then
	write_manifest partial-install || true
	fail 8 "не установлена строка crontab для logrotate"
fi
awk -F'|' 'BEGIN{OFS="|"} {$7="installed"; print}' "$WORK/files.txt" > "$WORK/files.installed" && mv "$WORK/files.installed" "$WORK/files.txt"
write_manifest installed || fail 8 "не записан финальный manifest"
sync
require_no_rc_autostart
note "Test Build установлена; сервис не запускался и autostart не включался"
exit 0
