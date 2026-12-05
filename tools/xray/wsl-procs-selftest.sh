#!/bin/sh
# Self-test of wsl-procs.sh: verified identification, bounded escalation and the
# hard per-process deadline. Runs on the build host (WSL2) inside a disposable
# directory; it starts only its own mock processes (copies of /bin/sleep) and
# never contacts a device.
#
# Usage: sh tools/xray/wsl-procs-selftest.sh
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
PROCS="$SCRIPT_DIR/wsl-procs.sh"
FIXTURE=$(mktemp -d /tmp/t78wslprocs.XXXXXX)
good=0
bad=0
EXTRA_PIDS=""

cleanup_fixture() {
	for pid in $EXTRA_PIDS; do
		kill -9 "$pid" 2>/dev/null || true
	done
	rm -rf -- "$FIXTURE"
}
trap cleanup_fixture EXIT INT TERM

say() { printf '%s\n' "$*"; }
pass() {
	say "PASS  $*"
	good=$((good + 1))
}
fail() {
	say "FAIL  $*"
	bad=$((bad + 1))
}

pid_of() { sed -n 's/^.*pid=\([0-9][0-9]*\).*$/\1/p' "$1" | head -1; }
child_of() { sed -n 's/^.*child=\([0-9][0-9]*\).*$/\1/p' "$1" | head -1; }
alive() { [ -d "/proc/$1" ]; }

expect_rc() {
	# description, expected(0|nonzero), command...
	desc=$1
	want=$2
	shift 2
	out="$FIXTURE/last.txt"
	if "$@" >"$out" 2>&1; then rc=0; else rc=1; fi
	if { [ "$want" = 0 ] && [ "$rc" -eq 0 ]; } || { [ "$want" = nonzero ] && [ "$rc" -ne 0 ]; }; then
		reason=$(grep -m1 -E '^(FAIL|ABORT|nothing to stop|no recorded)' "$out" || head -1 "$out")
		pass "$desc — $reason"
	else
		fail "$desc — unexpected exit status $rc"
		sed 's/^/      /' "$out"
	fi
}

echo "== normal stop =="
R="$FIXTURE/a.rec"
sh "$PROCS" start --record "$R" --role helper --log "$FIXTURE/a.log" -- sleep 60 >"$FIXTURE/start.txt" 2>&1
PID=$(pid_of "$R")
if [ -n "$PID" ] && alive "$PID"; then
	pass "start recorded a live process (pid=$PID)"
else
	fail "start did not record a live process"
fi
if grep -q "role=helper" "$R" && grep -q "exe=/usr/bin/sleep" "$R" && grep -q "start=" "$R" && grep -q "argv=" "$R"; then
	pass "record carries role, executable, start time and command line hash"
else
	fail "record is missing fields: $(cat "$R")"
fi
expect_rc "stop terminates the verified process" 0 sh "$PROCS" stop --record "$R"
alive "$PID" && fail "process $PID survived stop" || pass "process is gone"
[ -e "$R" ] && fail "record survived a successful stop" || pass "record removed"

echo ""
echo "== repeated cleanup =="
expect_rc "second stop reports nothing to stop" 0 sh "$PROCS" stop --record "$R"

echo ""
echo "== already exited =="
R2="$FIXTURE/b.rec"
# `start` verifies liveness one second after launching, so the stand-in must
# outlive that check before it is allowed to exit on its own.
sh "$PROCS" start --record "$R2" --role short --log "$FIXTURE/b.log" -- sleep 3 >/dev/null 2>&1
P2=$(pid_of "$R2")
if [ -n "$P2" ]; then
	pass "short-lived process recorded (pid=$P2)"
else
	fail "start did not record the short-lived process"
fi
sleep 5
expect_rc "stop accepts a process that already exited" 0 sh "$PROCS" stop --record "$R2"
grep -q 'already exited' "$FIXTURE/last.txt" && pass "the run recognised the stale record" || fail "stale record not recognised"
[ -e "$R2" ] && fail "record kept after a stale stop" || pass "record removed after a stale stop"

echo ""
echo "== foreign process must not be signalled =="
sleep 60 &
FOREIGN=$!
EXTRA_PIDS="$EXTRA_PIDS $FOREIGN"
sleep 0.3
R3="$FIXTURE/c.rec"
START=$(awk '{sub(/.*\) /, ""); print $20}' "/proc/$FOREIGN/stat")
BTIME=$(awk '/^btime / {print $2}' /proc/stat)
EPOCH=$((BTIME + START / $(getconf CLK_TCK)))
HASH=$(tr '\0' '\n' <"/proc/$FOREIGN/cmdline" | sha256sum | awk '{print $1}')
printf 'role=foreign pid=%s exe=/tmp/not-the-binary start=%s argv=%s\n' "$FOREIGN" "$EPOCH" "$HASH" >"$R3"
expect_rc "stop refuses a PID whose executable differs" nonzero sh "$PROCS" stop --record "$R3"
alive "$FOREIGN" && pass "the foreign process is still alive" || fail "the foreign process was signalled"
[ -e "$R3" ] && pass "record kept for inspection" || fail "record removed after a refusal"

echo ""
echo "== same name, different path =="
mkdir -p "$FIXTURE/a" "$FIXTURE/b"
cp /bin/sleep "$FIXTURE/a/tool"
cp /bin/sleep "$FIXTURE/b/tool"
"$FIXTURE/b/tool" 60 &
OTHER=$!
EXTRA_PIDS="$EXTRA_PIDS $OTHER"
sleep 0.3
R4="$FIXTURE/d.rec"
START=$(awk '{sub(/.*\) /, ""); print $20}' "/proc/$OTHER/stat")
EPOCH=$((BTIME + START / $(getconf CLK_TCK)))
HASH=$(tr '\0' '\n' <"/proc/$OTHER/cmdline" | sha256sum | awk '{print $1}')
printf 'role=clone pid=%s exe=%s start=%s argv=%s\n' "$OTHER" "$FIXTURE/a/tool" "$EPOCH" "$HASH" >"$R4"
expect_rc "stop refuses a binary with the same name in another path" nonzero sh "$PROCS" stop --record "$R4"
alive "$OTHER" && pass "that process is still alive" || fail "that process was signalled"

echo ""
echo "== start time mismatch (PID reuse) =="
R5="$FIXTURE/e.rec"
sh "$PROCS" start --record "$R5" --role reuse --log "$FIXTURE/e.log" -- sleep 60 >/dev/null 2>&1
P5=$(pid_of "$R5")
sed -i 's/start=[0-9][0-9]*/start=1/' "$R5"
expect_rc "stop refuses a record whose start time no longer matches" nonzero sh "$PROCS" stop --record "$R5"
alive "$P5" && pass "the process was left running" || fail "the process was signalled despite the mismatch"
kill -9 "$P5" 2>/dev/null || true
rm -f "$R5"

echo ""
echo "== several processes for one scenario =="
R6="$FIXTURE/f.rec"
sh "$PROCS" start --record "$R6" --role server --log "$FIXTURE/f.log" -- sleep 60 >/dev/null 2>&1
P6=$(pid_of "$R6")
sh "$PROCS" start --record "$R6" --role helper --log "$FIXTURE/f2.log" -- sleep 60 >/dev/null 2>&1
P7=$(sed -n 's/^.*pid=\([0-9][0-9]*\).*$/\1/p' "$R6" | sed -n 2p)
if [ -n "$P6" ] && [ -n "$P7" ] && [ "$P6" != "$P7" ]; then
	pass "two processes recorded under one record ($P6, $P7)"
else
	fail "could not record two processes"
fi
expect_rc "stop terminates both processes" 0 sh "$PROCS" stop --record "$R6"
if alive "$P6" || alive "$P7"; then
	fail "a process of the scenario survived"
else
	pass "both processes are gone"
fi

echo ""
echo "== empty record =="
R7="$FIXTURE/g.rec"
: >"$R7"
expect_rc "stop refuses an empty record" nonzero sh "$PROCS" stop --record "$R7"

echo ""
echo "== hard deadline =="
R8="$FIXTURE/h.rec"
sh "$PROCS" start --record "$R8" --role bounded --timeout 2 --log "$FIXTURE/h.log" -- sleep 30 >/dev/null 2>&1
P8=$(pid_of "$R8")
C8=$(child_of "$R8")
if [ -n "$P8" ] && alive "$P8"; then
	pass "bounded process started (wrapper pid=$P8, child=$C8)"
else
	fail "bounded process did not start"
fi
sleep 5
alive "$P8" && fail "the wrapper survived its deadline" || pass "the wrapper is gone at its deadline"
if [ -n "$C8" ]; then
	alive "$C8" && fail "the child survived its deadline" || pass "the child is gone at its deadline"
else
	fail "the record did not capture the wrapped child"
fi
expect_rc "stop after the deadline reports nothing running" 0 sh "$PROCS" stop --record "$R8"

echo ""
echo "== deadline survives the controlling shell =="
R9="$FIXTURE/i.rec"
# The shell that starts the process exits at once; the deadline must still fire.
sh -c "sh '$PROCS' start --record '$R9' --role orphan --timeout 2 --log '$FIXTURE/i.log' -- sleep 30 >/dev/null 2>&1; exit 0"
P9=$(pid_of "$R9")
C9=$(child_of "$R9")
if [ -n "$P9" ]; then
	pass "the deadline was recorded after the controller exited (pid=$P9)"
else
	fail "no record was written"
fi
sleep 5
if [ -n "$P9" ] && alive "$P9"; then
	fail "the process outlived the deadline after the controller exited"
else
	pass "the process ended at its deadline without a controller"
fi
if [ -n "$C9" ] && alive "$C9"; then
	fail "the wrapped child outlived the deadline"
else
	pass "the wrapped child ended at its deadline"
fi
sh "$PROCS" stop --record "$R9" >/dev/null 2>&1 || true

echo ""
echo "== HTTP helper shape (the real use) =="
R10="$FIXTURE/j.rec"
mkdir -p "$FIXTURE/serve"
echo "payload" >"$FIXTURE/serve/payload.bin"
if command -v python3 >/dev/null 2>&1; then
	sh "$PROCS" start --record "$R10" --role http --log "$FIXTURE/j.log" -- \
		python3 -m http.server 19090 --bind 127.0.0.1 --directory "$FIXTURE/serve" >/dev/null 2>&1
	P10=$(pid_of "$R10")
	sleep 1
	if curl -fsS --max-time 5 http://127.0.0.1:19090/payload.bin | grep -q payload; then
		pass "the recorded helper serves its content"
	else
		fail "the recorded helper did not serve its content"
	fi
	expect_rc "stop terminates the real helper" 0 sh "$PROCS" stop --record "$R10"
	if curl -fsS --max-time 2 http://127.0.0.1:19090/payload.bin >/dev/null 2>&1; then
		fail "the helper still answers after stop"
	else
		pass "the helper no longer answers"
	fi
else
	say "SKIP  python3 not available; the real helper was not started"
fi

echo ""
echo "== summary =="
say "PASS: $good  FAIL: $bad"
[ "$bad" -eq 0 ] || {
	say "RESULT: FAILED"
	exit 1
}
say "RESULT: the WSL2 lifecycle helper behaves as documented (no device was contacted)"
