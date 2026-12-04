#!/bin/sh
# Reproducibility check: rebuild both targets from a freshly extracted copy of
# the same pinned archive, in a separate clean tree and output directory, then
# compare SHA-256 with the first build.
#
# Usage: tools/xray/repro-check.sh    (requires tools/xray/build.sh to have run)
#
# Directory safety: source-repro/ and build-repro/ are recreated only when they
# carry this task's ownership marker. A directory without the marker is never
# deleted; the script stops and asks the operator to move it away.
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
LOCK="$SCRIPT_DIR/upstream.lock.json"
WORK_DIR=${WORK_DIR:-$HOME/work/task78-work}
OWNER_TAG="task78-owner-v1"
ARCHIVE=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["tag"])' "$LOCK")
ARCHIVE="$WORK_DIR/cache/Xray-core-$ARCHIVE.tar.gz"
REPRO_SOURCE="$WORK_DIR/source-repro"
REPRO_BUILD="$WORK_DIR/build-repro"
LOG="$WORK_DIR/logs/repro-check.txt"

[ -f "$ARCHIVE" ] || {
	echo "FAIL: archive not found at $ARCHIVE; run fetch-upstream.sh first" >&2
	exit 1
}

# Recreate a work sub-directory only when it is provably ours.
reset_owned_dir() {
	dir=$1
	if [ -e "$dir" ]; then
		[ -d "$dir" ] || {
			echo "ABORT: $dir exists and is not a directory; not touching it" >&2
			exit 1
		}
		[ ! -L "$dir" ] || {
			echo "ABORT: $dir is a symbolic link; not touching it" >&2
			exit 1
		}
		if [ ! -f "$dir/.task78-owner" ] || [ "$(cat "$dir/.task78-owner")" != "$OWNER_TAG" ]; then
			echo "ABORT: $dir exists without this task's ownership marker; it was not created here." >&2
			echo "Move it aside and re-run; nothing was deleted." >&2
			exit 1
		fi
		echo "recreating $dir (ownership marker verified)"
		rm -rf -- "$dir"
	fi
	mkdir -p "$dir"
	printf '%s\n' "$OWNER_TAG" >"$dir/.task78-owner"
}

mkdir -p "$WORK_DIR/logs"
: >"$LOG"

echo "== clean extraction into $REPRO_SOURCE ==" | tee -a "$LOG"
reset_owned_dir "$REPRO_SOURCE"
reset_owned_dir "$REPRO_BUILD"
tar -xzf "$ARCHIVE" -C "$REPRO_SOURCE"
dir=$(find "$REPRO_SOURCE" -mindepth 1 -maxdepth 1 -type d -name 'Xray-core*' | head -1)
[ -n "$dir" ] || {
	echo "FAIL: archive did not produce an Xray-core directory" | tee -a "$LOG" >&2
	exit 1
}
echo "tree: $dir" | tee -a "$LOG"

echo "== rebuild (separate GOCACHE omitted on purpose: same toolchain, same tree) ==" | tee -a "$LOG"
for target in openwrt-arm64 wsl2-amd64; do
	first_bin="$WORK_DIR/build/$target/xray"
	[ -f "$first_bin" ] || {
		echo "FAIL: $first_bin missing; run build.sh first" | tee -a "$LOG" >&2
		exit 1
	}
	cfg=$(python3 - "$LOCK" "$target" <<'PY'
import json, shlex, sys
lock = json.load(open(sys.argv[1]))
t = next(x for x in lock["targets"] if x["id"] == sys.argv[2])
print("GOOS=%s GOARCH=%s GOARM64=%s" % (t["goos"], t["goarch"], t.get("goarm64", "")))
PY
)
	mkdir -p "$REPRO_BUILD/$target"
	build_log="$WORK_DIR/logs/repro-build-$target.log"
	# Same reason as in build.sh: the exit status must not come from a pipe.
	build_rc=0
	(
		cd "$dir" || exit 1
		# shellcheck disable=SC2086
		env CGO_ENABLED=0 GOTOOLCHAIN=local $cfg \
			go build -trimpath -buildvcs=false -ldflags "-s -w" -o "$REPRO_BUILD/$target/xray" ./main
	) >"$build_log" 2>&1 || build_rc=$?
	cat "$build_log" >>"$LOG"
	[ "$build_rc" -eq 0 ] || {
		echo "FAIL: rebuild of $target failed (go build exit $build_rc); see $build_log" | tee -a "$LOG" >&2
		exit 1
	}
	first=$(sha256sum "$first_bin" | awk '{print $1}')
	second=$(sha256sum "$REPRO_BUILD/$target/xray" | awk '{print $1}')
	[ -n "$first" ] && [ -n "$second" ] || {
		echo "FAIL: could not compute both checksums for $target" | tee -a "$LOG" >&2
		exit 1
	}
	printf '%s\n  first:  %s\n  second: %s\n' "$target" "$first" "$second" | tee -a "$LOG"
	[ "$first" = "$second" ] || {
		echo "FAIL: $target is not reproducible" | tee -a "$LOG" >&2
		exit 1
	}
done

echo "RESULT: both targets reproduced byte-identically" | tee -a "$LOG"
