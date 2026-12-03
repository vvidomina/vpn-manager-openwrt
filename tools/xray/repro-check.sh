#!/bin/sh
# Reproducibility check: rebuild both targets from a freshly extracted copy of
# the same pinned archive, in a separate clean tree and output directory, then
# compare SHA-256 with the first build.
#
# Usage: tools/xray/repro-check.sh    (requires tools/xray/build.sh to have run)
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
LOCK="$SCRIPT_DIR/upstream.lock.json"
WORK_DIR=${WORK_DIR:-$HOME/work/task78-work}
ARCHIVE=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["tag"])' "$LOCK")
ARCHIVE="$WORK_DIR/cache/Xray-core-$ARCHIVE.tar.gz"
REPRO_SOURCE="$WORK_DIR/source-repro"
REPRO_BUILD="$WORK_DIR/build-repro"
LOG="$WORK_DIR/logs/repro-check.txt"

[ -f "$ARCHIVE" ] || {
	echo "FAIL: archive not found at $ARCHIVE; run fetch-upstream.sh first" >&2
	exit 1
}

mkdir -p "$WORK_DIR/logs"
: >"$LOG"

echo "== clean extraction into $REPRO_SOURCE ==" | tee -a "$LOG"
rm -rf "$REPRO_SOURCE" "$REPRO_BUILD"
mkdir -p "$REPRO_SOURCE" "$REPRO_BUILD"
tar -xzf "$ARCHIVE" -C "$REPRO_SOURCE"
dir=$(find "$REPRO_SOURCE" -mindepth 1 -maxdepth 1 -type d -name 'Xray-core*' | head -1)
echo "tree: $dir" | tee -a "$LOG"

echo "== rebuild (separate GOCACHE omitted on purpose: same toolchain, same tree) ==" | tee -a "$LOG"
for target in openwrt-arm64 wsl2-amd64; do
	cfg=$(python3 - "$LOCK" "$target" <<'PY'
import json, shlex, sys
lock = json.load(open(sys.argv[1]))
t = next(x for x in lock["targets"] if x["id"] == sys.argv[2])
print("GOOS=%s GOARCH=%s GOARM64=%s" % (t["goos"], t["goarch"], t.get("goarm64", "")))
PY
)
	mkdir -p "$REPRO_BUILD/$target"
	(
		cd "$dir"
		# shellcheck disable=SC2086
		env CGO_ENABLED=0 GOTOOLCHAIN=local $cfg \
			go build -trimpath -buildvcs=false -ldflags "-s -w" -o "$REPRO_BUILD/$target/xray" ./main
	) 2>&1 | tee -a "$LOG"
	first=$(sha256sum "$WORK_DIR/build/$target/xray" | awk '{print $1}')
	second=$(sha256sum "$REPRO_BUILD/$target/xray" | awk '{print $1}')
	printf '%s\n  first:  %s\n  second: %s\n' "$target" "$first" "$second" | tee -a "$LOG"
	[ "$first" = "$second" ] || {
		echo "FAIL: $target is not reproducible" | tee -a "$LOG" >&2
		exit 1
	}
done

echo "RESULT: both targets reproduced byte-identically" | tee -a "$LOG"
