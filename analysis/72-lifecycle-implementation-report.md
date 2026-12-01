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
| APK ownership fail-closed | `packaging/vpnmanager`: `CONFLICTS:=xray-core`; для SDK без apk-backport `postinst` сигнализирует, но apk оставляет пакет установленным | PARTIAL / native BLOCKED |
| Test Build manifest | v1, атомарная запись, статусы `installing/installed/partial-remove` | PASS |
| APK lifecycle | Пакет собран в SDK; hooks `postinst`/`prerm`; payload без данных и test helper; native conflict BLOCKED | PARTIAL |
| `sysupgrade` keep.d | `files/lib/upgrade/keep.d/vpnmanager` | PASS файл; sysupgrade не запускался |
| Логи | stderr + `/var/log/vpnmanager`; без собственного log daemon | PASS |
| W-15/logrotate | Не поставляется; W-15 не закрыт | BLOCKED |

## 2. Ключевые решения OQ-71 (исправленная трассировка)

Номера восстановлены по `analysis/71-lifecycle-scripts-spec-report.md`. Решение
владельца, реализация агента и техническая проверка — разные вещи; наличие кода
не означает утверждения решения владельцем.

| OQ | Решение/фактический статус | Где реализовано | Чем подтверждено | Не проверено | Статус |
|---|---|---|---|---|---|
| OQ-71-01 | Восстановление `partial-install` при совпадении сборки и валидном manifest; иначе отказ 6. Это проектное решение №71, не отдельное подтверждение владельца | `tools/test-install.sh`, `internal/testmanifest` | install/repeat/changed payload в `test-lifecycle.sh`; отдельный fault-injection обрыва установки не добавлен | Прерывание посреди копирования | PARTIAL |
| OQ-71-02 | Warning, если сервис не запустился после первой установки; ошибка на upgrade | `packaging/vpnmanager/Makefile` postinst | синтаксис/ревью; APK postinst в fake-root | Реальный APK/OpenWrt | BLOCKED |
| OQ-71-03 | Autostart не сохранять между `apk del`/`apk add`; новая установка включает по Q-1 | OpenWrt `default_postinst`; своего кода нет | не проверялось | Реальный APK lifecycle | BLOCKED |
| OQ-71-04 | Отдельную полную очистку данных обычного APK в №72 не проектировать; это административная процедура | отсутствует намеренно | обычное удаление Test Build сохраняет данные | APK-процедура | PASS (в границах) |
| OQ-71-05 | `/etc/vpnmanager` — symlink: Refuse 4, не разыменовывать | `tools/test-remove.sh`, `remove_tree` | WSL symlink-root D для пяти корней; target сохранён | `/etc/vpnmanager-test` как symlink (манифест недоступен) | PARTIAL |
| OQ-71-06 | `/etc/logrotate.d/vpnmanager` в v1 не поставлять; W-15 не закрыт | отсутствует | packaging review | W-15/ротация | BLOCKED |
| OQ-71-07 | Системные symlink родителей допустимы; конечный компонент — реальный каталог; проверить `[Т]` | `files/init.d/vpnmanager`, `tools/lib/common.sh` | код/ревью; root-check в Test Build | procd/OpenWrt | PARTIAL |
| OQ-71-08 | Точный синтаксис `apk info -W` проверить; при неуверенности Refuse 4 | `apk_owner` в `tools/lib/common.sh` | apk 3.0.5: `--who-owns`, owner rc0, non-owner rc1; mock fault injection | реальная APK DB на роутере | PARTIAL |
| OQ-71-09 | `flock` обязателен; `Pdeathsig` — предпочтительное дополнение | `internal/xray` | Go unit tests; BusyBox `flock -n` smoke | реальный Xray/роутер | PARTIAL |
| OQ-71-10 | `BUILD`/`install-manifest.txt` — диагностика; основной контракт — runtime manifest | `tools/build-test.sh`, `test-install.sh`, `vpmtestctl` | manifest/strict schema tests; install harness | — | PASS |
| OQ-71-11 | Точные флаги `vpnmand` для runtime/state; пути не менять молча | `cmd/vpnmand/main.go` | `cmd/vpnmand/main_test.go`, `-help` | реальный procd | PASS локально |
| OQ-71-12 | Строгий JSON manifest; при сомнении — отказ 6 | `internal/testmanifest`, `cmd/vpmtestctl` | manifest tests; duplicate keys | — | PASS |
| OQ-71-13 | `settings.json` создаёт Storage, не init; init — только runtime/log/lock | `internal/storage`, `cmd/vpnmand`, init | storage tests; WSL `settings.json` `0600`/SHA | реальный первый старт | PASS локально |

Отдельно: OQ-71-01/02/03/05/06/07/08/09/11 — решения/уточнения №71; они не
объявляются новым решением владельца. Исправление этой таблицы — №72-A.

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

Важное ограничение: SDK 25.12.6 не содержит backport OpenWrt `CONFLICTS` → apk dependency (PR #26255). В APK metadata остаётся только `depends: libc`, поэтому native resolver conflict с `xray-core` на этом SDK не подтверждён. Попытка `DEPENDS:=!xray-core` ломает Kconfig и отменена. В `postinst` есть проверка `apk info -e xray-core`: она возвращает ошибку, но apk 3.0.5 оставляет пакет и payload установленными. Поэтому это только диагностический сигнал, native conflict — **BLOCKED**; см. §8.5.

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
- Отчёт №72 — `80a1ce7`.

Ветка запушена: `origin/task-72-lifecycle-implementation`. `main` не изменялся после `e65f29c`. Merge №72 не выполнялся.

## 7. Итоговый статус

**№72-A выполнено.** Дополнение проверок, исправления и документальная
трассировка зафиксированы в этом отчёте и №71.

**№72 — PROTOTYPE / PARKED / NOT RELEASE-READY.** Это технический прототип,
ожидающий повторной интеграции после появления реальных компонентов продукта.
Пути, состав APK, зависимости, Xray binary, APK hooks, procd и сценарии удаления
должны быть повторно проверены после сборки реальных компонентов. Реализация
может быть адаптирована или переписана; текущие shell-скрипты не являются
окончательным техническим контрактом. Native conflict `xray-core` остаётся
BLOCKED; W-15/logrotate, реальный Xray, `sysupgrade`, целевой OpenWrt и AX3000T
не проверены. Возврат к lifecycle — только после отдельного поручения владельца.

## 8. Дополнение №72-A — результаты независимой проверки

Исходный HEAD: `85f2c2a1393aeea22c99ab5d7ca5de36ec03e408`. Работа продолжалась в
`task-72-lifecycle-implementation`; `main` остался `e65f29c`.

### 8.1. Тесты полной очистки шести корней

`tools/test-lifecycle.sh` расширен. Для каждого из `/etc/vpnmanager`,
`/etc/vpnmanager-test`, `/tmp/vpnmanager-test`, `/var/log/vpnmanager`,
`/tmp/vpnmanager`, `/var/run/vpn-manager` создавались отдельный вложенный
каталог, обычный неизвестный файл, файл с новым именем и файл на дополнительном
уровне. Перед `--all` проверено, что эти имена отсутствуют в старом manifest.
После очистки проверены отсутствие каждого файла, каждого вложенного каталога и
всех шести корней; повторный `--all` — no-op с exit 0. Финальная проверка
`test-remove.sh` теперь отказывает с exit 8, если после очистки остался любой из
шести корней.

Результаты:

- Windows: 85 PASS, 0 FAIL, 2 BLOCKED (symlink-сценарии не поддерживаются файловой системой);
- WSL/Linux: **143 PASS, 0 FAIL, 0 BLOCKED**;
- BusyBox v1.35.0 (`ash` + BusyBox applets, скачан только для проверки): **143 PASS, 0 FAIL, 0 BLOCKED**.

`--dry-run` и отказ без подтверждения проверяются сравнением снимка дерева до и
после; оба не меняют ни файлы, ни manifest. Частичная очистка имитируется
удалением одного корня и переводом manifest в `partial-remove`; повторный
`--all` завершает очистку. Отказ при mock-осиротевшем процессе также проверен,
затем выполнен безопасный повтор.

### 8.2. Symlink-сценарии

В WSL проверены отдельно:

- A — symlink-файл внутри `/etc/vpnmanager`: ссылка удалена, внешний файл сохранён;
- B — symlink-каталог внутри `/var/log/vpnmanager`: ссылка удалена, внешний каталог и control-файл сохранены;
- C — symlink на внешний каталог внутри обычного вложенного каталога `/tmp/vpnmanager/deep`: ссылка удалена, target не разыменован;
- D — symlink вместо корня для `/etc/vpnmanager`, `/tmp/vpnmanager-test`, `/var/log/vpnmanager`, `/tmp/vpnmanager`, `/var/run/vpn-manager`: exit 4 до удаления, payload, manifest и внешний target не изменены.

`/etc/vpnmanager-test` не тестировался как symlink root: в нём находится сам
manifest, поэтому подмена корня делает manifest недоступным и даёт другой
сценарий (exit 6). Это ограничение зафиксировано, а не замаскировано PASS.

### 8.3. APK ownership

Добавлен только тестовый fault injection в `tools/lib/common.sh`:
`VPNM_TEST_APK_OWNED` и `VPNM_TEST_APK_UNKNOWN`; в production они не задаются.
Проверено:

- APK-owned файл внутри `/etc/vpnmanager` → `--all` exit 4 до удаления; файл, пользовательские данные, payload, manifest и внешний symlink-target целы;
- неопределённый ownership → exit 4; данные и внешний файл целы;
- обычное удаление APK-owned payload → exit 4; payload и manifest целы;
- неизвестный файл вне шести корней после `--all` сохранён.

Это mock/fault injection, **не** реальная проверка APK. Отдельно проверен
`apk info -W` apk 3.0.5: owned-файл → rc 0, не-owned → rc 1. `apk_owner` теперь
различает «не принадлежит» (rc 1) и «ошибка/неизвестно» (rc 2); до исправления
не-owned файлы ошибочно считались неизвестными и fail-closed блокировал удаление.

### 8.4. BusyBox/OpenWrt-совместимость

Проверены BusyBox v1.35.0 applets: `find -depth` не переходит по symlink,
`rm -f` удаляет ссылку, `rmdir`, `readlink`, `stat -c`, `flock -n`. Полный
harness прогнан под BusyBox `ash` и BusyBox applets. Это проверка совместимости
синтаксиса/семантики, а не целевой BusyBox OpenWrt 25.12.6: в SDK готового
target BusyBox нет, запуск aarch64-бинарника без qemu не выполнялся. Поведение
на роутере не объявляется проверенным.

### 8.5. APK conflict с внешним xray-core

APK пересобран в SDK 25.12.6. `apk adbdump` показывает `depends: libc`, но не
содержит native conflict/`!xray-core`; `CONFLICTS:=xray-core` в этом SDK
по-прежнему не попадает в APK metadata. `pre-install` был проверен как попытка
fail-closed: apk выполняет его, но всё равно извлекает payload и запускает
post-install; попытка отменена в `091d8d4` и не считается защитой.

Контролируемая проверка с двумя тестовыми пакетами и локальным apk-репозиторием
(fake `apk` в chroot использовался только для проверки postinstall):

1. Внешний `xray-core` уже установлен → `apk add vpnmanager` возвращает rc 1,
   post-install выводит отказ, но `apk info -e vpnmanager` возвращает 0 и
   `/usr/sbin/vpnmand` остаётся на месте. Это **FAIL** для требования «не
   оставлять формально установленный пакет».
2. `vpnmanager` установлен первым → `apk add xray-core` возвращает rc 0;
   оба пакета и оба файла сосуществуют. Native conflict **BLOCKED**.

`postinst` остаётся диагностическим fail-closed сигналом, но не гарантией
транзакции и не native conflict. Нельзя честно объявить conflict закрытым.
Конкретные варианты решения для владельца: (а) собрать APK в SDK с backport
OpenWrt `CONFLICTS` → apk dependency (PR #26255) и повторить оба порядка на
APK; (б) принять отдельную политику с проверкой на уровне образа/пакета и
явным отказом без установки; (в) оставить текущий сигнал как PARTIAL/BLOCKED,
не обещая resolver-гарантию. Автоматическое удаление чужого `xray-core` не
выполнялось.

### 8.6. Новые коммиты

- `2b206e1` — тесты всех шести корней, symlink A–D, mock APK ownership, partial/orphan recovery;
- `231e260` — экспериментальный `pre-install` (позже признан неэффективным);
- `091d8d4` — revert экспериментального `pre-install`;
- `fb2ec91` — корректное различие `apk info -W` rc1/rc2 и глубокий manifest-check;
- отчёт №72-A — `0193dea`.

### 8.7. Остаточные ограничения

- Реальный APK install/upgrade/remove, hooks и procd на AX3000T не проверялись.
- Native conflict `vpnmanager`/`xray-core` — BLOCKED; postinst не откатывает установку.
- `pre-install` в apk 3.0.5 не предотвращает извлечение пакета.
- Целевой BusyBox/OpenWrt не проверен; BusyBox 1.35 — только совместимость.
- W-15/logrotate не закрыт; реальный Xray, `sysupgrade` и сеть не проверялись.
