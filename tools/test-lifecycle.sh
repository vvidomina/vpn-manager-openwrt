#!/bin/sh
# Lifecycle test for tools/test-install.sh and tools/test-remove.sh on an
# isolated root. It does not touch real /etc or /var.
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
expect() { name="$1"; want="$2"; shift 2; set +e; "$@" >/dev/null 2>&1; got=$?; set -e; [ "$got" -eq "$want" ] && ok "$name" || bad "$name (expected $want, got $got)"; }
assert_absent() { if [ ! -e "$R$1" ] && [ ! -L "$R$1" ]; then ok "$2"; else bad "$2 (leftover $1)"; fi; }
assert_present() { if [ -e "$R$1" ] || [ -L "$R$1" ]; then ok "$2"; else bad "$2 (missing $1)"; fi; }
assert_content() { if [ -f "$1" ] && [ "$(cat "$1")" = "$2" ]; then ok "$3"; else bad "$3 (content of $1)"; fi; }
assert_roots_absent() { for root in $ROOTS; do assert_absent "$root" "$1: $root"; done; }
snapshot() { find "$R" \( -type f -o -type l \) -exec sh -c 'for p; do if [ -L "$p" ]; then printf "L %s -> %s\n" "$p" "$(readlink "$p")"; else sha256sum "$p"; fi; done' sh {} \; | LC_ALL=C sort > "$1"; }

ROOTS="/etc/vpnmanager /etc/vpnmanager-test /tmp/vpnmanager-test /var/log/vpnmanager /tmp/vpnmanager /var/run/vpn-manager"
DATA_ROOTS="/etc/vpnmanager /var/log/vpnmanager /tmp/vpnmanager-test /tmp/vpnmanager /var/run/vpn-manager"
OWNED_CRON_LINE='0 4 * * * /usr/sbin/logrotate /etc/logrotate.d/vpnmanager >/dev/null 2>&1 # vpnmanager-logrotate'
INC="$R/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft"

# Build the Test Build helper and a source layout.
go build -o "$HELPER" ./cmd/vpmtestctl
mkdir -p "$R" "$SRC/root/usr/sbin" "$SRC/root/usr/libexec/vpnmanager" "$SRC/root/etc/init.d" \
	"$SRC/root/etc/logrotate.d" "$SRC/root/usr/share/nftables.d/chain-pre/input" \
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

# Cron service stub: reload/restart are logged; running state is controllable.
CRON_LOG="$T/cron.log"
: > "$CRON_LOG"
export CRON_STUB_LOG="$CRON_LOG"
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

# Process/lock stubs make liveness checks independent of host processes.
mkdir -p "$T/pbin"
cat > "$T/pbin/pidof" <<'EOF'
#!/bin/sh
name="${1:-}"
case "${STUB_PIDOF:-none}" in
	none) exit 1 ;;
	present|all) echo 1234; exit 0 ;;
	error) exit 2 ;;
	vpnmand) [ "$name" = vpnmand ] && { echo 1234; exit 0; }; exit 1 ;;
	xray) [ "$name" = xray ] && { echo 1234; exit 0; }; exit 1 ;;
	*) exit 2 ;;
esac
EOF
cat > "$T/pbin/flock" <<'EOF'
#!/bin/sh
case "${STUB_FLOCK:-free}" in
	free) exit 0 ;;
	held) exit 1 ;;
	*) exit 2 ;;
esac
EOF
chmod 0755 "$T/pbin/pidof" "$T/pbin/flock"

P_BIN=""; P_NT=absent; P_FW=absent; P_IR=absent; P_RT=absent
run_install() {
	_path="$T/pbin:$PATH"
	[ -z "${EXTRA_PATH:-}" ] || _path="$EXTRA_PATH:$_path"
	VPNM_TEST_ROOT="$R" VPNM_TEST_SRC="$SRC" VPNM_TEST_HELPER="$HELPER" \
	VPNM_TEST_POLICY_BIN="$P_BIN" VPNM_TEST_APK_OWNED="${VPNM_TEST_APK_OWNED:-}" \
	VPNM_TEST_ROOT_UID="${VPNM_TEST_ROOT_UID:-}" \
	CRON_STUB_RUNNING="${CRON_STUB_RUNNING:-1}" CRON_STUB_RELOAD_FAIL="${CRON_STUB_RELOAD_FAIL:-0}" \
	STUB_PIDOF="${STUB_PIDOF:-none}" STUB_FLOCK="${STUB_FLOCK:-free}" \
	STUB_NFT_TABLES="$P_NT" STUB_FW4_ADMISSION="$P_FW" STUB_IP_RULE="$P_IR" STUB_IP_ROUTE="$P_RT" \
	PATH="$_path" "$SHELL_BIN" tools/test-install.sh "$@"
}
run_remove() {
	_path="$T/pbin:$PATH"
	[ -z "${EXTRA_PATH:-}" ] || _path="$EXTRA_PATH:$_path"
	VPNM_TEST_ROOT="$R" VPNM_TEST_HELPER="$HELPER" \
	VPNM_TEST_POLICY_BIN="$P_BIN" VPNM_TEST_APK_OWNED="${VPNM_TEST_APK_OWNED:-}" \
	VPNM_TEST_APK_UNKNOWN="${VPNM_TEST_APK_UNKNOWN:-}" VPNM_TEST_ROOT_UID="${VPNM_TEST_ROOT_UID:-}" \
	CRON_STUB_RUNNING="${CRON_STUB_RUNNING:-1}" CRON_STUB_RELOAD_FAIL="${CRON_STUB_RELOAD_FAIL:-0}" \
	STUB_PIDOF="${STUB_PIDOF:-none}" STUB_FLOCK="${STUB_FLOCK:-free}" \
	STUB_NFT_TABLES="$P_NT" STUB_FW4_ADMISSION="$P_FW" STUB_IP_RULE="$P_IR" STUB_IP_ROUTE="$P_RT" \
	PATH="$_path" "$SHELL_BIN" tools/test-remove.sh "$@"
}
install_ok() { expect "install: $1" 0 run_install; }
stub_run_remove() {
	P_BIN=$1; P_NT=$2; P_FW=$3; P_IR=$4; P_RT=$5; shift 5
	run_remove "$@"; _rc=$?
	P_BIN=""; P_NT=absent; P_FW=absent; P_IR=absent; P_RT=absent
	return $_rc
}
stub_run_install() {
	P_BIN=$1; P_NT=$2; P_FW=$3; P_IR=$4; P_RT=$5; shift 5
	run_install "$@"; _rc=$?
	P_BIN=""; P_NT=absent; P_FW=absent; P_IR=absent; P_RT=absent
	return $_rc
}
run_remove_uid() { uid_value=$1; shift; VPNM_TEST_ROOT_UID="$uid_value" run_remove "$@"; }
run_remove_mock() { owned=$1; unknown=$2; shift 2; VPNM_TEST_APK_OWNED="$owned" VPNM_TEST_APK_UNKNOWN="$unknown" run_remove "$@"; }
run_fail_no_success() {
	name=$1; shift
	set +e; out=$("$@" 2>&1); rc=$?; set -e
	[ "$rc" -eq 8 ] && ok "$name" || bad "$name (expected 8, got $rc)"
	case "$out" in
		*"полная очистка Test Build и данных завершена"*|*"Test Build удалена"*|*"уже установлена"*|*"чистое состояние"*)
			bad "$name: false success report" ;;
		*) ok "$name: no false success report" ;;
	esac
}
expect_no_success() {
	name=$1; want=$2; shift 2
	set +e; out=$("$@" 2>&1); rc=$?; set -e
	[ "$rc" -eq "$want" ] && ok "$name" || bad "$name (expected $want, got $rc)"
	case "$out" in
		*"полная очистка Test Build и данных завершена"*|*"Test Build удалена"*|*"уже установлена"*|*"чистое состояние"*)
			bad "$name: false success report" ;;
		*) ok "$name: no false success report" ;;
	esac
}
seed_cron_with_owned() {
	mkdir -p "$R/etc/crontabs"
	printf '# unrelated\n0 1 * * * /bin/true # keep\n%s\n' "$OWNED_CRON_LINE" > "$R/etc/crontabs/root"
}
seed_user_data() {
	mkdir -p "$R/etc/vpnmanager/xray" "$R/etc/vpnmanager/backup" "$R/etc/vpnmanager/last-good" 		"$R/tmp/vpnmanager/tx" "$R/var/run/vpn-manager" "$R/var/log/vpnmanager/xray"
	echo settings > "$R/etc/vpnmanager/settings.json"
	echo seed > "$R/etc/vpnmanager/settings.candidate.json"
	echo seed > "$R/etc/vpnmanager/settings.confirmed.json"
	echo seed > "$R/etc/vpnmanager/settings.candidate.lock"
	echo seed > "$R/etc/vpnmanager/config.json"
	echo seed > "$R/etc/vpnmanager/devices.json"
	echo seed > "$R/etc/vpnmanager/devices.json.pre-migration"
	echo subscription > "$R/etc/vpnmanager/subscriptions.json"
	echo server > "$R/etc/vpnmanager/servers.json"
	echo seed > "$R/etc/vpnmanager/profiles.json"
	echo seed > "$R/etc/vpnmanager/assignments.json"
	echo seed > "$R/etc/vpnmanager/audit.jsonl"
	echo seed > "$R/etc/vpnmanager/audit.jsonl.1"
	echo seed > "$R/etc/vpnmanager/xray/config.json"
	echo seed > "$R/etc/vpnmanager/backup/config.json.pre-migration"
	echo seed > "$R/tmp/vpnmanager/runtime.json"
	echo seed > "$R/tmp/vpnmanager/tx/journal.json"
	echo seed > "$R/tmp/vpnmanager/tx/previous-settings.json"
	echo seed > "$R/tmp/vpnmanager/tx/previous-xray.json"
	echo seed > "$R/tmp/vpnmanager/tx/previous-marker.json"
	echo seed > "$R/var/run/vpn-manager/xray.lock"
	echo seed > "$R/var/run/vpn-manager/xray.pid"
	echo seed > "$R/var/run/vpn-manager/subscriptions.lock"
	echo log > "$R/var/log/vpnmanager/vpnmanager.log"
	echo seed > "$R/var/log/vpnmanager/vpnmanager.log.1.gz"
	echo seed > "$R/var/log/vpnmanager/xray/access.log"
	echo seed > "$R/var/log/vpnmanager/xray/access.log.1.gz"
	echo seed > "$R/var/log/vpnmanager/xray/error.log"
	echo seed > "$R/var/log/vpnmanager/xray/error.log.1.gz"
	echo seed > "$R/etc/vpnmanager/last-good/lg-0123456789abcdef0123456789abcdef.json"
	echo seed > "$R/etc/vpnmanager/last-good/lg-1234567890123456-1767139200.json"
}
seed_staging_known() {
	mkdir -p "$R/tmp/vpnmanager-test/usr/bin" "$R/tmp/vpnmanager-test/usr/sbin" 		"$R/tmp/vpnmanager-test/etc/init.d" "$R/tmp/vpnmanager-test/www/luci-static/resources/view/vpnmanager"
	echo seed > "$R/tmp/vpnmanager-test/usr/bin/xray"
	echo seed > "$R/tmp/vpnmanager-test/usr/sbin/vpnmand"
	echo seed > "$R/tmp/vpnmanager-test/etc/init.d/vpnmanager"
	echo seed > "$R/tmp/vpnmanager-test/www/luci-static/resources/view/vpnmanager/overview.js"
}

# 1. Fresh install, autostart disabled, reinstall, ordinary removal and full removal.
expect "dry-run install" 0 run_install --dry-run
assert_absent /etc/vpnmanager-test "dry-run creates no manifest"
install_ok "fresh"
assert_present /usr/sbin/vpnmand "payload installed"
assert_absent /etc/rc.d "autostart link not created"
[ "$(grep -Fc '# vpnmanager-logrotate' "$R/etc/crontabs/root")" = "1" ] && ok "one rotation cron entry" || bad "rotation cron entry count is not one"
grep -Fq '0 1 * * * /bin/true # keep' "$R/etc/crontabs/root" && ok "unrelated cron preserved" || bad "unrelated cron lost"
[ "$(stat -c '%a' "$R/etc/crontabs/root")" = "600" ] && ok "crontab mode 0600" || bad "crontab mode is not 0600"
grep -q '^reload$' "$CRON_LOG" && ok "running cron reloaded" || bad "running cron was not reloaded"
seed_user_data
before_data=$(sha256sum "$R/etc/vpnmanager/settings.json" | awk '{print $1}')
expect "reinstall same build" 0 run_install
[ "$(grep -Fc '# vpnmanager-logrotate' "$R/etc/crontabs/root")" = "1" ] && ok "reinstall does not duplicate cron" || bad "reinstall duplicated cron"
[ "$(sha256sum "$R/etc/vpnmanager/settings.json" | awk '{print $1}')" = "$before_data" ] && ok "reinstall preserves user data" || bad "reinstall changed user data"
expect "ordinary removal" 0 run_remove
assert_absent /usr/sbin/vpnmand "ordinary removal removes payload"
assert_absent /etc/vpnmanager-test/manifest.json "ordinary removal removes manifest"
assert_absent /etc/logrotate.d/vpnmanager "ordinary removal removes logrotate config"
assert_absent /usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft "ordinary removal removes firewall include"
[ "$(grep -Fc '# vpnmanager-logrotate' "$R/etc/crontabs/root" 2>/dev/null || true)" = "0" ] && ok "ordinary removal removes owned cron" || bad "ordinary removal left owned cron"
grep -Fq '0 1 * * * /bin/true # keep' "$R/etc/crontabs/root" && ok "ordinary removal preserves unrelated cron" || bad "ordinary removal lost unrelated cron"
assert_content "$R/etc/vpnmanager/settings.json" settings "ordinary removal preserves settings"
assert_content "$R/etc/vpnmanager/subscriptions.json" subscription "ordinary removal preserves subscriptions"
assert_content "$R/etc/vpnmanager/servers.json" server "ordinary removal preserves servers"
assert_content "$R/var/log/vpnmanager/vpnmanager.log" log "ordinary removal preserves logs"
assert_content "$R/etc/vpnmanager/xray/config.json" seed "ordinary removal preserves xray config"
assert_content "$R/etc/vpnmanager/last-good/lg-0123456789abcdef0123456789abcdef.json" seed "ordinary removal preserves snapshot"
assert_content "$R/var/run/vpn-manager/xray.lock" seed "ordinary removal preserves runtime lock"
assert_content "$R/var/log/vpnmanager/xray/error.log.1.gz" seed "ordinary removal preserves rotated log"
install_ok "reinstall after ordinary removal"
seed_staging_known
snapshot "$T/before-no-confirm"
expect "full removal without confirmation" 7 run_remove --all
snapshot "$T/after-no-confirm"
cmp -s "$T/before-no-confirm" "$T/after-no-confirm" && ok "unconfirmed full removal changes nothing" || bad "unconfirmed full removal changed files"
expect "full removal dry-run" 0 run_remove --all --dry-run
assert_content "$R/etc/vpnmanager/settings.json" settings "full removal dry-run preserves data"
expect "full removal confirmed" 0 run_remove --all --confirm-delete-data
assert_roots_absent "confirmed full removal"
expect "repeated full removal is no-op" 0 run_remove --all --confirm-delete-data

# 2. BusyBox 1.37 sort has no -o option (found on AX3000T, Task 118).
SORT_REAL=$(command -v sort)
mkdir -p "$T/busybox-sort"
printf '#!/bin/sh\nfor arg in "$@"; do [ "$arg" = "-o" ] && { echo "sort: unrecognized option: o" >&2; exit 1; }; done\nexec %s "$@"\n' "$SORT_REAL" > "$T/busybox-sort/sort"
chmod 0755 "$T/busybox-sort/sort"
R2="$T/root2"
mkdir -p "$R2"
PATH="$T/busybox-sort:$PATH" VPNM_TEST_ROOT="$R2" VPNM_TEST_SRC="$SRC" VPNM_TEST_HELPER="$HELPER" "$SHELL_BIN" tools/test-install.sh >/dev/null 2>&1 && rc=0 || rc=$?
[ "$rc" -eq 0 ] && ok "install with BusyBox-like sort" || bad "install with BusyBox-like sort (exit $rc)"
expect "manifest valid after BusyBox-like sort" 0 "$HELPER" validate-manifest "$R2/etc/vpnmanager-test/manifest.json"
dup_dirs=$("$HELPER" dirs "$R2/etc/vpnmanager-test/manifest.json" | LC_ALL=C sort | uniq -d)
[ -z "$dup_dirs" ] && ok "created_dirs unique" || bad "duplicate created_dirs: $dup_dirs"
expect "remove after BusyBox-like sort" 0 env VPNM_TEST_ROOT="$R2" VPNM_TEST_HELPER="$HELPER" "$SHELL_BIN" tools/test-remove.sh --all --confirm-delete-data

# 3. Autostart ownership: an unowned /etc/rc.d link is refused, never deleted.
if ln -s ../init.d/vpnmanager "$R/etc/rc.d-test-link" 2>/dev/null && [ -L "$R/etc/rc.d-test-link" ]; then
	rm -f "$R/etc/rc.d-test-link"
	SYMLINK_OK=1
	mkdir -p "$R/etc/rc.d"
	ln -s ../init.d/vpnmanager "$R/etc/rc.d/S95vpnmanager"
	expect "install refuses unowned rc.d link" 4 run_install
	[ -L "$R/etc/rc.d/S95vpnmanager" ] && ok "install refusal keeps unowned rc.d link" || bad "install refusal changed rc.d link"
	assert_absent /etc/vpnmanager-test "rc.d refusal creates no manifest"
	rm -f "$R/etc/rc.d/S95vpnmanager"
	install_ok "autostart baseline"
	mkdir -p "$R/etc/rc.d"
	ln -s ../init.d/vpnmanager "$R/etc/rc.d/S95vpnmanager"
	expect "remove refuses unowned rc.d link" 4 run_remove --all --confirm-delete-data
	[ -L "$R/etc/rc.d/S95vpnmanager" ] && ok "remove refusal keeps unowned rc.d link" || bad "remove refusal deleted rc.d link"
	assert_present /usr/sbin/vpnmand "rc.d refusal keeps payload"
	rm -f "$R/etc/rc.d/S95vpnmanager"
	expect "remove after unowned link removed" 0 run_remove --all --confirm-delete-data
	assert_roots_absent "after rc.d test"
else
	SYMLINK_OK=0
	blocked "symlink scenarios: platform cannot create symlinks"
fi

# 4. Symlink and foreign-file safety.
if [ "$SYMLINK_OK" -eq 1 ]; then
	mkdir -p "$T/outside"
	printf 'outside\n' > "$T/outside/control"
	install_ok "symlink inside root"
	mkdir -p "$R/etc/vpnmanager"
	ln -s "$T/outside/control" "$R/etc/vpnmanager/outside.link"
	run_fail_no_success "all preserves unknown symlink inside root" run_remove --all --confirm-delete-data
	assert_present /etc/vpnmanager/outside.link "unknown symlink preserved"
	assert_content "$T/outside/control" outside "symlink target preserved"
	assert_present /etc/vpnmanager-test/manifest.json "symlink partial cleanup keeps manifest"
	rm -f "$R/etc/vpnmanager/outside.link"
	expect "cleanup after unknown symlink removed" 0 run_remove --all --confirm-delete-data
	assert_roots_absent "after unknown symlink retry"

	install_ok "symlink root refusal"
	seed_user_data
	printf 'foreign\n' > "$T/foreign"
	ln -s "$T/outside" "$R/var/log/vpnmanager-link"
	rm -rf "$R/var/log/vpnmanager"
	mv "$R/var/log/vpnmanager-link" "$R/var/log/vpnmanager"
	snapshot "$T/before-symlink-root"
	expect "all refuses symlinked managed root" 4 run_remove --all --confirm-delete-data
	snapshot "$T/after-symlink-root"
	cmp -s "$T/before-symlink-root" "$T/after-symlink-root" && ok "symlink-root refusal changes nothing" || bad "symlink-root refusal changed root"
	rm -f "$R/var/log/vpnmanager"
	expect "cleanup after symlink-root refusal" 0 run_remove --all --confirm-delete-data
	assert_roots_absent "after symlink-root refusal"

	install_ok "symlink payload parent"
	mkdir -p "$T/ext-parent/keep"
	printf 'sentinel\n' > "$T/ext-parent/sentinel"
	rm -rf "$R/usr/sbin"
	ln -s "$T/ext-parent" "$R/usr/sbin"
	expect "ordinary removal refuses symlinked payload parent" 4 run_remove
	assert_content "$T/ext-parent/sentinel" sentinel "symlink parent target preserved"
	assert_present /etc/init.d/vpnmanager "symlink refusal keeps other payload"
	assert_present /etc/vpnmanager-test/manifest.json "symlink refusal keeps manifest"
	rm -f "$R/usr/sbin"
	expect "cleanup after symlink parent refusal" 0 run_remove --all --confirm-delete-data
	assert_roots_absent "after symlink parent refusal"
else
	blocked "symlink payload parent scenario"
	expect "cleanup after blocked symlink scenario" 0 run_remove --all --confirm-delete-data
fi
printf 'unrelated\n' > "$T/unrelated-file"
install_ok "foreign file baseline"
expect "all preserves unrelated files" 0 run_remove --all --confirm-delete-data
assert_content "$T/unrelated-file" unrelated "unrelated file outside roots preserved"

# 5. Manifest allowlist, changed payload and APK ownership refusal.
install_ok "allowlist baseline"
BAD="$T/src-bad"
rm -rf "$BAD"; cp -R "$SRC" "$BAD"
sed 's#^/usr/sbin/vpnmand|#/bin/sh|#' "$BAD/install-manifest.txt" > "$BAD/m" && mv "$BAD/m" "$BAD/install-manifest.txt"
expect "manifest target outside allowlist refused" 3 env VPNM_TEST_ROOT="$R" VPNM_TEST_SRC="$BAD" VPNM_TEST_HELPER="$HELPER" "$SHELL_BIN" tools/test-install.sh
printf 'changed\n' > "$R/usr/sbin/vpnmand"
expect "ordinary removal preserves changed payload" 8 run_remove
assert_present /usr/sbin/vpnmand "changed payload preserved"
assert_present /etc/vpnmanager-test/manifest.json "partial-remove keeps manifest"
[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = partial-remove ] && ok "manifest status partial-remove" || bad "manifest status not partial-remove"
expect "all removes changed payload" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after changed payload removal"

install_ok "APK ownership baseline"
seed_user_data
expect "all refuses APK-owned known data file (mock)" 4 run_remove_mock /etc/vpnmanager/audit.jsonl "" --all --confirm-delete-data
assert_content "$R/etc/vpnmanager/audit.jsonl" seed "APK-owned known file preserved"
assert_content "$R/etc/vpnmanager/settings.json" settings "user data preserved on APK refusal"
assert_present /usr/sbin/vpnmand "payload preserved on APK refusal"
assert_present /etc/vpnmanager-test/manifest.json "manifest preserved on APK refusal"
expect "all refuses unknown APK ownership of known data (mock)" 4 run_remove_mock "" /etc/vpnmanager/settings.candidate.json --all --confirm-delete-data
assert_content "$R/etc/vpnmanager/settings.candidate.json" seed "unknown-ownership known file preserved"
assert_content "$R/etc/vpnmanager/settings.json" settings "data preserved on unknown APK refusal"
expect "cleanup after APK refusals" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after APK refusals"

# 6. Owner check before recursive deletion.
install_ok "owner check baseline"
seed_user_data
snapshot "$T/before-owner-refusal"
expect "refuses managed root owned by another uid" 4 run_remove_uid 1000 --all --confirm-delete-data
expect "refuses unreadable root owner" 4 run_remove_uid unknown --all --confirm-delete-data
snapshot "$T/after-owner-refusal"
cmp -s "$T/before-owner-refusal" "$T/after-owner-refusal" && ok "owner refusal changes nothing" || bad "owner refusal changed root"
assert_content "$R/etc/vpnmanager/settings.json" settings "data preserved on owner refusal"
expect "cleanup after owner refusals" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after owner refusals"

# 6b. Explicit inventory, narrow snapshot rule, unknown preservation and retry.
install_ok "partial cleanup baseline"
seed_user_data
echo near > "$R/etc/vpnmanager/last-good/lg-0123456789abcdef0123456789abcde.json"
echo near > "$R/etc/vpnmanager/last-good/lg-0123456789ABCDEF0123456789ABCDEF.json"
echo near > "$R/etc/vpnmanager/last-good/lg-123.json"
echo near > "$R/etc/vpnmanager/last-good/lg-0123-456-extra.json"
mkdir -p "$R/etc/vpnmanager/last-good/lg-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.json"
echo inside > "$R/etc/vpnmanager/last-good/lg-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.json/keep"
ln -s "$T/outside/control" "$R/etc/vpnmanager/last-good/lg-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb.json"
mkdir -p "$R/etc/vpnmanager/unknown-dir/nested"
echo nested > "$R/etc/vpnmanager/unknown-dir/nested/file"
echo tmp > "$R/etc/vpnmanager/.tmp-keep"
echo tmp > "$R/tmp/vpnmanager/.xray-keep.json"
mkdir -p "$R/tmp/vpnmanager-test"
echo tmp > "$R/tmp/vpnmanager-test/unknown-staging"
echo manifest-tmp > "$R/etc/vpnmanager-test/.manifest-keep"
echo manifest-tmp > "$R/etc/vpnmanager-test/manifest.json.tmp.99"
echo cron-tmp > "$R/etc/crontabs/.vpnmanager-cron.99"
run_fail_no_success "incomplete full removal preserves unknown content" run_remove --all --confirm-delete-data
assert_content "$R/etc/vpnmanager/last-good/lg-0123456789abcdef0123456789abcde.json" near "near-match snapshot preserved"
assert_content "$R/etc/vpnmanager/last-good/lg-0123456789ABCDEF0123456789ABCDEF.json" near "uppercase snapshot name preserved"
assert_content "$R/etc/vpnmanager/last-good/lg-123.json" near "short snapshot name preserved"
assert_content "$R/etc/vpnmanager/last-good/lg-0123-456-extra.json" near "snapshot near-match preserved"
assert_content "$R/etc/vpnmanager/last-good/lg-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.json/keep" inside "directory with snapshot name not traversed"
assert_present /etc/vpnmanager/last-good/lg-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb.json "symlink with snapshot name preserved"
assert_content "$T/outside/control" outside "snapshot symlink target preserved"
assert_content "$R/etc/vpnmanager/unknown-dir/nested/file" nested "nested unknown content preserved"
assert_content "$R/etc/vpnmanager/.tmp-keep" tmp "storage temp file preserved"
assert_content "$R/tmp/vpnmanager/.xray-keep.json" tmp "xray temp file preserved"
assert_content "$R/tmp/vpnmanager-test/unknown-staging" tmp "staging unknown file preserved"
assert_content "$R/etc/vpnmanager-test/.manifest-keep" manifest-tmp "manifest temp file preserved"
assert_content "$R/etc/vpnmanager-test/manifest.json.tmp.99" manifest-tmp "manifest install temp preserved"
assert_content "$R/etc/crontabs/.vpnmanager-cron.99" cron-tmp "cron temp file preserved"
assert_absent /etc/vpnmanager/settings.json "known data sibling removed when unknown remains"
assert_absent /etc/vpnmanager/last-good/lg-0123456789abcdef0123456789abcdef.json "generated hex snapshot removed"
assert_absent /etc/vpnmanager/last-good/lg-1234567890123456-1767139200.json "generated fallback snapshot removed"
assert_absent /var/run/vpn-manager/xray.lock "known runtime lock removed"
assert_present /etc/vpnmanager "non-empty data parent retained"
assert_present /etc/vpnmanager/last-good "non-empty snapshot parent retained"
assert_present /etc/vpnmanager-test/manifest.json "incomplete cleanup keeps manifest"
[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = partial-remove ] && ok "incomplete cleanup sets partial-remove" || bad "incomplete cleanup status not partial-remove"
rm -f "$R/etc/vpnmanager/last-good/lg-0123456789abcdef0123456789abcde.json" 	"$R/etc/vpnmanager/last-good/lg-0123456789ABCDEF0123456789ABCDEF.json" 	"$R/etc/vpnmanager/last-good/lg-123.json" "$R/etc/vpnmanager/last-good/lg-0123-456-extra.json" 	"$R/etc/vpnmanager/last-good/lg-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb.json"
rm -rf "$R/etc/vpnmanager/last-good/lg-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.json" "$R/etc/vpnmanager/unknown-dir"
rm -f "$R/etc/vpnmanager/.tmp-keep" "$R/tmp/vpnmanager/.xray-keep.json" "$R/tmp/vpnmanager-test/unknown-staging"
rm -f "$R/etc/vpnmanager-test/.manifest-keep" "$R/etc/vpnmanager-test/manifest.json.tmp.99"
expect "retry after unknown content removed" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after incomplete cleanup retry"
assert_content "$R/etc/crontabs/.vpnmanager-cron.99" cron-tmp "cron temp file preserved after retry"

# 7. Native JSON policy inspection stubs. The native jsonfilter binary is
# required (set VPNM_TEST_JSONFILTER or put jsonfilter on PATH).
JSONFILTER_BIN=${VPNM_TEST_JSONFILTER:-$(command -v jsonfilter 2>/dev/null || true)}
if [ -z "$JSONFILTER_BIN" ] || [ ! -x "$JSONFILTER_BIN" ]; then
	echo "jsonfilter is required for policy lifecycle tests (set VPNM_TEST_JSONFILTER or add jsonfilter to PATH)" >&2
	exit 1
fi
PBIN="$T/policy-bin"; NO_NFT_BIN="$T/policy-bin-no-nft"; NO_IP_BIN="$T/policy-bin-no-ip"; NO_JSON_BIN="$T/policy-bin-no-json"
mkdir -p "$PBIN" "$NO_NFT_BIN" "$NO_IP_BIN" "$NO_JSON_BIN"
cat > "$PBIN/nft" <<'STUB'
#!/bin/sh
case "$*" in
	"-j list tables")
		case "${STUB_NFT_TABLES:-absent}" in
			present) printf '%s\n' '{"nftables":[{"metainfo":{"version":"1.1.6"}},{"table":{"family":"inet","name":"fw4","handle":1}},{"table":{"family":"inet","name":"vpnmanager","handle":2,"extra":"ignored"}}]}' ;;
			foreign) printf '%s\n' '{"nftables":[{"metainfo":{"version":"1.1.6"}},{"table":{"family":"ip","name":"vpnmanager","handle":3}}]}' ;;
			absent) printf '%s\n' '{"nftables":[{"metainfo":{"version":"1.1.6"}},{"table":{"family":"inet","name":"fw4","handle":1}}]}' ;;
				empty) echo '{"nftables":[]}' ;;
				shape) echo '{"nftables":{}}' ;;
			malformed) printf '{"nftables":[' ;;
			fail) exit 1 ;;
			*) exit 2 ;;
		esac ;;
	"-j list chain inet fw4 input")
		case "${STUB_FW4_ADMISSION:-absent}" in
			present) printf '%s\n' '{"nftables":[{"chain":{"family":"inet","table":"fw4","name":"input","handle":10}},{"rule":{"family":"inet","table":"fw4","chain":"input","handle":6,"comment":"vpnmanager:tproxy-input","expr":[{"accept":null}]}}]}' ;;
			foreign) printf '%s\n' '{"nftables":[{"chain":{"family":"inet","table":"fw4","name":"input","handle":10,"comment":"vpnmanager:tproxy-input"}},{"rule":{"family":"inet","table":"fw4","chain":"input","handle":5,"comment":"foreign:text","expr":[{"log":{"prefix":"vpnmanager:tproxy-input"}},{"accept":null}],"extra":{"nested":true}}}]}' ;;
			absent) printf '%s\n' '{"nftables":[{"chain":{"family":"inet","table":"fw4","name":"input","handle":10}},{"rule":{"family":"inet","table":"fw4","chain":"input","handle":5,"comment":"foreign:x","expr":[{"accept":null}]}}]}' ;;
				empty) echo '{"nftables":[]}' ;;
				shape) echo '{"nftables":[{"rule":"bad"}]}' ;;
			malformed) printf '{"nftables":[' ;;
			fail) exit 1 ;;
			*) exit 2 ;;
		esac ;;
	*) printf 'unexpected nft arguments: %s\n' "$*" >&2; exit 2 ;;
esac
STUB
cat > "$PBIN/ip" <<'STUB'
#!/bin/sh
case "$*" in
	"-j -4 rule show")
		case "${STUB_IP_RULE:-absent}" in
			present) printf '%s\n' '[{"priority":0,"src":"all","table":"local"},{"priority":1000,"src":"all","fwmark":"0x1000","table":"1000","extra":"ignored"},{"priority":32766,"src":"all","table":"main"}]' ;;
			numeric) printf '%s\n' '[{"priority":1000,"src":"all","table":1000}]' ;;
			foreign) printf '%s\n' '[{"priority":0,"src":"all","table":"local"},{"priority":32764,"src":"all","dst":"10.0.0.0/24","fwmark":"0x10/0xff","iif":"lo","oif":"br-lan","table":200,"unrelated":{"nested":true}},{"priority":32766,"src":"all","table":"main"}]' ;;
			absent) printf '%s\n' '[{"priority":0,"src":"all","table":"local"},{"priority":32766,"src":"all","table":"main"}]' ;;
				empty) echo '[]' ;;
				shape) echo '[{"table":{}}]' ;;
			malformed) printf '[{"priority":0,' ;;
			fail) exit 1 ;;
			*) exit 2 ;;
		esac ;;
	"-j -4 route show table all")
		case "${STUB_IP_ROUTE:-absent}" in
			present) printf '%s\n' '[{"dst":"default","dev":"eth0"},{"type":"local","dst":"default","dev":"lo","table":"1000","scope":"host"},{"type":"local","dst":"127.0.0.1","dev":"lo","table":"local"}]' ;;
			numeric) printf '%s\n' '[{"dst":"default","dev":"lo","table":1000}]' ;;
			foreign) printf '%s\n' '[{"dst":"default","gateway":"10.0.0.1","dev":"eth0","metric":100,"unrelated":{"nested":true}},{"dst":"127.0.0.1","dev":"lo","table":"local"}]' ;;
			absent) printf '%s\n' '[{"dst":"default","dev":"eth0"},{"dst":"127.0.0.1","dev":"lo","table":"local"}]' ;;
				empty) echo '[]' ;;
				shape) echo '{"table":1000}' ;;
			malformed) printf '[{"dst":"default",' ;;
			fail) exit 1 ;;
			*) exit 2 ;;
		esac ;;
	*) printf 'unexpected ip arguments: %s\n' "$*" >&2; exit 2 ;;
esac
STUB
cp "$JSONFILTER_BIN" "$PBIN/jsonfilter"; cp "$JSONFILTER_BIN" "$NO_NFT_BIN/jsonfilter"; cp "$JSONFILTER_BIN" "$NO_IP_BIN/jsonfilter"
cp "$PBIN/nft" "$NO_IP_BIN/nft"; cp "$PBIN/ip" "$NO_NFT_BIN/ip"; cp "$PBIN/nft" "$NO_JSON_BIN/nft"; cp "$PBIN/ip" "$NO_JSON_BIN/ip"
chmod 0755 "$PBIN/nft" "$PBIN/ip" "$PBIN/jsonfilter" "$NO_NFT_BIN/ip" "$NO_NFT_BIN/jsonfilter" "$NO_IP_BIN/nft" "$NO_IP_BIN/jsonfilter" "$NO_JSON_BIN/nft" "$NO_JSON_BIN/ip"

expect "stub install with resources absent" 0 stub_run_install "$PBIN" absent absent absent absent
expect "stub remove with resources absent" 0 stub_run_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
assert_roots_absent "stub clean removal"
expect "install accepts empty collections" 0 stub_run_install "$PBIN" empty empty empty empty
expect "remove accepts empty collections" 0 stub_run_remove "$PBIN" empty empty empty empty --all --confirm-delete-data
assert_roots_absent "empty collections cleanup"

# Present dynamic resource: install and remove refuse and preserve state.
run_fail_no_success "install refuses residual nft table" stub_run_install "$PBIN" present absent absent absent
assert_absent /etc/vpnmanager-test "residual refusal creates no manifest"
assert_absent /usr/sbin/vpnmand "residual refusal creates no payload"
run_fail_no_success "install refuses residual ip rule" stub_run_install "$PBIN" absent absent present absent
run_fail_no_success "install refuses residual route table" stub_run_install "$PBIN" absent absent absent present
run_fail_no_success "install refuses loaded fw4 rule" stub_run_install "$PBIN" absent present absent absent

install_ok "policy refusal setup"
seed_user_data
run_fail_no_success "remove refuses residual nft table" stub_run_remove "$PBIN" present absent absent absent --all --confirm-delete-data
assert_content "$R/etc/vpnmanager/settings.json" settings "residual refusal keeps user data"
assert_present /usr/sbin/vpnmand "residual refusal keeps payload"
assert_present /etc/vpnmanager-test/manifest.json "residual refusal keeps manifest"
[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = installed ] && ok "residual refusal keeps installed status" || bad "residual refusal changed manifest status"
expect "retry after residual cleared" 0 stub_run_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
assert_roots_absent "after residual retry"

# Malformed JSON, command failure and missing parser are UNKNOWN (exit 8), not ABSENT.
install_ok "unknown refusal setup"
seed_user_data
manifest_before=$(sha256sum "$R/etc/vpnmanager-test/manifest.json" | awk '{print $1}')
run_fail_no_success "install refuses malformed nft JSON" stub_run_install "$PBIN" malformed absent absent absent
run_fail_no_success "install refuses unexpected nft JSON shape" stub_run_install "$PBIN" shape absent absent absent
run_fail_no_success "install refuses missing jsonfilter" stub_run_install "$NO_JSON_BIN" absent absent absent absent
assert_content "$R/etc/vpnmanager/settings.json" settings "install UNKNOWN keeps data"
[ "$(sha256sum "$R/etc/vpnmanager-test/manifest.json" | awk '{print $1}')" = "$manifest_before" ] && ok "install UNKNOWN keeps manifest unchanged" || bad "install UNKNOWN changed manifest"
run_fail_no_success "remove refuses malformed nft JSON" stub_run_remove "$PBIN" malformed absent absent absent --all --confirm-delete-data
assert_content "$R/etc/vpnmanager/settings.json" settings "malformed JSON keeps data"
assert_present /etc/vpnmanager-test/manifest.json "malformed JSON keeps manifest"
run_fail_no_success "remove refuses nft command failure" stub_run_remove "$PBIN" fail absent absent absent --all --confirm-delete-data
run_fail_no_success "remove refuses malformed ip rule JSON" stub_run_remove "$PBIN" absent absent malformed absent --all --confirm-delete-data
run_fail_no_success "remove refuses malformed route JSON" stub_run_remove "$PBIN" absent absent absent malformed --all --confirm-delete-data
run_fail_no_success "remove refuses malformed fw4 JSON" stub_run_remove "$PBIN" absent malformed absent absent --all --confirm-delete-data
run_fail_no_success "remove refuses missing nft" stub_run_remove "$NO_NFT_BIN" absent absent absent absent --all --confirm-delete-data
run_fail_no_success "remove refuses missing ip" stub_run_remove "$NO_IP_BIN" absent absent absent absent --all --confirm-delete-data
run_fail_no_success "remove refuses missing jsonfilter" stub_run_remove "$NO_JSON_BIN" absent absent absent absent --all --confirm-delete-data
run_fail_no_success "remove refuses unexpected nft table JSON shape" stub_run_remove "$PBIN" shape absent absent absent --all --confirm-delete-data
run_fail_no_success "remove refuses unexpected fw4 JSON shape" stub_run_remove "$PBIN" absent shape absent absent --all --confirm-delete-data
run_fail_no_success "remove refuses unexpected ip rule JSON shape" stub_run_remove "$PBIN" absent absent shape absent --all --confirm-delete-data
run_fail_no_success "remove refuses unexpected route JSON shape" stub_run_remove "$PBIN" absent absent absent shape --all --confirm-delete-data
assert_content "$R/etc/vpnmanager/settings.json" settings "unexpected JSON shape keeps data"
assert_present /usr/sbin/vpnmand "unexpected JSON shape keeps payload"
assert_present /etc/vpnmanager-test/manifest.json "unexpected JSON shape keeps manifest"
[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = installed ] && ok "unexpected JSON shape keeps installed status" || bad "unexpected JSON shape changed manifest status"
expect "cleanup after unknown refusals" 0 stub_run_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
assert_roots_absent "after unknown refusals"

# Valid foreign entries and unrelated extra fields are accepted.
expect "install accepts foreign ip rule" 0 stub_run_install "$PBIN" absent absent foreign absent
expect "remove accepts foreign ip rule" 0 stub_run_remove "$PBIN" absent absent foreign absent --all --confirm-delete-data
expect "install accepts foreign route" 0 stub_run_install "$PBIN" absent absent absent foreign
expect "remove accepts foreign route" 0 stub_run_remove "$PBIN" absent absent absent foreign --all --confirm-delete-data
expect "install accepts foreign fw4 marker text" 0 stub_run_install "$PBIN" absent foreign absent absent
expect "remove accepts foreign fw4 marker text" 0 stub_run_remove "$PBIN" absent foreign absent absent --all --confirm-delete-data
assert_roots_absent "foreign resources cleanup"
expect "remove refuses numeric ip rule table 1000" 8 stub_run_remove "$PBIN" absent absent numeric absent --all --confirm-delete-data
install_ok "numeric table setup"
expect "remove refuses numeric route table 1000" 8 stub_run_remove "$PBIN" absent absent absent numeric --all --confirm-delete-data
expect "cleanup after numeric tables" 0 stub_run_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
assert_roots_absent "after numeric tables"

# Ordinary removal admission UNKNOWN keeps data and manifest for retry.
install_ok "ordinary admission unknown setup"
seed_user_data
run_fail_no_success "ordinary removal refuses admission UNKNOWN" stub_run_remove "$PBIN" absent fail absent absent
assert_content "$R/etc/vpnmanager/subscriptions.json" subscription "ordinary UNKNOWN keeps subscriptions"
assert_present /etc/vpnmanager-test/manifest.json "ordinary UNKNOWN keeps manifest"
assert_present /usr/sbin/vpnmand "ordinary UNKNOWN keeps payload"
[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = installed ] && ok "ordinary UNKNOWN keeps installed status" || bad "ordinary UNKNOWN changed manifest status"
expect "retry after admission restored" 0 stub_run_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
assert_roots_absent "after ordinary unknown retry"

# Firewall reload failure keeps the manifest and retry completes.
install_ok "firewall reload failure setup"
seed_user_data
printf '#!/bin/sh\nexit 1\n' > "$R/etc/init.d/firewall"
chmod 0755 "$R/etc/init.d/firewall"
: > "$R/tmp/vpm-fw4-admission"
run_fail_no_success "remove refuses firewall reload failure" stub_run_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
assert_present /etc/vpnmanager-test/manifest.json "reload failure keeps manifest"
[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = partial-remove ] && ok "reload failure sets partial-remove" || bad "reload failure status not partial-remove"
rm -f "$R/etc/init.d/firewall"
expect "remove retry after reload failure" 0 stub_run_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
assert_roots_absent "after reload retry"

# 8. Missing or unusable manifest: fixed roots, allowlist payload and cron line only.
for root in $ROOTS; do rm -rf "$R$root"; done
clean_allowlist() {
	rm -f "$R/usr/bin/xray" "$R/usr/sbin/vpnmand" "$R/usr/libexec/vpnmanager/vpmtestctl" "$R/etc/init.d/vpnmanager" \
		"$R/etc/logrotate.d/vpnmanager" "$R/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft" \
		"$R/usr/share/vpnmanager/defaults/settings.json" "$R/lib/upgrade/keep.d/vpnmanager" \
		"$R/usr/share/rpcd/acl.d/luci-app-vpnmanager.json" "$R/usr/share/luci/menu.d/luci-app-vpnmanager.json"
	for v in overview profiles subscriptions server devices logs datetime; do rm -f "$R/www/luci-static/resources/view/vpnmanager/$v.js"; done
	rm -f "$R/tmp/vpm-fw4-admission"
}
clean_allowlist
expect "ordinary removal without manifest refuses" 6 run_remove
seed_cron_with_owned
mkdir -p "$R/etc/vpnmanager"
echo user-data > "$R/etc/vpnmanager/settings.json"
expect "missing-manifest all without confirmation" 7 run_remove --all
expect "missing-manifest all dry-run" 0 run_remove --all --dry-run
assert_content "$R/etc/vpnmanager/settings.json" user-data "missing-manifest dry-run keeps data"
seed_user_data
mkdir -p "$R/usr/sbin" "$R/usr/libexec/vpnmanager"
printf 'payload\n' > "$R/usr/sbin/vpnmand"
printf 'payload\n' > "$R/usr/libexec/vpnmanager/vpmtestctl"
printf 'foreign\n' > "$T/foreign-keep"
expect "missing-manifest all cleans fixed roots" 0 run_remove --all --confirm-delete-data
assert_roots_absent "missing-manifest full cleanup"
assert_absent /usr/sbin/vpnmand "missing-manifest cleanup removes allowlisted payload"
[ "$(grep -Fc '# vpnmanager-logrotate' "$R/etc/crontabs/root" 2>/dev/null || true)" = "0" ] && ok "missing-manifest cleanup removes owned cron" || bad "missing-manifest cleanup left owned cron"
grep -Fq '0 1 * * * /bin/true # keep' "$R/etc/crontabs/root" && ok "missing-manifest cleanup preserves unrelated cron" || bad "missing-manifest cleanup lost unrelated cron"
assert_content "$T/foreign-keep" foreign "missing-manifest cleanup preserves unrelated file"
# Missing manifest: unknown content preserved, known files removed, no manifest invented.
seed_user_data
mkdir -p "$R/etc/vpnmanager-test"
echo unknown > "$R/etc/vpnmanager/keep.unknown"
run_fail_no_success "missing-manifest incomplete cleanup preserves unknown" run_remove --all --confirm-delete-data
assert_content "$R/etc/vpnmanager/keep.unknown" unknown "missing-manifest unknown preserved"
assert_absent /etc/vpnmanager/settings.json "missing-manifest known sibling removed"
assert_absent /etc/vpnmanager-test/manifest.json "missing-manifest cleanup invents no manifest"
assert_present /etc/vpnmanager "missing-manifest keeps non-empty parent"
rm -f "$R/etc/vpnmanager/keep.unknown"
expect "missing-manifest retry after unknown removed" 0 run_remove --all --confirm-delete-data
assert_roots_absent "missing-manifest after retry"

# Unusable manifest + cron cleanup failure keeps the manifest for retry and does
# not report success.
seed_user_data
mkdir -p "$R/etc/vpnmanager-test"
printf 'broken manifest\n' > "$R/etc/vpnmanager-test/manifest.json"
mkdir -p "$R/usr/sbin"
printf 'payload\n' > "$R/usr/sbin/vpnmand"
seed_cron_with_owned
before_manifest=$(sha256sum "$R/etc/vpnmanager-test/manifest.json" | awk '{print $1}')
before_cron=$(sha256sum "$R/etc/crontabs/root" | awk '{print $1}')
REAL_MV=$(command -v mv)
mkdir -p "$T/mv-fail"
printf '#!/bin/sh\nfor last; do :; done\ncase "$last" in */etc/crontabs/root) exit 1 ;; esac\nexec %s "$@"\n' "$REAL_MV" > "$T/mv-fail/mv"
chmod 0755 "$T/mv-fail/mv"
run_fail_no_success "cron cleanup failure on unusable manifest" env VPNM_TEST_ROOT="$R" VPNM_TEST_HELPER="$HELPER" PATH="$T/pbin:$T/mv-fail:$PATH" "$SHELL_BIN" tools/test-remove.sh --all --confirm-delete-data
[ -f "$R/etc/vpnmanager-test/manifest.json" ] && ok "cron cleanup failure keeps manifest" || bad "cron cleanup failure lost manifest"
[ "$(sha256sum "$R/etc/vpnmanager-test/manifest.json" | awk '{print $1}')" = "$before_manifest" ] && ok "cron cleanup failure keeps manifest content" || bad "cron cleanup failure changed manifest"
[ "$(sha256sum "$R/etc/crontabs/root" | awk '{print $1}')" = "$before_cron" ] && ok "cron cleanup failure keeps crontab unchanged" || bad "cron cleanup failure changed crontab"
grep -Fq "$OWNED_CRON_LINE" "$R/etc/crontabs/root" && ok "cron cleanup failure keeps owned cron line" || bad "cron cleanup failure removed owned cron line"
expect "cron cleanup retry completes" 0 env VPNM_TEST_ROOT="$R" VPNM_TEST_HELPER="$HELPER" PATH="$T/pbin:$PATH" "$SHELL_BIN" tools/test-remove.sh --all --confirm-delete-data
assert_roots_absent "cron cleanup retry"
grep -Fq '0 1 * * * /bin/true # keep' "$R/etc/crontabs/root" && ok "cron cleanup retry preserves unrelated cron" || bad "cron cleanup retry lost unrelated cron"

# Unusable manifest + unknown content: manifest preserved as-is and retry completes.
seed_user_data
mkdir -p "$R/etc/vpnmanager-test"
echo "broken manifest" > "$R/etc/vpnmanager-test/manifest.json"
echo unknown > "$R/etc/vpnmanager/keep.unknown"
before_manifest=$(sha256sum "$R/etc/vpnmanager-test/manifest.json" | awk '{print $1}')
run_fail_no_success "unusable-manifest incomplete cleanup preserves manifest" run_remove --all --confirm-delete-data
assert_content "$R/etc/vpnmanager/keep.unknown" unknown "unusable-manifest unknown preserved"
assert_absent /etc/vpnmanager/settings.json "unusable-manifest known sibling removed"
[ -f "$R/etc/vpnmanager-test/manifest.json" ] && ok "unusable-manifest incomplete cleanup keeps manifest" || bad "unusable-manifest incomplete cleanup lost manifest"
[ "$(sha256sum "$R/etc/vpnmanager-test/manifest.json" | awk '{print $1}')" = "$before_manifest" ] && ok "unusable-manifest incomplete cleanup keeps manifest content" || bad "unusable-manifest incomplete cleanup changed manifest"
rm -f "$R/etc/vpnmanager/keep.unknown"
expect "unusable-manifest retry after unknown removed" 0 run_remove --all --confirm-delete-data
assert_roots_absent "unusable-manifest after retry"

# 9. Process and lock checks refuse before mutation, including no-manifest removal.
clean_allowlist
for root in $ROOTS; do rm -rf "$R$root"; done
seed_user_data
seed_cron_with_owned
before_cron=$(sha256sum "$R/etc/crontabs/root" | awk '{print $1}')
for mode in present error; do
	set +e; out=$(STUB_PIDOF=$mode stub_run_remove "$PBIN" absent absent absent absent --all --confirm-delete-data 2>&1); rc=$?; set -e
	[ "$rc" -eq 5 ] && ok "no-manifest removal refuses pidof $mode" || bad "no-manifest removal pidof $mode (expected 5, got $rc)"
	[ "$(sha256sum "$R/etc/crontabs/root" | awk '{print $1}')" = "$before_cron" ] && ok "pidof $mode keeps crontab" || bad "pidof $mode changed crontab"
	grep -Fq "$OWNED_CRON_LINE" "$R/etc/crontabs/root" && ok "pidof $mode keeps owned cron" || bad "pidof $mode removed owned cron"
	assert_content "$R/etc/vpnmanager/settings.json" settings "pidof $mode keeps user data"
done
mkdir -p "$R/var/run/vpn-manager"
: > "$R/var/run/vpn-manager/xray.lock"
expect_no_success "no-manifest removal refuses held lock" 5 env STUB_FLOCK=held VPNM_TEST_ROOT="$R" VPNM_TEST_HELPER="$HELPER" PATH="$T/pbin:$PATH" "$SHELL_BIN" tools/test-remove.sh --all --confirm-delete-data
rm -f "$R/var/run/vpn-manager/xray.lock"
if [ "$SYMLINK_OK" -eq 1 ]; then
	ln -s /dev/null "$R/var/run/vpn-manager/xray.lock"
	expect_no_success "no-manifest removal refuses symlink lock" 5 env VPNM_TEST_ROOT="$R" VPNM_TEST_HELPER="$HELPER" PATH="$T/pbin:$PATH" "$SHELL_BIN" tools/test-remove.sh --all --confirm-delete-data
	rm -f "$R/var/run/vpn-manager/xray.lock"
fi
assert_content "$R/etc/vpnmanager/settings.json" settings "process/lock refusals keep user data"
expect "clean no-manifest removal after refusals" 0 env VPNM_TEST_ROOT="$R" VPNM_TEST_HELPER="$HELPER" PATH="$T/pbin:$PATH" "$SHELL_BIN" tools/test-remove.sh --all --confirm-delete-data
assert_roots_absent "after process/lock refusals"

install_ok "orphan refusal baseline"
seed_user_data
set +e; out=$(STUB_PIDOF=xray run_remove 2>&1); rc=$?; set -e
[ "$rc" -eq 5 ] && ok "ordinary removal refuses live Xray" || bad "ordinary removal live Xray (expected 5, got $rc)"
assert_content "$R/etc/vpnmanager/settings.json" settings "orphan refusal keeps data"
assert_present /etc/vpnmanager-test/manifest.json "orphan refusal keeps manifest"
expect "cleanup after orphan refusal" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after orphan refusal"

printf 'RESULT pass=%d fail=%d blocked=%d\n' "$PASS" "$FAIL" "$BLOCKED"
[ "$FAIL" -eq 0 ]
