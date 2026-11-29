# Отчёт по заданию №62 — удаление UCI из ACL VPN Manager

Актуализация двух существующих веток: `task-60-w11-acl` (ACL приложения) и `task-61-instructions-spec-sync` (спецификация API и отчёты). `main` не изменялся, merge не выполнялся.

---

## 1. Принятое решение

Решение владельца (задание №62): **VPN Manager не получает прямых UCI-разрешений.** Из ACL приложения удалены `dhcp`, `network`, `firewall`. Ни одна группа — `luci-app-vpnmanager` (read), `luci-app-vpnmanager-control` (control), `luci-app-vpnmanager-admin` (admin) — не имеет ни UCI read, ни UCI write. ACL VPN Manager предоставляет доступ только к утверждённым ubus-методам самого приложения. Сведения о сети интерфейс получает через собственные авторизованные read-only ubus-методы (прежде всего `vpnmanager.diagnostics.report`/`listeners`).

Штатные ACL OpenWrt/LuCI (`luci-base`, `luci-base-network-status` и др.) не изменялись.

---

## 2. Обоснование по принципу минимальных привилегий

1. **UCI read выдаётся на уровне пакета, а не поля.** В rpcd (`uci.c`) проверка чтения выполняется как `rpc_session_access(sid, "uci", <имя конфигурации>, "read")` — объектом права является имя конфигурационного пакета. `uci.get` без `section`/`option` возвращает пакет целиком (`rpc_uci_dump_package` обходит все секции). Поэтому `uci read: network` — это чтение всей сети, включая поля, приложению ненужные, а не «только безопасные».
2. **ACL не изолированы кодом приложения.** Официальный README `luci-app-example`, раздел ACL: «ACLs are global for the entire web UI — the declaration of luci-app-example in a file called acl.d/luci-app-example is just a naming convention. Nothing enforces that only the code in luci-app-example is mutating /etc/config/example. Once the ACL is defined to allow reads/writes to a UCI node, any code running from the web UI can make changes to that node.» То есть выданное нашему ACL право доступно любому коду веб-интерфейса в той же сессии.
3. **Штатные LuCI ACL уже разделяют базовый доступ и сетевое состояние** (`luci-base` и `luci-base-network-status`). Дублировать это в ACL приложения не требуется.
4. **Собственное хранилище и собственный API.** Состояние VPN Manager лежит в `/etc/vpnmanager/`, а не в системных пакетах UCI; всё нужное приложение может отдать своими ubus-методами.

---

## 3. Официальные источники, использованные для проверки

| Источник | Что проверялось |
|---|---|
| https://github.com/openwrt/rpcd/blob/master/uci.c | `rpc_uci_read_access` → `rpc_session_access(sid, "uci", config, "read")`; `rpc_uci_write_access` — то же с `"write"`; `rpc_uci_getcommon` (метод `get`) отдаёт пакет целиком при отсутствии `section`/`option`; `changes` и `apply` перебирают конфигурации с той же проверкой по имени пакета |
| https://github.com/openwrt/luci/blob/master/applications/luci-app-example/README.md (раздел ACL) | Глобальность области ACL для всего веб-интерфейса; имя файла ACL — соглашение, а не граница изоляции кода |
| https://git.openwrt.org/project/luci/tree/modules/luci-base/root/usr/share/rpcd/acl.d/luci-base.json | Разделение базового доступа LuCI и сетевых разрешений (в проекте используются штатные файлы, они не копировались и не изменялись) |

Оговорка: перечисленные файлы прочитаны в upstream master. Поведение конкретной сборки OpenWrt 25.12.6 на устройстве этим не доказано — это предмет W-11. Утверждения раздела 2 сформулированы по исходникам, а не по результатам запуска на роутере.

---

## 4. Исходные SHA

Проверено `git rev-parse` до начала работы, обе ветки чистые:

| Ветка | Исходный HEAD | Совпадение с origin |
|---|---|---|
| `task-60-w11-acl` | `59df9c37dfdaf6eb9105131163f150a7641c6a06` | да |
| `task-61-instructions-spec-sync` | `e923a589af63b81005c8feab2b6490e974475712` | да |

`main` и `origin/main` на момент начала: `e8f8952b4dc0225a9bd0f51ddc5374bac5a56695`.

---

## 5. Новый коммит ветки №60 (ACL)

| Параметр | Значение |
|---|---|
| Ветка | `task-60-w11-acl` |
| Сообщение | `fix(rpcd): remove unnecessary UCI read ACL` |
| Полный SHA | `f9d0fac023f37a3a9a3afde3e3b2f7f99d08dcf9` |
| Родитель | `59df9c37dfdaf6eb9105131163f150a7641c6a06` |
| Push | `59df9c3..f9d0fac  task-60-w11-acl -> task-60-w11-acl`, exit 0, без force |
| Файлы | `luci/acl.d/luci-app-vpnmanager.json` (1 добавление / 2 удаления), `analysis/60-w11-acl-preparation-report.md` (27 / 4) |

---

## 6. Новый коммит ветки №61 (документация)

| Параметр | Значение |
|---|---|
| Ветка | `task-61-instructions-spec-sync` |
| Сообщение | `docs: remove UCI permissions from VPN Manager ACL spec` |
| Полный SHA | сообщается в итоговом ответе задачи: SHA нельзя записать в файл собственного коммита |
| Родитель | `e923a589af63b81005c8feab2b6490e974475712` |
| Файлы | `analysis/12-stage2-ubus-api.md`, `analysis/61-instructions-spec-sync-report.md`, `analysis/62-uci-acl-removal-report.md` (этот отчёт) |

---

## 7. Удалённые UCI-разрешения

Удалено единственное место с UCI в ACL приложения — блок read-группы:

```json
"uci": ["dhcp", "network", "firewall"]
```

- `dhcp` — больше не разрешён;
- `network` — больше не разрешён;
- `firewall` — больше не разрешён.

Ключ `uci` отсутствует во всех трёх группах и в `read`, и в `write`. Другие UCI-пакеты не добавлялись. UCI write не выдавался и раньше. В иллюстративном JSON `analysis/12-stage2-ubus-api.md` §6 удалена та же строка.

---

## 8. Поиск прямых UCI-вызовов в LuCI-коде

Просмотрены все файлы `luci/`: `ucode/controller.uc`, `htdocs/luci-static/resources/view/vpnmanager/overview.js`, `menu.d/luci-app-vpnmanager.json`, `acl.d/luci-app-vpnmanager.json`. Искались `uci.get`, `uci.load`, `uci.cursor`, `uci.changes`, `form.Map`, `rpc.declare` с объектом `uci`, а также слово `uci` целиком.

| Файл:строка | Что там | Классификация | UCI-пакет | Вызывается ли | Нужно ли | Заменимо своим API |
|---|---|---|---|---|---|---|
| `luci/ucode/controller.uc:5` | комментарий «Транспорт ubus подключается на следующем этапе» | комментарий, не код | — | нет | — | — |
| `luci/ucode/controller.uc:8` | `rpc.declare({ object: 'vpnmanager', method: 'status' })` | исполняемый код, ubus-вызов | — (UCI не участвует) | да, в `load()` | да | уже собственный API |
| `luci/htdocs/.../view/vpnmanager/overview.js:14` | `rpc.declare({ object: 'vpnmanager', method: 'status' })` | исполняемый код, ubus-вызов | — | да, в `load()` | да | уже собственный API |
| `luci/menu.d/luci-app-vpnmanager.json:10` | `"acl": ["luci-app-vpnmanager"]` | декларация меню → ACL-группа | — | читается LuCI при построении меню | да (привязка группы) | — |
| `luci/acl.d/...:2,22,56` | имена групп `luci-app-vpnmanager*` | декларация ACL (совпадения по подстроке `luci`) | — | — | — | — |

Итог: **прямых UCI-вызовов в LuCI-коде приложения нет.** `form.Map`/`form.JSONMap` не используются, обращений к ubus-объекту `uci` нет, `uci.cursor`/`uci.changes`/`uci.load` отсутствуют. Удаление UCI-права не ломает ни одного исполняемого пути; переписывать LuCI-код не требуется, и в №62 он не изменялся.

---

## 9. Статические проверки ACL (ветка №60)

Все проверки выполнены локально на Windows скриптом, лежавшим вне коммита и удалённым после проверки.

| № | Проверка | Результат |
|---|---|---|
| 1 | JSON валиден | ok (`JSON.parse`) |
| 2 | Ровно три ACL-группы, имена прежние | ok: `luci-app-vpnmanager`, `-control`, `-admin` |
| 3 | Нет ключа `uci` в read/control/admin | ok: 0 вхождений |
| 4 | Нет `dhcp`, `network`, `firewall` в файле | ok: 0 вхождений |
| 5 | Нет UCI write | ok: ключа `uci` нет вообще |
| 6 | ubus-объекты и методы совпадают с матрицей №12 §6 (двусторонне: лишнее и недостающее) | ok: 13 объектов, 48 пар «объект.метод», 0 расхождений по трём ролям |
| 7 | `vpnmanager.operation` — отдельный объект | ok; в ACL-объекте `vpnmanager` только `status` |
| 8 | `operation.status` у трёх ролей | ok (3/3) |
| 9 | `operation.cancel` только control | ok |
| 10 | `backup.create`, `backup.restore`, `devices.forget` — admin-only | ok |
| 11 | Legacy-методов нет | ok: `dns`, `blocklists`, `ipv6`, `set_rotation`, `quick` отсутствуют |
| 12 | Дублирующихся ключей объектов нет | ok: групп 3, `description` 3, `read` 3, `write` 2, `ubus` 5 |
| 13 | Связь с `luci/menu.d` не нарушена | ok: `depends.acl: ["luci-app-vpnmanager"]`, такая группа есть |
| 14 | `git diff --check` | exit 0 |
| 15 | Состав изменений | ровно 2 файла в ветке №60, ровно 3 в ветке №61; ничего лишнего |

Что эти проверки не доказывают: приём ACL rpcd на целевой прошивке, фактическое разделение прав в живой сессии LuCI и отсутствие отказов на устройстве — это W-11.

---

## 10. Согласование ACL и JSON-примера спецификации

Иллюстративный JSON §6 документа №12 сверен с ACL коммита `f9d0fac` (читалось через `git show`, без переключения ветки на незакоммиченных изменениях). Сравнивались наборы ubus по каждой группе и каждой секции:

```text
luci-app-vpnmanager          read_equal=true  write_equal=true
luci-app-vpnmanager-control  read_equal=true  write_equal=true
luci-app-vpnmanager-admin    read_equal=true  write_equal=true
uci read = отсутствует
uci write = отсутствует
ubus ACL = соответствует матрице §6
```

Дополнительно проверено программно по самому примеру: JSON валиден; ключа `uci` и имён `dhcp`/`network`/`firewall` нет; `operation.status` — read/control/admin; `operation.cancel` — только control; `backup.create`/`backup.restore`/`devices.forget` — только admin; legacy-объектов нет; матрица §6 (13 объектов, 48 пар) совпадает с примером в обе стороны.

В §6 документа №12 добавлен нормативный абзац «Архитектурный контракт (решение №62)» и правило 9; правило 4 переформулировано (UCI-разрешений нет ни на чтение, ни на запись); правило 8 уточнено ссылкой на коммит `f9d0fac`.

---

## 11. Штатные ACL OpenWrt/LuCI не изменялись

В репозитории проекта штатных ACL нет: каталог `luci/` содержит только файлы VPN Manager. Ни один файл `luci-base`, `luci-base-network-status` и других системных приложений не создавался, не копировался и не редактировался. Изменения в `luci/` ограничены удалением UCI-блока из `luci/acl.d/luci-app-vpnmanager.json` в ветке №60; в ветке №61 `luci/` не изменялся вовсе (`git diff --name-only` не содержит `luci/`).

---

## 12. Оставшиеся зависимости и вопросы

1. **UCI write в LuCI-коде отсутствует**, поэтому запрет ничего не ломает; но при появлении формы (`form.Map`) на следующем этапе её нельзя решать выдачей UCI-права — только через `vpnmanager.config.*`.
2. **`AGENTS.md` §9** описывает матрицу прав rpcd, но прямо не запрещает UCI-пакеты. Текущий запрет зафиксирован в №12 §6 (архитектурный контракт) и в отчётах; отдельная правка `AGENTS.md` в №62 запрещена и не выполнялась — вопрос остаётся за владельцем.
3. **Runtime не проверен.** Ни rpcd, ни сессия LuCI, ни отсутствие отказов на устройстве не проверялись: W-11 не пройден.
4. **Upstream-источники читались в master**, а не в теге 25.12.6; поведение прошивки устройства подтверждается только W-11.
5. **`.freebuff/` вне Git** (из №61, I-2) — навык отсутствует в Git-клоне; к №62 отношения не имеет.

---

## 13. `main` не изменён

`main` и `origin/main` — `e8f8952b4dc0225a9bd0f51ddc5374bac5a56695` до и после работы. Ветки `task-60-w11-acl` (`f9d0fac`) и `task-61-instructions-spec-sync` остались отдельными; merge и rebase не выполнялись; force push не применялся.

---

## 14. WSL, SDK и роутер не затрагивались

WSL-клон `~/work/vpn-manager-openwrt` не открывался, `rsync` и копирование не выполнялись; SDK `~/toolchains/openwrt-25.12.6/...` и feeds не изменялись; пакеты в WSL не устанавливались; системный Go не менялся. Роутер не затрагивался: SSH/ubus/UCI на устройстве не выполнялись, firewall, сеть, procd, init не изменялись, сервисы не перезапускались, перезагрузок нет.

---

## 15. Сборок и установок не было

Xray не скачивался и не собирался, APK не собирался, `make` не запускался, пакеты на хосте и на устройстве не устанавливались и не удалялись. Задание №62 — только исходники и документация.

---

## Итог

UCI read `dhcp`/`network`/`firewall` удалён из ACL VPN Manager; ключ `uci` отсутствует во всех группах; UCI write нет; ubus-матрица не изменена и совпадает со спецификацией в обе стороны; LuCI-код прямых UCI-вызовов не содержит; спецификация и оба отчёта согласованы. Все изменения — в двух существующих ветках, отдельными коммитами с push без force.
