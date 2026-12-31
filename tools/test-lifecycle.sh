#!/bin/sh
# Focused host lifecycle tests for tools/test-install.sh and test-remove.sh.
# Uses an isolated root (VPNM_TEST_ROOT) and command stubs; never touches /etc.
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
expect() {
	name="$1"; want="$2"; shift 2
	set +e
	out=$("$@" 2>&1)
	got=$?
	set -e
	if [ "$got" -eq "$want" ]; then ok "$name"; else bad "$name (expected $want, got $got); output: $out"; fi
}
expect_out() {
	name="$1"; want="$2"; shift 2
	set +e
	out=$("$@" 2>&1)
	got=$?
	set -e
	if [ "$got" -eq "$want" ]; then ok "$name"; else bad "$name (expected $want, got $got); output: $out"; fi
}
assert_absent() { if [ ! -e "$R$1" ] && [ ! -L "$R$1" ]; then ok "$2"; else bad "$2 (leftover $1)"; fi; }
assert_present() { if [ -e "$R$1" ] || [ -L "$R$1" ]; then ok "$2"; else bad "$2 (missing $1)"; fi; }
assert_content() { if [ -f "$R$1" ] && [ "$(cat "$R$1")" = "$2" ]; then ok "$3"; else bad "$3 ($1)"; fi; }
assert_file_absent() { if [ ! -e "$1" ] && [ ! -L "$1" ]; then ok "$2"; else bad "$2 (exists $1)"; fi; }
assert_roots_absent() { for root in $ROOTS; do assert_absent "$root" "$1: $root"; done; }
assert_no_rc_link() { if [ ! -e "$R/etc/rc.d/S95vpnmanager" ] && [ ! -L "$R/etc/rc.d/S95vpnmanager" ]; then ok "$1"; else bad "$1 (autostart link exists)"; fi; }
hash_of() { sha256sum "$1" | awk '{print $1}'; }
reload_count() { grep -c '^firewall:reload$' "$FW4_LOG" 2>/dev/null || true; }
assert_no_success_output() {
	case "$out" in
		*"full cleanup complete"*) bad "$1 (success was reported)" ;;
		*) ok "$1" ;;
	esac
}

ROOTS="/etc/vpnmanager /etc/vpnmanager-test /tmp/vpnmanager-test /var/log/vpnmanager /tmp/vpnmanager /var/run/vpn-manager"
OWNED_CRON_LINE='0 4 * * * /usr/sbin/logrotate /etc/logrotate.d/vpnmanager >/dev/null 2>&1 # vpnmanager-logrotate'
OWNED_AUTOUPDATE_LINE="15 */6 * * * '/usr/sbin/vpnmand' '-autoupdate' '-config' '/etc/vpnmanager/settings.json' '-lock-dir' '/var/run/vpn-manager' '-log-dir' '/var/log/vpnmanager' >/dev/null 2>&1 # vpnmanager-autoupdate"
NEAR_AUTOUPDATE_LINE="# vpnmanager-autoupdate-extra"
GEODATA_REGISTRY_SEED='{
  "schema_version": 1,
  "datasets": [
    {"id": "user_local", "kind": "geoip", "name": "User Local", "file": "ovpnmngr_geoip_user_local.dat", "origin": "user", "system": false}
  ]
}'

# ---------- fixture: build helper and Test Build source layout ----------
go build -o "$HELPER" ./cmd/vpmtestctl
mkdir -p "$SRC/root/usr/sbin" "$SRC/root/usr/bin" "$SRC/root/usr/libexec/vpnmanager" \
	"$SRC/root/etc/init.d" "$SRC/root/etc/logrotate.d" \
	"$SRC/root/usr/share/nftables.d/chain-pre/input" \
	"$SRC/root/usr/share/vpnmanager/defaults" "$SRC/root/lib/upgrade/keep.d" \
	"$SRC/root/usr/share/rpcd/acl.d" "$SRC/root/usr/share/luci/menu.d" \
	"$SRC/root/www/luci-static/resources/view/vpnmanager"
printf '#!/bin/sh\necho run >> "%s/vpnmand-run"\nexit 0\n' "$T" > "$SRC/root/usr/sbin/vpnmand"
printf '#!/bin/sh\necho run >> "%s/xray-run"\nexit 0\n' "$T" > "$SRC/root/usr/bin/xray"
cp files/init.d/vpnmanager "$SRC/root/etc/init.d/vpnmanager"
cp files/etc/logrotate.d/vpnmanager "$SRC/root/etc/logrotate.d/vpnmanager"
cp files/usr/share/vpnmanager/defaults/settings.json "$SRC/root/usr/share/vpnmanager/defaults/settings.json"
cp files/lib/upgrade/keep.d/vpnmanager "$SRC/root/lib/upgrade/keep.d/vpnmanager"
cp files/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft "$SRC/root/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft"
cp luci/acl.d/luci-app-vpnmanager.json "$SRC/root/usr/share/rpcd/acl.d/luci-app-vpnmanager.json"
cp luci/menu.d/luci-app-vpnmanager.json "$SRC/root/usr/share/luci/menu.d/luci-app-vpnmanager.json"
for v in overview profiles subscriptions server devices logs datetime; do
	cp "luci/htdocs/luci-static/resources/view/vpnmanager/$v.js" "$SRC/root/www/luci-static/resources/view/vpnmanager/$v.js"
done
cp "$HELPER" "$SRC/root/usr/libexec/vpnmanager/vpmtestctl"
chmod 0755 "$SRC/root/usr/sbin/vpnmand" "$SRC/root/usr/bin/xray" "$SRC/root/usr/libexec/vpnmanager/vpmtestctl" "$SRC/root/etc/init.d/vpnmanager"
: > "$SRC/install-manifest.txt"
for p in usr/bin/xray usr/sbin/vpnmand usr/libexec/vpnmanager/vpmtestctl etc/init.d/vpnmanager etc/logrotate.d/vpnmanager \
	usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft usr/share/vpnmanager/defaults/settings.json \
	lib/upgrade/keep.d/vpnmanager usr/share/rpcd/acl.d/luci-app-vpnmanager.json usr/share/luci/menu.d/luci-app-vpnmanager.json \
	www/luci-static/resources/view/vpnmanager/overview.js www/luci-static/resources/view/vpnmanager/profiles.js \
	www/luci-static/resources/view/vpnmanager/subscriptions.js www/luci-static/resources/view/vpnmanager/server.js \
	www/luci-static/resources/view/vpnmanager/devices.js www/luci-static/resources/view/vpnmanager/logs.js \
	www/luci-static/resources/view/vpnmanager/datetime.js; do
	case "$p" in usr/bin/xray|usr/sbin/vpnmand|usr/libexec/vpnmanager/vpmtestctl|etc/init.d/vpnmanager) m=0755 ;; *) m=0644 ;; esac
	printf '/%s|%s|0|0|%s|%s\n' "$p" "$m" "$(hash_of "$SRC/root/$p")" "$p" >> "$SRC/install-manifest.txt"
done
LC_ALL=C sort -t'|' -k1,1 "$SRC/install-manifest.txt" -o "$SRC/install-manifest.txt"
printf 'BUILD_ID=20261230T120000Z-life01\nVERSION=0.2.0-lifecycle\nSOURCE_COMMIT=0000000000000000000000000000000000000000\nGOOS=linux\nGOARCH=amd64\nCGO_ENABLED=0\nBUILT_AT=2026-12-30T12:00:00Z\n' > "$SRC/BUILD"

# ---------- stubs ----------
mkdir -p "$T/pbin"
cat > "$T/pbin/pidof" <<'EOF'
#!/bin/sh
name="${1:-}"
case "${STUB_PIDOF:-none}" in
	none) exit 1 ;;
	present) echo 1234; exit 0 ;;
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
cat > "$T/pbin/fw4" <<'EOF'
#!/bin/sh
printf '%s\n' "$*" >> "${FW4_STUB_LOG:-/dev/null}"
exit 0
EOF
chmod 0755 "$T/pbin/pidof" "$T/pbin/flock" "$T/pbin/fw4"
CRON_LOG="$T/cron.log"
FW4_LOG="$T/fw4.log"
NFT_LOG="$T/nft.log"
export CRON_STUB_LOG="$CRON_LOG" FW4_STUB_LOG="$FW4_LOG" NFT_STUB_LOG="$NFT_LOG"

write_firewall_stub() {
	cat > "$R/etc/init.d/firewall" <<'EOF'
#!/bin/sh
printf 'firewall:%s\n' "$*" >> "${FW4_STUB_LOG:-/dev/null}"
case "$1" in
	reload)
		root="${VPNM_TEST_ROOT:-}"
		if [ -e "$root/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft" ]; then
			printf 'include-present-at-reload\n' >> "${FW4_STUB_LOG:-/dev/null}"
		else
			printf 'include-absent-at-reload\n' >> "${FW4_STUB_LOG:-/dev/null}"
		fi
		rm -f "$root/tmp/vpm-fw4-admission"
		: > "$root/tmp/vpm-fw4-reloaded"
		exit 0
		;;
	*) exit 1 ;;
esac
EOF
	chmod 0755 "$R/etc/init.d/firewall"
}

setup_root() {
	rm -rf "$R"
	mkdir -p "$R/etc/crontabs" "$R/etc/init.d" "$R/var/run" "$R/tmp" "$R/usr/share/xray"
	printf '# unrelated\n0 1 * * * /bin/true # keep\n' > "$R/etc/crontabs/root"
	chmod 0600 "$R/etc/crontabs/root"
	cat > "$R/etc/init.d/cron" <<'EOF'
#!/bin/sh
case "$1" in
	running) [ "${CRON_STUB_RUNNING:-1}" = "1" ] ;;
	reload) printf 'reload\n' >> "${CRON_STUB_LOG:-/dev/null}"; exit 0 ;;
	*) exit 0 ;;
esac
EOF
	chmod 0755 "$R/etc/init.d/cron"
	write_firewall_stub
	printf 'stale include reference to /usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft\n' > "$R/var/run/fw4.state"
	: > "$CRON_LOG"
	: > "$FW4_LOG"
	: > "$NFT_LOG"
	rm -f "$T/vpnmand-run" "$T/xray-run"
}

run_install() {
	_src="${SRC_OVERRIDE:-$SRC}"
	_path="$T/pbin:$PATH"
	if [ -n "${EXTRA_PATH:-}" ]; then _path="$EXTRA_PATH:$_path"; fi
	if VPNM_TEST_ROOT="$R" VPNM_TEST_SRC="$_src" VPNM_TEST_POLICY_BIN="${PBIN:-}" \
	VPNM_TEST_APK_OWNED="${VPNM_TEST_APK_OWNED:-}" VPNM_TEST_APK_UNKNOWN="${VPNM_TEST_APK_UNKNOWN:-}" \
	VPNM_TEST_ROOT_UID="${VPNM_TEST_ROOT_UID:-}" \
	STUB_PIDOF="${STUB_PIDOF:-none}" STUB_FLOCK="${STUB_FLOCK:-free}" \
	STUB_NFT_TABLES="${STUB_NFT_TABLES:-absent}" STUB_FW4_ADMISSION="${STUB_FW4_ADMISSION:-absent}" \
	STUB_IP_RULE="${STUB_IP_RULE:-absent}" STUB_IP_ROUTE="${STUB_IP_ROUTE:-absent}" \
	PATH="$_path" "$SHELL_BIN" tools/test-install.sh "$@" </dev/null; then
		return 0
	else
		return $?
	fi
}
run_remove() {
	_path="$T/pbin:$PATH"
	if [ -n "${EXTRA_PATH:-}" ]; then _path="$EXTRA_PATH:$_path"; fi
	if VPNM_TEST_ROOT="$R" VPNM_TEST_POLICY_BIN="${PBIN:-}" \
	VPNM_TEST_APK_OWNED="${VPNM_TEST_APK_OWNED:-}" VPNM_TEST_APK_UNKNOWN="${VPNM_TEST_APK_UNKNOWN:-}" \
	VPNM_TEST_ROOT_UID="${VPNM_TEST_ROOT_UID:-}" \
	STUB_PIDOF="${STUB_PIDOF:-none}" STUB_FLOCK="${STUB_FLOCK:-free}" \
	STUB_NFT_TABLES="${STUB_NFT_TABLES:-absent}" STUB_FW4_ADMISSION="${STUB_FW4_ADMISSION:-absent}" \
	STUB_IP_RULE="${STUB_IP_RULE:-absent}" STUB_IP_ROUTE="${STUB_IP_ROUTE:-absent}" \
	PATH="$_path" "$SHELL_BIN" tools/test-remove.sh "$@" </dev/null; then
		return 0
	else
		return $?
	fi
}
install_ok() { expect "install: $1" 0 run_install; }
remove_ok() { expect "remove: $1" 0 run_remove "$@"; }

seed_cron_with_owned() {
	printf '# unrelated\n0 1 * * * /bin/true # keep\n%s\n%s\n%s\n' "$OWNED_CRON_LINE" "$OWNED_AUTOUPDATE_LINE" "$NEAR_AUTOUPDATE_LINE" > "$R/etc/crontabs/root"
	chmod 0600 "$R/etc/crontabs/root"
}

seed_user_data() {
	mkdir -p "$R/etc/vpnmanager/xray" "$R/etc/vpnmanager/backup" "$R/etc/vpnmanager/last-good" \
		"$R/etc/vpnmanager/tx" "$R/tmp/vpnmanager/tx" "$R/var/run/vpn-manager" "$R/var/log/vpnmanager/xray"
	for f in settings.json settings.candidate.json settings.confirmed.json settings.candidate.lock config.json \
		devices.json devices.json.pre-migration subscriptions.json servers.json profiles.json assignments.json \
		audit.jsonl audit.jsonl.1 xray/config.json backup/config.json.pre-migration tx/journal.json \
		tx/previous-settings.json tx/previous-xray.json tx/previous-marker.json; do
		printf 'seed:%s\n' "$f" > "$R/etc/vpnmanager/$f"
	done
	for f in runtime.json tx/journal.json tx/previous-settings.json tx/previous-xray.json tx/previous-marker.json; do
		printf 'runtime:%s\n' "$f" > "$R/tmp/vpnmanager/$f"
	done
	for f in xray.lock xray.pid subscriptions.lock; do printf 'lock:%s\n' "$f" > "$R/var/run/vpn-manager/$f"; done
	for f in vpnmanager.log vpnmanager.log.1.gz xray/access.log xray/access.log.1.gz xray/error.log xray/error.log.1.gz; do
		printf 'log:%s\n' "$f" > "$R/var/log/vpnmanager/$f"
	done
	printf 'legacy-hex\n' > "$R/etc/vpnmanager/last-good/lg-0123456789abcdef0123456789abcdef.json"
	printf 'legacy-dec\n' > "$R/etc/vpnmanager/last-good/lg-1234567890123456-1767139200.json"
	printf 'new-hex\n' > "$R/etc/vpnmanager/last-good/ovpnmngr_lg-fedcba9876543210fedcba9876543210.json"
	printf 'new-dec\n' > "$R/etc/vpnmanager/last-good/ovpnmngr_lg-1767139200-1767139200.json"
	mkdir -p "$R/etc/vpnmanager" "$R/usr/share/xray"
	printf '%s\n' "$GEODATA_REGISTRY_SEED" > "$R/etc/vpnmanager/geodata.json"
	for f in ovpnmngr_geoip_system_geoip.dat ovpnmngr_geosite_system_geosite.dat ovpnmngr_geoip_user_local.dat; do
		printf 'geodata:%s\n' "$f" > "$R/usr/share/xray/$f"
	done
	printf 'foreign:xray-geoip\n' > "$R/usr/share/xray/geoip.dat"
	printf 'foreign:xray-geosite\n' > "$R/usr/share/xray/geosite.dat"
}

# ============================================================
# A. Fresh install, idempotence, ordinary preservation, full cleanup
# ============================================================
setup_root
stale_before=$(hash_of "$R/var/run/fw4.state")
cron_before=$(hash_of "$R/etc/crontabs/root")
expect "dry-run install" 0 run_install --dry-run
assert_absent /etc/vpnmanager-test "dry-run creates no manifest"
assert_absent /usr/sbin/vpnmand "dry-run creates no payload"
[ "$(hash_of "$R/etc/crontabs/root")" = "$cron_before" ] && ok "dry-run keeps crontab" || bad "dry-run changed crontab"
install_ok "fresh"
"$HELPER" validate-manifest "$R/etc/vpnmanager-test/manifest.json" && ok "manifest valid" || bad "manifest invalid"
[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = installed ] && ok "manifest status installed" || bad "manifest status not installed"
[ "$("$HELPER" files "$R/etc/vpnmanager-test/manifest.json" | wc -l | tr -d ' ')" = 17 ] && ok "17 payload files recorded" || bad "manifest file count wrong"
assert_present /usr/sbin/vpnmand "payload installed"
assert_present /usr/bin/xray "xray payload installed"
assert_present /usr/libexec/vpnmanager/vpmtestctl "helper installed"
assert_present /usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft "firewall include installed as payload"
assert_absent /etc/rc.d/S95vpnmanager "autostart link not created"
[ "$(grep -Fc "$OWNED_CRON_LINE" "$R/etc/crontabs/root")" = 1 ] && ok "one owned logrotate cron line" || bad "logrotate cron line count wrong"
grep -Fq '0 1 * * * /bin/true # keep' "$R/etc/crontabs/root" && ok "unrelated cron preserved" || bad "unrelated cron lost"
[ "$(stat -c '%a' "$R/etc/crontabs/root")" = 600 ] && ok "crontab mode 0600" || bad "crontab mode wrong"
grep -q '^reload$' "$CRON_LOG" && ok "running cron reloaded" || bad "running cron not reloaded"
[ ! -s "$FW4_LOG" ] && ok "firewall stub was never called during install" || bad "firewall stub called during install"
assert_file_absent "$T/vpnmand-run" "vpnmand was not executed"
assert_file_absent "$T/xray-run" "xray was not executed"
[ "$(hash_of "$R/var/run/fw4.state")" = "$stale_before" ] && ok "install leaves /var/run/fw4.state untouched" || bad "install changed /var/run/fw4.state"

manifest_before=$(hash_of "$R/etc/vpnmanager-test/manifest.json")
payload_before=$(hash_of "$R/usr/sbin/vpnmand")
expect "reinstall same build" 0 run_install
[ "$(hash_of "$R/etc/vpnmanager-test/manifest.json")" = "$manifest_before" ] && ok "idempotent reinstall keeps manifest" || bad "reinstall changed manifest"
[ "$(hash_of "$R/usr/sbin/vpnmand")" = "$payload_before" ] && ok "idempotent reinstall keeps payload" || bad "reinstall changed payload"
[ "$(grep -Fc "$OWNED_CRON_LINE" "$R/etc/crontabs/root")" = 1 ] && ok "reinstall does not duplicate cron" || bad "reinstall duplicated cron"

seed_user_data
printf 'outside\n' > "$T/outside-file"
php_before=$(hash_of "$R/etc/vpnmanager/settings.json")
seed_cron_with_owned
expect "ordinary removal" 0 run_remove
assert_absent /usr/sbin/vpnmand "ordinary removal removes payload"
assert_absent /etc/vpnmanager-test/manifest.json "ordinary removal removes manifest"
assert_absent /usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft "ordinary removal removes firewall include"
[ "$(grep -Fc '# vpnmanager-logrotate' "$R/etc/crontabs/root" || true)" = 0 ] && ok "ordinary removal removes owned logrotate cron" || bad "ordinary removal left logrotate cron"
grep -Fxq "$OWNED_AUTOUPDATE_LINE" "$R/etc/crontabs/root" && ok "ordinary removal preserves subscription autoupdate cron line" || bad "ordinary removal lost autoupdate cron line"
grep -Fq '0 1 * * * /bin/true # keep' "$R/etc/crontabs/root" && ok "ordinary removal keeps unrelated cron" || bad "ordinary removal lost unrelated cron"
grep -Fq "$NEAR_AUTOUPDATE_LINE" "$R/etc/crontabs/root" && ok "ordinary removal keeps near-match cron" || bad "ordinary removal lost near-match cron"
assert_content /etc/vpnmanager/settings.json "seed:settings.json" "ordinary removal preserves settings"
assert_content /etc/vpnmanager/subscriptions.json "seed:subscriptions.json" "ordinary removal preserves subscriptions"
assert_content /etc/vpnmanager/servers.json "seed:servers.json" "ordinary removal preserves servers"
assert_content /etc/vpnmanager/audit.jsonl "seed:audit.jsonl" "ordinary removal preserves audit"
assert_content /etc/vpnmanager/tx/journal.json "seed:tx/journal.json" "ordinary removal preserves persistent transaction journal"
assert_content /etc/vpnmanager/last-good/lg-0123456789abcdef0123456789abcdef.json "legacy-hex" "ordinary removal preserves legacy snapshot"
assert_content /etc/vpnmanager/last-good/ovpnmngr_lg-fedcba9876543210fedcba9876543210.json "new-hex" "ordinary removal preserves Task237 prefixed snapshot"
assert_content /etc/vpnmanager/geodata.json "$GEODATA_REGISTRY_SEED" "ordinary removal preserves GeoData registry"
assert_content /usr/share/xray/ovpnmngr_geoip_system_geoip.dat "geodata:ovpnmngr_geoip_system_geoip.dat" "ordinary removal preserves prefixed GeoIP asset"
assert_content /usr/share/xray/ovpnmngr_geosite_system_geosite.dat "geodata:ovpnmngr_geosite_system_geosite.dat" "ordinary removal preserves prefixed GeoSite asset"
assert_content /usr/share/xray/ovpnmngr_geoip_user_local.dat "geodata:ovpnmngr_geoip_user_local.dat" "ordinary removal preserves user-owned asset"
assert_content /usr/share/xray/geoip.dat "foreign:xray-geoip" "ordinary removal preserves foreign Xray geoip"
assert_content /usr/share/xray/geosite.dat "foreign:xray-geosite" "ordinary removal preserves foreign Xray geosite"
assert_present /usr/share/xray "ordinary removal preserves shared Xray directory"
assert_absent /etc/vpnmanager/geodata "ordinary removal keeps no separate GeoData directory"
assert_content /etc/vpnmanager/xray/config.json "seed:xray/config.json" "ordinary removal preserves xray config"
assert_content /var/log/vpnmanager/xray/error.log.1.gz "log:xray/error.log.1.gz" "ordinary removal preserves rotated log"
assert_content /var/run/vpn-manager/xray.lock "lock:xray.lock" "ordinary removal preserves runtime lock"
[ "$(hash_of "$R/etc/vpnmanager/settings.json")" = "$php_before" ] && ok "ordinary removal data hash unchanged" || bad "ordinary removal changed data hash"
[ "$(hash_of "$R/var/run/fw4.state")" = "$stale_before" ] && ok "ordinary removal leaves /var/run/fw4.state untouched" || bad "ordinary removal changed fw4.state"
[ ! -s "$FW4_LOG" ] && ok "ordinary removal does not invoke firewall reload" || bad "ordinary removal invoked firewall reload"
assert_absent /etc/rc.d/S95vpnmanager "ordinary removal creates no autostart link"
expect "ordinary removal without manifest refuses" 6 run_remove
install_ok "reinstall after ordinary removal"
[ "$(hash_of "$R/etc/vpnmanager/settings.json")" = "$php_before" ] && ok "reinstall preserves existing data" || bad "reinstall changed data"
[ "$(grep -Fxc "$OWNED_AUTOUPDATE_LINE" "$R/etc/crontabs/root" || true)" = 1 ] && ok "reinstall preserves one subscription autoupdate cron line" || bad "reinstall changed autoupdate cron line"

# Full-removal extras: unknown content, both snapshot formats, staging leftovers.
mkdir -p "$R/etc/vpnmanager/unknown-dir" "$R/etc/rc.d"
printf 'nested\n' > "$R/etc/vpnmanager/unknown-dir/nested"
printf 'near\n' > "$R/etc/vpnmanager/last-good/ovpnmngr_lg-123.json"
printf 'upper\n' > "$R/etc/vpnmanager/last-good/ovpnmngr_lg-FEDCBA9876543210FEDCBA9876543210.json"
mkdir -p "$R/etc/vpnmanager/last-good/ovpnmngr_lg-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.json"
printf 'inside\n' > "$R/etc/vpnmanager/last-good/ovpnmngr_lg-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.json/keep"
ln -s "$T/outside-file" "$R/etc/vpnmanager/last-good/ovpnmngr_lg-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb.json"
printf 'tmp\n' > "$R/tmp/vpnmanager/.xray-keep.json"
mkdir -p "$R/tmp/vpnmanager-test/usr/bin"
printf 'staged\n' > "$R/tmp/vpnmanager-test/usr/bin/xray"
printf 'unknown-stage\n' > "$R/tmp/vpnmanager-test/unknown"
printf 'cron-tmp\n' > "$R/etc/crontabs/.vpnmanager-cron.99"

before_no_confirm=$(hash_of "$R/etc/vpnmanager-test/manifest.json")
expect "full removal without confirmation" 7 run_remove --all
[ "$(hash_of "$R/etc/vpnmanager-test/manifest.json")" = "$before_no_confirm" ] && ok "unconfirmed full removal changes nothing" || bad "unconfirmed full removal changed manifest"
expect "--confirm-delete-data requires --all" 2 run_remove --confirm-delete-data
expect "full dry-run" 0 run_remove --all --dry-run
assert_content /etc/vpnmanager/settings.json "seed:settings.json" "full dry-run keeps data"
expect_out "incomplete full removal exits 8 without success" 8 run_remove --all --confirm-delete-data
assert_no_success_output "incomplete full removal does not report success"
[ "$(reload_count)" = 1 ] && ok "incomplete full removal reloaded native firewall once for the owned include" || bad "incomplete full removal reload count wrong: $(reload_count)"
grep -Fxq 'include-absent-at-reload' "$FW4_LOG" && ok "incomplete full removal reloaded only after include removal" || bad "include was present at reload"
assert_content /etc/vpnmanager/unknown-dir/nested "nested" "unknown content kept"
assert_content /tmp/vpnmanager-test/unknown "unknown-stage" "unknown staging kept"
assert_content /etc/vpnmanager/last-good/ovpnmngr_lg-123.json "near" "near-match prefixed snapshot kept"
assert_content /etc/vpnmanager/last-good/ovpnmngr_lg-FEDCBA9876543210FEDCBA9876543210.json "upper" "uppercase prefixed snapshot kept"
assert_present /etc/vpnmanager/last-good/ovpnmngr_lg-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.json "snapshot directory not traversed"
assert_present /etc/vpnmanager/last-good/ovpnmngr_lg-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb.json "snapshot symlink preserved"
[ "$(cat "$T/outside-file")" = outside ] && ok "snapshot symlink target preserved" || bad "snapshot symlink target damaged"
assert_absent /etc/vpnmanager/settings.json "known data removed while unknown remains"
assert_absent /etc/vpnmanager/tx/journal.json "persistent transaction journal removed"
assert_absent /etc/vpnmanager/last-good/lg-0123456789abcdef0123456789abcdef.json "legacy hex snapshot removed"
assert_absent /etc/vpnmanager/last-good/lg-1234567890123456-1767139200.json "legacy decimal snapshot removed"
assert_absent /etc/vpnmanager/last-good/ovpnmngr_lg-fedcba9876543210fedcba9876543210.json "Task237 prefixed hex snapshot removed"
assert_absent /etc/vpnmanager/last-good/ovpnmngr_lg-1767139200-1767139200.json "Task237 prefixed decimal snapshot removed"
assert_present /etc/vpnmanager-test/manifest.json "incomplete full removal keeps manifest"
[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = partial-remove ] && ok "incomplete full removal marks partial-remove" || bad "partial-remove status missing"
grep -Fxq "$OWNED_CRON_LINE" "$R/etc/crontabs/root" && ok "incomplete full removal keeps logrotate cron pending retry" || bad "incomplete cleanup removed logrotate cron early"
grep -Fxq "$OWNED_AUTOUPDATE_LINE" "$R/etc/crontabs/root" && ok "incomplete full removal keeps autoupdate cron pending retry" || bad "incomplete cleanup removed autoupdate cron early"
rm -rf "$R/etc/vpnmanager/unknown-dir" "$R/etc/vpnmanager/last-good/ovpnmngr_lg-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.json"
rm -f "$R/etc/vpnmanager/last-good/ovpnmngr_lg-123.json" "$R/etc/vpnmanager/last-good/ovpnmngr_lg-FEDCBA9876543210FEDCBA9876543210.json" \
	"$R/etc/vpnmanager/last-good/ovpnmngr_lg-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb.json" "$R/tmp/vpnmanager/.xray-keep.json" \
	"$R/tmp/vpnmanager-test/unknown"
expect "full removal retry after unknown removed" 0 run_remove --all --confirm-delete-data
assert_roots_absent "full removal retry"
[ "$(cat "$T/outside-file")" = outside ] && ok "foreign file outside roots preserved" || bad "foreign file outside roots damaged"
[ "$(grep -Fc '# vpnmanager-logrotate' "$R/etc/crontabs/root" || true)" = 0 ] && ok "full removal removes owned logrotate cron" || bad "full removal left logrotate cron"
[ "$(grep -Fxc "$OWNED_AUTOUPDATE_LINE" "$R/etc/crontabs/root" || true)" = 0 ] && ok "full removal removes owned autoupdate cron" || bad "full removal left autoupdate cron"
grep -Fq "$NEAR_AUTOUPDATE_LINE" "$R/etc/crontabs/root" && ok "full removal keeps near-match cron line" || bad "full removal lost near-match cron line"
grep -Fq '0 1 * * * /bin/true # keep' "$R/etc/crontabs/root" && ok "full removal keeps unrelated cron" || bad "full removal lost unrelated cron"
assert_content /etc/crontabs/.vpnmanager-cron.99 "cron-tmp" "cron temporary file preserved"
[ "$(hash_of "$R/var/run/fw4.state")" = "$stale_before" ] && ok "full removal leaves /var/run/fw4.state untouched" || bad "full removal changed fw4.state"
[ "$(reload_count)" = 1 ] && ok "full-removal retry does not reload when include and admission rule are absent" || bad "full-removal retry reloaded unexpectedly: $(reload_count)"
assert_absent /usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft "full removal removes owned firewall include"
expect "repeated full removal is idempotent no-op" 0 run_remove --all --confirm-delete-data
[ "$(reload_count)" = 1 ] && ok "clean full-removal no-op does not reload firewall" || bad "clean full-removal no-op reloaded: $(reload_count)"
[ ! -e "$T/vpnmand-run" ] && ok "vpnmand never executed" || bad "vpnmand executed"
[ ! -e "$T/xray-run" ] && ok "xray never executed" || bad "xray executed"

# ============================================================
# B. Invalid / missing / inconsistent manifests and source refusals
# ============================================================
setup_root
BAD="$T/src-bad-sha"
rm -rf "$BAD"; cp -R "$SRC" "$BAD"
printf 'tampered\n' >> "$BAD/root/etc/logrotate.d/vpnmanager"
SRC_OVERRIDE="$BAD" expect "install refuses source SHA mismatch" 3 run_install
assert_absent /etc/vpnmanager-test/manifest.json "source SHA refusal creates no manifest"
assert_absent /usr/sbin/vpnmand "source SHA refusal installs nothing"
BAD2="$T/src-bad-path"
rm -rf "$BAD2"; cp -R "$SRC" "$BAD2"
sed 's#^/usr/sbin/vpnmand|#/bin/sh|#' "$BAD2/install-manifest.txt" > "$BAD2/m" && mv "$BAD2/m" "$BAD2/install-manifest.txt"
SRC_OVERRIDE="$BAD2" expect "install refuses target outside allowlist" 3 run_install
BAD3="$T/src-bad-build"
rm -rf "$BAD3"; cp -R "$SRC" "$BAD3"
printf 'UNKNOWN_FIELD=x\n' >> "$BAD3/BUILD"
SRC_OVERRIDE="$BAD3" expect "install refuses invalid BUILD" 3 run_install

mkdir -p "$R/usr/sbin"
printf 'foreign\n' > "$R/usr/sbin/vpnmand"
expect "install refuses existing target without manifest" 4 run_install
[ "$(cat "$R/usr/sbin/vpnmand")" = foreign ] && ok "existing target preserved on refusal" || bad "existing target changed"
assert_absent /etc/vpnmanager-test/manifest.json "existing target refusal creates no manifest"
rm -f "$R/usr/sbin/vpnmand"
mkdir -p "$R/etc/vpnmanager-test"
printf 'junk\n' > "$R/etc/vpnmanager-test/junk"
expect "install refuses non-empty manifest dir without manifest" 4 run_install
assert_absent /etc/vpnmanager-test/manifest.json "non-empty manifest dir refused"
rm -rf "$R/etc/vpnmanager-test"

install_ok "manifest refusal baseline"
printf 'broken manifest\n' > "$R/etc/vpnmanager-test/manifest.json"
expect "ordinary removal refuses invalid manifest" 6 run_remove
expect "installer refuses invalid manifest" 6 run_install
assert_present /usr/sbin/vpnmand "invalid manifest refusal keeps payload"
expect "full removal handles unusable manifest with fixed inventory" 0 run_remove --all --confirm-delete-data
assert_roots_absent "unusable manifest full cleanup"

install_ok "inconsistent manifest baseline"
seed_user_data
sed '0,/"state": "installed"/s//"state": "pending"/' "$R/etc/vpnmanager-test/manifest.json" > "$R/etc/vpnmanager-test/m" \
	&& mv "$R/etc/vpnmanager-test/m" "$R/etc/vpnmanager-test/manifest.json"
"$HELPER" validate-manifest "$R/etc/vpnmanager-test/manifest.json" >/dev/null 2>&1 && ok "fixture manifest is schema-valid but inconsistent" || bad "fixture manifest unexpectedly schema-invalid"
before_manifest=$(hash_of "$R/etc/vpnmanager-test/manifest.json")
expect "ordinary removal refuses inconsistent manifest" 6 run_remove
expect "installer refuses inconsistent manifest" 6 run_install
[ "$(hash_of "$R/etc/vpnmanager-test/manifest.json")" = "$before_manifest" ] && ok "inconsistent manifest refusal changes nothing" || bad "inconsistent manifest refusal changed manifest"
expect "full removal handles inconsistent manifest" 0 run_remove --all --confirm-delete-data
assert_roots_absent "inconsistent manifest full cleanup"

# ============================================================
# C. rc.d links, symlink safety, APK/owner conflicts, policy/process checks
# ============================================================
setup_root
if ln -s ../init.d/vpnmanager "$R/etc/rc.d-link" 2>/dev/null && [ -L "$R/etc/rc.d-link" ]; then
	rm -f "$R/etc/rc.d-link"
	SYMLINKS=1
else
	SYMLINKS=0
	blocked "symlink scenarios: test host cannot create symlinks"
fi

if [ "$SYMLINKS" -eq 1 ]; then
	mkdir -p "$R/etc/rc.d"
	ln -s ../init.d/vpnmanager "$R/etc/rc.d/S95vpnmanager"
	expect "install refuses unowned rc.d link" 4 run_install
	[ -L "$R/etc/rc.d/S95vpnmanager" ] && ok "install refusal keeps rc.d link" || bad "install refusal removed rc.d link"
	assert_absent /etc/vpnmanager-test/manifest.json "rc.d refusal creates no manifest"
	rm -f "$R/etc/rc.d/S95vpnmanager"
fi

install_ok "rc.d removal baseline"
if [ "$SYMLINKS" -eq 1 ]; then
	mkdir -p "$R/etc/rc.d"
	ln -s ../init.d/vpnmanager "$R/etc/rc.d/S95vpnmanager"
	expect "removal refuses unowned rc.d link" 4 run_remove --all --confirm-delete-data
	[ -L "$R/etc/rc.d/S95vpnmanager" ] && ok "removal refusal keeps rc.d link" || bad "removal refusal deleted rc.d link"
	assert_present /usr/sbin/vpnmand "removal rc.d refusal keeps payload"
	rm -f "$R/etc/rc.d/S95vpnmanager"
fi
expect "cleanup after rc.d refusal" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after rc.d test"

# Symlink payload parent is refused before mutation; target outside is untouched.
if [ "$SYMLINKS" -eq 1 ]; then
	install_ok "symlink parent baseline"
	mkdir -p "$T/ext-parent"
	printf 'sentinel\n' > "$T/ext-parent/sentinel"
	mv "$R/etc/logrotate.d" "$T/logrotate.d.real"
	ln -s "$T/ext-parent" "$R/etc/logrotate.d"
	expect "ordinary removal refuses symlinked payload parent" 4 run_remove
	[ "$(cat "$T/ext-parent/sentinel")" = sentinel ] && ok "symlink parent target preserved" || bad "symlink parent target damaged"
	assert_present /usr/sbin/vpnmand "symlink parent refusal keeps payload"
	assert_present /etc/vpnmanager-test/manifest.json "symlink parent refusal keeps manifest"
	rm -f "$R/etc/logrotate.d"
	mv "$T/logrotate.d.real" "$R/etc/logrotate.d"
	expect "cleanup after symlink parent refusal" 0 run_remove --all --confirm-delete-data
	assert_roots_absent "after symlink parent test"
fi

# APK ownership and non-root ownership refusals preserve everything.
install_ok "ownership baseline"
seed_user_data
set +e
VPNM_TEST_APK_OWNED=/etc/vpnmanager/audit.jsonl run_remove --all --confirm-delete-data >/dev/null 2>&1
rc=$?
set -e
[ "$rc" -eq 4 ] && ok "full removal refuses APK-owned known data file" || bad "APK-owned known data test (got $rc)"
assert_content /etc/vpnmanager/settings.json "seed:settings.json" "APK refusal keeps all user data"
assert_present /etc/vpnmanager-test/manifest.json "APK refusal keeps manifest"
set +e
VPNM_TEST_APK_UNKNOWN=/etc/vpnmanager/settings.json run_remove --all --confirm-delete-data >/dev/null 2>&1
rc=$?
set -e
[ "$rc" -eq 4 ] && ok "full removal refuses unknown APK ownership" || bad "unknown APK ownership test (got $rc)"
set +e
VPNM_TEST_ROOT_UID=1000 run_remove --all --confirm-delete-data >/dev/null 2>&1
rc=$?
set -e
[ "$rc" -eq 4 ] && ok "full removal refuses non-root-owned managed root" || bad "non-root owner test (got $rc)"
assert_content /etc/vpnmanager/audit.jsonl "seed:audit.jsonl" "owner/APK refusals keep data"
expect "cleanup after ownership refusals" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after ownership tests"

# Process and lock checks.
install_ok "process baseline"
seed_user_data
set +e
STUB_PIDOF=vpnmand run_install >/dev/null 2>&1
rc=$?
set -e
[ "$rc" -eq 5 ] && ok "installer refuses running vpnmand" || bad "installer running vpnmand test (got $rc)"
# Installer above exited before preflight because same build is already installed? It checks process before no-op, so 5 expected.
set +e
STUB_PIDOF=xray run_remove >/dev/null 2>&1
rc=$?
set -e
[ "$rc" -eq 5 ] && ok "ordinary removal refuses live Xray" || bad "live Xray test (got $rc)"
[ "$(cat "$R/etc/vpnmanager/settings.json")" = "seed:settings.json" ] && ok "process refusal keeps user data" || bad "process refusal changed data"
mkdir -p "$R/var/run/vpn-manager"
STUB_FLOCK=held expect "ordinary removal refuses held Xray lock" 5 run_remove
STUB_PIDOF=error expect "ordinary removal refuses unknown process state" 5 run_remove
set +e
STUB_PIDOF=vpnmand run_remove --all --confirm-delete-data >/dev/null 2>&1
rc=$?
set -e
[ "$rc" -eq 0 ] || [ "$rc" -eq 5 ] && ok "full removal records stop/process refusal path" || bad "full removal process path (got $rc)"
# Restore clean state for policy tests.
run_remove --all --confirm-delete-data >/dev/null 2>&1 || true
rm -rf "$R/etc/vpnmanager" "$R/etc/vpnmanager-test" "$R/tmp/vpnmanager" "$R/tmp/vpnmanager-test" "$R/var/log/vpnmanager" "$R/var/run/vpn-manager"
for p in usr/bin/xray usr/sbin/vpnmand usr/libexec/vpnmanager/vpmtestctl etc/init.d/vpnmanager etc/logrotate.d/vpnmanager \
	usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft usr/share/vpnmanager/defaults/settings.json \
	lib/upgrade/keep.d/vpnmanager usr/share/rpcd/acl.d/luci-app-vpnmanager.json usr/share/luci/menu.d/luci-app-vpnmanager.json \
	www/luci-static/resources/view/vpnmanager/overview.js www/luci-static/resources/view/vpnmanager/profiles.js \
	www/luci-static/resources/view/vpnmanager/subscriptions.js www/luci-static/resources/view/vpnmanager/server.js \
	www/luci-static/resources/view/vpnmanager/devices.js www/luci-static/resources/view/vpnmanager/logs.js \
	www/luci-static/resources/view/vpnmanager/datetime.js; do rm -f "$R/$p"; done
seed_cron_with_owned
rm -f "$R/tmp/vpm-fw4-admission"

# Native JSON policy inspection with stubs and host-built jsonfilter.
JSONFILTER_BIN=${VPNM_TEST_JSONFILTER:-$(command -v jsonfilter 2>/dev/null || true)}
if [ -z "$JSONFILTER_BIN" ] || [ ! -x "$JSONFILTER_BIN" ]; then
	echo "jsonfilter is required for policy lifecycle tests (set VPNM_TEST_JSONFILTER or add jsonfilter to PATH)" >&2
	exit 1
fi
PBIN="$T/policy-bin"; NO_JSON_BIN="$T/policy-bin-no-json"
mkdir -p "$PBIN" "$NO_JSON_BIN"
cat > "$PBIN/nft" <<'STUB'
#!/bin/sh
printf '%s\n' "$*" >> "${NFT_STUB_LOG:-/dev/null}"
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
			marker)
				if [ -e "${VPNM_TEST_ROOT:-}/tmp/vpm-fw4-admission" ]; then
					printf '%s\n' '{"nftables":[{"chain":{"family":"inet","table":"fw4","name":"input","handle":10}},{"rule":{"family":"inet","table":"fw4","chain":"input","handle":6,"comment":"vpnmanager:tproxy-input","expr":[{"accept":null}]}}]}'
				else
					printf '%s\n' '{"nftables":[{"chain":{"family":"inet","table":"fw4","name":"input","handle":10}},{"rule":{"family":"inet","table":"fw4","chain":"input","handle":5,"comment":"foreign:x","expr":[{"accept":null}]}}]}'
				fi ;;
			post-unknown)
				if [ -e "${VPNM_TEST_ROOT:-}/tmp/vpm-fw4-reloaded" ]; then
					printf '%s\n' '{"nftables":['
				else
					printf '%s\n' '{"nftables":[{"chain":{"family":"inet","table":"fw4","name":"input","handle":10}},{"rule":{"family":"inet","table":"fw4","chain":"input","handle":5,"comment":"foreign:x","expr":[{"accept":null}]}}]}'
				fi ;;
			foreign) printf '%s\n' '{"nftables":[{"chain":{"family":"inet","table":"fw4","name":"input","handle":10,"comment":"vpnmanager:tproxy-input"}},{"rule":{"family":"inet","table":"fw4","chain":"input","handle":5,"comment":"foreign:text","expr":[{"log":{"prefix":"vpnmanager:tproxy-input"}},{"accept":null}]}}]}' ;;
			absent) printf '%s\n' '{"nftables":[{"chain":{"family":"inet","table":"fw4","name":"input","handle":10}},{"rule":{"family":"inet","table":"fw4","chain":"input","handle":5,"comment":"foreign:x","expr":[{"accept":null}]}}]}' ;;
			empty) echo '{"nftables":[]}' ;;
			shape) echo '{"nftables":[{"rule":"bad"}]}' ;;
			malformed) printf '{"nftables":[' ;;
			fail) exit 1 ;;
			*) exit 2 ;;
		esac ;;
	*) printf 'unexpected nft args: %s\n' "$*" >&2; exit 2 ;;
esac
STUB
cat > "$PBIN/ip" <<'STUB'
#!/bin/sh
case "$*" in
	"-j -4 rule show")
		case "${STUB_IP_RULE:-absent}" in
			present) printf '%s\n' '[{"priority":0,"src":"all","table":"local"},{"priority":1000,"src":"all","fwmark":"0x1000","table":"1000","extra":"ignored"},{"priority":32766,"src":"all","table":"main"}]' ;;
			foreign) printf '%s\n' '[{"priority":0,"src":"all","table":"local"},{"priority":32764,"table":200,"unrelated":{"nested":true}},{"priority":32766,"src":"all","table":"main"}]' ;;
			absent) printf '%s\n' '[{"priority":0,"src":"all","table":"local"},{"priority":32766,"src":"all","table":"main"}]' ;;
			empty) echo '[]' ;;
			malformed) printf '[{"priority":0,' ;;
			fail) exit 1 ;;
			*) exit 2 ;;
		esac ;;
	"-j -4 route show table all")
		case "${STUB_IP_ROUTE:-absent}" in
			present) printf '%s\n' '[{"dst":"default","dev":"eth0"},{"type":"local","dst":"default","dev":"lo","table":"1000","scope":"host"}]' ;;
			foreign) printf '%s\n' '[{"dst":"default","gateway":"10.0.0.1","dev":"eth0","metric":100,"unrelated":{"nested":true}},{"dst":"127.0.0.1","dev":"lo","table":"local"}]' ;;
			absent) printf '%s\n' '[{"dst":"default","dev":"eth0"},{"dst":"127.0.0.1","dev":"lo","table":"local"}]' ;;
			empty) echo '[]' ;;
			malformed) printf '[{"dst":"default",' ;;
			fail) exit 1 ;;
			*) exit 2 ;;
		esac ;;
	*) printf 'unexpected ip args: %s\n' "$*" >&2; exit 2 ;;
esac
STUB
cp "$PBIN/nft" "$NO_JSON_BIN/nft"; cp "$PBIN/ip" "$NO_JSON_BIN/ip"
cp "$JSONFILTER_BIN" "$PBIN/jsonfilter"
chmod 0755 "$PBIN/nft" "$PBIN/ip" "$PBIN/jsonfilter" "$NO_JSON_BIN/nft" "$NO_JSON_BIN/ip"

run_policy_install() { _bin=$1; _nt=$2; _fw=$3; _ir=$4; _rt=$5; shift 5; PBIN="$_bin" STUB_NFT_TABLES="$_nt" STUB_FW4_ADMISSION="$_fw" STUB_IP_RULE="$_ir" STUB_IP_ROUTE="$_rt" run_install "$@"; }
run_policy_remove() { _bin=$1; _nt=$2; _fw=$3; _ir=$4; _rt=$5; shift 5; PBIN="$_bin" STUB_NFT_TABLES="$_nt" STUB_FW4_ADMISSION="$_fw" STUB_IP_RULE="$_ir" STUB_IP_ROUTE="$_rt" run_remove "$@"; }

expect "install accepts empty policy collections" 0 run_policy_install "$PBIN" empty empty empty empty
run_policy_remove "$PBIN" absent absent absent absent --all --confirm-delete-data >/dev/null 2>&1 || true
expect "install accepts foreign policy entries" 0 run_policy_install "$PBIN" foreign foreign foreign foreign
run_policy_remove "$PBIN" absent absent absent absent --all --confirm-delete-data >/dev/null 2>&1 || true
expect "install refuses residual nft table" 8 run_policy_install "$PBIN" present absent absent absent
assert_absent /etc/vpnmanager-test/manifest.json "policy residual refusal creates no manifest"
expect "install refuses loaded admission rule" 8 run_policy_install "$PBIN" absent present absent absent
expect "install refuses residual ip rule" 8 run_policy_install "$PBIN" absent absent present absent
expect "install refuses residual route" 8 run_policy_install "$PBIN" absent absent absent present
expect "install refuses malformed nft JSON" 8 run_policy_install "$PBIN" malformed absent absent absent
expect "install refuses missing jsonfilter" 8 run_policy_install "$NO_JSON_BIN" absent absent absent absent
PBIN="$PBIN" expect "policy clean install baseline" 0 run_install
seed_user_data
expect "ordinary removal refuses loaded admission rule" 8 run_policy_remove "$PBIN" absent present absent absent
assert_present /usr/sbin/vpnmand "admission refusal keeps payload"
assert_present /etc/vpnmanager-test/manifest.json "admission refusal keeps manifest"
expect "ordinary removal refuses malformed admission JSON" 8 run_policy_remove "$PBIN" absent malformed absent absent
expect "ordinary removal refuses residual nft table" 8 run_policy_remove "$PBIN" present absent absent absent --all --confirm-delete-data
expect "full removal succeeds with policy clean" 0 run_policy_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
assert_roots_absent "policy cleanup"

# ============================================================
# C2. Full-removal firewall admission cleanup (Task 247)
# ============================================================
firewall_case_install() {
	_fw_case_name="$1"
	setup_root
	expect "$_fw_case_name: install" 0 run_policy_install "$PBIN" absent absent absent absent
	[ ! -s "$FW4_LOG" ] && ok "$_fw_case_name: install does not invoke firewall reload" || bad "$_fw_case_name: install invoked firewall reload"
	seed_user_data
	: > "$FW4_LOG"
	: > "$NFT_LOG"
}

# Scenario 1: owned include present, owned admission rule absent.
firewall_case_install "firewall include-only case"
expect "full removal reloads for include present with admission absent" 0 \
	run_policy_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
assert_absent /usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft "include-only: owned include removed"
[ "$(reload_count)" = 1 ] && ok "include-only: native firewall reload called once" || bad "include-only: reload count wrong: $(reload_count)"
grep -Fxq 'include-absent-at-reload' "$FW4_LOG" && ok "include-only: reload ran after include removal" || bad "include-only: include present at reload"
case "$out" in
	*"native firewall reloaded; owned admission rule verified absent"*) ok "include-only: post-reload absence verified" ;;
	*) bad "include-only: post-reload verification message missing" ;;
esac
assert_roots_absent "include-only: full cleanup"

# Scenario 2: admission rule active; reload clears the simulated effect.
firewall_case_install "firewall active-admission case"
: > "$R/tmp/vpm-fw4-admission"
expect "full removal reloads and verifies an active admission rule" 0 \
	run_policy_remove "$PBIN" absent marker absent absent --all --confirm-delete-data
[ "$(reload_count)" = 1 ] && ok "active admission: native firewall reload called once" || bad "active admission: reload count wrong: $(reload_count)"
grep -Fxq 'include-absent-at-reload' "$FW4_LOG" && ok "active admission: reload ran after include removal" || bad "active admission: include present at reload"
[ ! -e "$R/tmp/vpm-fw4-admission" ] && ok "active admission: reload cleared the simulated rule" || bad "active admission: reload did not clear rule"
assert_roots_absent "active admission: full cleanup"

# Scenario 3: include and admission rule already absent; no reload.
firewall_case_install "firewall already-clean case"
rm -f "$R/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft"
expect "full removal skips reload when include and admission rule are absent" 0 \
	run_policy_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
[ ! -s "$FW4_LOG" ] && ok "already-clean: no native firewall reload" || bad "already-clean: reload invoked"
case "$out" in
	*"owned include and admission rule are absent; native firewall reload not needed"*) ok "already-clean: clean inspection recorded" ;;
	*) bad "already-clean: clean inspection message missing" ;;
esac
assert_roots_absent "already-clean: full cleanup"

# Scenario 4: native reload command missing; recovery information stays.
firewall_case_install "firewall reload-missing case"
rm -f "$R/etc/init.d/firewall"
expect_out "full removal fails safely when native firewall reload is unavailable" 8 \
	run_policy_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
assert_no_success_output "reload missing: no success reported"
assert_present /etc/vpnmanager-test/manifest.json "reload missing: manifest preserved"
[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = partial-remove ] && ok "reload missing: manifest marked partial-remove" || bad "reload missing: status not partial-remove"
assert_present /usr/libexec/vpnmanager/vpmtestctl "reload missing: manifest helper preserved"
assert_content /etc/vpnmanager/settings.json "seed:settings.json" "reload missing: user data preserved"
assert_absent /usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft "reload missing: owned include removed before reload attempt"
[ ! -s "$FW4_LOG" ] && ok "reload missing: reload did not execute" || bad "reload missing: reload log not empty"
write_firewall_stub
expect "full removal retry completes after reload command is restored" 0 \
	run_policy_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
assert_roots_absent "reload missing: retry cleanup"

# Scenarios 5 and 7: reload fails, recovery preserved, retry reloads and completes.
firewall_case_install "firewall reload-failure case"
: > "$R/tmp/vpm-fw4-admission"
cat > "$R/etc/init.d/firewall" <<'EOF'
#!/bin/sh
printf 'firewall:%s\n' "$*" >> "${FW4_STUB_LOG:-/dev/null}"
exit 1
EOF
chmod 0755 "$R/etc/init.d/firewall"
expect_out "full removal returns incomplete cleanup when native firewall reload fails" 8 \
	run_policy_remove "$PBIN" absent marker absent absent --all --confirm-delete-data
assert_no_success_output "reload failure: no success reported"
[ "$(reload_count)" = 1 ] && ok "reload failure: reload was attempted once" || bad "reload failure: reload attempt count wrong: $(reload_count)"
assert_present /etc/vpnmanager-test/manifest.json "reload failure: manifest preserved"
[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = partial-remove ] && ok "reload failure: manifest marked partial-remove" || bad "reload failure: status not partial-remove"
assert_present /usr/libexec/vpnmanager/vpmtestctl "reload failure: manifest helper preserved"
assert_content /etc/vpnmanager/settings.json "seed:settings.json" "reload failure: user data preserved"
assert_absent /usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft "reload failure: owned include removed before reload"
[ -e "$R/tmp/vpm-fw4-admission" ] && ok "reload failure: active admission effect remains for retry" || bad "reload failure: admission marker lost"
write_firewall_stub
: > "$FW4_LOG"
expect "full removal retry after failed reload reloads and completes" 0 \
	run_policy_remove "$PBIN" absent marker absent absent --all --confirm-delete-data
[ "$(reload_count)" = 1 ] && ok "reload retry: successful reload called once" || bad "reload retry: reload count wrong: $(reload_count)"
grep -Fxq 'include-absent-at-reload' "$FW4_LOG" && ok "reload retry: reload ran after include removal" || bad "reload retry: include present at reload"
[ ! -e "$R/tmp/vpm-fw4-admission" ] && ok "reload retry: admission rule cleared" || bad "reload retry: admission marker remains"
assert_roots_absent "reload retry: cleanup completed"

# Scenario 6: reload succeeds, post-reload inspection is UNKNOWN; retry checks state.
firewall_case_install "firewall post-reload-unknown case"
expect_out "full removal does not report success when post-reload inspection is UNKNOWN" 8 \
	run_policy_remove "$PBIN" absent post-unknown absent absent --all --confirm-delete-data
assert_no_success_output "post-reload UNKNOWN: no success reported"
[ "$(reload_count)" = 1 ] && ok "post-reload UNKNOWN: reload succeeded once" || bad "post-reload UNKNOWN: reload count wrong: $(reload_count)"
[ -e "$R/tmp/vpm-fw4-reloaded" ] && ok "post-reload UNKNOWN: reload effect recorded" || bad "post-reload UNKNOWN: reload marker missing"
assert_present /etc/vpnmanager-test/manifest.json "post-reload UNKNOWN: manifest preserved"
[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = partial-remove ] && ok "post-reload UNKNOWN: manifest marked partial-remove" || bad "post-reload UNKNOWN: status not partial-remove"
assert_present /usr/libexec/vpnmanager/vpmtestctl "post-reload UNKNOWN: manifest helper preserved"
assert_content /etc/vpnmanager/settings.json "seed:settings.json" "post-reload UNKNOWN: user data preserved"
assert_absent /usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft "post-reload UNKNOWN: owned include removed"
rm -f "$R/tmp/vpm-fw4-reloaded"
: > "$FW4_LOG"
expect "full removal retry after post-reload UNKNOWN proves clean state without reload" 0 \
	run_policy_remove "$PBIN" absent post-unknown absent absent --all --confirm-delete-data
[ ! -s "$FW4_LOG" ] && ok "post-reload UNKNOWN retry: no extra reload when state is proven clean" || bad "post-reload UNKNOWN retry: unexpected reload"
assert_roots_absent "post-reload UNKNOWN retry: cleanup completed"

# Scenario 10: unrelated firewall rules and shared configuration stay untouched.
setup_root
mkdir -p "$R/usr/share/nftables.d/chain-pre/input" "$R/etc/config"
printf 'foreign nft rule\n' > "$R/usr/share/nftables.d/chain-pre/input/10-foreign.nft"
printf 'shared firewall config\n' > "$R/etc/config/firewall"
expect "firewall isolation: install baseline" 0 run_policy_install "$PBIN" absent absent absent absent
[ ! -s "$FW4_LOG" ] && ok "firewall isolation: install does not invoke firewall reload" || bad "firewall isolation: install invoked firewall reload"
seed_user_data
foreign_before=$(hash_of "$R/usr/share/nftables.d/chain-pre/input/10-foreign.nft")
shared_before=$(hash_of "$R/etc/config/firewall")
state_before=$(hash_of "$R/var/run/fw4.state")
: > "$FW4_LOG"
: > "$NFT_LOG"
expect "full removal with unrelated firewall content succeeds" 0 \
	run_policy_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
assert_absent /usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft "firewall isolation: owned include removed"
[ "$(hash_of "$R/usr/share/nftables.d/chain-pre/input/10-foreign.nft")" = "$foreign_before" ] && ok "firewall isolation: unrelated nft include unchanged" || bad "firewall isolation: unrelated nft include changed"
[ "$(hash_of "$R/etc/config/firewall")" = "$shared_before" ] && ok "firewall isolation: shared firewall config unchanged" || bad "firewall isolation: shared firewall config changed"
[ "$(hash_of "$R/var/run/fw4.state")" = "$state_before" ] && ok "firewall isolation: shared fw4.state unchanged" || bad "firewall isolation: shared fw4.state changed"
[ "$(reload_count)" = 1 ] && ok "firewall isolation: native firewall reload called once" || bad "firewall isolation: reload count wrong: $(reload_count)"
grep -Fxq 'include-absent-at-reload' "$FW4_LOG" && ok "firewall isolation: reload ran after include removal" || bad "firewall isolation: include present at reload"
if [ -s "$NFT_LOG" ] && ! grep -Ev '^(-j list tables|-j list chain inet fw4 input)$' "$NFT_LOG" >/dev/null; then
	ok "firewall isolation: nft used only for read-only inspection"
else
	bad "firewall isolation: unexpected nft operation"
fi
assert_roots_absent "firewall isolation: full cleanup"
PBIN=""

# ============================================================
# C3. OpenWrt relative /var -> tmp symlink handling (Task 250)
# ============================================================
PBIN="$T/policy-bin"
expect "symlink allowlist: relative /var -> tmp accepted" 0 \
	sh -c '. tools/lib/common.sh; system_symlink_allowed "$1" "$2"' _ /var tmp
expect "symlink allowlist: absolute /var -> /tmp accepted" 0 \
	sh -c '. tools/lib/common.sh; system_symlink_allowed "$1" "$2"' _ /var /tmp
expect "symlink allowlist: absolute /var/run -> /tmp/run accepted" 0 \
	sh -c '. tools/lib/common.sh; system_symlink_allowed "$1" "$2"' _ /var/run /tmp/run
expect "symlink allowlist: arbitrary relative /var target rejected" 1 \
	sh -c '. tools/lib/common.sh; system_symlink_allowed "$1" "$2"' _ /var etc
expect "symlink allowlist: traversal target rejected" 1 \
	sh -c '. tools/lib/common.sh; system_symlink_allowed "$1" "$2"' _ /var tmp/../etc
expect "symlink allowlist: relative /var/run target rejected" 1 \
	sh -c '. tools/lib/common.sh; system_symlink_allowed "$1" "$2"' _ /var/run tmp/run
expect "symlink allowlist: unrelated system link rejected" 1 \
	sh -c '. tools/lib/common.sh; system_symlink_allowed "$1" "$2"' _ /etc /tmp

setup_root
rm -rf "$R/var"
mkdir -p "$R/tmp/run"
ln -s tmp "$R/var"
printf 'stale include reference to /usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft\n' > "$R/tmp/run/fw4.state"
state_before=$(hash_of "$R/tmp/run/fw4.state")
printf 'sentinel\n' > "$T/relative-var-sentinel"
expect "relative /var: known log parent safety passes" 0 \
	sh -c 'export VPNM_TEST_ROOT="$1"; . tools/lib/common.sh; path_parents_safe "$2"' _ "$R" /var/log/vpnmanager/vpnmanager.log
expect "relative /var: known runtime parent safety passes" 0 \
	sh -c 'export VPNM_TEST_ROOT="$1"; . tools/lib/common.sh; path_parents_safe "$2"' _ "$R" /var/run/vpn-manager/xray.lock
expect "relative /var: install" 0 run_policy_install "$PBIN" absent absent absent absent
seed_user_data
assert_content /var/log/vpnmanager/vpnmanager.log "log:vpnmanager.log" "relative /var: known log present after seed"
expect "relative /var: full-removal dry-run accepted" 0 \
	run_policy_remove "$PBIN" absent absent absent absent --all --dry-run
case "$out" in
	*"  /var/log/vpnmanager/vpnmanager.log"*) ok "relative /var: dry-run includes known log" ;;
	*) bad "relative /var: dry-run missing known log" ;;
esac
assert_content /var/log/vpnmanager/vpnmanager.log "log:vpnmanager.log" "relative /var: dry-run keeps known log"
set +e
VPNM_TEST_APK_OWNED=/var/log/vpnmanager/vpnmanager.log run_policy_remove "$PBIN" absent absent absent absent --all --confirm-delete-data >/dev/null 2>&1
rc=$?
set -e
[ "$rc" -eq 4 ] && ok "relative /var: APK-owned known log refused" || bad "relative /var: APK-owned known log test (got $rc)"
assert_content /var/log/vpnmanager/vpnmanager.log "log:vpnmanager.log" "relative /var: APK refusal keeps known log"
assert_content /etc/vpnmanager/settings.json "seed:settings.json" "relative /var: APK refusal keeps user data"
set +e
VPNM_TEST_APK_UNKNOWN=/var/log/vpnmanager/vpnmanager.log run_policy_remove "$PBIN" absent absent absent absent --all --confirm-delete-data >/dev/null 2>&1
rc=$?
set -e
[ "$rc" -eq 4 ] && ok "relative /var: unknown APK ownership of known log refused" || bad "relative /var: unknown APK log test (got $rc)"
mv "$R/tmp/log/vpnmanager/vpnmanager.log" "$T/relative-var-log.orig"
ln -s "$T/relative-var-sentinel" "$R/tmp/log/vpnmanager/vpnmanager.log"
expect "relative /var: symlink final component rejected" 4 \
	run_policy_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
assert_content /etc/vpnmanager/settings.json "seed:settings.json" "relative /var: symlink log refusal keeps user data"
[ "$(cat "$T/relative-var-sentinel")" = sentinel ] && ok "relative /var: symlink log target sentinel unchanged" || bad "relative /var: symlink log target damaged"
rm -f "$R/tmp/log/vpnmanager/vpnmanager.log"
mv "$T/relative-var-log.orig" "$R/tmp/log/vpnmanager/vpnmanager.log"

# Arbitrary /var target is refused before any destructive mutation.
rm -f "$R/var"
ln -s etc "$R/var"
mkdir -p "$R/etc/log/vpnmanager"
printf 'foreign-var-log\n' > "$R/etc/log/vpnmanager/vpnmanager.log"
printf 'sentinel\n' > "$R/etc/log/vpnmanager/sentinel"
sentinel_before=$(hash_of "$R/etc/log/vpnmanager/sentinel")
expect "relative /var: arbitrary target refused before mutation" 4 \
	run_policy_remove "$PBIN" absent absent absent absent --all --confirm-delete-data
[ "$(hash_of "$R/etc/log/vpnmanager/sentinel")" = "$sentinel_before" ] && ok "relative /var: sentinel outside allowed root unchanged" || bad "relative /var: sentinel changed"
assert_content /etc/vpnmanager/settings.json "seed:settings.json" "relative /var: refused cleanup keeps user data"
assert_present /usr/sbin/vpnmand "relative /var: refused cleanup keeps payload"
assert_present /etc/vpnmanager-test/manifest.json "relative /var: refused cleanup keeps manifest"
rm -rf "$R/etc/log"
rm -f "$R/var"
ln -s tmp "$R/var"

# Confirmed full removal with the standard relative mapping completes.
: > "$R/tmp/vpm-fw4-admission"
seed_cron_with_owned
: > "$FW4_LOG"
: > "$NFT_LOG"
expect "relative /var: confirmed full removal completes" 0 \
	run_policy_remove "$PBIN" absent marker absent absent --all --confirm-delete-data
assert_roots_absent "relative /var: full cleanup"
assert_absent /usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft "relative /var: owned include removed"
assert_absent /var/log/vpnmanager/vpnmanager.log "relative /var: known log removed"
[ ! -e "$R/tmp/vpm-fw4-admission" ] && ok "relative /var: admission rule cleared by reload" || bad "relative /var: admission marker remains"
[ "$(reload_count)" = 1 ] && ok "relative /var: native firewall reload called once" || bad "relative /var: reload count wrong: $(reload_count)"
grep -Fxq 'include-absent-at-reload' "$FW4_LOG" && ok "relative /var: reload ran after include removal" || bad "relative /var: include present at reload"
case "$out" in
	*"firewall: native firewall reloaded; owned admission rule verified absent"*) ok "relative /var: post-reload absence verified" ;;
	*) bad "relative /var: post-reload verification message missing" ;;
esac
[ "$(hash_of "$R/tmp/run/fw4.state")" = "$state_before" ] && ok "relative /var: fw4.state unchanged" || bad "relative /var: fw4.state changed"
[ "$(cat "$T/relative-var-sentinel")" = sentinel ] && ok "relative /var: outside sentinel unchanged after cleanup" || bad "relative /var: outside sentinel damaged"
[ "$(grep -Fc '# vpnmanager-logrotate' "$R/etc/crontabs/root" || true)" = 0 ] && ok "relative /var: owned cron removed" || bad "relative /var: owned cron remains"
grep -Fq '0 1 * * * /bin/true # keep' "$R/etc/crontabs/root" && ok "relative /var: unrelated cron preserved" || bad "relative /var: unrelated cron lost"
PBIN=""

# ============================================================
# C4. GeoData in shared /usr/share/xray in Test Build lifecycle (Task 256-R1)
# ============================================================
setup_root
expect "geodata: dry-run install" 0 run_install --dry-run
case "$out" in
	*"GeoData: existing /etc/vpnmanager/geodata.json and /usr/share/xray/ contents are preserved"*) ok "geodata: dry-run indicates preservation" ;;
	*) bad "geodata: dry-run preservation message missing" ;;
esac
assert_absent /etc/vpnmanager/geodata.json "geodata: dry-run creates no registry"
assert_absent /etc/vpnmanager/geodata "geodata: dry-run creates no separate GeoData directory"
install_ok "geodata baseline"
seed_user_data
reg_hash=$(hash_of "$R/etc/vpnmanager/geodata.json")
geoip_hash=$(hash_of "$R/usr/share/xray/ovpnmngr_geoip_system_geoip.dat")
geosite_hash=$(hash_of "$R/usr/share/xray/ovpnmngr_geosite_system_geosite.dat")
user_hash=$(hash_of "$R/usr/share/xray/ovpnmngr_geoip_user_local.dat")
xray_geoip_hash=$(hash_of "$R/usr/share/xray/geoip.dat")
xray_geosite_hash=$(hash_of "$R/usr/share/xray/geosite.dat")
expect "geodata: dry-run reinstall" 0 run_install --dry-run
case "$out" in
	*"GeoData: existing /etc/vpnmanager/geodata.json and /usr/share/xray/ contents are preserved"*) ok "geodata: reinstall dry-run indicates preservation" ;;
	*) bad "geodata: reinstall dry-run preservation message missing" ;;
esac
[ "$(hash_of "$R/etc/vpnmanager/geodata.json")" = "$reg_hash" ] && ok "geodata: dry-run reinstall keeps registry" || bad "geodata: dry-run reinstall changed registry"
expect "geodata: same-build reinstall" 0 run_install
[ "$(hash_of "$R/etc/vpnmanager/geodata.json")" = "$reg_hash" ] && ok "geodata: reinstall keeps registry" || bad "geodata: reinstall changed registry"
[ "$(hash_of "$R/usr/share/xray/ovpnmngr_geoip_system_geoip.dat")" = "$geoip_hash" ] && ok "geodata: reinstall keeps prefixed GeoIP asset" || bad "geodata: reinstall changed prefixed GeoIP asset"
[ "$(hash_of "$R/usr/share/xray/ovpnmngr_geosite_system_geosite.dat")" = "$geosite_hash" ] && ok "geodata: reinstall keeps prefixed GeoSite asset" || bad "geodata: reinstall changed prefixed GeoSite asset"
[ "$(hash_of "$R/usr/share/xray/ovpnmngr_geoip_user_local.dat")" = "$user_hash" ] && ok "geodata: reinstall keeps user-owned asset" || bad "geodata: reinstall changed user-owned asset"
[ "$(hash_of "$R/usr/share/xray/geoip.dat")" = "$xray_geoip_hash" ] && ok "geodata: reinstall keeps foreign Xray geoip" || bad "geodata: reinstall changed foreign Xray geoip"
[ "$(hash_of "$R/usr/share/xray/geosite.dat")" = "$xray_geosite_hash" ] && ok "geodata: reinstall keeps foreign Xray geosite" || bad "geodata: reinstall changed foreign Xray geosite"
assert_absent /etc/vpnmanager/geodata "geodata: reinstall does not create separate GeoData directory"
if "$HELPER" files "$R/etc/vpnmanager-test/manifest.json" | grep -q 'geodata'; then bad "geodata: assets must not be part of payload manifest"; else ok "geodata: assets are not in payload manifest"; fi
expect "geodata: ordinary removal" 0 run_remove
[ "$(hash_of "$R/etc/vpnmanager/geodata.json")" = "$reg_hash" ] && ok "geodata: ordinary removal preserves registry" || bad "geodata: ordinary removal changed registry"
[ "$(hash_of "$R/usr/share/xray/ovpnmngr_geoip_system_geoip.dat")" = "$geoip_hash" ] && ok "geodata: ordinary removal preserves prefixed GeoIP" || bad "geodata: ordinary removal changed prefixed GeoIP"
[ "$(hash_of "$R/usr/share/xray/ovpnmngr_geosite_system_geosite.dat")" = "$geosite_hash" ] && ok "geodata: ordinary removal preserves prefixed GeoSite" || bad "geodata: ordinary removal changed prefixed GeoSite"
[ "$(hash_of "$R/usr/share/xray/ovpnmngr_geoip_user_local.dat")" = "$user_hash" ] && ok "geodata: ordinary removal preserves user-owned asset" || bad "geodata: ordinary removal changed user-owned asset"
[ "$(hash_of "$R/usr/share/xray/geoip.dat")" = "$xray_geoip_hash" ] && ok "geodata: ordinary removal preserves foreign Xray geoip" || bad "geodata: ordinary removal changed foreign Xray geoip"
[ "$(hash_of "$R/usr/share/xray/geosite.dat")" = "$xray_geosite_hash" ] && ok "geodata: ordinary removal preserves foreign Xray geosite" || bad "geodata: ordinary removal changed foreign Xray geosite"
assert_present /usr/share/xray "geodata: ordinary removal preserves shared Xray directory"
assert_absent /etc/vpnmanager/geodata "geodata: ordinary removal does not create separate GeoData directory"
install_ok "geodata reinstall after ordinary removal"
printf 'unknown:xray\n' > "$R/usr/share/xray/unknown.dat"
printf 'near-prefix\n' > "$R/usr/share/xray/ovpnmngr_geoip_bad.name.dat"
printf 'prefixed-unknown\n' > "$R/usr/share/xray/ovpnmngr_unknown.dat"
printf 'shared:xray\n' > "$R/usr/share/xray/foreign.dat"
rm -f "$R/usr/share/xray/geosite.dat"
printf 'foreign-link-target\n' > "$T/xray-foreign-target"
foreign_target_hash=$(hash_of "$T/xray-foreign-target")
ln -s "$T/xray-foreign-target" "$R/usr/share/xray/geosite.dat"
expect "geodata: full dry-run" 0 run_remove --all --dry-run
case "$out" in
	*"/etc/vpnmanager/geodata.json"*) ok "geodata: full dry-run lists registry" ;;
	*) bad "geodata: full dry-run missing registry" ;;
esac
case "$out" in
	*"/usr/share/xray/ovpnmngr_geoip_system_geoip.dat"*) ok "geodata: full dry-run lists prefixed asset" ;;
	*) bad "geodata: full dry-run missing prefixed asset" ;;
esac
case "$out" in
	*"/usr/share/xray/ovpnmngr_geoip_user_local.dat"*) ok "geodata: full dry-run lists user-owned asset" ;;
	*) bad "geodata: full dry-run missing user-owned asset" ;;
esac
[ -f "$R/etc/vpnmanager/geodata.json" ] && ok "geodata: full dry-run keeps registry" || bad "geodata: full dry-run removed registry"
[ -f "$R/usr/share/xray/ovpnmngr_geoip_system_geoip.dat" ] && ok "geodata: full dry-run keeps asset" || bad "geodata: full dry-run removed asset"
expect "geodata: full removal" 0 run_remove --all --confirm-delete-data
assert_roots_absent "geodata full removal"
assert_file_absent "$R/etc/vpnmanager/geodata.json" "geodata: full removal removes registry"
assert_file_absent "$R/usr/share/xray/ovpnmngr_geoip_system_geoip.dat" "geodata: full removal removes prefixed GeoIP"
assert_file_absent "$R/usr/share/xray/ovpnmngr_geosite_system_geosite.dat" "geodata: full removal removes prefixed GeoSite"
assert_file_absent "$R/usr/share/xray/ovpnmngr_geoip_user_local.dat" "geodata: full removal removes user-owned asset"
assert_absent /etc/vpnmanager/geodata "geodata: full removal never creates separate GeoData directory"
assert_present /usr/share/xray "geodata: full removal never deletes shared Xray directory"
assert_content /usr/share/xray/geoip.dat "foreign:xray-geoip" "geodata: full removal preserves foreign Xray geoip"
[ -L "$R/usr/share/xray/geosite.dat" ] && ok "geodata: full removal preserves foreign Xray geosite symlink" || bad "geodata: full removal touched foreign Xray geosite symlink"
[ "$(hash_of "$T/xray-foreign-target")" = "$foreign_target_hash" ] && ok "geodata: foreign system symlink target preserved" || bad "geodata: foreign system symlink target changed"
assert_content /usr/share/xray/unknown.dat "unknown:xray" "geodata: full removal preserves unknown shared file"
assert_content /usr/share/xray/ovpnmngr_geoip_bad.name.dat "near-prefix" "geodata: full removal preserves near-pattern prefixed file"
assert_content /usr/share/xray/ovpnmngr_unknown.dat "prefixed-unknown" "geodata: full removal preserves non-pattern prefixed file"
assert_content /usr/share/xray/foreign.dat "shared:xray" "geodata: full removal preserves other shared Xray file"

# Matching prefixed symlink/directory and APK/non-root ownership refuse first.
setup_root
install_ok "geodata unsafe baseline"
seed_user_data
reg_hash=$(hash_of "$R/etc/vpnmanager/geodata.json")
geoip_hash=$(hash_of "$R/usr/share/xray/ovpnmngr_geoip_system_geoip.dat")
settings_hash=$(hash_of "$R/etc/vpnmanager/settings.json")
manifest_hash=$(hash_of "$R/etc/vpnmanager-test/manifest.json")
payload_hash=$(hash_of "$R/usr/sbin/vpnmand")
printf 'outside\n' > "$T/geodata-outside"
outside_hash=$(hash_of "$T/geodata-outside")
ln -s "$T/geodata-outside" "$R/usr/share/xray/ovpnmngr_geoip_evil.dat"
expect "geodata: installer refuses prefixed symlink" 4 run_install
expect "geodata: ordinary removal refuses prefixed symlink" 4 run_remove
expect "geodata: full removal refuses prefixed symlink" 4 run_remove --all --confirm-delete-data
[ -L "$R/usr/share/xray/ovpnmngr_geoip_evil.dat" ] && ok "geodata: prefixed symlink preserved" || bad "geodata: prefixed symlink removed"
[ "$(hash_of "$T/geodata-outside")" = "$outside_hash" ] && ok "geodata: symlink target preserved" || bad "geodata: symlink target changed"
[ "$(hash_of "$R/etc/vpnmanager/geodata.json")" = "$reg_hash" ] && ok "geodata: refusal keeps registry" || bad "geodata: refusal changed registry"
[ "$(hash_of "$R/etc/vpnmanager/settings.json")" = "$settings_hash" ] && ok "geodata: refusal keeps settings" || bad "geodata: refusal changed settings"
[ "$(hash_of "$R/etc/vpnmanager-test/manifest.json")" = "$manifest_hash" ] && ok "geodata: refusal keeps manifest" || bad "geodata: refusal changed manifest"
[ "$(hash_of "$R/usr/sbin/vpnmand")" = "$payload_hash" ] && ok "geodata: refusal keeps payload" || bad "geodata: refusal changed payload"
rm -f "$R/usr/share/xray/ovpnmngr_geoip_evil.dat"
mkdir "$R/usr/share/xray/ovpnmngr_geosite_evil.dat"
expect "geodata: full removal refuses prefixed directory" 4 run_remove --all --confirm-delete-data
[ -d "$R/usr/share/xray/ovpnmngr_geosite_evil.dat" ] && ok "geodata: prefixed directory preserved" || bad "geodata: prefixed directory removed"
rmdir "$R/usr/share/xray/ovpnmngr_geosite_evil.dat"
set +e
VPNM_TEST_APK_OWNED=/usr/share/xray/ovpnmngr_geoip_system_geoip.dat run_remove --all --confirm-delete-data >/dev/null 2>&1
rc=$?
set -e
[ "$rc" -eq 4 ] && ok "geodata: full removal refuses APK-owned prefixed asset" || bad "geodata: APK-owned prefixed asset test (got $rc)"
[ "$(hash_of "$R/usr/share/xray/ovpnmngr_geoip_system_geoip.dat")" = "$geoip_hash" ] && ok "geodata: APK refusal keeps prefixed asset" || bad "geodata: APK refusal changed prefixed asset"
set +e
VPNM_TEST_ROOT_UID=1000 run_remove --all --confirm-delete-data >/dev/null 2>&1
rc=$?
set -e
[ "$rc" -eq 4 ] && ok "geodata: full removal refuses non-root GeoData ownership" || bad "geodata: non-root GeoData ownership test (got $rc)"
mv "$R/etc/vpnmanager/geodata.json" "$T/geodata-registry.orig"
ln -s "$T/geodata-registry.orig" "$R/etc/vpnmanager/geodata.json"
expect "geodata: full removal refuses symlink registry" 4 run_remove --all --confirm-delete-data
[ -L "$R/etc/vpnmanager/geodata.json" ] && ok "geodata: registry symlink preserved" || bad "geodata: registry symlink removed"
rm -f "$R/etc/vpnmanager/geodata.json"
mv "$T/geodata-registry.orig" "$R/etc/vpnmanager/geodata.json"

# A malformed registry blocks full removal before any mutation.
setup_root
install_ok "geodata malformed registry baseline"
seed_user_data
printf 'not-json\n' > "$R/etc/vpnmanager/geodata.json"
bad_reg_hash=$(hash_of "$R/etc/vpnmanager/geodata.json")
settings_hash=$(hash_of "$R/etc/vpnmanager/settings.json")
manifest_hash=$(hash_of "$R/etc/vpnmanager-test/manifest.json")
payload_hash=$(hash_of "$R/usr/sbin/vpnmand")
expect "geodata: full removal refuses malformed registry" 4 run_remove --all --confirm-delete-data
[ "$(hash_of "$R/etc/vpnmanager/geodata.json")" = "$bad_reg_hash" ] && ok "geodata: malformed registry preserved" || bad "geodata: malformed registry changed"
[ "$(hash_of "$R/etc/vpnmanager/settings.json")" = "$settings_hash" ] && ok "geodata: malformed registry refusal keeps settings" || bad "geodata: malformed registry refusal changed settings"
[ "$(hash_of "$R/etc/vpnmanager-test/manifest.json")" = "$manifest_hash" ] && ok "geodata: malformed registry refusal keeps manifest" || bad "geodata: malformed registry refusal changed manifest"
[ "$(hash_of "$R/usr/sbin/vpnmand")" = "$payload_hash" ] && ok "geodata: malformed registry refusal keeps payload" || bad "geodata: malformed registry refusal changed payload"

# Missing/unusable manifest full removal still cleans owned GeoData.
setup_root
install_ok "geodata unusable manifest baseline"
seed_user_data
printf 'broken manifest\n' > "$R/etc/vpnmanager-test/manifest.json"
expect "geodata: full removal with unusable manifest cleans GeoData" 0 run_remove --all --confirm-delete-data
assert_roots_absent "geodata unusable manifest full cleanup"
assert_file_absent "$R/etc/vpnmanager/geodata.json" "geodata: unusable manifest cleanup removes registry"
assert_file_absent "$R/usr/share/xray/ovpnmngr_geoip_system_geoip.dat" "geodata: unusable manifest cleanup removes prefixed GeoIP"
assert_file_absent "$R/usr/share/xray/ovpnmngr_geosite_system_geosite.dat" "geodata: unusable manifest cleanup removes prefixed GeoSite"
assert_file_absent "$R/usr/share/xray/ovpnmngr_geoip_user_local.dat" "geodata: unusable manifest cleanup removes user-owned asset"
assert_present /usr/share/xray "geodata: unusable manifest cleanup preserves shared Xray directory"
assert_content /usr/share/xray/geoip.dat "foreign:xray-geoip" "geodata: unusable manifest cleanup preserves foreign Xray geoip"
assert_content /usr/share/xray/geosite.dat "foreign:xray-geosite" "geodata: unusable manifest cleanup preserves foreign Xray geosite"
assert_absent /etc/vpnmanager/geodata "geodata: unusable manifest cleanup creates no separate GeoData directory"

# ============================================================
# D. Partial-failure recovery
# ============================================================
setup_root
REAL_MV=$(command -v mv)
mkdir -p "$T/mv-fail-once"
cat > "$T/mv-fail-once/mv" <<EOF
#!/bin/sh
marker="$T/mv-failed-once"
for last; do :; done
case "\$last" in
	*/www/luci-static/resources/view/vpnmanager/datetime.js)
		if [ ! -e "\$marker" ]; then : > "\$marker"; exit 1; fi ;;
esac
exec "$REAL_MV" "\$@"
EOF
chmod 0755 "$T/mv-fail-once/mv"
set +e
EXTRA_PATH="$T/mv-fail-once" run_install >/dev/null 2>&1
rc=$?
set -e
[ "$rc" -eq 8 ] && ok "installer partial failure returns 8" || bad "installer partial failure (expected 8, got $rc)"
[ -f "$R/etc/vpnmanager-test/manifest.json" ] && ok "partial install keeps manifest" || bad "partial install lost manifest"
[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = partial-install ] && ok "partial install status partial-install" || bad "partial install status wrong"
[ -z "$(find "$R" -name '.vpmtmp.*' -print)" ] && ok "partial install leaves no target temp files" || bad "partial install left temp files"
expect "installer rerun recovers matching files" 0 run_install
[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = installed ] && ok "recovered install status installed" || bad "recovered install status wrong"
while IFS='|' read -r path mode uid gid sha source state; do
	[ "$(hash_of "$R$path")" = "$sha" ] || bad "recovered payload hash mismatch: $path"
done <<EOF
$("$HELPER" files "$R/etc/vpnmanager-test/manifest.json")
EOF
ok "recovered payload hashes match manifest"
expect "cleanup after partial install recovery" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after partial install recovery"
assert_absent /usr/share/nftables.d/chain-pre/input "partial recovery cleanup removes pre-failure created dirs"
assert_absent /etc/logrotate.d "partial recovery cleanup removes pre-failure etc dirs"

# Removal cron publish failure keeps manifest and crontab, then retry completes.
install_ok "cron failure baseline"
seed_user_data
seed_cron_with_owned
before_cron=$(hash_of "$R/etc/crontabs/root")
mkdir -p "$T/mv-fail-cron"
cat > "$T/mv-fail-cron/mv" <<EOF
#!/bin/sh
for last; do :; done
case "\$last" in
	*/etc/crontabs/root) exit 1 ;;
esac
exec "$REAL_MV" "\$@"
EOF
chmod 0755 "$T/mv-fail-cron/mv"
set +e
EXTRA_PATH="$T/mv-fail-cron" run_remove --all --confirm-delete-data >/dev/null 2>&1
rc=$?
set -e
[ "$rc" -eq 8 ] && ok "cron publish failure returns 8" || bad "cron publish failure (expected 8, got $rc)"
[ -f "$R/etc/vpnmanager-test/manifest.json" ] && ok "cron failure keeps manifest" || bad "cron failure lost manifest"
[ "$("$HELPER" get "$R/etc/vpnmanager-test/manifest.json" status)" = partial-remove ] && ok "cron failure marks partial-remove" || bad "cron failure status wrong"
[ "$(hash_of "$R/etc/crontabs/root")" = "$before_cron" ] && ok "cron failure keeps crontab unchanged" || bad "cron failure changed crontab"
expect "removal retry after cron failure" 0 run_remove --all --confirm-delete-data
assert_roots_absent "after cron failure retry"

printf 'RESULT pass=%d fail=%d blocked=%d\n' "$PASS" "$FAIL" "$BLOCKED"
[ "$FAIL" -eq 0 ]
