#!/bin/sh
# Local self-test of the stage-2 helpers.
#
# Runs only on the build host, inside a disposable directory under /tmp. It
# never contacts the router, never opens a network socket and never changes a
# system setting. Its purpose is to show that prepare.sh and cleanup.sh refuse
# what they are supposed to refuse and act only on what they created.
#
# Usage: router-tier2/selftest.sh
#   ARM64=/path/to/openwrt-arm64/xray   (required, real target build)
#   AMD64=/path/to/wsl2-amd64/xray      (required, used as the wrong-architecture case)
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
PREPARE="$SCRIPT_DIR/prepare.sh"
CLEANUP="$SCRIPT_DIR/cleanup.sh"
WORK_DIR=${WORK_DIR:-$HOME/work/task78-work}
ARM64=${ARM64:-$WORK_DIR/build/openwrt-arm64/xray}
AMD64=${AMD64:-$WORK_DIR/build/wsl2-amd64/xray}
LOG=${LOG:-$WORK_DIR/logs/router-tier2-selftest.txt}

[ -f "$PREPARE" ] || { echo "FAIL: $PREPARE not found" >&2; exit 1; }
[ -f "$CLEANUP" ] || { echo "FAIL: $CLEANUP not found" >&2; exit 1; }
[ -f "$ARM64" ] || { echo "FAIL: ARM64 binary not found at $ARM64" >&2; exit 1; }
[ -f "$AMD64" ] || { echo "FAIL: AMD64 binary not found at $AMD64" >&2; exit 1; }

mkdir -p "$(dirname "$LOG")"
: >"$LOG"

FIXTURE=$(mktemp -d /tmp/task78-selftest.XXXXXX)
DECOY_PID=""
SLEEP_PID=""
SLEEP2_PID=""
cleanup_fixture() {
	[ -n "$SLEEP2_PID" ] && kill "$SLEEP2_PID" 2>/dev/null || true
	[ -n "$SLEEP_PID" ] && kill "$SLEEP_PID" 2>/dev/null || true
	[ -n "$DECOY_PID" ] && kill "$DECOY_PID" 2>/dev/null || true
	rm -rf -- "$FIXTURE"
}
trap cleanup_fixture EXIT INT TERM

good=0
bad=0
skipped=0
say() { printf '%s\n' "$*" | tee -a "$LOG"; }

run_expect_refusal() {
	desc=$1
	shift
	out="$FIXTURE/last.txt"
	if "$@" >"$out" 2>&1; then
		say "FAIL  $desc — exited 0, a refusal was required"
		bad=$((bad + 1))
	else
		reason=$(grep -m1 -E '^(FAIL|ABORT|usage)' "$out" || head -1 "$out")
		say "PASS  $desc — refused: $reason"
		good=$((good + 1))
	fi
}

run_expect_success() {
	desc=$1
	shift
	out="$FIXTURE/last.txt"
	if "$@" >"$out" 2>&1; then
		say "PASS  $desc"
		good=$((good + 1))
	else
		say "FAIL  $desc — exited non-zero:"
		sed 's/^/      /' "$out" | tee -a "$LOG"
		bad=$((bad + 1))
	fi
}

check_mode() {
	# path, expected mode in stat form
	actual=$(stat -c '%a' "$1" 2>/dev/null) || actual="?"
	if [ "$actual" = "$2" ]; then
		say "PASS  mode $2 on ${1##*/}"
		good=$((good + 1))
	else
		say "FAIL  mode on ${1##*/} is $actual, expected $2"
		bad=$((bad + 1))
	fi
}

write_plan() {
	# path, token, approval(yes/no), bind(yes/no), rollback(yes/no)
	{
		echo "TASK: 78 stage 2"
		if [ "$3" = yes ]; then echo "APPROVED-BY-OWNER: owner, 2026-12-03"; fi
		echo "TOKEN: $2"
		if [ "$4" = yes ]; then echo "BIND: 127.0.0.1"; fi
		if [ "$5" = yes ]; then echo "ROLLBACK: stop the listed PIDs, then remove /tmp/task78-$2"; fi
	} >"$1"
}

check_config() {
	# path, token
	cat >"$1" <<EOF
{
  "log": {"loglevel": "warning"},
  "inbounds": [{"listen": "127.0.0.1", "port": 1080, "protocol": "socks"}],
  "outbounds": [{"protocol": "freedom"}]
}
EOF
}

STAMP=$(date +%s)
TOKA="selftest${STAMP}a"
TOKB="selftest${STAMP}b"
TOKC="selftest${STAMP}c"
TOKD="selftest${STAMP}d"
TOKE="selftest${STAMP}e"
TOKF="selftest${STAMP}f"
TOKG="selftest${STAMP}g"
TOKH="selftest${STAMP}h"
TOKI="selftest${STAMP}i"
TOKJ="selftest${STAMP}j"
TOKK="selftest${STAMP}k"
PLAN="$FIXTURE/plan.txt"
CFG="$FIXTURE/client.json"
check_config "$CFG"

say "== prepare.sh refusals =="
write_plan "$PLAN" "$TOKA" no yes yes
run_expect_refusal "plan without owner approval" \
	sh "$PREPARE" --token "$TOKA" --plan "$PLAN" --config "$CFG" --binary "$ARM64"

write_plan "$PLAN" "$TOKA" yes no yes
run_expect_refusal "plan without 'BIND: 127.0.0.1'" \
	sh "$PREPARE" --token "$TOKA" --plan "$PLAN" --config "$CFG" --binary "$ARM64"

write_plan "$PLAN" "$TOKA" yes yes no
run_expect_refusal "plan without a rollback step" \
	sh "$PREPARE" --token "$TOKA" --plan "$PLAN" --config "$CFG" --binary "$ARM64"

write_plan "$PLAN" "$TOKA" yes yes yes
run_expect_refusal "plan for a different token" \
	sh "$PREPARE" --token "$TOKB" --plan "$PLAN" --config "$CFG" --binary "$ARM64"

run_expect_refusal "x86-64 binary instead of the AArch64 target build" \
	sh "$PREPARE" --token "$TOKA" --plan "$PLAN" --config "$CFG" --binary "$AMD64"

cat >"$FIXTURE/bad-config.json" <<'EOF'
{"inbounds": [{"listen": "0.0.0.0", "port": 1080, "protocol": "socks"}]}
EOF
run_expect_refusal "config with a non-loopback inbound" \
	sh "$PREPARE" --token "$TOKA" --plan "$PLAN" --config "$FIXTURE/bad-config.json" --binary "$ARM64"

cat >"$FIXTURE/no-socks.json" <<'EOF'
{"inbounds": [{"listen": "127.0.0.1", "port": 1080, "protocol": "http"}]}
EOF
run_expect_refusal "config without a socks inbound" \
	sh "$PREPARE" --token "$TOKA" --plan "$PLAN" --config "$FIXTURE/no-socks.json" --binary "$ARM64"

say ""
say "== prepare.sh success path =="
run_expect_success "valid plan and AArch64 binary accepted" \
	sh "$PREPARE" --token "$TOKA" --plan "$PLAN" --config "$CFG" --binary "$ARM64"
DIR_A="/tmp/task78-$TOKA"
if [ -f "$DIR_A/.task78-owner" ] && grep -qx "token=$TOKA" "$DIR_A/.task78-owner"; then
	say "PASS  ownership marker written for $DIR_A"
	good=$((good + 1))
else
	say "FAIL  ownership marker missing for $DIR_A"
	bad=$((bad + 1))
fi
if pgrep -f "$DIR_A/xray" >/dev/null 2>&1; then
	say "FAIL  prepare.sh started a process"
	bad=$((bad + 1))
else
	say "PASS  prepare.sh started no process"
	good=$((good + 1))
fi
check_mode "$DIR_A" 700
check_mode "$DIR_A/xray" 700
check_mode "$DIR_A/client.json" 600
check_mode "$DIR_A/plan.txt" 600
check_mode "$DIR_A/.task78-owner" 600
run_expect_refusal "re-using an existing test directory" \
	sh "$PREPARE" --token "$TOKA" --plan "$PLAN" --config "$CFG" --binary "$ARM64"

say ""
say "== cleanup.sh refusals =="
run_expect_success "unknown token with no directory" sh "$CLEANUP" "$TOKE"
mkdir -p "/tmp/task78-$TOKB"
printf 'not ours\n' >"/tmp/task78-$TOKB/notes.txt"
run_expect_refusal "directory without an ownership marker" sh "$CLEANUP" "$TOKB"
if [ -f "/tmp/task78-$TOKB/notes.txt" ]; then
	say "PASS  foreign directory preserved"
	good=$((good + 1))
else
	say "FAIL  foreign directory was deleted"
	bad=$((bad + 1))
fi
rm -rf -- "/tmp/task78-$TOKB"

say ""
say "== cleanup.sh process identity =="
write_plan "$PLAN" "$TOKD" yes yes yes
run_expect_success "prepare for the identity tests" \
	sh "$PREPARE" --token "$TOKD" --plan "$PLAN" --config "$CFG" --binary "$ARM64"
DIR_D="/tmp/task78-$TOKD"

# A process that merely mentions the path in its command line, with a different
# executable, must not be signalled.
bash -c 'sleep 120' "$DIR_D/xray" &
DECOY_PID=$!
sleep 0.3
run_expect_success "cleanup with a decoy process that only mentions the path" sh "$CLEANUP" "$TOKD"
if kill -0 "$DECOY_PID" 2>/dev/null; then
	say "PASS  decoy process left untouched"
	good=$((good + 1))
else
	say "FAIL  decoy process was killed"
	bad=$((bad + 1))
fi
kill "$DECOY_PID" 2>/dev/null || true
wait "$DECOY_PID" 2>/dev/null || true
DECOY_PID=""

write_plan "$PLAN" "$TOKC" yes yes yes
run_expect_success "prepare for the termination test" \
	sh "$PREPARE" --token "$TOKC" --plan "$PLAN" --config "$CFG" --binary "$ARM64"
DIR_C="/tmp/task78-$TOKC"
# A runnable stand-in with the exact expected identity (path, command line,
# start time); the real AArch64 binary cannot execute on this host.
cp /bin/sleep "$DIR_C/xray"
"$DIR_C/xray" 120 &
SLEEP_PID=$!
sleep 0.3
if [ "$(readlink "/proc/$SLEEP_PID/exe")" = "$DIR_C/xray" ]; then
	say "PASS  stand-in process identity is $DIR_C/xray"
	good=$((good + 1))
else
	say "FAIL  stand-in process identity does not match"
	bad=$((bad + 1))
fi
run_expect_success "cleanup terminates the verified process and removes the directory" sh "$CLEANUP" "$TOKC"
if kill -0 "$SLEEP_PID" 2>/dev/null; then
	say "FAIL  verified process still running"
	bad=$((bad + 1))
else
	say "PASS  verified process gone"
	good=$((good + 1))
fi
SLEEP_PID=""
if [ -e "$DIR_C" ]; then
	say "FAIL  $DIR_C still exists"
	bad=$((bad + 1))
else
	say "PASS  $DIR_C removed"
	good=$((good + 1))
fi

say ""
say "== cleanup.sh foreign entries =="
write_plan "$PLAN" "$TOKF" yes yes yes
run_expect_success "prepare for the foreign-file test" \
	sh "$PREPARE" --token "$TOKF" --plan "$PLAN" --config "$CFG" --binary "$ARM64"
DIR_F="/tmp/task78-$TOKF"
printf 'operator data\n' >"$DIR_F/important.log"
run_expect_refusal "cleanup with an unexpected important.log" sh "$CLEANUP" "$TOKF"
if [ -f "$DIR_F/important.log" ] && [ -f "$DIR_F/xray" ]; then
	say "PASS  important.log and the test directory preserved"
	good=$((good + 1))
else
	say "FAIL  data was removed after the refusal"
	bad=$((bad + 1))
fi
rm -rf -- "$DIR_F"

write_plan "$PLAN" "$TOKG" yes yes yes
run_expect_success "prepare for the foreign-directory test" \
	sh "$PREPARE" --token "$TOKG" --plan "$PLAN" --config "$CFG" --binary "$ARM64"
DIR_G="/tmp/task78-$TOKG"
mkdir "$DIR_G/extra-dir"
run_expect_refusal "cleanup with an unexpected directory" sh "$CLEANUP" "$TOKG"
if [ -d "$DIR_G/extra-dir" ]; then
	say "PASS  foreign directory preserved"
	good=$((good + 1))
else
	say "FAIL  foreign directory was removed"
	bad=$((bad + 1))
fi
rm -rf -- "$DIR_G"

write_plan "$PLAN" "$TOKH" yes yes yes
run_expect_success "prepare for the symlink test" \
	sh "$PREPARE" --token "$TOKH" --plan "$PLAN" --config "$CFG" --binary "$ARM64"
DIR_H="/tmp/task78-$TOKH"
ln -s /etc/hostname "$DIR_H/link"
run_expect_refusal "cleanup with an unexpected symbolic link" sh "$CLEANUP" "$TOKH"
if [ -L "$DIR_H/link" ]; then
	say "PASS  symbolic link preserved"
	good=$((good + 1))
else
	say "FAIL  symbolic link was removed"
	bad=$((bad + 1))
fi
rm -rf -- "$DIR_H"

say ""
say "== cleanup.sh hidden and special entries =="
# A name beginning with two dots is not matched by `"$dir"/.[!.]*`; it must
# still be seen and must stop the cleanup.
write_plan "$PLAN" "$TOKJ" yes yes yes
run_expect_success "prepare for the double-dot hidden-file test" \
	sh "$PREPARE" --token "$TOKJ" --plan "$PLAN" --config "$CFG" --binary "$ARM64"
DIR_J="/tmp/task78-$TOKJ"
printf 'hidden operator data\n' >"$DIR_J/..important"
run_expect_refusal "cleanup with a ..important file" sh "$CLEANUP" "$TOKJ"
if [ -f "$DIR_J/..important" ] && [ -f "$DIR_J/xray" ] && [ -f "$DIR_J/client.json" ] &&
	[ -f "$DIR_J/.task78-owner" ] && [ -d "$DIR_J" ]; then
	say "PASS  ..important and the rest of the test directory preserved"
	good=$((good + 1))
else
	say "FAIL  data was removed after the refusal"
	bad=$((bad + 1))
fi
rm -rf -- "$DIR_J"

# An allowed name is not enough: the object must be a regular file. A FIFO in
# place of plan.txt must stop the cleanup and must not be removed.
if ! command -v mkfifo >/dev/null 2>&1; then
	say "SKIP  FIFO test: mkfifo is not available on this host"
	skipped=$((skipped + 1))
else
	write_plan "$PLAN" "$TOKK" yes yes yes
	run_expect_success "prepare for the FIFO test" \
		sh "$PREPARE" --token "$TOKK" --plan "$PLAN" --config "$CFG" --binary "$ARM64"
	DIR_K="/tmp/task78-$TOKK"
	rm -f -- "$DIR_K/plan.txt"
	mkfifo "$DIR_K/plan.txt"
	run_expect_refusal "cleanup with a FIFO in place of plan.txt" sh "$CLEANUP" "$TOKK"
	if [ -p "$DIR_K/plan.txt" ] && [ -f "$DIR_K/xray" ] && [ -f "$DIR_K/client.json" ] &&
		[ -f "$DIR_K/.task78-owner" ] && [ -d "$DIR_K" ]; then
		say "PASS  FIFO and the rest of the test directory preserved"
		good=$((good + 1))
	else
		say "FAIL  data was removed after the refusal"
		bad=$((bad + 1))
	fi
	rm -rf -- "$DIR_K"
fi

say ""
say "== cleanup.sh start-time identity (PID-reuse proxy) =="
write_plan "$PLAN" "$TOKI" yes yes yes
run_expect_success "prepare for the start-time test" \
	sh "$PREPARE" --token "$TOKI" --plan "$PLAN" --config "$CFG" --binary "$ARM64"
DIR_I="/tmp/task78-$TOKI"
cp /bin/sleep "$DIR_I/xray"
# A process is ours only if it started no earlier than the recorded creation
# time; this is the same comparison that protects against PID reuse.
"$DIR_I/xray" 120 &
SLEEP2_PID=$!
sleep 0.3
future=$(( $(date +%s) + 3600 ))
sed -i "s/^created=.*/created=$future/" "$DIR_I/.task78-owner"
run_expect_success "cleanup ignores a process that started before the recorded creation time" sh "$CLEANUP" "$TOKI"
if kill -0 "$SLEEP2_PID" 2>/dev/null; then
	say "PASS  process with a non-matching start time left untouched"
	good=$((good + 1))
else
	say "FAIL  process with a non-matching start time was killed"
	bad=$((bad + 1))
fi
kill "$SLEEP2_PID" 2>/dev/null || true
wait "$SLEEP2_PID" 2>/dev/null || true
SLEEP2_PID=""

# Leave nothing behind from the successful prepare.
rm -rf -- "$DIR_A"

say ""
say "== summary =="
say "PASS: $good  FAIL: $bad  SKIP: $skipped"
[ "$bad" -eq 0 ] || { say "RESULT: FAILED"; exit 1; }
say "RESULT: stage-2 helpers behave as documented (no router was contacted)"
say "log: $LOG"
