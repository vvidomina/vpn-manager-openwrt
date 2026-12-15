#!/bin/sh
# Host-side verification of the generated APK prerm hook (M-11, analysis/71
# sections 4.7 and 7). The hook body is extracted from packaging/vpnmanager/
# Makefile, its shell syntax is checked and it is exercised against every
# ownership state required by the finding. The hook never kills by PID file and
# never removes lock or state files.
set -eu

ROOT_DIR=$(CDPATH= cd -P -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT_DIR"
MAKEFILE=packaging/vpnmanager/Makefile
PASS=0
FAIL=0
T=$(mktemp -d "${TMPDIR:-/tmp}/vpm-prerm.XXXXXX")
BG_PIDS=""
cleanup() {
	for pid in $BG_PIDS; do
		kill "$pid" 2>/dev/null || true
	done
	for pid in $BG_PIDS; do
		wait "$pid" 2>/dev/null || true
	done
	rm -rf "$T"
}
trap cleanup EXIT HUP INT TERM

ok() { PASS=$((PASS + 1)); printf 'PASS %s\n' "$1"; }
bad() { FAIL=$((FAIL + 1)); printf 'FAIL %s\n' "$1"; }
check_file() { name="$1"; shift; if "$@"; then ok "$name"; else bad "$name"; fi; }

extract_hook() {
	awk -v name="$1" '
		index($0, "define Package/vpnmanager/" name) == 1 { inside = 1; next }
		inside && $0 == "endef" { exit }
		inside { print }
	' "$MAKEFILE" | sed 's/\$\$/$/g'
}

extract_hook prerm > "$T/prerm.generated"
extract_hook postinst > "$T/postinst.generated"
check_file "generated prerm has a shebang" grep -q '^#!/bin/sh$' "$T/prerm.generated"
check_file "generated postinst has a shebang" grep -q '^#!/bin/sh$' "$T/postinst.generated"
check_file "generated prerm shell syntax" sh -n "$T/prerm.generated"
check_file "generated postinst shell syntax" sh -n "$T/postinst.generated"
check_file "prerm checks vpnmand" grep -q 'pidof vpnmand' "$T/prerm.generated"
check_file "prerm checks xray independently" grep -q 'pidof xray' "$T/prerm.generated"
check_file "prerm verifies the Xray lock" grep -q 'flock -n' "$T/prerm.generated"
check_file "prerm inspects /proc for a live PID file process" grep -q '/proc' "$T/prerm.generated"
check_file "prerm does not kill processes" sh -c '! grep -Eq '\''(^|[[:space:]])(kill|pkill)([[:space:]]|$)'\'' "$1"' sh "$T/prerm.generated"
check_file "prerm does not remove lock or PID files" sh -c '! grep -Eq '\''(^|[[:space:]])rm([[:space:]]|$)'\'' "$1"' sh "$T/prerm.generated"

# Isolated paths so the test never touches /var/run/vpn-manager.
RUN="$T/run"
LOCK="$RUN/xray.lock"
PIDFILE="$RUN/xray.pid"
sed "s|/var/run/vpn-manager|$RUN|g" "$T/prerm.generated" > "$T/prerm.sh"
chmod 0755 "$T/prerm.sh"

# pidof stub: exit 0 means "running", exit 1 means "not running".
mkdir -p "$T/bin"
cat > "$T/bin/pidof" <<'EOF'
#!/bin/sh
case "$1" in
	vpnmand) exit "${STUB_VPNMAND:-1}" ;;
	xray) exit "${STUB_XRAY:-1}" ;;
	*) exit 1 ;;
esac
EOF
chmod 0755 "$T/bin/pidof"

reset_state() {
	rm -rf "$RUN"
	mkdir -p "$RUN"
}
run_hook() {
	PATH="$T/bin:$PATH" sh "$T/prerm.sh" >"$T/out" 2>"$T/err"
}
expect_hook() {
	name="$1"; want="$2"
	set +e
	run_hook
	got=$?
	set -e
	if [ "$got" -eq "$want" ]; then
		ok "$name"
	else
		bad "$name (expected exit $want, got $got): $(cat "$T/err")"
	fi
}
snapshot() { find "$RUN" -maxdepth 1 -printf '%f %y %l\n' 2>/dev/null | LC_ALL=C sort; }

# 1. Normal removal after successful stop: stale PID file (dead process) and a
#    free lock file do not block removal; the hook removes nothing.
reset_state
stale=999999
while [ -d "/proc/$stale" ]; do stale=$((stale + 1)); done
: > "$LOCK"
printf '%s\n' "$stale" > "$PIDFILE"
before=$(snapshot)
expect_hook "normal removal with stale PID file and free lock" 0
check_file "hook leaves lock and PID state untouched" test "$(snapshot)" = "$before"

# 2. Absent runtime directory: removal is allowed.
reset_state
rm -rf "$RUN"
expect_hook "removal with no runtime directory" 0

# 3. vpnmand still running: refusal, state preserved.
reset_state
: > "$LOCK"
printf '%s\n' "$stale" > "$PIDFILE"
before=$(snapshot)
STUB_VPNMAND=0 expect_hook "removal refused while vpnmand runs" 1
check_file "refusal preserves runtime files" test "$(snapshot)" = "$before"

# 4. Xray still running (managed, foreign or orphan): refusal.
reset_state
: > "$LOCK"
printf '%s\n' "$stale" > "$PIDFILE"
before=$(snapshot)
STUB_XRAY=0 expect_hook "removal refused while xray runs" 1
check_file "xray refusal preserves runtime files" test "$(snapshot)" = "$before"

# 5. Orphan/inherited-lock case: Xray reports running and the singleton lock is
#    held by a child that inherited the descriptor.
reset_state
: > "$LOCK"
flock "$LOCK" sh -c 'sleep 300' &
BG_PIDS="$BG_PIDS $!"
i=0
while flock -n "$LOCK" true 2>/dev/null; do
	i=$((i + 1))
	[ "$i" -lt 50 ] || break
	sleep 0.05
done
STUB_XRAY=0 expect_hook "removal refused for orphan xray holding inherited lock" 1
check_file "Held lock remains held after refusal" sh -c '! flock -n "$1" true 2>/dev/null' sh "$LOCK"

# 6. Lock held without a detectable xray process (ambiguous holder).
reset_state
: > "$LOCK"
flock "$LOCK" sh -c 'sleep 300' &
BG_PIDS="$BG_PIDS $!"
i=0
while flock -n "$LOCK" true 2>/dev/null; do
	i=$((i + 1))
	[ "$i" -lt 50 ] || break
	sleep 0.05
done
expect_hook "removal refused while Xray lock is held" 1
check_file "held lock remains held after hook refusal" sh -c '! flock -n "$1" true 2>/dev/null' sh "$LOCK"

# 7. Stale PID file with free lock is allowed (covered by case 1). Invalid PID
#    file forms are refused.
for badpid in "abc" "" "0" "012" "12 34"; do
	reset_state
	: > "$LOCK"
	printf '%s\n' "$badpid" > "$PIDFILE"
	before=$(snapshot)
	expect_hook "invalid PID file ($badpid) refused" 1
	check_file "invalid PID refusal preserves state ($badpid)" test "$(snapshot)" = "$before"
done

# 8. PID file naming a live unrelated process is ambiguous and refused.
reset_state
: > "$LOCK"
sleep 300 &
live_pid=$!
BG_PIDS="$BG_PIDS $live_pid"
printf '%s\n' "$live_pid" > "$PIDFILE"
before=$(snapshot)
expect_hook "PID file naming a live process refused" 1
check_file "live PID refusal does not kill the process" kill -0 "$live_pid"
check_file "live PID refusal preserves state" test "$(snapshot)" = "$before"

# 9. PID path or lock path is a symlink/directory: ambiguous and refused.
reset_state
: > "$LOCK"
printf '%s\n' "$stale" > "$T/stale-target"
ln -s "$T/stale-target" "$PIDFILE"
expect_hook "symlinked PID file refused" 1
reset_state
: > "$LOCK"
mkdir "$PIDFILE"
expect_hook "directory PID path refused" 1
reset_state
printf '%s\n' "$stale" > "$PIDFILE"
ln -s "$T/stale-target" "$LOCK"
expect_hook "symlinked lock path refused" 1
reset_state
mkdir "$LOCK"
expect_hook "directory lock path refused" 1

# 10. Required tools unavailable: fail closed.
reset_state
: > "$LOCK"
mkdir -p "$T/emptybin"
set +e
PATH="$T/emptybin" /bin/sh "$T/prerm.sh" >"$T/out" 2>"$T/err"
rc=$?
set -e
if [ "$rc" -eq 1 ]; then ok "missing pidof fails closed"; else bad "missing pidof returned $rc, want 1"; fi
run_hook
# Put a pidof stub in PATH but no flock: existing lock must fail closed.
reset_state
: > "$LOCK"
mkdir -p "$T/noflock"
cp "$T/bin/pidof" "$T/noflock/pidof"
set +e
PATH="$T/noflock" /bin/sh "$T/prerm.sh" >"$T/out" 2>"$T/err"
rc=$?
set -e
if [ "$rc" -eq 1 ]; then ok "missing flock with existing lock fails closed"; else bad "missing flock returned $rc, want 1"; fi

printf '\nPASS=%d FAIL=%d\n' "$PASS" "$FAIL"
[ "$FAIL" -eq 0 ]
