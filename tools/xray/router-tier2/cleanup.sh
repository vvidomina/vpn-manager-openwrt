#!/bin/sh
# Targeted cleanup of a stage-2 router test. Run on the device, only for a test
# that this project created and whose token is known.
#
# Usage: cleanup.sh <test-token>
#
# The process that starts Xray records its PID in /tmp/task78dl-<token>.pid, one
# PID per line. Cleanup uses that record *and* its own scan of /proc, and stops a
# process only when its identity is confirmed:
#
#   * /proc/<pid>/exe, as resolved by the kernel, is exactly <dir>/xray, so the
#     process belongs to this token's directory. argv[0] is deliberately *not*
#     trusted: `./xray`, `xray` and the absolute path all resolve to the same
#     executable, and a relative launch must not be able to survive cleanup;
#   * the start time (from /proc/<pid>/stat plus /proc/stat btime) is not earlier
#     than the recorded creation time, so a reused PID is not signalled;
#   * a PID taken from the record that does not resolve this way is treated as a
#     reused or foreign PID: cleanup then stops, signals nothing and removes
#     nothing.
#
# The directory is removed only after every own process has been confirmed gone
# and no listening socket of those processes is left. If identity cannot be
# confirmed, nothing is changed.
#
# Safety rules actually enforced here:
#   * the token is not accepted as proof. The directory must carry this task's
#     ownership marker with the same token and a creation time;
#   * no killall, no pattern-wide termination, no removal outside the token
#     directory, no symlink following;
#   * an empty or corrupt PID file, a foreign or reused PID, and a process that
#     cannot be identified all stop the run instead of being handled blindly.
set -eu

OWNER_TAG="task78-owner-v1"
# The device's sleep accepts whole seconds only (`sleep 0.2` is rejected there),
# so the waits count seconds and use `sleep 1`.
TERM_WAIT=10   # seconds to wait after SIGTERM before escalating
KILL_WAIT=3    # seconds to wait after SIGKILL

fail() {
	echo "FAIL: $*" >&2
	exit 1
}
abort() {
	echo "ABORT: $*" >&2
	exit 1
}

TOKEN=${1:-}
[ -n "$TOKEN" ] || {
	echo "usage: $0 <test-token>" >&2
	exit 1
}
case "$TOKEN" in
*[!a-z0-9]*)
	fail "token must be lowercase alphanumeric"
	;;
esac

TEST_DIR="/tmp/task78-$TOKEN"
PID_FILE="/tmp/task78dl-$TOKEN.pid"

# A missing directory ends the run, but only when no PID record is left behind: a
# record without a directory means the identity cannot be confirmed any more.
if [ ! -e "$TEST_DIR" ]; then
	if [ -e "$PID_FILE" ] || [ -L "$PID_FILE" ]; then
		abort "$TEST_DIR is gone but $PID_FILE still exists; the recorded process cannot be identified from it, nothing was changed"
	fi
	echo "nothing to clean: $TEST_DIR does not exist"
	exit 0
fi
[ -d "$TEST_DIR" ] || abort "$TEST_DIR is not a directory; not touching it"
[ ! -L "$TEST_DIR" ] || abort "$TEST_DIR is a symbolic link; not touching it"
# `stat` is absent from the OpenWrt base image; test -O asks the shell directly.
[ -O "$TEST_DIR" ] || abort "$TEST_DIR is not owned by this user; not touching it"

MARKER="$TEST_DIR/.task78-owner"
[ -f "$MARKER" ] || abort \
	"$TEST_DIR has no task 78 ownership marker; it may belong to someone else. Nothing was changed."
grep -qx "$OWNER_TAG" "$MARKER" || abort "unexpected ownership marker; nothing was changed"
grep -qx "token=$TOKEN" "$MARKER" || abort "ownership marker belongs to a different token; nothing was changed"
created=$(sed -n 's/^created=//p' "$MARKER")
[ -n "$created" ] || abort "ownership marker has no creation time; nothing was changed"
case "$created" in
*[!0-9]*) abort "ownership marker has an invalid creation time; nothing was changed" ;;
esac

CLK=$(getconf CLK_TCK 2>/dev/null || echo 100)
BTIME=$(awk '/^btime / {print $2}' /proc/stat)
[ -n "$BTIME" ] || abort "cannot read btime from /proc/stat; nothing was changed"

# Identity check: the kernel's executable path plus the start-time guard. The
# command line is not consulted, because argv[0] may be a relative path.
is_our_process() {
	pid=$1
	case "$pid" in
	'' | *[!0-9]*) return 1 ;;
	esac
	exe=$(readlink "/proc/$pid/exe" 2>/dev/null) || return 1
	[ "$exe" = "$TEST_DIR/xray" ] || return 1
	tics=$(awk '{sub(/.*\) /, ""); print $20}' "/proc/$pid/stat" 2>/dev/null) || return 1
	[ -n "$tics" ] || return 1
	started=$((BTIME + tics / CLK))
	[ "$started" -ge $((created - 2)) ] || return 1
	return 0
}

scan() {
	for proc in /proc/[0-9]*; do
		pid=${proc#/proc/}
		[ "$pid" = "$$" ] && continue
		is_our_process "$pid" && echo "$pid"
	done
	return 0
}

# --- PID record -------------------------------------------------------------
# Read before anything is signalled: an unreadable record is a reason to stop,
# not something to work around.
RECORDED=""
if [ -e "$PID_FILE" ] || [ -L "$PID_FILE" ]; then
	[ ! -L "$PID_FILE" ] || abort "$PID_FILE is a symbolic link; nothing was changed"
	[ -f "$PID_FILE" ] || abort "$PID_FILE is not a regular file; nothing was changed"
	[ -O "$PID_FILE" ] || abort "$PID_FILE is not owned by this user; nothing was changed"
	while IFS= read -r line || [ -n "$line" ]; do
		line=$(printf '%s' "$line" | tr -d ' \r\t')
		[ -n "$line" ] || continue
		case "$line" in
		*[!0-9]*) abort "$PID_FILE contains '$line', which is not a PID; identity cannot be confirmed, nothing was changed" ;;
		esac
		RECORDED="$RECORDED $line"
	done <"$PID_FILE"
	[ -n "$RECORDED" ] || abort "$PID_FILE is empty; the process cannot be identified, nothing was changed"
fi

echo "== recorded PIDs =="
if [ -n "$RECORDED" ]; then
	for pid in $RECORDED; do
		if [ ! -d "/proc/$pid" ]; then
			echo "pid=$pid already exited (record is stale, nothing to stop)"
			continue
		fi
		is_our_process "$pid" || abort \
			"pid=$pid is running but is not this test's process (not $TEST_DIR/xray, or the PID was reused); nothing was signalled and nothing was removed"
		echo "pid=$pid exe=$TEST_DIR/xray"
	done
else
	echo "no PID record at $PID_FILE (scan only)"
fi

echo "== identity scan =="
ours=$(scan)
if [ -n "$ours" ]; then
	for pid in $ours; do
		echo "pid=$pid exe=$TEST_DIR/xray"
	done
else
	echo "no process with a verified identity in $TEST_DIR"
fi

# Listening sockets of our processes, captured before they are stopped.
listen_ports_of() {
	pid=$1
	for fd in "/proc/$pid"/fd/*; do
		link=$(readlink "$fd" 2>/dev/null) || continue
		case "$link" in
		socket:\[*) inode=${link#socket:[}; inode=${inode%]} ;;
		*) continue ;;
		esac
		awk -v ino="$inode" '$4 == "0A" && $10 == ino { print ino ":" $2 }' \
			/proc/net/tcp /proc/net/tcp6 2>/dev/null
	done
}

LISTENED=""
for pid in $ours; do
	for entry in $(listen_ports_of "$pid"); do
		LISTENED="$LISTENED $entry"
	done
done
if [ -n "$LISTENED" ]; then
	echo "listening sockets to close: $LISTENED"
fi

echo "== stop =="
if [ -n "$ours" ]; then
	for pid in $ours; do
		is_our_process "$pid" || continue
		echo "terminating pid=$pid"
		kill "$pid" 2>/dev/null || true
	done
	i=0
	while [ $i -lt "$TERM_WAIT" ]; do
		remaining=$(scan)
		[ -z "$remaining" ] && break
		i=$((i + 1))
		sleep 1
	done
	remaining=$(scan)
	if [ -n "$remaining" ]; then
		for pid in $remaining; do
			# Re-verify before escalating: the PID may have been reused.
			is_our_process "$pid" || continue
			echo "escalating to SIGKILL pid=$pid"
			kill -9 "$pid" 2>/dev/null || true
		done
		i=0
		while [ $i -lt "$KILL_WAIT" ]; do
			remaining=$(scan)
			[ -z "$remaining" ] && break
			i=$((i + 1))
			sleep 1
		done
	fi
fi

remaining=$(scan)
[ -z "$remaining" ] || {
	echo "FAIL: these processes still match $TEST_DIR/xray: $remaining" >&2
	echo "Nothing was removed; inspect them before any further action." >&2
	exit 1
}
echo "no matching process remains"

# A stopped process takes its listening sockets with it; a socket that is still
# listening was not ours to close, so the directory is kept for inspection.
if [ -n "$LISTENED" ]; then
	leaked=0
	for entry in $LISTENED; do
		inode=${entry%%:*}
		ep=${entry#*:}
		still=$(awk -v ino="$inode" '$4 == "0A" && $10 == ino { print $2 }' \
			/proc/net/tcp /proc/net/tcp6 2>/dev/null)
		[ -z "$still" ] || {
			echo "FAIL: listening socket $ep (inode $inode) is still open" >&2
			leaked=1
		}
	done
	[ "$leaked" -eq 0 ] || {
		echo "Nothing was removed; inspect the remaining socket." >&2
		exit 1
	}
	echo "no listening socket of the test remains"
fi

echo "== directory check =="
# Only the exact names prepare.sh creates are removable. There is no wildcard:
# a file is not accepted because of its extension, so a foreign file such as
# `important.log` stops the cleanup instead of being deleted.
#
# Enumeration is done with find, not with shell globs: `"$TEST_DIR"/*` plus
# `"$TEST_DIR"/.[!.]*` does not cover names that start with two dots (for
# example `..important`), which would then be removed together with the
# directory. -mindepth 1 -maxdepth 1 never lists the directory itself, never
# descends into a sub-directory and never follows a symbolic link, so the check
# cannot reach outside $TEST_DIR.
command -v find >/dev/null 2>&1 || abort \
	"find is not available, so the contents of $TEST_DIR cannot be inspected. Nothing was changed."

foreign=$(find "$TEST_DIR" -mindepth 1 -maxdepth 1 \
	! -name xray ! -name client.json ! -name plan.txt ! -name .task78-owner \
	-print)
if [ -n "$foreign" ]; then
	echo "unexpected entries in $TEST_DIR:" >&2
	printf '%s\n' "$foreign" | sed 's/^/  /' >&2
	abort "$TEST_DIR contains entries this test did not create; leaving everything in place"
fi

# An allowed name is only removable when the object carrying it is a regular
# file. Symbolic links are refused explicitly (-f follows them), and FIFOs,
# sockets, devices and directories are refused because they are not -f.
for name in xray client.json plan.txt .task78-owner; do
	entry="$TEST_DIR/$name"
	[ -e "$entry" ] || [ -L "$entry" ] || continue
	[ ! -L "$entry" ] || abort \
		"$TEST_DIR contains the symbolic link $name; leaving everything in place"
	[ -f "$entry" ] || abort \
		"$TEST_DIR contains $name, which is not a regular file; leaving everything in place"
done

echo "== remove $TEST_DIR =="
# Remove the exact names that were just verified, then the directory itself with
# rmdir: if anything appeared in the meantime, rmdir refuses instead of deleting
# it recursively.
for name in xray client.json plan.txt .task78-owner; do
	entry="$TEST_DIR/$name"
	[ -e "$entry" ] || [ -L "$entry" ] || continue
	rm -f -- "$entry" || fail "could not remove $TEST_DIR/$name"
done
rmdir -- "$TEST_DIR" 2>/dev/null || fail "could not remove $TEST_DIR (it is not empty)"
[ ! -e "$TEST_DIR" ] || fail "$TEST_DIR still exists"

# The record is only useful while the directory exists; both go together.
if [ -e "$PID_FILE" ] || [ -L "$PID_FILE" ]; then
	rm -f -- "$PID_FILE" || fail "could not remove $PID_FILE"
fi
[ ! -e "$PID_FILE" ] || fail "$PID_FILE still exists"
echo "cleanup complete"
