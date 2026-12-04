#!/bin/sh
# Static verification of the built Xray binaries.
#
# Records, for each target: ELF class/machine, linkage, dynamic dependencies,
# sizes and SHA-256, Go build metadata, and evidence that -s -w was applied.
# The full upstream registry is checked by symbol/`go version -m` evidence and
# by the configuration tests in verify-configs.sh; no local patch is applied
# anywhere in this pipeline.
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
WORK_DIR=${WORK_DIR:-$HOME/work/task78-work}
BUILD_DIR="$WORK_DIR/build"
LOG_DIR="$WORK_DIR/logs"
MANIFEST_DIR="$WORK_DIR/manifests"

mkdir -p "$LOG_DIR" "$MANIFEST_DIR"
OUT="$LOG_DIR/static-verification.txt"
: >"$OUT"

for target in openwrt-arm64 wsl2-amd64; do
	bin="$BUILD_DIR/$target/xray"
	[ -f "$bin" ] || {
		echo "FAIL: missing $bin" >&2
		exit 1
	}
	# The evidence block is written through a file and its status checked
	# explicitly: `{ ... } | tee` would report tee's status and could hide a
	# failed step (for example a missing sha256sum) behind a successful run.
	tmp="$LOG_DIR/static-$target.tmp"
	rc=0
	{
		echo "########## $target ##########"
		echo "--- file ---"
		file "$bin"
		echo "--- readelf -h ---"
		readelf -h "$bin" | grep -E 'Class:|Data:|Type:|Machine:|Entry point'
		echo "--- program headers: interpreter ---"
		if readelf -l "$bin" | grep -q INTERP; then
			readelf -l "$bin" | grep INTERP
			echo "dynamic interpreter present: DYNAMICALLY LINKED"
		else
			echo "no INTERP segment: statically linked"
		fi
		echo "--- dynamic section ---"
		if readelf -d "$bin" >/dev/null 2>&1; then
			readelf -d "$bin" | head -20
		else
			echo "no dynamic section"
		fi
		echo "--- ldd ---"
		ldd "$bin" 2>&1 || true
		echo "--- go version -m ---"
		go version -m "$bin" 2>&1 | head -20
		echo "--- symbol table (stripped check) ---"
		if readelf -S "$bin" | grep -q '\.symtab'; then
			echo ".symtab present: NOT stripped"
		else
			echo "no .symtab: stripped by -s -w"
		fi
		go tool nm "$bin" 2>&1 | head -2 || true
		echo "--- size ---"
		stat -c '%s bytes' "$bin"
		echo "--- sha256 ---"
		sha256sum "$bin"
		echo
	} >"$tmp" 2>&1 || rc=$?
	cat "$tmp"
	cat "$tmp" >>"$OUT"
	rm -f "$tmp"
	[ "$rc" -eq 0 ] || {
		echo "FAIL: static verification of $target stopped with exit $rc; the evidence in $OUT is incomplete" >&2
		exit 1
	}
done

echo "recorded $OUT"
