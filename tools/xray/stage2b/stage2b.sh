#!/usr/bin/env bash
# Stage 2B orchestrator. Runs in the Windows workspace (Git Bash) and drives both
# environments explicitly: WSL2 work goes through `wsl.exe`, device work through
# the approved `ssh ax3000t` alias. Commands are never crossed between them.
#
# Phases implement analysis/78-xray-build-integration.md 13.5. This file adds no
# new test: it executes that sequence, one scenario at a time, with the external
# monitor of the task's section 5 around it.
#
# Two exit paths exist, and which one is used is decided by RESOURCES:
#
#   die REASON        a refusal before any temporary resource was created
#                     (usage, a stale preflight record, a monitor that cannot
#                     vouch for the router). Nothing has to be cleaned up.
#   abort_run REASON  every failure after the first temporary resource. It runs
#                     the single recovery path, which cleans both environments
#                     independently, saves the diagnostics whatever happened, and
#                     exits 2 when the recovery verified and 3 when it did not.
#
# No function past the first resource calls exit on its own: they return a status
# and the caller decides, so one failed cleanup can never skip the next step.
#
# Usage:
#   stage2b.sh preflight
#   stage2b.sh monitor-start | monitor-stop
#   stage2b.sh run SCENARIO TOKEN PORT SOCKS_PORT [TRANSPORT]
#   stage2b.sh recover TOKEN SCENARIO PORT
#   stage2b.sh status
set -u -o pipefail

# Git Bash would otherwise rewrite the absolute WSL2 paths in these arguments
# into Windows paths before wsl.exe sees them.
export MSYS2_ARG_CONV_EXCL='*'

REPO=${REPO:-$(cd "$(dirname "$0")/../../.." && pwd)}
OUT=${OUT:-$REPO/.task78-2b/out}
RUNLOG=${RUNLOG:-$OUT/run.log}
WSL_DISTRO=${WSL_DISTRO:-Ubuntu-24.04}
WSL_REPO=${WSL_REPO:-/home/user/work/vpn-manager-openwrt}
WSL_SIDE="$WSL_REPO/tools/xray/stage2b/wsl-side.sh"
WSL_DIAG=${WSL_DIAG:-/home/user/work/task78-stage2b}
DEV=${DEV:-ax3000t}
ARM64_SHA256_EXPECTED=1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca
PAYLOAD="$OUT/payload.sha256"
BUDGET=180

# The monitor must have published a result at most this many seconds ago, and its
# last successful control cycle must be at most this old. The second limit is
# longer than one sample interval, so one slow SSH sample is not a failure.
MONITOR_UNIT=task78-2b-monitor
MONITOR_MAX_AGE=${MONITOR_MAX_AGE:-60}
MONITOR_SAMPLE_MAX_AGE=${MONITOR_SAMPLE_MAX_AGE:-150}
MONITOR_START_TIMEOUT=${MONITOR_START_TIMEOUT:-90}

# Run state, read by the recovery path.
RUN_TOKEN=""
RUN_SCENARIO=""
RUN_PORT=""
RESOURCES=0
RECOVERY_DONE=0
RECOVERY_STATUS=none
RECOVERY_REASON=""
DEVICE_CLEANUP_RESULT=not-attempted
WSL_CLEANUP_RESULT=not-attempted
DIAGNOSTICS_RESULT=not-attempted

prepare_out() {
	mkdir -p "$OUT" 2>/dev/null || return 1
	return 0
}

log() {
	printf '%s %s\n' "$(date -u +%FT%TZ)" "$*" | tee -a "$RUNLOG"
}

# The Windows path of a directory in the workspace, mapped to the WSL2 view of
# the same directory. wsl.exe rewrites Unix-looking arguments itself, so a path
# is never handed to WSL2 and converted back. Outside Git Bash `pwd -W` does not
# exist and the directory is already a Unix path, which needs no mapping; that is
# what lets the self-test run this function on the build host unchanged.
to_wsl_path() {
	local win drive rest
	win=$(cd "$1" && pwd -W 2>/dev/null) || win=$(cd "$1" && pwd -P) || return 1
	case "$win" in
	/*) printf '%s\n' "$win" ; return 0 ;;
	esac
	drive=$(printf '%s' "${win:0:1}" | tr 'A-Z' 'a-z')
	rest=$(printf '%s' "${win:2}" | tr '\\' '/')
	printf '/mnt/%s%s\n' "$drive" "$rest"
}

die() {
	log "FAIL: $*"
	exit 1
}

wslrun() {
	wsl.exe -d "$WSL_DISTRO" -- bash "$WSL_SIDE" "$@"
}

dev() {
	ssh -o BatchMode=yes -o ConnectTimeout=15 "$DEV" "$@"
}

# Synchronise the host-side transcript to WSL2 after every phase, so that a lost
# router or a lost Windows process cannot take the diagnostics with it. Returns
# non-zero when the copy did not happen: the recovery path reports that instead of
# claiming the diagnostics were saved.
sync_logs() {
	local wsl_out
	wsl_out=$(to_wsl_path "$OUT") || return 1
	wsl.exe -d "$WSL_DISTRO" -- bash -c \
		"mkdir -p '$WSL_DIAG/logs' && cp -f '$wsl_out'/*.log '$WSL_DIAG/logs/' 2>/dev/null; test -f '$WSL_DIAG/logs/run.log'" \
		>/dev/null 2>&1
}

host_sha() {
	sha256sum "$1" | awk '{print $1}'
}

# --------------------------------------------------------------------------
# Monitor status — the machine-readable result, never the heartbeat
# --------------------------------------------------------------------------
MONITOR_REASON=""

# One key from a key=value text.
kv() {
	printf '%s\n' "$1" | sed -n "s/^$2=//p" | tail -n 1
}

monitor_status_raw() {
	wsl.exe -d "$WSL_DISTRO" -- bash -c "cat '$WSL_DIAG/monitor.status' 2>/dev/null" | tr -d '\r'
}

# A fresh heartbeat is not evidence: the heartbeat is written every iteration,
# including the ones whose control cycle failed. The decision uses the published
# state, the last control cycle and the liveness of the monitor unit.
monitor_ok() {
	MONITOR_REASON=""
	local st state reason ts now age sample sample_age unit reboot
	st=$(monitor_status_raw)
	if [ -z "$st" ]; then
		MONITOR_REASON="the monitor published no status file"
		return 1
	fi
	state=$(kv "$st" state)
	reason=$(kv "$st" reason)
	ts=$(kv "$st" ts)
	sample=$(kv "$st" sample)
	sample_age=$(kv "$st" sample_age)
	case "$ts" in
	'' | *[!0-9]*)
		MONITOR_REASON="the monitor status carries no timestamp"
		return 1
		;;
	esac
	now=$(date +%s)
	age=$((now - ts))
	[ "$age" -ge 0 ] || age=0
	if [ "$age" -gt "$MONITOR_MAX_AGE" ]; then
		MONITOR_REASON="the monitor status is ${age}s old (limit ${MONITOR_MAX_AGE}s); the monitor may have stopped and its last result cannot be trusted"
		return 1
	fi
	unit=$(wsl.exe -d "$WSL_DISTRO" -- bash -c "systemctl --user is-active $MONITOR_UNIT 2>/dev/null" | tr -d '\r')
	if [ "$unit" != "active" ]; then
		MONITOR_REASON="the monitor unit is '${unit:-unknown}', not active"
		return 1
	fi
	reboot=$(wsl.exe -d "$WSL_DISTRO" -- bash -c "test -e '$WSL_DIAG/REBOOT-DETECTED' && echo yes || echo no" | tr -d '\r')
	if [ "$reboot" != "no" ]; then
		MONITOR_REASON="the monitor recorded an unexpected reboot"
		return 1
	fi
	case "$state" in
	ok) ;;
	critical)
		MONITOR_REASON="the monitor reported a critical event: $reason (status ${age}s old)"
		return 1
		;;
	*)
		MONITOR_REASON="the monitor state is '${state:-unknown}' (last control cycle: ${sample:-unknown}); the router's state cannot be established"
		return 1
		;;
	esac
	if [ "$reason" != "none" ]; then
		MONITOR_REASON="the monitor latched the critical event '$reason'"
		return 1
	fi
	case "$sample_age" in
	'' | *[!0-9]*)
		MONITOR_REASON="the monitor has no successful control cycle yet"
		return 1
		;;
	esac
	if [ "$sample_age" -gt "$MONITOR_SAMPLE_MAX_AGE" ]; then
		MONITOR_REASON="the last successful control cycle is ${sample_age}s old (limit ${MONITOR_SAMPLE_MAX_AGE}s)"
		return 1
	fi
	if [ "$sample" != "ok" ]; then
		MONITOR_REASON="the last control cycle is '${sample:-unknown}'"
		return 1
	fi
	log "monitor: ok, status ${age}s old, last control cycle ${sample_age}s old"
	return 0
}

# Called before and after every dangerous step. Before the first resource a
# failure is a plain refusal; afterwards it takes the recovery path.
require_monitor() {
	monitor_ok && return 0
	abort_run "monitor check failed ($1): $MONITOR_REASON"
}

monitor_snapshot() {
	local st
	st=$(monitor_status_raw)
	if [ -z "$st" ]; then
		echo "monitor_status=unavailable"
		return 0
	fi
	printf '%s\n' "$st" | sed 's/^/monitor_/'
	return 0
}

# --------------------------------------------------------------------------
# Phase 0 / Phase 1 — host and device preflight, run once before any scenario
# --------------------------------------------------------------------------
cmd_preflight() {
	prepare_out || die "cannot create $OUT"
	log "=== stage 2B preflight ==="

	wslrun preflight >"$OUT/preflight-wsl.txt" 2>&1
	local rc=$?

	echo >>"$RUNLOG"
	cat "$OUT/preflight-wsl.txt" | tee -a "$RUNLOG"
	[ "$rc" -eq 0 ] || die "WSL2 preflight failed (see preflight-wsl.txt)"

	SERVER_ADDR=$(sed -n 's/^SERVER_ADDR=//p' "$OUT/preflight-wsl.txt")
	[ -n "$SERVER_ADDR" ] || die "no SERVER_ADDR from the WSL2 preflight"
	printf '%s\n' "$SERVER_ADDR" >"$OUT/server-addr.txt"

	local arm_sha payload_sha
	arm_sha=$(sed -n 's/^ARM64_SHA256=//p' "$OUT/preflight-wsl.txt")
	[ "$arm_sha" = "$ARM64_SHA256_EXPECTED" ] ||
		die "ARM64 sha256 $arm_sha differs from the expected $ARM64_SHA256_EXPECTED"
	payload_sha=$(sed -n 's/^PAYLOAD_SHA256=//p' "$OUT/preflight-wsl.txt")
	[ -n "$payload_sha" ] || die "no payload sha256 from the WSL2 preflight"
	printf '%s\n' "$payload_sha" >"$PAYLOAD"

	log "server address: $SERVER_ADDR"
	log "arm64 sha256: $arm_sha"
	log "payload sha256: $payload_sha"

	local base
	base=$(sed -n 's/^PAYLOAD_BYTES=//p' "$OUT/preflight-wsl.txt")
	log "payload bytes: $base"

	dev sh -s <<'EOS' >"$OUT/preflight-device.txt" 2>&1
echo "arch=$(uname -m)"
. /etc/openwrt_release; echo "release=$DISTRIB_RELEASE"; echo "revision=$DISTRIB_REVISION"
echo "kernel=$(uname -r)"
echo "boot_id=$(cat /proc/sys/kernel/random/boot_id)"
echo "uptime=$(cut -d' ' -f1 /proc/uptime)"
echo "tmp_free_kb=$(df -Pk /tmp | awk 'NR==2 {print $4}')"
echo "mem_avail_kb=$(awk '/^MemAvailable:/ {print $2}' /proc/meminfo)"
echo "loadavg=$(cut -d' ' -f1-3 /proc/loadavg)"
x=no
for p in /proc/[0-9]*; do [ "$(cat "$p/comm" 2>/dev/null)" = xray ] && x=yes; done
echo "xray_running=$x"
missing=""
for t in curl sha256sum jsonfilter hexdump find netstat timeout setsid date kill sleep; do
	command -v "$t" >/dev/null 2>&1 || missing="$missing $t"
done
echo "missing_tools=${missing:-none}"
echo "busy_ports=$(netstat -lntu | grep -E ':(1844[0-9]|1080[1-9]|1081[01]|19090|19091)\b' | wc -l)"
echo "leftovers=$(ls -d /tmp/task78* /tmp/xray.task78 /tmp/client.json /tmp/prepare.sh /tmp/cleanup.sh /tmp/plan.txt /tmp/plan-template.txt 2>/dev/null | wc -l)"
EOS
	local rc2=$?
	echo >>"$RUNLOG"
	cat "$OUT/preflight-device.txt" | tee -a "$RUNLOG"
	[ "$rc2" -eq 0 ] || die "device preflight command failed"

	local arch release rev tmp mem xtools busy left
	arch=$(sed -n 's/^arch=//p' "$OUT/preflight-device.txt")
	release=$(sed -n 's/^release=//p' "$OUT/preflight-device.txt")
	rev=$(sed -n 's/^revision=//p' "$OUT/preflight-device.txt")
	tmp=$(sed -n 's/^tmp_free_kb=//p' "$OUT/preflight-device.txt")
	mem=$(sed -n 's/^mem_avail_kb=//p' "$OUT/preflight-device.txt")
	xtools=$(sed -n 's/^missing_tools=//p' "$OUT/preflight-device.txt")
	busy=$(sed -n 's/^busy_ports=//p' "$OUT/preflight-device.txt")
	left=$(sed -n 's/^leftovers=//p' "$OUT/preflight-device.txt")

	[ "$arch" = "aarch64" ] || die "device architecture is '$arch', expected aarch64"
	[ "$release" = "25.12.6" ] || die "device release is '$release', expected 25.12.6"
	case "$rev" in r33311*) ;; *) die "device revision '$rev' does not start with r33311" ;; esac
	[ -n "$tmp" ] && [ "$tmp" -ge 32768 ] || die "/tmp free space $tmp kB is below 32768 kB"
	[ -n "$mem" ] && [ "$mem" -ge 65536 ] || die "MemAvailable $mem kB is below 65536 kB"
	[ "$xtools" = "none" ] || die "device is missing required tools:$xtools"
	[ "$busy" = "0" ] || die "$busy test port(s) are already listening on the device"
	[ "$left" = "0" ] || die "$left leftover test path(s) exist on the device"

	log "device preflight: aarch64 / $release $rev / tmp ${tmp}kB / mem ${mem}kB / ports free / no leftovers"
	log "PREFLIGHT=OK"
	sync_logs || log "WARN: the transcript could not be copied to WSL2"
}

# --------------------------------------------------------------------------
# Phase 2 + 6 on the WSL2 side
# --------------------------------------------------------------------------
cmd_monitor_start() {
	prepare_out || die "cannot create $OUT"
	wslrun monitor-start || die "the external monitor could not be started"
	# A monitor whose control cycle has not succeeded cannot vouch for the router,
	# so its start is not reported as success until it published a usable result.
	local i=0
	while [ "$i" -lt "$MONITOR_START_TIMEOUT" ]; do
		if monitor_ok; then
			log "MONITOR=STARTED"
			sync_logs || log "WARN: the transcript could not be copied to WSL2"
			return 0
		fi
		i=$((i + 1))
		sleep 1
	done
	log "FAIL: the monitor is running but produced no usable result: $MONITOR_REASON"
	wslrun monitor-stop >/dev/null 2>&1 || log "WARN: the monitor could not be stopped"
	die "monitor did not become usable: $MONITOR_REASON"
}

cmd_monitor_stop() {
	prepare_out || die "cannot create $OUT"
	wslrun monitor-stop || die "the external monitor could not be stopped"
	log "MONITOR=STOPPED"
	sync_logs || log "WARN: the transcript could not be copied to WSL2"
}

# --------------------------------------------------------------------------
# One scenario: phases 2-6
# --------------------------------------------------------------------------
cmd_run() {
	[ $# -ge 4 ] || die "usage: run SCENARIO TOKEN PORT SOCKS_PORT [TRANSPORT]"
	local scenario=$1 token=$2 port=$3 socks=$4 transport=${5:-tcp}
	case "$token" in '' | *[!a-z0-9]*) die "token '$token' must be lowercase alphanumeric" ;; esac
	prepare_out || die "cannot create $OUT"

	local SERVER_ADDR
	SERVER_ADDR=$(cat "$OUT/server-addr.txt" 2>/dev/null | tr -d '\r')
	[ -n "$SERVER_ADDR" ] || die "no recorded server address; run preflight first"
	local payload_sha
	payload_sha=$(cat "$PAYLOAD" 2>/dev/null | tr -d '\r')
	[ -n "$payload_sha" ] || die "no recorded payload sha256; run preflight first"

	local wsl_client="/home/user/work/task78-stage2a/configs/client/$scenario.json"
	local wsl_server="/home/user/work/task78-stage2a/configs/server/$scenario.json"

	RUN_TOKEN=$token
	RUN_SCENARIO=$scenario
	RUN_PORT=$port

	log "=== scenario $scenario token=$token port=$port socks=$socks start $(date -u +%FT%TZ) ==="
	require_monitor "before the scenario"
	wslrun check-addr "$SERVER_ADDR" >/dev/null || die "the WSL2 address $SERVER_ADDR is stale"
	log "address $SERVER_ADDR still assigned"

	# --- device preflight for this scenario -------------------------------
	dev sh -s -- "$token" <<'EOS' >"$OUT/scenario-preflight.txt" 2>&1
t=$1
echo "xray_running=$(for p in /proc/[0-9]*; do [ "$(cat "$p/comm" 2>/dev/null)" = xray ] && echo yes; done | head -1 | grep -qx yes && echo yes || echo no)"
echo "tmp_free_kb=$(df -Pk /tmp | awk 'NR==2 {print $4}')"
echo "mem_avail_kb=$(awk '/^MemAvailable:/ {print $2}' /proc/meminfo)"
echo "busy_ports=$(netstat -lntu | grep -E ':(1844[0-9]|1080[1-9]|1081[01]|19090|19091)\b' | wc -l)"
echo "test_dir=$(test -e "/tmp/task78-$t" && echo exists || echo absent)"
echo "pid_file=$(test -e "/tmp/task78dl-$t.pid" && echo exists || echo absent)"
echo "boot_id=$(cat /proc/sys/kernel/random/boot_id)"
EOS
	local rc=$?
	cat "$OUT/scenario-preflight.txt" | tee -a "$RUNLOG"
	[ "$rc" -eq 0 ] || die "device preflight for $scenario failed"
	[ "$(sed -n 's/^xray_running=//p' "$OUT/scenario-preflight.txt")" = "no" ] ||
		die "an xray process is already running on the device"
	local free_kb
	free_kb=$(sed -n 's/^tmp_free_kb=//p' "$OUT/scenario-preflight.txt")
	[ -n "$free_kb" ] && [ "$free_kb" -ge 32768 ] || die "/tmp free space $free_kb kB is below the threshold"
	[ "$(sed -n 's/^busy_ports=//p' "$OUT/scenario-preflight.txt")" = "0" ] ||
		die "a test port is already in use on the device"
	[ "$(sed -n 's/^test_dir=//p' "$OUT/scenario-preflight.txt")" = "absent" ] ||
		die "leftover /tmp/task78-$token"
	[ "$(sed -n 's/^pid_file=//p' "$OUT/scenario-preflight.txt")" = "absent" ] ||
		die "leftover /tmp/task78dl-$token.pid"
	require_monitor "after the device preflight"
	sync_logs || log "WARN: the transcript could not be copied to WSL2"

	# --- phase 2: server side in WSL2 -------------------------------------
	# The WSL2 units are the first temporary resource. From this line on every
	# failure goes through abort_run: the units may exist even when their start
	# command failed, so the recovery path is the only way out.
	RESOURCES=1
	wslrun start "$token" "$scenario" "$port" >"$OUT/scenario-wsl-start.txt" 2>&1
	rc=$?
	cat "$OUT/scenario-wsl-start.txt" | tee -a "$RUNLOG"
	[ "$rc" -eq 0 ] || abort_run "the WSL2 server side did not start"
	require_monitor "after starting the WSL2 server unit"
	sync_logs || log "WARN: the transcript could not be copied to WSL2"

	# --- phase 3: transfer and verification --------------------------------
	local bin="/home/user/work/task78-work/build/openwrt-arm64/xray"

	# The binary and the client config live in WSL2; they are staged into a
	# directory both environments can see, so that no path is converted back and
	# forth between them.
	local wsl_out stage
	wsl_out=$(to_wsl_path "$OUT") || abort_run "cannot map $OUT into the WSL2 filesystem"
	stage="$wsl_out/stage"
	mkdir -p "$OUT/stage" || abort_run "cannot create $OUT/stage"
	# The three helper scripts are staged from the WSL2 clone as well: the Windows
	# working tree has CRLF line endings, and BusyBox sh on the device rejects them.
	wsl.exe -d "$WSL_DISTRO" -- bash -c \
		"mkdir -p '$stage' && cp -f '$bin' '$stage/xray' && cp -f '$wsl_client' '$stage/client.json' && cp -f '$WSL_REPO/tools/xray/router-tier2/prepare.sh' '$stage/prepare.sh' && cp -f '$WSL_REPO/tools/xray/router-tier2/cleanup.sh' '$stage/cleanup.sh' && cp -f '$WSL_REPO/tools/xray/router-tier2/plan-template.txt' '$stage/plan-template.txt'" \
		|| abort_run "cannot stage the run payload"
	local bin_host="$OUT/stage/xray"
	local cfg_host="$OUT/stage/client.json"
	local prepare="$OUT/stage/prepare.sh"
	local cleanup="$OUT/stage/cleanup.sh"
	local template="$OUT/stage/plan-template.txt"
	[ -f "$bin_host" ] || abort_run "ARM64 binary was not staged at $bin_host"
	[ -f "$cfg_host" ] || abort_run "client config was not staged at $cfg_host"
	local bin_sha cfg_sha prep_sha clean_sha tmpl_sha
	bin_sha=$(host_sha "$bin_host")
	[ "$bin_sha" = "$ARM64_SHA256_EXPECTED" ] || abort_run "ARM64 binary sha256 $bin_sha is unexpected"
	cfg_sha=$(host_sha "$cfg_host")
	prep_sha=$(host_sha "$prepare")
	clean_sha=$(host_sha "$cleanup")
	tmpl_sha=$(host_sha "$template")
	log "host sha256: binary=$bin_sha client=$cfg_sha"

	scp -O -q "$bin_host" "$DEV:/tmp/xray.task78" || abort_run "scp of the binary failed"
	scp -O -q "$cfg_host" "$DEV:/tmp/client.json" || abort_run "scp of the client config failed"
	scp -O -q "$prepare" "$DEV:/tmp/prepare.sh" || abort_run "scp of prepare.sh failed"
	scp -O -q "$cleanup" "$DEV:/tmp/cleanup.sh" || abort_run "scp of cleanup.sh failed"
	scp -O -q "$template" "$DEV:/tmp/plan-template.txt" || abort_run "scp of plan-template.txt failed"
	log "transferred: binary, client config, prepare.sh, cleanup.sh, plan-template.txt"
	sync_logs || log "WARN: the transcript could not be copied to WSL2"
	require_monitor "after the payload was transferred"

	local dev_sha
	dev_sha=$(dev sha256sum /tmp/xray.task78 /tmp/client.json /tmp/prepare.sh /tmp/cleanup.sh /tmp/plan-template.txt 2>&1)
	local rc3=$?
	printf '%s\n' "$dev_sha" | tee -a "$RUNLOG"
	[ "$rc3" -eq 0 ] || abort_run "sha256sum on the device failed"
	local d_bin d_cfg d_prep d_clean d_tmpl
	d_bin=$(printf '%s\n' "$dev_sha" | awk '/\/tmp\/xray.task78$/ {print $1}')
	d_cfg=$(printf '%s\n' "$dev_sha" | awk '/\/tmp\/client.json$/ {print $1}')
	d_prep=$(printf '%s\n' "$dev_sha" | awk '/\/tmp\/prepare.sh$/ {print $1}')
	d_clean=$(printf '%s\n' "$dev_sha" | awk '/\/tmp\/cleanup.sh$/ {print $1}')
	d_tmpl=$(printf '%s\n' "$dev_sha" | awk '/\/tmp\/plan-template.txt$/ {print $1}')
	[ "$d_bin" = "$bin_sha" ] || abort_run "binary checksum mismatch on the device"
	[ "$d_cfg" = "$cfg_sha" ] || abort_run "client config checksum mismatch on the device"
	[ "$d_prep" = "$prep_sha" ] || abort_run "prepare.sh checksum mismatch on the device"
	[ "$d_clean" = "$clean_sha" ] || abort_run "cleanup.sh checksum mismatch on the device"
	[ "$d_tmpl" = "$tmpl_sha" ] || abort_run "plan-template.txt checksum mismatch on the device"
	log "integrity: every transferred file matches the host checksum"

	dev sh -s -- "$token" <<'EOS' >>"$RUNLOG" 2>&1 || abort_run "chmod failed on the device"
set -eu
chmod 700 /tmp/xray.task78
chmod 600 /tmp/client.json /tmp/prepare.sh /tmp/cleanup.sh /tmp/plan-template.txt
ls -l /tmp/xray.task78 /tmp/client.json /tmp/prepare.sh /tmp/cleanup.sh /tmp/plan-template.txt
EOS

	# --- phase 4: plan, prepare, start, verify ----------------------------
	# The approval line is written literally inside this script: ssh joins its
	# arguments with spaces and would drop the quoting of a value that contains
	# spaces, and prepare.sh checks that value's exact form.
	dev sh -s -- "$token" "$SERVER_ADDR" "$wsl_server" "$port" "$socks" "$ARM64_SHA256_EXPECTED" "$transport" >"$OUT/scenario-prepare.txt" 2>&1 <<'EOS'
set -eu
t=$1; addr=$2; server_cfg=$3; port=$4; socks=$5; bsha=$6; transport=$7
cat >/tmp/plan.txt <<PLAN
TOKEN: $t
BIND: 127.0.0.1
ROLLBACK: sh /tmp/cleanup.sh $t
APPROVED-BY-OWNER: message "task78 stage 2b controlled xray run"
SERVER_ADDR: $addr
SERVER_CONFIG: $server_cfg
TEST_PORT: $port
CLIENT_SOCKS_PORT: $socks
TRANSPORT: $transport
BINARY_SHA256: $bsha
PID_FILE: /tmp/task78dl-$t.pid
MAX_RUNTIME_SECONDS: 180
STOP_CONDITION: any failed identity or checksum check
CLEANUP: sh /tmp/cleanup.sh $t
PLAN
chmod 600 /tmp/plan.txt
grep -q '^APPROVED-BY-OWNER:[[:space:]]*message "' /tmp/plan.txt &&
grep -q "^TOKEN:[[:space:]]*$t\$" /tmp/plan.txt &&
grep -q '^BIND:[[:space:]]*127\.0\.0\.1$' /tmp/plan.txt &&
grep -qi '^ROLLBACK:[[:space:]]*[^[:space:]]' /tmp/plan.txt && echo "plan checks: PASS"
sh /tmp/prepare.sh --token "$t" --plan /tmp/plan.txt --config /tmp/client.json --binary /tmp/xray.task78
rm -f /tmp/xray.task78 /tmp/client.json /tmp/plan.txt /tmp/plan-template.txt
EOS
	local rc4=$?
	cat "$OUT/scenario-prepare.txt" | tee -a "$RUNLOG"
	[ "$rc4" -eq 0 ] || abort_run "prepare.sh or the plan checks failed"
	grep -q "prepared" "$OUT/scenario-prepare.txt" || abort_run "prepare.sh did not report a prepared test"
	log "prepared: /tmp/task78-$token"
	sync_logs || log "WARN: the transcript could not be copied to WSL2"

	dev sh -s -- "$token" <<'EOS' >"$OUT/scenario-start.txt" 2>&1
set -eu
t=$1
CLIENT="/tmp/task78-$t/xray"
LOG="/tmp/task78dl-$t.client.log"
PID_FILE="/tmp/task78dl-$t.pid"
BUDGET=180
DEADLINE=$(( $(date +%s) + BUDGET ))
echo "deadline=$DEADLINE"
setsid timeout -s TERM "$BUDGET" "$CLIENT" run -c "/tmp/task78-$t/client.json" >"$LOG" 2>&1 &
sleep 2
PID=$(for p in /proc/[0-9]*; do [ "$(readlink "$p/exe" 2>/dev/null)" = "$CLIENT" ] && echo "${p#/proc/}"; done; true)
[ -n "$PID" ] || { echo "FAIL: the client is not running"; echo "--- log ---"; cat "$LOG"; exit 1; }
printf '%s\n' "$PID" >"$PID_FILE"
[ -d "/proc/$PID" ] || { echo "FAIL: client exited"; exit 1; }
[ "$(readlink "/proc/$PID/exe")" = "$CLIENT" ] || { echo "FAIL: client identity"; exit 1; }
echo "client_pid=$PID"
echo "client_exe=$(readlink "/proc/$PID/exe")"
echo "client_cmdline=$(tr '\0' ' ' <"/proc/$PID/cmdline")"
netstat -lnt | grep -E ':(1080[1-9]|1081[01])\b' || echo "FAIL: no socks listener"
EOS
	local rc5=$?
	cat "$OUT/scenario-start.txt" | tee -a "$RUNLOG"
	[ "$rc5" -eq 0 ] || abort_run "the client did not start or failed its identity check"
	local deadline
	deadline=$(sed -n 's/^deadline=//p' "$OUT/scenario-start.txt")
	case "$deadline" in '' | *[!0-9]*) abort_run "no client deadline recorded" ;; esac
	local cli_exe
	cli_exe=$(sed -n 's/^client_exe=//p' "$OUT/scenario-start.txt")
	[ "$cli_exe" = "/tmp/task78-$token/xray" ] || abort_run "client exe is '$cli_exe'"
	grep -q "FAIL" "$OUT/scenario-start.txt" && abort_run "the client start reported a failure"
	log "client running: pid $(sed -n 's/^client_pid=//p' "$OUT/scenario-start.txt")"
	sync_logs || log "WARN: the transcript could not be copied to WSL2"
	require_monitor "after the client started"

	# --- phase 5: data check and measurements -----------------------------
	dev sh -s -- "$token" "$socks" "$deadline" "$payload_sha" >"$OUT/scenario-data.txt" 2>&1 <<'EOS'
set -eu
t=$1; socks=$2; deadline=$3; expected_sha=$4
now=$(date +%s)
remain=$(( deadline - now ))
[ "$remain" -gt 5 ] || { echo "FAIL: the scenario budget is exhausted"; exit 1; }
PID=$(cat "/tmp/task78dl-$t.pid")
[ -d "/proc/$PID" ] || { echo "FAIL: the client is gone"; exit 1; }
echo "budget_remaining=${remain}s"
curl --socks5-hostname "127.0.0.1:$socks" -o "/tmp/task78dl-$t.bin" \
	-w 'socks_http_code=%{http_code} bytes=%{size_download} connect=%{time_connect} total=%{time_total} speed=%{speed_download}\n' \
	--max-time "$remain" http://127.0.0.1:19090/payload.bin
got=$(sha256sum "/tmp/task78dl-$t.bin" | awk '{print $1}')
echo "sha256=$got"
[ "$got" = "$expected_sha" ] && echo "sha_match=yes" || { echo "sha_match=no"; exit 1; }
echo "client_rss=$(awk '/^VmRSS:/ {print $2}' "/proc/$PID/status")"
echo "client_threads=$(awk '/^Threads:/ {print $2}' "/proc/$PID/status")"
echo "loadavg=$(cut -d' ' -f1-3 /proc/loadavg)"
echo "mem_avail_kb=$(awk '/^MemAvailable:/ {print $2}' /proc/meminfo)"
echo "tmp_free_kb=$(df -Pk /tmp | awk 'NR==2 {print $4}')"
echo "client_alive=$([ -d "/proc/$PID" ] && echo yes || echo no)"
EOS
	local rc6=$?
	cat "$OUT/scenario-data.txt" | tee -a "$RUNLOG"
	[ "$rc6" -eq 0 ] || abort_run "the data check failed"
	grep -q '^sha_match=yes$' "$OUT/scenario-data.txt" || abort_run "the downloaded payload checksum does not match"
	local code
	code=$(sed -n 's/.*socks_http_code=\([0-9]*\).*/\1/p' "$OUT/scenario-data.txt")
	[ "$code" = "200" ] || abort_run "the SOCKS request returned HTTP $code"
	log "data check: HTTP $code, checksum match"
	sync_logs || log "WARN: the transcript could not be copied to WSL2"
	require_monitor "after the data check"

	# --- phase 6: cleanup --------------------------------------------------
	cmd_cleanup_device "$token" "$scenario" || abort_run "device cleanup did not verify"
	wsl_stop "$token" "$scenario" "$port" || abort_run "the WSL2 cleanup did not verify; do not continue to the next scenario"

	log "=== scenario $scenario done: PASSED ==="
	sync_logs || log "WARN: the transcript could not be copied to WSL2"
}

# --------------------------------------------------------------------------
# Cleanup primitives. Each returns its own status and records it, so the
# recovery path can report what actually happened instead of assuming.
# --------------------------------------------------------------------------
cmd_cleanup_device() {
	local token=$1 scenario=${2:-}
	DEVICE_CLEANUP_RESULT=failed
	dev sh -s -- "$token" >"$OUT/scenario-device-cleanup.txt" 2>&1 <<'EOS'
set -u
t=$1
if [ -e "/tmp/task78-$t" ] || [ -e "/tmp/task78dl-$t.pid" ]; then
	sh /tmp/cleanup.sh "$t" || { echo "FAIL: cleanup.sh failed"; exit 1; }
else
	echo "cleanup.sh: nothing to clean for token $t"
fi
rm -f "/tmp/task78dl-$t.bin" "/tmp/task78dl-$t.client.log" "/tmp/task78dl-$t.deadline"
rm -f /tmp/prepare.sh /tmp/cleanup.sh /tmp/plan-template.txt /tmp/plan.txt
rm -f /tmp/xray.task78 /tmp/client.json
left=$(ls -d /tmp/task78* /tmp/task78dl-* /tmp/xray.task78 /tmp/client.json /tmp/prepare.sh /tmp/cleanup.sh /tmp/plan.txt /tmp/plan-template.txt 2>/dev/null)
if [ -n "$left" ]; then echo "FAIL: residual paths:"; printf '%s\n' "$left"; exit 1; fi
echo "residual_paths=0"
listeners=$(netstat -lntu | grep -cE ':(1844[0-9]|1080[1-9]|1081[01]|19090|19091)\b')
echo "test_listeners=$listeners"
xr=0
for p in /proc/[0-9]*; do [ "$(cat "$p/comm" 2>/dev/null)" = xray ] && xr=$((xr + 1)); done
echo "xray_processes=$xr"
echo "loadavg=$(cut -d' ' -f1-3 /proc/loadavg)"
echo "mem_avail_kb=$(awk '/^MemAvailable:/ {print $2}' /proc/meminfo)"
EOS
	local rc=$?
	cat "$OUT/scenario-device-cleanup.txt" | tee -a "$RUNLOG"
	if [ "$rc" -ne 0 ]; then
		log "FAIL: device cleanup did not complete (exit $rc)"
		return 1
	fi
	local residual listeners xr
	residual=$(sed -n 's/^residual_paths=//p' "$OUT/scenario-device-cleanup.txt")
	listeners=$(sed -n 's/^test_listeners=//p' "$OUT/scenario-device-cleanup.txt")
	xr=$(sed -n 's/^xray_processes=//p' "$OUT/scenario-device-cleanup.txt")
	[ "$residual" = "0" ] || { log "FAIL: residual test paths remain on the device"; return 1; }
	[ "$listeners" = "0" ] || { log "FAIL: a test listener remains on the device"; return 1; }
	[ "$xr" = "0" ] || { log "FAIL: an xray process is still running on the device after cleanup"; return 1; }
	DEVICE_CLEANUP_RESULT=ok
	log "DEVICE_CLEANUP=OK token=$token"
	return 0
}

wsl_stop() {
	local token=$1 scenario=$2 port=$3
	WSL_CLEANUP_RESULT=failed
	wslrun stop "$token" "$scenario" "$port" >"$OUT/scenario-wsl-stop.txt" 2>&1
	local rc=$?
	cat "$OUT/scenario-wsl-stop.txt" | tee -a "$RUNLOG"
	if [ "$rc" -ne 0 ]; then
		log "FAIL: the WSL2 cleanup did not verify (exit $rc)"
		return 1
	fi
	WSL_CLEANUP_RESULT=ok
	return 0
}

# Read-only look at what is left on the device. One attempt, no retry: if the
# device does not answer, the report says the remote cleanup is unconfirmed
# instead of trying again blindly.
device_residue() {
	dev sh -s <<'EOS' 2>&1 || echo "probe=unavailable (the device did not answer; the remote cleanup is not confirmed)"
echo "probe=ok"
ls -d /tmp/task78* /tmp/xray.task78 /tmp/client.json /tmp/prepare.sh /tmp/cleanup.sh /tmp/plan.txt /tmp/plan-template.txt 2>/dev/null | sed 's/^/residual_path=/'
netstat -lntu 2>/dev/null | grep -E ':(1844[0-9]|1080[1-9]|1081[01]|19090|19091)\b' | sed 's/^/residual_listener=/'
for p in /proc/[0-9]*; do [ "$(cat "$p/comm" 2>/dev/null)" = xray ] && echo "residual_xray_pid=${p#/proc/}"; done
true
EOS
}

# The recovery report is the evidence that the rollback happened, so it is written
# whatever the other steps returned. Only the parts known before it is written go
# into the body; the verdict is appended afterwards, and its own failure is
# recorded too, so the diagnostics are never reported as saved when the write
# failed.
write_report_body() {
	prepare_out || { log "FAIL: cannot create $OUT for the recovery report"; return 1; }
	local report="$OUT/recovery.log" tmp="$OUT/recovery.log.new"
	{
		printf 'recovery_at=%s\n' "$(date -u +%FT%TZ)"
		printf 'reason=%s\n' "${RECOVERY_REASON:-none}"
		printf 'token=%s\n' "${RUN_TOKEN:-none}"
		printf 'scenario=%s\n' "${RUN_SCENARIO:-none}"
		printf 'port=%s\n' "${RUN_PORT:-none}"
		printf 'device_cleanup=%s\n' "$DEVICE_CLEANUP_RESULT"
		printf 'wsl2_cleanup=%s\n' "$WSL_CLEANUP_RESULT"
		echo "--- monitor ---"
		monitor_snapshot
		echo "--- host transcript ---"
		tail -n 200 "$RUNLOG" 2>/dev/null || echo "run log unreadable"
		echo "--- device residue ---"
		device_residue
		echo "--- wsl2 residue ---"
		wslrun status 2>&1 || echo "wsl2 status unavailable"
	} >"$tmp" 2>&1
	local rc=$?
	if [ "$rc" -ne 0 ] || [ ! -s "$tmp" ]; then
		log "FAIL: the recovery report could not be written to $tmp"
		rm -f "$tmp" 2>/dev/null
		return 1
	fi
	if ! mv -f "$tmp" "$report"; then
		log "FAIL: the recovery report could not be moved into $report"
		rm -f "$tmp" 2>/dev/null
		return 1
	fi
	log "recovery report: $report"
	return 0
}

append_verdict() {
	printf 'diagnostics=%s\nstatus=%s\n' "$DIAGNOSTICS_RESULT" "$RECOVERY_STATUS" \
		>>"$OUT/recovery.log" 2>/dev/null
}

# The verdict is computed from the recorded results, never from the absence of an
# error message.
compute_status() {
	local failed=""
	[ "$DEVICE_CLEANUP_RESULT" = ok ] || failed="$failed device"
	[ "$WSL_CLEANUP_RESULT" = ok ] || failed="$failed wsl2"
	[ "$DIAGNOSTICS_RESULT" = ok ] || failed="$failed diagnostics"
	if [ -z "$failed" ]; then
		printf 'ok'
		return 0
	fi
	printf 'incomplete:%s' "$(printf '%s' "$failed" | sed 's/^ //; s/ /,/g')"
}


# --------------------------------------------------------------------------
# The single recovery path
# --------------------------------------------------------------------------
recover_all() {
	# From here on the process refuses INT and TERM outright: the cleanup and the
	# diagnostics of a recovery must not be cut in half by the next signal, and a
	# signal that arrives while this runs must not start a second one. Sets the
	# disposition to "ignore", so a repeated signal is discarded by the kernel
	# before any handler could run, including between the steps below.
	trap '' INT TERM
	if [ "$RECOVERY_DONE" -eq 1 ]; then
		log "recovery: already performed in this run (status $RECOVERY_STATUS); not repeating it"
		case "$RECOVERY_STATUS" in ok) return 0 ;; *) return 1 ;; esac
	fi
	RECOVERY_DONE=1
	log "--- recovery: token '${RUN_TOKEN:-none}' scenario '${RUN_SCENARIO:-none}' port '${RUN_PORT:-none}' ---"
	log "recovery reason: ${RECOVERY_REASON:-none}"

	# 1. Device. A cleanup already attempted in this run is not repeated: a second
	#    attempt against an unreachable device would be a blind retry.
	case "$DEVICE_CLEANUP_RESULT" in
	ok) log "recovery: device cleanup already verified" ;;
	not-attempted)
		if [ -n "$RUN_TOKEN" ]; then
			log "recovery: cleaning the device as token $RUN_TOKEN"
			cmd_cleanup_device "$RUN_TOKEN" "$RUN_SCENARIO" ||
				log "recovery: device cleanup did not verify; the remote state is unconfirmed"
		else
			DEVICE_CLEANUP_RESULT=skipped
		fi
		;;
	*)
		log "recovery: device cleanup was already attempted and failed; not retrying it"
		;;
	esac

	# 2. WSL2 units, whatever the device returned.
	case "$WSL_CLEANUP_RESULT" in
	ok) log "recovery: WSL2 cleanup already verified" ;;
	not-attempted)
		if [ -n "$RUN_TOKEN" ] && [ -n "$RUN_SCENARIO" ] && [ -n "$RUN_PORT" ]; then
			log "recovery: stopping the WSL2 units of $RUN_TOKEN"
			wsl_stop "$RUN_TOKEN" "$RUN_SCENARIO" "$RUN_PORT" ||
				log "recovery: the WSL2 cleanup did not verify"
		else
			WSL_CLEANUP_RESULT=skipped
		fi
		;;
	*)
		log "recovery: WSL2 cleanup was already attempted and failed; not retrying it"
		;;
	esac

	# 3. Diagnostics, independent of both results above: the local report, the
	#    verdict, then the copy that puts the evidence outside the Windows host.
	DIAGNOSTICS_RESULT=failed
	RECOVERY_STATUS=$(compute_status)
	if write_report_body; then
		DIAGNOSTICS_RESULT=ok
		RECOVERY_STATUS=$(compute_status)
		if append_verdict; then
			if ! sync_logs; then
				DIAGNOSTICS_RESULT=failed
				RECOVERY_STATUS=$(compute_status)
				append_verdict || log "FAIL: the verdict could not be appended to $OUT/recovery.log"
				log "FAIL: the recovery report exists at $OUT/recovery.log but was not copied to $WSL_DIAG"
			fi
		else
			DIAGNOSTICS_RESULT=failed
			RECOVERY_STATUS=$(compute_status)
			log "FAIL: the verdict could not be appended to $OUT/recovery.log"
		fi
	else
		log "FAIL: the recovery report could not be written to $OUT/recovery.log"
	fi

	# 4. The verdict is what the exit status reports.
	if [ "$RECOVERY_STATUS" = ok ]; then
		log "recovery status: ok (device, WSL2 and diagnostics verified)"
		return 0
	fi
	log "recovery status: $RECOVERY_STATUS (device=$DEVICE_CLEANUP_RESULT wsl2=$WSL_CLEANUP_RESULT diagnostics=$DIAGNOSTICS_RESULT)"
	return 1
}

# Every failure after the first temporary resource ends here.
abort_run() {
	# Signals are ignored before anything else happens, so the transition from the
	# failure to the recovery is not a window in which a signal can end the process
	# after it decided to clean up.
	trap '' INT TERM
	RECOVERY_REASON=$1
	log "ABORT: $1"
	if [ "$RESOURCES" -eq 0 ]; then
		RECOVERY_STATUS=not-needed
		log "ABORT: no temporary resource was created; nothing to clean up"
		sync_logs || log "WARN: the transcript could not be copied to WSL2"
		exit 2
	fi
	if recover_all; then
		log "ABORT: recovery verified; see $OUT/recovery.log and $WSL_DIAG"
		exit 2
	fi
	log "ABORT: recovery is incomplete ($RECOVERY_STATUS); see $OUT/recovery.log"
	exit 3
}

on_signal() {
	# The first statement discards every later INT/TERM at the kernel level, so no
	# later signal can interrupt the cleanup this one starts, and no second handler
	# can run while it is in progress. The process is never left half-way through a
	# recovery: a repeated signal is not a reason to exit.
	trap '' INT TERM
	if [ "$RECOVERY_DONE" -eq 1 ]; then
		# Unreachable while the disposition above is in force; kept as a guard in
		# case a later change installs a handler for the recovery itself.
		log "signal $1 received during recovery; the recovery continues"
		return 0
	fi
	abort_run "interrupted by SIG$1"
	exit 130
}

cmd_status() {
	prepare_out || die "cannot create $OUT"
	log "monitor status:"
	monitor_status_raw | sed 's/^/  /'
	if monitor_ok; then
		log "monitor: usable"
	else
		log "monitor: not usable: $MONITOR_REASON"
	fi
	wslrun status 2>&1 | tee -a "$RUNLOG"
	log "device: $(dev 'echo alive; cut -d" " -f1 /proc/sys/kernel/random/boot_id' 2>&1 | tr '\n' ' ')"
	sync_logs || log "WARN: the transcript could not be copied to WSL2"
}

stage2b_main() {
	[ $# -ge 1 ] || { log "usage: stage2b.sh preflight|monitor-start|monitor-stop|run|recover|status"; return 1; }
	prepare_out || { log "FAIL: cannot create $OUT"; return 1; }
	local action=$1
	shift
	trap 'on_signal INT' INT
	trap 'on_signal TERM' TERM
	case "$action" in
	preflight) cmd_preflight ;;
	monitor-start) cmd_monitor_start ;;
	monitor-stop) cmd_monitor_stop ;;
	run) cmd_run "$@" ;;
	recover) cmd_recover "$@" ;;
	status) cmd_status ;;
	*) die "unknown action: $action" ;;
	esac
}

# Explicit recovery for a token of an earlier (interrupted) invocation. It is the
# same path a failed run takes, so a second invocation on an already clean token
# is a no-op that verifies and reports ok.
cmd_recover() {
	[ $# -ge 3 ] || die "usage: recover TOKEN SCENARIO PORT"
	RUN_TOKEN=$1
	RUN_SCENARIO=$2
	RUN_PORT=$3
	RESOURCES=1
	# An explicit recovery is not interruptible either, for the same reason.
	trap '' INT TERM
	RECOVERY_REASON=${RECOVERY_REASON:-explicit recovery request}
	log "--- explicit recovery for token $RUN_TOKEN / scenario $RUN_SCENARIO ---"
	if recover_all; then
		exit 0
	fi
	exit 3
}

# The self-test sources this file to exercise the functions above; only a direct
# invocation dispatches a command.
if [ "${BASH_SOURCE[0]}" = "$0" ]; then
	stage2b_main "$@"
fi
