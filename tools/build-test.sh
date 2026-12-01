#!/bin/sh
# Сборка Test Build layout: build/test/{BUILD,install-manifest.txt,root/}.
# Не является APK и не устанавливает файлы на устройство.
set -eu

ROOT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT_DIR"
GO="${GO:-go}"
OUT="${OUT:-build/test}"
VERSION="${VERSION:-0.2.0-lifecycle}"
GOOS_VALUE="${GOOS:-linux}"
GOARCH_VALUE="${GOARCH:-arm64}"
SOURCE_COMMIT=$(git rev-parse HEAD 2>/dev/null || printf '0000000000000000000000000000000000000000')
BUILD_ID="${BUILD_ID:-$(date -u +%Y%m%dT%H%M%SZ)-$(printf '%s' "$SOURCE_COMMIT" | cut -c1-7)}"

command -v "$GO" >/dev/null 2>&1 || { echo "go не найден" >&2; exit 3; }
command -v sha256sum >/dev/null 2>&1 || { echo "sha256sum не найден" >&2; exit 3; }

rm -rf "$OUT"
mkdir -p "$OUT/root/usr/sbin" "$OUT/root/usr/libexec/vpnmanager" "$OUT/root/etc/init.d" \
	"$OUT/root/usr/share/vpnmanager/defaults" "$OUT/root/lib/upgrade/keep.d" \
	"$OUT/root/usr/share/rpcd/acl.d" "$OUT/root/usr/share/luci/menu.d" \
	"$OUT/root/usr/share/ucode/luci/controller" \
	"$OUT/root/www/luci-static/resources/view/vpnmanager"

CGO_ENABLED=0 GOOS="$GOOS_VALUE" GOARCH="$GOARCH_VALUE" "$GO" build -trimpath -buildvcs=false -o "$OUT/root/usr/sbin/vpnmand" ./cmd/vpnmand
CGO_ENABLED=0 GOOS="$GOOS_VALUE" GOARCH="$GOARCH_VALUE" "$GO" build -trimpath -buildvcs=false -o "$OUT/root/usr/libexec/vpnmanager/vpmtestctl" ./cmd/vpmtestctl
cp files/init.d/vpnmanager "$OUT/root/etc/init.d/vpnmanager"
cp files/usr/share/vpnmanager/defaults/settings.json "$OUT/root/usr/share/vpnmanager/defaults/settings.json"
cp files/lib/upgrade/keep.d/vpnmanager "$OUT/root/lib/upgrade/keep.d/vpnmanager"
cp luci/acl.d/luci-app-vpnmanager.json "$OUT/root/usr/share/rpcd/acl.d/luci-app-vpnmanager.json"
cp luci/menu.d/luci-app-vpnmanager.json "$OUT/root/usr/share/luci/menu.d/luci-app-vpnmanager.json"
cp luci/ucode/controller.uc "$OUT/root/usr/share/ucode/luci/controller/vpnmanager.uc"
cp luci/htdocs/luci-static/resources/view/vpnmanager/overview.js "$OUT/root/www/luci-static/resources/view/vpnmanager/overview.js"
if [ -n "${XRAY_BIN:-}" ]; then
	[ -f "$XRAY_BIN" ] || { echo "XRAY_BIN не найден" >&2; exit 3; }
	cp "$XRAY_BIN" "$OUT/root/usr/bin/xray"
fi

chmod 0755 "$OUT/root/usr/sbin/vpnmand" "$OUT/root/usr/libexec/vpnmanager/vpmtestctl" "$OUT/root/etc/init.d/vpnmanager"
[ -f "$OUT/root/usr/bin/xray" ] && chmod 0755 "$OUT/root/usr/bin/xray"
chmod 0644 "$OUT/root/usr/share/vpnmanager/defaults/settings.json" "$OUT/root/lib/upgrade/keep.d/vpnmanager" \
	"$OUT/root/usr/share/rpcd/acl.d/luci-app-vpnmanager.json" "$OUT/root/usr/share/luci/menu.d/luci-app-vpnmanager.json" \
	"$OUT/root/usr/share/ucode/luci/controller/vpnmanager.uc" "$OUT/root/www/luci-static/resources/view/vpnmanager/overview.js"

{
	printf 'BUILD_ID=%s\n' "$BUILD_ID"
	printf 'VERSION=%s\n' "$VERSION"
	printf 'SOURCE_COMMIT=%s\n' "$SOURCE_COMMIT"
	printf 'BUILT_AT=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
} > "$OUT/BUILD"

: > "$OUT/install-manifest.txt"
find "$OUT/root" -type f -print | sed "s#^$OUT/root##" | LC_ALL=C sort | while IFS= read -r target; do
	rel=${target#/}
	mode=$(stat -c '%a' "$OUT/root/$rel" 2>/dev/null || stat -f '%Lp' "$OUT/root/$rel")
	case "$mode" in
		755|0755) mode=0755 ;;
		*) mode=0644 ;;
	esac
	sha=$(sha256sum "$OUT/root/$rel" | awk '{print $1}')
	printf '%s|%s|0|0|%s|%s\n' "$target" "$mode" "$sha" "$rel" >> "$OUT/install-manifest.txt"
done
LC_ALL=C sort -t'|' -k1,1 "$OUT/install-manifest.txt" -o "$OUT/install-manifest.txt"
echo "Test Build layout готов: $OUT"
