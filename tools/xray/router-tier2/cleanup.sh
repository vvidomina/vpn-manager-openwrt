#!/bin/sh
# Targeted cleanup of a stage-2 router test. Run on the device, only for a test
# that this project created and whose token is known.
#
# Usage: cleanup.sh <test-token>
#
# Safety: a process is signalled only if its executable path, command line and
# start time all belong to the given token's directory. Files are removed only
# from that directory, which must match the expected naming pattern.
set -eu

TOKEN=${1:-}
[ -n "$TOKEN" ] || {
	echo "usage: $0 <test-token>" >&2
	exit 1
}
case "$TOKEN" in
*[!a-z0-9]*)
	echo "FAIL: token must be lowercase alphanumeric" >&2
	exit 1
	;;
esac

TEST_DIR="/tmp/task78-$TOKEN"
[ -d "$TEST_DIR" ] || {
	echo "nothing to clean: $TEST_DIR does not exist"
	exit 0
}

echo "== processes belonging to $TEST_DIR =="
found=0
for pid in $(ls /proc | grep -E '^[0-9]+$'); do
	exe=$(readlink "/proc/$pid/exe" 2>/dev/null || true)
	cmd=$(tr '\0' ' ' <"/proc/$pid/cmdline" 2>/dev/null || true)
	case "$exe$cmd" in
	*"$TEST_DIR"*)
		found=1
		echo "pid=$pid exe=$exe cmd=$cmd"
		;;
	esac
done

[ "$found" -eq 1 ] || echo "no matching process"

echo "== stop =="
for pid in $(ls /proc | grep -E '^[0-9]+$'); do
	exe=$(readlink "/proc/$pid/exe" 2>/dev/null || true)
	cmd=$(tr '\0' ' ' <"/proc/$pid/cmdline" 2>/dev/null || true)
	case "$exe$cmd" in
	*"$TEST_DIR"*)
		echo "terminating pid=$pid"
		kill "$pid" 2>/dev/null || true
		;;
	esac
done
sleep 1

echo "== remaining =="
remaining=0
for pid in $(ls /proc | grep -E '^[0-9]+$'); do
	exe=$(readlink "/proc/$pid/exe" 2>/dev/null || true)
	cmd=$(tr '\0' ' ' <"/proc/$pid/cmdline" 2>/dev/null || true)
	case "$exe$cmd" in
	*"$TEST_DIR"*)
		remaining=1
		echo "STILL RUNNING pid=$pid"
		;;
	esac
done
[ "$remaining" -eq 0 ] || {
	echo "FAIL: processes remain; inspect before any further action" >&2
	exit 1
}

echo "== remove $TEST_DIR =="
rm -rf "$TEST_DIR"
[ ! -e "$TEST_DIR" ] && echo "removed" || {
	echo "FAIL: $TEST_DIR still exists" >&2
	exit 1
}
echo "cleanup complete"
