#!/bin/sh
# Targeted cleanup of a stage-2 router test. Run on the device, only for a test
# that this project created and whose token is known.
#
# Usage: cleanup.sh <test-token>
#
# Safety rules actually enforced here:
#   * the token is not accepted as proof. The directory must carry this task's
#     ownership marker with the same token and a creation time;
#   * a process is signalled only when its PID resolves to an executable that is
#     exactly <dir>/xray, its command line starts with that path, and its start
#     time is not earlier than the recorded creation time. A PID alone, a token
#     string inside a command line, or a path substring is never enough;
#   * if anything is ambiguous the script stops and leaves every file in place;
#   * no killall, no pattern-wide termination, no removal outside the token
#     directory, no symlink following.
set -eu

OWNER_TAG="task78-owner-v1"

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
[ -e "$TEST_DIR" ] || {
	echo "nothing to clean: $TEST_DIR does not exist"
	exit 0
}
[ -d "$TEST_DIR" ] || abort "$TEST_DIR is not a directory; not touching it"
[ ! -L "$TEST_DIR" ] || abort "$TEST_DIR is a symbolic link; not touching it"
[ "$(stat -c '%u' "$TEST_DIR")" = "$(id -u)" ] || abort "$TEST_DIR is not owned by this user; not touching it"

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

# Identity check: PID -> executable path, command line and start time.
is_our_process() {
	pid=$1
	exe=$(readlink "/proc/$pid/exe" 2>/dev/null) || return 1
	[ "$exe" = "$TEST_DIR/xray" ] || return 1
	cmd=$(tr '\0' '\n' <"/proc/$pid/cmdline" 2>/dev/null | head -1) || return 1
	[ "$cmd" = "$TEST_DIR/xray" ] || return 1
	tics=$(awk '{sub(/.*\) /, ""); print $20}' "/proc/$pid/stat" 2>/dev/null) || return 1
	[ -n "$tics" ] || return 1
	started=$((BTIME + tics / CLK))
	[ "$started" -ge $((created - 2)) ] || return 1
	echo "$pid"
	return 0
}

scan() {
	for proc in /proc/[0-9]*; do
		pid=${proc#/proc/}
		[ "$pid" = "$$" ] && continue
		is_our_process "$pid" || continue
	done
}

echo "== identity check =="
ours=$(scan)
if [ -n "$ours" ]; then
	for pid in $ours; do
		echo "pid=$pid exe=$TEST_DIR/xray"
	done
else
	echo "no process with a verified identity in $TEST_DIR"
fi

echo "== stop =="
if [ -n "$ours" ]; then
	for pid in $ours; do
		is_our_process "$pid" >/dev/null 2>&1 || continue
		echo "terminating pid=$pid"
		kill "$pid" 2>/dev/null || true
	done
	i=0
	while [ $i -lt 25 ]; do
		remaining=$(scan)
		[ -z "$remaining" ] && break
		i=$((i + 1))
		sleep 0.2
	done
	remaining=$(scan)
	if [ -n "$remaining" ]; then
		for pid in $remaining; do
			# Re-verify before escalating: the PID may have been reused.
			is_our_process "$pid" >/dev/null 2>&1 || continue
			echo "escalating to SIGKILL pid=$pid"
			kill -9 "$pid" 2>/dev/null || true
		done
		sleep 0.5
	fi
fi

remaining=$(scan)
[ -z "$remaining" ] || {
	echo "FAIL: these processes still match $TEST_DIR/xray: $remaining" >&2
	echo "Nothing was removed; inspect them before any further action." >&2
	exit 1
}
echo "no matching process remains"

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
echo "cleanup complete"
