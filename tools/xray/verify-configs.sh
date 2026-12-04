#!/bin/sh
# Validate every rendered test config with the real built Xray binary:
#   xray run -test -c <path>
#
# Completeness gate: the mandatory matrix is declared in matrix.json. A config
# the matrix requires but that is not on disk is reported as SKIP and always
# fails the run — a missing required config can never look like success.
# Rendered configs that the matrix does not declare are tested too and reported
# separately as "extra".
#
# Exit status: 0 only when every required config exists and every tested config
# is accepted by the binary.
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
MATRIX="$SCRIPT_DIR/matrix.json"
WORK_DIR=${WORK_DIR:-$HOME/work/task78-work}
XRAY=${XRAY:-$WORK_DIR/build/wsl2-amd64/xray}
CONFIG_DIR="$WORK_DIR/configs"
LOG_DIR="$WORK_DIR/logs"

[ -x "$XRAY" ] || {
	echo "FAIL: $XRAY is missing or not executable" >&2
	exit 1
}

mkdir -p "$LOG_DIR"
OUT="$LOG_DIR/config-tests.txt"
: >"$OUT"

# Required config paths, relative to $CONFIG_DIR, in matrix order.
REQUIRED="$LOG_DIR/required-configs.txt"
python3 - "$MATRIX" >"$REQUIRED" <<'PY'
import json, sys
matrix = json.load(open(sys.argv[1]))
for s in matrix["config_scenarios"]:
    for role in s["roles"]:
        print("%s/%s.json" % (role, s["id"]))
for s in matrix.get("standalone_configs", []):
    print("%s/%s" % (s.get("role", "server"), s["file"]))
PY

status=0
npass=0
nfail=0
nskip=0

printf '== mandatory configs (%s entries) ==\n' "$(wc -l <"$REQUIRED" | tr -d ' ')" | tee -a "$OUT"
while IFS= read -r rel; do
	[ -n "$rel" ] || continue
	cfg="$CONFIG_DIR/$rel"
	if [ ! -f "$cfg" ]; then
		nskip=$((nskip + 1))
		status=1
		printf 'SKIP  %s  (required config is missing: this is a failure)\n' "$rel" | tee -a "$OUT"
		continue
	fi
	if result=$("$XRAY" run -test -c "$cfg" 2>&1); then
		npass=$((npass + 1))
		printf 'PASS  %s\n' "$rel" | tee -a "$OUT"
		[ -n "$result" ] && printf '      %s\n' "$result" | tee -a "$OUT"
	else
		nfail=$((nfail + 1))
		status=1
		printf 'FAIL  %s\n' "$rel" | tee -a "$OUT"
		printf '%s\n' "$result" | sed 's/^/      /' | tee -a "$OUT"
	fi
done <"$REQUIRED"

# Any other rendered config is still validated, but it is counted separately so
# the mandatory matrix result cannot be confused with optional coverage.
nextra=0
extra_fail=0
for cfg in "$CONFIG_DIR"/server/*.json "$CONFIG_DIR"/client/*.json; do
	[ -f "$cfg" ] || continue
	rel=${cfg#"$CONFIG_DIR"/}
	grep -Fxq "$rel" "$REQUIRED" && continue
	nextra=$((nextra + 1))
	if result=$("$XRAY" run -test -c "$cfg" 2>&1); then
		printf 'PASS  %s  (extra, not required)\n' "$rel" | tee -a "$OUT"
	else
		extra_fail=$((extra_fail + 1))
		status=1
		printf 'FAIL  %s  (extra, not required)\n' "$rel" | tee -a "$OUT"
		printf '%s\n' "$result" | sed 's/^/      /' | tee -a "$OUT"
	fi
done

printf '\n== summary ==\n' | tee -a "$OUT"
printf 'required PASS: %d  FAIL: %d  SKIP: %d\n' "$npass" "$nfail" "$nskip" | tee -a "$OUT"
printf 'extra configs: %d (FAIL: %d)\n' "$nextra" "$extra_fail" | tee -a "$OUT"
if [ "$status" -eq 0 ]; then
	printf 'RESULT: mandatory matrix complete and accepted\n' | tee -a "$OUT"
else
	printf 'RESULT: FAILED (missing required config or rejected config above)\n' | tee -a "$OUT"
fi
echo "log: $OUT"
exit "$status"
