#!/bin/sh
# Verify ObservatoryService on the real built binary, loopback only:
#   1. build the small gRPC client against the pinned source tree (replace directive);
#   2. start Xray with the api inbound and the observatory app on 127.0.0.1;
#   3. call GetOutboundStatus and record the response.
#
# All probing traffic stays on 127.0.0.1: the probe URL points at the local test
# HTTP server, so no external observatory probe is performed.
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
WORK_DIR=${WORK_DIR:-$HOME/work/task78-work}
XRAY=${XRAY:-$WORK_DIR/build/wsl2-amd64/xray}
SOURCE_DIR="$WORK_DIR/source/Xray-core"
API_PORT=${API_PORT:-18085}
LOG_DIR="$WORK_DIR/logs"
BIN_DIR="$WORK_DIR/tests"

mkdir -p "$LOG_DIR" "$BIN_DIR"
OWNER_TAG="task78-owner-v1"
CLIENT_DIR="$BIN_DIR/observatory-client"
# Only a directory that this task created is rebuilt; unknown data is preserved.
if [ -e "$CLIENT_DIR" ]; then
	if [ -L "$CLIENT_DIR" ] || [ ! -d "$CLIENT_DIR" ] \
		|| [ ! -f "$CLIENT_DIR/.task78-owner" ] \
		|| [ "$(cat "$CLIENT_DIR/.task78-owner")" != "$OWNER_TAG" ]; then
		echo "ABORT: $CLIENT_DIR exists and is not marked as task 78 data; move it aside" >&2
		exit 1
	fi
	rm -rf -- "$CLIENT_DIR"
fi
mkdir -p "$CLIENT_DIR"
printf '%s\n' "$OWNER_TAG" >"$CLIENT_DIR/.task78-owner"
cp "$SCRIPT_DIR/testdata/observatory-client/main.go" "$CLIENT_DIR/main.go"

cat >"$CLIENT_DIR/go.mod" <<EOF
module task78/observatory-client

go 1.27.4

// The upstream module path carries no major-version suffix, so the pinned tag is
// not a valid module version; the local replace makes the version irrelevant and
// pins the client to exactly the verified source tree.
require github.com/xtls/xray-core v0.0.0

replace github.com/xtls/xray-core => $SOURCE_DIR
EOF

( cd "$CLIENT_DIR" && GOTOOLCHAIN=local go mod tidy >"$LOG_DIR/observatory-client-build.log" 2>&1 ) || {
	echo "FAIL: building the observatory client failed; see $LOG_DIR/observatory-client-build.log" >&2
	exit 1
}
( cd "$CLIENT_DIR" && GOTOOLCHAIN=local go build -o "$BIN_DIR/observatory-client-bin" . ) >>"$LOG_DIR/observatory-client-build.log" 2>&1

CFG="$WORK_DIR/configs/server/observatory.json"
[ -f "$CFG" ] || {
	echo "FAIL: missing $CFG (run render-configs.py)" >&2
	exit 1
}

# Local probe target: the observatory probe URL points here, so no external
# network is touched.
PROBE_PORT=$(python3 -c 'import json,sys;d=json.load(open(sys.argv[1]));print(d["observatory"]["probeUrl"].rsplit(":",1)[1].split("/")[0])' "$CFG")
mkdir -p "$BIN_DIR/serve"
: >"$BIN_DIR/serve/health"
( cd "$BIN_DIR/serve" && python3 -m http.server "$PROBE_PORT" --bind 127.0.0.1 >"$LOG_DIR/observatory-probe.log" 2>&1 ) &
PROBE_PID=$!

"$XRAY" run -c "$CFG" >"$LOG_DIR/observatory-xray.log" 2>&1 &
XRAY_PID=$!
cleanup() {
	kill "$XRAY_PID" 2>/dev/null || true
	wait "$XRAY_PID" 2>/dev/null || true
	kill "$PROBE_PID" 2>/dev/null || true
	wait "$PROBE_PID" 2>/dev/null || true
}
trap cleanup EXIT INT TERM

ready=0
i=0
while [ $i -lt 50 ]; do
	if nc -z 127.0.0.1 "$API_PORT" 2>/dev/null; then ready=1; break; fi
	i=$((i + 1))
	sleep 0.2
done
[ "$ready" -eq 1 ] || {
	echo "FAIL: the api listener did not open on 127.0.0.1:$API_PORT" >&2
	tail -20 "$LOG_DIR/observatory-xray.log" >&2 || true
	exit 1
}

echo "== GetOutboundStatus on 127.0.0.1:$API_PORT =="
# The client's exit status is captured explicitly: piping into `tee` would report
# tee's success and turn a failed gRPC call into an apparent PASS.
client_rc=0
"$BIN_DIR/observatory-client-bin" -addr "127.0.0.1:$API_PORT" \
	>"$LOG_DIR/observatory-result.json" 2>"$LOG_DIR/observatory-result.err" || client_rc=$?
cat "$LOG_DIR/observatory-result.json"
if [ "$client_rc" -ne 0 ] || [ ! -s "$LOG_DIR/observatory-result.json" ]; then
	echo "FAIL: GetOutboundStatus exited $client_rc or returned no data" >&2
	cat "$LOG_DIR/observatory-result.err" >&2 || true
	exit 1
fi
echo "RESULT: ObservatoryService answered"
