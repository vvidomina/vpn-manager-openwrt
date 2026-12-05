#!/bin/sh
# Self-test of the WSL2 unit lifecycle documented in
# analysis/78-xray-build-integration.md 13.5 (Phase 2 and Phase 6): one transient
# systemd unit per scenario role, identified by its unit name, stopped with
# `systemctl --user stop`, bounded by RuntimeMaxSec.
#
# Usage: sh tools/xray/wsl-units-selftest.sh
#
# It runs on the build host only, on loopback, and needs the work directory of the
# build host (build/wsl2-amd64/xray and configs/server/*.json, produced by
# fetch-upstream.sh, build.sh and render-configs.py). No router is involved.
#
# Every check below is a statement about what this systemd (255.4 in WSL2 Ubuntu
# 24.04, cgroup v2) actually did here, not about what a manual promises.
set -u

WORK_DIR=${WORK_DIR:-$HOME/work/task78-work}
XRAY=$WORK_DIR/build/wsl2-amd64/xray
SERVER_CFG=$WORK_DIR/configs/server/vless-reality-xhttp.json
LOG_DIR=$WORK_DIR/logs

XRAY_PORT=18443
HTTP_PORT=19090
EXPIRY_PORT=19091
FOREIGN_PORT=19095

PREFIX=task78-selftest
SERVER=$PREFIX-server
HTTP=$PREFIX-http
EXPIRY=$PREFIX-expiry
REUSE=$PREFIX-reuse
FOREIGN_PID=""

PASS=0
FAIL=0
pass() { PASS=$((PASS + 1)); printf 'PASS: %s\n' "$*"; }
fail() { FAIL=$((FAIL + 1)); printf 'FAIL: %s\n' "$*"; }
expect() { # description want got
	if [ "$2" = "$3" ]; then pass "$1"; else fail "$1 (want '$2', got '$3')"; fi
}

unit_field() { systemctl --user show "$1" -p "$2" --value 2>/dev/null; }
unit_active() { systemctl --user is-active --quiet "$1"; }
listening() { # port
	ss -lntH 2>/dev/null | awk '{print $4}' | grep -q ":$1\$"
}
cgroup_procs() { # unit
	cg=$(unit_field "$1" ControlGroup)
	[ -n "$cg" ] || return 0
	tr '\n' ' ' <"/sys/fs/cgroup$cg/cgroup.procs" 2>/dev/null
}

start_unit() { # unit log-file command...
	unit=$1
	log=$2
	shift 2
	systemd-run --user --unit="$unit" \
		--property=KillMode=control-group \
		--property=RuntimeMaxSec=120 --property=TimeoutStopSec=10 \
		--property=StandardOutput=append:"$log" \
		--property=StandardError=append:"$log" \
		-- "$@" >/dev/null 2>&1
}

# A unit that has already gone makes `systemctl stop` exit 5 ("not loaded"). The
# documented cleanup tolerates exactly that and then checks the state, so the helper
# used below does the same.
stop_unit() { # unit
	systemctl --user stop "$1" >/dev/null 2>&1 || true
}

cleanup_units() {
	for u in "$SERVER" "$HTTP" "$EXPIRY" "$REUSE" "$PREFIX-second"; do
		stop_unit "$u"
	done
	systemctl --user reset-failed "$PREFIX-*" >/dev/null 2>&1 || true
	if [ -n "$FOREIGN_PID" ] && kill -0 "$FOREIGN_PID" 2>/dev/null; then
		kill "$FOREIGN_PID" 2>/dev/null || true
	fi
}
trap cleanup_units EXIT INT TERM

echo "== environment =="
state=$(systemctl --user is-system-running 2>/dev/null)
case "$state" in
running | degraded) pass "user manager usable (systemctl --user is-system-running: $state)" ;;
*) fail "user manager not usable ('$state'); systemd must be PID 1 and systemd=true set in /etc/wsl.conf" ;;
esac
expect "systemd version reported" "systemd 255" "$(systemctl --version 2>/dev/null | head -1 | cut -d' ' -f1-2)"
if [ -x "$XRAY" ] && [ -f "$SERVER_CFG" ]; then
	pass "test artifacts present ($XRAY, $(basename "$SERVER_CFG"))"
else
	fail "test artifacts missing; run fetch-upstream.sh, build.sh and render-configs.py first"
	echo "FAIL: cannot continue without the artifacts"
	exit 1
fi
mkdir -p "$LOG_DIR"

echo "== T1: real Xray server in a transient unit =="
start_unit "$SERVER" "$LOG_DIR/unit-selftest-server.log" "$XRAY" run -c "$SERVER_CFG"
expect "systemd-run accepted the Xray unit" 0 $?
sleep 2
if unit_active "$SERVER"; then pass "unit $SERVER is active"; else
	fail "unit $SERVER is not active"
	tail -5 "$LOG_DIR/unit-selftest-server.log" 2>/dev/null
fi
expect "unit names the identity, not a PID" "$SERVER.service" "$(unit_field "$SERVER" Id)"
expect "KillMode is control-group" "control-group" "$(unit_field "$SERVER" KillMode)"
rmax=$(unit_field "$SERVER" RuntimeMaxUSec)
if [ -n "$rmax" ] && [ "$rmax" != infinity ]; then pass "RuntimeMaxSec is set ($rmax)"; else fail "RuntimeMaxSec is not set ('$rmax')"; fi
if listening "$XRAY_PORT"; then pass "Xray listens on 127.0.0.1:$XRAY_PORT"; else fail "no listener on $XRAY_PORT"; fi
procs=$(cgroup_procs "$SERVER")
if [ -n "$procs" ]; then pass "cgroup of $SERVER holds its process(es): $procs"; else fail "cgroup of $SERVER is empty"; fi

echo "== T2: HTTP helper as a second, independent unit =="
start_unit "$HTTP" "$LOG_DIR/unit-selftest-http.log" python3 -m http.server "$HTTP_PORT" --bind 127.0.0.1 --directory "$WORK_DIR"
expect "systemd-run accepted the HTTP unit" 0 $?
sleep 2
if unit_active "$HTTP" && listening "$HTTP_PORT"; then
	pass "unit $HTTP is active and listens on 127.0.0.1:$HTTP_PORT"
else
	fail "unit $HTTP is not active or not listening"
fi
expect "both units are visible by name prefix" "2" "$(systemctl --user list-units "$PREFIX-[a-z]*" --all --no-legend --plain 2>/dev/null | grep -c .)"

echo "== T3: stop both units by name; processes and listeners must go =="
stop_unit "$SERVER"
stop_unit "$HTTP"
sleep 1
if unit_active "$SERVER"; then fail "$SERVER still active after stop"; else pass "$SERVER is not active after stop"; fi
if unit_active "$HTTP"; then fail "$HTTP still active after stop"; else pass "$HTTP is not active after stop"; fi
if listening "$XRAY_PORT"; then fail "listener on $XRAY_PORT survived the stop"; else pass "no listener on $XRAY_PORT after stop"; fi
if listening "$HTTP_PORT"; then fail "listener on $HTTP_PORT survived the stop"; else pass "no listener on $HTTP_PORT after stop"; fi

echo "== T4: repeated cleanup is a no-op =="
systemctl --user stop "$SERVER" >/dev/null 2>&1
expect "a bare stop of a gone unit exits non-zero (5)" 5 $?
stop_unit "$SERVER"
expect "the documented stop, with || true, is tolerated" 0 $?
stop_unit "$HTTP"
expect "the documented stop of the second unit is tolerated" 0 $?
if listening "$XRAY_PORT" || listening "$HTTP_PORT"; then
	fail "a test listener appeared after the repeated cleanup"
else
	pass "still no test listener after the repeated cleanup"
fi

echo "== T5: RuntimeMaxSec ends the unit and its children without help =="
systemd-run --user --unit="$EXPIRY" --property=RuntimeMaxSec=2 --property=TimeoutStopSec=5 \
	--property=StandardOutput=append:"$LOG_DIR/unit-selftest-expiry.log" \
	--property=StandardError=append:"$LOG_DIR/unit-selftest-expiry.log" \
	-- /bin/sh -c 'python3 -m http.server 19091 --bind 127.0.0.1 & wait' >/dev/null 2>&1
expect "systemd-run accepted the bounded unit" 0 $?
i=0
while [ $i -lt 10 ]; do
	unit_active "$EXPIRY" || break
	i=$((i + 1))
	sleep 1
done
expect "the bounded unit is in the failed state" "failed" "$(unit_field "$EXPIRY" ActiveState)"
expect "systemd records the expiry as a timeout" "timeout" "$(unit_field "$EXPIRY" Result)"
expect "the unit is in a failure state" "failed" "$(systemctl --user is-failed "$EXPIRY" 2>/dev/null)"
if listening "$EXPIRY_PORT"; then fail "listener on $EXPIRY_PORT outlived the runtime limit"; else pass "no listener on $EXPIRY_PORT after the runtime limit"; fi
left=$(cgroup_procs "$EXPIRY")
expect "no process of the expired unit is left" "" "$left"

echo "== T6: a foreign process is never touched =="
python3 -m http.server "$FOREIGN_PORT" --bind 127.0.0.1 >/dev/null 2>&1 &
FOREIGN_PID=$!
sleep 1
if kill -0 "$FOREIGN_PID" 2>/dev/null; then pass "foreign process $FOREIGN_PID started outside systemd"; else fail "could not start the foreign process"; fi
start_unit "$REUSE" "$LOG_DIR/unit-selftest-reuse.log" sleep 30
sleep 1
stop_unit "$REUSE"
sleep 1
if kill -0 "$FOREIGN_PID" 2>/dev/null && listening "$FOREIGN_PORT"; then
	pass "foreign process and its listener survived our stop"
else
	fail "the foreign process or its listener was disturbed"
fi
kill "$FOREIGN_PID" 2>/dev/null || true
wait "$FOREIGN_PID" 2>/dev/null || true
FOREIGN_PID=""
sleep 1
if listening "$FOREIGN_PORT"; then fail "foreign listener $FOREIGN_PORT still there after its own kill"; else pass "foreign listener closed by its own owner"; fi

echo "== T7: a failed unit keeps its name until it is reset =="
start_unit "$EXPIRY" "$LOG_DIR/unit-selftest-expiry.log" sleep 30
expect "reusing the failed unit's name is refused" 1 $?
systemctl --user reset-failed "$EXPIRY" >/dev/null 2>&1
expect "reset-failed succeeds" 0 $?
start_unit "$EXPIRY" "$LOG_DIR/unit-selftest-expiry.log" sleep 30
expect "after reset-failed the name is usable again" 0 $?
if unit_active "$EXPIRY"; then pass "reused unit is active"; else fail "reused unit is not active"; fi
stop_unit "$EXPIRY"
sleep 1
if unit_active "$EXPIRY"; then fail "reused unit did not stop"; else pass "reused unit stopped"; fi

echo "== T8: several units stopped in one call =="
start_unit "$REUSE" "$LOG_DIR/unit-selftest-reuse.log" sleep 30
start_unit "$PREFIX-second" "$LOG_DIR/unit-selftest-second.log" sleep 30
sleep 1
if unit_active "$REUSE" && unit_active "$PREFIX-second"; then pass "both units of the pair started"; else fail "a unit of the pair did not start"; fi
systemctl --user stop "$REUSE" "$PREFIX-second" >/dev/null 2>&1
expect "one stop call for two units succeeds" 0 $?
sleep 1
if unit_active "$REUSE" || unit_active "$PREFIX-second"; then
	fail "a unit of the pair is still active"
else
	pass "both units of the pair are stopped"
fi

echo "== residue =="
cleanup_units
if [ -n "$(systemctl --user list-units "$PREFIX-*" --all --no-legend --plain 2>/dev/null)" ]; then
	fail "units of the self-test are still known to systemd"
	systemctl --user list-units "$PREFIX-*" --all --no-legend --plain
else
	pass "no self-test unit is left"
fi
if listening "$XRAY_PORT" || listening "$HTTP_PORT" || listening "$EXPIRY_PORT" || listening "$FOREIGN_PORT"; then
	fail "a self-test listener is still open"
	ss -lntH | grep -E ":($XRAY_PORT|$HTTP_PORT|$EXPIRY_PORT|$FOREIGN_PORT)\$"
else
	pass "no self-test listener is left"
fi

echo
echo "PASS=$PASS FAIL=$FAIL"
[ "$FAIL" -eq 0 ] || exit 1
echo "unit lifecycle self-test: PASS"
