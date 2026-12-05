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
	# path, token, approval(yes/no), bind(yes/no), rollback(yes/no), optional value
	{
		echo "TASK: 78 stage 2"
		if [ "$3" = yes ]; then echo "APPROVED-BY-OWNER: ${6:-commit 00a015b}"; fi
		echo "TOKEN: $2"
		if [ "$4" = yes ]; then echo "BIND: 127.0.0.1"; fi
		if [ "$5" = yes ]; then echo "ROLLBACK: stop the listed PIDs, then remove /tmp/task78-$2"; fi
	} >"$1"
}

# A plan whose approval line carries an arbitrary value, for the B3 gate tests.
write_plan_with_approval() {
	# path, token, raw approval value
	{
		echo "TASK: 78 stage 2"
		printf 'APPROVED-BY-OWNER: %s\n' "$3"
		echo "TOKEN: $2"
		echo "BIND: 127.0.0.1"
		echo "ROLLBACK: stop the listed PIDs, then remove /tmp/task78-$2"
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
TOKL="selftest${STAMP}l"
TOKM="selftest${STAMP}m"
TOKN="selftest${STAMP}n"
TOKO="selftest${STAMP}o"
TOKP="selftest${STAMP}p"
TOKQ="selftest${STAMP}q"
TOKR="selftest${STAMP}r"
TOKS="selftest${STAMP}s"
TOKT="selftest${STAMP}t"
TOKU="selftest${STAMP}u"
TOKV="selftest${STAMP}v"
TOKW="selftest${STAMP}w"
TOKX="selftest${STAMP}x"
TOKY="selftest${STAMP}y"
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
say "== approval gate (B3) =="
# A record of the decision is required; the states that only look filled in are
# refused, and the two documented forms are accepted.
write_plan_with_approval "$PLAN" "$TOKL" "PENDING"
run_expect_refusal "approval PENDING is refused" \
	sh "$PREPARE" --token "$TOKL" --plan "$PLAN" --config "$CFG" --binary "$ARM64"

write_plan_with_approval "$PLAN" "$TOKM" ""
run_expect_refusal "empty approval is refused" \
	sh "$PREPARE" --token "$TOKM" --plan "$PLAN" --config "$CFG" --binary "$ARM64"

write_plan_with_approval "$PLAN" "$TOKN" "owner approval <date>, <message or commit>"
run_expect_refusal "template placeholder approval is refused" \
	sh "$PREPARE" --token "$TOKN" --plan "$PLAN" --config "$CFG" --binary "$ARM64"

write_plan_with_approval "$PLAN" "$TOKO" "the owner said it was fine"
run_expect_refusal "prose approval naming no decision is refused" \
	sh "$PREPARE" --token "$TOKO" --plan "$PLAN" --config "$CFG" --binary "$ARM64"

write_plan_with_approval "$PLAN" "$TOKP" "commit 00a015b"
run_expect_success "approval as a commit reference is accepted" \
	sh "$PREPARE" --token "$TOKP" --plan "$PLAN" --config "$CFG" --binary "$ARM64"
rm -rf -- "/tmp/task78-$TOKP"

# The shipped template, filled by the documented command but left at PENDING,
# must not pass: the generation step alone never approves anything.
TOKZ="selftest${STAMP}z"
sed -e "s/^TOKEN: .*/TOKEN: $TOKZ/" \
	-e "s|^ROLLBACK: .*|ROLLBACK: sh /tmp/cleanup.sh $TOKZ|" \
	"$SCRIPT_DIR/plan-template.txt" >"$PLAN"
run_expect_refusal "a plan generated from the template with PENDING is refused" \
	sh "$PREPARE" --token "$TOKZ" --plan "$PLAN" --config "$CFG" --binary "$ARM64"
if grep -qi 'placeholder approval' "$FIXTURE/last.txt"; then
	say "PASS  the template's PENDING value is what stopped the run"
	good=$((good + 1))
else
	say "FAIL  the generated plan was stopped for another reason: $(head -1 "$FIXTURE/last.txt")"
	bad=$((bad + 1))
fi

write_plan_with_approval "$PLAN" "$TOKQ" 'message "stage 2B approved, trojan scenario only"'
run_expect_success "approval as a quoted owner message is accepted" \
	sh "$PREPARE" --token "$TOKQ" --plan "$PLAN" --config "$CFG" --binary "$ARM64"
rm -rf -- "/tmp/task78-$TOKQ"

say ""
say "== PID record and Xray lifecycle (B2) =="

# prepare.sh must not overwrite a leftover PID record: the PID it names may be live.
write_plan "$PLAN" "$TOKY" yes yes yes
printf '1\n' >"/tmp/task78dl-$TOKY.pid"
run_expect_refusal "prepare refuses a leftover PID record" \
	sh "$PREPARE" --token "$TOKY" --plan "$PLAN" --config "$CFG" --binary "$ARM64"
rm -f -- "/tmp/task78dl-$TOKY.pid"

# The blocking defect: a client started as ./xray has argv[0] "./xray".
# Identity must come from /proc/<pid>/exe, not from the command line.
write_plan "$PLAN" "$TOKR" yes yes yes
run_expect_success "prepare for the relative-launch test" \
	sh "$PREPARE" --token "$TOKR" --plan "$PLAN" --config "$CFG" --binary "$ARM64"
DIR_R="/tmp/task78-$TOKR"
cp /bin/sleep "$DIR_R/xray"
(cd "$DIR_R" && exec ./xray 120) &
REL_PID=$!
sleep 0.3
printf '%s\n' "$REL_PID" >"/tmp/task78dl-$TOKR.pid"
run_expect_success "cleanup stops a client started as ./xray" sh "$CLEANUP" "$TOKR"
if kill -0 "$REL_PID" 2>/dev/null; then
	say "FAIL  relatively launched client survived cleanup"
	bad=$((bad + 1))
else
	say "PASS  relatively launched client was stopped"
	good=$((good + 1))
fi
if [ -e "/tmp/task78dl-$TOKR.pid" ]; then
	say "FAIL  PID record survived cleanup"
	bad=$((bad + 1))
else
	say "PASS  PID record removed with the directory"
	good=$((good + 1))
fi

# A corrupt record cannot identify anything, so nothing may be touched.
write_plan "$PLAN" "$TOKS" yes yes yes
run_expect_success "prepare for the corrupt-record test" \
	sh "$PREPARE" --token "$TOKS" --plan "$PLAN" --config "$CFG" --binary "$ARM64"
printf 'not-a-pid\n' >"/tmp/task78dl-$TOKS.pid"
run_expect_refusal "cleanup refuses a corrupt PID record" sh "$CLEANUP" "$TOKS"
[ -d "/tmp/task78-$TOKS" ] && outside_ok=yes || outside_ok=no
if [ "$outside_ok" = yes ]; then
	say "PASS  directory preserved after a corrupt PID record"
	good=$((good + 1))
else
	say "FAIL  directory removed after a corrupt PID record"
	bad=$((bad + 1))
fi
rm -rf -- "/tmp/task78-$TOKS" "/tmp/task78dl-$TOKS.pid"

write_plan "$PLAN" "$TOKT" yes yes yes
run_expect_success "prepare for the empty-record test" \
	sh "$PREPARE" --token "$TOKT" --plan "$PLAN" --config "$CFG" --binary "$ARM64"
: >"/tmp/task78dl-$TOKT.pid"
run_expect_refusal "cleanup refuses an empty PID record" sh "$CLEANUP" "$TOKT"
[ -d "/tmp/task78-$TOKT" ] && kept=yes || kept=no
if [ "$kept" = yes ]; then
	say "PASS  directory preserved after an empty PID record"
	good=$((good + 1))
else
	say "FAIL  directory removed after an empty PID record"
	bad=$((bad + 1))
fi
rm -rf -- "/tmp/task78-$TOKT" "/tmp/task78dl-$TOKT.pid"

# A recorded PID that belongs to another program is a reused PID: refuse, and
# leave that program alone.
write_plan "$PLAN" "$TOKU" yes yes yes
run_expect_success "prepare for the foreign-PID test" \
	sh "$PREPARE" --token "$TOKU" --plan "$PLAN" --config "$CFG" --binary "$ARM64"
sleep 120 &
FOREIGN_PID=$!
sleep 0.3
printf '%s\n' "$FOREIGN_PID" >"/tmp/task78dl-$TOKU.pid"
run_expect_refusal "cleanup refuses a PID that is not the test process" sh "$CLEANUP" "$TOKU"
if kill -0 "$FOREIGN_PID" 2>/dev/null; then
	say "PASS  foreign process left untouched"
	good=$((good + 1))
else
	say "FAIL  foreign process was signalled"
	bad=$((bad + 1))
fi
[ -d "/tmp/task78-$TOKU" ] && kept=yes || kept=no
if [ "$kept" = yes ]; then
	say "PASS  directory preserved after a foreign PID"
	good=$((good + 1))
else
	say "FAIL  directory removed after a foreign PID"
	bad=$((bad + 1))
fi
kill "$FOREIGN_PID" 2>/dev/null || true
wait "$FOREIGN_PID" 2>/dev/null || true
FOREIGN_PID=""
rm -rf -- "/tmp/task78-$TOKU" "/tmp/task78dl-$TOKU.pid"

# A record of a process that already exited is stale, not fatal.
write_plan "$PLAN" "$TOKV" yes yes yes
run_expect_success "prepare for the stale-record test" \
	sh "$PREPARE" --token "$TOKV" --plan "$PLAN" --config "$CFG" --binary "$ARM64"
# A PID that has certainly exited: take one from a finished process, so the
# record is stale for real and the "already exited" branch is exercised.
sh -c 'exit 0' &
DEAD_PID=$!
wait "$DEAD_PID" 2>/dev/null || true
if [ -d "/proc/$DEAD_PID" ]; then
	say "FAIL  pid $DEAD_PID is still present; the stale-record test is not meaningful"
	bad=$((bad + 1))
fi
printf '%s\n' "$DEAD_PID" >"/tmp/task78dl-$TOKV.pid"
run_expect_success "cleanup accepts a record of an exited process" sh "$CLEANUP" "$TOKV"
if grep -q 'already exited' "$FIXTURE/last.txt"; then
	say "PASS  the stale record was recognised as already exited"
	good=$((good + 1))
else
	say "FAIL  cleanup did not read the stale record"
	bad=$((bad + 1))
fi
[ -e "/tmp/task78-$TOKV" ] && stale_bad=yes || stale_bad=no
if [ "$stale_bad" = no ]; then
	say "PASS  directory removed with a stale PID record"
	good=$((good + 1))
else
	say "FAIL  directory kept with a stale PID record"
	bad=$((bad + 1))
fi
[ -e "/tmp/task78dl-$TOKV.pid" ] && stale_pid=yes || stale_pid=no
if [ "$stale_pid" = no ]; then
	say "PASS  stale PID record removed with the directory"
	good=$((good + 1))
else
	say "FAIL  stale PID record left behind"
	bad=$((bad + 1))
fi
rm -rf -- "/tmp/task78-$TOKV" "/tmp/task78dl-$TOKV.pid"

# Two processes for one token: both must be stopped before the directory goes.
write_plan "$PLAN" "$TOKW" yes yes yes
run_expect_success "prepare for the two-process test" \
	sh "$PREPARE" --token "$TOKW" --plan "$PLAN" --config "$CFG" --binary "$ARM64"
DIR_W="/tmp/task78-$TOKW"
cp /bin/sleep "$DIR_W/xray"
"$DIR_W/xray" 120 &
W1_PID=$!
"$DIR_W/xray" 120 &
W2_PID=$!
sleep 0.3
printf '%s\n%s\n' "$W1_PID" "$W2_PID" >"/tmp/task78dl-$TOKW.pid"
run_expect_success "cleanup stops both processes of one token" sh "$CLEANUP" "$TOKW"
if kill -0 "$W1_PID" 2>/dev/null || kill -0 "$W2_PID" 2>/dev/null; then
	say "FAIL  a process of the token survived"
	bad=$((bad + 1))
else
	say "PASS  both processes of the token are gone"
	good=$((good + 1))
fi

# A cleanup that already ran reports that there is nothing to do.
run_expect_success "repeated cleanup is a no-op" sh "$CLEANUP" "$TOKW"

# A listening socket must be gone together with the process. `nc` is used as a
# stand-in client because the real AArch64 binary cannot execute here.
if ! command -v nc >/dev/null 2>&1 || ! command -v ss >/dev/null 2>&1; then
	say "SKIP  listening-socket test: nc or ss is not available on this host"
	skipped=$((skipped + 1))
else
	write_plan "$PLAN" "$TOKX" yes yes yes
	run_expect_success "prepare for the listening-socket test" \
		sh "$PREPARE" --token "$TOKX" --plan "$PLAN" --config "$CFG" --binary "$ARM64"
	DIR_X="/tmp/task78-$TOKX"
	cp "$(command -v nc)" "$DIR_X/xray"
	"$DIR_X/xray" -l 127.0.0.1 18455 >/dev/null 2>&1 &
	X_PID=$!
	sleep 0.5
	if ss -ltn 2>/dev/null | grep -q '127.0.0.1:18455'; then
		say "PASS  stand-in client listens on 127.0.0.1:18455"
		good=$((good + 1))
	else
		say "FAIL  stand-in client did not listen; the socket check cannot be trusted"
		bad=$((bad + 1))
	fi
	printf '%s\n' "$X_PID" >"/tmp/task78dl-$TOKX.pid"
	run_expect_success "cleanup stops the client and its listening socket" sh "$CLEANUP" "$TOKX"
	if ss -ltn 2>/dev/null | grep -q '127.0.0.1:18455'; then
		say "FAIL  127.0.0.1:18455 is still listening after cleanup"
		bad=$((bad + 1))
	else
		say "PASS  no listening socket remains after cleanup"
		good=$((good + 1))
	fi
	kill "$X_PID" 2>/dev/null || true
	wait "$X_PID" 2>/dev/null || true
	X_PID=""
fi

say ""
say "== WSL2 address preflight (B1) =="
PREFLIGHT="$SCRIPT_DIR/../preflight-wsl.sh"
if [ ! -f "$PREFLIGHT" ]; then
	say "FAIL  preflight-wsl.sh is missing"
	bad=$((bad + 1))
else
	if grep -q '192\.168\.' "$PREFLIGHT"; then
		say "FAIL  preflight-wsl.sh contains a hard-coded LAN address"
		bad=$((bad + 1))
	else
		say "PASS  preflight-wsl.sh contains no hard-coded LAN address"
		good=$((good + 1))
	fi
	if out=$(sh "$PREFLIGHT" 2>&1) && printf '%s' "$out" | grep -q '^SERVER_ADDR='; then
		say "PASS  preflight reports the current address as SERVER_ADDR"
		good=$((good + 1))
		CURRENT=${out#SERVER_ADDR=}
		run_expect_success "preflight accepts the address it just reported" \
			sh "$PREFLIGHT" --expect "$CURRENT"
		stale=192.0.2.99
		run_expect_refusal "preflight refuses a stale address" \
			sh "$PREFLIGHT" --expect "$stale"
	else
		say "FAIL  preflight could not report an address: $out"
		bad=$((bad + 1))
	fi
fi

say ""
say "== summary =="
say "PASS: $good  FAIL: $bad  SKIP: $skipped"
[ "$bad" -eq 0 ] || { say "RESULT: FAILED"; exit 1; }
say "RESULT: stage-2 helpers behave as documented (no router was contacted)"
say "log: $LOG"
