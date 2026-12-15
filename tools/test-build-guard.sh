#!/bin/sh
# Негативные проверки OUT в tools/build-test.sh.
# Доказывают, что опасное значение OUT не удаляет и не изменяет ничего вне
# разрешённой области сборки. Все внешние объекты — одноразовые, во временном
# каталоге; реальные /, /etc и репозиторий не используются как цель удаления.
set -eu

ROOT_DIR=$(CDPATH= cd -P -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT_DIR"
T=$(mktemp -d "${TMPDIR:-/tmp}/vpm-build-guard.XXXXXX")
LOG=$(mktemp -d "${TMPDIR:-/tmp}/vpm-build-guard-log.XXXXXX")
PASS=0
FAIL=0
BLOCKED=0

cleanup() {
	rm -rf "$T" "$LOG"
	rm -f "$ROOT_DIR/build/guard-link" "$ROOT_DIR/build/guard-dir"
	rm -rf "${TMPDIR:-/tmp}/vpm-testbuild/guard-ok" \
		"${TMPDIR:-/tmp}/vpm-testbuild/guard-xray" \
		"${TMPDIR:-/tmp}/vpm-testbuild/guard-xray-ok"
}
trap cleanup EXIT HUP INT TERM

ok() { PASS=$((PASS + 1)); printf 'PASS %s\n' "$1"; }
bad() { FAIL=$((FAIL + 1)); printf 'FAIL %s\n' "$1"; }
blocked() { BLOCKED=$((BLOCKED + 1)); printf 'BLOCKED %s\n' "$1"; }
check() { if [ "$2" = "$3" ]; then ok "$1"; else bad "$1 (ожидалось '$3', получено '$2')"; fi; }

tree_hash() {
	find "$1" \( -type f -o -type l \) -exec sh -c 'for p; do if [ -L "$p" ]; then printf "L %s -> %s\n" "$p" "$(readlink "$p")"; else sha256sum "$p"; fi; done' sh {} \; | LC_ALL=C sort
}

mkdir -p "$T/sentinel/sub" "$T/sentinel/nested"
printf 'keep-a\n' > "$T/sentinel/keep-a"
printf 'keep-b\n' > "$T/sentinel/sub/keep-b"
printf 'keep-c\n' > "$T/sentinel/nested/keep-c"
mkdir -p "$T/outside-area"
printf 'outside\n' > "$T/outside-area/control"
BEFORE=$(tree_hash "$T")
mkdir -p "$ROOT_DIR/build"
REPO_LIST_BEFORE=$(ls -A "$ROOT_DIR" | LC_ALL=C sort)

# Каждый «опасный» OUT обязан быть отвергнут с кодом 9 до любых действий.
reject() {
	guard_name="$1"
	guard_value="$2"
	set +e
	OUT="$guard_value" "$ROOT_DIR/tools/build-test.sh" >"$LOG/out" 2>"$LOG/err"
	guard_rc=$?
	set -e
	check "$guard_name: отказ (exit 9)" "$guard_rc" 9
	if [ -s "$LOG/err" ]; then ok "$guard_name: отказ объяснён"; else bad "$guard_name: нет сообщения об отказе"; fi
}

reject "пустой OUT" ""
reject "OUT=." "."
reject "OUT=.." ".."
reject "OUT=/" "/"
reject "корень репозитория" "$ROOT_DIR"
reject "корень репозитория со слэшем" "$ROOT_DIR/"
reject "сам каталог сборки build/" "$ROOT_DIR/build"
reject "build/.. выходит из области" "build/.."
reject "traversal из области" "build/../.."
reject "абсолютный путь вне области" "$T/sentinel"
reject "внешний путь со слэшем" "$T/sentinel/"
reject "вложенный внешний путь" "$T/sentinel/nested/deep"
reject "сам каталог временной области" "${TMPDIR:-/tmp}/vpm-testbuild"
reject "traversal из временной области" "${TMPDIR:-/tmp}/vpm-testbuild/../sentinel"
reject "перевод строки в пути" "$(printf 'build/\ntest')"
reject "glob * в пути" "build/*"
reject "glob ? в пути" "build/?"
reject "glob [ в пути" "build/[ab]"
reject "glob как весь путь" "*"
reject "glob во внешнем пути" "$T/sentinel/*"

# Symlink: цель удаления не должна раскрываться в чужой каталог.
if ln -s "$T/sentinel" "$ROOT_DIR/build/guard-link" 2>/dev/null && [ -L "$ROOT_DIR/build/guard-link" ]; then
	reject "OUT — symlink на внешний каталог" "build/guard-link"
	reject "symlink в родительском компоненте" "build/guard-link/sub"
	ln -s "$T" "$ROOT_DIR/build/guard-dir" 2>/dev/null || true
	if [ -L "$ROOT_DIR/build/guard-dir" ]; then
		reject "symlink-родитель ведёт вне области" "build/guard-dir/out"
		if [ -e "$T/out" ]; then bad "symlink-родитель: создан каталог вне области"; else ok "symlink-родитель: каталог вне области не создан"; fi
	else
		blocked "symlink-родитель: платформа не создаёт symlink"
	fi
	check "symlink не удалён отказом" "$([ -L "$ROOT_DIR/build/guard-link" ] && echo yes || echo no)" yes
	check "цель symlink сохранена" "$(cat "$T/sentinel/keep-a")" keep-a
else
	blocked "symlink-сценарии: платформа не создаёт symlink"
fi

# Ни одно значение с метасимволом не должно создать каталог с таким именем.
check "каталог с именем * не создан" "$([ -e "$ROOT_DIR/build/*" ] && echo yes || echo no)" no
check "каталог с именем ? не создан" "$([ -e "$ROOT_DIR/build/?" ] && echo yes || echo no)" no
check "каталог с именем [ab] не создан" "$([ -e "$ROOT_DIR/build/[ab]" ] && echo yes || echo no)" no

# Все внешние объекты обязаны остаться байт в байт.
check "внешние объекты не изменены" "$(tree_hash "$T")" "$BEFORE"
check "репозиторий не изменился" "$(ls -A "$ROOT_DIR" | LC_ALL=C sort)" "$REPO_LIST_BEFORE"
for guard_file in "$T/sentinel/keep-a" "$T/sentinel/sub/keep-b" "$T/sentinel/nested/keep-c" "$T/outside-area/control"; do
	[ -f "$guard_file" ] && ok "сохранён $(basename "$guard_file")" || bad "удалён внешний файл $guard_file"
done

# Xray is mandatory and pinned (M-07): missing, broken, wrong-architecture and
# stub binaries must fail before OUT is deleted or populated.
XRAY_NEG_OUT="${TMPDIR:-/tmp}/vpm-testbuild/guard-xray"
mkdir -p "$XRAY_NEG_OUT"
printf 'sentinel\n' > "$XRAY_NEG_OUT/keep"
reject_xray() {
	name="$1"; shift
	set +e
	env -u XRAY_BIN "$@" OUT="$XRAY_NEG_OUT" GOOS=linux GOARCH=arm64 \
		"$ROOT_DIR/tools/build-test.sh" >"$LOG/xray-out" 2>"$LOG/xray-err"
	rc=$?
	set -e
	check "$name: exit 3" "$rc" 3
	if [ -s "$LOG/xray-err" ]; then ok "$name: refusal explained"; else bad "$name: no refusal message"; fi
	if [ -f "$XRAY_NEG_OUT/keep" ]; then ok "$name: OUT not deleted"; else bad "$name: OUT was deleted on failed validation"; fi
}
reject_xray "XRAY_BIN unset"
reject_xray "XRAY_BIN nonexistent" XRAY_BIN="$T/does-not-exist"
reject_xray "XRAY_BIN non-ELF executable" XRAY_BIN="$ROOT_DIR/tools/test-build-guard.sh"
# Minimal 64-bit little-endian ELF headers: ET_EXEC, arm64 (183) or amd64 (62).
printf '\177ELF\002\001\001\000\000\000\000\000\000\000\000\000\002\000\267\000' > "$T/elf-arm64-stub"
printf '\177ELF\002\001\001\000\000\000\000\000\000\000\000\000\002\000\076\000' > "$T/elf-amd64-stub"
chmod 0755 "$T/elf-arm64-stub" "$T/elf-amd64-stub"
cp "$T/elf-amd64-stub" "$T/elf-wrong-arch"
chmod 0755 "$T/elf-wrong-arch"
reject_xray "XRAY_BIN wrong architecture stub" XRAY_BIN="$T/elf-wrong-arch"
if grep -q 'architecture' "$LOG/xray-err" 2>/dev/null; then ok "wrong architecture refusal names architecture"; else bad "wrong architecture refusal message"; fi
reject_xray "XRAY_BIN minimal arm64 stub (not pinned)" XRAY_BIN="$T/elf-arm64-stub"
if grep -q 'does not match pinned Xray' "$LOG/xray-err" 2>/dev/null; then ok "stub refusal names pinned Xray check"; else bad "stub refusal message"; fi
chmod 0644 "$T/elf-arm64-stub"
reject_xray "XRAY_BIN not executable" XRAY_BIN="$T/elf-arm64-stub"
chmod 0755 "$T/elf-arm64-stub"
rm -rf "$XRAY_NEG_OUT"

# Положительный контроль: разрешённая область и реальный pinned Xray работают.
if [ -n "${XRAY_BIN:-}" ]; then
	set +e
	OUT="${TMPDIR:-/tmp}/vpm-testbuild/guard-ok" GOOS=linux GOARCH=arm64 XRAY_BIN="$XRAY_BIN" \
		"$ROOT_DIR/tools/build-test.sh" >"$LOG/ok" 2>&1
	guard_rc=$?
	set -e
	check "разрешённый OUT: сборка (exit 0)" "$guard_rc" 0
	check "разрешённый OUT: layout в области сборки" "$([ -f "${TMPDIR:-/tmp}/vpm-testbuild/guard-ok/root/usr/sbin/vpnmand" ] && echo yes || echo no)" yes
	if grep -q '^/usr/sbin/vpnmand|0755|0|0|' "${TMPDIR:-/tmp}/vpm-testbuild/guard-ok/install-manifest.txt" 2>/dev/null; then
		ok "разрешённый OUT: manifest содержит allowlist-цель"
	else
		bad "разрешённый OUT: manifest не содержит allowlist-цель"
	fi
	if grep -q '^/usr/bin/xray|0755|0|0|' "${TMPDIR:-/tmp}/vpm-testbuild/guard-ok/install-manifest.txt" 2>/dev/null; then
		ok "разрешённый OUT: manifest содержит обязательный /usr/bin/xray 0755"
	else
		bad "разрешённый OUT: manifest не содержит /usr/bin/xray 0755"
	fi
	if [ -x "${TMPDIR:-/tmp}/vpm-testbuild/guard-ok/root/usr/bin/xray" ]; then
		ok "разрешённый OUT: /usr/bin/xray присутствует и исполняем"
	else
		bad "разрешённый OUT: /usr/bin/xray отсутствует или не исполняем"
	fi
	if grep -q '^/etc/logrotate.d/vpnmanager|0644|0|0|' "${TMPDIR:-/tmp}/vpm-testbuild/guard-ok/install-manifest.txt" 2>/dev/null; then
		ok "разрешённый OUT: manifest содержит /etc/logrotate.d/vpnmanager 0644"
	else
		bad "разрешённый OUT: manifest не содержит /etc/logrotate.d/vpnmanager 0644"
	fi
else
	blocked "положительный контроль сборки: XRAY_BIN с pinned Xray не задан"
fi

printf '\nPASS=%d FAIL=%d BLOCKED=%d\n' "$PASS" "$FAIL" "$BLOCKED"
[ "$FAIL" -eq 0 ]
