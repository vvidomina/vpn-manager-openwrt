#!/bin/sh
# Автотест Test Build на изолированном root. Не трогает реальные /etc и /var.
set -eu

ROOT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT_DIR"
T=$(mktemp -d "${TMPDIR:-/tmp}/vpm-lifecycle.XXXXXX")
R="$T/root"
SRC="$T/src"
HELPER="$T/vpmtestctl"
PASS=0
FAIL=0
trap 'rm -rf "$T"' EXIT HUP INT TERM

ok() { PASS=$((PASS + 1)); printf 'PASS %s\n' "$1"; }
bad() { FAIL=$((FAIL + 1)); printf 'FAIL %s\n' "$1"; }
expect() { name="$1"; want="$2"; shift 2; set +e; "$@" >/dev/null 2>&1; got=$?; set -e; [ "$got" -eq "$want" ] && ok "$name" || bad "$name (ожидался $want, получен $got)"; }

go build -o "$HELPER" ./cmd/vpmtestctl
mkdir -p "$R" "$SRC/root/usr/sbin" "$SRC/root/usr/libexec/vpnmanager" "$SRC/root/etc/init.d" "$SRC/root/usr/share/vpnmanager/defaults" "$SRC/root/lib/upgrade/keep.d"
printf '#!/bin/sh\nexit 0\n' > "$SRC/root/usr/sbin/vpnmand"
cp files/init.d/vpnmanager "$SRC/root/etc/init.d/vpnmanager"
cp files/usr/share/vpnmanager/defaults/settings.json "$SRC/root/usr/share/vpnmanager/defaults/settings.json"
cp files/lib/upgrade/keep.d/vpnmanager "$SRC/root/lib/upgrade/keep.d/vpnmanager"
cp "$HELPER" "$SRC/root/usr/libexec/vpnmanager/vpmtestctl"
chmod 0755 "$SRC/root/usr/sbin/vpnmand" "$SRC/root/etc/init.d/vpnmanager" "$SRC/root/usr/libexec/vpnmanager/vpmtestctl"
: > "$SRC/install-manifest.txt"
for p in usr/sbin/vpnmand etc/init.d/vpnmanager usr/share/vpnmanager/defaults/settings.json lib/upgrade/keep.d/vpnmanager usr/libexec/vpnmanager/vpmtestctl; do
	case "$p" in usr/sbin/vpnmand|etc/init.d/vpnmanager|usr/libexec/vpnmanager/vpmtestctl) m=0755;; *) m=0644;; esac
	printf '/%s|%s|0|0|%s|%s\n' "$p" "$m" "$(sha256sum "$SRC/root/$p" | awk '{print $1}')" "$p" >> "$SRC/install-manifest.txt"
done
LC_ALL=C sort -t'|' -k1,1 "$SRC/install-manifest.txt" -o "$SRC/install-manifest.txt"
printf 'BUILD_ID=20261130T210000Z-test001\nVERSION=0.2.0-test\nSOURCE_COMMIT=0000000000000000000000000000000000000000\nBUILT_AT=2026-11-30T21:00:00Z\n' > "$SRC/BUILD"

run_install() { VPNM_TEST_ROOT="$R" VPNM_TEST_SRC="$SRC" VPNM_TEST_HELPER="$HELPER" sh tools/test-install.sh "$@"; }
run_remove() { VPNM_TEST_ROOT="$R" VPNM_TEST_HELPER="$HELPER" sh tools/test-remove.sh "$@"; }

expect "dry-run install" 0 run_install --dry-run
[ ! -e "$R/etc/vpnmanager-test" ] && ok "dry-run не создал manifest" || bad "dry-run создал manifest"
expect "clean install" 0 run_install
[ -f "$R/usr/sbin/vpnmand" ] && ok "payload установлен" || bad "payload не установлен"
[ ! -e "$R/etc/rc.d" ] && ok "autostart не создан" || bad "autostart создан"
expect "repeat install" 0 run_install
printf 'data\n' > "$R/usr/sbin/vpnmand"
expect "changed payload ordinary" 8 run_remove
[ -f "$R/usr/sbin/vpnmand" ] && ok "changed payload сохранён" || bad "changed payload удалён"
[ -f "$R/etc/vpnmanager-test/manifest.json" ] && ok "manifest сохранён при partial-remove" || bad "manifest удалён при partial-remove"
expect "all without confirmation noninteractive" 7 run_remove --all
[ -f "$R/usr/sbin/vpnmand" ] && ok "отказ --all ничего не удалил" || bad "отказ --all удалил payload"
expect "all dry-run" 0 run_remove --all --dry-run
expect "all confirmed" 0 run_remove --all --confirm-delete-data
[ ! -e "$R/etc/vpnmanager" ] && ok "/etc/vpnmanager очищен" || bad "/etc/vpnmanager остался"
[ ! -e "$R/etc/vpnmanager-test/manifest.json" ] && ok "manifest очищен" || bad "manifest остался"
expect "repeat all is no-op" 0 run_remove --all --confirm-delete-data

mkdir -p "$R/etc/vpnmanager/backup" "$R/var/log/vpnmanager" "$R/tmp/vpnmanager" "$R/var/run/vpn-manager"
expect "install again" 0 run_install
printf 'nested\n' > "$R/etc/vpnmanager/backup/new-unknown.bin"
printf 'nested\n' > "$R/etc/vpnmanager/new-unknown.json"
printf 'nested\n' > "$R/var/log/vpnmanager/new.log"
printf 'nested\n' > "$R/tmp/vpnmanager/new.runtime"
printf 'nested\n' > "$R/var/run/vpn-manager/new.lock"
expect "all removes future nested files" 0 run_remove --all --confirm-delete-data
for p in /etc/vpnmanager/backup/new-unknown.bin /etc/vpnmanager/new-unknown.json /var/log/vpnmanager/new.log /tmp/vpnmanager/new.runtime /var/run/vpn-manager/new.lock; do
	[ ! -e "$R$p" ] && ok "удалён $p" || bad "остался $p"
done

# symlink-корень: отказ до изменений (если платформа умеет symlink).
mkdir -p "$R/etc" "$T/outside"
ln -s "$T/outside" "$R/etc/vpnmanager" 2>/dev/null || true
if [ -L "$R/etc/vpnmanager" ]; then
	expect "symlink root refused" 4 run_remove --all --confirm-delete-data
	[ -d "$T/outside" ] && ok "symlink target сохранён" || bad "symlink target затронут"
fi

printf 'RESULT pass=%d fail=%d\n' "$PASS" "$FAIL"
[ "$FAIL" -eq 0 ]
