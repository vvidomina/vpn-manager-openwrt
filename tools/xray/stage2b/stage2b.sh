#!/usr/bin/env bash
# Stage 2B orchestrator. Runs in the Windows workspace (Git Bash) and drives both
# environments explicitly: WSL2 work goes through `wsl.exe`, device work through
# the approved `ssh ax3000t` alias. Commands are never crossed between them.
#
# Phases implement analysis/78-xray-build-integration.md 13.5. This file adds no
# new test: it executes that sequence, one scenario at a time, with the external
# monitor of the task's section 5 around it.
#
# Usage:
#   stage2b.sh preflight
#   stage2b.sh monitor-start | monitor-stop
#   stage2b.sh run SCENARIO TOKEN PORT SOCKS_PORT
#   stage2b.sh recover TOKEN SCENARIO PORT
#   stage2b.sh status
set -u -o pipefail

# Git Bash would otherwise rewrite the absolute WSL2 paths in these arguments
# into Windows paths before wsl.exe sees them.
export MSYS2_ARG_CONV_EXCL='*'

REPO=$(cd "$(dirname "$0")/../../.." && pwd)
OUT="$REPO/.task78-2b/out"
RUNLOG="$OUT/run.log"
WSL_DISTRO=${WSL_DISTRO:-Ubuntu-24.04}
WSL_REPO=${WSL_REPO:-/home/user/work/vpn-manager-openwrt}
WSL_SIDE="$WSL_REPO/tools/xray/stage2b/wsl-side.sh"
WSL_DIAG=${WSL_DIAG:-/home/user/work/task78-stage2b}
DEV=${DEV:-ax3000t}
ARM64_SHA256_EXPECTED=1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca
PAYLOAD="$OUT/payload.sha256"
APPROVAL='message "task78 stage 2b controlled xray run"'
BUDGET=180

mkdir -p "$OUT" || exit 1

log() {
	printf '%s %s\n' "$(date -u +%FT%TZ)" "$*" | tee -a "$RUNLOG"
}

# The Windows path of a directory in the workspace, mapped to the WSL2 view of
# the same directory. wsl.exe rewrites Unix-looking arguments itself, so a path
# is never handed to WSL2 and converted back.
to_wsl_path() {
	local win drive rest
	win=$(cd "$1" && pwd -W) || return 1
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
# router or a lost Windows process cannot take the diagnostics with it.
sync_logs() {
	local wsl_out
	wsl_out=$(to_wsl_path "$OUT") || return 1
	wsl.exe -d "$WSL_DISTRO" -- bash -c \
		"mkdir -p '$WSL_DIAG/logs' && cp -f '$wsl_out'/*.log '$WSL_DIAG/logs/' 2>/dev/null; true" \
		>/dev/null 2>&1
	return 0
}

host_sha() {
	sha256sum "$1" | awk '{print $1}'
}

# --------------------------------------------------------------------------
# Phase 0 / Phase 1 — host and device preflight, run once before any scenario
# --------------------------------------------------------------------------
cmd_preflight() {
	mkdir -p "$OUT"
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
	sync_logs
}

# --------------------------------------------------------------------------
# Phase 2 + 6 on the WSL2 side
# --------------------------------------------------------------------------
cmd_monitor_start() {
	wslrun monitor-start || die "the external monitor could not be started"
	log "MONITOR=STARTED"
	sync_logs
}

cmd_monitor_stop() {
	wslrun monitor-stop || die "the external monitor could not be stopped"
	log "MONITOR=STOPPED"
	sync_logs
}

check_monitor() {
	local hb age
	hb=$(wsl.exe -d "$WSL_DISTRO" -- bash -c "cat '$WSL_DIAG/monitor.heartbeat' 2>/dev/null" | tr -d '\r')
	local ts state now
	ts=$(printf '%s' "$hb" | awk '{print $1}')
	state=$(printf '%s' "$hb" | awk '{print $2}')
	now=$(date +%s)
	case "$ts" in '' | *[!0-9]*) die "the external monitor reported no heartbeat; refusing to continue" ;; esac
	age=$((now - ts))
	[ "$age" -le 60 ] || die "the external monitor heartbeat is ${age}s old; refusing to continue"
	local reboot
	reboot=$(wsl.exe -d "$WSL_DISTRO" -- bash -c "test -e '$WSL_DIAG/REBOOT-DETECTED' && echo yes || echo no" | tr -d '\r')
	[ "$reboot" = "no" ] || die "the external monitor recorded an unexpected reboot; the session is stopped"
	log "monitor: heartbeat ${age}s old, state $state"
}

# --------------------------------------------------------------------------
# One scenario: phases 2-6
# --------------------------------------------------------------------------
cmd_run() {
	[ $# -ge 4 ] || die "usage: run SCENARIO TOKEN PORT SOCKS_PORT [TRANSPORT]"
	local scenario=$1 token=$2 port=$3 socks=$4 transport=${5:-tcp}
	case "$token" in '' | *[!a-z0-9]*) die "token '$token' must be lowercase alphanumeric" ;; esac

	local SERVER_ADDR
	SERVER_ADDR=$(cat "$OUT/server-addr.txt" 2>/dev/null | tr -d '\r')
	[ -n "$SERVER_ADDR" ] || die "no recorded server address; run preflight first"
	local payload_sha
	payload_sha=$(cat "$PAYLOAD" 2>/dev/null | tr -d '\r')
	[ -n "$payload_sha" ] || die "no recorded payload sha256; run preflight first"

	local wsl_client="/home/user/work/task78-stage2a/configs/client/$scenario.json"
	local wsl_server="/home/user/work/task78-stage2a/configs/server/$scenario.json"

	log "=== scenario $scenario token=$token port=$port socks=$socks start $(date -u +%FT%TZ) ==="
	check_monitor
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
	sync_logs

	# --- phase 2: server side in WSL2 -------------------------------------
	wslrun start "$token" "$scenario" "$port" >"$OUT/scenario-wsl-start.txt" 2>&1
	rc=$?
	cat "$OUT/scenario-wsl-start.txt" | tee -a "$RUNLOG"
	if [ "$rc" -ne 0 ]; then
		cmd_recover "$token" "$scenario" "$port"
		die "the WSL2 server side did not start; scenario aborted before any device step"
	fi
	sync_logs

	# --- phase 3: transfer and verification --------------------------------
	local bin="/home/user/work/task78-work/build/openwrt-arm64/xray"

	# The binary and the client config live in WSL2; they are staged into a
	# directory both environments can see, so that no path is converted back and
	# forth between them.
	local wsl_out stage
	wsl_out=$(to_wsl_path "$OUT") || { cmd_recover "$token" "$scenario" "$port"; die "cannot map $OUT into the WSL2 filesystem"; }
	stage="$wsl_out/stage"
	mkdir -p "$OUT/stage" || { cmd_recover "$token" "$scenario" "$port"; die "cannot create $OUT/stage"; }
	# The three helper scripts are staged from the WSL2 clone as well: the Windows
	# working tree has CRLF line endings, and BusyBox sh on the device rejects them.
	wsl.exe -d "$WSL_DISTRO" -- bash -c \
		"mkdir -p '$stage' && cp -f '$bin' '$stage/xray' && cp -f '$wsl_client' '$stage/client.json' && cp -f '$WSL_REPO/tools/xray/router-tier2/prepare.sh' '$stage/prepare.sh' && cp -f '$WSL_REPO/tools/xray/router-tier2/cleanup.sh' '$stage/cleanup.sh' && cp -f '$WSL_REPO/tools/xray/router-tier2/plan-template.txt' '$stage/plan-template.txt'" \
		|| { cmd_recover "$token" "$scenario" "$port"; die "cannot stage the run payload"; }
	local bin_host="$OUT/stage/xray"
	local cfg_host="$OUT/stage/client.json"
	local prepare="$OUT/stage/prepare.sh"
	local cleanup="$OUT/stage/cleanup.sh"
	local template="$OUT/stage/plan-template.txt"
	[ -f "$bin_host" ] || { cmd_recover "$token" "$scenario" "$port"; die "ARM64 binary was not staged at $bin_host"; }
	[ -f "$cfg_host" ] || { cmd_recover "$token" "$scenario" "$port"; die "client config was not staged at $cfg_host"; }
	local bin_sha cfg_sha prep_sha clean_sha tmpl_sha
	bin_sha=$(host_sha "$bin_host")
	[ "$bin_sha" = "$ARM64_SHA256_EXPECTED" ] || die "ARM64 binary sha256 $bin_sha is unexpected"
	cfg_sha=$(host_sha "$cfg_host")
	prep_sha=$(host_sha "$prepare")
	clean_sha=$(host_sha "$cleanup")
	tmpl_sha=$(host_sha "$template")
	log "host sha256: binary=$bin_sha client=$cfg_sha"

	scp -O -q "$bin_host" "$DEV:/tmp/xray.task78" || { cmd_recover "$token" "$scenario" "$port"; die "scp of the binary failed"; }
	scp -O -q "$cfg_host" "$DEV:/tmp/client.json" || { cmd_recover "$token" "$scenario" "$port"; die "scp of the client config failed"; }
	scp -O -q "$prepare" "$DEV:/tmp/prepare.sh" || { cmd_recover "$token" "$scenario" "$port"; die "scp of prepare.sh failed"; }
	scp -O -q "$cleanup" "$DEV:/tmp/cleanup.sh" || { cmd_recover "$token" "$scenario" "$port"; die "scp of cleanup.sh failed"; }
	scp -O -q "$template" "$DEV:/tmp/plan-template.txt" || { cmd_recover "$token" "$scenario" "$port"; die "scp of plan-template.txt failed"; }
	log "transferred: binary, client config, prepare.sh, cleanup.sh, plan-template.txt"
	sync_logs

	local dev_sha
	dev_sha=$(dev sha256sum /tmp/xray.task78 /tmp/client.json /tmp/prepare.sh /tmp/cleanup.sh /tmp/plan-template.txt 2>&1)
	local rc3=$?
	printf '%s\n' "$dev_sha" | tee -a "$RUNLOG"
	[ "$rc3" -eq 0 ] || { cmd_recover "$token" "$scenario" "$port"; die "sha256sum on the device failed"; }
	local d_bin d_cfg d_prep d_clean d_tmpl
	d_bin=$(printf '%s\n' "$dev_sha" | awk '/\/tmp\/xray.task78$/ {print $1}')
	d_cfg=$(printf '%s\n' "$dev_sha" | awk '/\/tmp\/client.json$/ {print $1}')
	d_prep=$(printf '%s\n' "$dev_sha" | awk '/\/tmp\/prepare.sh$/ {print $1}')
	d_clean=$(printf '%s\n' "$dev_sha" | awk '/\/tmp\/cleanup.sh$/ {print $1}')
	d_tmpl=$(printf '%s\n' "$dev_sha" | awk '/\/tmp\/plan-template.txt$/ {print $1}')
	[ "$d_bin" = "$bin_sha" ] || { cmd_recover "$token" "$scenario" "$port"; die "binary checksum mismatch on the device"; }
	[ "$d_cfg" = "$cfg_sha" ] || { cmd_recover "$token" "$scenario" "$port"; die "client config checksum mismatch on the device"; }
	[ "$d_prep" = "$prep_sha" ] || { cmd_recover "$token" "$scenario" "$port"; die "prepare.sh checksum mismatch on the device"; }
	[ "$d_clean" = "$clean_sha" ] || { cmd_recover "$token" "$scenario" "$port"; die "cleanup.sh checksum mismatch on the device"; }
	[ "$d_tmpl" = "$tmpl_sha" ] || { cmd_recover "$token" "$scenario" "$port"; die "plan-template.txt checksum mismatch on the device"; }
	log "integrity: every transferred file matches the host checksum"

	dev sh -s -- "$token" <<'EOS' >>"$RUNLOG" 2>&1 || { cmd_recover "$token" "$scenario" "$port"; die "chmod failed on the device"; }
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
	[ "$rc4" -eq 0 ] || { cmd_recover "$token" "$scenario" "$port"; die "prepare.sh or the plan checks failed"; }
	grep -q "prepared" "$OUT/scenario-prepare.txt" || { cmd_recover "$token" "$scenario" "$port"; die "prepare.sh did not report a prepared test"; }
	log "prepared: /tmp/task78-$token"
	sync_logs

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
	[ "$rc5" -eq 0 ] || { cmd_recover "$token" "$scenario" "$port"; die "the client did not start or failed its identity check"; }
	local deadline
	deadline=$(sed -n 's/^deadline=//p' "$OUT/scenario-start.txt")
	case "$deadline" in '' | *[!0-9]*) cmd_recover "$token" "$scenario" "$port"; die "no client deadline recorded" ;; esac
	local cli_exe
	cli_exe=$(sed -n 's/^client_exe=//p' "$OUT/scenario-start.txt")
	[ "$cli_exe" = "/tmp/task78-$token/xray" ] || { cmd_recover "$token" "$scenario" "$port"; die "client exe is '$cli_exe'"; }
	grep -q "FAIL" "$OUT/scenario-start.txt" && { cmd_recover "$token" "$scenario" "$port"; die "the client start reported a failure"; }
	log "client running: pid $(sed -n 's/^client_pid=//p' "$OUT/scenario-start.txt")"
	sync_logs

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
	[ "$rc6" -eq 0 ] || { cmd_recover "$token" "$scenario" "$port"; die "the data check failed"; }
	grep -q '^sha_match=yes$' "$OUT/scenario-data.txt" || { cmd_recover "$token" "$scenario" "$port"; die "the downloaded payload checksum does not match"; }
	local code
	code=$(sed -n 's/.*socks_http_code=\([0-9]*\).*/\1/p' "$OUT/scenario-data.txt")
	[ "$code" = "200" ] || { cmd_recover "$token" "$scenario" "$port"; die "the SOCKS request returned HTTP $code"; }
	log "data check: HTTP $code, checksum match"
	sync_logs

	# --- phase 6: cleanup --------------------------------------------------
	cmd_cleanup_device "$token" "$scenario"
	wslrun stop "$token" "$scenario" "$port" >"$OUT/scenario-wsl-stop.txt" 2>&1
	local rc7=$?
	cat "$OUT/scenario-wsl-stop.txt" | tee -a "$RUNLOG"
	[ "$rc7" -eq 0 ] || die "the WSL2 cleanup did not verify; do not continue to the next scenario"

	log "=== scenario $scenario done: PASSED ==="
	sync_logs
}

cmd_cleanup_device() {
	local token=$1 scenario=${2:-}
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
	[ "$rc" -eq 0 ] || die "device cleanup did not complete"
	[ "$(sed -n 's/^residual_paths=//p' "$OUT/scenario-device-cleanup.txt")" = "0" ] ||
		die "residual test paths remain on the device"
	[ "$(sed -n 's/^test_listeners=//p' "$OUT/scenario-device-cleanup.txt")" = "0" ] ||
		die "a test listener remains on the device"
	[ "$(sed -n 's/^xray_processes=//p' "$OUT/scenario-device-cleanup.txt")" = "0" ] ||
		die "an xray process is still running on the device after cleanup"
}

# --------------------------------------------------------------------------
# Recovery: stop this scenario's device processes and WSL2 units, keep logs
# --------------------------------------------------------------------------
cmd_recover() {
	local token=$1 scenario=$2 port=$3
	log "--- recovery for token $token / scenario $scenario ---"
	sync_logs
	cmd_cleanup_device "$token" "$scenario" >>"$RUNLOG" 2>&1 || log "WARN: device cleanup did not complete; see above"
	wslrun stop "$token" "$scenario" "$port" >>"$RUNLOG" 2>&1 || log "WARN: WSL2 cleanup did not verify; see above"
	log "--- recovery finished; diagnostics in $WSL_DIAG and $OUT ---"
	sync_logs
	exit 2
}

cmd_status() {
	local hb
	hb=$(wsl.exe -d "$WSL_DISTRO" -- bash -c "cat '$WSL_DIAG/monitor.heartbeat' 2>/dev/null" | tr -d '\r')
	log "monitor heartbeat: ${hb:-none}"
	wslrun status 2>&1 | tee -a "$RUNLOG"
	log "device: $(dev 'echo alive; cut -d" " -f1 /proc/sys/kernel/random/boot_id' 2>&1 | tr '\n' ' ')"
	sync_logs
}

[ $# -ge 1 ] || die "usage: stage2b.sh preflight|monitor-start|monitor-stop|run|recover|status"
action=$1
shift
case "$action" in
preflight) cmd_preflight ;;
monitor-start) cmd_monitor_start ;;
monitor-stop) cmd_monitor_stop ;;
run) cmd_run "$@" ;;
recover) cmd_recover "$@" ;;
status) cmd_status ;;
*) die "unknown action: $action" ;;
esac
