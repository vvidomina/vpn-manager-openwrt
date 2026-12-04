#!/bin/sh
# Stage-2 (router) test preparation. Run on the device ONLY after the owner has
# approved the concrete plan (IPs, ports, bind addresses, firewall rules,
# rollback). Without an approved plan this script must not be used.
#
# Usage: prepare.sh --token TOKEN --plan PLAN_FILE --config CONFIG --binary XRAY
#
# What this script verifies before it writes anything:
#   1. the plan file declares owner approval, this exact token, a 127.0.0.1-only
#      bind and a rollback step. An "APPROVED-BY-OWNER:" line is a record of the
#      owner's decision, not proof of correctness: the checks below are what the
#      script enforces. The value must reference that decision as
#      `commit <7-40 lowercase hex>` or `message "<owner text>"`; an empty value,
#      PENDING, a template placeholder or free prose that names no decision is
#      refused. A passing check means "a decision reference is present in the
#      expected form", never "the owner's consent is cryptographically proven";
#   2. the binary is a 64-bit little-endian AArch64 ELF (read from the ELF header
#      with hexdump or od, so no `file`/`readelf` is needed on the device);
#   3. every inbound listener in the client config is 127.0.0.1 and a SOCKS
#      inbound exists; a config that cannot be inspected is rejected;
#   4. /tmp has at least MIN_FREE_KB free and MemAvailable is at least MIN_MEM_KB;
#   5. no process named `xray` is running (the test never touches one);
#   6. the target directory does not exist yet.
#
# It never installs anything system-wide: everything goes to /tmp/task78-<token>.
# It starts no process and changes no system setting.
set -eu

OWNER_TAG="task78-owner-v1"
MIN_FREE_KB=${MIN_FREE_KB:-32768}
MIN_MEM_KB=${MIN_MEM_KB:-65536}
MAX_BINARY_BYTES=${MAX_BINARY_BYTES:-67108864}

fail() {
	echo "FAIL: $*" >&2
	exit 1
}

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
*[!a-z0-9]*) fail "token must be lowercase alphanumeric" ;;
esac

# --- plan ------------------------------------------------------------------
[ -f "$PLAN" ] || fail "plan file $PLAN not found"
[ -s "$PLAN" ] || fail "plan file $PLAN is empty"

# The approval line must reference the owner's decision. This is a format gate on
# a record, not proof: nothing here can verify a signature, a commit's content or
# who wrote the file. What it does refuse is every state that would otherwise look
# filled in while carrying no decision - an empty value, PENDING, a template
# placeholder, and prose that names nothing.
check_approval() {
	value=$1
	[ -n "$value" ] || fail \
		"$PLAN has an empty 'APPROVED-BY-OWNER:' value; a reference to the owner's decision is required"
	lower=$(printf '%s' "$value" | tr 'A-Z' 'a-z')
	case "$lower" in
	pending* | tbd* | todo* | unset* | n/a* | *'<'*'>'*)
		fail "$PLAN still contains a placeholder approval ('$value'); a reference to the owner's decision is required"
		;;
	esac
	kind=${value%% *}
	rest=${value#* }
	[ "$kind" != "$value" ] || fail \
		"$PLAN must reference the decision as 'commit <sha>' or 'message \"<owner text>\"'; got '$value'"
	case "$kind" in
	commit)
		case "$rest" in
		*[!0-9a-f]*) fail "approval commit '$rest' must be lowercase hexadecimal" ;;
		esac
		[ "${#rest}" -ge 7 ] && [ "${#rest}" -le 40 ] || fail \
			"approval commit '$rest' must be 7 to 40 hexadecimal characters"
		;;
	message)
		case "$rest" in
		\"*\")
			text=${rest#\"}
			text=${text%\"}
			[ "${#text}" -ge 8 ] || fail \
				"approval message is too short to identify a decision"
			;;
		*) fail "approval message must be quoted: message \"<owner text>\"" ;;
		esac
		;;
	*) fail "approval must be 'commit <sha>' or 'message \"<owner text>\"'; got '$kind'" ;;
	esac
}

grep -q '^APPROVED-BY-OWNER:' "$PLAN" || fail \
	"$PLAN has no 'APPROVED-BY-OWNER:' line; owner approval is required"
approval=$(sed -n 's/^APPROVED-BY-OWNER:[[:space:]]*//p' "$PLAN" | head -1)
check_approval "$approval"
grep -q "^TOKEN:[[:space:]]*$TOKEN\$" "$PLAN" || fail \
	"$PLAN does not describe this token ($TOKEN); refusing to prepare a different test"
grep -q '^BIND:[[:space:]]*127\.0\.0\.1$' "$PLAN" || fail \
	"$PLAN must declare 'BIND: 127.0.0.1'; non-loopback binds are not supported"
grep -qi '^ROLLBACK:[[:space:]]*[^[:space:]]' "$PLAN" || fail \
	"$PLAN has no 'ROLLBACK:' step"

# --- binary ----------------------------------------------------------------
[ -f "$BINARY" ] || fail "binary $BINARY not found"
size=$(wc -c <"$BINARY" | tr -d ' ')
[ "$size" -gt 0 ] || fail "binary $BINARY is empty"
[ "$size" -le "$MAX_BINARY_BYTES" ] || fail \
	"binary $BINARY is $size bytes, larger than the $MAX_BINARY_BYTES byte limit for a router test"

# The bytes are read from the file itself, so neither `file` nor `readelf` is
# needed on the device. `hexdump` is part of the OpenWrt base image while `od` is
# not (verified on the AX3000T: `od` is missing and busybox `hexdump -s 0 -n 4
# -e '1/1 "%02x"'` returns 7f454c46), so hexdump is used first and od is kept as
# the fallback for hosts that only have coreutils.
if command -v hexdump >/dev/null 2>&1; then
	read_byte() { hexdump -s "$2" -n "${3:-1}" -e '1/1 "%02x"' "$1" | tr -d ' \n'; }
elif command -v od >/dev/null 2>&1; then
	read_byte() { od -An -tx1 -j"$2" -N"${3:-1}" "$1" | tr -d ' \n'; }
else
	fail "cannot inspect $BINARY: neither hexdump nor od is available"
fi
[ "$(read_byte "$BINARY" 0 4)" = "7f454c46" ] || fail "$BINARY is not an ELF file"
[ "$(read_byte "$BINARY" 4)" = "02" ] || fail "$BINARY is not a 64-bit ELF (EI_CLASS != 2)"
[ "$(read_byte "$BINARY" 5)" = "01" ] || fail "$BINARY is not little-endian (EI_DATA != 1)"
[ "$(read_byte "$BINARY" 18 2)" = "b700" ] || fail \
	"$BINARY is not AArch64 (e_machine != 0xb7); the router test requires the openwrt-arm64 build"

# --- config ----------------------------------------------------------------
[ -f "$CONFIG" ] || fail "config $CONFIG not found"

check_config_listeners() {
	if command -v python3 >/dev/null 2>&1; then
		python3 - "$1" <<'PY'
import json, sys

path = sys.argv[1]
try:
    doc = json.load(open(path))
except Exception as exc:  # noqa: BLE001 - any parse failure must stop the run
    print("FAIL: cannot parse %s: %s" % (path, exc))
    sys.exit(1)

inbounds = doc.get("inbounds") or []
if not inbounds:
    print("FAIL: %s has no inbounds" % path)
    sys.exit(1)
bad = [(i.get("protocol"), i.get("listen")) for i in inbounds if i.get("listen") != "127.0.0.1"]
if bad:
    print("FAIL: every inbound must listen on 127.0.0.1; found %r" % (bad,))
    sys.exit(1)
if "socks" not in [i.get("protocol") for i in inbounds]:
    print("FAIL: %s has no socks inbound" % path)
    sys.exit(1)
print("config listeners: %d inbound(s), all 127.0.0.1, socks present" % len(inbounds))
PY
	elif command -v jsonfilter >/dev/null 2>&1; then
		listens=$(jsonfilter -i "$1" -e '@.inbounds[*].listen' 2>/dev/null) || {
			fail "jsonfilter could not read the inbounds of $1"
		}
		[ -n "$listens" ] || fail "$1 has no inbound listen address"
		if printf '%s\n' "$listens" | grep -vqx '127\.0\.0\.1'; then
			fail "every inbound in $1 must listen on 127.0.0.1; found: $(printf '%s' "$listens" | tr '\n' ' ')"
		fi
		protos=$(jsonfilter -i "$1" -e '@.inbounds[*].protocol' 2>/dev/null) || {
			fail "jsonfilter could not read the inbound protocols of $1"
		}
		printf '%s\n' "$protos" | grep -qx 'socks' || fail "$1 has no socks inbound"
		echo "config listeners: verified with jsonfilter, all 127.0.0.1, socks present"
	else
		fail "cannot verify listeners in $1: neither python3 nor jsonfilter is available"
	fi
}

check_config_listeners "$CONFIG"

# --- preconditions ---------------------------------------------------------
TEST_DIR="/tmp/task78-$TOKEN"
[ ! -e "$TEST_DIR" ] || fail \
	"$TEST_DIR already exists; do not reuse or delete it automatically, choose another token"

# The run records the PID of the process it starts here; cleanup.sh reads the same
# path. A leftover record means a previous run was not cleaned up, so the PID it
# names may belong to a live process: refuse instead of overwriting it.
PID_FILE="/tmp/task78dl-$TOKEN.pid"
if [ -e "$PID_FILE" ] || [ -L "$PID_FILE" ]; then
	fail "$PID_FILE already exists (an earlier run or an unfinished cleanup); run 'sh cleanup.sh $TOKEN' first"
fi

existing_xray_pids() {
	for proc in /proc/[0-9]*; do
		[ -r "$proc/comm" ] || continue
		if [ "$(cat "$proc/comm" 2>/dev/null)" = "xray" ]; then
			echo "${proc#/proc/}"
		fi
	done
}
running=$(existing_xray_pids)
if [ -n "$running" ]; then
	echo "ABORT: an Xray process is already running (pids: $(echo "$running" | tr '\n' ' ')); this test will not touch it" >&2
	exit 1
fi
echo "existing xray processes: none"

free_kb=$(df -Pk /tmp | awk 'NR==2 {print $4}')
[ -n "$free_kb" ] || fail "could not read free space for /tmp"
[ "$free_kb" -ge "$MIN_FREE_KB" ] || fail \
	"not enough free space in /tmp: ${free_kb} kB available, ${MIN_FREE_KB} kB required"

mem_kb=$(awk '/^MemAvailable:/ {print $2}' /proc/meminfo)
[ -n "$mem_kb" ] || fail "could not read MemAvailable from /proc/meminfo"
[ "$mem_kb" -ge "$MIN_MEM_KB" ] || fail \
	"not enough available memory: ${mem_kb} kB, ${MIN_MEM_KB} kB required"

echo "resources: ${free_kb} kB free in /tmp, ${mem_kb} kB MemAvailable"

# --- writing ---------------------------------------------------------------
# Permissions are set explicitly and then verified: the result must not depend on
# the caller's umask. A failure removes only the directory this run just created.
rollback_dir() {
	rm -rf -- "$TEST_DIR"
}
# `stat` is not part of the OpenWrt base image (the busybox there is built without
# that applet; verified on the device), so a mode is read back with `ls`, which is
# always present, and compared as the symbolic form.
file_mode() {
	ls -ld "$1" 2>/dev/null | awk '{print $1}'
}
set_mode() {
	chmod "$2" "$1" || {
		rollback_dir
		fail "could not set mode $2 on $1"
	}
	actual=$(file_mode "$1")
	[ -n "$actual" ] || {
		rollback_dir
		fail "could not read the mode of $1"
	}
	[ "$actual" = "$3" ] || {
		rollback_dir
		fail "$1 has mode $actual, expected $3"
	}
}

mkdir -p "$TEST_DIR" || fail "could not create $TEST_DIR"
set_mode "$TEST_DIR" 0700 drwx------
cp "$BINARY" "$TEST_DIR/xray" || {
	rollback_dir
	fail "could not copy $BINARY to $TEST_DIR/xray"
}
set_mode "$TEST_DIR/xray" 0700 -rwx------
cp "$CONFIG" "$TEST_DIR/client.json" || {
	rollback_dir
	fail "could not copy $CONFIG to $TEST_DIR/client.json"
}
set_mode "$TEST_DIR/client.json" 0600 -rw-------
cp "$PLAN" "$TEST_DIR/plan.txt" || {
	rollback_dir
	fail "could not copy $PLAN to $TEST_DIR/plan.txt"
}
set_mode "$TEST_DIR/plan.txt" 0600 -rw-------

bin_sha=$(sha256sum "$TEST_DIR/xray" | awk '{print $1}')
[ -n "$bin_sha" ] || {
	rollback_dir
	fail "could not compute the sha256 of the copied binary"
}
printf '%s\ntoken=%s\nbinary_sha256=%s\ncreated=%s\n' \
	"$OWNER_TAG" "$TOKEN" "$bin_sha" "$(date +%s)" >"$TEST_DIR/.task78-owner" || {
	rollback_dir
	fail "could not write the ownership marker"
}
set_mode "$TEST_DIR/.task78-owner" 0600 -rw-------

echo "== prepared =="
echo "dir: $TEST_DIR"
echo "binary sha256: $bin_sha ($size bytes, AArch64)"
echo "modes: dir $(file_mode "$TEST_DIR") xray $(file_mode "$TEST_DIR/xray")"
echo "modes: client.json $(file_mode "$TEST_DIR/client.json") plan.txt $(file_mode "$TEST_DIR/plan.txt") marker $(file_mode "$TEST_DIR/.task78-owner")"
echo "pid file to write when the client starts: $PID_FILE (one PID per line; removed by cleanup.sh)"
echo "no process was started and no system setting was changed"
