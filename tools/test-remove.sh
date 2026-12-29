#!/bin/sh
# Test Build remover. Совместим с BusyBox ash.
# Обычный режим сохраняет данные; --all удаляет только шесть утверждённых
# корней и payload из действительного manifest.
set -u

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
. "$SCRIPT_DIR/lib/common.sh"

usage() {
	cat <<'EOF'
usage: tools/test-remove.sh [--dry-run] [--all [--confirm-delete-data]] [--help]
  --dry-run              показать план и ничего не менять
  --all                  полная очистка Test Build и данных приложения
  --confirm-delete-data  подтверждение --all без TTY
  --help                 эта справка
EOF
}

DRY=0; ALL=0; CONFIRM=0
while [ "$#" -gt 0 ]; do
	case "$1" in
		--dry-run) DRY=1; shift ;;
		--all) ALL=1; shift ;;
		--confirm-delete-data) CONFIRM=1; shift ;;
		--help) usage; exit 0 ;;
		*) fail 2 "неизвестный аргумент: $1" ;;
	esac
done
[ "$CONFIRM" -eq 0 ] || [ "$ALL" -eq 1 ] || fail 2 "--confirm-delete-data допустим только с --all"

require_root
for cmd in cp mv rm mkdir chmod sha256sum sync awk sed grep sort mktemp find readlink ls cmp; do
	require_cmd "$cmd"
done
is_test_root || require_cmd apk
is_test_root || require_cmd flock
is_test_root || require_cmd pidof

ROOTS="/etc/vpnmanager /etc/vpnmanager-test /tmp/vpnmanager-test /var/log/vpnmanager /tmp/vpnmanager /var/run/vpn-manager"
MANIFEST="$(manifest_path)"
MANIFEST_DIR="$(manifest_dir)"

all_roots_absent() {
	for root in $ROOTS; do
		[ -e "$(p "$root")" ] || [ -L "$(p "$root")" ] && return 1
	done
	return 0
}

if [ ! -e "$MANIFEST" ] && [ ! -L "$MANIFEST" ]; then
	for root in $ROOTS; do
		[ -L "$(p "$root")" ] && fail 4 "корневой путь является symlink: $root"
	done
	if [ "$ALL" -eq 1 ] && all_roots_absent; then
		# Absence of the manifest and selected directories is not proof that
		# owned kernel/firewall resources are absent. Inspect all of them
		# before any crontab change or clean-state report.
		require_no_apk_package
		require_no_rc_autostart
		require_clean_no_manifest_removal_state
		if [ "$DRY" -eq 1 ]; then
			note "dry-run: изменения не выполнялись"
			exit 0
		fi
		# A stale owned cron entry can outlive a lost manifest. --all removes
		# only that exact entry and preserves every unrelated line.
		remove_logrotate_cron
		note "чистое состояние: удалять нечего"
		exit 0
	fi
	fail 6 "manifest Test Build отсутствует: $MANIFEST"
fi
is_regular "$MANIFEST" || fail 6 "manifest не является обычным файлом"
manifest_validate "$MANIFEST"
STATUS=$(manifest_get "$MANIFEST" status)
case "$STATUS" in
	installing) fail 6 "manifest в состоянии installing; сначала завершите установку" ;;
	partial-remove)
		[ "$ALL" -eq 1 ] || fail 8 "manifest partial-remove: сохранённые файлы требуют решения владельца"
		;;
esac

require_no_apk_package
require_no_rc_autostart

# Проверка корней до любых удалений.
for root in $ROOTS; do
	target="$(p "$root")"
	if [ -e "$target" ] || [ -L "$target" ]; then
		[ -L "$target" ] && fail 4 "корневой путь является symlink: $root"
		[ -d "$target" ] || fail 4 "корневой путь не каталог: $root"
		# Ownership is verified before any deletion. `stat` is absent on the
		# target firmware, so the uid comes from the platform-native BusyBox
		# `ls -n` fallback in common.sh; an unreadable owner is a refusal, never
		# an implicit pass.
		root_uid=$(managed_root_uid "$root") || fail 4 "cannot resolve the owner of managed root: $root"
		[ "$root_uid" = "0" ] || fail 4 "managed root is not owned by uid 0: $root (uid $root_uid)"
	fi
done

WORK="$(mktemp -d "${TMPDIR:-/tmp}/vpm-remove.XXXXXX")" || fail 3 "mktemp недоступен"
cleanup() { rm -rf "$WORK"; }
trap cleanup EXIT HUP INT TERM
: > "$WORK/plan.txt"
: > "$WORK/payload.txt"
: > "$WORK/preserved.txt"
: > "$WORK/orphans.txt"

helper="$(helper_path)"
[ -x "$helper" ] || fail 6 "helper manifest недоступен"
"$helper" files "$MANIFEST" > "$WORK/manifest-files.txt" || fail 6 "не удалось прочитать manifest"
"$helper" dirs "$MANIFEST" > "$WORK/created-dirs.txt" || fail 6 "не удалось прочитать created_dirs"

is_under_root() {
	case "$1" in
		/etc/vpnmanager/*|/etc/vpnmanager-test/*|/tmp/vpnmanager-test/*|/var/log/vpnmanager/*|/tmp/vpnmanager/*|/var/run/vpn-manager/*) return 0 ;;
	esac
	return 1
}

# Payload: проверка типа, ownership и SHA до первого удаления.
while IFS='|' read -r path mode uid gid sha source state; do
	safe_abs_path "$path" || fail 6 "недопустимый путь в manifest: $path"
	# Удаление не доверяет путям манифеста: пара source/target обязана
	# совпасть с разрешённой раскладкой Test Build.
	expected_target=$(testbuild_target_for "$source") || fail 6 "manifest: source вне allowlist: $source"
	[ "$path" = "$expected_target" ] || fail 6 "manifest: цель вне allowlist: $path"
	# Symlink в любом существующем родительском каталоге цели запрещён до
	# первого удаления: иначе rm -f прошёл бы по ссылке в чужой каталог.
	testbuild_parents_safe "$path" || fail 4 "symlink в родительском каталоге цели: $path"
	target="$(p "$path")"
	if [ ! -e "$target" ] && [ ! -L "$target" ]; then
		printf '%s\n' "$path" >> "$WORK/payload.txt"
		continue
	fi
	[ -L "$target" ] && fail 4 "payload-путь является symlink: $path"
	[ -f "$target" ] || fail 4 "payload-путь не является обычным файлом: $path"
	require_not_apk_owned "$target"
	actual=$(sha256_file "$target")
	if [ "$actual" = "$sha" ]; then
		printf '%s|delete\n' "$path" >> "$WORK/payload.txt"
	elif [ "$ALL" -eq 1 ]; then
		printf '%s|delete-changed\n' "$path" >> "$WORK/payload.txt"
	else
		printf '%s|preserve\n' "$path" >> "$WORK/payload.txt"
		printf '%s\n' "$path" >> "$WORK/preserved.txt"
	fi
done < "$WORK/manifest-files.txt"

if [ "$ALL" -eq 1 ]; then
	for root in $ROOTS; do
		target="$(p "$root")"
		[ -e "$target" ] || [ -L "$target" ] || continue
		printf '%s\n' "$root" >> "$WORK/plan.txt"
		find "$target" -depth -print | while IFS= read -r item; do
			[ "$item" = "$target" ] && continue
			rel=${item#"$target"/}
			printf '%s/%s\n' "$root" "$rel" >> "$WORK/plan.txt"
		done
	done
	# Проверка APK ownership всех данных внутри корней.
	while IFS= read -r item; do
		apk_owner "$(p "$item")"
		rc=$?
		[ "$rc" -eq 1 ] || fail 4 "APK ownership внутри управляемого корня: $item"
	done < "$WORK/plan.txt"
fi

# Проверка init-файла перед его исполнением.
init_line=$(awk -F'|' '$1 == "/etc/init.d/vpnmanager" {print; exit}' "$WORK/manifest-files.txt")
init="$(p /etc/init.d/vpnmanager)"
if [ -n "$init_line" ] && [ -e "$init" ]; then
	old_sha=$(printf '%s\n' "$init_line" | cut -d'|' -f5)
	[ "$(sha256_file "$init")" = "$old_sha" ] || fail 4 "Test Build init изменён; остановка через него запрещена"
fi

orphan_state_check

note "Режим: $([ "$ALL" -eq 1 ] && echo 'ПОЛНАЯ ОЧИСТКА' || echo 'обычное удаление')"
if [ "$ALL" -eq 1 ]; then
	note "Будут удалены корни и всё их содержимое:"
	for root in $ROOTS; do
		[ -e "$(p "$root")" ] || [ -L "$(p "$root")" ] || continue
		note "  $root/"
	done
	if [ "$DRY" -eq 1 ]; then
		while IFS= read -r item; do note "  $item"; done < "$WORK/plan.txt"
	fi
else
	note "Данные /etc/vpnmanager/ сохраняются."
fi
while IFS='|' read -r path action; do
	[ -n "$path" ] || continue
	note "  payload $action: $path"
done < "$WORK/payload.txt"

if [ "$DRY" -eq 1 ]; then
	note "dry-run: изменения не выполнялись"
	exit 0
fi

if [ "$ALL" -eq 1 ]; then
	note "ВНИМАНИЕ: /etc/vpnmanager/ будет удалён полностью, включая настройки,"
	note "подписки, профили, устройства, audit, backup и конфигурацию Xray."
	note "Изменённые файлы Test Build из manifest также будут удалены. Это необратимо."
	if [ "$CONFIRM" -eq 0 ]; then
		[ -t 0 ] || fail 7 "--all без TTY требует --confirm-delete-data"
		printf 'Введите фразу DELETE /etc/vpnmanager: '
		IFS= read -r answer || fail 7 "подтверждение не получено"
		[ "$answer" = "DELETE /etc/vpnmanager" ] || fail 7 "неверная фраза подтверждения"
	fi
fi

stop_test_service
orphan_state_check
verify_no_policy_residuals
policy_state=$?
[ "$policy_state" -eq 0 ] || fail 8 "owned Policy Manager resources remain or cannot be inspected after the service stop; removal refuses without broad cleanup"

if [ "$ALL" -eq 1 ]; then
	# Родители payload могли измениться, пока сервис останавливался: до смены
	# статуса и до первого удаления все цели плана проверяются заново. Это
	# дополнение к проверке непосредственно перед каждым rm -f ниже.
	while IFS='|' read -r path _action; do
		[ -n "$path" ] || continue
		testbuild_parents_safe "$path" || fail 4 "symlink в родительском каталоге цели: $path"
	done < "$WORK/payload.txt"
	"$helper" set-status "$MANIFEST" removing || fail 8 "не записан статус removing"
	# 1. Данные приложения.
	remove_tree "$(p /etc/vpnmanager)" || printf '%s\n' /etc/vpnmanager >> "$WORK/orphans.txt"
	# 2. Логи, staging, runtime, locks.
	for root in /var/log/vpnmanager /tmp/vpnmanager-test /tmp/vpnmanager /var/run/vpn-manager; do
		remove_tree "$(p "$root")" || printf '%s\n' "$root" >> "$WORK/orphans.txt"
	done
	# 3. Payload вне корней.
	while IFS='|' read -r path action; do
		is_under_root "$path" && continue
		# Повторная проверка непосредственно перед удалением: родитель мог
		# стать symlink после предпроверки.
		testbuild_parents_safe "$path" || fail 4 "symlink в родительском каталоге цели: $path"
		target="$(p "$path")"
		[ -e "$target" ] || [ -L "$target" ] || continue
		[ -L "$target" ] && fail 4 "payload-путь стал symlink: $path"
		require_not_apk_owned "$target"
		rm -f "$target" || printf '%s\n' "$path" >> "$WORK/orphans.txt"
	done < "$WORK/payload.txt"
	# 4. Firewall admission include effect: remove the owned file first
	# (done in step 3), then reload the native firewall and verify the
	# owned admission rule is gone. Unrelated firewall state is untouched.
	if [ -e "$(p /usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft)" ]; then
		printf '%s\n' '/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft' >> "$WORK/orphans.txt"
	fi
	if ! reload_firewall; then
		"$helper" set-status "$MANIFEST" partial-remove || true
		note "остаток: native firewall reload failed after include removal"
		fail 8 "native firewall reload failed; owned admission effect may remain"
	fi
	fw4_admission_loaded
	admission_state=$?
	case "$admission_state" in
		0)
			"$helper" set-status "$MANIFEST" partial-remove || true
			note "остаток: owned fw4 admission rule is still loaded"
			fail 8 "owned fw4 admission rule remains after reload"
			;;
		1) ;;
		*)
			"$helper" set-status "$MANIFEST" partial-remove || true
			note "состояние неизвестно: не удалось проверить owned fw4 admission rule"
			fail 8 "cannot inspect the owned fw4 admission rule; admission state is unknown"
			;;
	esac
	# 5. Manifest последним.
	[ -s "$WORK/orphans.txt" ] && {
		"$helper" set-status "$MANIFEST" partial-remove || true
		while IFS= read -r x; do note "  остаток: $x"; done < "$WORK/orphans.txt"
		fail 8 "полная очистка не завершена"
	}
	# Удалить только пустые каталоги, созданные установщиком; системные
	# родительские каталоги не трогаются.
	sort -r "$WORK/created-dirs.txt" | while IFS= read -r d; do
		case "$d" in
			/etc|/usr|/lib|/var|/tmp) continue ;;
		esac
		rmdir "$(p "$d")" 2>/dev/null || true
	done
	remove_logrotate_cron
	rm -f "$MANIFEST" || fail 8 "не удалён manifest"
	remove_tree "$MANIFEST_DIR" || true
	remove_tree "$(staging_dir)" || true
	sync
	for root in $ROOTS; do
		if [ -e "$(p "$root")" ] || [ -L "$(p "$root")" ]; then
			fail 8 "после полной очистки остался корень: $root"
		fi
	done
	note "полная очистка Test Build и данных завершена"
	exit 0
fi

# Обычное удаление: только payload с совпадающим SHA.
while IFS='|' read -r path action; do
	[ "$action" = "delete" ] || continue
	# Повторная проверка непосредственно перед удалением.
	testbuild_parents_safe "$path" || fail 4 "symlink в родительском каталоге цели: $path"
	rm -f "$(p "$path")" || fail 8 "не удалён payload: $path"
done < "$WORK/payload.txt"
# Unowned rc.d links were refused in the preflight and are never deleted.
if ! reload_firewall; then
	"$helper" set-status "$MANIFEST" partial-remove || true
	fail 8 "native firewall reload failed; owned admission effect may remain"
fi
fw4_admission_loaded
admission_state=$?
case "$admission_state" in
	0)
		"$helper" set-status "$MANIFEST" partial-remove || true
		fail 8 "owned fw4 admission rule remains after reload"
		;;
	1) ;;
	*)
		"$helper" set-status "$MANIFEST" partial-remove || true
		note "состояние неизвестно: не удалось проверить owned fw4 admission rule"
		fail 8 "cannot inspect the owned fw4 admission rule; admission state is unknown"
		;;
esac
if [ -s "$WORK/preserved.txt" ]; then
	while IFS= read -r path; do
		"$helper" set-file-state "$MANIFEST" "$path" preserved || true
		note "сохранён изменённый файл: $path"
	done < "$WORK/preserved.txt"
	"$helper" set-status "$MANIFEST" partial-remove || true
	note "manifest сохранён: изменённые файлы требуют решения владельца"
	fail 8 "обычное удаление частично; данные не тронуты"
fi
remove_logrotate_cron
rm -f "$MANIFEST" || fail 8 "не удалён manifest"
remove_tree "$MANIFEST_DIR" || true
remove_tree "$(staging_dir)" || true
sync
note "Test Build удалена; /etc/vpnmanager/, логи и runtime сохранены"
note "payload keep.d удалён: sysupgrade больше не защищает данные без APK/Test Build"
exit 0
