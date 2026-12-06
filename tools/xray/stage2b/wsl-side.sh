#!/bin/sh
# WSL2 side of the Stage 2B router run: phases 0 and 2 of
# analysis/78-xray-build-integration.md 13.5, plus the WSL2 half of phase 6.
#
# Everything here runs in WSL2, never on the device. The helpers are systemd
# transient units named task78-<token>-<role>, so the unit name is the identity
# and no PID is recorded. Cleanup verifies its own checks fail-closed: a failed
# command, a missing state field or an unreadable cgroup is a failure, never an
# empty answer that looks clean.
#
# Usage:
#   wsl-side.sh preflight
#   wsl-side.sh check-addr ADDR
#   wsl-side.sh start  TOKEN SCENARIO PORT
#   wsl-side.sh stop   TOKEN SCENARIO PORT
#   wsl-side.sh monitor-start
#   wsl-side.sh monitor-stop
#   wsl-side.sh status
set -eu

WORK=${WORK:-/home/user/work/task78-stage2a}
REPO=${REPO:-/home/user/work/vpn-manager-openwrt}
XRAY_AMD64=${XRAY_AMD64:-/home/user/work/task78-work/build/wsl2-amd64/xray}
XRAY_ARM64=${XRAY_ARM64:-/home/user/work/task78-work/build/openwrt-arm64/xray}
DIAG=${DIAG:-/home/user/work/task78-stage2b}
CGROUP_ROOT=${CGROUP_ROOT:-/sys/fs/cgroup}
ARM64_SHA256=1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca
HTTP_PORT=19090
MASQ_PORT=19091
RUN_MAX_SECONDS=600
MONITOR_UNIT=task78-2b-monitor

fail() {
	echo "FAIL: $*" >&2
	exit 1
}

token_ok() {
	case "$1" in
	'' | *[!a-z0-9]*) return 1 ;;
	*) return 0 ;;
	esac
}

port_ok() {
	case "$1" in
	'' | *[!0-9]*) return 1 ;;
	esac
	[ "$1" -ge 1 ] && [ "$1" -le 65535 ]
}

unit_state() {
	u=$1
	out=$(systemctl --user show "$u" -p LoadState 2>&1) ||
		fail "systemctl show $u failed: $out"
	printf '%s\n' "$out" | sed -n 's/^LoadState=//p'
}

cmd_preflight() {
	command -v ip >/dev/null 2>&1 || fail "ip is not available"

	addr=$(sh "$REPO/tools/xray/preflight-wsl.sh" | sed -n 's/^SERVER_ADDR=//p')
	[ -n "$addr" ] || fail "preflight-wsl.sh returned no address"
	echo "SERVER_ADDR=$addr"

	[ -f "$XRAY_ARM64" ] || fail "$XRAY_ARM64 is missing"
	arm_sha=$(sha256sum "$XRAY_ARM64" | awk '{print $1}')
	[ "$arm_sha" = "$ARM64_SHA256" ] ||
		fail "ARM64 binary sha256 $arm_sha does not match the recorded $ARM64_SHA256"
	echo "ARM64_SHA256=$arm_sha"
	[ -f "$XRAY_AMD64" ] || fail "$XRAY_AMD64 is missing"
	echo "AMD64_SHA256=$(sha256sum "$XRAY_AMD64" | awk '{print $1}')"

	# The HTTP helper serves this file through the tunnel; without it the data
	# check would measure nothing. It is generated in WSL2 and never transferred.
	mkdir -p "$WORK/tests/serve" || fail "cannot create $WORK/tests/serve"
	if [ ! -f "$WORK/tests/serve/payload.bin" ]; then
		[ -f "$WORK/lanpath/payload.bin" ] ||
			fail "no payload source at $WORK/lanpath/payload.bin"
		cp "$WORK/lanpath/payload.bin" "$WORK/tests/serve/payload.bin" ||
			fail "cannot create the payload"
	fi
	echo "PAYLOAD_SHA256=$(sha256sum "$WORK/tests/serve/payload.bin" | awk '{print $1}')"
	echo "PAYLOAD_BYTES=$(wc -c <"$WORK/tests/serve/payload.bin" | tr -d ' ')"

	mkdir -p "$WORK/logs" "$DIAG/logs" || fail "cannot create the log directories"

	command -v python3 >/dev/null 2>&1 || fail "python3 is not available"
	python3 "$REPO/tools/xray/render-configs.py" --work-dir "$WORK" \
		--xray "$XRAY_AMD64" --templates "$REPO/tools/xray/configs" \
		--bind "$addr" --server-addr "$addr" --inline-client-certs ||
		fail "render-configs.py failed"

	XRAY="$XRAY_AMD64" WORK_DIR="$WORK" sh "$REPO/tools/xray/verify-configs.sh" ||
		fail "verify-configs.sh failed"
	echo "PREFLIGHT=OK"
}

cmd_check_addr() {
	[ $# -ge 1 ] || fail "check-addr needs an address"
	sh "$REPO/tools/xray/preflight-wsl.sh" --expect "$1" || fail "address $1 is stale"
}

cmd_start() {
	[ $# -ge 3 ] || fail "start needs TOKEN SCENARIO PORT"
	token=$1
	scenario=$2
	port=$3
	token_ok "$token" || fail "token '$token' must be lowercase alphanumeric"
	port_ok "$port" || fail "port '$port' is not a decimal port"

	systemctl --user is-system-running 2>&1 | grep -qx running ||
		fail "the WSL2 user manager is not running; refusing to start a scenario"
	sh "$REPO/tools/xray/preflight-wsl.sh" >/dev/null ||
		fail "the WSL2 LAN address is not available"

	for role in http masq server; do
		st=$(unit_state "task78-$token-$role")
		[ "$st" = "not-found" ] ||
			fail "unit task78-$token-$role still exists (LoadState=$st); clean it up first"
	done

	mkdir -p "$WORK/logs" "$DIAG/logs" || fail "cannot create the log directories"
	server_cfg="$WORK/configs/server/$scenario.json"
	[ -f "$server_cfg" ] || fail "server config $server_cfg is missing"

	systemd-run --user --unit="task78-$token-http" \
		--property=KillMode=control-group --property=RuntimeMaxSec="$RUN_MAX_SECONDS" \
		--property=TimeoutStopSec=10 \
		--property=StandardOutput=append:"$WORK/logs/http.log" \
		--property=StandardError=append:"$WORK/logs/http.log" \
		-- python3 -m http.server "$HTTP_PORT" --bind 127.0.0.1 \
		--directory "$WORK/tests/serve" ||
		fail "systemd-run could not create task78-$token-http"

	systemd-run --user --unit="task78-$token-masq" \
		--property=KillMode=control-group --property=RuntimeMaxSec="$RUN_MAX_SECONDS" \
		--property=TimeoutStopSec=10 \
		--property=StandardOutput=append:"$WORK/logs/masquerade.log" \
		--property=StandardError=append:"$WORK/logs/masquerade.log" \
		-- python3 "$REPO/tools/xray/testdata/tls-masquerade.py" "$MASQ_PORT" \
		"$WORK/secrets/tls-cert.pem" "$WORK/secrets/tls-key.pem" ||
		fail "systemd-run could not create task78-$token-masq"

	systemd-run --user --unit="task78-$token-server" \
		--property=KillMode=control-group --property=RuntimeMaxSec="$RUN_MAX_SECONDS" \
		--property=TimeoutStopSec=10 \
		--property=StandardOutput=append:"$WORK/logs/server-$scenario.log" \
		--property=StandardError=append:"$WORK/logs/server-$scenario.log" \
		-- "$XRAY_AMD64" run -c "$server_cfg" ||
		fail "systemd-run could not create task78-$token-server"

	sleep 1
	for role in http masq server; do
		systemctl --user is-active --quiet "task78-$token-$role" ||
			fail "unit task78-$token-$role is not active"
	done

	err=$(mktemp) || fail "cannot create a temporary file for the ss error output"
	out=$(ss -lntuH "sport = :$port" 2>"$err") || {
		cat "$err" >&2
		rm -f "$err"
		fail "ss failed for port $port"
	}
	[ -z "$(cat "$err")" ] || {
		cat "$err" >&2
		rm -f "$err"
		fail "ss reported an error for port $port"
	}
	rm -f "$err"
	[ -n "$out" ] || fail "the scenario server is not listening on port $port"
	echo "server listener: $(printf '%s' "$out" | tr '\n' '|')"

	for p in "$HTTP_PORT" "$MASQ_PORT"; do
		out=$(ss -lntuH "sport = :$p") || fail "ss failed for port $p"
		printf '%s' "$out" | grep -q "127.0.0.1:$p" ||
			fail "helper port $p is not listening on 127.0.0.1"
	done
	echo "WSL_START=OK token=$token scenario=$scenario"
}

cmd_stop() {
	[ $# -ge 3 ] || fail "stop needs TOKEN SCENARIO PORT"
	token=$1
	scenario=$2
	port=$3
	token_ok "$token" || fail "token '$token' must be lowercase alphanumeric"
	port_ok "$port" || fail "port '$port' is not a decimal port"
	server_cfg="$WORK/configs/server/$scenario.json"

	for role in http masq server; do
		systemctl --user stop "task78-$token-$role" 2>/dev/null || true
	done

	fail_count=0

	verify_unit() {
		u=$1
		out=$(systemctl --user show "$u" -p LoadState -p ActiveState -p ControlGroup 2>&1) ||
			{
				echo "FAIL: systemctl show $u failed: $out" >&2
				fail_count=1
				return
			}
		load=$(printf '%s\n' "$out" | sed -n 's/^LoadState=//p')
		state=$(printf '%s\n' "$out" | sed -n 's/^ActiveState=//p')
		cg=$(printf '%s\n' "$out" | sed -n 's/^ControlGroup=//p')
		if [ -z "$load" ] || [ -z "$state" ]; then
			echo "FAIL: systemctl show $u returned no state: $out" >&2
			fail_count=1
			return
		fi
		case "$load" in
		not-found) return 0 ;;
		loaded) ;;
		*)
			echo "FAIL: unit $u has LoadState=$load" >&2
			fail_count=1
			return
			;;
		esac
		case "$state" in
		active | activating | deactivating | reloading)
			echo "FAIL: unit $u is still $state" >&2
			fail_count=1
			;;
		inactive | failed) ;;
		*)
			echo "FAIL: unit $u has ActiveState=$state" >&2
			fail_count=1
			;;
		esac
		[ -n "$cg" ] || return 0
		[ -d "$CGROUP_ROOT$cg" ] || return 0
		if [ ! -r "$CGROUP_ROOT$cg/cgroup.procs" ]; then
			echo "FAIL: $CGROUP_ROOT$cg/cgroup.procs is not readable" >&2
			fail_count=1
			return
		fi
		procs=$(tr '\n' ' ' <"$CGROUP_ROOT$cg/cgroup.procs") || {
			echo "FAIL: cannot read $CGROUP_ROOT$cg/cgroup.procs" >&2
			fail_count=1
			return
		}
		[ -z "$procs" ] || {
			echo "FAIL: the cgroup of $u still holds: $procs" >&2
			fail_count=1
		}
	}

	verify_port() {
		p=$1
		err=$(mktemp) || {
			echo "FAIL: cannot create a temporary file for the ss error output" >&2
			fail_count=1
			return
		}
		out=$(ss -lntuH "sport = :$p" 2>"$err")
		rc=$?
		errtext=$(cat "$err" 2>/dev/null)
		rm -f "$err"
		if [ "$rc" -ne 0 ] || [ -n "$errtext" ]; then
			echo "FAIL: ss could not check port $p (exit $rc): $errtext" >&2
			fail_count=1
			return
		fi
		[ -z "$out" ] || {
			echo "FAIL: port $p still has a listener: $out" >&2
			fail_count=1
		}
	}

	# The scenario's own Xray, identified by this scenario's config path plus the
	# kernel-resolved executable. Another scenario runs the same binary with
	# another config and is not attributed here.
	verify_xray() {
		left=""
		for proc in /proc/[0-9]*; do
			pid=${proc#/proc/}
			[ "$pid" = "$$" ] && continue
			[ "$pid" = "$PPID" ] && continue
			exe=$(readlink "$proc/exe" 2>/dev/null) || true
			cmd=$(tr '\0' '\n' <"$proc/cmdline" 2>/dev/null)
			cmd_ok=$?
			if [ "$exe" = "$XRAY_AMD64" ]; then
				if [ "$cmd_ok" -ne 0 ]; then
					echo "FAIL: cannot read the command line of pid $pid; identity unverified" >&2
					fail_count=1
					continue
				fi
				printf '%s\n' "$cmd" | grep -qxF -- "$server_cfg" && left="$left $pid"
				continue
			fi
			if [ "$cmd_ok" -eq 0 ] && printf '%s\n' "$cmd" | grep -qxF -- "$server_cfg"; then
				echo "FAIL: pid $pid ($exe) runs with $server_cfg but is not $XRAY_AMD64; identity unverified" >&2
				fail_count=1
			fi
		done
		[ -z "$left" ] || {
			echo "FAIL: the Xray process of this scenario is still running:$left" >&2
			fail_count=1
		}
	}

	for role in http masq server; do
		verify_unit "task78-$token-$role"
	done
	for p in "$port" "$HTTP_PORT" "$MASQ_PORT"; do
		verify_port "$p"
	done
	verify_xray

	systemctl --user list-units 'task78-*' --all --no-legend --plain || true

	if [ "$fail_count" -ne 0 ]; then
		echo "FAIL: cleanup of task78-$token did not complete" >&2
		exit 1
	fi
	systemctl --user reset-failed "task78-$token-*" 2>/dev/null || true
	echo "WSL_CLEANUP=OK token=$token scenario=$scenario"
}

cmd_monitor_start() {
	st=$(unit_state "$MONITOR_UNIT")
	[ "$st" = "not-found" ] || {
		systemctl --user is-active --quiet "$MONITOR_UNIT" &&
			fail "the monitor unit is already active"
		systemctl --user reset-failed "$MONITOR_UNIT" 2>/dev/null || true
	}
	rm -f "$DIAG/STOP" "$DIAG/REBOOT-DETECTED" || fail "cannot clear the monitor sentinels"
	mkdir -p "$DIAG/logs" || fail "cannot create $DIAG/logs"
	systemd-run --user --unit="$MONITOR_UNIT" \
		--property=KillMode=control-group --property=RuntimeMaxSec=7200 \
		--property=TimeoutStopSec=10 \
		--property=StandardOutput=append:"$DIAG/monitor.log" \
		--property=StandardError=append:"$DIAG/monitor.log" \
		-- /bin/sh "$REPO/tools/xray/stage2b/monitor.sh" ||
		fail "systemd-run could not create $MONITOR_UNIT"
	sleep 2
	systemctl --user is-active --quiet "$MONITOR_UNIT" ||
		fail "the monitor unit is not active after start"
	[ -f "$DIAG/monitor.heartbeat" ] || fail "the monitor wrote no heartbeat"
	echo "MONITOR_START=OK"
}

cmd_monitor_stop() {
	: >"$DIAG/STOP" 2>/dev/null || true
	systemctl --user stop "$MONITOR_UNIT" 2>/dev/null || true
	i=0
	while [ "$i" -lt 15 ]; do
		systemctl --user is-active --quiet "$MONITOR_UNIT" || break
		i=$((i + 1))
		sleep 1
	done
	if systemctl --user is-active --quiet "$MONITOR_UNIT"; then
		echo "FAIL: the monitor unit is still active" >&2
		exit 1
	fi
	systemctl --user reset-failed "$MONITOR_UNIT" 2>/dev/null || true
	echo "MONITOR_STOP=OK"
}

cmd_status() {
	echo "--- units ---"
	systemctl --user list-units 'task78-*' --all --no-legend --plain || true
	echo "--- listeners ---"
	ss -lntuH | grep -E ':(1844[0-9]|1080[1-9]|1081[01]|19090|19091|18085)\b' || echo "none"
	echo "--- heartbeat ---"
	cat "$DIAG/monitor.heartbeat" 2>/dev/null || echo "none"
}

[ $# -ge 1 ] || fail "usage: wsl-side.sh <action> [args]"
action=$1
shift
case "$action" in
preflight) cmd_preflight ;;
check-addr) cmd_check_addr "$@" ;;
start) cmd_start "$@" ;;
stop) cmd_stop "$@" ;;
monitor-start) cmd_monitor_start ;;
monitor-stop) cmd_monitor_stop ;;
status) cmd_status ;;
*) fail "unknown action: $action" ;;
esac
