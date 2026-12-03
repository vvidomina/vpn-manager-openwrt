#!/bin/sh
# Stage-2 (router) test preparation. Run on the device ONLY after the owner has
# approved the concrete plan (IPs, ports, bind addresses, firewall rules,
# rollback). Without an approved plan this script must not be used.
#
# Usage: prepare.sh --token TOKEN --plan PLAN_FILE --config CONFIG --binary XRAY
#
# It never installs anything system-wide: everything goes to /tmp/task78-<token>.
set -eu

TOKEN=""
PLAN=""
CONFIG=""
BINARY=""

while [ $# -gt 0 ]; do
	case "$1" in
	--token) TOKEN=$2; shift 2 ;;
	--plan) PLAN=$2; shift 2 ;;
	--config) CONFIG=$2; shift 2 ;;
	--binary) BINARY=$2; shift 2 ;;
	*) echo "unknown argument: $1" >&2; exit 1 ;;
	esac
done

[ -n "$TOKEN" ] && [ -n "$PLAN" ] && [ -n "$CONFIG" ] && [ -n "$BINARY" ] || {
	echo "usage: prepare.sh --token TOKEN --plan PLAN_FILE --config CONFIG --binary XRAY" >&2
	exit 1
}
case "$TOKEN" in
*[!a-z0-9]*) echo "FAIL: token must be lowercase alphanumeric" >&2; exit 1 ;;
esac

[ -f "$PLAN" ] || { echo "FAIL: plan file $PLAN not found" >&2; exit 1; }
grep -q "^APPROVED-BY-OWNER:" "$PLAN" || {
	echo "FAIL: $PLAN has no 'APPROVED-BY-OWNER:' line; owner approval is required" >&2
	exit 1
}

TEST_DIR="/tmp/task78-$TOKEN"
if [ -e "$TEST_DIR" ]; then
	echo "ABORT: $TEST_DIR already exists; do not reuse or delete it automatically" >&2
	exit 1
fi

echo "== existing xray processes (must be none) =="
if ps w | grep -v grep | grep -q '[x]ray'; then
	echo "ABORT: an Xray process is already running; this test will not touch it" >&2
	ps w | grep '[x]ray' >&2
	exit 1
fi

echo "== resources =="
df -k /tmp | tail -1
awk '/MemAvailable/ {printf "MemAvailable: %d kB\n", $2}' /proc/meminfo

mkdir -p "$TEST_DIR"
cp "$BINARY" "$TEST_DIR/xray"
chmod 0755 "$TEST_DIR/xray"
cp "$CONFIG" "$TEST_DIR/client.json"
cp "$PLAN" "$TEST_DIR/plan.txt"
sha256sum "$TEST_DIR/xray"

echo "prepared $TEST_DIR (no process started)"
