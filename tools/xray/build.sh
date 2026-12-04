#!/bin/sh
# Build the pinned Xray source for both approved architectures.
#
# Both binaries come from one extracted source tree, one commit, one Go
# toolchain and one flag set:
#   CGO_ENABLED=0 -trimpath -buildvcs=false -ldflags "-s -w"
# GOOS/GOARCH/GOARM64 differ per target only.
#
# Not used by design (approved contract, task 78 §4.4):
#   -gcflags, -buildid=, -X, build tags, patched or reduced registries.
#
# Usage: tools/xray/build.sh [target-id ...]     (default: all targets)
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
LOCK="$SCRIPT_DIR/upstream.lock.json"
WORK_DIR=${WORK_DIR:-$HOME/work/task78-work}
SOURCE_DIR="$WORK_DIR/source/Xray-core"
BUILD_DIR="$WORK_DIR/build"
LOG_DIR="$WORK_DIR/logs"

lock() {
	python3 -c 'import json,sys;d=json.load(open(sys.argv[1]));print(d[sys.argv[2]])' "$LOCK" "$1"
}

GO_VERSION=$(lock go_version)
BUILD_FLAGS=$(lock build_flags)
LDFLAGS=$(lock ldflags)
BUILD_PKG=$(lock build_package)

[ -d "$SOURCE_DIR" ] || {
	echo "FAIL: source tree missing; run tools/xray/fetch-upstream.sh first" >&2
	exit 1
}

ACTUAL_GO=$(go version | awk '{print $3}' | sed 's/^go//')
echo "go toolchain: $ACTUAL_GO (pinned $GO_VERSION)"
[ "$ACTUAL_GO" = "$GO_VERSION" ] || {
	echo "FAIL: toolchain $ACTUAL_GO does not match pinned $GO_VERSION" >&2
	exit 1
}

mkdir -p "$BUILD_DIR" "$LOG_DIR"

targets=${*:-$(python3 -c 'import json,sys;d=json.load(open(sys.argv[1]));print(" ".join(t["id"] for t in d["targets"]))' "$LOCK")}

for target in $targets; do
	eval "$(python3 - "$LOCK" "$target" <<'PY'
import json, shlex, sys
lock = json.load(open(sys.argv[1]))
target = next(t for t in lock["targets"] if t["id"] == sys.argv[2])
print("GOOS=%s" % shlex.quote(target["goos"]))
print("GOARCH=%s" % shlex.quote(target["goarch"]))
print("GOARM64=%s" % shlex.quote(target.get("goarm64", "")))
PY
)"
	out_dir="$BUILD_DIR/$target"
	log="$LOG_DIR/build-$target.log"
	mkdir -p "$out_dir"
	echo "== build $target ($GOOS/$GOARCH ${GOARM64:-}) =="
	# The build status is carried out of the subshell in a variable, not through
	# a pipe: in POSIX /bin/sh a pipeline reports the status of its last command,
	# so `go build ... | tee` would report tee's success and hide a failed build.
	# The full compiler output still goes to the log and to the console.
	build_rc=0
	(
		cd "$SOURCE_DIR" || exit 1
		# GOTOOLCHAIN=local: never let Go download a different toolchain silently.
		if [ -n "${GOARM64:-}" ]; then
			CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" GOARM64="$GOARM64" GOTOOLCHAIN=local \
				go build $BUILD_FLAGS -ldflags "$LDFLAGS" -o "$out_dir/xray" "$BUILD_PKG"
		else
			CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" GOTOOLCHAIN=local \
				go build $BUILD_FLAGS -ldflags "$LDFLAGS" -o "$out_dir/xray" "$BUILD_PKG"
		fi
	) >"$log" 2>&1 || build_rc=$?
	cat "$log"
	[ "$build_rc" -eq 0 ] || {
		echo "FAIL: go build for $target exited $build_rc; see $log" >&2
		exit 1
	}
	[ -f "$out_dir/xray" ] || {
		echo "FAIL: $out_dir/xray does not exist after a successful build" >&2
		exit 1
	}
	sha=$(sha256sum "$out_dir/xray" | awk '{print $1}')
	size=$(stat -c '%s' "$out_dir/xray")
	[ -n "$sha" ] || {
		echo "FAIL: could not compute sha256 of $out_dir/xray" >&2
		exit 1
	}
	printf 'sha256: %s\nsize: %s bytes\n' "$sha" "$size" | tee -a "$log"
done
