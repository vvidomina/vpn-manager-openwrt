#!/bin/sh
# Сборка Test Build layout: build/test/{BUILD,install-manifest.txt,root/}.
# Не является APK и не устанавливает файлы на устройство.
set -eu

ROOT_DIR=$(CDPATH= cd -P -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT_DIR"
GO="${GO:-go}"
VERSION="${VERSION:-0.2.0-lifecycle}"
GOOS_VALUE="${GOOS:-linux}"
GOARCH_VALUE="${GOARCH:-arm64}"
SOURCE_COMMIT=$(git rev-parse HEAD 2>/dev/null || printf '0000000000000000000000000000000000000000')
BUILD_ID="${BUILD_ID:-$(date -u +%Y%m%dT%H%M%SZ)-$(printf '%s' "$SOURCE_COMMIT" | cut -c1-7)}"

die_out() { printf 'OUT: %s\n' "$*" >&2; exit 9; }

# OUT приходит из окружения, а каталог вывода — единственное, что скрипт удаляет
# рекурсивно. До любого удаления путь проверяется целиком:
#   1) лексическая нормализация ('' , '.', '..') без обращения к ФС;
#   2) физический путь ближайшего существующего предка: symlink раскрывается,
#      поэтому ссылка не уводит удаление в чужой каталог;
#   3) отказ на любом symlink-компоненте пути;
#   4) строгая граница разрешённой области сборки (не сама область, не её предок);
#   5) проверка файлового объекта: каталог вывода обязан быть реальным каталогом,
#      а не symlink, не файлом и не точкой монтирования области.
# Любая неоднозначность — отказ (exit 9) до первого удаления.
resolve_out() {
	if [ "${OUT+x}" = x ]; then out_raw="$OUT"; else out_raw=build/test; fi
	[ -n "$out_raw" ] || die_out "пустой путь недопустим"
	case "$out_raw" in
		*'
'*) die_out "перевод строки в пути недопустим" ;;
		*'*'* | *'?'* | *'['* | *']'*)
			die_out "glob-метасимволы в пути недопустимы: $out_raw" ;;
	esac
	while [ "${out_raw%/}" != "$out_raw" ]; do out_raw=${out_raw%/}; done
	[ -n "$out_raw" ] || die_out "путь указывает на корень: ${OUT:-}"

	case "$out_raw" in
		/*) out_logical="$out_raw" ;;
		*) out_logical="$ROOT_DIR/$out_raw" ;;
	esac
	out_norm=""
	old_ifs=$IFS
	IFS='/'
	# Разбор обязан быть лексическим: без set -f значение с метасимволом
	# раскрылось бы в имена файлов и путь перестал бы быть детерминированным.
	set -f
	for out_comp in $out_logical; do
		case "$out_comp" in
			'' | .) continue ;;
			..) out_norm=${out_norm%/*}; continue ;;
		esac
		out_norm="$out_norm/$out_comp"
	done
	set +f
	IFS=$old_ifs
	out_norm=${out_norm:-/}
	[ "$out_norm" = "/" ] && die_out "путь указывает на корень"

	out_base=${out_norm##*/}
	out_parent=${out_norm%/*}
	[ -n "$out_parent" ] || out_parent=/
	case "$out_base" in
		'' | . | ..) die_out "недопустимое имя каталога: $out_norm" ;;
	esac

	# Ближайший существующий предок: он есть, поэтому физический путь известен
	# без создания каталогов. Отказ не должен ничего создавать на диске.
	out_probe=$out_parent
	out_rest=""
	while [ ! -d "$out_probe" ]; do
		[ "$out_probe" = "/" ] && break
		out_rest="/${out_probe##*/}$out_rest"
		out_probe=${out_probe%/*}
		[ -n "$out_probe" ] || out_probe=/
	done
	out_probe_phys=$(CDPATH= cd -P -- "$out_probe" && pwd) || die_out "не разрешён путь: $out_probe"
	OUT_ABS="$out_probe_phys$out_rest/$out_base"
	[ "$OUT_ABS" = "/" ] && die_out "путь указывает на корень"

	[ -L "$OUT_ABS" ] && die_out "symlink в пути вывода: $OUT_ABS"
	out_walk=$OUT_ABS
	while [ "$out_walk" != "/" ]; do
		out_walk=${out_walk%/*}
		[ -n "$out_walk" ] || out_walk=/
		[ -L "$out_walk" ] && die_out "symlink в пути вывода: $out_walk"
	done

	# Область сборки: каталог репозитория build/ либо выделенный каталог во
	# временной ФС (нужен, когда репозиторий лежит на 9p без unix-прав).
	out_area_allowed=0
	OUT_AREA=""
	for out_area in "$ROOT_DIR/build" "${TMPDIR:-/tmp}/vpm-testbuild"; do
		area_phys=""
		if [ -L "$out_area" ]; then
			die_out "каталог сборки является symlink: $out_area"
		elif [ -d "$out_area" ]; then
			area_phys=$(CDPATH= cd -P -- "$out_area" && pwd) || continue
		elif [ ! -e "$out_area" ]; then
			area_parent=${out_area%/*}
			area_name=${out_area##*/}
			[ -d "$area_parent" ] || continue
			area_phys="$(CDPATH= cd -P -- "$area_parent" && pwd)/$area_name"
		fi
		[ -n "$area_phys" ] || continue
		[ "$OUT_ABS" = "$area_phys" ] && continue
		case "$OUT_ABS" in
			"$area_phys"/*) out_area_allowed=1; OUT_AREA="$area_phys" ;;
		esac
	done
	[ "$out_area_allowed" -eq 1 ] || die_out "путь вне разрешённой области сборки: $OUT_ABS (допустимо: $ROOT_DIR/build/<name> или ${TMPDIR:-/tmp}/vpm-testbuild/<name>; не сам каталог и не его предок)"
	return 0
}

resolve_out
OUT="$OUT_ABS"

command -v "$GO" >/dev/null 2>&1 || { echo "go не найден" >&2; exit 3; }
command -v sha256sum >/dev/null 2>&1 || { echo "sha256sum не найден" >&2; exit 3; }
command -v od >/dev/null 2>&1 || { echo "od не найден" >&2; exit 3; }

# Xray is a mandatory package artifact, pinned to Xray v26.11.9 commit
# 676eaf66f8f05d4d558ee7a74b4736623d3feeb9. Validate the supplied binary before
# the output directory is deleted: unset, missing, non-executable, non-ELF,
# wrong-architecture and non-pinned (including host-test stub) binaries are hard
# failures. No host-side stub can enter the production package path.
XRAY_TARGET=""
XRAY_MACHINE=""
case "$GOOS_VALUE:$GOARCH_VALUE" in
	linux:arm64) XRAY_TARGET=openwrt-arm64; XRAY_MACHINE=b700 ;;
	linux:amd64) XRAY_TARGET=wsl2-amd64; XRAY_MACHINE=3e00 ;;
	*) echo "unsupported target for pinned Xray binary: $GOOS_VALUE/$GOARCH_VALUE" >&2; exit 3 ;;
esac
[ -n "${XRAY_BIN:-}" ] || { echo "XRAY_BIN is required: the pinned Xray v26.11.9 binary is a mandatory package artifact" >&2; exit 3; }
[ -f "$XRAY_BIN" ] || { echo "XRAY_BIN is not a regular file: $XRAY_BIN" >&2; exit 3; }
[ -r "$XRAY_BIN" ] || { echo "XRAY_BIN is not readable: $XRAY_BIN" >&2; exit 3; }
[ -x "$XRAY_BIN" ] || { echo "XRAY_BIN is not executable: $XRAY_BIN" >&2; exit 3; }
xray_hdr=$(od -An -tx1 -N20 "$XRAY_BIN" | tr -d ' \n')
case "$xray_hdr" in
	7f454c460201*) ;;
	*) echo "XRAY_BIN is not a 64-bit little-endian ELF binary: $XRAY_BIN" >&2; exit 3 ;;
esac
xray_etype=$(od -An -tx1 -j16 -N2 "$XRAY_BIN" | tr -d ' \n')
case "$xray_etype" in
	0200|0300) ;;
	*) echo "XRAY_BIN has an unsupported ELF type ($xray_etype): $XRAY_BIN" >&2; exit 3 ;;
esac
xray_machine=$(od -An -tx1 -j18 -N2 "$XRAY_BIN" | tr -d ' \n')
[ "$xray_machine" = "$XRAY_MACHINE" ] || {
	echo "XRAY_BIN architecture (e_machine=$xray_machine) does not match $GOOS_VALUE/$GOARCH_VALUE (expected $XRAY_MACHINE)" >&2
	exit 3
}
manifest_line=$(grep -n "\"id\": \"$XRAY_TARGET\"" tools/xray/manifest.json 2>/dev/null | head -1 | cut -d: -f1)
[ -n "$manifest_line" ] || { echo "pinned Xray manifest has no target $XRAY_TARGET" >&2; exit 3; }
expected_sha=$(sed -n "${manifest_line},$((manifest_line + 20))p" tools/xray/manifest.json | sed -n 's/^[[:space:]]*"sha256": "\([0-9a-f]\{64\}\)".*/\1/p' | head -1)
[ -n "$expected_sha" ] || { echo "pinned Xray manifest has no sha256 for $XRAY_TARGET" >&2; exit 3; }
actual_sha=$(sha256sum "$XRAY_BIN" | awk '{print $1}')
if [ "$actual_sha" != "$expected_sha" ]; then
	echo "XRAY_BIN sha256 $actual_sha does not match pinned Xray v26.11.9 target $XRAY_TARGET (expected $expected_sha); stubs and unprefixed builds are rejected" >&2
	exit 3
fi

# Удаляется ровно проверенный каталог: реальный каталог, не symlink, строго
# внутри области сборки. Граница перепроверяется непосредственно перед удалением.
if [ -e "$OUT" ] || [ -L "$OUT" ]; then
	[ -L "$OUT" ] && die_out "каталог вывода является symlink: $OUT"
	[ -d "$OUT" ] || die_out "каталог вывода не является каталогом: $OUT"
	[ "$OUT" = "$OUT_AREA" ] && die_out "каталог вывода совпадает с областью сборки: $OUT"
	case "$OUT" in
		"$OUT_AREA"/*) ;;
		*) die_out "каталог вывода вне области сборки: $OUT" ;;
	esac
	rm -rf -- "$OUT"
fi
mkdir -p -- "$OUT/root/usr/sbin" "$OUT/root/usr/bin" "$OUT/root/usr/libexec/vpnmanager" "$OUT/root/etc/init.d" \
	"$OUT/root/etc/logrotate.d" \
	"$OUT/root/usr/share/vpnmanager/defaults" "$OUT/root/lib/upgrade/keep.d" \
	"$OUT/root/usr/share/rpcd/acl.d" "$OUT/root/usr/share/luci/menu.d" \
	"$OUT/root/www/luci-static/resources/view/vpnmanager"

LD_FLAGS="-s -w"
CGO_ENABLED=0 GOOS="$GOOS_VALUE" GOARCH="$GOARCH_VALUE" "$GO" build -trimpath -buildvcs=false \
	-ldflags "$LD_FLAGS -X main.Version=${VERSION}" -o "$OUT/root/usr/sbin/vpnmand" ./cmd/vpnmand
CGO_ENABLED=0 GOOS="$GOOS_VALUE" GOARCH="$GOARCH_VALUE" "$GO" build -trimpath -buildvcs=false \
	-ldflags "$LD_FLAGS" -o "$OUT/root/usr/libexec/vpnmanager/vpmtestctl" ./cmd/vpmtestctl
cp files/init.d/vpnmanager "$OUT/root/etc/init.d/vpnmanager"
cp files/usr/share/vpnmanager/defaults/settings.json "$OUT/root/usr/share/vpnmanager/defaults/settings.json"
cp files/lib/upgrade/keep.d/vpnmanager "$OUT/root/lib/upgrade/keep.d/vpnmanager"
cp files/etc/logrotate.d/vpnmanager "$OUT/root/etc/logrotate.d/vpnmanager"
mkdir -p "$OUT/root/usr/share/nftables.d/chain-pre/input"
cp files/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft "$OUT/root/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft"
cp luci/acl.d/luci-app-vpnmanager.json "$OUT/root/usr/share/rpcd/acl.d/luci-app-vpnmanager.json"
cp luci/menu.d/luci-app-vpnmanager.json "$OUT/root/usr/share/luci/menu.d/luci-app-vpnmanager.json"
# LuCI pages. The menu model resolves each entry to a view file below
# /www/luci-static/resources/view/vpnmanager/; there is no ucode controller.
cp luci/htdocs/luci-static/resources/view/vpnmanager/overview.js "$OUT/root/www/luci-static/resources/view/vpnmanager/overview.js"
cp luci/htdocs/luci-static/resources/view/vpnmanager/profiles.js "$OUT/root/www/luci-static/resources/view/vpnmanager/profiles.js"
cp luci/htdocs/luci-static/resources/view/vpnmanager/subscriptions.js "$OUT/root/www/luci-static/resources/view/vpnmanager/subscriptions.js"
cp luci/htdocs/luci-static/resources/view/vpnmanager/server.js "$OUT/root/www/luci-static/resources/view/vpnmanager/server.js"
cp luci/htdocs/luci-static/resources/view/vpnmanager/devices.js "$OUT/root/www/luci-static/resources/view/vpnmanager/devices.js"
cp luci/htdocs/luci-static/resources/view/vpnmanager/logs.js "$OUT/root/www/luci-static/resources/view/vpnmanager/logs.js"
cp luci/htdocs/luci-static/resources/view/vpnmanager/datetime.js "$OUT/root/www/luci-static/resources/view/vpnmanager/datetime.js"
cp "$XRAY_BIN" "$OUT/root/usr/bin/xray"

chmod 0755 "$OUT/root/usr/sbin/vpnmand" "$OUT/root/usr/libexec/vpnmanager/vpmtestctl" "$OUT/root/etc/init.d/vpnmanager" "$OUT/root/usr/bin/xray"
chmod 0644 "$OUT/root/etc/logrotate.d/vpnmanager" "$OUT/root/usr/share/vpnmanager/defaults/settings.json" "$OUT/root/lib/upgrade/keep.d/vpnmanager" \
	"$OUT/root/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft" \
	"$OUT/root/usr/share/rpcd/acl.d/luci-app-vpnmanager.json" "$OUT/root/usr/share/luci/menu.d/luci-app-vpnmanager.json" \
	"$OUT/root/www/luci-static/resources/view/vpnmanager/overview.js" \
	"$OUT/root/www/luci-static/resources/view/vpnmanager/profiles.js" \
	"$OUT/root/www/luci-static/resources/view/vpnmanager/subscriptions.js" \
	"$OUT/root/www/luci-static/resources/view/vpnmanager/server.js" \
	"$OUT/root/www/luci-static/resources/view/vpnmanager/devices.js" \
	"$OUT/root/www/luci-static/resources/view/vpnmanager/logs.js" \
	"$OUT/root/www/luci-static/resources/view/vpnmanager/datetime.js"

# A payload file that carries CR is not installable: the init script and the
# APK hooks are executed by sh, and a CRLF shebang fails. The repository stores
# these files with LF (.gitattributes); a Windows checkout that still has CRLF
# is refused instead of producing a silently broken layout.
# Only text files are checked: a compiled Go binary contains 0x0D bytes.
cr_files=$(LC_ALL=C grep -rIl "$(printf '\r')" "$OUT/root" 2>/dev/null || true)
if [ -n "$cr_files" ]; then
	echo "payload contains CR line endings; convert these files to LF:" >&2
	printf '%s\n' "$cr_files" >&2
	exit 8
fi

# Test Build не должен содержать symlink: установщик ставит только обычные файлы.
if [ -n "$(find "$OUT/root" -type l -print -quit)" ]; then
	echo "Test Build содержит symlink" >&2
	exit 6
fi

# Файловая система без unix-прав (например 9p /mnt/c в WSL2) делает chmod no-op:
# манифест записал бы ложные режимы. Такой layout не является Test Build.
for check in usr/sbin/vpnmand usr/libexec/vpnmanager/vpmtestctl etc/init.d/vpnmanager usr/bin/xray; do
	mode=$(stat -c '%a' "$OUT/root/$check" 2>/dev/null || stat -f '%Lp' "$OUT/root/$check")
	[ "$mode" = "755" ] || {
		echo "cannot record unix permissions for $check (mode $mode): build the Test Build on a Linux filesystem, e.g. OUT=\$TMPDIR/vpm-testbuild/test" >&2
		exit 8
	}
done

{
	printf 'BUILD_ID=%s\n' "$BUILD_ID"
	printf 'VERSION=%s\n' "$VERSION"
	printf 'SOURCE_COMMIT=%s\n' "$SOURCE_COMMIT"
	printf 'GOOS=%s\n' "$GOOS_VALUE"
	printf 'GOARCH=%s\n' "$GOARCH_VALUE"
	printf 'CGO_ENABLED=0\n'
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

# Манифест обязан совпадать с фактическим содержимым root/ — ни больше, ни меньше.
actual=$(find "$OUT/root" -type f -print | sed "s#^$OUT/root##" | LC_ALL=C sort)
listed=$(cut -d'|' -f1 "$OUT/install-manifest.txt" | LC_ALL=C sort)
if [ "$actual" != "$listed" ]; then
	echo "install-manifest.txt расходится с root/" >&2
	exit 7
fi

echo "Test Build layout готов: $OUT"
size=$(wc -c < "$OUT/root/usr/bin/xray" | tr -d ' ')
sha=$(sha256sum "$OUT/root/usr/bin/xray" | awk '{print $1}')
echo "xray: ${size} bytes sha256 ${sha}"
