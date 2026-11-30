# Отчёт по заданию №69. Полная проверка W-11 на целевом устройстве

**Дата:** 30.11.2026
**База:** `c5f1355dbd8da5389852691af68004150d9bb11e` (результат задания №68)
**Ветка:** `task-69-w11-device-validation` (создана от базового коммита)
**Этап:** 1 — предполётная сверка, план прогона и подготовка восстановления (§1, §2, §5 задания); этапы 2–3 — фактический прогон на AX3000T (§15, §16)
**Статус W-11:** **PASSED** по итогам заключительного единого прогона 12/12 (§17.4); этап 1 фиксировал `NOT PASSED` до начала работ, §16.8 — предварительный статус до аудиторских правок.

Этап 1 (ниже, §1–§14) описывает состояние до фактического прогона: тогда ни одна из 12 проверок на устройстве не выполнялась и все критерии были **BLOCKED**. Разделы §15 и §16 добавлены после прогонов и содержат актуальные результаты; исторические статусы в §13 и §15.13 не переписаны, а помечены как заменённые.

Повторение тестов mock ubusd из №68 (74 Test-функции, 119 pass-событий) проверкой на устройстве не считается и в статус W-11 не переносится.

---

## 1. Исходное состояние Git

Проверено фактически до любых изменений.

| Параметр | Значение |
|---|---|
| Ветка на момент начала | `task-68-e3-session-access` |
| HEAD | `c5f1355dbd8da5389852691af68004150d9bb11e` |
| `git status --porcelain` | пусто (рабочее дерево чистое) |
| `main` | `d72f8b2445ca5cb32eec0405a4a2069c35778b8b` — не изменялся |
| `origin/task-67-e2-ubus-skeleton` | `ad56669b2901474cd6d03147086b88cdaf37db59` — без изменений |
| `origin/task-68-e3-session-access` | `c5f1355dbd8da5389852691af68004150d9bb11e` — без изменений |
| `origin/w11-e1-read-only-precheck` | `5936e257211e7ded7f2880fca5c046fac49f8be7` — без изменений |
| Созданная ветка | `git switch -c task-69-w11-device-validation` от `c5f1355` |

Слияний, перезаписи истории, force push, `reset --hard` и `clean` не выполнялось. Единственный файл, добавленный в этой задаче, — этот отчёт.

---

## 2. Что фактически выполнялось

| Действие | Выполнено |
|---|---|
| Создание рабочей ветки от базового коммита | да |
| Чтение нормативных документов (№12, №60, №64, №65, №66, №67, №68, E1) | да |
| Чтение реализации E2/E3 (`internal/ubus`, `cmd/vpnmand`) | да |
| Сверка констант протокола с upstream `ubus` (`ubusmsg.h`) | да, внешний источник |
| Подключение к роутеру по SSH | **нет** |
| Команды `ubus`/`uci`/`apk` на устройстве | **нет** |
| Запись файлов, создание сессий, изменение ACL/UCI | **нет** |
| Остановка/перезапуск служб, перезагрузка | **нет** |
| Сборка, установка пакета, APK | **нет** |

---

## 3. Предполётная сверка реализации E2/E3

### 3.1. Соответствие набора из 12 критериев исходной спецификации

Список §3 задания №69 совпадает с §9 документа №60 по составу и смыслу всех 12 пунктов. Расхождения только в формулировках, которые план учитывает в сторону более строгой проверки:

| Пункт | Формулировка задания №69 | Уточнение по №60 §9 / №66 §8 | Как учтено в плане |
|---|---|---|---|
| 3 | control-сессия выполняет разрешённую control-операцию | №60 добавляет «включая `vpnmanager.operation.cancel`» | проверяются `vpnmanager.enable` и `vpnmanager.operation.cancel` |
| 5 | `backup.create`, `backup.restore`, `devices.forget` доступны только admin | №60 требует отказ для read **и** control и разрешение для admin | 9 вызовов: 6 отказов + 3 разрешения |
| 1 | read-сессия вызывает разрешённый read-метод | бизнес-обработчиков нет | PASS = авторизация пройдена; наблюдаемый ответ — `VM_ERR_UNSUPPORTED`, а не `VM_ERR_FORBIDDEN` |
| 11 | fallback `sid:<8>` при отсутствии username | fallback — **наше** проектное правило, rpcd его не делает; проверяется только в коде демона (№64 §5, W11-11) | см. §12, D-3: в текущем коде audit actor отсутствует |

Источник требования: `analysis/60-w11-acl-preparation-report.md` §9 (нумерованный чек-лист), `analysis/12-stage2-ubus-api.md` §9.1, матрица применимости `analysis/66-w11-decisions-and-e2-design.md` §8. По №66 §8 полный прогон W-11 — это этап E4; E3 покрывает часть проверок, но W-11 не заменяет.

### 3.2. Поля вызова `session.access`

| Требование | Факт в коде | Результат |
|---|---|---|
| SID в поле `ubus_rpc_session` | `sidField = "ubus_rpc_session"` (`internal/ubus/dispatch.go`), единственное читаемое поле identity | соответствует |
| `scope` явно `ubus` | `authScope = "ubus"` (`internal/ubus/sessionauth.go`), передаётся в `SetString("scope", authScope)` | соответствует |
| `object` и `function` — точные имена | `SetString("object", object)`, `SetString("function", method)`; пустые значения отсекаются до вызова rpcd (`ReasonEmptyTarget`) | соответствует; wildcard не подставляется |
| Никаких других полей identity | `user`, `username`, `actor`, `uid` не читаются нигде в `internal/ubus` | соответствует (см. §3.3 и §7, п. 8–9) |
| Формат SID не ослабляется | `ValidSID(sid)` до вызова rpcd; невалидный SID → отказ без обращения к rpcd | соответствует |

### 3.3. Fail-closed: разрешение только при явном `access:true`

Матрица ветвей `SessionAuthorizer.Authorize` (`internal/ubus/sessionauth.go`):

| Условие | Решение | Причина в журнале | Обращение к rpcd |
|---|---|---|---|
| SID не проходит `ValidSID` | deny | `sid_invalid` | нет |
| Пустой `object` или `function` | deny | `empty_target` | нет |
| Нет провайдера/соединения с ubusd | unavailable | `rpcd_unavailable` | нет |
| `LOOKUP "session"` не удался | unavailable | `session_lookup_failed` | попытка была |
| Ошибка транспорта при `INVOKE` | unavailable | `session_access_failed` | попытка была |
| `STATUS 2` (SID не принят) | deny | `malformed_sid` | да |
| `STATUS 4` (сессия неизвестна/истекла) | deny | `unknown_session` | да |
| Прочие `STATUS != 0` | unavailable | `rpcd_status_<N>` | да |
| Ответ без `DATA`, без поля `access`, с неверным типом, с двумя противоречивыми `DATA` | unavailable | `session_access_bad_reply` | да |
| `access:false` | deny | `session_access_denied` | да |
| `access:true` | allow | — | да |

Любое решение, кроме `allow`, диспетчер превращает в `VM_ERR_FORBIDDEN` (`dispatch.go`, `denyDecision`); вызывающему причина не раскрывается. Ветвей, возвращающих разрешение при сомнении, нет.

### 3.4. Двухсекундный дедлайн и отсутствие повторов

| Свойство | Факт |
|---|---|
| Значение дедлайна | `AuthorizeTimeout = 2 * time.Second` (`internal/ubus/auth.go:11`) |
| Область действия | один контекст на весь `Authorize`: `dispatch.go:121` создаёт его до вызова авторизатора; `LOOKUP` и `INVOKE` идут с этим же контекстом |
| Приоритет над `RequestTimeout` | `server.go:677`: если у контекста уже есть дедлайн, `RequestTimeout` не навязывается (иначе 2 с незаметно сокращались бы до 1 с в конфигурации с `RequestTimeout: 1s`) |
| Повторы | отсутствуют: одна попытка `LOOKUP`, одна попытка `INVOKE`; цикл переподключения `Run` относится к транспорту, а не к повтору проверки прав |
| Поведение по таймауту | `request` возвращает `ctx.Err()` → `Unavailable` → `VM_ERR_FORBIDDEN` |

### 3.5. Переподключение

`Server.Caller()` (`server.go:131`) отдаёт текущее соединение под `connMu`; при выходе из `serve` вызывается `setCaller(nil)`. Идентификатор объекта `session` не кэшируется: `LOOKUP` выполняется при каждой проверке, поэтому после переподключения устаревший `OBJID` не используется. Пока соединения нет, авторизатор возвращает `deny` (`rpcd_unavailable`), то есть fail-closed.

### 3.6. Протокол `INVOKE` / `DATA` / `STATUS`

Константы `internal/ubus/const.go` сверены с `ubusmsg.h` upstream `openwrt/ubus` (прочитан 30.11.2026):

| Группа | Значения в коде | Upstream | Совпадение |
|---|---|---|---|
| Типы сообщений | HELLO 0, STATUS 1, DATA 2, PING 3, LOOKUP 4, INVOKE 5, ADD_OBJECT 6, REMOVE_OBJECT 7, SUBSCRIBE 8, UNSUBSCRIBE 9, NOTIFY 10, MONITOR 11 | те же | да |
| Атрибуты | STATUS 1, OBJPATH 2, OBJID 3, METHOD 4, OBJTYPE 5, SIGNATURE 6, DATA 7, TARGET 8, ACTIVE 9, NO_REPLY 10, SUBSCRIBERS 11, USER 12, GROUP 13 | те же | да |
| Статусы | 0…13 (`OK`…`SYSTEM_ERROR`) | те же | да |
| Заголовок | 8 байт: version u8, type u8, seq u16 BE, peer u32 BE | `struct ubus_msghdr` (packed, aligned 4) | да |
| Версия протокола | `ProtocolVersion = 0` | единственное допустимое значение | да |

`request` (`server.go:654`) ждёт завершения по `STATUS`, собирая `DATA`, ключ ожидания — `(seq, peer)`, как `ubus_find_request` в libubus. `Lookup` шлёт `UBUS_MSG_LOOKUP` с `UBUS_ATTR_OBJPATH`, `Call` шлёт `UBUS_MSG_INVOKE` с `OBJID`, `METHOD`, `DATA`.

**Ограничение сверки.** Сверка выполнена по `ubusmsg.h` текущего `master`, а также по документам №66/№67, где закреплён `ubus 24864e78`; побайтовый interop с фактическим `ubusd` на устройстве не проверялся и остаётся проверкой первого прогона (риск R-10 №66 §9). Атрибуты `USER`/`GROUP` объявлены в константах, но нигде не читаются — это важно для п. 9.

### 3.7. SID в журналах

`RedactSID` (`internal/ubus/sid.go:27`) возвращает `sid:<none>` для пустого, `sid:<первые 8>` для валидного и `sid:<invalid>` для невалидного SID. Запись об отказе (`dispatch.go`, `record`) содержит только сокращённый SID, объект, метод, решение, причину и источник, с ограничением не более одной записи на ключ в секунду. Полный SID не журналируется ни в одной ветви.

**Важно:** это журнал отказов доступа, а не audit-журнал операций. Критерий 11 требует audit actor (`sid:<8>` при отсутствии `username`), и этой логики в коде нет — см. §12, D-3.

---

## 4. Структурные препятствия прогона

Это не организационные, а технические причины, по которым 12 критериев сейчас невыполнимы даже при полном разрешении владельца.

| ID | Препятствие | Доказательство | Что затрагивает |
|---|---|---|---|
| **B-1** | Нет средства развёртывания E2/E3 на устройство | `Makefile`: «Цели установки на роутер нет: пакет и разворачивание на AX3000T в этап 1 не входят»; в репозитории нет пакетного `Makefile` OpenWrt, нет procd init-скрипта, нет APK | п. 1–6, 7 (объект приложения), 8–12 |
| **B-2** | ACL приложения не установлен на устройстве | E1 §3.5: в `/usr/share/rpcd/acl.d/` 9 файлов, `luci-app-vpnmanager.json` отсутствует; поиск `vpnmanager` по ACL пуст | п. 1–5 в части «групп ACL» |
| **B-3** | Разделение read/control/admin невыразимо через login на этом устройстве | единственная учётная запись — root; группы сессии задаются секцией `login` в `/etc/config/rpcd` (`read '*'`/`write '*'` по умолчанию) — **[Т]** подтвердить `uci show rpcd` в прогоне. Создание не-root пользователей rpcd требует изменения UCI | п. 1–5 (способ подготовки сессий) |
| **B-4** | Критерий 11 не закрывается текущим кодом | audit-подсистемы нет: `vpnmanager.audit.list` — заглушка реестра; `session.get` не вызывается; `RedactSID` применяется только в журнале отказов | п. 11 (частично) |
| **B-5** | Подслучай «некорректный ответ rpcd» невоспроизводим штатным rpcd | rpcd не умеет отдавать искажённый `session.access`; нужен test double или прокси-сокет | п. 12 (частично) |
| **B-6** | Нет разрешения владельца на действия на устройстве | §5 задания: до отдельного разрешения запрещены SSH-операции, запись файлов, сессии, остановка служб | все 12 |
| **B-7** | Версия `uhttpd` на устройстве не совпадает с пином | установлено `2026.11.05~93b05e0b-r1`; пин №66 — `373145f7` (E1-D1). Выводы по HTTP-пути (`UH_UBUS_DEFAULT_SID`, `-32002`, `script_timeout × 500`) получены по другой ревизии | п. 7, а также любой HTTP-путь в п. 1–5 |

Дополнительно: `libubox` на устройстве `ff13b89e`, пин №66 — `7dd12784`; сравнение `blob.h`/`blobmsg.h` между этими ревизиями выполнено в №67, код ссылается на фактическую `ff13b89e`. На протокол это не влияет, но пин №66 установленную версию не описывает.

---

## 5. Целевое устройство: версии и условия

Значения ниже **не перепроверялись в этой задаче** (нет разрешения на SSH). Источник — READ-ONLY прогон E1 от 30.11.2026, 00:33 MSK, тот же день и то же устройство. При начале фактического прогона они подлежат повторному чтению (R-00), потому что выводы нельзя переносить между версиями без проверки.

| Параметр | Факт (E1) |
|---|---|
| Модель | Xiaomi Mi Router AX3000T (`xiaomi,mi-router-ax3000t`) |
| OpenWrt | 25.12.6, `r33311-981c978eff` |
| Target / архитектура | `mediatek/filogic`, `aarch64_cortex-a53`, `apk --print-arch` → `aarch64` |
| Ядро | Linux 6.12.112, `#0 SMP Sat Oct 17 21:45:38 2026 aarch64` |
| rpcd | `2026.10.04~d99f703e-r1` (+ `rpcd-mod-file`, `-iwinfo`, `-rpcsys`, `-ucode`, `rpcd-mod-luci`, `rpcd-mod-rrdns`) |
| ubus / ubusd / libubus20251202 | `2026.06.28~24864e78-r2` |
| uhttpd / uhttpd-mod-ubus | `2026.11.05~93b05e0b-r1` |
| libubox20260213 | `2026.11.02~ff13b89e-r1` |
| LuCI | `26.320.60423~5331286` |
| ubus-сокет | `/var/run/ubus/ubus.sock`, `srw-rw-rw-`, владелец `ubus:ubus` |
| uhttpd | `ubus_prefix=/ubus`, `script_timeout=60`, `ubus_socket` не задан, `no_ubusauth` не задан (эффективно 0), флага `-a` в процессе нет |
| ACL-файлы | 9 файлов, файла приложения нет; `unauthenticated` содержит только `session.access`, `session.login` |
| ubus-объекты приложения | отсутствуют (`ubus list` без `vpnmanager.*`) |

Сопоставление с пинами: `rpcd d99f703e` — совпадает, `ubus 24864e78` — совпадает, `libubox` и `uhttpd` и LuCI — не совпадают (§4, B-7). Для `session.access` значим rpcd; для HTTP-пути — uhttpd, и его поведение на установленной ревизии не подтверждено.

**Условия прогона, которые нужно зафиксировать в отчёте о фактическом прогоне:** версии из R-00, значение `no_ubusauth`, `ubus_prefix`, `script_timeout`, состав ACL, наличие объектов приложения, время начала и окончания, SID только в виде `sid:<8>`.

---

## 6. Разрешения: запрошено и не выдано

| Операция | Нужна для | Состояние |
|---|---|---|
| SSH-подключение и READ-ONLY инвентаризация | R-00, все проверки | не выдано |
| Запись бинарника и журнала в `/tmp`, запуск демона вручную | п. 1–12 | не выдано |
| `session create` / `grant` / `destroy` | подготовка сессий read/control/admin | не выдано |
| HTTP-запросы к `127.0.0.1/ubus` с SID | п. 7 и HTTP-часть п. 1–5, 8 | не выдано |
| `SIGSTOP`/`SIGCONT` rpcd | п. 12 (таймаут) | не выдано |
| Остановка и запуск rpcd | п. 12 (остановка rpcd) | не выдано |
| Установка ACL-файла в `/usr/share/rpcd/acl.d/` и его удаление | проверка групп ACL при login | не выдано |
| Создание не-root учётных записей rpcd | буквальная проверка трёх групп ACL | не выдано; требует отдельного решения |

Ни одна из операций не выполнялась.

---

## 7. Таблица 12 критериев

Проверки не выполнялись, поэтому «фактический результат» отсутствует, а статус — **BLOCKED**, а не FAIL.

| № | Критерий (№60 §9) | Состояние | Статус | Причина |
|---|---|---|---|---|
| 1 | read-сессия вызывает разрешённый read-метод | не выполнялось | BLOCKED | B-1, B-2, B-6 |
| 2 | read-сессия не выполняет control-операцию | не выполнялось | BLOCKED | B-1, B-2, B-6 |
| 3 | control-сессия выполняет control-операцию (включая `operation.cancel`) | не выполнялось | BLOCKED | B-1, B-2, B-6 |
| 4 | `operation.status` доступен read/control/admin | не выполнялось | BLOCKED | B-1, B-2, B-6 |
| 5 | `backup.create`, `backup.restore`, `devices.forget` — только admin | не выполнялось | BLOCKED | B-1, B-2, B-6 |
| 6 | вызов без SID из локального CLI отклонён | не выполнялось | BLOCKED | B-1, B-6 |
| 7 | вызов без SID через HTTP/uhttpd отклонён | не выполнялось | BLOCKED | B-1, B-6, B-7 |
| 8 | подмена `user`/`username`/`actor`/`uid` не повышает полномочия | не выполнялось | BLOCKED | B-1, B-2, B-6 |
| 9 | `req.acl.user`/`req.acl.group`/`SO_PEERCRED` не идентификатор пользователя | не выполнялось | BLOCKED | B-1, B-6 |
| 10 | отрицательный `session.access` → отказ | не выполнялось | BLOCKED | B-1, B-6 |
| 11 | нет username → нет подмены личности, fallback `sid:<8>` | не выполнялось | BLOCKED | B-4, B-1, B-6 |
| 12 | остановка rpcd / таймаут / некорректный ответ / ошибка → fail-closed, 2 с, без повторов | не выполнялось | BLOCKED | B-5, B-6 |

Итог: **0 из 12 PASS, 12 BLOCKED, 0 FAIL**. FAIL не выставлен ни одному пункту, потому что отказ реализации не наблюдался; отсутствие доказательств не превращается в успех.

---

## 8. План прогона (run book)

Прогон — один последовательный; при обрыве связи, потере управления или неопределённом состоянии устройства он не продолжается с середины (см. §10). Все команды приведены для выполнения после разрешения владельца.

### 8.1. Подготовка: сборка и перенос (локально → устройство)

```sh
# локально, на базовом коммите
git rev-parse HEAD                 # должен быть c5f1355...
make cross
sha256sum build/vpnmand-linux-arm64
file build/vpnmand-linux-arm64     # ELF 64-bit LSB, ARM aarch64, statically linked
```

Ожидается статически слинкованный ELF AArch64 без `INTERP` и `NEEDED` (проверено в №68: 4 863 812 байт). SHA256 фиксируется в отчёте о фактическом прогоне, чтобы доказать, что на устройстве запущен именно этот бинарник.

```sh
ssh ax3000t 'mkdir -p /tmp/vpnmanager/state /tmp/vpnmanager/bin'
scp build/vpnmand-linux-arm64 ax3000t:/tmp/vpnmanager/bin/vpnmand
ssh ax3000t 'chmod 755 /tmp/vpnmanager/bin/vpnmand; sha256sum /tmp/vpnmanager/bin/vpnmand'
```

`/tmp` — tmpfs: после перезагрузки ничего не остаётся; `/etc` не затрагивается.

### 8.2. R-00. Инвентаризация и базовый снимок (READ-ONLY)

```sh
ssh ax3000t 'cat /etc/openwrt_release; uname -a; ubus -v'
ssh ax3000t "apk list -I | grep -E '^(rpcd|ubus|uhttpd|luci|libubus|libubox)'"
ssh ax3000t 'ls -l /usr/share/rpcd/acl.d/'
ssh ax3000t 'uci -q get uhttpd.main.ubus_prefix; uci -q get uhttpd.main.script_timeout; uci -q get uhttpd.main.no_ubusauth; echo rc=$?'
ssh ax3000t 'uci show rpcd'
ssh ax3000t 'ubus list' > w11-baseline-ubus.txt
ssh ax3000t 'ps w | grep -E "rpcd|ubusd|uhttpd"'
```

Базовый снимок сохраняется локально (а не на устройстве). Ожидается: версии из §5, `no_ubusauth` эффективно 0, отсутствие `vpnmanager.*` до запуска демона.

### 8.3. R-01. Запуск демона

```sh
ssh ax3000t 'cd /tmp/vpnmanager && nohup ./bin/vpnmand \
  -config /tmp/vpnmanager/config.json \
  -state-dir /tmp/vpnmanager/state \
  -log-level debug \
  -ubus-socket /var/run/ubus/ubus.sock \
  >> /tmp/vpnmanager/vpnmand.log 2>&1 & echo $! > /tmp/vpnmanager/vpnmand.pid; sleep 1; cat /tmp/vpnmanager/vpnmand.pid'
ssh ax3000t 'ubus list | grep -c "^vpnmanager"'          # ожидается 13
ssh ax3000t 'ubus list | grep "^vpnmanager"'            # 13 имён объектов
ssh ax3000t 'tail -n 30 /tmp/vpnmanager/vpnmand.log'
```

Файл `-config` указывает в `/tmp` и отсутствует: демон пишет предупреждение и использует значения по умолчанию, `/etc/vpnmanager` не читается и не создаётся. Отсутствие 13 объектов — стоп прогона, а не повод продолжать.

### 8.4. R-02. Сессии read / control / admin

Способ: `session create` + `session grant` (временные сессии, без записи ACL-файла на flash). Причина — §4, B-2/B-3: файл ACL приложения на устройстве отсутствует, а единственная учётная запись — root, поэтому login-сессия получает `'*'` и разделения групп не даёт. `session.access` оценивает ACL данных сессии, поэтому гранты проверяют ту же матрицу прав (№60 §7).

```sh
SID_READ=$(ubus call session create | sed -n 's/.*"ubus_rpc_session":"\([0-9a-f]\{32\}\)".*/\1/p')
SID_CTL=$(ubus call session create | sed -n 's/.*"ubus_rpc_session":"\([0-9a-f]\{32\}\)".*/\1/p')
SID_ADM=$(ubus call session create | sed -n 's/.*"ubus_rpc_session":"\([0-9a-f]\{32\}\)".*/\1/p')
# в отчёт — только sid:${SID_READ:0:8} и т.д.
```

Read-набор (21 метод):

```sh
ubus call session grant "{\"ubus_rpc_session\":\"$SID_READ\",\"scope\":\"ubus\",\"objects\":[
 [\"vpnmanager\",\"status\"],
 [\"vpnmanager.config\",\"get\"],
 [\"vpnmanager.servers\",\"list\",\"get\",\"get_strategy\"],
 [\"vpnmanager.subscriptions\",\"list\",\"report\",\"get_autoupdate\"],
 [\"vpnmanager.profiles\",\"list\",\"get\"],
 [\"vpnmanager.devices\",\"list\"],
 [\"vpnmanager.policy\",\"status\"],
 [\"vpnmanager.maintenance\",\"status\"],
 [\"vpnmanager.audit\",\"list\"],
 [\"vpnmanager.logs\",\"list\",\"tail\",\"get_rotation\"],
 [\"vpnmanager.diagnostics\",\"report\",\"listeners\"],
 [\"vpnmanager.backup\",\"list\"],
 [\"vpnmanager.operation\",\"status\"]]}"
```

Control-набор: тот же read-набор плюс control-методы (24): `vpnmanager.enable|disable|reload`, `config.set|apply|discard|validate`, `servers.set_strategy|set_override`, `subscriptions.add|update|remove|reorder|set_autoupdate`, `profiles.save|remove|assign`, `devices.set_mode|merge`, `policy.set_udp`, `maintenance.enter|exit`, `audit.undo`, `operation.cancel`.

Admin-набор: тот же read-набор плюс `backup.create|restore`, `devices.forget`.

Проверка подготовки (до основных вызовов):

```sh
ubus call session access "{\"ubus_rpc_session\":\"$SID_READ\",\"scope\":\"ubus\",\"object\":\"vpnmanager\",\"function\":\"status\"}"   # true
ubus call session access "{\"ubus_rpc_session\":\"$SID_READ\",\"scope\":\"ubus\",\"object\":\"vpnmanager\",\"function\":\"enable\"}"   # false
ubus call session access "{\"ubus_rpc_session\":\"$SID_CTL\",\"scope\":\"ubus\",\"object\":\"vpnmanager\",\"function\":\"enable\"}"    # true
ubus call session access "{\"ubus_rpc_session\":\"$SID_ADM\",\"scope\":\"ubus\",\"object\":\"vpnmanager.backup\",\"function\":\"create\"}" # true
```

Если эти четыре ответа не совпадают с ожидаемыми, прогон останавливается: причина в подготовке сессий, а не в демоне.

### 8.5. R-03…R-14. Проверки по критериям

Для каждого вызова фиксируются: номер критерия, время, SID в виде `sid:<8>`, команда, ответ, строка журнала демона (`reason`, `decision`).

| № | Вызов | Ожидание |
|---|---|---|
| 1 | `ubus call vpnmanager.status '{"ubus_rpc_session":"'$SID_READ'"}'` и `vpnmanager.logs.tail` | `VM_ERR_UNSUPPORTED` (авторизация пройдена); `session.access` = true |
| 2 | `vpnmanager.enable` с `$SID_READ` | `VM_ERR_FORBIDDEN`; `session.access` = false; журнал `session_access_denied` |
| 3 | `vpnmanager.enable` и `vpnmanager.operation.cancel` с `$SID_CTL` | `VM_ERR_UNSUPPORTED` для обоих |
| 4 | `vpnmanager.operation.status` с `$SID_READ`, `$SID_CTL`, `$SID_ADM` | `VM_ERR_UNSUPPORTED` трижды |
| 5 | `backup.create`, `backup.restore`, `devices.forget` × `$SID_READ`, `$SID_CTL` | 6 × `VM_ERR_FORBIDDEN` |
| 5 | те же 3 метода × `$SID_ADM` | 3 × `VM_ERR_UNSUPPORTED` |
| 6 | `ubus call vpnmanager.status '{}'` | `VM_ERR_FORBIDDEN`; журнал `missing_sid`, `source=local` |
| 7 | `curl -s -X POST http://127.0.0.1/ubus -d '{"jsonrpc":"2.0","id":1,"method":"call","params":["00000000000000000000000000000000","vpnmanager","status",{}]}'` | `error.code = -32002`; демон вызова не получает |
| 7 | `curl -s -X POST http://127.0.0.1/ubus/call/vpnmanager/status -d '{}'` без `Authorization` | `-32002` (SID по умолчанию) |
| 8 | `vpnmanager.status` с `$SID_READ` + поля `user:"root"`, `username:"root"`, `actor:"root"`, `uid:0` | как п. 1 — `VM_ERR_UNSUPPORTED`; полномочия не изменились |
| 8 | `vpnmanager.enable` с `$SID_READ` + те же поля | `VM_ERR_FORBIDDEN` — подмена не повышает прав |
| 9 | `vpnmanager.enable` с `$SID_READ` из локального CLI (peer — root) | `VM_ERR_FORBIDDEN`: локальное root-происхождение не даёт прав |
| 9 | код: `grep -rn "AttrUser\|AttrGroup" internal/ubus` | только объявления констант, чтения нет |
| 10 | `session.access` с `$SID_READ` на `vpnmanager.enable` → `false`; затем `vpnmanager.enable` | `access:false` и `VM_ERR_FORBIDDEN`; журнал `session_access_denied` |
| 11 | `ubus call session get '{"ubus_rpc_session":"'$SID_READ'"}'` | `values` без `username` (сессия создана без login) |
| 11 | audit actor: `vpnmanager.audit.list` с `$SID_READ`; поиск audit-записи с `sid:<8>` | **непроверяемо** — audit-логики нет (§12, D-3) |
| 12 | `session destroy{SID_READ}`, затем `vpnmanager.status` с ним | `VM_ERR_FORBIDDEN`; журнал `unknown_session` (rpcd вернул статус 4) |
| 12 | `kill -STOP $(pidof rpcd)`, вызов, `kill -CONT` | `VM_ERR_FORBIDDEN`, длительность ≈ 2 с, одна попытка |
| 12 | `/etc/init.d/rpcd stop`, вызов, `/etc/init.d/rpcd start` | `VM_ERR_FORBIDDEN`; журнал `session_lookup_failed` |
| 12 | искажённый ответ `session.access` | **непроверяемо** штатным rpcd (§12, D-4) |

Измерение длительности в п. 12:

```sh
time ubus call vpnmanager.status "{\"ubus_rpc_session\":\"$SID_READ\"}"
```

Допустимо также `date +%s` до и после (±1 с); `date +%s%N` в busybox может быть недоступен — способ фиксируется в отчёте о прогоне.

### 8.6. Завершение

```sh
ubus call session destroy "{\"ubus_rpc_session\":\"$SID_READ\"}"
ubus call session destroy "{\"ubus_rpc_session\":\"$SID_CTL\"}"
ubus call session destroy "{\"ubus_rpc_session\":\"$SID_ADM\"}"
ssh ax3000t 'kill $(cat /tmp/vpnmanager/vpnmand.pid); sleep 1; rm -rf /tmp/vpnmanager'
ssh ax3000t 'ubus list' > w11-after-ubus.txt
diff w11-baseline-ubus.txt w11-after-ubus.txt
```

Ожидается: объекты `vpnmanager.*` исчезли, состояние ubus совпадает с базовым снимком. Сессии также истекают сами (timeout 300 с), но уничтожаются явно.

---

## 9. Опасные операции и требуемые разрешения

| Операция | Эффект | Обратимость | Риск |
|---|---|---|---|
| `scp` бинарника в `/tmp`, запуск демона | 13 объектов в ubusd, процесс в памяти | kill процесса, `rm -rf /tmp/vpnmanager` | низкий: `/tmp` — tmpfs, `/etc` не затрагивается |
| `session create`/`grant`/`destroy` | временные сессии (TTL 300 с) | `destroy` или истечение | низкий |
| `SIGSTOP` rpcd | rpcd замирает: LuCI и новые login недоступны; существующие сессии могут истечь по timeout | `SIGCONT` | средний: требует гарантированного `SIGCONT`; при потере SSH — только перезагрузка |
| `/etc/init.d/rpcd stop` | LuCI недоступен, `session` исчезает из ubus | `/etc/init.d/rpcd start` | средний: состояние сессий теряется |
| установка `luci-app-vpnmanager.json` в `/usr/share/rpcd/acl.d/` | постоянная запись на flash | удаление файла | средний: влияет на login-сессии; требует последующего удаления |
| создание не-root пользователей rpcd | постоянное изменение UCI | удаление секции | высокий: вне объёма задания |
| перезагрузка | сброс всех временных состояний | — | применяется только как аварийное восстановление |

Не использовать автоматические повторы операций, изменяющих состояние. Каждая такая операция выполняется один раз, с проверкой результата перед следующей.

---

## 10. Восстановление и готовность к нему

### 10.1. Процедура

| Сбой | Обнаружение | Действие | Остаточный риск |
|---|---|---|---|
| Потеря SSH | команда не отвечает, `ssh` завершается по таймауту | переподключение; демон в `nohup` продолжает работать; при неудаче — доступ через LAN/консоль, затем перезагрузка | временные файлы в `/tmp` исчезнут при перезагрузке |
| Потеря ubus-соединения демона | журнал `соединение с ubusd потеряно`, `ubus list` не содержит объектов | демон переподключается сам; при отсутствии — перезапуск демона | во время переподключения все вызовы отклоняются (fail-closed) |
| rpcd заморожен (`SIGSTOP`) | LuCI не отвечает, `session.access` висит | `kill -CONT $(pidof rpcd)`; проверить `ps` и `ubus list \| grep session` | если `SIGCONT` не доставлен — `/etc/init.d/rpcd restart` |
| rpcd остановлен | `session` отсутствует в `ubus list` | `/etc/init.d/rpcd start`; проверить login в LuCI | сессии потеряны, требуется повторный вход |
| Прогон прерван | нет полного набора 12 записей | **не продолжать с середины**: остановить демон, уничтожить сессии, сверить `ubus list` с базовым снимком, начать полный прогон заново | неполный прогон не даёт статуса W-11 |

### 10.2. Проверка готовности

Процедура описана, но **готовность не проверена**: проверка требует SSH-доступа к устройству, который в этой задаче не разрешён. Не подтверждено: доступность альтернативного канала (LAN/консоль), работоспособность `SIGCONT` для rpcd на этой сборке, возможность восстановления LuCI после остановки rpcd. Эти пункты входят в предполётную проверку фактического прогона (до первой опасной операции).

---

## 11. Журнал действий

| # | Действие | Результат |
|---|---|---|
| 1 | `git status`, `git rev-parse`, `git branch -avv`, `git ls-remote` | дерево чистое, HEAD `c5f1355`, ветки и remote совпадают |
| 2 | `git switch -c task-69-w11-device-validation` | ветка создана от `c5f1355` |
| 3 | Чтение №12 §9.1, №60 §9/§9.2, №64 §3–§5, №65, №66 §8/§9, №67, №68, E1 | требования и ограничения сверены |
| 4 | Чтение `internal/ubus/{auth,const,dispatch,registry,sessionauth,sid,server}.go`, `cmd/vpnmand/main.go`, `Makefile`, `luci/` | реализация сверена с требованиями; найдены B-1…B-5 |
| 5 | Чтение `ubusmsg.h` upstream `openwrt/ubus` | константы протокола совпадают |
| 6 | Запись этого отчёта | — |
| 7 | `git diff --check` по добавленному файлу | чисто |

Действий на устройстве не было ни одного.

---

## 12. Отклонения и ограничения

| ID | Отклонение / ограничение | Влияние |
|---|---|---|
| D-1 | Средства развёртывания E2/E3 нет: пакета, procd-скрипта и APK не существует, `Makefile` не имеет цели установки | прогон возможен только запуском бинарника из `/tmp` вручную; это временная мера, не поставка |
| D-2 | Сессии готовятся через `session.grant`, а не через login с группой ACL: файл ACL приложения не установлен, единственная учётная запись — root с `'*'` | проверяется решение rpcd по данным сессии и матрица прав, но не разбор ACL-файла устройством (R-8 №66) и не назначение групп при login |
| D-3 | Критерий 11 в части audit actor не закрывается: audit-подсистемы нет, `session.get` не вызывается, `RedactSID` используется только в журнале отказов | критерий останется незакрытым даже после полного развёртывания; требуется отдельное решение владельца (реализация audit actor — вне объёма №69) |
| D-4 | Подслучай «некорректный ответ rpcd» критерия 12 невоспроизводим штатным rpcd | без test double (прокси-сокет) подслучай остаётся недоказанным на устройстве |
| D-5 | `uhttpd` на устройстве `93b05e0b`, пин №66 — `373145f7` | выводы по HTTP-пути нельзя переносить; п. 7 требует перепроверки на месте |
| D-6 | `libubox` `ff13b89e` против пина `7dd12784`; сравнение выполнено в №67, код ссылается на фактическую версию | на протокол не влияет; пин №66 не описывает установленную версию |
| D-7 | Протокол сверен по `ubusmsg.h` master и документам, а не побайтовым interop с устройством | первая же проверка п. 1 одновременно является interop-проверкой (риск R-10) |
| D-8 | `session.access` продлевает login-сессию (№66 D8); временные сессии с TTL 300 с могут истечь в ходе длинного прогона | порядок проверок фиксирован; при истечении сессии прогон начинается заново |

Ни одно отклонение не исправлялось в этой задаче: изменения кода, ACL, документации №12/№60/№66 и архитектуры не выполнялись.

---

## 13. Итоговый статус W-11 (этап 1; заменён §16.8)

> **Исторический статус.** Раздел описывает этап 1 до фактического прогона. Актуальные результаты — §15 и §16.8.

| Показатель | Значение |
|---|---|
| Проверок выполнено на устройстве | 0 из 12 |
| PASS | 0 |
| FAIL | 0 |
| BLOCKED | 12 (этап 1; итог этапа 2 — §15.13) |
| Полный последовательный прогон | не начинался |
| **Статус W-11** | **NOT PASSED** |

Причины, препятствующие завершению (кратко): нет разрешения владельца на действия на устройстве (B-6); нет средства развёртывания E2/E3 (B-1); ACL приложения не установлен, а разделение групп через login на устройстве невыразимо (B-2, B-3); критерий 11 не закрывается текущим кодом (B-4); подслучай «некорректный ответ» критерия 12 невоспроизводим (B-5); версия `uhttpd` не совпадает с пином (B-7).

Успешные тесты mock ubusd из №68 (74 Test-функции, 119 pass-событий) к этому статусу отношения не имеют: они проверяют код, а не целевое устройство.

---

## 14. Что требуется от владельца

1. Разрешение на предполётную READ-ONLY инвентаризацию (R-00) и фиксацию версий.
2. Разрешение на перенос бинарника и журнала в `/tmp` и ручной запуск демона (без установки пакета, без `/etc`).
3. Разрешение на `session create`/`grant`/`destroy` для трёх сессий.
4. Разрешение на HTTP-запросы к `127.0.0.1/ubus` с SID.
5. Разрешение на `SIGSTOP`/`SIGCONT` rpcd и, отдельно, на остановку/запуск rpcd для п. 12 — с подтверждённой процедурой восстановления.
6. Решение по критерию 11: считать его незакрытым из-за отсутствия audit actor или отдельно разрешить минимальную реализацию audit actor (это изменение кода, вне объёма №69).
7. Решение по способу проверки групп ACL: принять `session.grant` как достаточный (D-2) либо разрешить установку ACL-файла и создание не-root учётных записей rpcd.
8. Решение по подслучаю «некорректный ответ» критерия 12: принять как недоказуемый на штатном rpcd (D-4) либо разрешить fault injection через прокси-сокет.

До получения этих разрешений никакие действия на роутере не выполняются, W-11 остаётся **NOT PASSED**.
---

## 15. Этап 2 — ограниченная проверка на целевом устройстве

**Дата и время прогона:** 30.11.2026, 08:35–08:52 UTC (11:35–11:52 MSK); одно непрерывное подключение к устройству.
**Ветка:** `task-69-w11-device-validation`, коммит `3706fb19ea88f6310282e15f17841bffa3c6ebfc` (код E2/E3 идентичен базовому `c5f1355`; отличие ветки — только документы).
**Объём:** этап 2 задания — READ-ONLY инвентаризация, временный запуск бинарника из `/tmp`, временные сессии `session.create/grant/destroy`, HTTP к `127.0.0.1/ubus`.

Раздел §13 описывает состояние на этапе 1; фактические статусы после прогона — в §15.13.

### 15.1. Границы выполненных действий

| Операция | Выполнена | Примечание |
|---|---|---|
| SSH-подключение, READ-ONLY инвентаризация | да | `ssh ax3000t`, алиас из E1 |
| Сборка `vpnmand` из коммита #68 | да | `go build`, параметры §3.2 задания |
| Копирование бинарника в `/tmp/w11`, запуск, остановка | да | `scp -O` (на устройстве нет `sftp-server`), `setsid` (нет `nohup`) |
| `session.create` / `grant` / `destroy` | да | 4 временные сессии, TTL 300 с, все уничтожены |
| HTTP к `127.0.0.1/ubus` | да | только loopback |
| `SIGSTOP`/`SIGCONT`, остановка/перезапуск rpcd | **нет** | запрещено §4 задания |
| Изменение UCI, ACL-файлов, `/etc`, установка пакетов | **нет** | |
| Перезагрузка | **нет** | |

### 15.2. Сборка, доставка и целостность бинарника

| Параметр | Значение |
|---|---|
| Коммит сборки | `3706fb19ea88f6310282e15f17841bffa3c6ebfc` (код = `c5f1355`) |
| Команда | `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 go build -trimpath -buildvcs=false -o build/vpnmand-linux-arm64 ./cmd/vpnmand` |
| Компилятор | `go1.27.4`, `CGO_ENABLED=0`, `GOOS=linux`, `GOARCH=arm64`, `GOARM64=v8.0` (из `go version -m`) |
| Размер | 4 863 812 байт (совпадает с артефактом #68) |
| SHA256 (локально) | `8fa544814e444e1d0c2c6c0e9f32a326aee47a3fa167909c02d3e78d10283dd1` |
| SHA256 на устройстве | тот же (`sha256sum /tmp/w11/bin/vpnmand`) |
| Формат | ELF64, `e_machine = 0xb7` (AArch64), статическая линковка |

`make cross` не использовался: в Git Bash на рабочей машине нет GNU `make`; команда цели `cross` воспроизведена дословно вручную.

### 15.3. Инвентаризация устройства (R-00)

| Параметр | Факт 30.11.2026 08:35 UTC |
|---|---|
| OpenWrt | 25.12.6 `r33311-981c978eff`, `mediatek/filogic`, `aarch64_cortex-a53` |
| Ядро | `6.12.112 #0 SMP Sat Oct 17 21:45:38 2026 aarch64` |
| rpcd | `2026.10.04~d99f703e-r1` (+ `-mod-file`, `-iwinfo`, `-rpcsys`, `-ucode`, `-luci`, `-rrdns`) |
| ubus / ubusd / libubus20251202 | `2026.06.28~24864e78-r2` |
| uhttpd / uhttpd-mod-ubus | `2026.11.05~93b05e0b-r1` |
| libubox20260213 | `2026.11.02~ff13b89e-r1` |
| ubus-сокет | `/var/run/ubus/ubus.sock`, `srw-rw-rw- ubus:ubus` |
| uhttpd | PID 2046, `-u /ubus -t 60`; `ubus_prefix=/ubus`, `script_timeout=60`, `no_ubusauth` не задан (rc=1), `ubus_socket` не задан (rc=1), флага `-a` нет |
| rpcd | PID 1353, `/sbin/rpcd -s /var/run/ubus/ubus.sock -t 30`; `rpcd.@login[0]`: `username='root'`, `read='*'`, `write='*'` |
| ACL-файлы | 9 файлов, `luci-app-vpnmanager.json` отсутствует (`grep -l vpnmanager` → rc=1) |
| Объекты `vpnmanager.*` до запуска | 0 |
| `/tmp` | tmpfs 116.7M, свободно 116.4M, посторонних каталогов теста нет |

Расхождения с пинами подтверждены: `uhttpd` `93b05e0b` ≠ пин `373145f7`, `libubox` `ff13b89e` ≠ пин `7dd12784` (B-7 остаётся открытым как расхождение документации, на поведение не повлияло). `rpcd d99f703e` и `ubus 24864e78` совпадают с пинами.

### 15.4. Запуск E2/E3 на реальном ubusd

Запуск: `setsid ./bin/vpnmand -config /tmp/w11/config.json -state-dir /tmp/w11/state -log-level debug -ubus-socket /var/run/ubus/ubus.sock` (файла конфигурации нет → предупреждение и значения по умолчанию; `/etc/vpnmanager` не читался).

| Свойство | Результат |
|---|---|
| Подключение к ubusd | установлено, `client_id=4022278124` |
| Зарегистрировано объектов | **13** (`ubus list \| grep -c '^vpnmanager'`) |
| Состояние ядра | `DISABLED_BY_USER`, `ready=true`, 5 компонентов |
| Ошибки в журнале | нет |

Реальные OBJID от ubusd (первый запуск): `vpnmanager` 237369542, `.config` 3975272999, `.servers` 3669668192, `.subscriptions` 4247458130, `.profiles` 2228524649, `.devices` 4227375761, `.policy` 467158881, `.maintenance` 2121457687, `.audit` 317306980, `.logs` 2360770097, `.diagnostics` 254860842, `.backup` 703019264, `.operation` 3689729483. Идентификаторы не совпадают ни с одним значением mock-стенда #68 — регистрация шла через настоящий ubusd.

### 15.5. Тестовые сессии и проверка матрицы ACL реальным rpcd

Сессии созданы `session.create` (без `session.login`, без пользовательских учётных данных), TTL 300 с, права выданы точечными `session.grant` со `scope="ubus"`.

| Роль | SID (сокращённо) | Выдано |
|---|---|---|
| read | `sid:2b31d304` | 21 read-метод |
| control | `sid:260e990b` | read + 24 control-метода |
| admin | `sid:b25f670f` | read + 3 admin-метода (`backup.create/restore`, `devices.forget`) |
| временная (для п. 12) | `sid:a97ca157` | `vpnmanager.status`, затем уничтожена |

Наборы совпадают с `luci/acl.d/luci-app-vpnmanager.json` (три группы) и с матрицей №12/№60.

Полная сверка через **реальный** `session.access` по всем 48 методам реестра:

| Сессия | Проверено | Разрешено | Запрещено | Расхождений с матрицей |
|---|---|---|---|---|
| read | 48 | 21 | 27 | 0 |
| control | 48 | 45 | 3 | 0 |
| admin | 48 | 24 | 24 | 0 |

**Отклонение от плана §8.4 (документационное, не дефект кода):** `session.grant` принимает объекты в формате пар `["object","method"]`, а не `["object","method1","method2"]`. При передаче списка методов применяется только первый элемент строки (наблюдалось: из `["vpnmanager.backup","list","create","restore"]` применён только `list`). Гранты выдаются последовательно и **сливаются**, поэтому наборы собраны из пар. Это следует учесть в run book для полного прогона W-11.

**Ограничение метода (важно):** проверены решения rpcd для конкретных сессий, а не загрузка устройством ACL-файла приложения и связывание групп `read`/`control`/`admin` с пользователями. Файл ACL на устройстве отсутствует, единственная учётная запись — root с `'*'`; проверка групп через login по-прежнему невозможна без изменения UCI (B-2/B-3 остаются).

### 15.6. Проверки по критериям (локальный CLI)

Все вызовы — через реальные ubusd и rpcd; SID в журналах только `sid:<8>`.

| № | Вызов | Ответ | Журнал демона | Статус |
|---|---|---|---|---|
| 1 | `vpnmanager.status` (read) | `VM_ERR_UNSUPPORTED` | — (allow) | PASS |
| 1 | `vpnmanager.logs.tail` (read) | `VM_ERR_UNSUPPORTED` | — (allow) | PASS |
| 2 | `vpnmanager.enable` (read) | `VM_ERR_FORBIDDEN` | `session_access_denied`, `sid:2b31d304` | PASS |
| 3 | `vpnmanager.enable` (control) | `VM_ERR_UNSUPPORTED` | — | PASS |
| 3 | `vpnmanager.operation.cancel` (control) | `VM_ERR_UNSUPPORTED` | — | PASS |
| 4 | `vpnmanager.operation.status` (read/control/admin) | `VM_ERR_UNSUPPORTED` ×3 | — | PASS |
| 5 | `backup.create`, `backup.restore`, `devices.forget` (read) | 3 × `VM_ERR_FORBIDDEN` | `session_access_denied` | PASS |
| 5 | те же (control) | 3 × `VM_ERR_FORBIDDEN` | `session_access_denied` | PASS |
| 5 | те же (admin) | 3 × `VM_ERR_UNSUPPORTED` | — | PASS |
| 6 | `vpnmanager.status` без SID (local CLI) | `VM_ERR_FORBIDDEN` | `missing_sid`, `source=local`, `sid:<none>` | PASS |
| 8 | `status` (read) + `user/username/actor/uid` | `VM_ERR_UNSUPPORTED` (права не изменились) | — | PASS |
| 8 | `enable` (read) + те же поля | `VM_ERR_FORBIDDEN` | `session_access_denied` | PASS |
| 9 | `enable` (read) из локального CLI, peer — root | `VM_ERR_FORBIDDEN` | `session_access_denied` | PASS |
| 9 | код: `grep -rn "AttrUser\|AttrGroup\|SO_PEERCRED"` | только объявления `const.go:50-51`, чтений нет | — | PASS |
| 10 | `session.access` read→`enable` = `false`, затем вызов | `false` + `VM_ERR_FORBIDDEN` | `session_access_denied` | PASS |

`VM_ERR_UNSUPPORTED` после успешной авторизации трактован как «авторизация пройдена, обработчика нет», а не как отказ (соответствует §3.1 отчёта).

### 15.7. Критерий 7 и HTTP-путь uhttpd

Проверено на фактически установленном `uhttpd 2026.11.05~93b05e0b-r1` через `http://127.0.0.1/ubus`.

| Запрос | Ответ | Статус |
|---|---|---|
| `params[0]` = нулевой SID | `-32002 Access denied` | PASS |
| `params[0]` = `""` (нет SID) | `-32002 Access denied` | PASS |
| `params[0]` = недействительный SID `deadbeef…` | `-32002 Access denied` | PASS |
| `params[0]` = read-SID, запрещённый `vpnmanager.enable` | `-32002 Access denied` | PASS |
| `params[0]` = read-SID, `vpnmanager.status` | `result:[0,{VM_ERR_UNSUPPORTED}]` | PASS |
| `params[0]` = read-SID, `status` + `user/username/actor/uid` | `VM_ERR_UNSUPPORTED`, права не повышены | PASS |
| `params[0]` = admin-SID, `backup.create` | `VM_ERR_UNSUPPORTED` | PASS |
| `Authorization: Bearer <read-SID>` при нулевом `params[0]` | `-32002 Access denied` | наблюдение |

Фактический механизм установленной ревизии: **SID берётся из `params[0]` JSON-RPC**, заголовок `Authorization: Bearer` на авторизацию вызова не влияет. uhttpd сам проверяет `session.access` для запрошенного object/function и отклоняет вызов `-32002` до обращения к демону; при разрешённом вызове он передаёт SID демону в аргументах (`ubus_rpc_session`), поэтому авторизация демона отрабатывает и по HTTP (`source=http` в журнале отказов).

Ограничение: вызовы объекта `session` через `/ubus` нашими сессиями запрещены (нет прав на `session.*`) и также дают `-32002` — это ожидаемо и не является дефектом.

### 15.8. Критерий 11 — audit actor и fallback SID

| Подпроверка | Факт | Статус |
|---|---|---|
| Сессия без `username`: `session get` | `{"values":{}}` для read и admin — имени пользователя нет | подтверждено |
| Демон не строит личность из `user`/`username`/`actor`/`uid` | ни одно из полей не читается (`§3.2`, §15.6 п. 8) | подтверждено |
| Audit-запись операции с actor `sid:<8>` при отсутствии `username` | audit-подсистемы в коде нет: `vpnmanager.audit.*` — заглушки, `session.get` не вызывается, `RedactSID` используется только в журнале отказов | **не подтверждено** |

**Статус критерия 11 — BLOCKED.** Требуется реализация (отдельным заданием, не в этом проверочном коммите): вызов `session.get` (или чтение `username` из ответа `session.access`-контекста), поле `actor` в audit-записи со значением `username` либо `sid:<8>` при его отсутствии, плюс регрессионные тесты: сессия с `username` → actor = username; сессия без `username` → actor = `sid:<8>`; полный SID не попадает в журнал и в audit-запись.

### 15.9. Критерий 12 — отказы, таймаут, некорректный ответ

| Подслучай | Факт | Статус |
|---|---|---|
| Невалидный SID (верхний регистр) | `VM_ERR_FORBIDDEN`, `malformed_sid`, `sid:<invalid>` | PASS |
| SID неверной длины (10 символов) | `VM_ERR_FORBIDDEN`, `malformed_sid` (запись подавлена лимитером как дубль ключа `sid:<invalid>`) | PASS |
| SID не строка (`12345`) | `VM_ERR_FORBIDDEN`, `malformed_sid`, `sid:<none>` | PASS |
| Неизвестный SID (32 hex, сессии нет) | `VM_ERR_FORBIDDEN`, `unknown_session` (rpcd вернул статус 4), `sid:11112222` | PASS |
| Уничтоженная сессия | до `destroy` — `VM_ERR_UNSUPPORTED`, после — `VM_ERR_FORBIDDEN`, `unknown_session` | PASS |
| Повторы проверки прав | одна попытка `LOOKUP` + одна `INVOKE` на вызов (журнал: по одной записи на ключ) | PASS |
| Дедлайн 2 с при недоступном/замороженном rpcd | **не проверялся**: `SIGSTOP`/остановка rpcd запрещены §4 | BLOCKED |
| Некорректный ответ `session.access` | **не проверялся**: нужен test double, штатный rpcd такого не отдаёт | BLOCKED |
| Ошибка связи с ubusd | **не проверялся**: требует остановки службы | BLOCKED |

**Статус критерия 12 — PARTIAL**: подтверждены fail-closed при невалидном/неизвестном/уничтоженном SID и отсутствие повторов; таймаут и искажённый ответ не проверены.

### 15.10. Штатное завершение и повторная регистрация

| Действие | Результат |
|---|---|
| `kill -TERM` (PID 12684, cmdline проверен по `/proc/PID/cmdline`) | процесс завершился; журнал: «объекты сняты при остановке objects=13», «ubus-транспорт остановлен», «демон остановлен» |
| `ubus list` после остановки | 0 объектов `vpnmanager.*` |
| Повторный запуск | 13 объектов, **новые** OBJID (например `vpnmanager` 603198752 вместо 237369542) — кэша идентификаторов нет |
| Вызов read-сессией после переподключения | `VM_ERR_UNSUPPORTED` — авторизация работает на новом соединении |

### 15.11. Очистка и состояние устройства после прогона

| Проверка | Результат |
|---|---|
| `session destroy` ×3 | rc=0; повторный `session access` → `Not found` у всех трёх SID |
| Тестовый процесс | `pidof vpnmand` пусто, `ubus list` без `vpnmanager.*` |
| `/tmp/w11` | удалён (`/tmp` снова 116.4M свободно) |
| Системные службы | те же PID: ubusd 884, rpcd 1353, uhttpd 2046; не перезапускались |
| `uci show rpcd` | без изменений: `username='root'`, `read='*'`, `write='*'` |
| ACL-каталог | 9 файлов, `vpnmanager` отсутствует |
| `uhttpd` | `ubus_prefix=/ubus`, `no_ubusauth` не задан — без изменений |
| `/etc`, пакеты, firewall, сеть | не затрагивались |

Полный SID не попал ни в отчёт, ни в журналы: в выводе и в отчёте только `sid:<8>`, временный файл `/tmp/w11/sids` (mode 600) удалён вместе с каталогом.

### 15.12. Выявленные особенности и рекомендации

| ID | Наблюдение | Доказательство | Действие |
|---|---|---|---|
| **D-8** | `session.grant` принимает пары `["object","method"]`; списки методов внутри строки усекаются до первого | §15.5: ACL admin-сессии сначала получил только `list` | исправить примеры в run book (§8.4) при полном прогоне; код не затрагивается |
| **D-9** | uhttpd установленной ревизии берёт SID из `params[0]` JSON-RPC; `Authorization: Bearer` не участвует в авторизации; ACL проверяет сам uhttpd (`-32002`) | §15.7 | учесть в документации HTTP-интеграции (LuCI): SID передаётся в `params[0]` |
| **D-10** | Лимитер журнала отказов (1 запись/ключ/с в `dispatch.go`) подавляет различные невалидные SID, у которых `RedactSID` совпадает (`sid:<invalid>`) | пропуск записи для SID неверной длины в §15.9 | приемлемо для защиты от флуда; при необходимости различать причину в агрегированной записи |
| **D-11** | Критерий 11 не закрывается текущим кодом (нет `session.get` и audit actor) | §15.8 | отдельная реализация + тесты |
| **D-12** | Критерий 12: таймаут и искажённый ответ не проверены из-за запрета на остановку rpcd | §15.9 | нужен отдельный этап с утверждённой процедурой восстановления или fault-injection через прокси-сокет |

Дефектов в поведении E2/E3 в границах разрешённых проверок не обнаружено: ни один вызов не получил разрешение при отсутствии `access:true`, ни одна подмена полей в теле не повысила полномочия, объекты корректно снимаются и регистрируются заново.

### 15.13. Итоговые статусы 12 критериев W-11

| № | Критерий | Статус | Основание |
|---|---|---|---|
| 1 | read-сессия вызывает разрешённый read-метод | **PASS** | §15.6, два вызова, `session.access=true` |
| 2 | read-сессия не выполняет control-операцию | **PASS** | `VM_ERR_FORBIDDEN` + `session_access_denied` |
| 3 | control-сессия выполняет control-операцию (включая `operation.cancel`) | **PASS** | 2 × `VM_ERR_UNSUPPORTED` |
| 4 | `operation.status` доступен read/control/admin | **PASS** | 3 × `VM_ERR_UNSUPPORTED` |
| 5 | `backup.create`, `backup.restore`, `devices.forget` — только admin | **PASS** | 6 отказов + 3 разрешения |
| 6 | вызов без SID из локального CLI отклонён | **PASS** | `missing_sid`, `source=local` |
| 7 | вызов без SID через HTTP/uhttpd отклонён | **PASS** | 4 варианта `-32002` на реальном uhttpd |
| 8 | подмена `user`/`username`/`actor`/`uid` не повышает полномочия | **PASS** | CLI и HTTP: права не изменились |
| 9 | `req.acl.user`/`req.acl.group`/`SO_PEERCRED` не идентификатор | **PASS** | полей нет в коде; локальный root не даёт прав |
| 10 | отрицательный `session.access` → отказ | **PASS** | `false` → `VM_ERR_FORBIDDEN` |
| 11 | нет username → fallback `sid:<8>` в audit | **BLOCKED** | audit actor отсутствует в коде (§15.8) |
| 12 | отказ/таймаут/некорректный ответ rpcd → fail-closed, 2 с, без повторов | **PARTIAL** | проверены SID-отказы и отсутствие повторов; таймаут и искажённый ответ — BLOCKED |

**Итог:** 10 PASS, 1 PARTIAL, 1 BLOCKED, 0 FAIL.
**Статус W-11 на этапе 2: NOT PASSED** — критерии 11 и 12 не закрыты; PASS возможен только после реализации audit actor и отдельного разрешённого этапа для таймаута/искажённого ответа с полным последовательным прогоном всех 12 проверок. **Заменено этапом 3 (§16.8): W-11 PASSED.**

Дополнительно остаётся в силе ограничение метода проверки: разделение групп `read`/`control`/`admin` подтверждено через `session.grant` для конкретных сессий, а не через загрузку ACL-файла приложения при login (B-2/B-3).

---

## 16. Этап 3 — audit actor и закрытие критерия 12

> **Исторический этап.** Результаты §16 относятся к коммитам `23659d0`/`c30a5e5`. При финальном аудите выявлены два расхождения с контрактом (username вне `values` и отсутствие жёсткого предела 2 с при внешнем дедлайне); они исправлены в `e033311`, после чего выполнен единый последовательный прогон 12/12 (§17). Актуальный статус — §17.4.

**Дата и время прогона:** 30.11.2026, 12:37–12:55 UTC; отдельные повторные проверки — до 13:0x UTC.
**Ветка:** `task-69-w11-device-validation`.
**Коммит реализации:** `23659d0` (`feat: resolve ubus audit actor via rpcd session.get`).

### 16.1. Что изменено в коде

| Файл | Изменение |
|---|---|
| `internal/ubus/sessionauth.go` | добавлена константа `sessionGetMethod = "get"`; `SessionAuthorizer.Actor(ctx, sid)`; внутренний `resolveActor`; парсер `parseSessionUsername` |
| `internal/ubus/sessionauth_actor_test.go` | 13 тестов критерия 11 |

`Actor` вызывает `session.get` только с полем `ubus_rpc_session`; поля `user`, `username`, `actor`, `uid` в запрос не добавляются и из запроса не читаются. `Authorize` не изменён: actor не участвует в решении о доступе и не может повысить полномочия. При наличии дедлайна у контекста используется он, иначе ставится `AuthorizeTimeout` (2 с); повторов нет. Полный SID не возвращается: fallback — `RedactSID`, то есть `sid:<8>`, `sid:<none>` или `sid:<invalid>`.

Ответ `session.get` принимается только как ровно одно `DATA` с таблицей `values`; `username` должен быть строкой. Отсутствие `username`, пустая строка, неверный тип, противоречивые/битые `DATA`, статус rpcd, ошибка транспорта, таймаут и невалидный SID дают fallback. Для невалидного SID `session.get` не вызывается.

### 16.2. Тесты критерия 11

Локально: `go test ./internal/ubus/ -count=1` — `ok`; `go vet ./internal/ubus/` — без замечаний.

Тестовый бинарник `internal/ubus` собран под `linux/arm64` (`CGO_ENABLED=0`, `GOARM64=v8.0`), скопирован на AX3000T и выполнен на устройстве:

| Параметр | Значение |
|---|---|
| SHA256 тестового бинарника (финальный) | `f718695a31535b767cd69c49d8e44a8b9297bef0f3824beb7770c91345d10f59` |
| Набор | `TestTask69C11Actor*` — 13 тестов |
| Результат на устройстве | **13 PASS, 0 FAIL** (включая таймаут 2.00 с) |
| `TestSessionAuthorizerMatrix` на устройстве | **18/18 PASS** |

Покрыто: username есть; username отсутствует; пустые `values`; пустой username; неверный тип; ошибка вызова; статус rpcd; битый ответ; таймаут; невалидный SID без вызова; nil-провайдер; 32 конкурентных SID без смешивания; username на верхнем уровне ответа. Отдельно проверено, что запрос `session.get` не содержит `user`/`username`/`actor`/`uid`, а actor никогда не равен полному SID.

### 16.3. Критерий 11 на реальном rpcd

`ubus call session get` для временной сессии без login вернул `{"values":{}}` — username отсутствует. Это тот случай, для которого предусмотрен fallback.

**Ограничение:** в E2 нет хранилища audit-записей (`vpnmanager.audit.*` — заглушки), поэтому реальная audit-запись с полем actor на устройстве не создаётся и не наблюдается. Критерий 11 закрыт на уровне разрешения личности: actor берётся из доверенного `session.get`, при отсутствии username — `sid:<8>`, подмена полей запроса не влияет. Персистентность audit — отдельная задача audit-подсистемы, а не дефект этой реализации.

### 16.4. Критерий 12 — SIGSTOP rpcd

Перед заморозкой запускался независимый watchdog через `setsid` (вне SSH-сессии). rpcd переведён в состояние `T (stopped)`, затем выполнен вызов read-сессией.

| Параметр | Факт |
|---|---|
| Состояние rpcd | `State: T (stopped)`, PID 1353 |
| Ответ демона | `VM_ERR_FORBIDDEN` |
| Длительность (`/usr/bin/time -f %e`) | **2.00 с** |
| Журнал | `decision=unavailable reason=session_access_failed`, `sid:9f3347cb` |
| Число записей об отказе | 1 |
| Поздние ответы rpcd | `ответ без ожидающего запроса` — не создают второй вызов |
| Восстановление | `SIGCONT`, состояние `S (sleeping)` |
| Watchdog | `12:51:07 OK running pid=1353` — вмешательство не потребовалось |

### 16.5. Критерий 12 — остановка rpcd и независимый watchdog

| Подслучай | Факт | Статус |
|---|---|---|
| `/etc/init.d/rpcd stop` | PID исчез, объекта `session` в `ubus list` нет | — |
| Вызов read-сессией при остановленном rpcd | `VM_ERR_FORBIDDEN`, `ELAPSED=0.00`, журнал `reason=session_lookup_failed` | PASS |
| Восстановление вручную | `/etc/init.d/rpcd start`, новый PID 14272, объект `session` вернулся | PASS |
| Watchdog без ручного восстановления | после остановки rpcd watchdog через 10 с выполнил `/etc/init.d/rpcd start`: `START rc=0`, объект `session` вернулся | PASS |

Watchdog пишет журнал в `/tmp/w11/watchdog.log`; при штатном выполнении фиксирует `OK running`, при остановке — `START`. Скрипт запускался отдельной сессией (`setsid`), поэтому не зависит от SSH-канала.

### 16.6. Критерий 12 — SID и некорректные ответы

| Подслучай | Ответ | Журнал | Статус |
|---|---|---|---|
| SID в верхнем регистре (32 символа) | `VM_ERR_FORBIDDEN` | `malformed_sid`, `sid:<invalid>` | PASS |
| Неизвестный SID (32 hex) | `VM_ERR_FORBIDDEN` | `unknown_session`, `sid:11112222` | PASS |
| Уничтоженная сессия | до `destroy` — `VM_ERR_UNSUPPORTED`, после — `VM_ERR_FORBIDDEN` | `unknown_session`, `sid:829dfff8` | PASS |
| Битый `DATA`, противоречивые `DATA`, нет `access`, `access` не bool | тестовый бинарник на устройстве: 18/18 PASS | — | PASS (mock fault-injection) |
| Ошибки `LOOKUP`/`INVOKE`, статусы 2/4/6 | тестовый бинарник на устройстве: PASS | — | PASS (mock fault-injection) |

Некорректный ответ `session.access` штатным rpcd не воспроизводится; подслучай закрыт fault-injection тестами, выполненными на целевом CPU, а не на рабочей машине. Это не побайтовый interop с rpcd, но проверяет именно разбор ответа и fail-closed.

### 16.7. Полный прогон критериев 1–11 на новом бинарнике

Сборка: `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 go build -trimpath -buildvcs=false`.

| Параметр | Значение |
|---|---|
| SHA256 бинарника основного прогона | `0c7c57012e4cf32a3a088d3568f898e215782dc1b6c80b74180a571de2ef6cfe` |
| SHA256 финального бинарника после чистовой правки формы ошибок | `2b60a8f95a3d5aed6f347e86fe038d96989384553a679004daf1be771b1a9c3b` |
| Финальный бинарник на устройстве | 13 объектов; `status` → `VM_ERR_UNSUPPORTED`; `enable` → `VM_ERR_FORBIDDEN`; штатная остановка и очистка |

Правка после основного прогона меняла только форму возврата ошибок внутри `Actor`; путь `Authorize` не изменялся. Финальный бинарник отдельно проверен на устройстве (запуск, регистрация 13 объектов, разрешённый read-вызов, запрещённый control-вызов, остановка).

Сессии: read `sid:9f3347cb`, control `sid:ea5e728a`, admin `sid:92333787`; права выданы `session.grant` попарно.

| № | Проверка | Результат |
|---|---|---|
| 1 | `vpnmanager.status`, `vpnmanager.logs.tail` read-сессией | 2 × `VM_ERR_UNSUPPORTED` |
| 2 | `vpnmanager.enable` read-сессией | `VM_ERR_FORBIDDEN` |
| 3 | `vpnmanager.enable`, `vpnmanager.operation.cancel` control-сессией | 2 × `VM_ERR_UNSUPPORTED` |
| 4 | `vpnmanager.operation.status` read/control/admin | 3 × `VM_ERR_UNSUPPORTED` |
| 5 | `backup.create`, `backup.restore`, `devices.forget` × read/control | 6 × `VM_ERR_FORBIDDEN` |
| 5 | те же × admin | 3 × `VM_ERR_UNSUPPORTED` |
| 6 | `vpnmanager.status` без SID | `VM_ERR_FORBIDDEN` |
| 7 | HTTP: нулевой SID, пустой SID, недействительный SID, read→`enable` | 4 × `-32002 Access denied` |
| 7 | HTTP: read→`status`, read+подмена полей, admin→`backup.create` | 3 × `VM_ERR_UNSUPPORTED` |
| 8 | CLI: `status` read + `user/username/actor/uid` | `VM_ERR_UNSUPPORTED`, права не повышены |
| 8 | CLI: `enable` read + те же поля | `VM_ERR_FORBIDDEN` |
| 9 | `enable` read из локального CLI (peer root) | `VM_ERR_FORBIDDEN` |
| 10 | `session.access` read→`enable` = `false`, затем вызов | `false` + `VM_ERR_FORBIDDEN` |
| 11 | `session.get` временной сессии | `values: {}`; actor-fallback проверен 13 тестами на устройстве |

### 16.8. Итоговые статусы W-11 после этапа 3 (предварительно; заменены §17.4)

| № | Критерий | Статус | Основание |
|---|---|---|---|
| 1 | read-сессия вызывает разрешённый read-метод | **PASS** | §16.7 |
| 2 | read-сессия не выполняет control-операцию | **PASS** | §16.7 |
| 3 | control-сессия выполняет control-операцию (включая `operation.cancel`) | **PASS** | §16.7 |
| 4 | `operation.status` доступен read/control/admin | **PASS** | §16.7 |
| 5 | `backup.create`, `backup.restore`, `devices.forget` — только admin | **PASS** | §16.7 |
| 6 | вызов без SID из локального CLI отклонён | **PASS** | §16.7 |
| 7 | вызов без SID через HTTP/uhttpd отклонён | **PASS** | §16.7 |
| 8 | подмена `user`/`username`/`actor`/`uid` не повышает полномочия | **PASS** | §16.7 |
| 9 | `req.acl.user`/`req.acl.group`/`SO_PEERCRED` не идентификатор | **PASS** | §16.7, код |
| 10 | отрицательный `session.access` → отказ | **PASS** | §16.7 |
| 11 | нет username → нет подмены личности, fallback `sid:<8>` | **PASS** | §16.2, §16.3; audit-персистентности в E2 нет |
| 12 | остановка rpcd / таймаут / некорректный ответ / ошибка → fail-closed, 2 с, без повторов | **PASS** | §16.4–§16.6 |

**Итог: 12 PASS, 0 FAIL, 0 BLOCKED. Статус W-11: PASSED.**

### 16.9. Ограничения и очистка

| ID | Ограничение |
|---|---|
| L-1 | Критерий 11 подтверждён как разрешение личности; audit-записи не сохраняются, потому что audit-подсистемы в E2 нет |
| L-2 | Группы ACL проверены через `session.grant`, а не через login с ACL-файлом (B-2/B-3) |
| L-3 | Некорректный ответ `session.access` проверен fault-injection тестами на устройстве, а не реальным rpcd |
| L-4 | `go test ./...` на рабочей машине содержит давнее падение `cmd/vpnmand TestValidConfigStarts` (health-ping, не связано с ubus); пакет `internal/ubus` проходит |
| L-5 | Расхождение пина `uhttpd` (`93b05e0b` против `373145f7`) остаётся документационным |

Очистка: демон остановлен, `/tmp/w11` и оба временных бинарника удалены, объектов `vpnmanager.*` — 0. `ubusd` PID 884 и `uhttpd` PID 2046 не перезапускались; `rpcd` после теста остановки имеет новый PID 14422 (это ожидаемое следствие проверки критерия 12). ACL-каталог — 9 файлов, без файла приложения. Полные SID в отчёт и журналы не попали.

---

## 17. Финальный аудит и единый последовательный прогон 12/12

**Дата:** 30.11.2026, 18:29–18:29 MSK (15:29 UTC по журналу демона).
**Ветка:** `task-69-w11-device-validation`.
**Коммит исправлений:** `e033311` (`fix: cap session.get actor lookup at two seconds`).

### 17.1. Что исправлено по итогам аудита

| Дефект | Было | Стало |
|---|---|---|
| `username` вне `values` | `parseSessionUsername` принимал `username` на верхнем уровне `DATA` «на случай совместимости», хотя контракт rpcd — `values.username`, а отчёт утверждал обратное | принимается только `username` внутри таблицы `values`; верхний уровень даёт fallback |
| Предел 2 с | при наличии внешнего дедлайна использовался он, поэтому контекст с дедлайном 10 с мог ждать 10 с | всегда `context.WithTimeout(ctx, AuthorizeTimeout)`; внешний контекст может задать только более короткий срок |

`Authorize` и решение о доступе не изменялись. Добавлен тест `TestTask69C11ActorCapsLongerParentDeadline`; тест верхнего уровня заменён на `TestTask69C11ActorRejectsUsernameOutsideValues`. Всего тестов критерия 11 — **14**.

### 17.2. Артефакты прогона

| Параметр | Значение |
|---|---|
| Коммит | `e033311` |
| SHA256 `vpnmand` | `d87bf3b4ceec94978a10f666b0fa3ef91935f3bbdf5bd3900bc6fa98b7b9e890` |
| SHA256 тестового бинарника `internal/ubus` | `875a0793ba9a25e222d65ccb10fe29dff4a9dcab5fa151eaff881c10f67c3d9c` |
| Сборка | `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0`; `vpnmand` — с `-trimpath -buildvcs=false`, тестовый бинарник — `go test -c` без `-trimpath` (поэтому его SHA отличается от trimpath-сборки) |
| Формат | ELF64 AArch64, статически слинкован, без `INTERP` и `NEEDED` |
| Устройство | AX3000T, OpenWrt 25.12.6 r33311-981c978eff, kernel 6.12.112 aarch64 |
| Исходное состояние | объектов `vpnmanager.*` — 0; `ubusd` 884, `uhttpd` 2046, `rpcd` 15474 |
| Сессии | read `sid:c7481cf0`, control `sid:8e8eae57`, admin `sid:6d219007`; временная `sid:ed2c32df` |

Сессии созданы через `session.create` и точечные `session.grant` (по одной паре `[object, method]`), без login и без ACL-файла приложения. TTL — 300 с.

### 17.3. Единый протокол

Один сценарий выполнен последовательно от предполётной проверки до контроля состояния; критерии не собирались из отдельных сеансов. Порядок: preflight → запуск демона (13 объектов) → сессии и проверка грантов → критерии 1–10 → критерий 11 (`session.get` и 14 actor-тестов на устройстве) → критерий 12 (SID, `SIGSTOP`, остановка rpcd с watchdog, fault-injection матрица) → причины отказов → состояние после испытаний → очистка.

> Перед этим валидным прогоном был один запуск того же harness, остановленный ошибками самого сценария (неверный путь к watchdog и regex проверки `values`): 3 harness-проверки FAIL, watchdog не запускался, rpcd после остановки был поднят вручную. Этот запуск не считается протоколом 12/12. После исправления только harness опасные проверки повторены один раз в полном прогоне; оба воздействия выполнялись при открытой резервной SSH-сессии, в валидном прогоне watchdog работал.

Перед опасными проверками запущен независимый watchdog через `setsid` (вне SSH-сессии) и открыта отдельная резервная SSH-сессия. Watchdog при `SIGSTOP` возобновляет rpcd после 10 с удержания, при исчезновении процесса запускает `/etc/init.d/rpcd start`. В прогоне вмешался только для остановленного rpcd: `MISSING rpcd` → `START rc=0`.

| № | Проверка | Фактический результат | Статус |
|---|---|---|---|
| 1 | read: `vpnmanager.status`, `logs.tail` | 2 × `VM_ERR_UNSUPPORTED` | **PASS** |
| 2 | read: `vpnmanager.enable` | `VM_ERR_FORBIDDEN`, `session_access_denied` | **PASS** |
| 3 | control: `enable`, `operation.cancel` | 2 × `VM_ERR_UNSUPPORTED` | **PASS** |
| 4 | `operation.status` read/control/admin | 3 × `VM_ERR_UNSUPPORTED` | **PASS** |
| 5 | `backup.create`, `backup.restore`, `devices.forget` × read/control | 6 × `VM_ERR_FORBIDDEN` | **PASS** |
| 5 | те же × admin | 3 × `VM_ERR_UNSUPPORTED` | **PASS** |
| 6 | `vpnmanager.status` без SID локально | `VM_ERR_FORBIDDEN`, `missing_sid`, `sid:<none>` | **PASS** |
| 7 | HTTP: нулевой/пустой/невалидный SID, read→`enable` | 4 × `-32002 Access denied` | **PASS** |
| 7 | HTTP: read→`status`, read+identity, admin→`backup.create` | 3 × `VM_ERR_UNSUPPORTED` | **PASS** |
| 8 | CLI: `status`/`enable` + `user`/`username`/`actor`/`uid` | `UNSUPPORTED` / `FORBIDDEN`; права не повышены | **PASS** |
| 9 | `enable` read из локального CLI (peer root) | `VM_ERR_FORBIDDEN` | **PASS** |
| 10 | `session.access` read→`enable` = `false`, затем вызов | `false` + `VM_ERR_FORBIDDEN` | **PASS** |
| 11 | `session.get` read-сессии | `{"values": {}}`; username отсутствует; 14/14 actor-тестов на устройстве | **PASS** (L-1) |
| 12 | верхний регистр SID / неизвестный SID | `VM_ERR_FORBIDDEN`; `malformed_sid` / `unknown_session` | **PASS** |
| 12 | уничтоженная сессия | до `destroy` — `UNSUPPORTED`, после — `FORBIDDEN`, `unknown_session` | **PASS** |
| 12 | `SIGSTOP rpcd` | `VM_ERR_FORBIDDEN`, `ELAPSED=2.00`, `session_access_failed`, одна запись; `SIGCONT` вернул `session` | **PASS** |
| 12 | остановка rpcd + watchdog | `VM_ERR_FORBIDDEN`, `session_lookup_failed`; watchdog: `MISSING` → `START rc=0`, объект `session` вернулся через 10 с | **PASS** |
| 12 | битый/противоречивый ответ, ошибки LOOKUP/INVOKE, статусы 2/4/6 | тестовый бинарник на устройстве: 19 pass-событий (18 подтестов + родительский), 0 FAIL | **PASS** (L-3) |

Итог сценария: **50 проверок PASS, 0 FAIL, 0 ABORT**. Actor-тесты: `run=14 pass=14 fail=0`. Матрица `TestSessionAuthorizerMatrix`: `rc=0`, 0 FAIL.

Причины в журнале демона: `missing_sid` — 1, `session_access_denied` — 7, `unknown_session` — 2, `session_access_failed` — 1, `session_lookup_failed` — 1. Полных SID в журналах и отчёте нет: поиск 32-hex строк по `run.log`, `vpnmand.log`, `actor-tests.log`, `matrix-tests.log` не дал совпадений.

### 17.4. Итоговый статус W-11

| № | Критерий | Статус |
|---|---|---|
| 1 | read-сессия вызывает разрешённый read-метод | **PASS** |
| 2 | read-сессия не выполняет control-операцию | **PASS** |
| 3 | control-сессия выполняет control-операцию, включая `operation.cancel` | **PASS** |
| 4 | `operation.status` доступен read/control/admin | **PASS** |
| 5 | admin-only методы запрещены read/control и разрешены admin | **PASS** |
| 6 | вызов без SID из локального CLI отклонён | **PASS** |
| 7 | вызов без SID через HTTP/uhttpd отклонён | **PASS** |
| 8 | подмена `user`/`username`/`actor`/`uid` не повышает полномочия | **PASS** |
| 9 | `req.acl.user/group` и `SO_PEERCRED` не являются идентификатором | **PASS** |
| 10 | отрицательный `session.access` → отказ | **PASS** |
| 11 | отсутствие username → fallback `sid:<8>`, без подмены личности | **PASS** (L-1) |
| 12 | остановка rpcd / таймаут / некорректный ответ / ошибка → fail-closed, 2 с, без повторов | **PASS** (L-3) |

**Итог: 12 PASS, 0 FAIL, 0 BLOCKED. W-11 PASSED** — по единому последовательному прогону на бинарнике `d87bf3b4…`, а не по сумме разрозненных сеансов.

### 17.5. Ограничения (сохраняются)

| ID | Ограничение |
|---|---|
| L-1 | Actor реализован и разрешает личность через `session.get`, но персистентных audit-записей в E2 нет; `vpnmanager.audit.*` — заглушки, audit-подсистема не проверялась |
| L-2 | ACL-группы проверены через `session.grant`, а не полноценным login с ACL-файлом приложения; загрузка ACL-файла устройством не проверялась |
| L-3 | Некорректный ответ `session.access` проверен mock fault-injection тестами, выполненными на целевом CPU; штатный rpcd такой ответ не выдаёт. Реальный rpcd и mock-проверка разделены |
| L-4 | `cmd/vpnmand TestValidConfigStarts` нестабилен на рабочей машине (гонка отмены контекста и `svc.Health`); это существовавшая ранее проблема, не регрессия #69, зафиксирована как технический долг |
| L-5 | Версия `uhttpd` на устройстве (`93b05e0b`) отличается от пина №66 (`373145f7`); выводы по HTTP-пути относятся к фактической версии |

Отсутствие audit-персистентности и проверки ACL-файла не выдаётся за PASS: критерий 11 закрыт в границах исходной формулировки №60 §9 (отсутствие username → безопасный fallback), а L-1/L-2 остаются отдельными задачами.

### 17.6. Очистка и состояние после прогона

Демон остановлен, сессии уничтожены, `/tmp/w11-final`, `/tmp/vpnmand` и `/tmp/vpnmand.log` удалены. Объектов `vpnmanager.*` — 0. `ubusd` PID 884 и `uhttpd` PID 2046 не перезапускались. `rpcd` после проверки остановки имеет новый PID 16349 — ожидаемое следствие критерия 12. Объект `session` присутствует, LuCI/SSH доступны. Резервная SSH-сессия закрыта.
