#!/bin/sh
# Resolve and re-check the WSL2 LAN address used by the Stage-2 server.
#
# This runs in WSL2 (the build host), never on the OpenWrt device: `wsl.exe` and
# the WSL interfaces do not exist there. The address is read from the live
# interface every time, because it is assigned by DHCP on the Windows side and
# can change between a preflight and a scenario.
#
# Usage:
#   preflight-wsl.sh                    print SERVER_ADDR=<addr>
#   preflight-wsl.sh --expect ADDR      fail unless ADDR is still assigned
#   preflight-wsl.sh --iface IFACE      interface to read (default eth2)
#
# Exit codes: 0 ok, 1 the expected address is not assigned any more (stale
# value: re-run the preflight and re-render the configs), 2 no usable address.
set -eu

IFACE=eth2
EXPECT=""

usage() {
	echo "usage: $0 [--iface IFACE] [--expect ADDR]" >&2
	exit 2
}

while [ $# -gt 0 ]; do
	case "$1" in
	--iface) IFACE=${2:-}; shift 2 ;;
	--expect) EXPECT=${2:-}; shift 2 ;;
	-h | --help) usage ;;
	*)
		echo "unknown argument: $1" >&2
		usage
		;;
	esac
done

[ -n "$IFACE" ] || usage
command -v ip >/dev/null 2>&1 || {
	echo "FAIL: ip is not available; this preflight runs in WSL2, not on the device" >&2
	exit 2
}

current=$(
	ip -4 -o addr show dev "$IFACE" scope global 2>/dev/null |
		awk 'NR == 1 { split($4, a, "/"); print a[1] }'
)
[ -n "$current" ] || {
	echo "FAIL: $IFACE has no global IPv4 address; is Mirrored Networking still enabled?" >&2
	exit 2
}
case "$current" in
127.* | 0.* | 169.254.*)
	echo "FAIL: $IFACE address $current is not a usable LAN address" >&2
	exit 2
	;;
esac

# The value captured earlier is reused only after it has been confirmed against
# the live interface. A stale address is never passed to the device.
if [ -n "$EXPECT" ]; then
	if [ "$EXPECT" != "$current" ]; then
		echo "FAIL: expected address $EXPECT is not assigned to $IFACE (current: $current)" >&2
		echo "      Re-run the preflight, re-render the configs and update the plan." >&2
		exit 1
	fi
	echo "address $current is still assigned to $IFACE"
	exit 0
fi

echo "SERVER_ADDR=$current"
