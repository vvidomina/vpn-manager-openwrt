#!/bin/sh
# Targeted test of the two failure-handling mechanisms of Stage 2B:
#
#   * the stop conditions of the external monitor (monitor.sh), and
#   * the recovery path of the orchestrator (stage2b.sh).
#
# It runs on the build host only. It never contacts a router, never starts Xray,
# never creates a systemd unit and never touches a real interface: the device and
# WSL2 sides are stand-ins on PATH, and every path the orchestrator writes to is a
# temporary directory.
#
# The substitution is limited to the environment. The code under test is the
# project's own `monitor.sh` and the own functions of `stage2b.sh`, which the test
# sources as a library instead of re-implementing them; only `ping`, the SSH
# client, `scp` and `wsl.exe` are replaced, so the real branch, threshold and
# status logic runs.
#
# Usage:
#   sh tools/xray/stage2b/selftest.sh
#
# Requirements: bash, python3 (a loopback listener stands in for the router's SSH
# port), sha256sum, and the real AArch64 binary plus a rendered Stage-2A client
# config — the orchestrator verifies the binary's SHA-256 before it transfers
# anything, so a stand-in binary cannot reach the phases that matter here.
set -u

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
ORCH=$SCRIPT_DIR/stage2b.sh
MON=$SCRIPT_DIR/monitor.sh
ARM64=${ARM64:-/home/user/work/task78-work/build/openwrt-arm64/xray}
CLIENT_CFG=${CLIENT_CFG:-/home/user/work/task78-stage2a/configs/client/vless-reality-xhttp.json}
SCENARIO=vless-reality-xhttp
TOKEN=task78selftest
PORT=18443
SOCKS=10801
SSH_PORT=18460

PASS=0
FAIL=0
pass() { PASS=$((PASS + 1)); printf 'PASS: %s\n' "$*"; }
fail() { FAIL=$((FAIL + 1)); printf 'FAIL: %s\n' "$*"; }

for t in bash python3 sha256sum; do
	command -v "$t" >/dev/null 2>&1 || { echo "FAIL: $t is required" >&2; exit 1; }
done
[ -f "$ORCH" ] && [ -f "$MON" ] || { echo "FAIL: stage2b tools not found in $SCRIPT_DIR" >&2; exit 1; }
[ -f "$ARM64" ] || { echo "FAIL: AArch64 binary not found at $ARM64 (run build.sh)" >&2; exit 1; }
[ -f "$CLIENT_CFG" ] || { echo "FAIL: client config not found at $CLIENT_CFG (run render-configs.py)" >&2; exit 1; }

W=$(mktemp -d "${TMPDIR:-/tmp}/task78-2b-selftest.XXXXXX") || exit 1
BIN=$W/bin
MONRUN_PID=""
LISTEN_PID=""
DECOY_PID=""
SIG_PID=""
RECOVER_PID=""

cleanup() {
	[ -n "$MONRUN_PID" ] && kill "$MONRUN_PID" 2>/dev/null
	[ -n "$DECOY_PID" ] && kill "$DECOY_PID" 2>/dev/null
	[ -n "$LISTEN_PID" ] && kill "$LISTEN_PID" 2>/dev/null
	[ -n "$SIG_PID" ] && kill -TERM "$SIG_PID" 2>/dev/null
	[ -n "$RECOVER_PID" ] && kill -TERM "$RECOVER_PID" 2>/dev/null
	if [ "${KEEP:-0}" = 1 ]; then
		echo "fixture kept at $W"
	else
		rm -rf "$W"
	fi
	return 0
}
trap cleanup EXIT INT TERM

mkdir -p "$BIN"

# --------------------------------------------------------------------------
# Stand-ins
# --------------------------------------------------------------------------
cat >"$BIN/ping" <<'EOF'
#!/bin/sh
s=${MON_STATE:?}
n=$(( $(cat "$s/ping.calls" 2>/dev/null || echo 0) + 1 ))
printf '%s\n' "$n" >"$s/ping.calls"
case $(cat "$s/ping.mode" 2>/dev/null || echo up) in
down) exit 1 ;;
first-miss) [ "$n" -eq 1 ] && exit 1; exit 0 ;;
*) exit 0 ;;
esac
EOF

cat >"$BIN/fake-ssh" <<'EOF'
#!/bin/sh
# Stand-in for the SSH client of the monitor's control cycle. When
# <state>/sample.line exists, that line is the sample verbatim: it is how the test
# presents a cycle that is missing a field or carries a malformed one.
s=${MON_STATE:?}
cat >/dev/null 2>&1
n=$(( $(cat "$s/sample.calls" 2>/dev/null || echo 0) + 1 ))
printf '%s\n' "$n" >"$s/sample.calls"
if [ -f "$s/sample.line" ]; then
	cat "$s/sample.line"
	echo
	exit 0
fi
mode=$(cat "$s/sample.mode" 2>/dev/null || echo ok)
boot=$(cat "$s/sample.boot" 2>/dev/null || echo 11111111-aaaa-bbbb-cccc-000000000001)
wan_up=1
wanping=yes
dns=yes
case $mode in
fail) echo "ssh: connect to host simulated port 22: Connection refused" >&2; exit 255 ;;
wan-down) wan_up=0 ;;
wanping-fail) wanping=no ;;
dns-fail) dns=no ;;
reboot) [ "$n" -ge 2 ] && boot=22222222-aaaa-bbbb-cccc-000000000002 ;;
esac
printf 'boot=%s uptime=1000 load=0.1 mem=120000 wan_up=%s wanping=%s dns=%s xray=no\n' \
	"$boot" "$wan_up" "$wanping" "$dns"
EOF

# The WSL2 side. The commands it is asked to run with `bash -c` only touch a
# directory (mkdir, cp, cat, test) and are executed for real; the scenario actions
# of wsl-side.sh need systemd and are answered with a status, which is the part
# wsl-units-selftest.sh and wsl-cleanup-selftest.sh cover with the real thing.
cat >"$BIN/wsl.exe" <<'EOF'
#!/usr/bin/env bash
set -u
st=${FAKE_STATE:?}
printf 'wsl %s\n' "$*" >>"$st/wsl.log"
while [ $# -gt 0 ]; do
	case $1 in
	-d) shift 2 ;;
	--) shift; break ;;
	*) shift ;;
	esac
done
[ $# -gt 0 ] || exit 0
if [ "$1" = "bash" ] && [ "${2:-}" = "-c" ]; then
	cmd=${3:-}
	case "$cmd" in
	*monitor.status*)
		[ -f "$st/monitor.status" ] || exit 1
		cat "$st/monitor.status"
		exit 0 ;;
	*is-active*)
		printf '%s\n' "${FAKE_MONITOR_UNIT:-active}"
		exit 0 ;;
	*REBOOT-DETECTED*)
		[ -f "$st/REBOOT-DETECTED" ] && echo yes || echo no
		exit 0 ;;
	*logs*)
		[ "${FAKE_SYNC_FAIL:-0}" = 1 ] && exit 1
		exec bash -c "$cmd" ;;
	*)
		exec bash -c "$cmd" ;;
	esac
fi
	shift
shift || true # the wsl-side.sh path
action=${1:-}
[ -n "$action" ] || exit 1
n=$(( $(cat "$st/calls.$action" 2>/dev/null || echo 0) + 1 ))
printf '%s\n' "$n" >"$st/calls.$action"
if [ "${FAKE_FAIL:-}" = wsl-stop ] && [ "$action" = stop ]; then exit 1; fi
if [ -f "$st/rc.$action" ]; then
	rc=$(cat "$st/rc.$action")
	[ "$rc" = 0 ] || exit "$rc"
fi
exit 0
EOF

cat >"$BIN/ssh" <<'EOF'
#!/usr/bin/env bash
# Stand-in for the device connection. It answers the device phases of stage2b.sh
# with the values a healthy device returned during the Stage 2B run, so the
# orchestrator's own parsing and branch logic is what the test exercises.
set -u
st=${FAKE_STATE:?}
while [ $# -gt 0 ]; do
	case $1 in
	-o) shift 2 ;;
	-*) shift ;;
	*) break ;;
	esac
done
host=${1:-}
shift || true
n=$(( $(cat "$st/ssh.calls" 2>/dev/null || echo 0) + 1 ))
printf '%s\n' "$n" >"$st/ssh.calls"
printf 'ssh[%s] %s\n' "$n" "$*" >>"$st/ssh.log"
fail_after=${FAKE_SSH_FAIL_AFTER:-0}
if [ "${FAKE_FAIL:-}" = ssh-down ] || { [ "$fail_after" -gt 0 ] && [ "$n" -gt "$fail_after" ]; }; then
	echo "ssh: connect to host ${host} port 22: Connection timed out" >&2
	exit 255
fi
token=""
for a in "$@"; do
	case $a in task78*) token=$a ;; esac
done
if [ "${1:-}" = "sha256sum" ]; then
	shift
	for f in "$@"; do
		case $f in
		/tmp/xray.task78) h="$FAKE_STAGE/xray" ;;
		/tmp/client.json) h="$FAKE_STAGE/client.json" ;;
		/tmp/prepare.sh) h="$FAKE_STAGE/prepare.sh" ;;
		/tmp/cleanup.sh) h="$FAKE_STAGE/cleanup.sh" ;;
		/tmp/plan-template.txt) h="$FAKE_STAGE/plan-template.txt" ;;
		*) h="" ;;
		esac
		if [ -z "$h" ] || [ ! -f "$h" ]; then
			echo "sha256sum: $f: No such file or directory" >&2
			exit 1
		fi
		if [ "${FAKE_FAIL:-}" = sha ] && [ "$f" = "/tmp/client.json" ]; then
			echo "0000000000000000000000000000000000000000000000000000000000000000  $f"
		else
			sha256sum "$h" | awk -v n="$f" '{print $1"  "n}'
		fi
	done
	exit 0
fi
body=$(cat)
case "$body" in
*'arch='*)
	[ -n "${FAKE_SLOW:-}" ] && sleep "$FAKE_SLOW"
	printf 'arch=aarch64\nrelease=25.12.6\nrevision=r33311-selftest\nkernel=6.12.112\nboot_id=bootA\nuptime=1000\ntmp_free_kb=60000\nmem_avail_kb=120000\nloadavg=0.10 0.10 0.10\nxray_running=no\nmissing_tools=none\nbusy_ports=0\nleftovers=0\n'
	exit 0 ;;
*xray_running=*)
	printf 'xray_running=no\ntmp_free_kb=60000\nmem_avail_kb=120000\nbusy_ports=0\ntest_dir=absent\npid_file=absent\nboot_id=bootA\n'
	exit 0 ;;
*'chmod 700'*)
	echo "chmod applied"
	exit 0 ;;
*'cat >/tmp/plan.txt'*)
	echo "plan checks: PASS"
	echo "prepared /tmp/task78-$token"
	exit 0 ;;
*'setsid timeout'*)
	echo "deadline=$(( $(date +%s) + 120 ))"
	echo "client_pid=424242"
	echo "client_exe=/tmp/task78-$token/xray"
	echo "client_cmdline=/tmp/task78-$token/xray run"
	exit 0 ;;
*'socks5-hostname'*)
	printf 'socks_http_code=200 bytes=1048576 connect=0.001 total=0.2 speed=5242880\n'
	printf 'sha256=12d9e67b\nsha_match=yes\nclient_rss=30000\nclient_threads=5\nclient_alive=yes\n'
	exit 0 ;;
*'residual_paths='*)
	# A slow cleanup gives the signal tests a window in which the recovery is
	# running, without changing what the cleanup does.
	[ -n "${FAKE_SLOW:-}" ] && sleep "$FAKE_SLOW"
	if [ "${FAKE_FAIL:-}" = cleanup ]; then
		echo "FAIL: cleanup.sh failed" >&2
		exit 1
	fi
	printf 'residual_paths=0\ntest_listeners=0\nxray_processes=0\nloadavg=0.10\nmem_avail_kb=120000\n'
	exit 0 ;;
*'probe=ok'*)
	printf 'probe=ok\n'
	exit 0 ;;
esac
exit 0
EOF

cat >"$BIN/scp" <<'EOF'
#!/bin/sh
st=${FAKE_STATE:?}
printf 'scp %s\n' "$*" >>"$st/scp.log"
if [ "${FAKE_FAIL:-}" = transfer ]; then
	echo "scp: connection lost" >&2
	exit 1
fi
exit 0
EOF

chmod +x "$BIN/ping" "$BIN/fake-ssh" "$BIN/wsl.exe" "$BIN/ssh" "$BIN/scp"

# A loopback listener stands in for the router's SSH port, so the monitor's
# administrative-path probe is a real TCP connection rather than a stubbed result.
python3 - "$SSH_PORT" <<'PY' >>"$W/listener.log" 2>&1 &
import socket, sys
# Every connection is accepted and closed at once: a listener that never accepts
# fills its backlog, and a probe against it then hangs until its own timeout.
s = socket.socket()
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
s.bind(("127.0.0.1", int(sys.argv[1])))
s.listen(64)
while True:
    conn, _ = s.accept()
    conn.close()
PY
LISTEN_PID=$!
i=0
while [ "$i" -lt 50 ]; do
	bash -c "exec 3<>/dev/tcp/127.0.0.1/$SSH_PORT" 2>/dev/null && break
	i=$((i + 1))
	sleep 0.1
done
if [ "$i" -ge 50 ]; then
	echo "FAIL: the loopback listener did not start" >&2
	exit 1
fi
pass "loopback listener on 127.0.0.1:$SSH_PORT (the router's SSH port stand-in)"

# --------------------------------------------------------------------------
# monitor.sh: stop conditions
# --------------------------------------------------------------------------
echo
echo "== monitor stop conditions =="

st_field() { sed -n "s/^$2=//p" "$1/monitor.status" 2>/dev/null | tail -n 1; }

# mon_case NAME DURATION PING_MODE SAMPLE_MODE [SAMPLE_EVERY] [SAMPLE_MAX_AGE] [SSH_PORT]
mon_case() {
	name=$1
	dur=$2
	dir=$W/mon/$name
	rm -rf "$dir"
	mkdir -p "$dir"
	printf '%s\n' "$3" >"$dir/ping.mode"
	printf '%s\n' "$4" >"$dir/sample.mode"
	DIAG=$dir ROUTER=127.0.0.1 SSH_PORT=${7:-$SSH_PORT} INTERVAL=1 \
		SAMPLE_EVERY=${5:-1} LOGREAD_EVERY=100000 \
		PING_FAIL_LIMIT=3 SSH_FAIL_LIMIT=3 SAMPLE_FAIL_LIMIT=2 \
		SAMPLE_MAX_AGE=${6:-600} \
		SSH_EXE=$BIN/fake-ssh MON_STATE=$dir PATH="$BIN:$PATH" \
		sh "$MON" >>"$dir/monitor.log" 2>&1 &
	MONRUN_PID=$!
	sleep "$dur"
	: >"$dir/STOP"
	wait "$MONRUN_PID" 2>/dev/null
	MONRUN_PID=""
	MON_DIR=$dir
}

matches() { case "$1" in "$2"*) return 0 ;; *) return 1 ;; esac; }
contains() { printf '%s' "$1" | grep -qF -- "$2"; }

mon_case ok 3 up ok
if [ "$(st_field "$MON_DIR" state)" = ok ] && [ "$(st_field "$MON_DIR" reason)" = none ]; then
	pass "healthy router: state=ok reason=none (ssh22=$(st_field "$MON_DIR" ssh22), sample=ok)"
else
	fail "healthy router: state=$(st_field "$MON_DIR" state) reason=$(st_field "$MON_DIR" reason)"
fi

mon_case icmp-once 4 first-miss ok
if [ "$(st_field "$MON_DIR" state)" = ok ] && [ "$(st_field "$MON_DIR" reason)" = none ]; then
	pass "one missed ICMP reply with SSH healthy is not a stop condition (ping_streak=$(st_field "$MON_DIR" ping_streak))"
else
	fail "one ICMP miss became critical: state=$(st_field "$MON_DIR" state) reason=$(st_field "$MON_DIR" reason)"
fi

mon_case icmp-down 6 down ok
if [ "$(st_field "$MON_DIR" state)" = critical ] && matches "$(st_field "$MON_DIR" reason)" icmp-loss; then
	pass "persistent ICMP loss is a stop condition: $(st_field "$MON_DIR" reason)"
else
	fail "persistent ICMP loss: state=$(st_field "$MON_DIR" state) reason=$(st_field "$MON_DIR" reason)"
fi

# A connection attempt to a closed loopback port is refused only after the probe's
# own 3 s timeout here, so this case needs more iterations than the others.
mon_case ssh-loss 14 up ok 1 600 18461
if [ "$(st_field "$MON_DIR" state)" = critical ] && matches "$(st_field "$MON_DIR" reason)" ssh-loss; then
	pass "no TCP connection to the SSH port is a stop condition: $(st_field "$MON_DIR" reason)"
else
	fail "SSH loss: state=$(st_field "$MON_DIR" state) reason=$(st_field "$MON_DIR" reason)"
fi

for spec in "wan:wan-down:wan-down" "wanping:wanping-fail:wan-ping-failed" "dns:dns-fail:dns-failed"; do
	name=${spec%%:*}
	rest=${spec#*:}
	mode=${rest%%:*}
	want=${rest#*:}
	mon_case "$name" 3 up "$mode"
	got=$(st_field "$MON_DIR" reason)
	if [ "$(st_field "$MON_DIR" state)" = critical ] && matches "$got" "$want"; then
		pass "device reports $name trouble: state=critical reason=$got"
	else
		fail "$name trouble: state=$(st_field "$MON_DIR" state) reason=$got"
	fi
done

mon_case reboot 6 up reboot
if [ "$(st_field "$MON_DIR" state)" = critical ] && matches "$(st_field "$MON_DIR" reason)" reboot &&
	[ -f "$MON_DIR/REBOOT-DETECTED" ]; then
	pass "boot_id change is a stop condition: $(st_field "$MON_DIR" reason), REBOOT-DETECTED written"
else
	fail "reboot: state=$(st_field "$MON_DIR" state) reason=$(st_field "$MON_DIR" reason)"
fi

mon_case sample-fail 5 up fail
if [ "$(st_field "$MON_DIR" state)" = critical ] && matches "$(st_field "$MON_DIR" reason)" ssh-sample-failed; then
	pass "control cycles that cannot complete are a stop condition: $(st_field "$MON_DIR" reason)"
else
	fail "failing control cycles: state=$(st_field "$MON_DIR" state) reason=$(st_field "$MON_DIR" reason)"
fi

# A monitor that cannot vouch for the router reports unknown, never ok. The next
# cycle is beyond SAMPLE_MAX_AGE, the same state as a monitor whose samples
# stopped arriving.
mon_case stale 6 up ok 100000 1
if [ "$(st_field "$MON_DIR" state)" = unknown ]; then
	pass "stale control cycle: state=unknown (sample_age=$(st_field "$MON_DIR" sample_age))"
else
	fail "stale control cycle: state=$(st_field "$MON_DIR" state)"
fi

# --------------------------------------------------------------------------
# monitor.sh: a cycle is only successful when every mandatory field is there
# --------------------------------------------------------------------------
echo
echo "== control-cycle completeness =="

# mon_line_case NAME LINE [DURATION] — one sample is produced, and its exact text
# is the line given here. Only the first iteration samples, so a single incomplete
# cycle is observed instead of a streak that would legitimately become critical.
mon_line_case() {
	name=$1
	line=$2
	dur=${3:-3}
	dir=$W/mon/$name
	rm -rf "$dir"
	mkdir -p "$dir"
	printf 'up\n' >"$dir/ping.mode"
	printf '%s\n' "$line" >"$dir/sample.line"
	DIAG=$dir ROUTER=127.0.0.1 SSH_PORT=$SSH_PORT INTERVAL=1 \
		SAMPLE_EVERY=100000 LOGREAD_EVERY=100000 \
		PING_FAIL_LIMIT=3 SSH_FAIL_LIMIT=3 SAMPLE_FAIL_LIMIT=2 SAMPLE_MAX_AGE=600 \
		SSH_EXE=$BIN/fake-ssh MON_STATE=$dir PATH="$BIN:$PATH" \
		sh "$MON" >>"$dir/monitor.log" 2>&1 &
	MONRUN_PID=$!
	sleep "$dur"
	: >"$dir/STOP"
	wait "$MONRUN_PID" 2>/dev/null
	MONRUN_PID=""
	MON_DIR=$dir
}

valid_line='boot=11111111-aaaa-bbbb-cccc-000000000001 uptime=1000 load=0.1 mem=120000 wan_up=1 wanping=yes dns=yes xray=no'
mon_line_case full "$valid_line"
if [ "$(st_field "$MON_DIR" state)" = ok ] && [ "$(st_field "$MON_DIR" sample)" = ok ]; then
	pass "a complete cycle publishes state=ok"
else
	fail "a complete cycle: state=$(st_field "$MON_DIR" state) sample=$(st_field "$MON_DIR" sample)"
fi

for spec in \
	"no-boot:uptime=1000 wan_up=1 wanping=yes dns=yes xray=no" \
	"no-wan-up:boot=11111111-aaaa-bbbb-cccc-000000000001 uptime=1000 wanping=yes dns=yes xray=no" \
	"no-wanping:boot=11111111-aaaa-bbbb-cccc-000000000001 uptime=1000 wan_up=1 dns=yes xray=no" \
	"no-dns:boot=11111111-aaaa-bbbb-cccc-000000000001 uptime=1000 wan_up=1 wanping=yes xray=no" \
	"empty-boot:boot= wan_up=1 wanping=yes dns=yes xray=no" \
	"empty-wan-up:boot=11111111-aaaa-bbbb-cccc-000000000001 wan_up= wanping=yes dns=yes xray=no" \
	"empty-dns:boot=11111111-aaaa-bbbb-cccc-000000000001 wan_up=1 wanping=yes dns= xray=no" \
	"bad-wan-up:boot=11111111-aaaa-bbbb-cccc-000000000001 wan_up=yes wanping=yes dns=yes xray=no" \
	"bad-dns:boot=11111111-aaaa-bbbb-cccc-000000000001 wan_up=1 wanping=yes dns=2 xray=no" \
	"bad-boot:boot=zz wan_up=1 wanping=yes dns=yes xray=no" \
	"bad-boot-dashes:boot=-------- wan_up=1 wanping=yes dns=yes xray=no" \
	"bad-boot-shift:boot=1111111-1aaaa-bbbb-cccc-000000000001 wan_up=1 wanping=yes dns=yes xray=no" \
	"bad-boot-suffix:boot=11111111-aaaa-bbbb-cccc-000000000001zz wan_up=1 wanping=yes dns=yes xray=no" \
	"empty-wanping:boot=11111111-aaaa-bbbb-cccc-000000000001 wan_up=1 wanping= dns=yes xray=no" \
	"bad-wanping:boot=11111111-aaaa-bbbb-cccc-000000000001 wan_up=1 wanping=maybe dns=yes xray=no"; do
	name=${spec%%:*}
	line=${spec#*:}
	mon_line_case "$name" "$line"
	if [ "$(st_field "$MON_DIR" state)" = unknown ] &&
		[ "$(st_field "$MON_DIR" reason)" = none ] &&
		[ "$(st_field "$MON_DIR" sample)" = failed ]; then
		pass "$name: state=unknown, sample=failed, and no confirmed fault is claimed"
	else
		fail "$name: state=$(st_field "$MON_DIR" state) reason=$(st_field "$MON_DIR" reason) sample=$(st_field "$MON_DIR" sample)"
	fi
done

mon_line_case no-dns-values "boot=11111111-aaaa-bbbb-cccc-000000000001 uptime=1000 wan_up=1 wanping=yes xray=no" 3
if [ "$(st_field "$MON_DIR" wan_up)" = "-" ] && [ "$(st_field "$MON_DIR" dns)" = "-" ]; then
	pass "an incomplete cycle publishes no measured value instead of a stale one"
else
	fail "an incomplete cycle published wan_up=$(st_field "$MON_DIR" wan_up) dns=$(st_field "$MON_DIR" dns)"
fi

# --------------------------------------------------------------------------
# stage2b.sh: the monitor gate
# --------------------------------------------------------------------------
echo
echo "== orchestrator monitor gate =="

mon_status_ok() {
	cat <<EOF
ts=$(date +%s)
iter=10
state=ok
reason=none
since=0
ping=yes
ping_streak=0
ssh22=yes
ssh_streak=0
sample=ok
sample_age=3
sample_fail_streak=0
boot=11111111-aaaa-bbbb-cccc-000000000001
wan_up=1
wanping=yes
dns=yes
xray=no
EOF
}

rc_of() { printf '%s\n' "$1" | sed -n 's/^rc=//p' | tail -n 1; }

# lib NAME STATUS_TEXT EXPRESSION — run an expression against the sourced
# orchestrator, with a status file (or none when STATUS_TEXT is "-").
lib() {
	st=$W/gate/$1
	rm -rf "$st"
	mkdir -p "$st/out"
	[ "$2" = "-" ] || printf '%s\n' "$2" >"$st/monitor.status"
	FAKE_STATE=$st OUT=$st/out RUNLOG=$st/out/run.log WSL_DIAG=$st/out/diag \
		FAKE_MONITOR_UNIT=${FAKE_MONITOR_UNIT:-active} PATH="$BIN:$PATH" \
		bash -c ". '$ORCH' >/dev/null 2>&1; $3" 2>&1
}

out=$(lib gate-ok "$(mon_status_ok)" 'monitor_ok; rc=$?; echo "rc=$rc"; echo "reason=$MONITOR_REASON"')
if [ "$(rc_of "$out")" = 0 ]; then
	pass "a healthy status passes the gate"
else
	fail "a healthy status was refused: $(printf '%s' "$out" | tr '\n' ' ')"
fi

critical_status=$(mon_status_ok | sed 's/^state=ok$/state=critical/; s/^reason=none$/reason=wan-down/')
out=$(lib gate-critical "$critical_status" 'monitor_ok; rc=$?; echo "rc=$rc"; echo "reason=$MONITOR_REASON"')
if [ "$(rc_of "$out")" = 1 ] && printf '%s' "$out" | grep -q 'critical event: wan-down'; then
	pass "a fresh status with a critical event is refused, and names it"
else
	fail "a critical status passed the gate: $(printf '%s' "$out" | tr '\n' ' ')"
fi

out=$(lib gate-stale "$(mon_status_ok | sed "s/^ts=.*/ts=$(( $(date +%s) - 300 ))/")" 'monitor_ok; rc=$?; echo "rc=$rc"; echo "reason=$MONITOR_REASON"')
if [ "$(rc_of "$out")" = 1 ] && printf '%s' "$out" | grep -q 'old'; then
	pass "a stale status is refused (a stopped monitor is detected)"
else
	fail "a stale status passed the gate: $(printf '%s' "$out" | tr '\n' ' ')"
fi

out=$(lib gate-sample "$(mon_status_ok | sed 's/^sample=ok$/sample=failed/')" 'monitor_ok; rc=$?; echo "rc=$rc"; echo "reason=$MONITOR_REASON"')
if [ "$(rc_of "$out")" = 1 ] && printf '%s' "$out" | grep -q 'control cycle'; then
	pass "a fresh heartbeat with a failed control cycle is refused"
else
	fail "a failed control cycle passed the gate: $(printf '%s' "$out" | tr '\n' ' ')"
fi

out=$(lib gate-old-sample "$(mon_status_ok | sed 's/^sample_age=3$/sample_age=999/')" 'monitor_ok; rc=$?; echo "rc=$rc"; echo "reason=$MONITOR_REASON"')
if [ "$(rc_of "$out")" = 1 ]; then
	pass "an outdated control cycle is refused"
else
	fail "an outdated control cycle passed the gate"
fi

out=$(lib gate-no-status - 'monitor_ok; rc=$?; echo "rc=$rc"; echo "reason=$MONITOR_REASON"')
if [ "$(rc_of "$out")" = 1 ]; then
	pass "a missing status file is refused"
else
	fail "a missing status file passed the gate"
fi

out=$(FAKE_MONITOR_UNIT=inactive lib gate-unit "$(mon_status_ok)" 'monitor_ok; rc=$?; echo "rc=$rc"; echo "reason=$MONITOR_REASON"')
if [ "$(rc_of "$out")" = 1 ] && printf '%s' "$out" | grep -q 'not active'; then
	pass "an inactive monitor unit is refused even with a fresh status"
else
	fail "an inactive monitor unit passed the gate: $(printf '%s' "$out" | tr '\n' ' ')"
fi

# A reboot is also detected from the sentinel the monitor writes, independently of
# the status fields.
st=$W/gate/gate-reboot
rm -rf "$st"
mkdir -p "$st/out"
mon_status_ok >"$st/monitor.status"
: >"$st/REBOOT-DETECTED"
out=$(FAKE_STATE=$st OUT=$st/out RUNLOG=$st/out/run.log WSL_DIAG=$st/out/diag PATH="$BIN:$PATH" \
	bash -c ". '$ORCH' >/dev/null 2>&1; monitor_ok; rc=\$?; echo rc=\$rc; echo reason=\$MONITOR_REASON" 2>&1)
if [ "$(rc_of "$out")" = 1 ] && printf '%s' "$out" | grep -q 'reboot'; then
	pass "a recorded reboot sentinel is refused"
else
	fail "a recorded reboot sentinel passed the gate: $(printf '%s' "$out" | tr '\n' ' ')"
fi

# The new monitor state is refused too: unknown means the router's health was not
# established, so the scenario must not start or continue.
out=$(lib gate-unknown "$(mon_status_ok | sed 's/^state=ok$/state=unknown/')" 'monitor_ok; rc=$?; echo "rc=$rc"; echo "reason=$MONITOR_REASON"')
if [ "$(rc_of "$out")" = 1 ] && printf '%s' "$out" | grep -q 'cannot be established'; then
	pass "an unknown monitor state is refused, naming the reason"
else
	fail "an unknown monitor state passed the gate: $(printf '%s' "$out" | tr '\n' ' ')"
fi

# --------------------------------------------------------------------------
# stage2b.sh: the recovery path
# --------------------------------------------------------------------------
echo
echo "== recovery path =="

report_field() { sed -n "s/^$2=//p" "$1/out/recovery.log" 2>/dev/null | tail -n 1; }
call_count() { cat "$1/state/calls.$2" 2>/dev/null || echo 0; }

# orch_fixture NAME STATUS_TEXT — a fresh preflight record, monitored run and
# diagnostics directory. ORCH_DIR carries the path.
orch_fixture() {
	name=$1
	status=$2
	dir=$W/orch/$name
	rm -rf "$dir"
	mkdir -p "$dir/state" "$dir/out/stage" "$dir/diag"
	printf '192.168.1.132\n' >"$dir/out/server-addr.txt"
	printf '12d9e67b4f0b0852b2fb420a26018649ffce47bd4da3712ff882cd93754e0f92\n' >"$dir/out/payload.sha256"
	if [ "$status" = ok ]; then
		mon_status_ok >"$dir/state/monitor.status"
	else
		printf '%s\n' "$status" >"$dir/state/monitor.status"
	fi
	ORCH_DIR=$dir
}

# orch_case NAME STATUS_TEXT [ENV ASSIGNMENT...] — one full `run` against the
# stand-ins. ORCH_RC and ORCH_DIR carry the result.
orch_case() {
	name=$1
	status=$2
	shift 2
	orch_fixture "$name" "$status"
	FAKE_STATE=$ORCH_DIR/state FAKE_STAGE=$ORCH_DIR/out/stage OUT=$ORCH_DIR/out \
		RUNLOG=$ORCH_DIR/out/run.log WSL_DIAG=$ORCH_DIR/diag \
		PATH="$BIN:$PATH" env "$@" \
		bash "$ORCH" run "$SCENARIO" "$TOKEN" "$PORT" "$SOCKS" tcp \
		>>"$ORCH_DIR/stdout" 2>&1
	ORCH_RC=$?
}

orch_case happy ok
if [ "$ORCH_RC" = 0 ] && grep -q 'PASSED' "$ORCH_DIR/stdout" && [ ! -f "$ORCH_DIR/out/recovery.log" ]; then
	pass "healthy run ends PASSED with exit 0, no recovery and one WSL2 stop"
else
	fail "healthy run: exit $ORCH_RC, tail: $(tail -3 "$ORCH_DIR/stdout" | tr '\n' ' ')"
fi
if [ "$(call_count "$ORCH_DIR" stop)" = 1 ] && [ "$(call_count "$ORCH_DIR" start)" = 1 ]; then
	pass "healthy run: the units were started once and stopped once"
else
	fail "healthy run: start=$(call_count "$ORCH_DIR" start) stop=$(call_count "$ORCH_DIR" stop)"
fi

# A checksum mismatch after the server units exist used to call `die` and skip the
# cleanup entirely.
orch_case sha ok FAKE_FAIL=sha
if [ "$ORCH_RC" = 2 ] && contains "$(report_field "$ORCH_DIR" reason)" "checksum mismatch" &&
	[ "$(report_field "$ORCH_DIR" device_cleanup)" = ok ] &&
	[ "$(report_field "$ORCH_DIR" wsl2_cleanup)" = ok ] &&
	[ "$(report_field "$ORCH_DIR" status)" = ok ] &&
	[ "$(call_count "$ORCH_DIR" stop)" = 1 ]; then
	pass "SHA-256 mismatch after the units started: recovery ran, device and WSL2 verified, units stopped"
else
	fail "SHA-256 mismatch: exit $ORCH_RC, reason=$(report_field "$ORCH_DIR" reason), status=$(report_field "$ORCH_DIR" status)"
fi

orch_case transfer ok FAKE_FAIL=transfer
if [ "$ORCH_RC" = 2 ] && contains "$(report_field "$ORCH_DIR" reason)" "scp of the binary failed" &&
	[ "$(report_field "$ORCH_DIR" status)" = ok ] && [ "$(call_count "$ORCH_DIR" stop)" = 1 ]; then
	pass "failed transfer after the units started: recovery ran and verified"
else
	fail "failed transfer: exit $ORCH_RC, reason=$(report_field "$ORCH_DIR" reason)"
fi

# A failed device cleanup must not stop the WSL2 units from being stopped, and it
# must not be reported as a successful rollback.
orch_case cleanup-fail ok FAKE_FAIL=cleanup
if [ "$ORCH_RC" = 3 ] &&
	[ "$(report_field "$ORCH_DIR" device_cleanup)" = failed ] &&
	[ "$(report_field "$ORCH_DIR" wsl2_cleanup)" = ok ] &&
	[ "$(report_field "$ORCH_DIR" status)" = "incomplete:device" ] &&
	[ "$(call_count "$ORCH_DIR" stop)" = 1 ]; then
	pass "device cleanup failure still stops the WSL2 units; status incomplete:device, not success"
else
	fail "device cleanup failure: exit $ORCH_RC, device=$(report_field "$ORCH_DIR" device_cleanup), wsl2=$(report_field "$ORCH_DIR" wsl2_cleanup), status=$(report_field "$ORCH_DIR" status)"
fi

# A failed WSL2 stop must not stop the diagnostics from being saved.
orch_case wsl-fail ok FAKE_FAIL=wsl-stop
if [ "$ORCH_RC" = 3 ] &&
	[ "$(report_field "$ORCH_DIR" wsl2_cleanup)" = failed ] &&
	[ "$(report_field "$ORCH_DIR" device_cleanup)" = ok ] &&
	[ -f "$ORCH_DIR/out/recovery.log" ] &&
	[ "$(report_field "$ORCH_DIR" status)" = "incomplete:wsl2" ]; then
	pass "WSL2 stop failure: the report is still written; status incomplete:wsl2"
else
	fail "WSL2 stop failure: exit $ORCH_RC, status=$(report_field "$ORCH_DIR" status), report=$([ -f "$ORCH_DIR/out/recovery.log" ] && echo present || echo missing)"
fi

# A failed diagnostics copy is reported, never masked.
orch_case sync-fail ok FAKE_FAIL=sha FAKE_SYNC_FAIL=1
if [ "$ORCH_RC" = 3 ] && [ "$(report_field "$ORCH_DIR" diagnostics)" = failed ] &&
	[ "$(report_field "$ORCH_DIR" status)" = "incomplete:diagnostics" ]; then
	pass "a failed diagnostics copy makes the recovery incomplete:diagnostics"
else
	fail "failed diagnostics copy: exit $ORCH_RC, diagnostics=$(report_field "$ORCH_DIR" diagnostics), status=$(report_field "$ORCH_DIR" status)"
fi

# An unreachable router is not retried: the cleanup is attempted once, the probe
# once, and the report says the remote state is unconfirmed.
orch_case router-lost ok FAKE_SSH_FAIL_AFTER=3
ssh_calls=$(cat "$ORCH_DIR/state/ssh.calls" 2>/dev/null || echo 0)
if [ "$ORCH_RC" = 3 ] && [ "$(report_field "$ORCH_DIR" device_cleanup)" = failed ] &&
	[ "$(report_field "$ORCH_DIR" status)" = "incomplete:device" ] &&
	[ "$ssh_calls" -le 7 ] &&
	grep -q 'probe=unavailable' "$ORCH_DIR/out/recovery.log"; then
	pass "an unreachable router: one cleanup attempt, one probe ($ssh_calls SSH calls in total), remote state unconfirmed"
else
	fail "unreachable router: exit $ORCH_RC, ssh calls=$ssh_calls, status=$(report_field "$ORCH_DIR" status)"
fi

# An unidentified process and foreign files are never touched: the orchestrator
# has no destructive command of its own, and the recovery leaves them alone.
sleep 300 &
DECOY_PID=$!
printf 'operator data\n' >"$W/orch/foreign-file.txt"
orch_case decoy ok FAKE_FAIL=sha
if kill -0 "$DECOY_PID" 2>/dev/null && [ -f "$W/orch/foreign-file.txt" ]; then
	pass "a foreign process and a foreign file survive a recovery untouched"
else
	fail "the recovery disturbed a foreign process or file"
fi
kill "$DECOY_PID" 2>/dev/null
wait "$DECOY_PID" 2>/dev/null
DECOY_PID=""

if grep -nE '(^|[;&|][[:space:]]*)(kill|pkill|killall)([[:space:]]|$)|(^|[;&|][[:space:]]*)rm[[:space:]]+-[a-zA-Z]*r' "$ORCH" "$MON" >/dev/null 2>&1; then
	fail "the orchestrator or the monitor carries a process- or path-selecting destructive command"
else
	pass "neither script carries a kill, pkill, killall or rm -rf of its own"
fi

# A critical monitor before the scenario stops the run before any resource exists.
orch_case monitor-critical "$critical_status"
if [ "$ORCH_RC" = 2 ] && [ ! -f "$ORCH_DIR/state/calls.start" ] && [ ! -f "$ORCH_DIR/state/ssh.calls" ]; then
	pass "a critical monitor refuses the scenario before any resource exists (no device contact, no unit)"
else
	fail "critical monitor before the run: exit $ORCH_RC, start=$(call_count "$ORCH_DIR" start), ssh=$(cat "$ORCH_DIR/state/ssh.calls" 2>/dev/null || echo 0)"
fi

# Explicit recovery is idempotent: two invocations on a clean token both verify.
dir=$W/orch/recover-twice
rm -rf "$dir"
mkdir -p "$dir/state" "$dir/out" "$dir/diag"
mon_status_ok >"$dir/state/monitor.status"
FAKE_STATE=$dir/state OUT=$dir/out RUNLOG=$dir/out/run.log WSL_DIAG=$dir/diag PATH="$BIN:$PATH" \
	bash "$ORCH" recover "$TOKEN" "$SCENARIO" "$PORT" >>"$dir/stdout" 2>&1
rc1=$?
FAKE_STATE=$dir/state OUT=$dir/out RUNLOG=$dir/out/run.log WSL_DIAG=$dir/diag PATH="$BIN:$PATH" \
	bash "$ORCH" recover "$TOKEN" "$SCENARIO" "$PORT" >>"$dir/stdout" 2>&1
rc2=$?
if [ "$rc1" = 0 ] && [ "$rc2" = 0 ] &&
	grep -q 'device_cleanup=ok' "$dir/out/recovery.log" &&
	grep -q 'status=ok' "$dir/out/recovery.log"; then
	pass "a repeated explicit recovery verifies again and damages nothing (exit 0, 0)"
else
	fail "repeated explicit recovery: exit $rc1 then $rc2, status=$(report_field "$dir" status)"
fi

# Within one run the recovery does not run twice: the state it already restored is
# not acted on again.
dir=$W/orch/recover-once
rm -rf "$dir"
mkdir -p "$dir/state" "$dir/out" "$dir/diag"
mon_status_ok >"$dir/state/monitor.status"
out=$(FAKE_STATE=$dir/state OUT=$dir/out RUNLOG=$dir/out/run.log WSL_DIAG=$dir/diag \
	PATH="$BIN:$PATH" bash -c ". '$ORCH' >/dev/null 2>&1
	RUN_TOKEN=$TOKEN; RUN_SCENARIO=$SCENARIO; RUN_PORT=$PORT; RESOURCES=1
	RECOVERY_REASON='selftest'; recover_all; echo first=\$?; recover_all; echo second=\$?" 2>&1)
if printf '%s' "$out" | grep -q 'first=0' &&
	printf '%s' "$out" | grep -q 'second=0' &&
	[ "$(cat "$dir/state/calls.stop")" = 1 ]; then
	pass "the recovery path runs once per invocation; a second call is a no-op"
else
	fail "the recovery path ran twice: $(printf '%s' "$out" | tr '\n' ' '), stop calls=$(cat "$dir/state/calls.stop" 2>/dev/null || echo 0)"
fi

echo
echo "== signals during the recovery =="

# The first signal starts the existing recovery; every later one must be
# discarded. The device cleanup of this fixture sleeps for FAKE_SLOW seconds, so
# the signals arrive while the recovery is running rather than before it starts.
# A background job of a non-interactive shell has INT and QUIT set to ignore, so
# `env --default-signal` restores their default disposition before the run: without
# it a SIGINT test would prove nothing.
sig_case() { # name, signal
	name=$1
	sig=$2
	orch_fixture "$name" ok
	FAKE_STATE=$ORCH_DIR/state FAKE_STAGE=$ORCH_DIR/out/stage OUT=$ORCH_DIR/out \
		RUNLOG=$ORCH_DIR/out/run.log WSL_DIAG=$ORCH_DIR/diag \
		PATH="$BIN:$PATH" FAKE_FAIL=sha FAKE_SLOW=3 \
		env --default-signal=INT --default-signal=TERM \
		bash "$ORCH" run "$SCENARIO" "$TOKEN" "$PORT" "$SOCKS" tcp \
		>>"$ORCH_DIR/stdout" 2>&1 &
	SIG_PID=$!
	sleep 2
	kill -"$sig" "$SIG_PID" 2>/dev/null
	sleep 0.4
	kill -INT "$SIG_PID" 2>/dev/null
	sleep 0.2
	kill -TERM "$SIG_PID" 2>/dev/null
	wait "$SIG_PID" 2>/dev/null
	SIG_RC=$?
	SIG_PID=""
}

for sc in "sig-int:INT" "sig-term:TERM"; do
	name=${sc%%:*}
	sig=${sc#*:}
	sig_case "$name" "$sig"
	if [ "$SIG_RC" = 2 ] &&
		[ "$(report_field "$ORCH_DIR" device_cleanup)" = ok ] &&
		[ "$(report_field "$ORCH_DIR" wsl2_cleanup)" = ok ] &&
		[ "$(report_field "$ORCH_DIR" diagnostics)" = ok ] &&
		[ "$(report_field "$ORCH_DIR" status)" = ok ] &&
		[ "$(call_count "$ORCH_DIR" stop)" = 1 ] &&
		[ -f "$ORCH_DIR/diag/logs/recovery.log" ] &&
		[ "$(grep -c 'recovery: token' "$ORCH_DIR/stdout")" -eq 1 ]; then
		pass "SIG$sig during the recovery: it completed, status ok, exit 2, units stopped once, report copied"
	else
		fail "SIG$sig during the recovery: exit $SIG_RC, device=$(report_field "$ORCH_DIR" device_cleanup), wsl2=$(report_field "$ORCH_DIR" wsl2_cleanup), diagnostics=$(report_field "$ORCH_DIR" diagnostics), recoveries=$(grep -c 'recovery: token' "$ORCH_DIR/stdout")"
	fi
done

# The explicit recovery is the start and the end of the same window: the signals
# are sent as it begins and while it is completing, and the verdict must still be
# written and copied.
orch_fixture sig-recover ok
FAKE_STATE=$ORCH_DIR/state FAKE_STAGE=$ORCH_DIR/out/stage OUT=$ORCH_DIR/out \
	RUNLOG=$ORCH_DIR/out/run.log WSL_DIAG=$ORCH_DIR/diag \
	PATH="$BIN:$PATH" FAKE_SLOW=3 \
	env --default-signal=INT --default-signal=TERM \
	bash "$ORCH" recover "$TOKEN" "$SCENARIO" "$PORT" \
	>>"$ORCH_DIR/stdout" 2>&1 &
RECOVER_PID=$!
sleep 1
kill -INT "$RECOVER_PID" 2>/dev/null
sleep 1
kill -TERM "$RECOVER_PID" 2>/dev/null
sleep 1.5
kill -INT "$RECOVER_PID" 2>/dev/null
wait "$RECOVER_PID" 2>/dev/null
RECOVER_RC=$?
RECOVER_PID=""
if [ "$RECOVER_RC" = 0 ] &&
	[ "$(report_field "$ORCH_DIR" device_cleanup)" = ok ] &&
	[ "$(report_field "$ORCH_DIR" wsl2_cleanup)" = ok ] &&
	[ "$(report_field "$ORCH_DIR" diagnostics)" = ok ] &&
	[ "$(report_field "$ORCH_DIR" status)" = ok ] &&
	[ -f "$ORCH_DIR/diag/logs/recovery.log" ]; then
	pass "an explicit recovery survives signals at its start, in the middle and at its end: status ok, exit 0"
else
	fail "an explicit recovery under signals: exit $RECOVER_RC, device=$(report_field "$ORCH_DIR" device_cleanup), wsl2=$(report_field "$ORCH_DIR" wsl2_cleanup), diagnostics=$(report_field "$ORCH_DIR" diagnostics), status=$(report_field "$ORCH_DIR" status)"
fi

echo
echo "== summary =="
printf 'PASS: %s  FAIL: %s\n' "$PASS" "$FAIL"
[ "$FAIL" -eq 0 ] || { echo "RESULT: FAILED"; exit 1; }
echo "RESULT: stage-2b stop conditions and recovery behave as documented (no router was contacted)"
