#!/bin/sh
# Validate every rendered test config with the real built Xray binary:
#   xray run -test -c <path>
# A non-zero exit is a failure; the exact Xray stderr is preserved in the log.
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
WORK_DIR=${WORK_DIR:-$HOME/work/task78-work}
XRAY=${XRAY:-$WORK_DIR/build/wsl2-amd64/xray}
CONFIG_DIR="$WORK_DIR/configs"
LOG_DIR="$WORK_DIR/logs"

mkdir -p "$LOG_DIR"
OUT="$LOG_DIR/config-tests.txt"
: >"$OUT"

status=0
count=0
for cfg in "$CONFIG_DIR"/server/*.json "$CONFIG_DIR"/client/*.json; do
	[ -f "$cfg" ] || continue
	count=$((count + 1))
	if result=$("$XRAY" run -test -c "$cfg" 2>&1); then
		printf 'PASS  %s\n' "${cfg#"$CONFIG_DIR"/}" | tee -a "$OUT"
		[ -n "$result" ] && printf '      %s\n' "$result" | tee -a "$OUT"
	else
		status=1
		printf 'FAIL  %s\n' "${cfg#"$CONFIG_DIR"/}" | tee -a "$OUT"
		printf '%s\n' "$result" | sed 's/^/      /' | tee -a "$OUT"
	fi
done

echo "configs tested: $count" | tee -a "$OUT"
echo "log: $OUT"
exit $status
