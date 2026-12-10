#!/bin/sh
# Phase 4 host verification: compiler-generated configurations go through the
# exact pinned Xray binary and through real loopback data transfer.
#
# This extends the Task 78 host harness and reuses its TLS fixtures, the TLS
# masquerade destination and the Task 78 server configurations. It is host-only:
# no router, no provider server and no interception are involved.
#
# Requirements:
#   XRAY         exact pinned Xray binary (v26.11.9)
#   TASK78_DIR   Task 78 work tree with secrets/ and configs/server/
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
REPO_DIR=$(CDPATH= cd -- "$SCRIPT_DIR/../.." && pwd)
WORK_DIR=${WORK_DIR:-$HOME/work/phase4-work}
XRAY=${XRAY:-$HOME/work/task78-work/build/wsl2-amd64/xray}
TASK78_DIR=${TASK78_DIR:-$HOME/work/task78-work}
SECRETS="$TASK78_DIR/secrets"
SERVER_DIR="$TASK78_DIR/configs/server"
CONFIG_DIR="$WORK_DIR/configs"
LOG_DIR="$WORK_DIR/logs"
PAYLOAD_DIR="$WORK_DIR/serve"
OUT="$WORK_DIR/results.log"
PAYLOAD_PORT=19100
MASQ_TLS_PORT=19091

SCENARIOS="vless-reality-tcp-vision vmess-ws-tls trojan-tls"

say() { printf '%s\n' "$*" | tee -a "$OUT"; }
fail() { say "FAIL: $*"; exit 1; }

wait_port() {
	host=$1
	port=$2
	i=0
	while [ $i -lt 100 ]; do
		if nc -z "$host" "$port" 2>/dev/null; then return 0; fi
		i=$((i + 1))
		sleep 0.1
	done
	return 1
}

[ -x "$XRAY" ] || fail "pinned Xray binary not found at $XRAY"
[ -f "$SECRETS/tls-cert.pem" ] || fail "Task 78 TLS certificate is missing"
[ -f "$SECRETS/tls-key.pem" ] || fail "Task 78 TLS key is missing"
for scenario in $SCENARIOS; do
	[ -f "$SERVER_DIR/$scenario.json" ] || fail "server configuration missing: $scenario"
done

mkdir -p "$CONFIG_DIR" "$LOG_DIR" "$PAYLOAD_DIR"
: >"$OUT"

# The Task 78 fixture certificate has expired. The harness creates a fresh
# short-lived local certificate and uses it on both sides; nothing leaves
# 127.0.0.1.
openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj "/CN=localhost" \
	-addext "subjectAltName=DNS:localhost" \
	-keyout "$WORK_DIR/tls-key.pem" -out "$WORK_DIR/tls-cert.pem" \
	>"$LOG_DIR/openssl.log" 2>&1 || fail "cannot create the local test certificate"
SECRETS="$WORK_DIR"

say "== build compiler-generated configurations =="
( cd "$REPO_DIR" && go run ./tools/xray/testdata/compiler-gen "$CONFIG_DIR" ) | tee -a "$OUT" || fail "compiler generator failed"

say ""
say "== xray run -test for every generated configuration =="
for scenario in $SCENARIOS; do
	cfg="$CONFIG_DIR/$scenario.json"
	[ -s "$cfg" ] || fail "generated configuration missing: $scenario"
	if "$XRAY" run -test -config "$cfg" >"$LOG_DIR/$scenario-test.log" 2>&1; then
		say "PASS  run -test  $scenario"
	else
		say "FAIL  run -test  $scenario"
		cat "$LOG_DIR/$scenario-test.log" | tee -a "$OUT"
		exit 1
	fi
done

# Native Observatory readout from a real running Xray process. The Task 78
# standalone observatory configuration and its local probe target are reused.
say ""
say "== native Observatory readout from a running Xray process =="
OBS_CFG="$TASK78_DIR/configs/server/observatory.json"
if [ -f "$OBS_CFG" ]; then
	PROBE_PORT=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["observatory"]["probeUrl"].rsplit(":",1)[1].split("/")[0])' "$OBS_CFG")
	mkdir -p "$WORK_DIR/serve"
	: >"$WORK_DIR/serve/health"
	( cd "$WORK_DIR/serve" && python3 -m http.server "$PROBE_PORT" --bind 127.0.0.1 >"$LOG_DIR/obs-probe.log" 2>&1 ) &
	OBS_PROBE_PID=$!
	"$XRAY" run -c "$OBS_CFG" >"$LOG_DIR/obs-xray.log" 2>&1 &
	OBS_XRAY_PID=$!
	wait_port 127.0.0.1 18085 || { say "FAIL  observatory listener did not open"; kill "$OBS_XRAY_PID" "$OBS_PROBE_PID" 2>/dev/null || true; exit 1; }
	if ( cd "$REPO_DIR" && go run ./tools/xray/testdata/obs-client -addr 127.0.0.1:18085 ) >"$LOG_DIR/obs-client.json" 2>"$LOG_DIR/obs-client.err"; then
		say "PASS  Observatory GetOutboundStatus ($(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["count"])' "$LOG_DIR/obs-client.json") outbound records)"
	else
		say "FAIL  Observatory GetOutboundStatus"
		cat "$LOG_DIR/obs-client.err" | tee -a "$OUT"
	fi
	kill "$OBS_XRAY_PID" "$OBS_PROBE_PID" 2>/dev/null || true
	wait "$OBS_XRAY_PID" "$OBS_PROBE_PID" 2>/dev/null || true
else
	say "FAIL  Task 78 observatory configuration is missing"
fi

# Local payload and the REALITY masquerade destination.
dd if=/dev/urandom of="$PAYLOAD_DIR/payload.bin" bs=1M count=1 status=none
PAYLOAD_SHA=$(sha256sum "$PAYLOAD_DIR/payload.bin" | awk '{print $1}')
: >"$PAYLOAD_DIR/health"
( cd "$PAYLOAD_DIR" && python3 -m http.server "$PAYLOAD_PORT" --bind 127.0.0.1 \
	>"$LOG_DIR/payload-http.log" 2>&1 ) &
HTTP_PID=$!
python3 "$SCRIPT_DIR/testdata/tls-masquerade.py" "$MASQ_TLS_PORT" \
	"$SECRETS/tls-cert.pem" "$SECRETS/tls-key.pem" \
	>"$LOG_DIR/tls-masquerade.log" 2>&1 &
MASQ_PID=$!

SERVER_PID=""
CLIENT_PID=""
cleanup() {
	[ -n "$CLIENT_PID" ] && kill "$CLIENT_PID" 2>/dev/null || true
	[ -n "$SERVER_PID" ] && kill "$SERVER_PID" 2>/dev/null || true
	kill "$MASQ_PID" 2>/dev/null || true
	kill "$HTTP_PID" 2>/dev/null || true
	wait 2>/dev/null || true
}
trap cleanup EXIT INT TERM

sleep 1
socks_port=10901
nfail=0
say ""
say "== real loopback data transfer (1 MiB, SHA-256 compared) =="
for scenario in $SCENARIOS; do
	client_cfg="$WORK_DIR/$scenario-client.json"
	python3 "$SCRIPT_DIR/testdata/phase4-client.py" "$CONFIG_DIR/$scenario.json" \
		"$client_cfg" "$socks_port" "$SECRETS/tls-cert.pem"

	server_cfg="$WORK_DIR/$scenario-server.json"
	python3 "$SCRIPT_DIR/testdata/phase4-server.py" "$SERVER_DIR/$scenario.json" \
		"$server_cfg" "$WORK_DIR/tls-cert.pem" "$WORK_DIR/tls-key.pem"
	"$XRAY" run -c "$server_cfg" >"$LOG_DIR/$scenario-server.log" 2>&1 &
	SERVER_PID=$!
	wait_port 127.0.0.1 "$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["inbounds"][0]["port"])' "$server_cfg")" \
		|| { say "FAIL  $scenario: server did not listen"; nfail=$((nfail+1)); SERVER_PID=""; continue; }

	"$XRAY" run -c "$client_cfg" >"$LOG_DIR/$scenario-client.log" 2>&1 &
	CLIENT_PID=$!
	wait_port 127.0.0.1 "$socks_port" \
		|| { say "FAIL  $scenario: client did not listen"; nfail=$((nfail+1)); kill "$CLIENT_PID" 2>/dev/null || true; CLIENT_PID=""; kill "$SERVER_PID" 2>/dev/null || true; SERVER_PID=""; socks_port=$((socks_port+1)); continue; }

	got_file="$WORK_DIR/$scenario-payload.bin"
	if curl -fsS --max-time 20 --socks5-hostname 127.0.0.1:"$socks_port" \
		"http://127.0.0.1:$PAYLOAD_PORT/payload.bin" -o "$got_file" 2>"$LOG_DIR/$scenario-curl.log"; then
		got_sha=$(sha256sum "$got_file" | awk '{print $1}')
		if [ "$got_sha" = "$PAYLOAD_SHA" ]; then
			say "PASS  transfer  $scenario (sha256 match)"
		else
			say "FAIL  transfer  $scenario (sha256 mismatch)"
			nfail=$((nfail+1))
		fi
	else
		say "FAIL  transfer  $scenario (curl failed; see $LOG_DIR/$scenario-curl.log)"
		nfail=$((nfail+1))
	fi
	kill "$CLIENT_PID" 2>/dev/null || true
	wait "$CLIENT_PID" 2>/dev/null || true
	CLIENT_PID=""
	kill "$SERVER_PID" 2>/dev/null || true
	wait "$SERVER_PID" 2>/dev/null || true
	SERVER_PID=""
	socks_port=$((socks_port+1))
done

say ""
if [ "$nfail" -ne 0 ]; then
	say "RESULT: FAIL ($nfail transfer checks failed)"
	exit 1
fi
say "RESULT: PASS (3/3 run -test, 3/3 loopback transfers)"
