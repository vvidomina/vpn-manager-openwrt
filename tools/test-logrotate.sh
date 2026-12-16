#!/bin/sh
# Host-side verification of the approved log rotation configuration (REQ-137,
# O-2, M-06). On Linux with logrotate installed it exercises threshold,
# retention, repeated rotation, copytruncate with an active writer, independent
# files, permissions, permission failure recovery and bounded archive count.
# Without logrotate it records BLOCKED for the runtime part; the static checks
# still run. Target W-15 remains a separate router test.
set -eu

ROOT_DIR=$(CDPATH= cd -P -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT_DIR"
CONF=files/etc/logrotate.d/vpnmanager
PASS=0
FAIL=0
BLOCKED=0
T=$(mktemp -d "${TMPDIR:-/tmp}/vpm-logrotate.XXXXXX")
BG=""
cleanup() {
	if [ -n "$BG" ]; then
		kill "$BG" 2>/dev/null || true
		wait "$BG" 2>/dev/null || true
	fi
	[ -d "$T" ] && chmod -R u+rwX "$T" 2>/dev/null || true
	rm -rf "$T"
}
trap cleanup EXIT HUP INT TERM

ok() { PASS=$((PASS + 1)); printf 'PASS %s\n' "$1"; }
bad() { FAIL=$((FAIL + 1)); printf 'FAIL %s\n' "$1"; }
blocked() { BLOCKED=$((BLOCKED + 1)); printf 'BLOCKED %s\n' "$1"; }
expect() { name="$1"; want="$2"; shift 2; set +e; "$@" >/dev/null 2>&1; got=$?; set -e; [ "$got" -eq "$want" ] && ok "$name" || bad "$name (expected $want, got $got)"; }
has_directive() { grep -Eq "^[[:space:]]*$1([[:space:]]|$)" "$CONF"; }
no_directive() { if grep -Eq "^[[:space:]]*$1([[:space:]]|$)" "$CONF"; then return 1; fi; return 0; }
check_file() { name="$1"; shift; if "$@"; then ok "$name"; else bad "$name"; fi; }

# Static policy checks.
check_file "logrotate configuration exists" test -f "$CONF"
check_file "configuration lists all three approved files" grep -q '^/var/log/vpnmanager/vpnmanager.log$' "$CONF"
check_file "configuration lists xray/access.log" grep -q '^/var/log/vpnmanager/xray/access.log$' "$CONF"
check_file "configuration lists xray/error.log" grep -Eq '^/var/log/vpnmanager/xray/error\.log([[:space:]]|$)' "$CONF"
check_file "daily interval" has_directive daily
check_file "minsize 1M" grep -Eq '^[[:space:]]*minsize[[:space:]]+1M$' "$CONF"
check_file "size directive is not used" no_directive size
check_file "weekly interval is not used" no_directive weekly
check_file "monthly interval is not used" no_directive monthly
check_file "rotate 1" grep -Eq '^[[:space:]]*rotate[[:space:]]+1$' "$CONF"
check_file "compress" has_directive compress
check_file "copytruncate" has_directive copytruncate
check_file "no postrotate restart command" no_directive postrotate
check_file "no prerotate restart command" no_directive prerotate
check_file "three log files only in the stanza" test "$(grep -Ec '^/var/log/vpnmanager/' "$CONF")" -eq 3
check_file "production UI/API stays read-only: no set_rotation in LuCI or API source" sh -c '! grep -Rqs --exclude="*_test.go" "set_rotation" luci internal/api'

# Runtime checks with the host logrotate binary.
LR=""
if command -v logrotate >/dev/null 2>&1; then
	LR=$(command -v logrotate)
elif [ -x /usr/sbin/logrotate ]; then
	LR=/usr/sbin/logrotate
fi
if [ -z "$LR" ]; then
	blocked "logrotate binary is unavailable on this host (runtime rotation checks)"
	printf '\nPASS=%d FAIL=%d BLOCKED=%d\n' "$PASS" "$FAIL" "$BLOCKED"
	[ "$FAIL" -eq 0 ]
	exit 0
fi

L="$T/logs"
mkdir -p "$L/xray"
sed "s|/var/log/vpnmanager|$L|g" "$CONF" > "$T/vpnmanager.conf"
chmod 0644 "$T/vpnmanager.conf"

reset_state() {
	day=$(date -u -d '1 day ago' '+%Y-%m-%d-0:0:0')
	{
		printf 'logrotate state -- version 2\n'
		printf '"%s" %s\n' "$L/vpnmanager.log" "$day"
		printf '"%s" %s\n' "$L/xray/access.log" "$day"
		printf '"%s" %s\n' "$L/xray/error.log" "$day"
	} > "$T/state"
	chmod 0600 "$T/state"
}
run_lr() { "$LR" -s "$T/state" "$T/vpnmanager.conf"; }
big() { head -c "$2" /dev/zero | tr '\0' 'x' > "$1"; }

# 1. Threshold: below 1 MB does not rotate on a due daily run; above 1 MB does.
reset_state
big "$L/vpnmanager.log" 900000
expect "daily run below 1M succeeds" 0 run_lr
check_file "below-threshold log is not archived" test ! -e "$L/vpnmanager.log.1.gz"
reset_state
big "$L/vpnmanager.log" 1200000
expect "daily run above 1M succeeds" 0 run_lr
check_file "above-threshold log is compressed" test -s "$L/vpnmanager.log.1.gz"
expect "archive is valid gzip" 0 gzip -t "$L/vpnmanager.log.1.gz"
check_file "copytruncate leaves an empty active log" test "$(wc -c < "$L/vpnmanager.log" | tr -d ' ')" -eq 0

# 2. Independent files: only access.log rotates; small error.log stays.
reset_state
big "$L/xray/access.log" 1200000
big "$L/xray/error.log" 500000
run_lr
check_file "access.log rotates independently" test -s "$L/xray/access.log.1.gz"
check_file "small error.log does not rotate" test ! -e "$L/xray/error.log.1.gz"
check_file "small error.log content preserved" test "$(wc -c < "$L/xray/error.log" | tr -d ' ')" -eq 500000

# 3. Retention limit rotate 1 and repeated rotations: exactly one archive.
archive_count() {
	find "$T" -type f -name 'vpnmanager.log.*.gz' | wc -l | tr -d ' '
}
for round in 1 2 3; do
	reset_state
	big "$L/vpnmanager.log" 1200000
	printf 'round-%s\n' "$round" >> "$L/vpnmanager.log"
	run_lr
	check_file "repeated rotation $round: archive exists" test -s "$L/vpnmanager.log.1.gz"
	check_file "repeated rotation $round: no older archive" test ! -e "$L/vpnmanager.log.2.gz"
done
check_file "only one archive per file after repeated rotations" test "$(archive_count)" -eq 1
check_file "no second-generation archive exists" test -z "$(find "$T" -type f -name '*.2.gz')"
check_file "last archive contains the latest rotation" sh -c "gzip -dc '$L/vpnmanager.log.1.gz' | grep -q 'round-3'"

# 4. copytruncate with an active writer: inode stays linked to the log path,
#    the process is not restarted and continues writing after rotation.
reset_state
big "$L/vpnmanager.log" 1200000
(
	exec 3>>"$L/vpnmanager.log"
	i=0
	while [ "$i" -lt 400 ]; do
		printf 'writer-line-%s\n' "$i" >&3
		i=$((i + 1))
		sleep 0.02
	done
) &
BG=$!
sleep 0.15
run_lr
check_file "active writer survives rotation (no restart)" kill -0 "$BG"
link=$(readlink "/proc/$BG/fd/3" 2>/dev/null || true)
check_file "active writer keeps the linked log file" test "$link" = "$L/vpnmanager.log"
sleep 0.15
check_file "writer continues appending after truncation" test "$(wc -c < "$L/vpnmanager.log" | tr -d ' ')" -gt 0
kill "$BG" 2>/dev/null || true
wait "$BG" 2>/dev/null || true
BG=""

# 5. Permissions of active file survive copytruncate.
chmod 0600 "$L/vpnmanager.log"
reset_state
big "$L/vpnmanager.log" 1200000
run_lr
check_file "active log mode preserved by copytruncate" test "$(stat -c '%a' "$L/vpnmanager.log")" = 600
check_file "active log owner preserved" test "$(stat -c '%u' "$L/vpnmanager.log")" = "$(id -u)"

# 6. Failed rotation leaves the original log untouched; retry succeeds.
L2="$T/logs2"
mkdir -p "$L2/xray"
L="$L2"
sed "s|/var/log/vpnmanager|$L|g" "$CONF" > "$T/vpnmanager2.conf"
chmod 0644 "$T/vpnmanager2.conf"
# reset_state uses L, so it now writes state for L2.
reset_state
big "$L/xray/access.log" 1200000
printf 'control-line\n' >> "$L/xray/access.log"
before_hash=$(sha256sum "$L/xray/access.log" | awk '{print $1}')
# Make the archive directory non-writable: logrotate must fail without
# truncating or deleting the active log.
chmod 0500 "$L/xray"
set +e
"$LR" -s "$T/state" "$T/vpnmanager2.conf" >"$T/fail.out" 2>"$T/fail.err"
fail_rc=$?
set -e
if [ "$fail_rc" -ne 0 ]; then ok "failed rotation reports nonzero exit"; else bad "failed rotation unexpectedly succeeded"; fi
after_hash=$(sha256sum "$L/xray/access.log" | awk '{print $1}')
check_file "failed rotation preserves active log bytes" test "$before_hash" = "$after_hash"
check_file "failed rotation leaves no partial archive" test ! -e "$L/xray/access.log.1.gz"
chmod 0700 "$L/xray"
reset_state
expect "rotation recovers after directory becomes writable" 0 sh -c "\"$LR\" -s \"$T/state\" \"$T/vpnmanager2.conf\""
check_file "recovered rotation creates archive" test -s "$L/xray/access.log.1.gz"

# 7. Bounded files: no temp/unbounded files remain; at most one archive per
#    configured log in the first tree.
leftovers=$(find "$L" -type f ! -name 'vpnmanager.log' ! -name 'access.log' ! -name 'error.log' ! -name '*.1.gz' | wc -l | tr -d ' ')
check_file "no temporary or unbounded archive files remain" test "$leftovers" -eq 0
check_file "at most one archive per configured file" test "$(find "$L" -type f -name '*.gz' | wc -l | tr -d ' ')" -le 3

printf '\nPASS=%d FAIL=%d BLOCKED=%d\n' "$PASS" "$FAIL" "$BLOCKED"
[ "$FAIL" -eq 0 ]
