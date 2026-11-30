# Отчёт по заданию №69. Полная проверка W-11 на целевом устройстве

**Дата:** 30.11.2026
**База:** `c5f1355dbd8da5389852691af68004150d9bb11e` (результат задания №68)
**Ветка:** `task-69-w11-device-validation` (создана от базового коммита)
**Этап:** 1 — предполётная сверка, план прогона и подготовка восстановления (§1, §2, §5 задания)
**Статус W-11:** **NOT PASSED**

Ни одна из 12 проверок на целевом устройстве не выполнялась: отдельного разрешения владельца на действия на роутере в этом задании нет (§5 задания требует сначала подготовить план и дождаться разрешения). Все 12 критериев имеют состояние **BLOCKED** с указанной ниже причиной, а не «не выполнено по недосмотру».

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

## 13. Итоговый статус W-11

| Показатель | Значение |
|---|---|
| Проверок выполнено на устройстве | 0 из 12 |
| PASS | 0 |
| FAIL | 0 |
| BLOCKED | 12 |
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
