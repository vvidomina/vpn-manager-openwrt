#!/bin/sh
# Автотест Test Build на изолированном root. Не трогает реальные /etc и /var.
# VPNM_TEST_SHELL=/path/to/ash-wrapper позволяет прогнать вложенные скрипты
# под BusyBox ash; по умолчанию используется sh.
set -eu

ROOT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT_DIR"
T=$(mktemp -d "${TMPDIR:-/tmp}/vpm-lifecycle.XXXXXX")
R="$T/root"
SRC="$T/src"
HELPER="$T/vpmtestctl"
SHELL_BIN=${VPNM_TEST_SHELL:-sh}
PASS=0
FAIL=0
BLOCKED=0
trap 'rm -rf "$T"' EXIT HUP INT TERM

ok() { PASS=$((PASS + 1)); printf 'PASS %s\n' "$1"; }
bad() { FAIL=$((FAIL + 1)); printf 'FAIL %s\n' "$1"; }
blocked() { BLOCKED=$((BLOCKED + 1)); printf 'BLOCKED %s\n' "$1"; }
expect() { name="$1"; want="$2"; shift 2; set +e; "$@" >/dev/null 2>&1; got=$?; set -e; [ "$got" -eq "$want" ] && ok "$name" || bad "$name (ожидался $want, получен $got)"; }
assert_absent() { if [ ! -e "$R$1" ] && [ ! -L "$R$1" ]; then ok "$2"; else bad "$2 (остался $1)"; fi; }
assert_present() { if [ -e "$R$1" ] || [ -L "$R$1" ]; then ok "$2"; else bad "$2 (отсутствует $1)"; fi; }
assert_content() { if [ -f "$1" ] && [ "$(cat "$1")" = "$2" ]; then ok "$3"; else bad "$3 (содержимое $1)"; fi; }
assert_roots_absent() { for root in $ROOTS; do assert_absent "$root" "$1: $root"; done; }

ROOTS="/etc/vpnmanager /etc/vpnmanager-test /tmp/vpnmanager-test /var/log/vpnmanager /tmp/vpnmanager /var/run/vpn-manager"

go build -o "$HELPER" ./cmd/vpmtestctl
mkdir -p "$R" "$SRC/root/usr/sbin" "$SRC/root/usr/libexec/vpnmanager" "$SRC/root/etc/init.d" \
	"$SRC/root/etc/logrotate.d" \
	"$SRC/root/usr/share/nftables.d/chain-pre/input" \
	"$SRC/root/usr/share/vpnmanager/defaults" "$SRC/root/lib/upgrade/keep.d" \
	"$SRC/root/usr/share/rpcd/acl.d" "$SRC/root/usr/share/luci/menu.d" \
	"$SRC/root/www/luci-static/resources/view/vpnmanager"
printf '#!/bin/sh\nexit 0\n' > "$SRC/root/usr/sbin/vpnmand"
cp files/init.d/vpnmanager "$SRC/root/etc/init.d/vpnmanager"
cp files/usr/share/vpnmanager/defaults/settings.json "$SRC/root/usr/share/vpnmanager/defaults/settings.json"
cp files/lib/upgrade/keep.d/vpnmanager "$SRC/root/lib/upgrade/keep.d/vpnmanager"
cp files/etc/logrotate.d/vpnmanager "$SRC/root/etc/logrotate.d/vpnmanager"
cp files/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft "$SRC/root/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft"
cp luci/acl.d/luci-app-vpnmanager.json "$SRC/root/usr/share/rpcd/acl.d/luci-app-vpnmanager.json"
cp luci/menu.d/luci-app-vpnmanager.json "$SRC/root/usr/share/luci/menu.d/luci-app-vpnmanager.json"
for luci_view in overview profiles subscriptions server devices logs datetime; do
	cp "luci/htdocs/luci-static/resources/view/vpnmanager/$luci_view.js" \
		"$SRC/root/www/luci-static/resources/view/vpnmanager/$luci_view.js"
done
cp "$HELPER" "$SRC/root/usr/libexec/vpnmanager/vpmtestctl"
chmod 0755 "$SRC/root/usr/sbin/vpnmand" "$SRC/root/etc/init.d/vpnmanager" "$SRC/root/usr/libexec/vpnmanager/vpmtestctl"
: > "$SRC/install-manifest.txt"
for p in usr/sbin/vpnmand etc/init.d/vpnmanager etc/logrotate.d/vpnmanager usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft usr/share/vpnmanager/defaults/settings.json lib/upgrade/keep.d/vpnmanager usr/libexec/vpnmanager/vpmtestctl \
	usr/share/rpcd/acl.d/luci-app-vpnmanager.json usr/share/luci/menu.d/luci-app-vpnmanager.json \
	www/luci-static/resources/view/vpnmanager/overview.js www/luci-static/resources/view/vpnmanager/profiles.js \
	www/luci-static/resources/view/vpnmanager/subscriptions.js www/luci-static/resources/view/vpnmanager/server.js \
	www/luci-static/resources/view/vpnmanager/devices.js www/luci-static/resources/view/vpnmanager/logs.js \
	www/luci-static/resources/view/vpnmanager/datetime.js; do
	case "$p" in usr/sbin/vpnmand|etc/init.d/vpnmanager|usr/libexec/vpnmanager/vpmtestctl) m=0755;; *) m=0644;; esac
	printf '/%s|%s|0|0|%s|%s\n' "$p" "$m" "$(sha256sum "$SRC/root/$p" | awk '{print $1}')" "$p" >> "$SRC/install-manifest.txt"
done
LC_ALL=C sort -t'|' -k1,1 "$SRC/install-manifest.txt" -o "$SRC/install-manifest.txt"
printf 'BUILD_ID=20261130T210000Z-test001\nVERSION=0.2.0-test\nSOURCE_COMMIT=0000000000000000000000000000000000000000\nBUILT_AT=2026-11-30T21:00:00Z\n' > "$SRC/BUILD"

CRON_LOG="$T/cron.log"
: > "$CRON_LOG"
export CRON_STUB_LOG="$CRON_LOG"
export CRON_STUB_RUNNING=1
mkdir -p "$R/etc/crontabs" "$R/etc/init.d"
printf '# user entry\n0 1 * * * /bin/true # keep\n' > "$R/etc/crontabs/root"
cat > "$R/etc/init.d/cron" <<'EOF'
#!/bin/sh
case "$1" in
	running) [ "${CRON_STUB_RUNNING:-1}" = "1" ] ;;
	reload) printf 'reload\n' >> "${CRON_STUB_LOG:-/dev/null}"; [ "${CRON_STUB_RELOAD_FAIL:-0}" = "1" ] && exit 1; exit 0 ;;
	restart) printf 'restart\n' >> "${CRON_STUB_LOG:-/dev/null}"; exit 0 ;;
	*) exit 0 ;;
esac
EOF
chmod 0755 "$R/etc/init.d/cron"

P_BIN=""; P_NT=absent; P_FW=absent; P_IR=absent; P_RT=absent; P_FWFAIL=0
run_install() { VPNM_TEST_ROOT="$R" VPNM_TEST_SRC="$SRC" VPNM_TEST_HELPER="$HELPER" CRON_STUB_RUNNING="${CRON_STUB_RUNNING:-1}" CRON_STUB_RELOAD_FAIL="${CRON_STUB_RELOAD_FAIL:-0}" VPNM_TEST_POLICY_RESIDUAL="${VPNM_TEST_POLICY_RESIDUAL:-}" VPNM_TEST_POLICY_UNKNOWN="${VPNM_TEST_POLICY_UNKNOWN:-}" VPNM_TEST_POLICY_BIN="$P_BIN" VPNM_TEST_MOUNTINFO="${VPNM_TEST_MOUNTINFO:-}" VPNM_TEST_CRON_REMOVE_FAIL="${VPNM_TEST_CRON_REMOVE_FAIL:-0}" STUB_NFT_TABLES="$P_NT" STUB_FW4_ADMISSION="$P_FW" STUB_IP_RULE="$P_IR" STUB_IP_ROUTE="$P_RT" "$SHELL_BIN" tools/test-install.sh "$@"; }
run_remove() {
	_reload_fail="${VPNM_TEST_FW4_RELOAD_FAIL:-0}"
	[ "$P_FWFAIL" = 1 ] && _reload_fail=1
	VPNM_TEST_ROOT="$R" VPNM_TEST_HELPER="$HELPER" CRON_STUB_RUNNING="${CRON_STUB_RUNNING:-1}" CRON_STUB_RELOAD_FAIL="${CRON_STUB_RELOAD_FAIL:-0}" VPNM_TEST_POLICY_RESIDUAL="${VPNM_TEST_POLICY_RESIDUAL:-}" VPNM_TEST_POLICY_UNKNOWN="${VPNM_TEST_POLICY_UNKNOWN:-}" VPNM_TEST_POLICY_BIN="$P_BIN" VPNM_TEST_MOUNTINFO="${VPNM_TEST_MOUNTINFO:-}" VPNM_TEST_CRON_REMOVE_FAIL="${VPNM_TEST_CRON_REMOVE_FAIL:-0}" STUB_NFT_TABLES="$P_NT" STUB_FW4_ADMISSION="$P_FW" STUB_IP_RULE="$P_IR" STUB_IP_ROUTE="$P_RT" VPNM_TEST_FW4_RELOAD_FAIL="$_reload_fail" "$SHELL_BIN" tools/test-remove.sh "$@"
}
run_remove_residual() { residual=$1; shift; VPNM_TEST_POLICY_RESIDUAL="$residual" run_remove "$@"; }
run_remove_fwfail() { VPNM_TEST_FW4_RELOAD_FAIL=1 run_remove "$@"; }
run_remove_mock() { owned=$1; unknown=$2; shift 2; VPNM_TEST_APK_OWNED="$owned" VPNM_TEST_APK_UNKNOWN="$unknown" run_remove "$@"; }
run_remove_orphan() { VPNM_TEST_ORPHAN=1 run_remove "$@"; }
snapshot() { find "$R" \( -type f -o -type l \) -exec sh -c 'for p; do if [ -L "$p" ]; then printf "L %s -> %s\n" "$p" "$(readlink "$p")"; else sha256sum "$p"; fi; done' sh {} \; | LC_ALL=C sort > "$1"; }
install_ok() { expect "install: $1" 0 run_install; }

# 1. Базовые операции install/remove и отсутствие изменений при dry-run/отказе.
expect "dry-run install" 0 run_install --dry-run
assert_absent /etc/vpnmanager-test "dry-run не создал manifest"
install_ok "basic"
assert_present /usr/sbin/vpnmand "payload установлен"
assert_absent /etc/rc.d "autostart не создан"
# M-06: exactly one marked rotation entry, unrelated entries preserved, the
# running cron service reloaded, and no duplicate on a repeated install.
[ "$(grep -Fc '# vpnmanager-logrotate' "$R/etc/crontabs/root")" = "1" ] && ok "cron: exactly one rotation entry" || bad "cron: rotation entry count is not one"
grep -Fq '0 1 * * * /bin/true # keep' "$R/etc/crontabs/root" && ok "cron: unrelated entry preserved" || bad "cron: unrelated entry lost"
grep -Fq '/usr/sbin/logrotate /etc/logrotate.d/vpnmanager' "$R/etc/crontabs/root" && ok "cron: command invokes the approved logrotate config" || bad "cron: command does not invoke the approved config"
[ "$(stat -c '%a' "$R/etc/crontabs/root")" = "600" ] && ok "cron: crontab mode is 0600" || bad "cron: crontab mode is not 0600"
grep -q '^reload$' "$CRON_LOG" && ok "cron: running service reloaded" || bad "cron: running service was not reloaded"
expect "repeat install" 0 run_install
[ "$(grep -Fc '# vpnmanager-logrotate' "$R/etc/crontabs/root")" = "1" ] && ok "cron: repeated install does not duplicate" || bad "cron: repeated install duplicated the entry"
grep -Fq '0 1 * * * /bin/true # keep' "$R/etc/crontabs/root" && ok "cron: repeated install preserves unrelated entry" || bad "cron: repeated install lost unrelated entry"

# BusyBox 1.37 sort has no -o option. Four views share one newly created
# directory, so a BusyBox-like sort must not leave duplicate created_dirs and
# the manifest must stay valid (found on the AX3000T in Task 118).
SORT_REAL=$(command -v sort)
mkdir -p "$T/busybox-sort"
{
	printf '#!/bin/sh\n'
	printf 'for arg in "$@"; do [ "$arg" = "-o" ] && { echo "sort: unrecognized option: o" >&2; exit 1; }; done\n'
	printf 'exec %s "$@"\n' "$SORT_REAL"
} > "$T/busybox-sort/sort"
chmod 0755 "$T/busybox-sort/sort"
R2="$T/root2"
mkdir -p "$R2"
PATH="$T/busybox-sort:$PATH" VPNM_TEST_ROOT="$R2" VPNM_TEST_SRC="$SRC" VPNM_TEST_HELPER="$HELPER" "$SHELL_BIN" tools/test-install.sh >/dev/null 2>&1 && rc=0 || rc=$?
[ "$rc" -eq 0 ] && ok "install with BusyBox-like sort" || bad "install with BusyBox-like sort (exit $rc)"
expect "manifest valid after BusyBox-like sort" 0 "$HELPER" validate-manifest "$R2/etc/vpnmanager-test/manifest.json"
dup_dirs=$("$HELPER" dirs "$R2/etc/vpnmanager-test/manifest.json" | LC_ALL=C sort | uniq -d)
[ -z "$dup_dirs" ] && ok "created_dirs уникальны" || bad "повторяющиеся created_dirs: $dup_dirs"
[ "$(grep -o '"/www/luci-static/resources/view/vpnmanager"' "$R2/etc/vpnmanager-test/manifest.json" | wc -l | tr -d ' ')" = "1" ] && ok "общий каталог views записан один раз" || bad "общий каталог views записан более одного раза"
expect "remove after BusyBox-like sort" 0 env VPNM_TEST_ROOT="$R2" VPNM_TEST_HELPER="$HELPER" "$SHELL_BIN" tools/test-remove.sh --all --confirm-delete-data

mkdir -p "$R/etc/vpnmanager" "$R/var/log/vpnmanager" "$R/tmp/vpnmanager" "$R/var/run/vpn-manager"
printf 'user-data\n' > "$R/etc/vpnmanager/settings.json"
printf 'new-data\n' > "$R/etc/vpnmanager/new-unknown.json"
snapshot "$T/before-dry-all"
expect "all dry-run" 0 run_remove --all --dry-run
snapshot "$T/after-dry-all"
cmp -s "$T/before-dry-all" "$T/after-dry-all" && ok "all dry-run ничего не изменил" || bad "all dry-run изменил дерево"
snapshot "$T/before-no-confirm"
expect "all without confirmation noninteractive" 7 run_remove --all
snapshot "$T/after-no-confirm"
cmp -s "$T/before-no-confirm" "$T/after-no-confirm" && ok "отказ --all ничего не изменил" || bad "отказ --all изменил дерево"

# Обычное удаление: изменённый payload сохраняется; --all затем удаляет его.
printf 'changed\n' > "$R/usr/sbin/vpnmand"
before_ordinary_payload=$(sha256sum "$R/usr/sbin/vpnmand" | awk '{print $1}')
before_ordinary_data=$(sha256sum "$R/etc/vpnmanager/settings.json" | awk '{print $1}')
expect "changed payload ordinary" 8 run_remove
[ "$(sha256sum "$R/usr/sbin/vpnmand" | awk '{print $1}')" = "$before_ordinary_payload" ] && ok "partial-remove сохранил payload" || bad "partial-remove изменил payload"
[ "$(sha256sum "$R/etc/vpnmanager/settings.json" | awk '{print $1}')" = "$before_ordinary_data" ] && ok "partial-remove сохранил данные" || bad "partial-remove изменил данные"
assert_present /usr/sbin/vpnmand "changed payload сохранён"
assert_present /etc/vpnmanager-test/manifest.json "manifest сохранён при partial-remove"

expect "all confirmed" 0 run_remove --all --confirm-delete-data
assert_roots_absent "all after partial-remove"
expect "repeat all is no-op" 0 run_remove --all --confirm-delete-data

# 2. Отдельный неизвестный набор в каждом из шести корней.
install_ok "six roots"
i=0
for root in $ROOTS; do
	i=$((i + 1))
	mkdir -p "$R$root/newdir-$i/deep-$i"
	printf 'ordinary-%s\n' "$i" > "$R$root/newdir-$i/ordinary-$i.bin"
	printf 'unknown-%s\n' "$i" > "$R$root/unknown-$i.name"
	printf 'deep-%s\n' "$i" > "$R$root/newdir-$i/deep-$i/deep-$i.bin"
	if grep -Fq "ordinary-$i.bin" "$R/etc/vpnmanager-test/manifest.json" || grep -Fq "unknown-$i.name" "$R/etc/vpnmanager-test/manifest.json" || grep -Fq "deep-$i.bin" "$R/etc/vpnmanager-test/manifest.json"; then
		bad "тестовые объекты $root попали в старый manifest"
	else
		ok "объекты $root отсутствуют в старом manifest"
	fi
done
expect "all removes all six roots" 0 run_remove --all --confirm-delete-data
for root in $ROOTS; do
	assert_absent "$root" "корень $root удалён"
done
for root in $ROOTS; do
	for f in newdir-*/ordinary-*.bin newdir-*/deep-*/deep-*.bin unknown-*.name; do
		[ -e "$R$root/$f" ] && bad "вложенный файл остался: $root/$f"
	done
done
ok "все новые вложенные файлы шести корней отсутствуют"
assert_roots_absent "six roots absent"
expect "repeat all after six roots is no-op" 0 run_remove --all --confirm-delete-data

# 3. Symlink внутри корней. На Windows symlink может быть недоступен: BLOCKED.
mkdir -p "$T/outside-a" "$T/outside-b" "$T/outside-c" "$T/outside-d"
printf 'outside-a\n' > "$T/outside-a/control-a"
printf 'outside-b\n' > "$T/outside-b/control-b"
printf 'outside-c\n' > "$T/outside-c/control-c"
printf 'outside-d\n' > "$T/outside-d/control-d"
ln -s "$T/outside-a/control-a" "$T/probe-link" 2>/dev/null || true
if [ -L "$T/probe-link" ]; then
	SYMLINK_OK=1
else
	SYMLINK_OK=0
	blocked "symlink-сценарии: платформа не создаёт symlink"
fi
rm -f "$T/probe-link"

if [ "$SYMLINK_OK" -eq 1 ]; then
	# A: symlink-файл внутри /etc/vpnmanager.
	install_ok "symlink A"
	mkdir -p "$R/etc/vpnmanager"
	ln -s "$T/outside-a/control-a" "$R/etc/vpnmanager/outside-a.link"
	expect "all with symlink file" 0 run_remove --all --confirm-delete-data
	assert_absent /etc/vpnmanager/outside-a.link "symlink-файл удалён"
	assert_content "$T/outside-a/control-a" outside-a "внешний файл symlink-файла сохранён"
	assert_roots_absent "symlink file roots absent"

	# B: symlink-каталог внутри /var/log/vpnmanager.
	install_ok "symlink B"
	mkdir -p "$R/var/log/vpnmanager"
	ln -s "$T/outside-b" "$R/var/log/vpnmanager/outside-b.link"
	expect "all with symlink directory" 0 run_remove --all --confirm-delete-data
	assert_absent /var/log/vpnmanager/outside-b.link "symlink-каталог удалён"
	assert_content "$T/outside-b/control-b" outside-b "внешний каталог symlink-каталога сохранён"
	assert_roots_absent "symlink dir roots absent"

	# C: symlink на внешний каталог внутри обычного вложенного каталога.
	install_ok "symlink C"
	mkdir -p "$R/tmp/vpnmanager/deep"
	ln -s "$T/outside-c" "$R/tmp/vpnmanager/deep/outside-c.link"
	expect "all with nested symlink" 0 run_remove --all --confirm-delete-data
	assert_absent /tmp/vpnmanager/deep/outside-c.link "вложенный symlink удалён"
	assert_content "$T/outside-c/control-c" outside-c "внешний target вложенного symlink сохранён"
	assert_roots_absent "nested symlink roots absent"

	# D: symlink вместо корня; отказ до изменений, payload/manifest/target целы.
	install_ok "symlink D"
	before_manifest=$(sha256sum "$R/etc/vpnmanager-test/manifest.json" | awk '{print $1}')
	before_payload=$(sha256sum "$R/usr/sbin/vpnmand" | awk '{print $1}')
	for root in /etc/vpnmanager /tmp/vpnmanager-test /var/log/vpnmanager /tmp/vpnmanager /var/run/vpn-manager; do
		mkdir -p "$R$(dirname "$root")"
		ln -s "$T/outside-d" "$R$root"
		expect "symlink root refused: $root" 4 run_remove --all --confirm-delete-data
		assert_content "$T/outside-d/control-d" outside-d "symlink target сохранён: $root"
		[ "$(sha256sum "$R/etc/vpnmanager-test/manifest.json" | awk '{print $1}')" = "$before_manifest" ] && ok "manifest цел: $root" || bad "manifest изменён: $root"
		[ "$(sha256sum "$R/usr/sbin/vpnmand" | awk '{print $1}')" = "$before_payload" ] && ok "payload цел: $root" || bad "payload изменён: $root"
		rm -f "$R$root"
	done
	expect "all after symlink-root refusals" 0 run_remove --all --confirm-delete-data
	assert_roots_absent "after symlink-root refusals"
else
	blocked "symlink file/directory/nested/root сценарии"
fi

# 4. APK ownership: только mock/fault injection, не реальная проверка APK.
install_ok "APK ownership mock"
mkdir -p "$R/etc/vpnmanager"
printf 'apk-owned\n' > "$R/etc/vpnmanager/apk-owned.bin"
printf 'apk-unknown\n' > "$R/etc/vpnmanager/apk-unknown.bin"
printf 'outside-unknown\n' > "$T/outside-unknown"
before_manifest=$(sha256sum "$R/etc/vpnmanager-test/manifest.json" | awk '{print $1}')
before_payload=$(sha256sum "$R/usr/sbin/vpnmand" | awk '{print $1}')
expect "all refuses APK-owned object (mock)" 4 run_remove_mock /etc/vpnmanager/apk-owned.bin "" --all --confirm-delete-data
assert_content "$R/etc/vpnmanager/apk-owned.bin" apk-owned "APK-owned объект сохранён"
assert_content "$R/etc/vpnmanager/apk-unknown.bin" apk-unknown "пользовательские данные сохранены"
[ "$(sha256sum "$R/usr/sbin/vpnmand" | awk '{print $1}')" = "$before_payload" ] && ok "payload цел после APK-owned отказа" || bad "payload изменён после APK-owned отказа"
[ "$(sha256sum "$R/etc/vpnmanager-test/manifest.json" | awk '{print $1}')" = "$before_manifest" ] && ok "manifest цел после APK-owned отказа" || bad "manifest изменён после APK-owned отказа"
assert_content "$T/outside-unknown" outside-unknown "неизвестный файл вне корней сохранён"

expect "all refuses unknown APK ownership (mock)" 4 run_remove_mock "" /etc/vpnmanager/apk-unknown.bin --all --confirm-delete-data
assert_content "$R/etc/vpnmanager/apk-unknown.bin" apk-unknown "unknown ownership не удалил файл"
assert_content "$T/outside-unknown" outside-unknown "unknown ownership не затронул внешний файл"

expect "ordinary refuses APK-owned payload (mock)" 4 run_remove_mock /usr/sbin/vpnmand ""
[ "$(sha256sum "$R/usr/sbin/vpnmand" | awk '{print $1}')" = "$before_payload" ] && ok "APK-owned payload сохранён" || bad "APK-owned payload изменён"
assert_present /etc/vpnmanager-test/manifest.json "manifest цел после ordinary APK-owned отказа"

rm -f "$R/etc/vpnmanager/apk-owned.bin" "$R/etc/vpnmanager/apk-unknown.bin"
expect "all after APK ownership tests" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after APK ownership tests"
assert_content "$T/outside-unknown" outside-unknown "внешний неизвестный файл сохранён после --all"

# 5. Восстановление после частичной очистки (fault injection состояния).
install_ok "partial cleanup recovery"
mkdir -p "$R/etc/vpnmanager/recovery" "$R/var/log/vpnmanager"
printf 'recovery\n' > "$R/etc/vpnmanager/recovery/data"
rm -rf "$R/var/log/vpnmanager"
"$HELPER" set-status "$R/etc/vpnmanager-test/manifest.json" partial-remove
expect "all resumes partial-remove" 0 run_remove --all --confirm-delete-data
assert_roots_absent "partial recovery roots absent"

# 6. Осиротевший процесс: отказ до удаления, затем безопасный повтор.
install_ok "orphan refusal"
mkdir -p "$R/etc/vpnmanager"
printf 'keep\n' > "$R/etc/vpnmanager/keep"
expect "all refuses orphan (mock)" 5 run_remove_orphan --all --confirm-delete-data
assert_content "$R/etc/vpnmanager/keep" keep "orphan refusal сохранил данные"
assert_present /etc/vpnmanager-test/manifest.json "orphan refusal сохранил manifest"
expect "all retry after orphan" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after orphan retry"

# 7. Строгий allowlist целей установки. Каждый отказ обязан произойти до
# любых изменений в изолированном root.
fresh_src() {
	rm -rf "$T/src-bad"
	cp -R "$SRC" "$T/src-bad"
	printf '%s' "$T/src-bad"
}
run_install_at() {
	src_bad="$1"
	shift
	VPNM_TEST_ROOT="$R" VPNM_TEST_SRC="$src_bad" VPNM_TEST_HELPER="$HELPER" "$SHELL_BIN" tools/test-install.sh "$@"
}
reject_install() {
	reject_name="$1"
	reject_rc="$2"
	reject_src="$3"
	snapshot "$T/before-reject"
	expect "$reject_name" "$reject_rc" run_install_at "$reject_src"
	snapshot "$T/after-reject"
	cmp -s "$T/before-reject" "$T/after-reject" && ok "$reject_name: root не изменён" || bad "$reject_name: root изменён"
}
mkdir -p "$T/outside-rpcd"
printf 'outside-rpcd\n' > "$T/outside-rpcd/control"

BAD=$(fresh_src)
sed 's#^/usr/sbin/vpnmand|#/bin/sh|#' "$BAD/install-manifest.txt" > "$BAD/m" && mv "$BAD/m" "$BAD/install-manifest.txt"
reject_install "manifest: цель вне allowlist" 3 "$BAD"
assert_absent /bin/sh "manifest: посторонняя цель не создана"

BAD=$(fresh_src)
sed 's#^/etc/init.d/vpnmanager|#/usr/share/../etc/init.d/vpnmanager|#' "$BAD/install-manifest.txt" > "$BAD/m" && mv "$BAD/m" "$BAD/install-manifest.txt"
reject_install "manifest: traversal в цели" 3 "$BAD"

BAD=$(fresh_src)
grep '^/usr/sbin/vpnmand|' "$BAD/install-manifest.txt" > "$BAD/dup" && cat "$BAD/dup" >> "$BAD/install-manifest.txt"
LC_ALL=C sort -t'|' -k1,1 "$BAD/install-manifest.txt" -o "$BAD/install-manifest.txt"
reject_install "manifest: дублирующаяся цель" 3 "$BAD"

BAD=$(fresh_src)
sed 's#^/usr/sbin/vpnmand|0755|#/usr/sbin/vpnmand|0777|#' "$BAD/install-manifest.txt" > "$BAD/m" && mv "$BAD/m" "$BAD/install-manifest.txt"
reject_install "manifest: недопустимый mode" 3 "$BAD"

BAD=$(fresh_src)
mkdir -p "$BAD/root/opt"
printf 'evil\n' > "$BAD/root/opt/evil"
printf '/opt/evil|0644|0|0|%s|opt/evil\n' "$(sha256sum "$BAD/root/opt/evil" | awk '{print $1}')" >> "$BAD/install-manifest.txt"
reject_install "manifest: неожиданный элемент" 3 "$BAD"

BAD=$(fresh_src)
mkdir -p "$BAD/root/opt"
reject_install "root: неожиданный каталог" 3 "$BAD"

# A manifest entry whose payload file is missing, and a payload file that the
# manifest does not list, are both refused before any change.
BAD=$(fresh_src)
rm -f "$BAD/root/usr/share/luci/menu.d/luci-app-vpnmanager.json"
reject_install "manifest: отсутствующий payload" 3 "$BAD"

BAD=$(fresh_src)
printf 'extra\n' > "$BAD/root/usr/sbin/extra"
reject_install "root: файл вне manifest" 3 "$BAD"

BAD=$(fresh_src)
if mkfifo "$BAD/root/unexpected-fifo" 2>/dev/null; then
	reject_install "root: неподдерживаемый тип файла" 3 "$BAD"
else
	blocked "root: неподдерживаемый тип файла (mkfifo недоступен)"
fi

mkdir -p "$R/usr/sbin"
printf 'foreign\n' > "$R/usr/sbin/vpnmand"
reject_install "установка: неуправляемая цель не перезаписана" 4 "$SRC"
assert_content "$R/usr/sbin/vpnmand" foreign "неуправляемая цель сохранена"
rm -rf "$R/usr"

mkdir -p "$R/usr/share"
if ln -s "$T/outside-rpcd" "$R/usr/share/vpnmanager" 2>/dev/null && [ -L "$R/usr/share/vpnmanager" ]; then
	reject_install "установка: symlink в родительском каталоге" 4 "$SRC"
	assert_content "$T/outside-rpcd/control" outside-rpcd "внешний каталог symlink-родителя не изменён"
	[ -e "$T/outside-rpcd/defaults" ] && bad "symlink-родитель: запись через symlink" || ok "symlink-родитель: запись через symlink не выполнена"
	rm -f "$R/usr/share/vpnmanager"
else
	blocked "установка: symlink в родительском каталоге (нет symlink)"
fi
rm -rf "$R/usr"

expect "cleanup after manifest tests" 0 run_remove --all --confirm-delete-data
[ "$(grep -Fc '# vpnmanager-logrotate' "$R/etc/crontabs/root" 2>/dev/null || true)" = "0" ] && ok "cron: removal deletes the owned entry" || bad "cron: removal left the owned entry"
grep -Fq '0 1 * * * /bin/true # keep' "$R/etc/crontabs/root" && ok "cron: removal preserves unrelated entry" || bad "cron: removal lost unrelated entry"

# 8. Symlink в родительском каталоге payload: отказ до любых удалений, для
# обычного удаления и для --all.
install_ok "symlink payload parent"
mkdir -p "$T/ext-parent/usr-sbin-probe"
printf 'sentinel\n' > "$T/ext-parent/sentinel"
printf 'probe\n' > "$T/ext-parent/usr-sbin-probe/keep"
mv "$R/usr/sbin/vpnmand" "$T/stash-vpnmand"
rm -rf "$R/usr/sbin"
if ln -s "$T/ext-parent" "$R/usr/sbin" 2>/dev/null && [ -L "$R/usr/sbin" ]; then
	before_manifest=$(sha256sum "$R/etc/vpnmanager-test/manifest.json" | awk '{print $1}')
	snapshot "$T/before-symlink-ordinary"
	expect "ordinary remove refuses symlinked payload parent" 4 run_remove
	assert_content "$T/ext-parent/sentinel" sentinel "sentinel сохранён (обычное удаление)"
	assert_content "$T/ext-parent/usr-sbin-probe/keep" probe "внешний каталог не изменён (обычное удаление)"
	assert_present /etc/init.d/vpnmanager "другой payload не удалён (обычное удаление)"
	assert_present /usr/libexec/vpnmanager/vpmtestctl "vpmtestctl не удалён (обычное удаление)"
	assert_present /etc/vpnmanager-test/manifest.json "manifest сохранён (обычное удаление)"
	[ "$(sha256sum "$R/etc/vpnmanager-test/manifest.json" | awk '{print $1}')" = "$before_manifest" ] && ok "manifest не изменён (обычное удаление)" || bad "manifest изменён (обычное удаление)"
	snapshot "$T/after-symlink-ordinary"
	cmp -s "$T/before-symlink-ordinary" "$T/after-symlink-ordinary" && ok "отказ не изменил root (обычное удаление)" || bad "отказ изменил root (обычное удаление)"

	mkdir -p "$R/etc/vpnmanager"
	printf 'app-data\n' > "$R/etc/vpnmanager/user.json"
	snapshot "$T/before-symlink-all"
	expect "all refuses symlinked payload parent" 4 run_remove --all --confirm-delete-data
	assert_content "$R/etc/vpnmanager/user.json" app-data "данные приложения сохранены (--all)"
	assert_content "$T/ext-parent/sentinel" sentinel "sentinel сохранён (--all)"
	assert_present /usr/libexec/vpnmanager/vpmtestctl "payload сохранён (--all)"
	assert_present /etc/vpnmanager-test/manifest.json "manifest сохранён (--all)"
	[ -L "$R/usr/sbin" ] && ok "symlink-родитель не удалён отказом" || bad "symlink-родитель удалён отказом"
	snapshot "$T/after-symlink-all"
	cmp -s "$T/before-symlink-all" "$T/after-symlink-all" && ok "отказ --all не изменил root" || bad "отказ --all изменил root"

	rm -f "$R/usr/sbin"
	rm -rf "$R/etc/vpnmanager"
	expect "all after symlink-parent refusals" 0 run_remove --all --confirm-delete-data
	assert_roots_absent "after symlink-parent refusals"
else
	blocked "symlink в родительском каталоге payload (нет symlink)"
	rm -rf "$R/etc/vpnmanager"
	expect "cleanup after unavailable symlink test" 0 run_remove --all --confirm-delete-data
fi

# 9. Родители payload перепроверяются после остановки сервиса и до первого
# удаления. VPNM_TEST_STOP_HOOK имитирует изменение пути во время остановки:
# каталог payload подменяется symlink на внешний каталог. Отказ обязан
# произойти до смены статуса manifest и до первой очистки.
run_remove_with_hook() { VPNM_TEST_STOP_HOOK="$T/stop-hook.sh" run_remove "$@"; }
if [ "$SYMLINK_OK" -eq 1 ]; then
	install_ok "pre-removal parent revalidation"
	mkdir -p "$R/etc/vpnmanager" "$R/var/log/vpnmanager" "$R/tmp/vpnmanager" "$R/var/run/vpn-manager"
	printf 'app-data\n' > "$R/etc/vpnmanager/user.json"
	printf 'log-sentinel\n' > "$R/var/log/vpnmanager/sentinel.log"
	printf 'runtime-sentinel\n' > "$R/tmp/vpnmanager/sentinel"
	printf 'run-sentinel\n' > "$R/var/run/vpn-manager/sentinel"
	mkdir -p "$T/ext-stop"
	printf 'ext-sentinel\n' > "$T/ext-stop/sentinel"
	payload_sha=$(sha256sum "$R/usr/libexec/vpnmanager/vpmtestctl" | awk '{print $1}')
	# Пути запечены при создании: хук выполняется отдельным процессом.
	cat > "$T/stop-hook.sh" <<EOF
#!/bin/sh
mv "$R/usr/libexec/vpnmanager" "$T/ext-stop/moved"
ln -s "$T/ext-stop" "$R/usr/libexec/vpnmanager"
EOF
	chmod 0755 "$T/stop-hook.sh"
	manifest_status=$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)
	snapshot "$T/before-stop-parent"
	expect "all refuses parent changed during service stop" 4 run_remove_with_hook --all --confirm-delete-data
	snapshot "$T/after-stop-parent"
	assert_content "$R/etc/vpnmanager/user.json" app-data "данные приложения целы (отказ после остановки)"
	assert_content "$R/var/log/vpnmanager/sentinel.log" log-sentinel "лог-sentinel цел (отказ после остановки)"
	assert_content "$R/tmp/vpnmanager/sentinel" runtime-sentinel "runtime-sentinel цел (отказ после остановки)"
	assert_content "$R/var/run/vpn-manager/sentinel" run-sentinel "run-sentinel цел (отказ после остановки)"
	assert_content "$T/ext-stop/sentinel" ext-sentinel "внешний sentinel цел (отказ после остановки)"
	assert_present /etc/init.d/vpnmanager "другой payload цел (отказ после остановки)"
	assert_present /usr/sbin/vpnmand "vpnmand цел (отказ после остановки)"
	assert_present /usr/share/vpnmanager/defaults/settings.json "settings.json цел (отказ после остановки)"
	[ -L "$R/usr/libexec/vpnmanager" ] && [ "$(readlink "$R/usr/libexec/vpnmanager")" = "$T/ext-stop" ] && ok "symlink-родитель оставлен как есть" || bad "symlink-родитель изменён отказом"
	if [ -f "$T/ext-stop/moved/vpmtestctl" ] && [ "$(sha256sum "$T/ext-stop/moved/vpmtestctl" | awk '{print $1}')" = "$payload_sha" ]; then
		ok "перемещённый хук-ом payload не удалён"
	else
		bad "перемещённый хук-ом payload пропал или изменён"
	fi
	[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = "$manifest_status" ] && ok "статус manifest не изменён" || bad "статус manifest изменён"
	[ "$manifest_status" = "installed" ] && ok "статус manifest остался installed" || bad "статус manifest был не installed ($manifest_status)"
	grep -v 'usr/libexec/vpnmanager' "$T/before-stop-parent" > "$T/before-stop-parent.f" || true
	grep -v 'usr/libexec/vpnmanager' "$T/after-stop-parent" > "$T/after-stop-parent.f" || true
	cmp -s "$T/before-stop-parent.f" "$T/after-stop-parent.f" && ok "отказ до первой очистки: остальной root побайтно не изменён" || bad "отказ изменил root помимо хук-а"
	[ "$(grep -c 'usr/libexec/vpnmanager' "$T/before-stop-parent")" -eq 1 ] && [ "$(grep -c 'usr/libexec/vpnmanager' "$T/after-stop-parent")" -eq 1 ] && ok "хук затронул ровно один путь root" || bad "хук затронул не один путь root"

	rm -f "$R/usr/libexec/vpnmanager"
	mv "$T/ext-stop/moved" "$R/usr/libexec/vpnmanager"
	expect "all after stop-parent refusal" 0 run_remove --all --confirm-delete-data
	assert_roots_absent "after stop-parent refusal"
else
	blocked "перепроверка родителей payload после остановки сервиса (нет symlink)"
fi

# 10. Permission steps are part of the contract: a failed chmod on the manifest
# directory or on the temporary manifest must stop the installation before any
# payload is written and must not leave a manifest behind. The shim fails only
# the requested step and delegates every other chmod, so the checks need neither
# root privileges nor host-specific permission quirks.
REAL_CHMOD=$(command -v chmod)
mkdir -p "$T/chmod-shim"
cat > "$T/chmod-shim/chmod" <<'SHIM'
#!/bin/sh
case "${CHMOD_SHIM_FAIL:-}" in
	dir) [ "$1" = "0700" ] && case "$2" in */etc/vpnmanager-test) exit 1 ;; esac ;;
	stage) [ "$1" = "0700" ] && case "$2" in */tmp/vpnmanager-test) exit 1 ;; esac ;;
	tmp) [ "$1" = "0600" ] && case "$2" in *.tmp.*) exit 1 ;; esac ;;
	tmp-final)
		# Fail only the second 0600 write of a temporary manifest. The first one
		# (the installing manifest) passes and leaves a marker, so the two writes
		# are told apart by call order, not by timing or file-system behaviour.
		if [ "$1" = "0600" ]; then
			case "$2" in
				*.tmp.*)
					if [ -e "$CHMOD_SHIM_STATE" ]; then exit 1; fi
					: > "$CHMOD_SHIM_STATE"
					;;
			esac
		fi
		;;
esac
exec "$CHMOD_SHIM_REAL" "$@"
SHIM
chmod 0755 "$T/chmod-shim/chmod"
run_install_shim() { VPNM_TEST_ROOT="$R" VPNM_TEST_SRC="$SRC" VPNM_TEST_HELPER="$HELPER" CHMOD_SHIM_FAIL="$1" CHMOD_SHIM_REAL="$REAL_CHMOD" CHMOD_SHIM_STATE="$T/chmod-shim-state" PATH="$T/chmod-shim:$PATH" "$SHELL_BIN" tools/test-install.sh; }
assert_mode() { if [ -e "$R$1" ] && [ "$(stat -c '%a' "$R$1" 2>/dev/null || stat -f '%Lp' "$R$1")" = "$2" ]; then ok "$3"; else bad "$3"; fi; }

install_ok "chmod baseline"
assert_mode /etc/vpnmanager-test 700 "manifest directory is 0700"
assert_mode /etc/vpnmanager-test/manifest.json 600 "manifest is 0600"
expect "cleanup after chmod baseline" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after chmod baseline"

expect "install stops when the manifest directory mode fails" 8 run_install_shim dir
assert_absent /etc/vpnmanager-test "created manifest directory removed after 0700 failure"
assert_roots_absent "no state after 0700 failure"

# An empty manifest directory that this run did not create must be kept.
mkdir -p "$R/etc/vpnmanager-test"
expect "install stops when the manifest directory mode fails on an existing directory" 8 run_install_shim dir
assert_present /etc/vpnmanager-test "unowned empty manifest directory kept after 0700 failure"
rmdir "$R/etc/vpnmanager-test"

expect "install stops when the manifest file mode fails" 8 run_install_shim tmp
assert_present /etc/vpnmanager-test "manifest directory kept after 0600 failure"
assert_absent /etc/vpnmanager-test/manifest.json "no manifest after 0600 failure"
find "$R/etc/vpnmanager-test" -name '*.tmp.*' -print | grep -q . && bad "partial manifest file left after 0600 failure" || ok "no partial manifest file after 0600 failure"
assert_absent /usr/sbin/vpnmand "no payload after 0600 failure"

install_ok "install after permission failures"
expect "cleanup after permission failures" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after permission failures"

# A failed 0700 on the staging directory must stop the run and leave neither the
# staging directory nor any manifest or payload behind.
expect "install stops when the staging directory mode fails" 8 run_install_shim stage
assert_absent /tmp/vpnmanager-test "staging directory removed after 0700 failure"
assert_absent /etc/vpnmanager-test/manifest.json "no manifest after staging 0700 failure"
assert_absent /usr/sbin/vpnmand "no payload after staging 0700 failure"
find "$R/etc/vpnmanager-test" -name '*.tmp.*' -print | grep -q . && bad "partial manifest left after staging failure" || ok "no partial manifest after staging failure"

install_ok "install after staging failure"
expect "cleanup after staging failure" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after staging failure"

# The final `installed` manifest write must not be allowed to publish a manifest
# whose 0600 mode failed. The installing manifest and the installed payload have to
# stay valid, and a later run must recognise and finish the recovery.
rm -f "$T/chmod-shim-state"
expect "install stops when the final manifest mode fails" 8 run_install_shim tmp-final
assert_present /etc/vpnmanager-test/manifest.json "installing manifest kept after final chmod failure"
[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = installing ] && ok "manifest status stays installing" || bad "manifest status is not installing"
"$HELPER" validate-manifest "$R/etc/vpnmanager-test/manifest.json" >/dev/null 2>&1 && ok "installing manifest is still valid" || bad "installing manifest is invalid"
find "$R/etc/vpnmanager-test" -name '*.tmp.*' -print | grep -q . && bad "temporary manifest left after final failure" || ok "no temporary manifest after final failure"
manifest_lines=$("$HELPER" files "$R/etc/vpnmanager-test/manifest.json" | wc -l)
[ "$manifest_lines" -gt 0 ] && ok "installing manifest lists its entries" || bad "installing manifest lists no entries"
"$HELPER" files "$R/etc/vpnmanager-test/manifest.json" > "$T/installing-lines.txt"
while IFS='|' read -r path _mode _uid _gid sha _rel _state; do
	[ -n "$path" ] || continue
	if [ -f "$R$path" ] && [ "$(sha256sum "$R$path" | awk '{print $1}')" = "$sha" ]; then
		ok "payload matches installing manifest: $path"
	else
		bad "payload missing or changed: $path"
	fi
done < "$T/installing-lines.txt"

install_ok "recovery install after final manifest failure"
[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = installed ] && ok "recovery install reaches installed" || bad "recovery install did not reach installed"
expect "removal after recovery" 0 run_remove
expect "cleanup after final manifest failure" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after final manifest failure"

# 11. Owner verification without `stat`. OpenWrt 25.12.6 has no `stat`
# (analysis/80 section 5, B-6), so the remover reads the owner through the
# platform-native BusyBox `ls -n`. The owner is still checked before deleting a
# managed root, and an owner that cannot be read is a refusal.
run_remove_uid() { uid_value=$1; shift; VPNM_TEST_ROOT_UID="$uid_value" run_remove "$@"; }
# The probe replaces PATH, so the shell itself must be addressed absolutely.
SHELL_PATH=$(command -v "$SHELL_BIN" 2>/dev/null) || SHELL_PATH="$SHELL_BIN"
uid_probe() { probe_dir=$1; probe_target=$2; PATH="$probe_dir" "$SHELL_PATH" -c '. ./tools/lib/common.sh; owner_uid "$1"' sh "$probe_target"; }

install_ok "owner verification baseline"
expect "remove with the expected root owner" 0 run_remove
expect "cleanup after owner baseline" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after owner baseline"

install_ok "owner verification refusal"
mkdir -p "$R/etc/vpnmanager"
printf 'app-data\n' > "$R/etc/vpnmanager/user.json"
snapshot "$T/before-owner-refusal"
expect "refuses a managed root owned by another uid" 4 run_remove_uid 1000 --all --confirm-delete-data
expect "refuses an unreadable root owner" 4 run_remove_uid unknown --all --confirm-delete-data
snapshot "$T/after-owner-refusal"
cmp -s "$T/before-owner-refusal" "$T/after-owner-refusal" && ok "owner refusal changed nothing" || bad "owner refusal changed the root"
assert_content "$R/etc/vpnmanager/user.json" app-data "data preserved when the owner check refuses"
assert_present /usr/sbin/vpnmand "payload preserved when the owner check refuses"
assert_present /etc/vpnmanager-test/manifest.json "manifest preserved when the owner check refuses"

# A managed root that is missing is not an ownership failure: there is nothing
# to check and nothing to delete under it.
rm -rf "$R/var/log/vpnmanager"
expect "missing managed root does not block removal" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after missing-root removal"

# An unexpected file type is still refused before any deletion.
install_ok "unexpected root type"
rm -rf "$R/var/log/vpnmanager"
printf 'not-a-directory\n' > "$R/var/log/vpnmanager"
snapshot "$T/before-type-refusal"
expect "refuses a managed root that is a regular file" 4 run_remove --all --confirm-delete-data
snapshot "$T/after-type-refusal"
cmp -s "$T/before-type-refusal" "$T/after-type-refusal" && ok "type refusal changed nothing" || bad "type refusal changed the root"
assert_present /usr/sbin/vpnmand "payload preserved when the root is a regular file"
rm -f "$R/var/log/vpnmanager"
expect "cleanup after type refusal" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after type refusal"

# Partial-removal recovery: an ordinary removal that preserved a changed payload
# must be finishable, and the remover must never delete changed payload itself.
install_ok "partial removal recovery"
printf 'changed\n' > "$R/usr/sbin/vpnmand"
expect "ordinary removal preserves a changed payload" 8 run_remove
assert_present /usr/sbin/vpnmand "changed payload preserved"
expect "all completes the partial removal" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after partial removal recovery"

# Owner lookup itself: the `stat` path, the `ls -n` fallback, and the
# fail-closed behaviour when neither tool yields a numeric uid.
REAL_LS=$(command -v ls)
REAL_AWK=$(command -v awk)
U="$T/uid-shim"
mkdir -p "$U/nostat" "$U/statfail" "$U/lsfail" "$U/lsgarbage"
printf 'probe\n' > "$T/uid-target"
ln -s "$REAL_LS" "$U/nostat/ls"
ln -s "$REAL_AWK" "$U/nostat/awk"
ln -s "$REAL_LS" "$U/statfail/ls"
ln -s "$REAL_AWK" "$U/statfail/awk"
ln -s "$REAL_AWK" "$U/lsgarbage/awk"
printf '#!/bin/sh\nexit 1\n' > "$U/statfail/stat"
printf '#!/bin/sh\nexit 1\n' > "$U/lsfail/stat"
printf '#!/bin/sh\nexit 1\n' > "$U/lsfail/ls"
printf '#!/bin/sh\nexit 1\n' > "$U/lsgarbage/stat"
printf '#!/bin/sh\necho "-rw-r--r-- 1 owner group 0 Jan 1 00:00 target"\n' > "$U/lsgarbage/ls"
chmod 0755 "$U/statfail/stat" "$U/lsfail/stat" "$U/lsfail/ls" "$U/lsgarbage/stat" "$U/lsgarbage/ls"

echo "$(id -u)" > "$T/host-uid"
nostat_out=$(uid_probe "$U/nostat" "$T/uid-target" 2>/dev/null) && nostat_rc=0 || nostat_rc=$?
case "$nostat_out" in ''|*[!0-9]*) nostat_rc=1 ;; esac
[ "$nostat_rc" -eq 0 ] && [ "$nostat_out" = "$(cat "$T/host-uid")" ] && ok "owner uid read through ls -n when stat is absent" || bad "owner uid not read through ls -n (rc=$nostat_rc, value=$nostat_out)"

statfail_out=$(uid_probe "$U/statfail" "$T/uid-target" 2>/dev/null) && statfail_rc=0 || statfail_rc=$?
case "$statfail_out" in ''|*[!0-9]*) statfail_rc=1 ;; esac
[ "$statfail_rc" -eq 0 ] && [ "$statfail_out" = "$(cat "$T/host-uid")" ] && ok "owner uid falls back to ls -n when stat fails" || bad "owner uid did not fall back to ls -n (rc=$statfail_rc, value=$statfail_out)"

expect "owner lookup fails when stat and ls both fail" 1 uid_probe "$U/lsfail" "$T/uid-target"
expect "owner lookup fails on a non-numeric owner" 1 uid_probe "$U/lsgarbage" "$T/uid-target"

# A value is accepted only from a command that exited successfully. Each shim
# below prints a plausible value and then chooses its own exit status, so code
# that accepts output without checking the status is distinguishable from code
# that checks both: a failing shim prints a uid that differs from the value the
# fallback returns.
REAL_STAT=$(command -v stat 2>/dev/null) || REAL_STAT=""
host_uid=$(cat "$T/host-uid")
mkdir -p "$U/statok" "$U/statnonzero" "$U/lsnonzero" "$U/garbage"
[ -z "$REAL_STAT" ] || ln -s "$REAL_STAT" "$U/statok/stat"
ln -s "$REAL_AWK" "$U/statok/awk"
ln -s "$REAL_LS" "$U/statnonzero/ls"
ln -s "$REAL_AWK" "$U/statnonzero/awk"
# Numeric output, non-zero exit: stat reports uid 0 and fails, so the fallback
# value (the real owner of the fixture) must win.
printf '#!/bin/sh\necho 0\nexit 1\n' > "$U/statnonzero/stat"
# Numeric output, non-zero exit from ls, with no usable stat.
printf '#!/bin/sh\nexit 1\n' > "$U/lsnonzero/stat"
printf '#!/bin/sh\necho "-rw-r--r-- 1 0 0 0 Jan 1 00:00 target"\nexit 1\n' > "$U/lsnonzero/ls"
# Both commands succeed but neither prints a numeric uid.
printf '#!/bin/sh\necho "not-a-number"\nexit 0\n' > "$U/garbage/stat"
printf '#!/bin/sh\necho "-rw-r--r-- 1 owner group 0 Jan 1 00:00 target"\nexit 0\n' > "$U/garbage/ls"
chmod 0755 "$U/statnonzero/stat" "$U/lsnonzero/stat" "$U/lsnonzero/ls" "$U/garbage/stat" "$U/garbage/ls"
# The shims that must produce a value before it is judged need a working awk.
# Without it the pipeline fails for a missing tool and the case would prove
# nothing about how a produced value is interpreted.
ln -s "$REAL_AWK" "$U/lsnonzero/awk"
ln -s "$REAL_AWK" "$U/garbage/awk"

if [ -n "$REAL_STAT" ]; then
	stat_out=$(uid_probe "$U/statok" "$T/uid-target" 2>/dev/null) && stat_rc=0 || stat_rc=$?
	case "$stat_out" in ''|*[!0-9]*) stat_rc=1 ;; esac
	[ "$stat_rc" -eq 0 ] && [ "$stat_out" = "$host_uid" ] && ok "owner uid read from a successful stat" || bad "owner uid not read from a successful stat (rc=$stat_rc, value=$stat_out)"
else
	blocked "stat-path case: host has no stat"
fi

rejstat_out=$(uid_probe "$U/statnonzero" "$T/uid-target" 2>/dev/null) && rejstat_rc=0 || rejstat_rc=$?
case "$rejstat_out" in ''|*[!0-9]*) rejstat_rc=1 ;; esac
[ "$rejstat_rc" -eq 0 ] && [ "$rejstat_out" = "$host_uid" ] && ok "uid printed by a failing stat is rejected and ls -n is used" || bad "failing stat output was not rejected (rc=$rejstat_rc, value=$rejstat_out)"

rejls_out=$(uid_probe "$U/lsnonzero" "$T/uid-target" 2>/dev/null) && rejls_rc=0 || rejls_rc=$?
[ "$rejls_rc" -ne 0 ] && ok "uid printed by a failing ls is rejected" || bad "failing ls output was accepted (value=$rejls_out)"

expect "non-numeric uid from successful commands fails" 1 uid_probe "$U/garbage" "$T/uid-target"

# 12. LuCI artifacts belong to the payload: every page, the menu entry and the
# ACL file are installed at the menu routes, removed with the package, and
# preserved when their content changed.
install_ok "LuCI artifacts"
for luci_view in overview profiles subscriptions server devices logs datetime; do
	assert_present "/www/luci-static/resources/view/vpnmanager/$luci_view.js" "view installed: $luci_view.js"
done
assert_present /usr/share/luci/menu.d/luci-app-vpnmanager.json "menu entry installed"
assert_present /usr/share/rpcd/acl.d/luci-app-vpnmanager.json "ACL installed"
assert_present /etc/logrotate.d/vpnmanager "logrotate configuration installed"
assert_present /usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft "firewall4 chain-prepend admission file installed"
[ "$(stat -c '%a' "$R/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft")" = 644 ] && ok "firewall4 admission file mode 0644" || bad "firewall4 admission file mode is not 0644"
grep -Fq 'meta mark 0x1000 iifname "br-lan" meta l4proto { tcp, udp } accept comment "vpnmanager:tproxy-input"' "$R/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft" && ok "firewall4 admission rule is mark-scoped and identifiable" || bad "firewall4 admission rule content mismatch"
[ "$(stat -c '%a' "$R/etc/logrotate.d/vpnmanager")" = 644 ] && ok "logrotate configuration mode 0644" || bad "logrotate configuration mode is not 0644"
grep -Fq '/var/log/vpnmanager/vpnmanager.log' "$R/etc/logrotate.d/vpnmanager" && ok "logrotate covers the daemon log" || bad "logrotate does not cover vpnmanager.log"
grep -Fq '/var/log/vpnmanager/xray/access.log' "$R/etc/logrotate.d/vpnmanager" && grep -Fq '/var/log/vpnmanager/xray/error.log' "$R/etc/logrotate.d/vpnmanager" && ok "logrotate covers both Xray logs" || bad "logrotate does not cover Xray logs"
[ "$(grep -Fc '"admin/services/vpnmanager/logs"' "$R/usr/share/luci/menu.d/luci-app-vpnmanager.json")" = "1" ] && ok "Logs menu entry installed once" || bad "Logs menu entry count is not one"
grep -Eq '"vpnmanager\.logs": \["list", "tail", "get_rotation"\]' "$R/usr/share/rpcd/acl.d/luci-app-vpnmanager.json" && ok "read ACL grants the logs methods" || bad "read ACL does not grant the logs methods"
grep -Eq '"luci": \["getTimezones"\]' "$R/usr/share/rpcd/acl.d/luci-app-vpnmanager.json" && ok "read ACL grants luci.getTimezones" || bad "read ACL does not grant luci.getTimezones"
if grep -Fq 'set_rotation' "$R/usr/share/rpcd/acl.d/luci-app-vpnmanager.json"; then bad "ACL must not grant set_rotation"; else ok "ACL grants no set_rotation"; fi
assert_absent /usr/share/ucode/luci/controller/vpnmanager.uc "legacy ucode controller not installed"
mkdir -p "$R/etc/vpnmanager"
printf 'keep-me\n' > "$R/etc/vpnmanager/settings.json"
expect "ordinary removal of LuCI artifacts" 0 run_remove
for luci_view in overview profiles subscriptions server devices logs datetime; do
	assert_absent "/www/luci-static/resources/view/vpnmanager/$luci_view.js" "view removed: $luci_view.js"
done
assert_absent /usr/share/luci/menu.d/luci-app-vpnmanager.json "menu entry removed"
assert_absent /usr/share/rpcd/acl.d/luci-app-vpnmanager.json "ACL removed"
assert_absent /etc/logrotate.d/vpnmanager "logrotate configuration removed"
assert_absent /usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft "firewall4 admission file removed"
assert_content "$R/etc/vpnmanager/settings.json" keep-me "user data preserved by ordinary removal"
# Normal cache removal preserves logs; --all removes them with the other roots.
mkdir -p "$R/var/log/vpnmanager"
printf 'retained-log\n' > "$R/var/log/vpnmanager/vpnmanager.log"
install_ok "log retention"
expect "ordinary removal preserves logs" 0 run_remove
assert_content "$R/var/log/vpnmanager/vpnmanager.log" retained-log "user logs preserved by ordinary removal"
install_ok "log retention --all"
assert_content "$R/var/log/vpnmanager/vpnmanager.log" retained-log "logs preserved by reinstall"
expect "all removes logs" 0 run_remove --all --confirm-delete-data
assert_absent /var/log/vpnmanager/vpnmanager.log "logs removed only by --all"

install_ok "changed LuCI view"
printf '\n// changed\n' >> "$R/www/luci-static/resources/view/vpnmanager/profiles.js"
expect "ordinary removal preserves a changed view" 8 run_remove
assert_present /www/luci-static/resources/view/vpnmanager/profiles.js "changed view preserved"
expect "all removes the changed view" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after LuCI artifact removal"

# 13. Inventory regression: one allowlist drives install and removal. A new
# artifact is added to a copy of the tools. The unmodified tools must refuse it,
# and the extended tools must install and remove it. This proves that a payload
# file cannot be installed or orphaned without an allowlist entry, and that the
# allowlist is the single source of the installed inventory.
EXTRA_REL=usr/share/vpnmanager/extra/inventory-probe.txt
EXTRA_TARGET=/usr/share/vpnmanager/extra/inventory-probe.txt
cp -R tools "$T/tools-ext"
awk -v rel="$EXTRA_REL" -v target="$EXTRA_TARGET" '
	/^testbuild_target_for\(\) \{/ { in_target = 1 }
	in_target && /^\t\t\*\) return 1 ;;/ {
		printf "\t\t%s) printf '\''%%s'\'' %s ;;\n", rel, target
		in_target = 0
	}
	{ print }
' "$T/tools-ext/lib/common.sh" > "$T/tools-ext/lib/common.sh.new"
mv "$T/tools-ext/lib/common.sh.new" "$T/tools-ext/lib/common.sh"
awk -v rel="$EXTRA_REL" '
	/^testbuild_sources\(\) \{/ { in_sources = 1 }
	in_sources && /^EOF$/ { print rel; in_sources = 0 }
	{ print }
' "$T/tools-ext/lib/common.sh" > "$T/tools-ext/lib/common.sh.new"
mv "$T/tools-ext/lib/common.sh.new" "$T/tools-ext/lib/common.sh"
EXT_SRC="$T/src-ext"
rm -rf "$EXT_SRC"
cp -R "$SRC" "$EXT_SRC"
mkdir -p "$EXT_SRC/root/$(dirname "$EXTRA_REL")"
printf 'inventory-probe\n' > "$EXT_SRC/root/$EXTRA_REL"
printf '/%s|0644|0|0|%s|%s\n' "$EXTRA_REL" "$(sha256sum "$EXT_SRC/root/$EXTRA_REL" | awk '{print $1}')" "$EXTRA_REL" >> "$EXT_SRC/install-manifest.txt"
LC_ALL=C sort -t'|' -k1,1 "$EXT_SRC/install-manifest.txt" -o "$EXT_SRC/install-manifest.txt"
run_install_ext() { VPNM_TEST_ROOT="$R" VPNM_TEST_SRC="$EXT_SRC" VPNM_TEST_HELPER="$HELPER" "$SHELL_BIN" "$T/tools-ext/test-install.sh" "$@"; }
run_remove_ext() { VPNM_TEST_ROOT="$R" VPNM_TEST_HELPER="$HELPER" "$SHELL_BIN" "$T/tools-ext/test-remove.sh" "$@"; }

reject_install "inventory: unmodified installer refuses a new artifact" 3 "$EXT_SRC"
assert_absent "/$EXTRA_REL" "inventory: refused artifact not installed"
expect "inventory: extended installer installs the new artifact" 0 run_install_ext
assert_present "/$EXTRA_REL" "inventory: new artifact installed"
mkdir -p "$R/etc/vpnmanager"
printf 'keep\n' > "$R/etc/vpnmanager/keep"
expect "inventory: unmodified remover refuses the new artifact" 6 run_remove
assert_present "/$EXTRA_REL" "inventory: refused removal kept the new artifact"
expect "inventory: extended remover removes the new artifact" 0 run_remove_ext
assert_absent "/$EXTRA_REL" "inventory: new artifact removed"
assert_content "$R/etc/vpnmanager/keep" keep "inventory: user data preserved"
assert_absent /etc/vpnmanager-test/manifest.json "inventory: manifest removed last"
# Normal removal keeps user data and removes the manifest, so a later --all
# without a manifest must refuse (spec section 7.10). The fixture removes its
# own data instead of expecting --all to accept an unowned directory.
expect "inventory: --all without a manifest cleans the fixed root" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after inventory regression"

# M-11: test-remove shares the package removal PID-state safety check. An
# invalid or live PID file refuses with code 5 and keeps payload; a stale PID
# file naming a dead process does not block normal removal.
install_ok "PID state setup"
mkdir -p "$R/var/run/vpn-manager"
printf 'not-a-pid\n' > "$R/var/run/vpn-manager/xray.pid"
expect "remove refuses invalid PID file" 5 run_remove
assert_present /usr/sbin/vpnmand "invalid PID refusal keeps payload"
assert_present /etc/vpnmanager-test/manifest.json "invalid PID refusal keeps manifest"
printf '%s\n' "$$" > "$R/var/run/vpn-manager/xray.pid"
expect "remove refuses PID file naming a live process" 5 run_remove
assert_present /usr/sbin/vpnmand "live PID refusal keeps payload"
dead_pid=999999
while [ -d "/proc/$dead_pid" ]; do dead_pid=$((dead_pid + 1)); done
printf '%s\n' "$dead_pid" > "$R/var/run/vpn-manager/xray.pid"
expect "remove accepts stale dead PID file" 0 run_remove
assert_absent /usr/sbin/vpnmand "ordinary removal after stale PID check"
rm -rf "$R/var/run/vpn-manager"
assert_roots_absent "after PID state regression"

# 14. crond integration edge cases: stopped cron is not started, a failed
# reload falls back to restart, a missing crontab directory is created, and a
# symlinked crontab is refused before any change.
expect "cleanup before cron edge cases" 0 run_remove --all --confirm-delete-data
: > "$CRON_LOG"
CRON_STUB_RUNNING=0 install_ok "install with stopped cron"
[ "$(grep -Fc '# vpnmanager-logrotate' "$R/etc/crontabs/root")" = "1" ] && ok "cron stopped: entry installed" || bad "cron stopped: entry missing"
[ ! -s "$CRON_LOG" ] && ok "cron stopped: service not started or reloaded" || bad "cron stopped: service was touched"
grep -v 'vpnmanager-logrotate' "$R/etc/crontabs/root" > "$R/etc/crontabs/root.tmp" && mv "$R/etc/crontabs/root.tmp" "$R/etc/crontabs/root"
: > "$CRON_LOG"
CRON_STUB_RUNNING=1 CRON_STUB_RELOAD_FAIL=1 install_ok "install with reload failure"
grep -q '^restart$' "$CRON_LOG" && ok "cron: failed reload falls back to restart" || bad "cron: failed reload did not fall back"
expect "cleanup before missing crontab dir" 0 run_remove --all --confirm-delete-data
rm -rf "$R/etc/crontabs"
install_ok "install creates a missing crontab directory"
[ -f "$R/etc/crontabs/root" ] && ok "cron: missing crontab directory created" || bad "cron: missing crontab directory not created"
expect "cleanup before symlink crontab" 0 run_remove --all --confirm-delete-data
mkdir -p "$R/etc/crontabs" "$T/cron-outside"
rm -f "$R/etc/crontabs/root"
printf 'outside\n' > "$T/cron-outside/control"
if ln -s "$T/cron-outside/control" "$R/etc/crontabs/root" 2>/dev/null && [ -L "$R/etc/crontabs/root" ]; then
	expect "install refuses a symlinked crontab" 4 run_install
	assert_content "$T/cron-outside/control" outside "cron: symlink target unchanged"
	rm -f "$R/etc/crontabs/root"
else
	blocked "cron: symlinked crontab (no symlink support)"
fi
assert_absent /etc/vpnmanager-test "cron symlink refusal created no manifest"
assert_absent /usr/sbin/vpnmand "cron symlink refusal created no payload"

# 15. Task 226: Test Build autostart ownership. The installer never creates an
# /etc/rc.d link; a pre-existing matching link is unowned and causes refusal
# without deletion for both install and remove.
if [ "$SYMLINK_OK" -eq 1 ]; then
	mkdir -p "$R/etc/rc.d"
	ln -s ../init.d/vpnmanager "$R/etc/rc.d/S95vpnmanager"
	expect "install refuses pre-existing unowned rc.d link" 4 run_install
	[ -L "$R/etc/rc.d/S95vpnmanager" ] && ok "install refusal keeps unowned rc.d link" || bad "install refusal changed unowned rc.d link"
	assert_absent /etc/vpnmanager-test "install refusal created no manifest"
	assert_absent /usr/sbin/vpnmand "install refusal created no payload"
	rm -f "$R/etc/rc.d/S95vpnmanager"
	rmdir "$R/etc/rc.d" 2>/dev/null || true

	install_ok "autostart test install"
	assert_absent /etc/rc.d "clean install creates no rc.d directory or link"
	mkdir -p "$R/etc/rc.d"
	ln -s ../init.d/vpnmanager "$R/etc/rc.d/S95vpnmanager"
	expect "remove refuses unowned matching rc.d link" 4 run_remove --all --confirm-delete-data
	[ -L "$R/etc/rc.d/S95vpnmanager" ] && ok "remove refusal keeps unowned rc.d link" || bad "remove refusal deleted unowned rc.d link"
	assert_present /usr/sbin/vpnmand "remove refusal keeps payload"
	assert_present /etc/vpnmanager-test/manifest.json "remove refusal keeps manifest"
	rm -f "$R/etc/rc.d/S95vpnmanager"
	expect "remove after unowned link removed" 0 run_remove --all --confirm-delete-data
	assert_roots_absent "after rc.d ownership test"
else
	blocked "rc.d autostart ownership (no symlink support)"
	expect "cleanup after autostart block" 0 run_remove --all --confirm-delete-data
fi

# 16. Task 226: policy residuals after stop cause fail-closed removal refusal.
install_ok "policy residual test install"
mkdir -p "$R/etc/vpnmanager"
printf 'keep\n' > "$R/etc/vpnmanager/keep.json"
expect "remove refuses residual nft policy table" 8 run_remove_residual nft-table-inet-vpnmanager --all --confirm-delete-data
assert_content "$R/etc/vpnmanager/keep.json" keep "policy residual refusal keeps data"
assert_present /usr/sbin/vpnmand "policy residual refusal keeps payload"
assert_present /etc/vpnmanager-test/manifest.json "policy residual refusal keeps manifest"
expect "remove refuses residual ip rule" 8 run_remove_residual ip-rule-table-1000 --all --confirm-delete-data
assert_present /usr/sbin/vpnmand "ip rule residual refusal keeps payload"
expect "remove refuses residual route table" 8 run_remove_residual route-table-1000 --all --confirm-delete-data
assert_present /usr/sbin/vpnmand "route residual refusal keeps payload"
expect "remove after residual cleared" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after policy residual test"

# 17. Task 226: firewall include effect is removed through native reload and
# verified. A reload failure leaves a recoverable manifest; retry succeeds.
install_ok "firewall reload test install"
mkdir -p "$R/tmp"
: > "$R/tmp/vpm-fw4-admission"
expect "remove refuses on firewall reload failure" 8 run_remove_fwfail --all --confirm-delete-data
assert_present /etc/vpnmanager-test/manifest.json "firewall reload failure keeps manifest"
[ -e "$R/tmp/vpm-fw4-admission" ] && ok "firewall reload failure keeps loaded admission marker" || bad "firewall reload failure removed admission marker"
expect "remove retry after firewall reload failure" 0 run_remove --all --confirm-delete-data
[ ! -e "$R/tmp/vpm-fw4-admission" ] && ok "firewall reload removed the owned admission effect" || bad "owned admission effect remained loaded"
assert_roots_absent "after firewall reload test"
expect "remove with firewall reload stub success" 0 run_remove --all --confirm-delete-data

# 18. Task 230: native JSON policy inspection (nft -j, ip -j, jsonfilter).
# The native jsonfilter binary is required for the policy scenarios. On the
# OpenWrt target it is /usr/bin/jsonfilter; the host test can name the verified
# binary with VPNM_TEST_JSONFILTER or put it on PATH.
JSONFILTER_BIN=${VPNM_TEST_JSONFILTER:-$(command -v jsonfilter 2>/dev/null || true)}
if [ -z "$JSONFILTER_BIN" ] || [ ! -x "$JSONFILTER_BIN" ]; then
	echo "jsonfilter is required for policy lifecycle tests (set VPNM_TEST_JSONFILTER or add jsonfilter to PATH)" >&2
	exit 1
fi
PBIN="$T/policy-bin"
NO_NFT_BIN="$T/policy-bin-no-nft"
NO_IP_BIN="$T/policy-bin-no-ip"
NO_JSON_BIN="$T/policy-bin-no-json"
mkdir -p "$PBIN" "$NO_NFT_BIN" "$NO_IP_BIN" "$NO_JSON_BIN"
cat > "$PBIN/nft" <<'STUB'
#!/bin/sh
case "$*" in
	"-j list tables")
		case "${STUB_NFT_TABLES:-absent}" in
			present)
				printf '%s\n' '{"nftables":[{"metainfo":{"version":"1.1.6","release_name":"test","json_schema_version":1}},{"table":{"family":"inet","name":"fw4","handle":1}},{"table":{"family":"inet","name":"vpnmanager","handle":2,"flags":["dormant"],"extra":"ignored"}}]}'
				exit 0
				;;
			absent)
				printf '%s\n' '{"nftables":[{"metainfo":{"version":"1.1.6","release_name":"test","json_schema_version":1}},{"table":{"family":"inet","name":"fw4","handle":1}}]}'
				exit 0
				;;
			empty)
				printf '%s\n' '{"nftables":[{"metainfo":{"version":"1.1.6","release_name":"test","json_schema_version":1}}]}'
				exit 0
				;;
			foreignfamily)
				printf '%s\n' '{"nftables":[{"metainfo":{"version":"1.1.6","release_name":"test","json_schema_version":1}},{"table":{"family":"ip","name":"vpnmanager","handle":3}}]}'
				exit 0
				;;
			badentry)
				printf '%s\n' '{"nftables":[{"metainfo":{"version":"1.1.6"}},{"table":"oops"},{"table":{"family":"inet","name":"fw4","handle":1}}]}'
				exit 0
				;;
			badfield)
				printf '%s\n' '{"nftables":[{"metainfo":{"version":"1.1.6"}},{"table":{"family":42,"name":"vpnmanager","handle":1}}]}'
				exit 0
				;;
			missingfield)
				printf '%s\n' '{"nftables":[{"metainfo":{"version":"1.1.6"}},{"table":{"family":"inet","name":"fw4"}}]}'
				exit 0
				;;
			nonobject)
				printf '%s\n' '{"nftables":[{"metainfo":{"version":"1.1.6"}},7,{"table":{"family":"inet","name":"fw4","handle":1}}]}'
				exit 0
				;;
			fail)
				printf 'nft: unable to inspect tables\n' >&2
				exit 1
				;;
			malformed)
				printf '{"nftables":['
				exit 0
				;;
			wrongshape)
				printf '[]\n'
				exit 0
				;;
			badshape)
				printf '{"nftables":{}}\n'
				exit 0
				;;
			*) exit 2 ;;
		esac
		;;
	"-j list chain inet fw4 input")
		case "${STUB_FW4_ADMISSION:-absent}" in
			present)
				printf '%s\n' '{"nftables":[{"metainfo":{"version":"1.1.6","release_name":"test","json_schema_version":1}},{"chain":{"family":"inet","table":"fw4","name":"input","handle":10,"comment":"vpnmanager:tproxy-input","type":"filter","hook":"input","prio":0,"policy":"drop"}},{"rule":{"family":"inet","table":"fw4","chain":"input","handle":6,"comment":"vpnmanager:tproxy-input","expr":[{"accept":null}]}}]}'
				exit 0
				;;
			absent)
				printf '%s\n' '{"nftables":[{"metainfo":{"version":"1.1.6","release_name":"test","json_schema_version":1}},{"chain":{"family":"inet","table":"fw4","name":"input","handle":10,"type":"filter","hook":"input","prio":0,"policy":"drop"}},{"rule":{"family":"inet","table":"fw4","chain":"input","handle":5,"comment":"foreign:x","expr":[{"match":{"op":"==","left":{"meta":{"key":"l4proto"}},"right":{"set":[6,17]}}},{"accept":null}]}}]}'
				exit 0
				;;
			foreignset)
				printf '%s\n' '{"nftables":[{"metainfo":{"version":"1.1.6","release_name":"test","json_schema_version":1}},{"chain":{"family":"inet","table":"fw4","name":"input","handle":10,"type":"filter","hook":"input","prio":0,"policy":"drop"}},{"rule":{"family":"inet","table":"fw4","chain":"input","handle":5,"comment":"foreign:set","expr":[{"match":{"op":"in","left":{"meta":{"key":"l4proto"}},"right":{"set":[6,17]}}},{"accept":null}]}},{"rule":{"family":"inet","table":"fw4","chain":"input","handle":6,"comment":"foreign:set","expr":[{"log":{"prefix":"foreign"}},{"accept":null}]}}]}'
				exit 0
				;;
			markerinstring)
				printf '%s\n' '{"nftables":[{"metainfo":{"version":"1.1.6","release_name":"test","json_schema_version":1}},{"chain":{"family":"inet","table":"fw4","name":"input","handle":10,"type":"filter","hook":"input","prio":0,"policy":"drop"}},{"rule":{"family":"inet","table":"fw4","chain":"input","handle":7,"comment":"foreign:text","expr":[{"log":{"prefix":"vpnmanager:tproxy-input"}},{"accept":null}]}}]}'
				exit 0
				;;
			chaincomment)
				printf '%s\n' '{"nftables":[{"metainfo":{"version":"1.1.6","release_name":"test","json_schema_version":1}},{"chain":{"family":"inet","table":"fw4","name":"input","handle":10,"comment":"vpnmanager:tproxy-input","type":"filter","hook":"input","prio":0,"policy":"drop"}}]}'
				exit 0
				;;
			foreignextra)
				printf '%s\n' '{"nftables":[{"metainfo":{"version":"1.1.6"}},{"chain":{"family":"inet","table":"fw4","name":"input","handle":10,"extra":"ignored"}},{"rule":{"family":"inet","table":"fw4","chain":"input","handle":5,"comment":"foreign:x","expr":[{"accept":null}],"extra":{"nested":true}}}]}'
				exit 0
				;;
			badrule)
				printf '%s\n' '{"nftables":[{"metainfo":{"version":"1.1.6"}},{"chain":{"family":"inet","table":"fw4","name":"input","handle":10}},{"rule":"oops"}]}'
				exit 0
				;;
			badcomment)
				printf '%s\n' '{"nftables":[{"metainfo":{"version":"1.1.6"}},{"chain":{"family":"inet","table":"fw4","name":"input","handle":10}},{"rule":{"family":"inet","table":"fw4","chain":"input","handle":5,"comment":7,"expr":[{"accept":null}]}}]}'
				exit 0
				;;
			badexpr)
				printf '%s\n' '{"nftables":[{"metainfo":{"version":"1.1.6"}},{"chain":{"family":"inet","table":"fw4","name":"input","handle":10}},{"rule":{"family":"inet","table":"fw4","chain":"input","handle":5,"comment":"foreign:x","expr":[5]}}]}'
				exit 0
				;;
			badchain)
				printf '%s\n' '{"nftables":[{"metainfo":{"version":"1.1.6"}},{"chain":"oops"}]}'
				exit 0
				;;
			fail)
				printf 'nft: unable to inspect fw4 input\n' >&2
				exit 1
				;;
			malformed)
				printf '{"nftables":['
				exit 0
				;;
			wrongshape)
				printf '[]\n'
				exit 0
				;;
			badshape)
				printf '{"nftables":{}}\n'
				exit 0
				;;
			*) exit 2 ;;
		esac
		;;
	*) printf 'unexpected nft arguments: %s\n' "$*" >&2; exit 2 ;;
esac
STUB
cat > "$PBIN/ip" <<'STUB'
#!/bin/sh
case "$*" in
	"-j -4 rule show")
		case "${STUB_IP_RULE:-absent}" in
			present)
				printf '%s\n' '[{"priority":0,"src":"all","table":"local"},{"priority":1000,"src":"all","fwmark":"0x1000","table":"1000","extra":"ignored"},{"priority":32766,"src":"all","table":"main"}]'
				exit 0
				;;
			absent)
				printf '%s\n' '[{"priority":0,"src":"all","table":"local"},{"priority":32766,"src":"all","table":"main"}]'
				exit 0
				;;
			foreign)
				printf '%s\n' '[{"priority":0,"src":"all","table":"local"},{"priority":32764,"src":"all","dst":"10.0.0.0/24","tos":"0x04","fwmark":"0x10/0xff","iif":"lo","oif":"br-lan","uidrange":"0-0","ipproto":"tcp","sport":"80","dport":"443","table":200,"suppress_prefixlength":0,"realms":"1/2","protocol":"static","dscp":"0x10","flowlabel":"0x12345","action":"to","unrelated":{"nested":true}},{"priority":32766,"src":"all","table":"main"}]'
				exit 0
				;;
			numeric)
				printf '%s\n' '[{"priority":1000,"src":"all","table":1000}]'
				exit 0
				;;
			badentry)
				printf '%s\n' '[{"priority":0,"src":"all","table":"local"},{"priority":32766,"table":"main"}]'
				exit 0
				;;
			badtable)
				printf '%s\n' '[{"priority":0,"src":"all","table":{"x":1}}]'
				exit 0
				;;
			badpriority)
				printf '%s\n' '[{"priority":"0","src":"all","table":"local"}]'
				exit 0
				;;
			nonobject)
				printf '%s\n' '[{"priority":0,"src":"all","table":"main"},7]'
				exit 0
				;;
			empty)
				printf '[]\n'
				exit 0
				;;
			fail)
				printf 'ip: unable to inspect rules\n' >&2
				exit 1
				;;
			malformed)
				printf '[{"priority":0,'
				exit 0
				;;
			wrongshape)
				printf '{"rules":[]}\n'
				exit 0
				;;
			*) exit 2 ;;
		esac
		;;
	"-j -4 route show table all")
		case "${STUB_IP_ROUTE:-absent}" in
			present)
				printf '%s\n' '[{"dst":"default","dev":"eth0"},{"type":"local","dst":"default","dev":"lo","table":"1000","scope":"host"},{"type":"local","dst":"127.0.0.1","dev":"lo","table":"local","protocol":"kernel","scope":"host","prefsrc":"127.0.0.1"}]'
				exit 0
				;;
			absent)
				printf '%s\n' '[{"dst":"default","dev":"eth0"},{"dst":"10.2.0.0/24","dev":"br-lan","table":"200","scope":"link"},{"type":"local","dst":"127.0.0.1","dev":"lo","table":"local","protocol":"kernel","scope":"host","prefsrc":"127.0.0.1"}]'
				exit 0
				;;
			foreign)
				printf '%s\n' '[{"dst":"default","gateway":"10.0.0.1","dev":"eth0","protocol":"static","scope":"global","prefsrc":"10.0.0.2","metric":100,"flags":["onlink"],"mtu":1500,"window":100,"unrelated":{"nested":true}},{"dst":"127.0.0.1","dev":"lo","table":"local","protocol":"kernel","scope":"host","prefsrc":"127.0.0.1"}]'
				exit 0
				;;
			numeric)
				printf '%s\n' '[{"dst":"default","dev":"lo","table":1000}]'
				exit 0
				;;
			badentry)
				printf '%s\n' '[{"dst":"default","dev":"eth0"},{"dst":"local","table":{"x":1}}]'
				exit 0
				;;
			baddst)
				printf '%s\n' '[{"dst":42,"table":"main"}]'
				exit 0
				;;
			nonobject)
				printf '%s\n' '[{"dst":"default","dev":"eth0"},7]'
				exit 0
				;;
			empty)
				printf '[]\n'
				exit 0
				;;
			fail)
				printf 'ip: unable to inspect route tables\n' >&2
				exit 1
				;;
			malformed)
				printf '[{"dst":"default",'
				exit 0
				;;
			wrongshape)
				printf '{"routes":[]}\n'
				exit 0
				;;
			*) exit 2 ;;
		esac
		;;
	*) printf 'unexpected ip arguments: %s\n' "$*" >&2; exit 2 ;;
esac
STUB
cp "$JSONFILTER_BIN" "$PBIN/jsonfilter"
cp "$JSONFILTER_BIN" "$NO_NFT_BIN/jsonfilter"
cp "$JSONFILTER_BIN" "$NO_IP_BIN/jsonfilter"
cp "$PBIN/nft" "$NO_IP_BIN/nft"
cp "$PBIN/ip" "$NO_NFT_BIN/ip"
cp "$PBIN/nft" "$NO_JSON_BIN/nft"
cp "$PBIN/ip" "$NO_JSON_BIN/ip"
chmod 0755 "$PBIN/nft" "$PBIN/ip" "$PBIN/jsonfilter" "$NO_NFT_BIN/ip" "$NO_NFT_BIN/jsonfilter" \
	"$NO_IP_BIN/nft" "$NO_IP_BIN/jsonfilter" "$NO_JSON_BIN/nft" "$NO_JSON_BIN/ip"

# Environment helper: one function level sets the scenario values that
# run_install/run_remove forward to the real script process.
stub_run_remove() {
	P_BIN=$1; P_NT=$2; P_FW=$3; P_IR=$4; P_RT=$5; shift 5
	run_remove "$@"
	_stub_rc=$?
	P_BIN=""; P_NT=absent; P_FW=absent; P_IR=absent; P_RT=absent
	return $_stub_rc
}
stub_run_install() {
	P_BIN=$1; P_NT=$2; P_FW=$3; P_IR=$4; P_RT=$5; shift 5
	run_install "$@"
	_stub_rc=$?
	P_BIN=""; P_NT=absent; P_FW=absent; P_IR=absent; P_RT=absent
	return $_stub_rc
}

run_fail_no_success() {
	_case_name=$1; shift
	set +e
	_case_out=$("$@" 2>&1)
	_case_rc=$?
	set -e
	if [ "$_case_rc" -eq 8 ]; then
		ok "$_case_name"
	else
		bad "$_case_name (ожидался 8, получен $_case_rc)"
		printf '%s\n' "$_case_out" | sed 's/^/  /' >&2
	fi
	case "$_case_out" in
		*"полная очистка Test Build и данных завершена"*|*"Test Build удалена"*|*"чистое состояние"*|*"уже установлена"*)
			bad "$_case_name: false success report" ;;
		*)
			ok "$_case_name: no false success report" ;;
	esac
}

# A refusal before any deletion must keep manifest, payload, user data and the
# manifest status. Restoring diagnostics must let the same operation complete.
policy_remove_refusal() {
	_case_name=$1; shift
	install_ok "$_case_name: install"
	mkdir -p "$R/etc/vpnmanager"
	printf 'keep\n' > "$R/etc/vpnmanager/keep.json"
	run_fail_no_success "$_case_name" stub_run_remove "$@" --all --confirm-delete-data
	assert_content "$R/etc/vpnmanager/keep.json" keep "$_case_name: user data kept"
	assert_present /usr/sbin/vpnmand "$_case_name: payload kept"
	assert_present /etc/vpnmanager-test/manifest.json "$_case_name: manifest kept"
	"$HELPER" validate-manifest "$R/etc/vpnmanager-test/manifest.json" >/dev/null 2>&1 && ok "$_case_name: manifest valid" || bad "$_case_name: manifest invalid"
	[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = installed ] && ok "$_case_name: status installed" || bad "$_case_name: status changed"
	expect "$_case_name: retry after diagnostics restored" 0 stub_run_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
	assert_roots_absent "$_case_name: retry"
}

# Admission-rule checks run after the include is removed and firewall reloaded,
# so the manifest becomes partial-remove; recovery information must survive.
policy_remove_admission_refusal() {
	_case_name=$1; _case_fw=$2
	install_ok "$_case_name: install"
	mkdir -p "$R/etc/vpnmanager"
	printf 'keep\n' > "$R/etc/vpnmanager/keep.json"
	run_fail_no_success "$_case_name" stub_run_remove "$PBIN" absent "$_case_fw" absent absent --all --confirm-delete-data
	assert_present /etc/vpnmanager-test/manifest.json "$_case_name: manifest kept"
	"$HELPER" validate-manifest "$R/etc/vpnmanager-test/manifest.json" >/dev/null 2>&1 && ok "$_case_name: manifest valid" || bad "$_case_name: manifest invalid"
	[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = partial-remove ] && ok "$_case_name: status partial-remove" || bad "$_case_name: status is not partial-remove"
	expect "$_case_name: retry after diagnostics restored" 0 stub_run_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
	assert_roots_absent "$_case_name: retry"
}

# Installer must refuse PRESENT and UNKNOWN before creating any state.
policy_install_refusal() {
	_case_name=$1; shift
	run_fail_no_success "$_case_name" stub_run_install "$@"
	assert_absent /etc/vpnmanager-test "$_case_name: no manifest directory"
	assert_absent /usr/sbin/vpnmand "$_case_name: no payload"
	expect "$_case_name: retry after diagnostics restored" 0 stub_run_install "$PBIN" absent absent absent absent
	expect "$_case_name: cleanup" 0 stub_run_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
	assert_roots_absent "$_case_name: cleanup"
}

# 18.1 Clean stub-driven install/remove and idempotency (all resources ABSENT).
expect "stub install with all resources absent" 0 stub_run_install "$PBIN" absent absent absent absent
expect "stub remove with all resources conclusively absent" 0 stub_run_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
assert_roots_absent "stub clean removal"
expect "stub repeated clean removal is idempotent" 0 stub_run_remove "$PBIN" absent absent absent absent --all --confirm-delete-data

# 18.2 nft table JSON: present, absent, malformed, wrong shape, failure, missing tools.
policy_remove_refusal "nft table present" "$PBIN" present absent absent absent
expect "install accepts empty nft tables listing (ABSENT)" 0 stub_run_install "$PBIN" empty absent absent absent
expect "remove accepts empty nft tables listing (ABSENT)" 0 stub_run_remove "$PBIN" empty absent absent absent --all --confirm-delete-data
policy_remove_refusal "nft table inspection failure (UNKNOWN)" "$PBIN" fail absent absent absent
policy_remove_refusal "nft table malformed JSON (UNKNOWN)" "$PBIN" malformed absent absent absent
policy_remove_refusal "nft table wrong root shape (UNKNOWN)" "$PBIN" wrongshape absent absent absent
policy_remove_refusal "nft table wrong nftables shape (UNKNOWN)" "$PBIN" badshape absent absent absent
policy_remove_refusal "nft table malformed nested table entry (UNKNOWN)" "$PBIN" badentry absent absent absent
policy_remove_refusal "nft table required family wrong type (UNKNOWN)" "$PBIN" badfield absent absent absent
policy_remove_refusal "nft table missing required handle (UNKNOWN)" "$PBIN" missingfield absent absent absent
policy_remove_refusal "nft table non-object array entry (UNKNOWN)" "$PBIN" nonobject absent absent absent
policy_remove_refusal "nft command missing (UNKNOWN)" "$NO_NFT_BIN" absent absent absent absent
policy_remove_refusal "jsonfilter missing for nft (UNKNOWN)" "$NO_JSON_BIN" absent absent absent absent
expect "install accepts foreign family vpnmanager table (not inet)" 0 stub_run_install "$PBIN" foreignfamily absent absent absent
expect "remove accepts foreign family vpnmanager table" 0 stub_run_remove "$PBIN" foreignfamily absent absent absent --all --confirm-delete-data
assert_roots_absent "foreign family table cleanup"

# 18.3 fw4 admission JSON: present/absent/unknown and marker isolation.
policy_remove_admission_refusal "fw4 admission rule present" present
policy_remove_admission_refusal "fw4 admission inspection failure after reload success (UNKNOWN)" fail
policy_remove_admission_refusal "fw4 admission malformed JSON (UNKNOWN)" malformed
policy_remove_admission_refusal "fw4 admission wrong root shape (UNKNOWN)" wrongshape
policy_remove_admission_refusal "fw4 admission wrong nftables shape (UNKNOWN)" badshape
policy_remove_admission_refusal "fw4 admission malformed rule object (UNKNOWN)" badrule
policy_remove_admission_refusal "fw4 admission rule comment wrong type (UNKNOWN)" badcomment
policy_remove_admission_refusal "fw4 admission malformed rule expr entry (UNKNOWN)" badexpr
policy_remove_admission_refusal "fw4 admission malformed chain object (UNKNOWN)" badchain
policy_install_refusal "install refuses fw4 admission rule present" "$PBIN" absent present absent absent
policy_install_refusal "install refuses fw4 admission inspection failure (UNKNOWN)" "$PBIN" absent fail absent absent
policy_install_refusal "install refuses fw4 admission malformed JSON (UNKNOWN)" "$PBIN" absent malformed absent absent
policy_install_refusal "install refuses fw4 admission wrong shape (UNKNOWN)" "$PBIN" absent wrongshape absent absent
policy_install_refusal "install refuses fw4 admission with jsonfilter missing (UNKNOWN)" "$NO_JSON_BIN" absent absent absent absent
policy_install_refusal "install refuses fw4 malformed rule object (UNKNOWN)" "$PBIN" absent badrule absent absent
policy_install_refusal "install refuses fw4 rule comment wrong type (UNKNOWN)" "$PBIN" absent badcomment absent absent
for fw in foreignset markerinstring chaincomment foreignextra; do
	expect "install accepts fw4 $fw (ABSENT)" 0 stub_run_install "$PBIN" absent "$fw" absent absent
	expect "remove accepts fw4 $fw (ABSENT)" 0 stub_run_remove "$PBIN" absent "$fw" absent absent --all --confirm-delete-data
	assert_roots_absent "fw4 $fw cleanup"
done

# 18.4 Ordinary removal admission UNKNOWN keeps user data and manifest.
install_ok "ordinary admission unknown: install"
mkdir -p "$R/etc/vpnmanager"
printf 'keep\n' > "$R/etc/vpnmanager/keep.json"
run_fail_no_success "ordinary removal refuses admission UNKNOWN" stub_run_remove "$PBIN" absent fail absent absent
assert_content "$R/etc/vpnmanager/keep.json" keep "ordinary admission unknown: user data kept"
assert_present /etc/vpnmanager-test/manifest.json "ordinary admission unknown: manifest kept"
[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = partial-remove ] && ok "ordinary admission unknown: status partial-remove" || bad "ordinary admission unknown: status is not partial-remove"
expect "ordinary admission unknown: retry --all after diagnostics restored" 0 stub_run_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
assert_roots_absent "ordinary admission unknown: retry"

# 18.5 IPv4 rule JSON: present/absent/unknown/numeric table and foreign fields.
policy_remove_refusal "ip rule present" "$PBIN" absent absent present absent
policy_remove_refusal "ip rule numeric table 1000 present" "$PBIN" absent absent numeric absent
policy_remove_refusal "ip rule inspection failure (UNKNOWN)" "$PBIN" absent absent fail absent
policy_remove_refusal "ip rule malformed JSON (UNKNOWN)" "$PBIN" absent absent malformed absent
policy_remove_refusal "ip rule wrong root shape (UNKNOWN)" "$PBIN" absent absent wrongshape absent
policy_remove_refusal "ip rule malformed object missing src (UNKNOWN)" "$PBIN" absent absent badentry absent
policy_remove_refusal "ip rule table wrong type (UNKNOWN)" "$PBIN" absent absent badtable absent
policy_remove_refusal "ip rule priority wrong type (UNKNOWN)" "$PBIN" absent absent badpriority absent
policy_remove_refusal "ip rule non-object array entry (UNKNOWN)" "$PBIN" absent absent nonobject absent
policy_remove_refusal "ip command missing (UNKNOWN)" "$NO_IP_BIN" absent absent absent absent
policy_remove_refusal "jsonfilter missing for ip rule (UNKNOWN)" "$NO_JSON_BIN" absent absent absent absent
for rule in foreign empty; do
	expect "install accepts ip rule $rule (ABSENT)" 0 stub_run_install "$PBIN" absent absent "$rule" absent
	expect "remove accepts ip rule $rule (ABSENT)" 0 stub_run_remove "$PBIN" absent absent "$rule" absent --all --confirm-delete-data
	assert_roots_absent "ip rule $rule cleanup"
done

# 18.6 Route table JSON: present/absent/unknown/numeric table and foreign fields.
policy_remove_refusal "route table present" "$PBIN" absent absent absent present
policy_remove_refusal "route numeric table 1000 present" "$PBIN" absent absent absent numeric
policy_remove_refusal "route inspection failure (UNKNOWN)" "$PBIN" absent absent absent fail
policy_remove_refusal "route malformed JSON (UNKNOWN)" "$PBIN" absent absent absent malformed
policy_remove_refusal "route wrong root shape (UNKNOWN)" "$PBIN" absent absent absent wrongshape
policy_remove_refusal "route malformed object table wrong type (UNKNOWN)" "$PBIN" absent absent absent badentry
policy_remove_refusal "route required dst wrong type (UNKNOWN)" "$PBIN" absent absent absent baddst
policy_remove_refusal "route non-object array entry (UNKNOWN)" "$PBIN" absent absent absent nonobject
policy_remove_refusal "jsonfilter missing for route (UNKNOWN)" "$NO_JSON_BIN" absent absent absent absent
for route in foreign empty; do
	expect "install accepts route $route (ABSENT)" 0 stub_run_install "$PBIN" absent absent absent "$route"
	expect "remove accepts route $route (ABSENT)" 0 stub_run_remove "$PBIN" absent absent absent "$route" --all --confirm-delete-data
	assert_roots_absent "route $route cleanup"
done

# 18.7 Firewall reload failure keeps recoverable manifest and retry completes.
install_ok "stub reload failure: install"
mkdir -p "$R/etc/vpnmanager"
printf 'keep\n' > "$R/etc/vpnmanager/keep.json"
stub_run_fwfail() { P_FWFAIL=1; stub_run_remove "$@"; _stub_rc=$?; P_FWFAIL=0; return $_stub_rc; }
run_fail_no_success "firewall reload failure refuses removal" stub_run_fwfail "$PBIN" absent absent absent absent --all --confirm-delete-data
assert_present /etc/vpnmanager-test/manifest.json "firewall reload failure: manifest kept"
[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = partial-remove ] && ok "firewall reload failure: status partial-remove" || bad "firewall reload failure: status is not partial-remove"
expect "firewall reload failure: retry" 0 stub_run_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
assert_roots_absent "firewall reload failure: retry"

# 18.8 Installer refuses PRESENT/UNKNOWN before any change.
policy_install_refusal "install refuses residual nft table" "$PBIN" present absent absent absent
policy_install_refusal "install refuses nft table inspection failure (UNKNOWN)" "$PBIN" fail absent absent absent
policy_install_refusal "install refuses nft table malformed nested entry (UNKNOWN)" "$PBIN" badentry absent absent absent
policy_install_refusal "install refuses nft table family wrong type (UNKNOWN)" "$PBIN" badfield absent absent absent
policy_install_refusal "install refuses nft table malformed JSON (UNKNOWN)" "$PBIN" malformed absent absent absent
policy_install_refusal "install refuses nft table wrong shape (UNKNOWN)" "$PBIN" wrongshape absent absent absent
policy_install_refusal "install refuses missing nft (UNKNOWN)" "$NO_NFT_BIN" absent absent absent absent
policy_install_refusal "install refuses residual ip rule" "$PBIN" absent absent present absent
policy_install_refusal "install refuses ip rule malformed JSON (UNKNOWN)" "$PBIN" absent absent malformed absent
policy_install_refusal "install refuses ip rule table wrong type (UNKNOWN)" "$PBIN" absent absent badtable absent
policy_install_refusal "install refuses ip rule malformed object (UNKNOWN)" "$PBIN" absent absent badentry absent
policy_install_refusal "install refuses missing ip (UNKNOWN)" "$NO_IP_BIN" absent absent absent absent
policy_install_refusal "install refuses residual route table" "$PBIN" absent absent absent present
policy_install_refusal "install refuses route malformed JSON (UNKNOWN)" "$PBIN" absent absent absent malformed
policy_install_refusal "install refuses route malformed object (UNKNOWN)" "$PBIN" absent absent absent badentry
policy_install_refusal "install refuses route dst wrong type (UNKNOWN)" "$PBIN" absent absent absent baddst
policy_install_refusal "install refuses jsonfilter missing (UNKNOWN)" "$NO_JSON_BIN" absent absent absent absent

# 18.9 Foreign resources with extra fields are not treated as owned.
expect "install accepts valid foreign JSON resources" 0 stub_run_install "$PBIN" foreignfamily foreignset foreign foreign
assert_present /usr/sbin/vpnmand "foreign resources: payload installed"
expect "remove accepts valid foreign JSON resources" 0 stub_run_remove "$PBIN" foreignfamily foreignset foreign foreign --all --confirm-delete-data
assert_roots_absent "foreign resources: removal"

# 19. Missing-manifest --all: native JSON diagnostics, fixed roots/allowlist.
OWNED_CRON_LINE='0 4 * * * /usr/sbin/logrotate /etc/logrotate.d/vpnmanager >/dev/null 2>&1 # vpnmanager-logrotate'
INC="$R/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft"
nom_manifest_seed_cron() {
	mkdir -p "$R/etc/crontabs"
	printf '# unrelated\n0 1 * * * /bin/true # keep\n%s\n' "$OWNED_CRON_LINE" > "$R/etc/crontabs/root"
}
nom_manifest_refuse() {
	_name=$1; shift
	run_fail_no_success "$_name" stub_run_remove "$@" --all --confirm-delete-data
	[ "$(sha256sum "$R/etc/crontabs/root" | awk '{print $1}')" = "$_nom_cron" ] && ok "$_name: crontab unchanged" || bad "$_name: crontab changed"
	grep -Fq '0 1 * * * /bin/true # keep' "$R/etc/crontabs/root" && ok "$_name: unrelated cron preserved" || bad "$_name: unrelated cron lost"
	grep -Fq "$OWNED_CRON_LINE" "$R/etc/crontabs/root" && ok "$_name: owned cron not removed before diagnostics" || bad "$_name: owned cron removed before diagnostics"
}
clean_missing_manifest_state() {
	for root in $ROOTS; do rm -rf "$R$root"; done
	rm -f "$INC" "$R/usr/sbin/vpnmand" "$R/usr/bin/xray" "$R/usr/libexec/vpnmanager/vpmtestctl" \
		"$R/etc/init.d/vpnmanager" "$R/etc/logrotate.d/vpnmanager" \
		"$R/usr/share/vpnmanager/defaults/settings.json" "$R/lib/upgrade/keep.d/vpnmanager" \
		"$R/usr/share/rpcd/acl.d/luci-app-vpnmanager.json" "$R/usr/share/luci/menu.d/luci-app-vpnmanager.json"
	for v in overview profiles subscriptions server devices logs datetime; do
		rm -f "$R/www/luci-static/resources/view/vpnmanager/$v.js"
	done
	rm -f "$R/tmp/vpm-fw4-admission"
}
clean_missing_manifest_state
nom_manifest_seed_cron
_nom_cron=$(sha256sum "$R/etc/crontabs/root" | awk '{print $1}')
nom_manifest_refuse "no-manifest nft table present" "$PBIN" present absent absent absent
nom_manifest_refuse "no-manifest nft table failure (UNKNOWN)" "$PBIN" fail absent absent absent
nom_manifest_refuse "no-manifest nft table malformed JSON (UNKNOWN)" "$PBIN" malformed absent absent absent
nom_manifest_refuse "no-manifest nft table wrong shape (UNKNOWN)" "$PBIN" wrongshape absent absent absent
nom_manifest_refuse "no-manifest nft table malformed nested entry (UNKNOWN)" "$PBIN" badentry absent absent absent
nom_manifest_refuse "no-manifest nft table family wrong type (UNKNOWN)" "$PBIN" badfield absent absent absent
nom_manifest_refuse "no-manifest nft missing (UNKNOWN)" "$NO_NFT_BIN" absent absent absent absent
nom_manifest_refuse "no-manifest jsonfilter missing (UNKNOWN)" "$NO_JSON_BIN" absent absent absent absent
nom_manifest_refuse "no-manifest fw4 admission present without include" "$PBIN" absent present absent absent
nom_manifest_refuse "no-manifest fw4 admission failure (UNKNOWN)" "$PBIN" absent fail absent absent
nom_manifest_refuse "no-manifest fw4 admission malformed JSON (UNKNOWN)" "$PBIN" absent malformed absent absent
nom_manifest_refuse "no-manifest fw4 admission wrong shape (UNKNOWN)" "$PBIN" absent wrongshape absent absent
nom_manifest_refuse "no-manifest fw4 malformed rule object (UNKNOWN)" "$PBIN" absent badrule absent absent
nom_manifest_refuse "no-manifest fw4 rule comment wrong type (UNKNOWN)" "$PBIN" absent badcomment absent absent
nom_manifest_refuse "no-manifest ip rule present" "$PBIN" absent absent present absent
nom_manifest_refuse "no-manifest ip rule failure (UNKNOWN)" "$PBIN" absent absent fail absent
nom_manifest_refuse "no-manifest ip rule malformed JSON (UNKNOWN)" "$PBIN" absent absent malformed absent
nom_manifest_refuse "no-manifest ip rule wrong shape (UNKNOWN)" "$PBIN" absent absent wrongshape absent
nom_manifest_refuse "no-manifest ip rule table wrong type (UNKNOWN)" "$PBIN" absent absent badtable absent
nom_manifest_refuse "no-manifest ip missing (UNKNOWN)" "$NO_IP_BIN" absent absent absent absent
nom_manifest_refuse "no-manifest route present" "$PBIN" absent absent absent present
nom_manifest_refuse "no-manifest route failure (UNKNOWN)" "$PBIN" absent absent absent fail
nom_manifest_refuse "no-manifest route malformed JSON (UNKNOWN)" "$PBIN" absent absent absent malformed
nom_manifest_refuse "no-manifest route wrong shape (UNKNOWN)" "$PBIN" absent absent absent wrongshape
nom_manifest_refuse "no-manifest route malformed object (UNKNOWN)" "$PBIN" absent absent absent badentry
nom_manifest_refuse "no-manifest route dst wrong type (UNKNOWN)" "$PBIN" absent absent absent baddst
set +e
nom_manifest_dry_out=$(stub_run_remove "$PBIN" absent absent absent absent --all --dry-run 2>&1)
_dry_rc=$?
set -e
[ "$_dry_rc" -eq 0 ] && ok "no-manifest --all dry-run succeeds after diagnostics" || bad "no-manifest --all dry-run failed ($_dry_rc)"
case "$nom_manifest_dry_out" in
	*"полная очистка Test Build и данных завершена"*) bad "no-manifest --all dry-run reported success" ;;
	*) ok "no-manifest --all dry-run does not report success" ;;
esac
grep -Fq "$OWNED_CRON_LINE" "$R/etc/crontabs/root" && ok "no-manifest --all dry-run changed no crontab" || bad "no-manifest --all dry-run changed crontab"
# An owned include with the matching loaded admission marker is removed through
# allowlist cleanup, native reload and exact admission verification.
mkdir -p "$(dirname "$INC")" "$R/tmp"
printf 'meta mark 0x1000 accept comment "vpnmanager:tproxy-input"\n' > "$INC"
: > "$R/tmp/vpm-fw4-admission"
expect "no-manifest --all removes owned include and reloads firewall" 0 run_remove --all --confirm-delete-data
assert_absent /usr/share/nftables/chain-pre/input/90-vpnmanager-tproxy.nft "no-manifest include removed"
[ ! -e "$R/tmp/vpm-fw4-admission" ] && ok "no-manifest reload cleared admission marker" || bad "no-manifest reload left admission marker"
[ "$(grep -Fc '# vpnmanager-logrotate' "$R/etc/crontabs/root" 2>/dev/null || true)" = 0 ] && ok "no-manifest clean removal removed only owned cron line" || bad "no-manifest clean removal left owned cron line"
grep -Fq '0 1 * * * /bin/true # keep' "$R/etc/crontabs/root" && ok "no-manifest clean removal preserved unrelated cron" || bad "no-manifest clean removal lost unrelated cron"
assert_roots_absent "no-manifest include cleanup"
expect "no-manifest repeated clean removal is idempotent" 0 stub_run_remove "$PBIN" absent absent absent absent --all --confirm-delete-data

# Missing-manifest ordinary removal refuses; --all requires confirmation and
# performs a read-only dry-run.
clean_missing_manifest_state
mkdir -p "$R/etc/vpnmanager"
printf 'user-data\n' > "$R/etc/vpnmanager/user.json"
nom_manifest_seed_cron
_nom_cron=$(sha256sum "$R/etc/crontabs/root" | awk '{print $1}')
expect "ordinary removal without manifest refuses" 6 run_remove
assert_content "$R/etc/vpnmanager/user.json" user-data "ordinary missing-manifest refusal kept data"
expect "missing-manifest --all without confirmation noninteractive" 7 stub_run_remove "$PBIN" absent absent absent absent --all
assert_content "$R/etc/vpnmanager/user.json" user-data "missing-manifest --all refusal kept data"
[ "$(sha256sum "$R/etc/crontabs/root" | awk '{print $1}')" = "$_nom_cron" ] && ok "missing-manifest --all refusal kept crontab" || bad "missing-manifest --all refusal changed crontab"
snapshot "$T/before-missing-dry-all"
expect "missing-manifest --all dry-run" 0 stub_run_remove "$PBIN" absent absent absent absent --all --dry-run
snapshot "$T/after-missing-dry-all"
cmp -s "$T/before-missing-dry-all" "$T/after-missing-dry-all" && ok "missing-manifest --all dry-run changed nothing" || bad "missing-manifest --all dry-run changed root"
expect "missing-manifest --all confirmed removes fixed root" 0 stub_run_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
assert_roots_absent "missing-manifest root cleanup"

# Missing-manifest --all cleans all managed roots and allowlisted payload only;
# foreign files and unrelated crontab lines are preserved.
install_ok "missing-manifest full cleanup setup"
mkdir -p "$R/etc/vpnmanager/sub" "$R/var/log/vpnmanager" "$R/tmp/vpnmanager" "$R/var/run/vpn-manager"
printf 'app\n' > "$R/etc/vpnmanager/user.json"
printf 'log\n' > "$R/var/log/vpnmanager/vpnmanager.log"
printf 'foreign\n' > "$R/usr/share/vpnmanager/foreign.txt"
printf 'outside\n' > "$T/outside-missing-keep"
rm -f "$R/etc/vpnmanager-test/manifest.json"
expect "missing-manifest --all removes roots and allowlisted payload" 0 run_remove --all --confirm-delete-data
assert_roots_absent "missing-manifest full cleanup roots"
for p in /usr/bin/xray /usr/sbin/vpnmand /usr/libexec/vpnmanager/vpmtestctl /etc/init.d/vpnmanager /etc/logrotate.d/vpnmanager /usr/share/vpnmanager/defaults/settings.json /lib/upgrade/keep.d/vpnmanager /usr/share/rpcd/acl.d/luci-app-vpnmanager.json /usr/share/luci/menu.d/luci-app-vpnmanager.json /www/luci-static/resources/view/vpnmanager/overview.js; do
	assert_absent "$p" "missing-manifest payload removed: $p"
done
assert_content "$R/usr/share/vpnmanager/foreign.txt" foreign "missing-manifest preserved foreign sibling"
assert_content "$T/outside-missing-keep" outside "missing-manifest preserved outside file"
[ "$(grep -Fc '# vpnmanager-logrotate' "$R/etc/crontabs/root" 2>/dev/null || true)" = 0 ] && ok "missing-manifest full cleanup removed owned cron" || bad "missing-manifest full cleanup left owned cron"
grep -Fq '0 1 * * * /bin/true # keep' "$R/etc/crontabs/root" && ok "missing-manifest full cleanup preserved unrelated cron" || bad "missing-manifest full cleanup lost unrelated cron"
expect "missing-manifest repeated cleanup is idempotent" 0 run_remove --all --confirm-delete-data

# An unusable manifest is refused by ordinary removal and handled by --all.
install_ok "invalid manifest setup"
printf 'not-json\n' > "$R/etc/vpnmanager-test/manifest.json"
expect "ordinary removal refuses invalid manifest" 6 run_remove
assert_present /usr/sbin/vpnmand "invalid manifest ordinary refusal kept payload"
assert_present /etc/vpnmanager-test/manifest.json "invalid manifest ordinary refusal kept manifest"
expect "missing-manifest --all handles invalid manifest" 0 run_remove --all --confirm-delete-data
assert_roots_absent "invalid manifest --all cleanup"
assert_absent /usr/sbin/vpnmand "invalid manifest --all removed payload"

# APK ownership, payload owner, symlink and unexpected object refusals.
clean_missing_manifest_state
install_ok "missing-manifest APK refusal setup"
mkdir -p "$R/etc/vpnmanager"
printf 'apk\n' > "$R/etc/vpnmanager/apk-owned.bin"
rm -f "$R/etc/vpnmanager-test/manifest.json"
nom_manifest_seed_cron
_nom_cron=$(sha256sum "$R/etc/crontabs/root" | awk '{print $1}')
expect "missing-manifest --all refuses APK-owned payload (mock)" 4 run_remove_mock /usr/sbin/vpnmand "" --all --confirm-delete-data
assert_present /usr/sbin/vpnmand "APK-owned payload preserved"
assert_content "$R/etc/vpnmanager/apk-owned.bin" apk "data root preserved after APK payload refusal"
[ "$(sha256sum "$R/etc/crontabs/root" | awk '{print $1}')" = "$_nom_cron" ] && ok "APK payload refusal kept crontab" || bad "APK payload refusal changed crontab"
expect "missing-manifest --all refuses APK-owned root entry (mock)" 4 run_remove_mock /etc/vpnmanager/apk-owned.bin "" --all --confirm-delete-data
assert_content "$R/etc/vpnmanager/apk-owned.bin" apk "APK-owned root entry preserved"
expect "missing-manifest --all unknown APK ownership refuses (mock)" 4 run_remove_mock "" /usr/sbin/vpnmand --all --confirm-delete-data
assert_present /usr/sbin/vpnmand "unknown APK ownership payload preserved"
expect "missing-manifest --all cleanup after APK refusal" 0 run_remove --all --confirm-delete-data
assert_roots_absent "missing-manifest APK refusal cleanup"

clean_missing_manifest_state
mkdir -p "$R/usr/sbin"
printf 'payload\n' > "$R/usr/sbin/vpnmand"
install_reject_missing_uid() { uid_value=$1; shift; VPNM_TEST_ROOT_UID="$uid_value" run_remove "$@"; }
expect "missing-manifest --all refuses payload owned by other uid" 4 install_reject_missing_uid 1000 --all --confirm-delete-data
assert_content "$R/usr/sbin/vpnmand" payload "other-uid payload preserved"
expect "missing-manifest --all refuses unreadable payload owner" 4 install_reject_missing_uid unknown --all --confirm-delete-data
assert_content "$R/usr/sbin/vpnmand" payload "unreadable owner payload preserved"
rm -f "$R/usr/sbin/vpnmand"

clean_missing_manifest_state
if [ "$SYMLINK_OK" -eq 1 ]; then
	mkdir -p "$T/missing-ext"
	printf 'ext-file\n' > "$T/missing-ext/control"
	printf 'ext-dir\n' > "$T/missing-ext/keep"
	mkdir -p "$R/usr/sbin"
	ln -s "$T/missing-ext/control" "$R/usr/sbin/vpnmand"
	expect "missing-manifest --all refuses symlink payload" 4 run_remove --all --confirm-delete-data
	[ -L "$R/usr/sbin/vpnmand" ] && ok "symlink payload preserved" || bad "symlink payload changed"
	assert_content "$T/missing-ext/control" ext-file "symlink payload target preserved"
	rm -f "$R/usr/sbin/vpnmand"
	mkdir -p "$R/etc"
	ln -s "$T/missing-ext" "$R/etc/vpnmanager"
	expect "missing-manifest --all refuses symlink root" 4 run_remove --all --confirm-delete-data
	assert_content "$T/missing-ext/keep" ext-dir "symlink root target preserved"
	rm -f "$R/etc/vpnmanager"
	mkdir -p "$R/usr"
	rm -rf "$R/usr/libexec"
	ln -s "$T/missing-ext" "$R/usr/libexec"
	expect "missing-manifest --all refuses symlink payload parent" 4 run_remove --all --confirm-delete-data
	assert_content "$T/missing-ext/keep" ext-dir "symlink parent target preserved"
	rm -f "$R/usr/libexec"
else
	blocked "missing-manifest symlink scenarios (no symlink support)"
fi

clean_missing_manifest_state
mkdir -p "$R/etc/vpnmanager"
if mkfifo "$R/etc/vpnmanager/unexpected-fifo" 2>/dev/null; then
	expect "missing-manifest --all refuses unexpected filesystem type" 4 run_remove --all --confirm-delete-data
	[ -p "$R/etc/vpnmanager/unexpected-fifo" ] && ok "unexpected fifo preserved" || bad "unexpected fifo removed"
	rm -f "$R/etc/vpnmanager/unexpected-fifo"
else
	blocked "missing-manifest unexpected filesystem type (mkfifo unavailable)"
fi
rm -rf "$R/etc/vpnmanager"

# Partial cleanup with an unusable manifest: firewall reload failure retains the
# manifest, and retry completes after the reload succeeds.
clean_missing_manifest_state
install_ok "missing-manifest reload retry setup"
printf 'broken manifest\n' > "$R/etc/vpnmanager-test/manifest.json"
mkdir -p "$R/tmp"
: > "$R/tmp/vpm-fw4-admission"
before_manifest_sha=$(sha256sum "$R/etc/vpnmanager-test/manifest.json" | awk '{print $1}')
run_fail_no_success "missing-manifest firewall reload failure refuses removal" env VPNM_TEST_ROOT="$R" VPNM_TEST_HELPER="$HELPER" VPNM_TEST_FW4_RELOAD_FAIL=1 "$SHELL_BIN" tools/test-remove.sh --all --confirm-delete-data
[ -f "$R/etc/vpnmanager-test/manifest.json" ] && ok "missing-manifest partial failure kept unusable manifest" || bad "missing-manifest partial failure lost manifest"
[ "$(sha256sum "$R/etc/vpnmanager-test/manifest.json" | awk '{print $1}')" = "$before_manifest_sha" ] && ok "missing-manifest partial failure kept manifest content" || bad "missing-manifest partial failure changed manifest content"
assert_absent /usr/sbin/vpnmand "missing-manifest partial failure removed include allowlist payload"
expect "missing-manifest reload retry completes" 0 env VPNM_TEST_ROOT="$R" VPNM_TEST_HELPER="$HELPER" "$SHELL_BIN" tools/test-remove.sh --all --confirm-delete-data
assert_roots_absent "missing-manifest reload retry"
[ ! -e "$R/tmp/vpm-fw4-admission" ] && ok "missing-manifest retry cleared admission marker" || bad "missing-manifest retry left admission marker"

# 19b. Task 230-R1: mount-point guard, real bind-mount check and cron failure
# retaining the manifest until the final cleanup step succeeds.
clean_missing_manifest_state
install_ok "mount protection setup"
mkdir -p "$R/etc/vpnmanager/sub/mnt" "$R/etc/vpnmanager/bind"
printf 'user-data\n' > "$R/etc/vpnmanager/user.json"
printf 'nested-data\n' > "$R/etc/vpnmanager/sub/nested.json"
nom_manifest_seed_cron
_mount_cron=$(sha256sum "$R/etc/crontabs/root" | awk '{print $1}')
mount_fixture() {
	_mi=$1; shift
	printf '36 35 98:0 / / rw,relatime - ext4 /dev/root rw\n' > "$_mi"
	for _mp in "$@"; do
		printf '37 35 0:50 / %s rw,relatime - tmpfs tmpfs rw\n' "$_mp" >> "$_mi"
	done
}
mount_bind_fixture() {
	_mi=$1; _mp=$2
	printf '36 35 98:0 / / rw,relatime - ext4 /dev/root rw\n37 35 98:0 /etc %s rw,relatime - ext4 /dev/root rw\n' "$_mp" > "$_mi"
}
mount_check_unchanged() {
	_name=$1
	assert_content "$R/etc/vpnmanager/user.json" user-data "$_name: data root preserved"
	assert_content "$R/etc/vpnmanager/sub/nested.json" nested-data "$_name: nested data preserved"
	assert_present /usr/sbin/vpnmand "$_name: payload preserved"
	assert_present /etc/vpnmanager-test/manifest.json "$_name: manifest preserved"
	[ "$(sha256sum "$R/etc/crontabs/root" | awk '{print $1}')" = "$_mount_cron" ] && ok "$_name: crontab unchanged" || bad "$_name: crontab changed"
}
run_remove_mountinfo() {
	_mi=$1; shift
	VPNM_TEST_MOUNTINFO="$_mi" run_remove "$@"
}
mount_fixture "$T/mount-root.mi" "$R/etc/vpnmanager"
expect "managed root itself as mount point refuses --all" 4 run_remove_mountinfo "$T/mount-root.mi" --all --confirm-delete-data
mount_check_unchanged "root mount"
mount_fixture "$T/mount-nested.mi" "$R/etc/vpnmanager/sub/mnt"
expect "nested mount point refuses --all" 4 run_remove_mountinfo "$T/mount-nested.mi" --all --confirm-delete-data
mount_check_unchanged "nested mount"
mount_bind_fixture "$T/mount-bind.mi" "$R/etc/vpnmanager/bind"
expect "bind-mount entry in mountinfo refuses --all" 4 run_remove_mountinfo "$T/mount-bind.mi" --all --confirm-delete-data
mount_check_unchanged "bind mount"
expect "unavailable mount table refuses --all" 4 run_remove_mountinfo "$T/no-such-mountinfo" --all --confirm-delete-data
mount_check_unchanged "missing mount table"
printf 'malformed mountinfo\n' > "$T/mount-bad.mi"
expect "malformed mount table refuses --all" 4 run_remove_mountinfo "$T/mount-bad.mi" --all --confirm-delete-data
mount_check_unchanged "malformed mount table"
mount_fixture "$T/mount-manifest.mi" "$R/etc/vpnmanager-test"
expect "mount point in manifest directory refuses ordinary removal" 4 run_remove_mountinfo "$T/mount-manifest.mi"
mount_check_unchanged "manifest directory mount"
# Missing-manifest --all performs the same mount guard before mutation.
rm -f "$R/etc/vpnmanager-test/manifest.json"
mount_fixture "$T/mount-missing.mi" "$R/etc/vpnmanager"
expect "missing-manifest --all refuses managed root mount point" 4 run_remove_mountinfo "$T/mount-missing.mi" --all --confirm-delete-data
assert_content "$R/etc/vpnmanager/user.json" user-data "missing-manifest mount refusal kept data"
[ "$(sha256sum "$R/etc/crontabs/root" | awk '{print $1}')" = "$_mount_cron" ] && ok "missing-manifest mount refusal kept crontab" || bad "missing-manifest mount refusal changed crontab"
expect "cleanup after mount refusal" 0 run_remove --all --confirm-delete-data
assert_roots_absent "mount refusal cleanup"

# Real bind mount in an unprivileged mount namespace, where supported. The
# production remove_tree helper must refuse before deleting normal root files or
# the bind-mounted source content.
BIND_ROOT="$T/bind-cleanup-root"
BIND_SRC="$T/bind-source"
mkdir -p "$BIND_ROOT/bind" "$BIND_SRC"
printf 'root-file\n' > "$BIND_ROOT/ordinary"
printf 'bind-source\n' > "$BIND_SRC/sentinel"
cat > "$T/bind-check.sh" <<'SCRIPT'
#!/bin/sh
src=$1; dst=$2; root=$3; work=$4; testroot=$5
mount --bind "$src" "$dst" || exit 77
cd "$work" || exit 76
VPNM_TEST_ROOT="$testroot" . tools/lib/common.sh
remove_tree "$root"
printf 'remove_tree_rc=%s\n' "$?"
exit 0
SCRIPT
if command -v unshare >/dev/null 2>&1 && unshare -Ur -m true >/dev/null 2>&1; then
	set +e
	_bind_out=$(VPNM_TEST_MOUNTINFO="" unshare -Ur -m sh "$T/bind-check.sh" "$BIND_SRC" "$BIND_ROOT/bind" "$BIND_ROOT" "$ROOT_DIR" "$R" 2>&1)
	_bind_rc=$?
	set -e
	if [ "$_bind_rc" -eq 77 ]; then
		blocked "real bind-mount test: mount --bind unavailable in user namespace"
	else
		case "$_bind_out" in
			*"remove_tree_rc=8"*) ok "real bind mount refused by remove_tree" ;;
			*) bad "real bind mount was not refused (rc=$_bind_rc, $_bind_out)" ;;
		esac
		assert_content "$BIND_ROOT/ordinary" root-file "real bind mount preserved ordinary root file"
		assert_content "$BIND_SRC/sentinel" bind-source "real bind mount preserved source content"
	fi
else
	blocked "real bind-mount test: unprivileged user+mount namespace unavailable"
fi

# Cron cleanup failure keeps the unusable manifest and recovery state; a retry
# without the injected failure completes cleanup and removes the manifest last.
clean_missing_manifest_state
install_ok "cron failure manifest-order setup"
printf 'broken manifest\n' > "$R/etc/vpnmanager-test/manifest.json"
mkdir -p "$R/etc/vpnmanager"
printf 'user-data\n' > "$R/etc/vpnmanager/user.json"
nom_manifest_seed_cron
_before_manifest=$(sha256sum "$R/etc/vpnmanager-test/manifest.json" | awk '{print $1}')
_before_cron=$(sha256sum "$R/etc/crontabs/root" | awk '{print $1}')
set +e
_cron_fail_out=$(VPNM_TEST_ROOT="$R" VPNM_TEST_HELPER="$HELPER" VPNM_TEST_CRON_REMOVE_FAIL=1 "$SHELL_BIN" tools/test-remove.sh --all --confirm-delete-data 2>&1)
_cron_fail_rc=$?
set -e
[ "$_cron_fail_rc" -eq 8 ] && ok "cron cleanup failure returns 8" || bad "cron cleanup failure (ожидался 8, получен $_cron_fail_rc)"
[ -f "$R/etc/vpnmanager-test/manifest.json" ] && ok "cron cleanup failure kept unusable manifest" || bad "cron cleanup failure lost manifest"
[ "$(sha256sum "$R/etc/vpnmanager-test/manifest.json" | awk '{print $1}')" = "$_before_manifest" ] && ok "cron cleanup failure kept manifest content" || bad "cron cleanup failure changed manifest"
[ "$(sha256sum "$R/etc/crontabs/root" | awk '{print $1}')" = "$_before_cron" ] && ok "cron cleanup failure left crontab untouched" || bad "cron cleanup failure changed crontab"
grep -Fq "$OWNED_CRON_LINE" "$R/etc/crontabs/root" && ok "cron cleanup failure kept owned cron line for retry" || bad "cron cleanup failure removed owned cron line"
expect "cron cleanup retry completes and removes manifest last" 0 env VPNM_TEST_ROOT="$R" VPNM_TEST_HELPER="$HELPER" "$SHELL_BIN" tools/test-remove.sh --all --confirm-delete-data
assert_roots_absent "cron cleanup retry"
grep -Fq '0 1 * * * /bin/true # keep' "$R/etc/crontabs/root" && ok "cron cleanup retry preserved unrelated cron" || bad "cron cleanup retry lost unrelated cron"

# 20. Already-installed/same-build path runs the same fail-closed diagnostics.
install_ok "idempotent diagnostics baseline"
grep -v '# vpnmanager-logrotate' "$R/etc/crontabs/root" > "$R/etc/crontabs/root.tmp" && mv "$R/etc/crontabs/root.tmp" "$R/etc/crontabs/root"
_idem_cron=$(sha256sum "$R/etc/crontabs/root" | awk '{print $1}')
_idem_manifest=$(sha256sum "$R/etc/vpnmanager-test/manifest.json" | awk '{print $1}')
_idem_payload=$(sha256sum "$R/usr/sbin/vpnmand" | awk '{print $1}')
idem_refuse() {
	_name=$1; shift
	run_fail_no_success "$_name" stub_run_install "$@"
	[ "$(sha256sum "$R/etc/crontabs/root" | awk '{print $1}')" = "$_idem_cron" ] && ok "$_name: crontab unchanged" || bad "$_name: crontab changed"
	[ "$(sha256sum "$R/etc/vpnmanager-test/manifest.json" | awk '{print $1}')" = "$_idem_manifest" ] && ok "$_name: manifest unchanged" || bad "$_name: manifest changed"
	[ "$(sha256sum "$R/usr/sbin/vpnmand" | awk '{print $1}')" = "$_idem_payload" ] && ok "$_name: payload unchanged" || bad "$_name: payload changed"
	[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = installed ] && ok "$_name: manifest status installed" || bad "$_name: manifest status changed"
}
idem_refuse "idempotent install nft present" "$PBIN" present absent absent absent
idem_refuse "idempotent install nft failure (UNKNOWN)" "$PBIN" fail absent absent absent
idem_refuse "idempotent install nft malformed JSON (UNKNOWN)" "$PBIN" malformed absent absent absent
idem_refuse "idempotent install nft malformed nested entry (UNKNOWN)" "$PBIN" badentry absent absent absent
idem_refuse "idempotent install nft wrong shape (UNKNOWN)" "$PBIN" wrongshape absent absent absent
idem_refuse "idempotent install missing nft (UNKNOWN)" "$NO_NFT_BIN" absent absent absent absent
idem_refuse "idempotent install fw4 present" "$PBIN" absent present absent absent
idem_refuse "idempotent install fw4 failure (UNKNOWN)" "$PBIN" absent fail absent absent
idem_refuse "idempotent install fw4 malformed JSON (UNKNOWN)" "$PBIN" absent malformed absent absent
idem_refuse "idempotent install fw4 malformed rule (UNKNOWN)" "$PBIN" absent badrule absent absent
idem_refuse "idempotent install fw4 wrong shape (UNKNOWN)" "$PBIN" absent wrongshape absent absent
idem_refuse "idempotent install ip rule present" "$PBIN" absent absent present absent
idem_refuse "idempotent install ip rule malformed JSON (UNKNOWN)" "$PBIN" absent absent malformed absent
idem_refuse "idempotent install missing ip (UNKNOWN)" "$NO_IP_BIN" absent absent absent absent
idem_refuse "idempotent install route present" "$PBIN" absent absent absent present
idem_refuse "idempotent install route malformed JSON (UNKNOWN)" "$PBIN" absent absent absent malformed
idem_refuse "idempotent install missing jsonfilter (UNKNOWN)" "$NO_JSON_BIN" absent absent absent absent
expect "idempotent install after diagnostics restored" 0 stub_run_install "$PBIN" absent absent absent absent
[ "$(grep -Fc '# vpnmanager-logrotate' "$R/etc/crontabs/root")" = 1 ] && ok "idempotent retry repairs rotation entry" || bad "idempotent retry did not repair rotation entry"
grep -Fq '0 1 * * * /bin/true # keep' "$R/etc/crontabs/root" && ok "idempotent retry preserves unrelated cron" || bad "idempotent retry lost unrelated cron"
expect "idempotent diagnostics cleanup" 0 stub_run_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
assert_roots_absent "idempotent diagnostics cleanup"

# 24. Task 229 M-04: no-manifest removal runs read-only process/PID/lock
# inspection before any crontab change or clean-state report.
PROC_T="$T/proc-test"
PROC_P="$PROC_T/proc"
PID_P="$PROC_T/state/xray.pid"
LOCK_P="$PROC_T/state/xray.lock"
STOP_LOG="$T/init-stop.log"
SENT="$T/process-sentinel"
printf 'keep\n' > "$SENT"
clean_missing_manifest_state
mkdir -p "$R/etc/init.d"
cat > "$R/etc/init.d/vpnmanager" <<EOF
#!/bin/sh
printf '%s\\n' "\$*" >> "$STOP_LOG"
EOF
chmod 0755 "$R/etc/init.d/vpnmanager"
nom_process_reset() {
	rm -rf "$PID_P" "$LOCK_P" "$STOP_LOG" "$PROC_P" "$PROC_T/state"
	mkdir -p "$PROC_P" "$PROC_T/state"
}
setup_none() { :; }
setup_lock_file() { : > "$LOCK_P"; }
setup_lock_symlink() { ln -s /dev/null "$LOCK_P"; }
setup_lock_dir() { mkdir -p "$LOCK_P"; }
setup_pid_symlink() { ln -s /dev/null "$PID_P"; }
setup_pid_dir() { mkdir -p "$PID_P"; }
setup_pid_empty() { : > "$PID_P"; }
setup_pid_zero() { printf '0\n' > "$PID_P"; }
setup_pid_leading_zero() { printf '0123\n' > "$PID_P"; }
setup_pid_nonnumeric() { printf 'abc\n' > "$PID_P"; }
setup_pid_overflow() { printf '99999999\n' > "$PID_P"; }
setup_pid_live() { printf '1234\n' > "$PID_P"; mkdir -p "$PROC_P/1234"; }
setup_pid_dead() { printf '9999\n' > "$PID_P"; }
nom_process_refuse() {
	_name=$1; _setup=$2; shift 2
	nom_manifest_seed_cron
	nom_process_reset
	"$_setup"
	_cron=$(sha256sum "$R/etc/crontabs/root" | awk '{print $1}')
	set +e
	_out=$(
		for _e in "$@"; do
			case "$_e" in VPNM_TEST_*=*) export "$_e" ;; *) exit 2 ;; esac
		done
		VPNM_TEST_PIDFILE_PATH="$PID_P" VPNM_TEST_LOCK_PATH="$LOCK_P" VPNM_TEST_PROC_DIR="$PROC_P" \
			stub_run_remove "$PBIN" absent absent absent absent --all --confirm-delete-data 2>&1
	)
	_rc=$?
	set -e
	[ "$_rc" -eq 5 ] && ok "$_name" || bad "$_name (ожидался 5, получен $_rc)"
	case "$_out" in
		*"полная очистка Test Build и данных завершена"*|*"Test Build удалена"*|*"чистое состояние"*)
			bad "$_name: false success report" ;;
		*) ok "$_name: no false success report" ;;
	esac
	[ "$(sha256sum "$R/etc/crontabs/root" | awk '{print $1}')" = "$_cron" ] && ok "$_name: crontab unchanged" || bad "$_name: crontab changed"
	grep -Fq '0 1 * * * /bin/true # keep' "$R/etc/crontabs/root" && ok "$_name: unrelated cron preserved" || bad "$_name: unrelated cron lost"
	grep -Fq "$OWNED_CRON_LINE" "$R/etc/crontabs/root" && ok "$_name: owned cron not removed" || bad "$_name: owned cron removed before process checks"
	assert_roots_absent "$_name: roots absent"
	assert_content "$SENT" keep "$_name: sentinel unchanged"
	[ ! -e "$STOP_LOG" ] && ok "$_name: no service stop invoked" || bad "$_name: service stop invoked"
}
nom_manifest_seed_cron
nom_process_refuse "no-manifest pidof present (vpnmand/Xray)" setup_none VPNM_TEST_PIDOF_STATE=present
nom_process_refuse "no-manifest pidof missing (UNKNOWN)" setup_none VPNM_TEST_PIDOF_STATE=missing
nom_process_refuse "no-manifest pidof error (UNKNOWN)" setup_none VPNM_TEST_PIDOF_STATE=error
nom_process_refuse "no-manifest active hook" setup_none VPNM_TEST_ACTIVE=1
nom_process_refuse "no-manifest orphan hook" setup_none VPNM_TEST_ORPHAN=1
nom_process_refuse "no-manifest /proc unavailable (UNKNOWN)" setup_none VPNM_TEST_PROC_STATE=missing
nom_process_refuse "no-manifest /proc ambiguous (UNKNOWN)" setup_none VPNM_TEST_PROC_STATE=ambiguous
nom_process_refuse "no-manifest flock missing even without lock file" setup_none VPNM_TEST_LOCK_TOOL_MISSING=1
nom_process_refuse "no-manifest lock state unknown" setup_none VPNM_TEST_LOCK_UNKNOWN=1
nom_process_refuse "no-manifest lock held" setup_lock_file VPNM_TEST_LOCK_HELD=1
nom_process_refuse "no-manifest lock symlink (UNKNOWN)" setup_lock_symlink
nom_process_refuse "no-manifest lock directory (UNKNOWN)" setup_lock_dir
nom_process_refuse "no-manifest PID symlink (UNKNOWN)" setup_pid_symlink
nom_process_refuse "no-manifest PID directory (UNKNOWN)" setup_pid_dir
nom_process_refuse "no-manifest PID empty (UNKNOWN)" setup_pid_empty
nom_process_refuse "no-manifest PID zero (UNKNOWN)" setup_pid_zero
nom_process_refuse "no-manifest PID leading zero (UNKNOWN)" setup_pid_leading_zero
nom_process_refuse "no-manifest PID nonnumeric (UNKNOWN)" setup_pid_nonnumeric
nom_process_refuse "no-manifest PID overflow (UNKNOWN)" setup_pid_overflow
nom_process_refuse "no-manifest PID live in /proc" setup_pid_live
nom_process_refuse "no-manifest PID with unavailable /proc" setup_pid_live VPNM_TEST_PROC_STATE=missing
# Refusal must preserve the observed PID and lock files; nothing is adopted.
nom_manifest_seed_cron
nom_process_reset
setup_pid_live
setup_lock_file
export STOP_LOG
set +e
_out=$(VPNM_TEST_PIDFILE_PATH="$PID_P" VPNM_TEST_LOCK_PATH="$LOCK_P" VPNM_TEST_PROC_DIR="$PROC_P" \
	stub_run_remove "$PBIN" absent absent absent absent --all --confirm-delete-data 2>&1)
_rc=$?
set -e
[ "$_rc" -eq 5 ] && ok "no-manifest live PID+lock refusal" || bad "no-manifest live PID+lock refusal (ожидался 5, получен $_rc)"
[ "$(cat "$PID_P")" = 1234 ] && ok "no-manifest live PID file preserved" || bad "no-manifest live PID file changed"
[ -f "$LOCK_P" ] && ok "no-manifest lock file preserved" || bad "no-manifest lock file removed"
assert_content "$SENT" keep "no-manifest live PID sentinel unchanged"
# Dry-run runs the same checks and still changes nothing on refusal.
nom_manifest_seed_cron
_cron=$(sha256sum "$R/etc/crontabs/root" | awk '{print $1}')
set +e
_out=$(VPNM_TEST_PIDFILE_PATH="$PID_P" VPNM_TEST_LOCK_PATH="$LOCK_P" VPNM_TEST_PROC_DIR="$PROC_P" \
	stub_run_remove "$PBIN" absent absent absent absent --all --dry-run 2>&1)
_rc=$?
set -e
[ "$_rc" -eq 5 ] && ok "no-manifest dry-run refuses live PID" || bad "no-manifest dry-run live PID (ожидался 5, получен $_rc)"
[ "$(sha256sum "$R/etc/crontabs/root" | awk '{print $1}')" = "$_cron" ] && ok "no-manifest dry-run refusal: crontab unchanged" || bad "no-manifest dry-run refusal: crontab changed"
# A stale PID naming a dead process does not block removal and is not deleted.
nom_manifest_seed_cron
nom_process_reset
setup_pid_dead
set +e
_out=$(VPNM_TEST_PIDFILE_PATH="$PID_P" VPNM_TEST_LOCK_PATH="$LOCK_P" VPNM_TEST_PROC_DIR="$PROC_P" \
	stub_run_remove "$PBIN" absent absent absent absent --all --confirm-delete-data 2>&1)
_rc=$?
set -e
[ "$_rc" -eq 0 ] && ok "no-manifest stale PID allows clean removal" || bad "no-manifest stale PID (ожидался 0, получен $_rc)"
[ "$(grep -Fc '# vpnmanager-logrotate' "$R/etc/crontabs/root")" = 0 ] && ok "no-manifest stale PID: only owned cron removed" || bad "no-manifest stale PID: owned cron remains"
grep -Fq '0 1 * * * /bin/true # keep' "$R/etc/crontabs/root" && ok "no-manifest stale PID: unrelated cron preserved" || bad "no-manifest stale PID: unrelated cron lost"
assert_roots_absent "no-manifest stale PID"
[ -f "$PID_P" ] && [ "$(cat "$PID_P")" = 9999 ] && ok "no-manifest stale PID file preserved, not adopted" || bad "no-manifest stale PID file changed"

printf 'RESULT pass=%d fail=%d blocked=%d\n' "$PASS" "$FAIL" "$BLOCKED"
[ "$FAIL" -eq 0 ]
