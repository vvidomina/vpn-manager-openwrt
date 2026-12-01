# №72. Реализация lifecycle VPN Manager

Дата: 01.12.2026. Ветка: `task-72-lifecycle-implementation`.
База: `main` = `e65f29c0543571dde421afe1c01ada2695a8723c` (merge №71).
Реализация №72 в `main` не мержилась.

## 1. Что реализовано

| Требование | Реализация | Статус |
|---|---|---|
| Утверждённые пути | `/etc/vpnmanager`, `/tmp/vpnmanager`, `/var/log/vpnmanager`, `/var/run/vpn-manager`; централизовано в `internal/paths` | PASS |
| Storage — единственный создатель `settings.json` | `EnsureRoot`/`EnsureSettings`: каталог `0700`, файл `0600 root:root`, только из defaults, без перезаписи; повреждённый JSON не заменяется | PASS в тестах |
| init.d/procd, один `vpnmand` | `files/init.d/vpnmanager`: `USE_PROCD=1`, `term_timeout 20`, runtime/log/lock, reload по SHA settings; отдельного procd для Xray нет | PASS синтаксис/ревью; procd на роутере не проверен |
| Xray process ownership | `internal/xray`: non-blocking `flock`, lock/PID, start/stop/status, Linux `Pdeathsig`/`Setpgid`, Windows fallback; `Enabled=false` при `intent=disabled` | PASS unit; реальный Xray не проверен |
| Test Build install | `tools/test-install.sh`: manifest, ownership, hash, mode, dry-run, повторная установка, recovery | PASS |
| Test Build remove | `tools/test-remove.sh`: обычное удаление сохраняет данные; изменённые payload-файлы → `preserved`, exit 8; `--all` после подтверждения | PASS |
| `--all` рекурсивно | Ровно шесть корней, `find -depth`, удаление неизвестных вложенных файлов, без symlink-follow | PASS |
| Подтверждение | Интерактивно точная фраза `DELETE /etc/vpnmanager`; неинтерактивно `--confirm-delete-data`; иначе exit 7 | PASS |
| Строгий manifest | `internal/testmanifest` + `cmd/vpmtestctl`: схема, дубликаты JSON-ключей, абсолютные пути, SHA, режимы; без `eval`/Python/jq | PASS |
| APK ownership fail-closed | `packaging/vpnmanager`: `CONFLICTS:=xray-core`; для SDK без apk-backport `postinst` делает `apk info -e xray-core` и отказывает | PARTIAL |
| Test Build manifest | v1, атомарная запись, статусы `installing/installed/partial-remove` | PASS |
| APK lifecycle | Пакет собран в SDK; hooks `postinst`/`prerm`; payload без данных и test helper | PARTIAL |
| `sysupgrade` keep.d | `files/lib/upgrade/keep.d/vpnmanager` | PASS файл; sysupgrade не запускался |
| Логи | stderr + `/var/log/vpnmanager`; без собственного log daemon | PASS |
| W-15/logrotate | Не поставляется; W-15 не закрыт | BLOCKED |

## 2. Ключевые решения OQ-71

- OQ-71-13: `settings.json` создаёт Storage, не init. Init создаёт только runtime/log/lock.
- OQ-71-01: обычное удаление удаляет только payload с совпадающим SHA; изменённые файлы сохраняются.
- OQ-71-02: `--all` — специальная необратимая операция; удаляет всё содержимое шести корней после подтверждения.
- OQ-71-03: manifest строгий, helper на Go; shell не парсит JSON.
- OQ-71-04: `flock` non-blocking; занятый lock — отказ, не ожидание.
- OQ-71-05: APK ownership проверяется до изменений; при неопределённости — fail-closed.
- OQ-71-06…12: не выбран Full/Minimal Xray; нет `/etc/config/vpnmanager`, `/var/lib/vpnmanager`, отдельного procd Xray, DNS Manager и log daemon.

## 3. Изменённые файлы

Новые: `internal/paths/paths.go`, `internal/storage/owner_{unix,windows}.go`, `internal/storage/rootcheck_{unix,windows}.go`, `internal/xray/{process,process_linux,process_other,process_windows,lock_unix,lock_windows}.go`, `internal/testmanifest/`, `cmd/vpmtestctl/`, `files/usr/share/vpnmanager/defaults/settings.json`, `files/lib/upgrade/keep.d/vpnmanager`, `tools/lib/common.sh`, `tools/test-install.sh`, `tools/test-remove.sh`, `tools/build-test.sh`, `tools/test-lifecycle.sh`, `packaging/vpnmanager/`.

Изменены: `cmd/vpnmand/main.go` и тесты, `internal/storage/storage.go` и тесты, `files/init.d/vpnmanager`, документация №71/№52/`AGENTS.md`/`00-README.md`.

Удалён: `files/vpnmanager.config` (UCI-файл не используется).

## 4. Выполненные проверки

Все команды — на ветке `task-72-lifecycle-implementation`; точные SHA ниже.

| Проверка | Результат |
|---|---|
| Windows: `go test ./...` | PASS, exit 0 |
| Windows: `go vet ./...` | PASS, exit 0 |
| Windows: `gofmt -l` по изменённым пакетам | PASS, пусто |
| Windows: `sh -n` для `tools/*.sh`, `files/init.d/vpnmanager` | PASS |
| Windows: `tools/test-lifecycle.sh` | PASS 23/23 (symlink пропущен файловой системой) |
| WSL Linux: `go test ./...` | PASS, все пакеты |
| WSL Linux: `go vet ./...` | PASS |
| WSL Linux: `tools/test-lifecycle.sh` | PASS 25/25, включая symlink root и target preservation |
| WSL: `tools/build-test.sh` | PASS; `build/test` содержит init `0755`, `vpnmand` ARM64 `0755`, `vpmtestctl` ARM64 `0755` |
| WSL: install из реального `build/test` в `/tmp/vpm-real-layout` | PASS: dry-run, install и remove; `/etc/vpnmanager` не создан |
| WSL: `vpnmand` с defaults | PASS: создан `settings.json` `0600`, SHA совпал с defaults, SIGTERM завершил процесс |
| WSL SDK: `make package/vpnmanager/compile` | PASS, `vpnmanager-0.2.0-r1.apk` |
| APK `apk adbdump` | `depends: libc`, payload содержит init/defaults/keep.d/LuCI; нет `settings.json`, runtime, логов и `vpmtestctl` |
| APK extract | PASS, 9 извлечённых файлов, helper отсутствует, данных `/etc/vpnmanager` нет |

`tools/test-lifecycle.sh` проверяет dry-run, установку, повторную установку, changed payload/exit 8, отказ `--all` без подтверждения/exit 7, `--all --dry-run`, подтверждённый `--all`, повторный no-op, удаление новых вложенных файлов в шести корнях и отказ при symlink-корне с сохранением target.

## 5. APK/SDK и ограничения

Сборка выполнялась в `openwrt-sdk-25.12.6-mediatek-filogic_gcc-14.3.0_musl` для `aarch64_cortex-a53`. Пакет собран, но это **не** проверка на роутере.

Важное ограничение: SDK 25.12.6 не содержит backport OpenWrt `CONFLICTS` → apk dependency (PR #26255). В APK metadata остаётся только `depends: libc`, поэтому native resolver conflict с `xray-core` на этом SDK не подтверждён. Попытка `DEPENDS:=!xray-core` ломает Kconfig и отменена. В `postinst` добавлена fail-closed проверка `apk info -e xray-core`; при установленном внешнем пакете установка завершается ошибкой. Это не заменяет native conflict и требует проверки на целевом APK.

Не проверены и не объявляются PASS:

- установка/удаление/upgrade APK и hooks на реальном OpenWrt 25.12.6;
- procd `term_timeout`, respawn, reload и завершение на роутере;
- настоящий `xray-core`/Xray runtime, ownership и kill;
- `sysupgrade` и сохранение `/etc/vpnmanager` через keep.d;
- W-15/logrotate (намеренно не поставлен);
- AX3000T и реальные `/etc`, `/var`, `/tmp`;
- shellcheck (не установлен); вместо него `sh -n` и исполнение harness.

## 6. Коммиты

- `c26512e` — lifecycle paths, Storage, init, Xray manager, Test Build, manifest, tests.
- `ccae5b3` — non-root storage tests и symlink-root refusal.
- `5597853` — APK packaging skeleton.
- `c0e2062` — staging payload вне package metadata.
- `f061589` — отклонённая попытка `DEPENDS:=!xray-core`; заменена в `a545f6b`.
- `a545f6b` — fail-closed xray-core check и исключение `vpmtestctl` из APK.
- Отчёт №72 — следующий commit этой ветки.

Ветка запушена: `origin/task-72-lifecycle-implementation`. `main` не изменялся после `e65f29c`. Merge №72 не выполнялся.

## 7. Итог

Реализация lifecycle и Test Build выполнена и проверена в изолированных root и Linux/WSL. APK собирается, но native conflict и поведение на целевом OpenWrt остаются ограничениями; №72 не следует считать полностью закрытым до проверки на AX3000T/APK и закрытия W-15.
