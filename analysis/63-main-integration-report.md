# Отчёт №63. Финальная интеграция ACL и спецификации в `main`

Дата: 29.11.2026.
Основание: задание №63 (интеграция результатов заданий №60, №61 и №62 в `main`).
Статус: интеграция и документационная синхронизация. Runtime-функциональность, ubus transport, rpcd session authorization и W-11 в объём не входили.

---

## 1. Исходный SHA `main`

```text
e8f8952b4dc0225a9bd0f51ddc5374bac5a56695  docs: finalize U9 package and storage decisions
```

Локальный `main` и `origin/main` на момент начала работы совпадали с этим SHA. Иных коммитов в `origin/main` не появилось (`git fetch origin --prune` не принёс новых ссылок), поэтому исходная точка интеграции — именно `e8f8952`.

Обе тематические ветки являются потомками `e8f8952` (`git merge-base --is-ancestor` — успешно), то есть база слияния однозначна и посторонних коммитов в них нет.

---

## 2. Проверенные SHA веток

### Ветка №60

```text
task-60-w11-acl
f9d0fac023f37a3a9a3afde3e3b2f7f99d08dcf9  fix(rpcd): remove unnecessary UCI read ACL
```

Совпадает с ожидаемым SHA задания. Локальная ветка и `origin/task-60-w11-acl` совпадали.

### Ветка №61

```text
task-61-instructions-spec-sync
a9ebc194fa112fd67b13ccff261236822a447533  docs: enforce no-direct-UCI-access policy
```

До начала задания №63 HEAD ветки был `023e9731d2e730d3cdbdfd84a38be0236e6df748` (`docs: remove UCI permissions from VPN Manager ACL spec`), что совпадает с ожидаемым SHA. После добавления правила в `AGENTS.md` (§4 отчёта) ветка продвинулась на один коммит.

---

## 3. Дополнительный коммит `AGENTS.md`

```text
a9ebc194fa112fd67b13ccff261236822a447533  docs: enforce no-direct-UCI-access policy
```

Содержимое: в раздел 9 «Безопасность и секреты» добавлен подраздел «Запрет прямых UCI-разрешений в ACL» (11 строк, без изменения остального текста). Diff коммита: `11 insertions(+), 0 deletions(-)`.

Push выполнен обычным способом: `023e973..a9ebc19  task-61-instructions-spec-sync -> task-61-instructions-spec-sync` (exit 0), без force.

---

## 4. Проверка закреплённых исходников OpenWrt 25.12.6

Проверка велась по официальному тегу `v25.12.6` репозитория `openwrt/openwrt`, а не по ветке `master`.

### rpcd — источник в теге

Файл `package/system/rpcd/Makefile` в теге `v25.12.6`:

```text
PKG_SOURCE_PROTO:=git
PKG_SOURCE_URL=$(PROJECT_GIT)/project/rpcd.git
PKG_SOURCE_DATE:=2026-10-04
PKG_SOURCE_VERSION:=d99f703e4035d03fbcfbada3cb697db346c2b984
PKG_MIRROR_HASH:=01eed566d6d5f54460225ccfa93a572bca66ca8b1458b947060bf00d360f65b4
```

Фактический source pin совпадает с ожидаемым `d99f703e4035d03fbcfbada3cb697db346c2b984`.

### LuCI — источник в теге

Файл `feeds.conf.default` в теге `v25.12.6`:

```text
src-git packages https://git.openwrt.org/feed/packages.git^093d551675b1119a06ef224d419905e8d6b2af1a
src-git luci https://git.openwrt.org/project/luci.git^75a306df84a020c57a631ef5b4c02ace56d93387
src-git routing https://git.openwrt.org/feed/routing.git^48c808034414a2112cf9d5261a20a320e8d0d170
src-git telephony https://git.openwrt.org/feed/telephony.git^2618106d5846a4a542fdf5809f0d3ed228ce439b
src-git video https://github.com/openwrt/video.git^094bf58da6682f895255a35a84349a79dab4bf95
```

Фактический pin LuCI (`75a306df84a020c57a631ef5b4c02ace56d93387`) совпадает с ожидаемым. Остальные feed-pins зафиксированы выше для полноты; для задачи №63 они не использовались.

### Привязка к релизу

- Оба SHA получены не из `master`, а из файлов самого тега `v25.12.6`.
- `rpcd` входит в основной репозиторий OpenWrt, его pin задан непосредственно в теге.
- `luci` подключается feed-механизмом; pin задан в `feeds.conf.default` того же тега, поэтому соответствует релизу.
- Расхождений с ожидаемыми SHA не обнаружено; подменять значения не потребовалось.

---

## 5. Фактический rpcd source commit

```text
d99f703e4035d03fbcfbada3cb697db346c2b984
```

---

## 6. Фактический LuCI source commit

```text
75a306df84a020c57a631ef5b4c02ace56d93387
```

---

## 7. Результат проверки ACL rpcd и документации LuCI

### 7.1. rpcd, `uci.c` (pin `d99f703e`)

| Проверяемый пункт | Фактическое поведение |
|---|---|
| Проверка ACL для UCI | `rpc_uci_read_access()` → `rpc_session_access(blobmsg_data(sid), "uci", blobmsg_data(config), "read")`; `rpc_uci_write_access()` → то же с `"write"` |
| Разделение read и write | Разделено: чтение проверяет `"read"`, все изменяющие методы (`add`, `set`, `delete`, `rename`, `order`, `commit`, `revert`, `apply`) — `"write"` |
| Scope разрешения | Разрешение привязано к имени UCI-пакета (`config`), а не к отдельному разделу, опции или «безопасному полю». Внутри пакета ограничений нет |
| `uci.get` при запросе всего пакета | `rpc_uci_getcommon()` проверяет read-право на пакет, затем при отсутствии `section`/`option` вызывает `rpc_uci_dump_package()` и возвращает **все** разделы и опции пакета целиком |
| Обработка SID | Если атрибут `ubus_rpc_session` не передан, доступ считается разрешённым (`if (!sid) return true`) — это путь вызова не через ubus-rpc; при вызове через rpcd сессия передаётся всегда |
| Предположение о «безопасных полях» | Отсутствует: право read на пакет означает чтение пакета целиком, включая потенциально чувствительные значения |
| Дополнительно | `uci.configs` не выполняет ACL-проверку вовсе (выдаёт список имён конфигураций); `uci.changes` без `config` фильтрует пакеты по read-праву; `uci.apply` требует write на каждый файл из delta |

Вывод: право `uci read` на пакет фактически равно праву читать весь пакет целиком. Полевой гранулярности, на которую можно было бы опереться при выдаче «безопасного» UCI-доступа, в rpcd нет.

### 7.2. LuCI (pin `75a306df`)

Предупреждение разработчиков LuCI — `applications/luci-app-example/README.md`, раздел «ACLs»:

> ACLs are global for the entire web UI — the declaration of **luci-app-example** in a file called `acl.d/luci-app-example` is just a naming convention. Nothing enforces that only the code in **luci-app-example** is mutating `/etc/config/example`. Once the ACL is defined to allow reads/writes to a UCI node, any code running from the web UI can make changes to that node.

Штатные ACL в этом commit:

| Группа | `uci` read | `uci` write (через `ubus.uci`) |
|---|---|---|
| `luci-base` | `system`, `luci` | `add`, `apply`, `confirm`, `delete`, `order`, `rename`, `set` |
| `luci-base-network-status` | `luci`, `network`, `wireless` | нет (группа объявляет только `read`) |

- `luci-base` дополнительно даёт `ubus.uci: ["changes", "get"]`, `ubus.file: ["list"]` и `file` read для `/`.
- `luci-base-network-status` даёт `ubus`: `luci-rpc` (`getBoardJSON`, `getHostHints`, `getNetworkDevices`, `getWirelessDevices`), `network` (`get_proto_handlers`), `network.device` (`status`), `network.interface` (`dump`).
- Базовый доступ LuCI и отображение сетевого состояния разделены на две независимые группы.
- Ни `dhcp`, ни `firewall` в штатных ACL не выдаются.

**Уточнение по составу файлов.** Отдельного файла `modules/luci-base/root/usr/share/rpcd/acl.d/luci-base-network-status.json` в этом commit **нет** — запрос по этому пути возвращает HTTP 404. Группа `luci-base-network-status` объявлена вторым объектом внутри `modules/luci-base/root/usr/share/rpcd/acl.d/luci-base.json`. Разделение ACL при этом фактическое (две группы с разными правами), отличается только размещение. Это замечание не меняет выводов задания №62 и не требует правок.

---

## 8. Итоговая сверка ACL с матрицей

Источник истины — `analysis/12-stage2-ubus-api.md` §6. Сверка двусторонняя: разобраны все строки матрицы (25 строк), права развёрнуты в группы и сравнены с фактическим ACL из `luci/acl.d/luci-app-vpnmanager.json` в интегрированной `main`.

```text
read_equal  = true
write_equal = true
```

Сверены все три группы; расхождений ни в одном объекте и методе не обнаружено.

Дополнительно проверено:

| Требование | Результат |
|---|---|
| Ровно три утверждённые группы | да — `luci-app-vpnmanager`, `luci-app-vpnmanager-control`, `luci-app-vpnmanager-admin` |
| Ключ `uci` в ACL | отсутствует в файле полностью |
| UCI read для `dhcp`/`network`/`firewall`/иных | отсутствует |
| UCI write | отсутствует |
| `vpnmanager.operation` — отдельный объект | да |
| `operation.status` доступен read/control/admin | да, во всех трёх read-блоках |
| `operation.cancel` — только control | да; в read и admin write-блоках отсутствует |
| `backup.create`/`backup.restore`/`devices.forget` | только admin |
| Legacy-объекты и методы (`dns`, `blocklists`, `ipv6`) | отсутствуют |
| Read-группа без write-блока | да |
| Связь с `luci/menu.d` | сохранена (группа `luci-app-vpnmanager`) |

Итоговые объёмы ACL: 39 объявлений объектов в read-блоках, 12 в write-блоках, 90 пар «объект-метод».

---

## 9. Результаты JSON и статических проверок

| Проверка | Результат |
|---|---|
| `luci/acl.d/luci-app-vpnmanager.json` — валидный JSON | да |
| Число групп | 3 |
| Повторяющиеся ключи `read`/`write` | нет (5 ключей на 3 группы) |
| JSON-пример §6 спецификации — валидный | да |
| JSON-пример §6 ↔ фактический ACL | совпадает по всем группам и блокам |
| UCI в JSON-примере §6 | отсутствует |
| Архитектурный контракт №62 в §6 | присутствует |
| Правило 9 (запрет прямого UCI) в §6 | присутствует |
| Протокольные коды | код 4 — `UBUS_STATUS_NOT_FOUND` для отсутствующего объекта; код 3 — `UBUS_STATUS_METHOD_NOT_FOUND` для существующего объекта без метода; `VM_ERR_UNSUPPORTED` — прикладная ошибка существующего метода, не подменяет системные коды |
| `git diff --check` | успешно (exit 0) |
| Секреты в итоговом diff | не обнаружены |
| Посторонние файлы в diff | нет |
| Рабочее дерево после merge | чистое |
| `.gitignore`, `.freebuff/` | не изменялись; `.freebuff/` в Git не добавлен |

Итоговый diff `e8f8952..main` (до коммита этого отчёта):

```text
 AGENTS.md                                    |  39 ++-
 analysis/12-stage2-ubus-api.md               |  48 +++-
 analysis/60-w11-acl-preparation-report.md    | 395 +++++++++++++++++++++++
 analysis/61-instructions-spec-sync-report.md | 238 +++++++++++++
 analysis/62-uci-acl-removal-report.md        | 187 +++++++++++++
 luci/acl.d/luci-app-vpnmanager.json          |  73 ++++-
 6 files changed, 968 insertions(+), 12 deletions(-)
```

---

## 10. Изменения `AGENTS.md`

Раздел 9 «Безопасность и секреты» дополнен подразделом «Запрет прямых UCI-разрешений в ACL»:

- ключ `uci` отсутствует в ACL VPN Manager — ни в `read`, ни в `write`, ни в одной группе (`read` / `control` / `admin`);
- UCI-пакеты `dhcp`, `network`, `firewall` и любые другие в группы ACL не добавляются;
- сведения о приложении и о сети интерфейс получает только через собственные авторизованные read-only ubus-методы из матрицы `analysis/12-stage2-ubus-api.md` §6;
- ACL rpcd действуют глобально для всего веб-интерфейса, поэтому UCI-разрешение нельзя считать «локальным» для приложения;
- штатные ACL OpenWrt/LuCI (`luci-base`, `luci-base-network-status` и другие) — отдельный механизм, VPN Manager их не изменяет;
- любое исключение требует прямого решения владельца и документированного обоснования безопасности.

Остальные утверждения `AGENTS.md` проверены и не изменялись: ссылка на проектный навык `.freebuff/skills/openwrt-development-workflow/SKILL.md`, поведение при отсутствии навыка, Xray `v26.11.9`, Go 1.27.x, `CGO_ENABLED=0` (по `Makefile`, цель `cross`), приоритет прямых указаний владельца.

Согласованность подтверждена: `AGENTS.md`, спецификация №12 §6, отчёт №62 и фактический ACL не противоречат друг другу.

---

## 11. SHA merge-коммита №60

Слияние выполнено первым, обычным merge с сохранением истории:

```text
588821cb04468e1ad59ce4b008fb9ebf1f536cc9
Merge remote-tracking branch 'origin/task-60-w11-acl'
```

Конфликтов нет. Изменения: `analysis/60-w11-acl-preparation-report.md` (новый), `luci/acl.d/luci-app-vpnmanager.json`.

---

## 12. SHA merge-коммита №61

Слияние выполнено вторым, только после проверки №60:

```text
616a001ac024fb3366efbd6bba56f056729f2dd5
Merge remote-tracking branch 'origin/task-61-instructions-spec-sync'
```

Конфликтов нет. Изменения: `AGENTS.md`, `analysis/12-stage2-ubus-api.md`, `analysis/61-instructions-spec-sync-report.md` (новый), `analysis/62-uci-acl-removal-report.md` (новый).

---

## 13. Итоговый SHA `main`

`main` после обоих слияний: `616a001ac024fb3366efbd6bba56f056729f2dd5`.

Этот отчёт добавлен отдельным коммитом поверх `616a001`; SHA коммита отчёта и итоговый SHA `main` после него указаны в финальном ответе по заданию, поскольку коммит не может содержать собственный SHA.

---

## 14. Результат push

`git push origin main` — обычный push, без force; результат указан в финальном ответе по заданию.

---

## 15. Подтверждение чистоты рабочего дерева

После слияний и до добавления отчёта `git status --short` пуст. `git diff --check` — exit 0. Незакоммиченных и неотслеживаемых изменений, кроме временного проверочного скрипта, не было; скрипт удалён.

---

## 16. Оставшиеся ограничения

- **W-11 не пройден.** Авторизация вызывающего на устройстве не проверялась; доступ к роутеру в задании №63 запрещён.
- **Runtime-авторизация не реализована.** rpcd session authorization существует только как контракт; кода проверки права на метод в демоне нет.
- **ubus transport не реализован.** Ни один ubus-метод приложения не реализован; матрица §6 остаётся спецификацией.
- **ACL на реальном роутере не проверялся.** Проверки статические, по файлам репозитория.
- **Установленный бинарник rpcd не сверялся с исходным SHA.** Подтверждена привязка исходников официального релиза `v25.12.6`, но не соответствие установленного на устройстве `rpcd` именно этому commit; совпадение даты или версии пакета доказательством не является.
- **Сборки Xray и APK не выполнялись.** Полный commit SHA и SHA256 исходников Xray `v26.11.9` по-прежнему не зафиксированы.
- Утверждение о поведении rpcd и LuCI относится к указанным source pins; для иной версии пакетов его нужно проверять заново.

Успешная интеграция документации и ACL не означает, что проект готов к эксплуатации: ни один уровень поставки (Test Build, procd Integration Test, Release Candidate) не проходил.
