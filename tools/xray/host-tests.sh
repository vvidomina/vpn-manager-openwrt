#!/bin/sh
# Host-to-host Xray tests, loopback only.
#
# For each scenario an Xray server and an Xray client are started on 127.0.0.1,
# the client exposes a SOCKS inbound on 127.0.0.1, and a 4 MiB random payload is
# fetched through the tunnel from a local HTTP server and compared by SHA-256.
# Three repetitions per scenario. No LAN/WAN listener, no external network, no
# system configuration changes.
#
# Only processes started here are signalled, always by PID.
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
WORK_DIR=${WORK_DIR:-$HOME/work/task78-work}
XRAY=${XRAY:-$WORK_DIR/build/wsl2-amd64/xray}
CONFIG_DIR="$WORK_DIR/configs"
LOG_DIR="$WORK_DIR/logs"
TEST_DIR="$WORK_DIR/tests"
MASQ_PORT=${MASQ_PORT:-19090}
MASQ_TLS_PORT=${MASQ_TLS_PORT:-19091}
REPEATS=${REPEATS:-3}
PAYLOAD_MB=${PAYLOAD_MB:-4}

SCENARIOS="vless-reality-xhttp vless-reality-tcp-vision vless-tls-xhttp vless-grpc-tls vmess-ws-tls trojan-tls hysteria2"

mkdir -p "$LOG_DIR" "$TEST_DIR/serve"
OUT="$LOG_DIR/host-tests.txt"
: >"$OUT"
say() { printf '%s\n' "$*" | tee -a "$OUT"; }

wait_port() {
	port=$1
	limit=60
	i=0
	while [ $i -lt $limit ]; do
		if nc -z 127.0.0.1 "$port" 2>/dev/null; then return 0; fi
		i=$((i + 1))
		sleep 0.2
	done
	return 1
}

port_busy() {
	ss -ltn "sport = :$1" | grep -q LISTEN
}

PAYLOAD="$TEST_DIR/serve/payload.bin"
if [ ! -f "$PAYLOAD" ]; then
	dd if=/dev/urandom of="$PAYLOAD" bs=1M count="$PAYLOAD_MB" status=none
fi
: >"$TEST_DIR/serve/health"
PAYLOAD_SHA=$(sha256sum "$PAYLOAD" | awk '{print $1}')
say "payload: $PAYLOAD ($(stat -c '%s' "$PAYLOAD") bytes) sha256=$PAYLOAD_SHA"

if port_busy "$MASQ_PORT" || port_busy "$MASQ_TLS_PORT"; then
	say "FAIL: test ports $MASQ_PORT/$MASQ_TLS_PORT are already in use; stop the previous run first"
	exit 1
fi

( cd "$TEST_DIR/serve" && python3 -m http.server "$MASQ_PORT" --bind 127.0.0.1 >"$LOG_DIR/http-server.log" 2>&1 ) &
HTTP_PID=$!

# REALITY expects a TLS-capable destination; this local server is that
# destination and never leaves 127.0.0.1.
python3 "$SCRIPT_DIR/testdata/tls-masquerade.py" "$MASQ_TLS_PORT" \
	"$WORK_DIR/secrets/tls-cert.pem" "$WORK_DIR/secrets/tls-key.pem" \
	>"$LOG_DIR/tls-masquerade.log" 2>&1 &
MASQ_TLS_PID=$!

SERVER_PID=""
CLIENT_PID=""
cleanup() {
	[ -n "${CLIENT_PID:-}" ] && kill "$CLIENT_PID" 2>/dev/null || true
	[ -n "${SERVER_PID:-}" ] && kill "$SERVER_PID" 2>/dev/null || true
	wait "${CLIENT_PID:-}" 2>/dev/null || true
	wait "${SERVER_PID:-}" 2>/dev/null || true
	kill "$HTTP_PID" 2>/dev/null || true
	wait "$HTTP_PID" 2>/dev/null || true
	kill "$MASQ_TLS_PID" 2>/dev/null || true
	wait "$MASQ_TLS_PID" 2>/dev/null || true
}
trap cleanup EXIT INT TERM

fail=0
for scenario in $SCENARIOS; do
	server_cfg="$CONFIG_DIR/server/$scenario.json"
	client_cfg="$CONFIG_DIR/client/$scenario.json"
	[ -f "$server_cfg" ] && [ -f "$client_cfg" ] || {
		say "SKIP  $scenario (missing rendered config)"
		continue
	}
	socks_port=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["inbounds"][0]["port"])' "$client_cfg")

	say ""
	say "########## $scenario (socks 127.0.0.1:$socks_port) ##########"

	if port_busy "$socks_port"; then
		say "FAIL  $scenario: port $socks_port already in use; refusing to test"
		fail=1
		continue
	fi

	"$XRAY" run -c "$server_cfg" >"$LOG_DIR/$scenario-server.log" 2>&1 &
	SERVER_PID=$!
	sleep 0.5
	if ! kill -0 "$SERVER_PID" 2>/dev/null; then
		say "FAIL  $scenario: server exited during start"
		cat "$LOG_DIR/$scenario-server.log" | tee -a "$OUT"
		fail=1
		SERVER_PID=""
		continue
	fi

	# Certificate validation stays enabled: the client config pins the generated
	# test CA through tlsSettings.certificates (usage: verify).
	"$XRAY" run -c "$client_cfg" >"$LOG_DIR/$scenario-client.log" 2>&1 &
	CLIENT_PID=$!
	if ! wait_port "$socks_port"; then
		say "FAIL  $scenario: client SOCKS port did not open"
		cat "$LOG_DIR/$scenario-client.log" | tee -a "$OUT"
		fail=1
		kill "$CLIENT_PID" 2>/dev/null || true
		kill "$SERVER_PID" 2>/dev/null || true
		wait "$CLIENT_PID" 2>/dev/null || true
		wait "$SERVER_PID" 2>/dev/null || true
		CLIENT_PID=""
		SERVER_PID=""
		continue
	fi

	if [ "$scenario" = "hysteria2" ]; then
		say "  transport sockets:"
		ss -lun "sport = :$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["inbounds"][0]["port"])' "$server_cfg")" | sed 's/^/    /' | tee -a "$OUT"
	fi

	run=1
	while [ $run -le "$REPEATS" ]; do
		dl="$TEST_DIR/dl-$scenario-$run.bin"
		metrics=$(curl -sS --max-time 20 --connect-timeout 5 -o "$dl" -x "socks5h://127.0.0.1:$socks_port" \
			-w '%{http_code} %{size_download} %{time_total} %{speed_download}' \
			"http://127.0.0.1:$MASQ_PORT/payload.bin" 2>>"$OUT" || echo "curl-failed")
		got_sha=$(sha256sum "$dl" 2>/dev/null | awk '{print $1}')
		if [ "$metrics" = "curl-failed" ] || [ "$got_sha" != "$PAYLOAD_SHA" ]; then
			say "  run $run: FAIL metrics='$metrics' sha_match=no"
			fail=1
		else
			set -- $metrics
			kb_s=$(awk "BEGIN{printf \"%.1f\", $4/1024}")
			say "  run $run: PASS http=$1 bytes=$2 time=${3}s speed=${kb_s}KiB/s sha_match=yes"
		fi
		rm -f "$dl"
		run=$((run + 1))
	done

	say "  server pid $SERVER_PID: $(ps -o rss=,vsz=,etime= -p "$SERVER_PID" 2>/dev/null | tr -s ' ' || echo 'not running')"
	say "  client pid $CLIENT_PID: $(ps -o rss=,vsz=,etime= -p "$CLIENT_PID" 2>/dev/null | tr -s ' ' || echo 'not running')"

	kill "$CLIENT_PID" 2>/dev/null || true
	kill "$SERVER_PID" 2>/dev/null || true
	wait "$CLIENT_PID" 2>/dev/null || true
	wait "$SERVER_PID" 2>/dev/null || true
	left=$({ ps -p "$CLIENT_PID" -o pid= 2>/dev/null; ps -p "$SERVER_PID" -o pid= 2>/dev/null; } | tr -d ' \n')
	[ -z "$left" ] && say "  cleanup: both test processes gone" || { say "  cleanup: LEFTOVER pid '$left'"; fail=1; }
	CLIENT_PID=""
	SERVER_PID=""
done

say ""
if [ "$fail" -eq 0 ]; then
	say "RESULT: all executed scenarios passed"
else
	say "RESULT: failures recorded above"
fi
say "log: $OUT"
exit "$fail"
