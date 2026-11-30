# Задача №68 — E3: авторизация вызовов через rpcd `session.access`

Отчёт о реализации этапа E3 и о закреплении главной продуктовой цели в `AGENTS.md`.
Реальный роутер не использовался; все проверки выполнены на хосте и в WSL.

## 1. Итог

- Главная продуктовая цель добавлена первым разделом в `AGENTS.md`.
- Реализован `SessionAuthorizer`: единственная точка авторизации вызывает rpcd `session.access` и разрешает вызов только при явном `access:true`.
- Все остальные исходы (нет соединения, ошибка `LOOKUP`, ошибка/таймаут вызова, статусы 2/4/6/7/8/9/10/12/13, отсутствие поля `access`, неверный тип, противоречивые ответы) приводят к отказу `VM_ERR_FORBIDDEN`.
- Бизнес-обработчиков нет: после разрешения по-прежнему возвращается `VM_ERR_UNSUPPORTED`.
- Реестр (13 объектов, 48 методов), кодек и сигнатуры не изменялись.
- **E3 реализован и проверен на стенде. W-11 NOT PASSED**: впереди E4 — полный прогон 12 проверок на целевом устройстве.

## 2. Исходные данные

| Параметр | Значение |
|---|---|
| Базовая ветка | `task-67-e2-ubus-skeleton` |
| Исходный коммит | `ad56669b2901474cd6d03147086b88cdaf37db59` |
| Рабочая ветка | `task-68-e3-session-access` |
| Итоговый коммит | HEAD ветки `task-68-e3-session-access` (коммит с реализацией, документацией и этим отчётом) |
| `main` | не изменялся, слияние не выполнялось |

## 3. Изменённые файлы

| Файл | Изменение |
|---|---|
| `internal/ubus/sessionauth.go` | новый: `SessionAuthorizer`, `CallerProvider`, разбор ответа `session.access` |
| `internal/ubus/sessionauth_test.go` | новый: матрица исходов, интеграционные тесты через mock ubusd, конкурентные вызовы |
| `internal/ubus/server.go` | `Server.Caller()`, `Server.SetAuthorizer()`, `setCaller`, дедлайн запроса берётся из контекста вызывающего |
| `internal/ubus/dispatch.go` | потокобезопасная замена авторизатора (`SetAuthorizer`) |
| `cmd/vpnmand/main.go` | в рабочий путь подключён `ubus.NewSessionAuthorizer(srv)` |
| `internal/ubus/server_test.go` | mock ubusd: подменяемый обработчик INVOKE, журнал вызовов, асинхронные ответы, закрытие listener |
| `AGENTS.md` | новый раздел «Главная продуктовая цель»; исправлена строка статуса |
| `analysis/12-stage2-ubus-api.md` | §9.1: `scope:"ubus"` передаётся явно |
| `analysis/66-w11-decisions-and-e2-design.md` | §6.3: ответ на INVOKE — `DATA`, затем `STATUS` |
| `analysis/68-e3-session-access-report.md` | этот отчёт |

## 4. Главная продуктовая цель

В начало `AGENTS.md` добавлен раздел «Главная продуктовая цель»: простой VPN-менеджер для OpenWrt с опытом, близким к мобильным VPN-клиентам вроде Happ — подписка, одно действие для запуска, автоматическая настройка компонентов, DNS и маршрутизации, отсутствие ручной работы с Xray, ubus, firewall и маршрутами. Там же зафиксировано: Happ — ориентир простоты, а не требование копировать реализацию; безусловная работа всех сервисов не обещается, а техническая сложность остаётся внутри программы.

Интерфейс в этой задаче не разрабатывался, функциональность не расширялась.

## 5. Схема авторизации

```text
ubusd → INVOKE (OBJID, METHOD, DATA{ubus_rpc_session,…})
          │
          ▼
Dispatcher.Handle: объект → метод → формат аргументов → SID (32 hex)
          │
          ▼   ctx с дедлайном 2 с (AuthorizeTimeout)
SessionAuthorizer.Authorize(ctx, sid, object, function)
          │
          ├─ LOOKUP OBJPATH="session" → OBJID            (то же соединение с ubusd)
          ├─ INVOKE OBJID, METHOD="access"
          │    DATA {ubus_rpc_session, scope:"ubus", object, function}
          ├─ DATA {access: bool} + STATUS 0
          │
          ▼
Allow → заглушка VM_ERR_UNSUPPORTED
Deny/Unavailable → VM_ERR_FORBIDDEN
```

Отдельного ubus-клиента нет: используется то же соединение и те же примитивы `Caller`/`Lookup`/`Call` из #67. После переподключения `Server.Caller()` возвращает новое соединение, поэтому `OBJID` объекта `session` запрашивается заново и устаревший id не используется.

## 6. Контракт `session.access`

Запрос (blobmsg-таблица в `UBUS_ATTR_DATA`):

| Поле | Значение |
|---|---|
| `ubus_rpc_session` | SID вызывающей сессии |
| `scope` | литерал `ubus` (передаётся явно; rpcd использует `ubus` и по умолчанию) |
| `object` | имя объекта из реестра, по которому пришёл вызов |
| `function` | имя метода, по которому пришёл вызов |

`object` и `function` берутся из результата `obj.FindMethod(inv.Method)` — то есть это ровно та пара, которая затем обрабатывается; подстановка другого имени или wildcard невозможны.

Ответ: `{access: bool}`. Принято только `access:true`; всё остальное — отказ.

## 7. Матрица исходов (fail-closed)

| Исход | Решение | Вызывающему |
|---|---|---|
| `access:true` | Allow | `VM_ERR_UNSUPPORTED` (бизнес-логики нет) |
| `access:false` | Deny `session_access_denied` | `VM_ERR_FORBIDDEN` |
| нет поля `access` (дамп ACL), неверный тип, битая таблица, несколько `DATA` | Unavailable `session_access_bad_reply` | `VM_ERR_FORBIDDEN` |
| статус 2 (rpcd не принял SID) | Deny `malformed_sid` | `VM_ERR_FORBIDDEN` |
| статус 4 (неизвестная/истёкшая сессия) | Deny `unknown_session` | `VM_ERR_FORBIDDEN` |
| статусы 6/7/8/9/10/12/13 | Unavailable `rpcd_status_<N>` | `VM_ERR_FORBIDDEN` |
| ошибка/таймаут вызова | Unavailable `session_access_failed` | `VM_ERR_FORBIDDEN` |
| ошибка `LOOKUP` | Unavailable `session_lookup_failed` | `VM_ERR_FORBIDDEN` |
| нет соединения с ubusd | Unavailable `rpcd_unavailable` | `VM_ERR_FORBIDDEN` |
| SID отсутствует, не 32 hex, верхний регистр | отказ до вызова rpcd | `VM_ERR_FORBIDDEN` |
| пустой `object`/`function` | Deny `empty_target` | `VM_ERR_FORBIDDEN` |

Разрешающих fallback-путей нет: `Deny` и `Unavailable` неразличимы для вызывающего и оба дают `VM_ERR_FORBIDDEN`.

## 8. Реализация

- `SessionAuthorizer.Authorize` — проверка формата SID, наличие соединения, `LOOKUP`, `INVOKE access`, разбор ответа.
- `parseAccessReply` требует ровно одну `DATA`-таблицу с булевым `access`; два противоречивых `DATA` считаются неоднозначным ответом.
- `Server.Caller()` — текущее соединение под мьютексом; `nil`, пока соединения нет. `serve` снимает указатель при завершении соединения, поэтому в период недоступности rpcd авторизация отказывает.
- `Server.SetAuthorizer` / `Dispatcher.SetAuthorizer` — потокобезопасная замена; значение по умолчанию остаётся `DenyAuthorizer` (безопасный режим и тесты).
- Дедлайн: `Dispatcher` создаёт контекст `AuthorizeTimeout = 2 с`, он покрывает и `LOOKUP`, и `INVOKE`. `conn.request` больше не навязывает `RequestTimeout`, если у контекста уже есть дедлайн, — иначе настройка транспорта могла бы незаметно сократить нормативные 2 с. Для регистрации и снятия объектов (контекст без дедлайна) `RequestTimeout` действует как раньше. Протокол и формат сообщений не менялись.

## 9. SID и журналирование

- SID читается только из `DATA.ubus_rpc_session`; поля `user`, `username`, `actor`, `uid`, `UBUS_ATTR_USER/GROUP` для авторизации не используются.
- В журнал попадает только `sid:<8>`; полный SID не логируется ни при отказе, ни при ошибке. Проверено отдельным тестом.
- Причина отказа пишется в журнал (`decision`, `reason`, `object`, `method`), вызывающему не раскрывается.

## 10. Переподключение и недоступность rpcd

- Пока соединения нет, `Caller()` возвращает `nil` → отказ без обращения к сети.
- После разрыва объекты регистрируются заново на новом соединении; авторизация снова работает. Тест проверяет обе фазы: отказ сразу после разрыва и восстановление после переподключения.
- Объект `session` может быть временно недоступен (ошибка `LOOKUP`) → отказ, без кэша и без разрешения.

## 11. Тесты

Стенд: mock ubusd на Unix-сокете (HELLO, ADD/REMOVE_OBJECT, LOOKUP, INVOKE, подменяемые ответы rpcd, асинхронные ответы, закрытие соединения и listener). Реальный rpcd не запускался.

Обязательные проверки задания:

| № | Проверка | Тест | Результат |
|---|---|---|---|
| 1 | `access:true` — запрос проходит авторизацию | `TestSessionAccessAllowReachesStub` | pass: ответ `VM_ERR_UNSUPPORTED`, rpcd получил `session.access` |
| 2 | `access:false` — `VM_ERR_FORBIDDEN` | `TestSessionAccessDeniedReturnsForbidden` | pass |
| 3 | Невалидный SID — отказ | `TestSessionAccessInvalidSIDSkipsRPCD` (верхний регистр, короткий, не-hex), `TestSessionAuthorizerMatrix` | pass: rpcd не вызывался |
| 4 | Неизвестная сессия — отказ | `TestSessionAccessUnknownSessionStatus4` | pass |
| 5 | Ошибка вызова `session.access` — отказ | `TestSessionAccessRPCDErrorStatus`, `TestSessionAuthorizerMatrix/call_error` | pass |
| 6 | Потеря соединения с ubus — отказ | `TestSessionAccessDisconnectedDenies` | pass: `rpcd_unavailable` |
| 7 | Таймаут более 2 с — отказ | `TestSessionAccessTimeoutDenies` | pass: отказ за ~2 с при ответе через 3 с |
| 8 | Некорректный ответ / нет `access` — отказ | `TestSessionAccessBadReplyDenies`, `TestSessionAuthorizerMatrix` (`missing_access_field`, `access_not_bool`, `broken_data_payload`, `contradictory_data_messages`) | pass |
| 9 | Правильные SID, scope, object, function | `TestSessionAccessAllRegistryMethods`, `TestSessionAuthorizerMatrix` (проверка payload) | pass |
| 10 | Все 48 методов реестра | `TestSessionAccessAllRegistryMethods` | pass: 48/48, точные пары |
| 11 | Полный SID отсутствует в логах | `TestSessionAccessLogsRedactedSID` | pass: есть `sid:01234567`, нет полного SID |
| 12 | Переподключение восстанавливает авторизацию | `TestSessionAccessReconnectRestoresAuthorization` | pass: отказы в период недоступности, затем разрешение |

Дополнительно:

- `TestSessionAccessConcurrentCallsDoNotMix` — 40 одновременных вызовов с разными SID, ответы намеренно приходят не по порядку; каждый ответ соответствует решению по своему SID (чётные — разрешены, нечётные — `VM_ERR_FORBIDDEN`).
- `TestDenyAuthorizerNeverAllows`, `TestDispatchDenyAuthorizerBlocksCall` — `DenyAuthorizer` сохранён и по-прежнему не разрешает ничего.
- Всего в `internal/ubus`: 74 Test-функции, 119 успешных тестов/подтестов; все 16 пакетов `ok`.

## 12. Сборка и статические проверки

| Проверка | Результат |
|---|---|
| `go test ./...` (Windows) | все 16 пакетов ok |
| `go test ./...` (WSL Ubuntu 24.04, Go 1.27.4) | все пакеты ok |
| `go vet ./...` | чисто |
| `gofmt -l .` | пусто |
| `git diff --check` | чисто |
| `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 go build -trimpath -buildvcs=false` | успешно |
| `file` | ELF 64-bit LSB executable, ARM aarch64, statically linked |
| `readelf -l` | интерпретатор отсутствует (0) |
| `readelf -d` | динамической секции нет, `NEEDED` — 0 |
| Размер | 4 863 812 байт |

CGO и внешние зависимости не добавлялись; `go.mod`/`go.sum` не менялись.

## 13. Проверка документации

Проверены: `AGENTS.md`, №12 (особенно §9 и §9.1), №60 (§9.2), №66 (§4, §6.3, §6.5, §7), отчёт №67.

Соблюдённые требования:

- решение о доступе принимает rpcd, а не локальная проверка SID/UID/GID/наличия объекта;
- прямого чтения `/var/run/rpcd/sessions` нет;
- дедлайн 2 с, без повторов и кэширования результата;
- точная пара (object, function), без wildcard;
- fail-closed на всех ошибках;
- `VM_ERR_FORBIDDEN` для отказа, `VM_ERR_UNSUPPORTED` для разрешённого вызова без реализации;
- реестр из 13 объектов и 48 методов не изменён;
- второй ubus-клиент не создавался.

Обнаруженные противоречия и изменения:

1. **`AGENTS.md`, строка статуса.** Утверждалось, что ubus-транспорт «в коде отсутствует». После #67/#68 это неверно; строка приведена в соответствие: транспорт реализован (E2), авторизация через `session.access` подключена (E3), остальные подсистемы по-прежнему отсутствуют.
2. **№66 §6.3.** Требовалось «ровно одно сообщение» в ответ на `INVOKE`. По исходникам libubus (`ubus_process_invoke` → `ubus_complete_deferred_request`) и по реализации E2 отправляются `DATA`, затем `STATUS 0`. Документ исправлен, добавлена строка таблицы о завершающем `STATUS` и ссылка на расхождение из отчёта №67.
3. **№12 §9.1.** Формулировка «scope по умолчанию `ubus`» допускала неоднозначность; контракт приведён к явному `scope:"ubus"`, как требует задание и как отправляет демон.

Изменения минимальны и касаются только перечисленных расхождений; остальные разделы документов не переписывались.

## 14. Открытые вопросы

- **Реальный rpcd не проверялся.** Коды 2/4 и семантика `access` взяты из закреплённых исходников rpcd (`rpc_handle_access`: нет SID → `UBUS_STATUS_INVALID_ARGUMENT`; `rpc_session_get` = NULL → `UBUS_STATUS_NOT_FOUND`) и подтверждены стендом. Фактическое поведение на устройстве проверяется в E4.
- **Старые версии rpcd.** Если rpcd игнорирует поле `scope`, применяется его значение по умолчанию `ubus` — результат тот же; отдельно по версиям не проверялось.
- **Задержка `session.access` на устройстве (R-6).** На стенде укладывается в 2 с; на роутере не измерялась.
- **Кэширование `OBJID`.** Не реализовано намеренно: каждый вызов делает `LOOKUP` + `INVOKE`, что исключает использование устаревшего id после переподключения. Цена — два round-trip на вызов; на целевом устройстве не измерялась.
- **`-race`** не запускался: требует CGO, который запрещён контрактом сборки.

## 15. Ограничения фактической проверки

- Использовался mock ubusd, а не настоящий ubusd/rpcd; interop с реальным rpcd не выполнялся.
- Проверки выполнены только на хосте (Windows) и в WSL Linux; на целевом OpenWrt не выполнялись.
- Сетевые настройки, ACL, rpcd, uhttpd и firewall не изменялись.

## 16. Роутер

Подключений к роутеру по SSH не было, команды на устройстве не выполнялись, пакеты не устанавливались и не обновлялись, службы не перезапускались, UCI/ACL/rpcd/uhttpd/firewall не изменялись, APK не собирался и не устанавливался.

## 17. Статус

- **E3 — реализован и проверен на стенде** (авторизация действительно вызывает rpcd `session.access`, все ошибки → отказ, 12 обязательных проверок и конкурентные вызовы пройдены).
- **W-11 — NOT PASSED.** E4 (полный прогон всех 12 проверок W-11 на целевом устройстве) не выполнялся.
