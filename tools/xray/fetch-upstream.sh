#!/bin/sh
# Fetch and verify the pinned upstream Xray-core source tree.
#
# Verification performed here:
#   1. the tag advertised by the remote resolves to the pinned commit;
#   2. the source archive SHA-256 equals the value pinned in upstream.lock.json;
#   3. the archive is extracted into <work>/source/Xray-core.
#
# The archive checksum was computed locally when the source was first pinned; it
# is not an upstream-published checksum. A mismatch is a hard stop: the pinned
# value is never replaced automatically.
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
LOCK="$SCRIPT_DIR/upstream.lock.json"
WORK_DIR=${WORK_DIR:-$HOME/work/task78-work}
CACHE_DIR="$WORK_DIR/cache"
SOURCE_DIR="$WORK_DIR/source"

lock() {
	python3 -c 'import json,sys;d=json.load(open(sys.argv[1]));print(d[sys.argv[2]])' "$LOCK" "$1"
}

TAG=$(lock tag)
COMMIT=$(lock commit)
ARCHIVE_SHA256=$(lock archive_sha256)
ARCHIVE_URL=$(lock archive_url)

mkdir -p "$CACHE_DIR" "$SOURCE_DIR"
ARCHIVE="$CACHE_DIR/Xray-core-$TAG.tar.gz"

echo "== 1. tag -> commit =="
REMOTE_SHA=$(git ls-remote "https://github.com/XTLS/Xray-core" "refs/tags/$TAG" | awk '{print $1}')
echo "remote tag $TAG -> $REMOTE_SHA"
[ "$REMOTE_SHA" = "$COMMIT" ] || {
	echo "FAIL: tag $TAG resolves to $REMOTE_SHA, pinned commit is $COMMIT" >&2
	exit 1
}

echo "== 2. archive checksum =="
if [ -f "$ARCHIVE" ]; then
	echo "reusing $ARCHIVE"
else
	curl -sSL --fail --retry 3 -o "$ARCHIVE.part" "$ARCHIVE_URL"
	mv "$ARCHIVE.part" "$ARCHIVE"
fi
ACTUAL_SHA256=$(sha256sum "$ARCHIVE" | awk '{print $1}')
ACTUAL_SIZE=$(wc -c <"$ARCHIVE" | tr -d ' ')
echo "archive size: $ACTUAL_SIZE bytes"
echo "archive sha256: $ACTUAL_SHA256"
[ "$ACTUAL_SHA256" = "$ARCHIVE_SHA256" ] || {
	echo "FAIL: archive sha256 $ACTUAL_SHA256 does not match pinned $ARCHIVE_SHA256" >&2
	echo "Do not replace the pinned value without an owner decision." >&2
	exit 1
}

echo "== 3. extract =="
rm -rf "$SOURCE_DIR/Xray-core"
tar -xzf "$ARCHIVE" -C "$SOURCE_DIR"
# The archive's top-level directory name drops the leading "v" of the tag, so
# locate it instead of assuming the exact spelling.
EXTRACTED=$(find "$SOURCE_DIR" -mindepth 1 -maxdepth 1 -type d -name 'Xray-core*' | head -1)
[ -n "$EXTRACTED" ] || {
	echo "FAIL: archive did not produce an Xray-core directory" >&2
	exit 1
}
[ "$EXTRACTED" = "$SOURCE_DIR/Xray-core" ] || mv "$EXTRACTED" "$SOURCE_DIR/Xray-core"
echo "source tree: $SOURCE_DIR/Xray-core (from $(basename "$EXTRACTED"))"

echo "== 4. tree sanity =="
[ -f "$SOURCE_DIR/Xray-core/go.mod" ] || {
	echo "FAIL: extracted tree has no go.mod" >&2
	exit 1
}
[ -d "$SOURCE_DIR/Xray-core/main/distro/all" ] || {
	echo "FAIL: extracted tree has no main/distro/all registry" >&2
	exit 1
}
grep -q '^module github.com/xtls/xray-core$' "$SOURCE_DIR/Xray-core/go.mod" || {
	echo "FAIL: unexpected module path in go.mod" >&2
	exit 1
}
echo "OK: module path and full registry present"
