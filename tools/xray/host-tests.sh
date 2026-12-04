#!/bin/sh
# Host-to-host Xray tests, loopback only.
#
# For each scenario an Xray server and an Xray client are started on 127.0.0.1,
# the client exposes a SOCKS inbound on 127.0.0.1, and a 4 MiB random payload is
# fetched through the tunnel from a local HTTP server and compared by SHA-256.
# Three repetitions per scenario. No LAN/WAN listener, no external network, no
# system configuration changes.
#
# The scenario list is not hard-coded here: matrix.json declares which scenarios
# are mandatory for host-to-host testing (host_test: true). A missing config for
# a mandatory scenario is a FAIL, never a SKIP, and fails the run.
#
# Only processes started here are signalled, always by PID.
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
MATRIX="$SCRIPT_DIR/matrix.json"
WORK_DIR=${WORK_DIR:-$HOME/work/task78-work}
XRAY=${XRAY:-$WORK_DIR/build/wsl2-amd64/xray}
CONFIG_DIR="$WORK_DIR/configs"
LOG_DIR="$WORK_DIR/logs"
TEST_DIR="$WORK_DIR/tests"

[ -x "$XRAY" ] || {
	echo "FAIL: $XRAY is missing or not executable" >&2
	exit 1
}

MASQ_PORT=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["masq_port"])' "$MATRIX")
MASQ_TLS_PORT=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["masq_tls_port"])' "$MATRIX")
REPEATS=${REPEATS:-3}
PAYLOAD_MB=${PAYLOAD_MB:-4}

SCENARIOS=$(python3 -c 'import json,sys;print(" ".join(s["id"] for s in json.load(open(sys.argv[1]))["config_scenarios"] if s.get("host_test")))' "$MATRIX")
SCENARIO_COUNT=$(printf '%s\n' $SCENARIOS | wc -l | tr -d ' ')
TCP_TEST_PORTS=$(python3 -c '
import json, sys
m = json.load(open(sys.argv[1]))
out = []
for s in m["config_scenarios"]:
    if s.get("host_test"):
        for k in ("server_port", "client_socks_port"):
            if s.get(k) is not None:
                out.append(str(s[k]))
print(" ".join(out))' "$MATRIX")
UDP_TEST_PORTS=$(python3 -c '
import json, sys
m = json.load(open(sys.argv[1]))
print(" ".join(str(s["server_port"]) for s in m["config_scenarios"]
               if s.get("host_test") and s.get("transport") == "udp" and s.get("server_port") is not None))' "$MATRIX")

mkdir -p "$LOG_DIR" "$TEST_DIR/serve"
OUT="$LOG_DIR/host-tests.txt"
: >"$OUT"
say() { printf '%s\n' "$*" | tee -a "$OUT"; }

port_busy() {
	ss -ltn "sport = :$1" | grep -q LISTEN
}

udp_busy() {
	ss -lun "sport = :$1" | grep -q UNCONN
}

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

scenario_transport() {
	python3 -c '
import json, sys
m = json.load(open(sys.argv[1]))
print(next(s.get("transport", "tcp") for s in m["config_scenarios"] if s["id"] == sys.argv[2]))' "$MATRIX" "$1"
}

HTTP_PID=""
MASQ_TLS_PID=""
SERVER_PID=""
CLIENT_PID=""
stop_helpers() {
	if [ -n "${HTTP_PID:-}" ]; then
		kill "$HTTP_PID" 2>/dev/null || true
		wait "$HTTP_PID" 2>/dev/null || true
		HTTP_PID=""
	fi
	if [ -n "${MASQ_TLS_PID:-}" ]; then
		kill "$MASQ_TLS_PID" 2>/dev/null || true
		wait "$MASQ_TLS_PID" 2>/dev/null || true
		MASQ_TLS_PID=""
	fi
}
cleanup() {
	[ -n "${CLIENT_PID:-}" ] && kill "$CLIENT_PID" 2>/dev/null || true
	[ -n "${SERVER_PID:-}" ] && kill "$SERVER_PID" 2>/dev/null || true
	[ -n "${CLIENT_PID:-}" ] && wait "$CLIENT_PID" 2>/dev/null || true
	[ -n "${SERVER_PID:-}" ] && wait "$SERVER_PID" 2>/dev/null || true
	stop_helpers
}
trap cleanup EXIT INT TERM

PAYLOAD="$TEST_DIR/serve/payload.bin"
if [ ! -f "$PAYLOAD" ]; then
	dd if=/dev/urandom of="$PAYLOAD" bs=1M count="$PAYLOAD_MB" status=none
fi
: >"$TEST_DIR/serve/health"
PAYLOAD_SHA=$(sha256sum "$PAYLOAD" | awk '{print $1}')
say "payload: $PAYLOAD ($(stat -c '%s' "$PAYLOAD") bytes) sha256=$PAYLOAD_SHA"
say "mandatory host scenarios: $SCENARIO_COUNT"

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

fail=0
npass=0
nfail=0
nskip=0
for scenario in $SCENARIOS; do
	server_cfg="$CONFIG_DIR/server/$scenario.json"
	client_cfg="$CONFIG_DIR/client/$scenario.json"
	if [ ! -f "$server_cfg" ] || [ ! -f "$client_cfg" ]; then
		nfail=$((nfail + 1))
		fail=1
		say "FAIL  $scenario (mandatory config missing; this scenario is required)"
		continue
	fi
	socks_port=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["inbounds"][0]["port"])' "$client_cfg")
	server_port=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["inbounds"][0]["port"])' "$server_cfg")
	transport=$(scenario_transport "$scenario")

	say ""
	say "########## $scenario (socks 127.0.0.1:$socks_port, server $transport/$server_port) ##########"

	if port_busy "$socks_port"; then
		say "FAIL  $scenario: port $socks_port already in use; refusing to test"
		nfail=$((nfail + 1))
		fail=1
		continue
	fi

	"$XRAY" run -c "$server_cfg" >"$LOG_DIR/$scenario-server.log" 2>&1 &
	SERVER_PID=$!
	sleep 0.5
	if ! kill -0 "$SERVER_PID" 2>/dev/null; then
		say "FAIL  $scenario: server exited during start"
		cat "$LOG_DIR/$scenario-server.log" | tee -a "$OUT"
		nfail=$((nfail + 1))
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
		nfail=$((nfail + 1))
		fail=1
		kill "$CLIENT_PID" 2>/dev/null || true
		kill "$SERVER_PID" 2>/dev/null || true
		wait "$CLIENT_PID" 2>/dev/null || true
		wait "$SERVER_PID" 2>/dev/null || true
		CLIENT_PID=""
		SERVER_PID=""
		continue
	fi

	if [ "$transport" = "udp" ]; then
		say "  transport sockets:"
		ss -lun "sport = :$server_port" | sed 's/^/    /' | tee -a "$OUT"
	fi

	run=1
	scenario_failed=0
	while [ $run -le "$REPEATS" ]; do
		dl="$TEST_DIR/dl-$scenario-$run.bin"
		metrics=$(curl -sS --max-time 20 --connect-timeout 5 -o "$dl" -x "socks5h://127.0.0.1:$socks_port" \
			-w '%{http_code} %{size_download} %{time_total} %{speed_download}' \
			"http://127.0.0.1:$MASQ_PORT/payload.bin" 2>>"$OUT" || echo "curl-failed")
		got_sha=$(sha256sum "$dl" 2>/dev/null | awk '{print $1}')
		if [ "$metrics" = "curl-failed" ] || [ "$got_sha" != "$PAYLOAD_SHA" ]; then
			say "  run $run: FAIL metrics='$metrics' sha_match=no"
			fail=1
			scenario_failed=1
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
	if [ -n "$left" ]; then
		say "  cleanup: LEFTOVER pid '$left'"
		fail=1
		scenario_failed=1
	else
		say "  cleanup: both test processes gone"
	fi
	CLIENT_PID=""
	SERVER_PID=""

	# A released process must also have released its listener.
	sleep 0.2
	left_ports=""
	if port_busy "$socks_port"; then left_ports="$left_ports tcp/$socks_port"; fi
	if [ "$transport" = "udp" ]; then
		if udp_busy "$server_port"; then left_ports="$left_ports udp/$server_port"; fi
	else
		if port_busy "$server_port"; then left_ports="$left_ports tcp/$server_port"; fi
	fi
	if [ -n "$left_ports" ]; then
		say "  cleanup: LEFTOVER listener(s)$left_ports"
		fail=1
		scenario_failed=1
	else
		say "  cleanup: listeners released"
	fi

	if [ "$scenario_failed" -eq 0 ]; then
		npass=$((npass + 1))
	else
		nfail=$((nfail + 1))
	fi
done

stop_helpers
sleep 0.3

say ""
say "== test ports after the run =="
left_ports=""
for port in $MASQ_PORT $MASQ_TLS_PORT $TCP_TEST_PORTS; do
	if port_busy "$port"; then left_ports="$left_ports tcp/$port"; fi
done
for port in $UDP_TEST_PORTS; do
	if udp_busy "$port"; then left_ports="$left_ports udp/$port"; fi
done
if [ -n "$left_ports" ]; then
	say "FAIL: listeners still open:$left_ports"
	fail=1
else
	say "PASS: no test listener remains (tcp: $MASQ_PORT $MASQ_TLS_PORT $TCP_TEST_PORTS; udp: ${UDP_TEST_PORTS:-none})"
fi

say ""
say "== summary =="
say "mandatory scenarios: $SCENARIO_COUNT  PASS: $npass  FAIL: $nfail  SKIP: $nskip"
if [ "$nfail" -eq 0 ] && [ "$nskip" -eq 0 ] && [ "$npass" -eq "$SCENARIO_COUNT" ]; then
	say "RESULT: all mandatory host-to-host scenarios passed"
else
	say "RESULT: FAILED (see failures above)"
	fail=1
fi
say "log: $OUT"
exit "$fail"
