#!/bin/sh
# Self-test of the Phase 6 WSL2 cleanup block of
# analysis/78-xray-build-integration.md (13.5).
#
# The block is extracted from the report and executed exactly as written; nothing is
# re-implemented here. Cases that need a broken dependency use a PATH shim (a fake `ss`
# or `systemctl`) or the documented CGROUP_ROOT override, so the real block runs against
# a controlled environment instead of a rewritten approximation.
#
# Usage: sh tools/xray/wsl-cleanup-selftest.sh
#
# Needs python3 (extraction), a working `systemd --user`, `ss`, `mktemp`, the AMD64 test
# binary and the rendered server configs in the work directory. It runs on the build host
# on loopback and never contacts a router.
set -u

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
ROOT=$(CDPATH= cd -- "$SCRIPT_DIR/../.." && pwd)
DOC=${DOC:-$ROOT/analysis/78-xray-build-integration.md}
WORK_DIR=${WORK_DIR:-$HOME/work/task78-work}
XRAY=$WORK_DIR/build/wsl2-amd64/xray
CONFIGS=$WORK_DIR/configs/server
SCENARIO=${SCENARIO:-vless-reality-xhttp}
OTHER_SCENARIO=${OTHER_SCENARIO:-vless-grpc-tls}
PORT=${PORT:-18443}
TOKEN=task78selftest
OTHER_TOKEN=task78selftestother

PASS=0
FAIL=0
pass() { PASS=$((PASS + 1)); echo "PASS: $*"; }
fail() { FAIL=$((FAIL + 1)); echo "FAIL: $*"; }

T=$(mktemp -d) || {
	echo "FAIL: cannot create a temporary directory"
	exit 1
}
GEN=$T/gen
W=$T/work
BLOCK=$GEN/phase6.sh
mkdir -p "$GEN" "$W/configs/server" "$W/logs"
XPID=""
UPID=""
APID=""
FPID=""

cleanup() {
	for role in http masq server; do
		systemctl --user stop "task78-$TOKEN-$role" "task78-$OTHER_TOKEN-$role" >/dev/null 2>&1 || true
	done
	systemctl --user reset-failed 'task78-*' >/dev/null 2>&1 || true
	[ -n "$XPID" ] && kill "$XPID" 2>/dev/null
	[ -n "$UPID" ] && kill "$UPID" 2>/dev/null
	[ -n "$APID" ] && kill "$APID" 2>/dev/null
	[ -n "$FPID" ] && kill "$FPID" 2>/dev/null
	rm -rf "$T"
	return 0
}
trap cleanup EXIT INT TERM

run_block() {
	if [ -n "${RUN_CGROUP_ROOT:-}" ]; then
		PATH=${RUN_PATH:-$PATH} CGROUP_ROOT="$RUN_CGROUP_ROOT" sh "$BLOCK" >"$T/out" 2>&1
	else
		PATH=${RUN_PATH:-$PATH} sh "$BLOCK" >"$T/out" 2>&1
	fi
	rc=$?
	RUN_PATH=""
	RUN_CGROUP_ROOT=""
	return 0
}

expect_rc() { # description want
	if [ "$rc" -eq "$2" ]; then
		pass "$1 (exit $rc)"
	else
		fail "$1: exit $rc, last output: $(tail -3 "$T/out" | tr '\n' ' ')"
	fi
}

expect_msg() { # description text
	if grep -qF -- "$2" "$T/out"; then
		pass "$1"
	else
		fail "$1: '$2' not in output: $(tail -3 "$T/out" | tr '\n' ' ')"
	fi
}

start_units() { # token
	for r in http masq server; do
		systemd-run --user --unit="task78-$1-$r" --property=RuntimeMaxSec=300 \
			/bin/sleep 300 >/dev/null 2>&1
	done
	sleep 1
}

stop_units() { # token
	for r in http masq server; do
		systemctl --user stop "task78-$1-$r" >/dev/null 2>&1 || true
	done
	systemctl --user reset-failed "task78-$1-*" >/dev/null 2>&1 || true
}

listening() { [ -n "$(ss -lntuH "sport = :$1" 2>/dev/null)" ]; }

echo "== environment =="
[ -f "$DOC" ] && pass "report found: $DOC" || {
	echo "FAIL: no report at $DOC"
	exit 1
}
if [ -x "$XRAY" ] && [ -f "$CONFIGS/$SCENARIO.json" ] && [ -f "$CONFIGS/$OTHER_SCENARIO.json" ]; then
	pass "test artifacts present (xray, $SCENARIO.json, $OTHER_SCENARIO.json)"
else
	echo "FAIL: missing $XRAY or the rendered server configs; run fetch-upstream.sh, build.sh and render-configs.py"
	exit 1
fi
cp "$CONFIGS/$SCENARIO.json" "$CONFIGS/$OTHER_SCENARIO.json" "$W/configs/server/"

python3 - "$DOC" "$BLOCK" "$W" "$TOKEN" "$PORT" "$SCENARIO" "$XRAY" <<'PY' || exit 1
import sys

doc, out, work, token, port, scen, xray = sys.argv[1:8]
text = open(doc, encoding="utf-8").read().replace("\r\n", "\n")
needle = "# The unit name is the identity"
i = text.index(needle)
j = text.rindex("```sh\n", 0, i)
k = text.index("\n```\n", i)
body = text[j + len("```sh\n"):k]
for old, new in (
    ("WORK=/home/user/work/task78-stage2a", "WORK=" + work),
    ("TOKEN=task78a", "TOKEN=" + token),
    ("<scenario port>", port),
    ("<scenario>", scen),
    ("/home/user/work/task78-work/build/wsl2-amd64/xray", xray),
):
    if old not in body:
        sys.exit("substitution target missing: %r" % old)
    body = body.replace(old, new)
if "<" + "scenario" in body or "task78-stage2a" in body:
    sys.exit("the extracted block still carries a placeholder")
open(out, "w", encoding="utf-8", newline="\n").write(body + "\n")
PY
pass "Phase 6 block extracted from the report and substituted"
sh -n "$BLOCK" && pass "extracted block passes sh -n" || fail "extracted block has a syntax error"

echo
echo "== C1/C8: no unit left; absence confirmed by systemd =="
out=$(systemctl --user show "task78-$TOKEN-server" -p LoadState --value 2>/dev/null)
[ "$out" = "not-found" ] && pass "an absent unit reports LoadState=not-found" ||
	fail "absent unit reports LoadState='$out'"
run_block
expect_rc "cleanup with no unit, no listener, no process" 0
expect_msg "success is only claimed after the checks" "cleanup verified"

echo
echo "== C2: a TCP listener on the scenario port fails the cleanup =="
python3 -m http.server "$PORT" --bind 127.0.0.1 --directory "$W" >/dev/null 2>&1 &
APID=$!
sleep 1
listening "$PORT" && pass "TCP listener on $PORT is up" || fail "TCP listener did not start"
run_block
expect_rc "cleanup with a TCP listener on $PORT" 1
expect_msg "the TCP listener is named" "FAIL: port $PORT still has a listener"
kill "$APID" 2>/dev/null
wait "$APID" 2>/dev/null
APID=""
sleep 1

echo
echo "== C3: a UDP listener on the scenario port fails the cleanup =="
cat >"$T/udp.py" <<'EOF'
import socket
import sys
import time
s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
s.bind(("127.0.0.1", int(sys.argv[1])))
time.sleep(60)
EOF
python3 "$T/udp.py" "$PORT" >/dev/null 2>&1 &
UPID=$!
sleep 1
listening "$PORT" && pass "UDP listener on $PORT is up" || fail "UDP listener did not start"
run_block
expect_rc "cleanup with a UDP listener on $PORT" 1
expect_msg "the UDP listener is named" "FAIL: port $PORT still has a listener"
kill "$UPID" 2>/dev/null
wait "$UPID" 2>/dev/null
UPID=""
sleep 1

echo
echo "== C4: a failing ss is a cleanup failure, not a free port =="
mkdir -p "$T/shim-ss"
cat >"$T/shim-ss/ss" <<'EOF'
#!/bin/sh
echo "ss: simulated failure" >&2
exit 1
EOF
chmod +x "$T/shim-ss/ss"
RUN_PATH=$T/shim-ss:$PATH
run_block
expect_rc "cleanup when ss fails" 1
expect_msg "the ss failure is reported" "ss could not check port"

echo
echo "== C5: the scenario's own Xray process is detected =="
"$XRAY" run -c "$W/configs/server/$SCENARIO.json" >/dev/null 2>&1 &
XPID=$!
sleep 2
run_block
expect_rc "cleanup with the scenario Xray still running" 1
expect_msg "the scenario Xray process is named" "the Xray process of this scenario is still running"
kill "$XPID" 2>/dev/null
wait "$XPID" 2>/dev/null
XPID=""
sleep 1

echo
echo "== C6: another scenario's Xray is not attributed to this one =="
"$XRAY" run -c "$W/configs/server/$OTHER_SCENARIO.json" >/dev/null 2>&1 &
XPID=$!
sleep 2
run_block
expect_rc "cleanup while another scenario's Xray runs" 0
expect_msg "the other scenario's Xray does not fail this cleanup" "cleanup verified"
kill "$XPID" 2>/dev/null
wait "$XPID" 2>/dev/null
XPID=""
sleep 1

echo
echo "== C7: a process carrying this config but not the binary is unverified =="
sh -c 'sleep 60' "$W/configs/server/$SCENARIO.json" &
APID=$!
sleep 1
run_block
expect_rc "cleanup with an unattributable process" 1
expect_msg "the ambiguity is reported" "identity unverified"
kill "$APID" 2>/dev/null
wait "$APID" 2>/dev/null
APID=""
sleep 1

echo
echo "== C9: a failing systemctl show is rejected =="
mkdir -p "$T/shim-show"
cat >"$T/shim-show/systemctl" <<'EOF'
#!/bin/sh
[ "$1" = "--user" ] && shift
if [ "$1" = "show" ]; then
	echo "Failed to connect to bus: simulated" >&2
	exit 1
fi
exec /usr/bin/systemctl --user "$@"
EOF
chmod +x "$T/shim-show/systemctl"
RUN_PATH=$T/shim-show:$PATH
run_block
expect_rc "cleanup when systemctl show fails" 1
expect_msg "the systemctl failure is reported" "systemctl show"
expect_msg "the exit status is part of the message" "exited 1"

echo
echo "== C10: missing state fields are rejected =="
mkdir -p "$T/shim-partial"
cat >"$T/shim-partial/systemctl" <<'EOF'
#!/bin/sh
[ "$1" = "--user" ] && shift
if [ "$1" = "show" ]; then
	echo "LoadState=loaded"
	exit 0
fi
exec /usr/bin/systemctl --user "$@"
EOF
chmod +x "$T/shim-partial/systemctl"
RUN_PATH=$T/shim-partial:$PATH
run_block
expect_rc "cleanup when ActiveState is missing" 1
expect_msg "the missing field is reported" "returned no LoadState/ActiveState"

echo
echo "== C11: an unreadable cgroup.procs is rejected =="
mkdir -p "$T/shim-cg" "$T/cg/fakecg"
: >"$T/cg/fakecg/cgroup.procs"
chmod 000 "$T/cg/fakecg/cgroup.procs"
cat >"$T/shim-cg/systemctl" <<'EOF'
#!/bin/sh
[ "$1" = "--user" ] && shift
if [ "$1" = "show" ]; then
	echo "LoadState=loaded"
	echo "ActiveState=inactive"
	echo "ControlGroup=/fakecg"
	exit 0
fi
exec /usr/bin/systemctl --user "$@"
EOF
chmod +x "$T/shim-cg/systemctl"
RUN_PATH=$T/shim-cg:$PATH
RUN_CGROUP_ROOT=$T/cg
run_block
expect_rc "cleanup with an unreadable cgroup.procs" 1
expect_msg "the unreadable cgroup is reported" "is not readable"

echo
echo "== C12: normal cleanup and repeated cleanup =="
start_units "$TOKEN"
for r in http masq server; do
	systemctl --user is-active --quiet "task78-$TOKEN-$r" || fail "unit $r did not start for the test"
done
run_block
expect_rc "cleanup of three running units" 0
expect_msg "the normal cleanup is verified" "cleanup verified"
for r in http masq server; do
	st=$(systemctl --user show "task78-$TOKEN-$r" -p ActiveState --value 2>/dev/null)
	case "$st" in
	active | activating | deactivating | reloading) fail "unit $r is still $st" ;;
	*) pass "unit $r is not active after cleanup" ;;
	esac
done
run_block
expect_rc "repeated cleanup" 0
expect_msg "repeated cleanup still verifies" "cleanup verified"

echo
echo "== C13: another scenario's unit and process stay untouched =="
start_units "$TOKEN"
start_units "$OTHER_TOKEN"
python3 -m http.server 19095 --bind 127.0.0.1 --directory "$W" >/dev/null 2>&1 &
FPID=$!
sleep 1
run_block
expect_rc "cleanup of this token while another token is present" 0
systemctl --user is-active --quiet "task78-$OTHER_TOKEN-server" && pass "the other token's unit is still active" ||
	fail "the other token's unit was stopped"
listening 19095 && pass "the unrelated listener on 19095 is still open" || fail "the unrelated listener was closed"
kill "$FPID" 2>/dev/null
wait "$FPID" 2>/dev/null
FPID=""
stop_units "$OTHER_TOKEN"

echo
echo "== residue =="
left=$(systemctl --user list-units 'task78-*' --all --no-legend --plain 2>/dev/null | grep .)
[ -z "$left" ] && pass "no task78 unit is left" || fail "units left: $left"
for p in "$PORT" 19090 19091 19095; do
	listening "$p" && fail "port $p still has a listener" || pass "port $p is free"
done

echo
echo "PASS=$PASS FAIL=$FAIL"
[ "$FAIL" -eq 0 ] || exit 1
echo "cleanup block self-test: PASS"
