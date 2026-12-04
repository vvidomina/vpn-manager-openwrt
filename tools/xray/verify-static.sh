#!/bin/sh
# Static verification of the built Xray binaries.
#
# This script does not merely collect evidence: it asserts the mandatory
# properties of both artifacts and exits non-zero when any of them does not hold
# or cannot be verified.
#
# Mandatory per target (the expected values come from upstream.lock.json):
#   * ELF class ELF64;
#   * little-endian byte order;
#   * the machine the target was built for (arm64 -> AArch64,
#     amd64 -> Advanced Micro Devices X86-64, as printed by binutils);
#   * no dynamic interpreter (PT_INTERP), i.e. statically linked;
#   * no .symtab section, i.e. stripped by `-s -w`;
#   * Go build metadata readable, reporting the pinned toolchain and the
#     `main` package path;
#   * size and SHA-256 computed successfully.
#
# Every command a PASS depends on is status-checked. No result is carried
# through a pipeline: POSIX /bin/sh reports only the status of the last command
# in a pipeline, so `readelf ... | grep` cannot be used to decide PASS.
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
LOCK="$SCRIPT_DIR/upstream.lock.json"
WORK_DIR=${WORK_DIR:-$HOME/work/task78-work}
BUILD_DIR="$WORK_DIR/build"
LOG_DIR="$WORK_DIR/logs"

mkdir -p "$LOG_DIR"
OUT="$LOG_DIR/static-verification.txt"
: >"$OUT"

note() {
	printf '%s\n' "$*" >>"$OUT"
	printf '%s\n' "$*"
}

fail() {
	printf 'FAIL: %s\n' "$*" >&2
	printf 'FAIL: %s\n' "$*" >>"$OUT"
	printf 'log: %s\n' "$OUT" >&2
	exit 1
}

expected_machine() {
	case "$1" in
	arm64) printf 'AArch64\n' ;;
	amd64) printf 'Advanced Micro Devices X86-64\n' ;;
	*) return 1 ;;
	esac
}

GO_VERSION=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["go_version"])' "$LOCK") ||
	fail "could not read go_version from $LOCK"

TARGET_LIST=$(mktemp "$LOG_DIR/.static-targets.XXXXXX") || fail "could not create a temporary file"
trap 'rm -f "$TARGET_LIST"' EXIT INT TERM
python3 - "$LOCK" >"$TARGET_LIST" <<'PY' || fail "could not read the target list from $LOCK"
import json, sys
lock = json.load(open(sys.argv[1]))
for target in lock["targets"]:
    print(target["id"], target["goarch"])
PY
[ -s "$TARGET_LIST" ] || fail "$LOCK declares no targets"

while read -r target goarch; do
	[ -n "$target" ] || continue
	bin="$BUILD_DIR/$target/xray"
	[ -f "$bin" ] || fail "$target: missing binary $bin (run build.sh first)"

	note ""
	note "########## $target ($goarch) ##########"

	# --- ELF identification -------------------------------------------------
	hdr=$(readelf -h "$bin" 2>&1) || fail "$target: readelf -h failed: $hdr"
	note "--- readelf -h ---"
	note "$hdr"

	class=$(printf '%s\n' "$hdr" | sed -n 's/^[[:space:]]*Class:[[:space:]]*//p')
	data=$(printf '%s\n' "$hdr" | sed -n 's/^[[:space:]]*Data:[[:space:]]*//p')
	machine=$(printf '%s\n' "$hdr" | sed -n 's/^[[:space:]]*Machine:[[:space:]]*//p')

	[ -n "$class" ] || fail "$target: could not read the ELF class from readelf -h"
	[ "$class" = "ELF64" ] || fail "$target: ELF class is '$class', expected 'ELF64'"

	[ -n "$data" ] || fail "$target: could not read the byte order from readelf -h"
	case "$data" in
	*little\ endian*) ;;
	*) fail "$target: byte order is '$data', expected little endian" ;;
	esac

	want=$(expected_machine "$goarch") ||
		fail "$target: no expected ELF machine is defined for goarch '$goarch'"
	[ -n "$machine" ] || fail "$target: could not read the ELF machine from readelf -h"
	[ "$machine" = "$want" ] || fail "$target: ELF machine is '$machine', expected '$want'"

	# --- linkage ------------------------------------------------------------
	ph=$(readelf -l "$bin" 2>&1) || fail "$target: readelf -l failed: $ph"
	if printf '%s\n' "$ph" | grep -q 'INTERP'; then
		note "--- INTERP segment ---"
		note "$(printf '%s\n' "$ph" | grep 'INTERP')"
		fail "$target: a dynamic interpreter (PT_INTERP) is present; the artifact is not statically linked"
	fi
	note "no PT_INTERP segment: statically linked"

	# Informational only: the linkage decision above is the asserted one.
	ldd_out=$(ldd "$bin" 2>&1) || true
	note "--- ldd (informational) ---"
	note "$ldd_out"

	# --- stripped -----------------------------------------------------------
	secs=$(readelf -S "$bin" 2>&1) || fail "$target: readelf -S failed: $secs"
	if printf '%s\n' "$secs" | grep -q '\.symtab'; then
		note "--- .symtab ---"
		note "$(printf '%s\n' "$secs" | grep '\.symtab')"
		fail "$target: .symtab is present; the binary was not stripped by -s -w"
	fi
	note "no .symtab section: stripped"

	# --- Go build metadata --------------------------------------------------
	gv=$(go version -m "$bin" 2>&1) || fail "$target: go version -m failed: $gv"
	note "--- go version -m ---"
	note "$gv"
	printf '%s\n' "$gv" | grep -q "go$GO_VERSION" ||
		fail "$target: build metadata does not report the pinned toolchain go$GO_VERSION"
	printf '%s\n' "$gv" | grep -q 'path[[:space:]]*github\.com/xtls/xray-core/main' ||
		fail "$target: build metadata does not report the github.com/xtls/xray-core/main package path"

	# --- size and digest ----------------------------------------------------
	size=$(stat -c '%s' "$bin" 2>&1) || fail "$target: stat failed: $size"
	case "$size" in
	'' | *[!0-9]*) fail "$target: size '$size' is not a byte count" ;;
	esac
	[ "$size" -gt 0 ] || fail "$target: binary is empty"

	sumline=$(sha256sum "$bin" 2>&1) || fail "$target: sha256sum failed: $sumline"
	sum=$(printf '%s\n' "$sumline" | awk '{print $1}')
	case "$sum" in
	'' | *[!0-9a-f]*) fail "$target: sha256 output '$sumline' is not a hexadecimal digest" ;;
	esac
	[ "${#sum}" -eq 64 ] || fail "$target: sha256 digest '$sum' is not 64 characters"

	note "--- size ---"
	note "$size bytes"
	note "--- sha256 ---"
	note "$sum"
	note "RESULT: $target passes the mandatory static checks"
done <"$TARGET_LIST"

note ""
note "RESULT: every mandatory static property holds for every target"
note "log: $OUT"
