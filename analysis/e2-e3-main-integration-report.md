# Отчёт об интеграции E2/E3 в `main`

**Дата:** 30.11.2026, 09:00–09:25 UTC (12:00–12:25 MSK)
**Основание:** контрольное задание «Интеграция #67 и #68 в main»
**Итог:** #67 и #68 интегрированы в `main` с сохранением истории; обязательные проверки пройдены; `origin/main` обновлён.
**Статус W-11:** **NOT PASSED** — интеграция не закрывает #69 и не меняет критерии приёмки.

---

## 1. Итоговые SHA

| Параметр | Значение |
|---|---|
| Исходный `main` | `d72f8b2445ca5cb32eec0405a4a2069c35778b8b` |
| Merge-коммит #67 | `966443fc2c22068ac2cd2497617616e2fd49bfaf` |
| Merge-коммит #68 | `4dfab3fedb9eae1bfff4bd639d7d5b25341c8455` |
| Итоговый `main` до отчёта | `4dfab3fedb9eae1bfff4bd639d7d5b25341c8455` |
| Ветка #69 | `9ea5360472c83c306decbc8375e0a71b49ca9417` — **не слита** |

Слияния выполнены `--no-ff`, без rebase, squash, force и reset. Ветки #67, #68, #69 и E1 сохранены с прежними вершинами.

---

## 2. Состояние веток до слияния

Все ветки совпадали с `origin` (`git ls-remote`), рабочее дерево было чистым.

| Ветка | Коммит | Совпадает с origin |
|---|---|---|
| `main` | `d72f8b2` | да |
| `task-67-e2-ubus-skeleton` | `ad56669b2901474cd6d03147086b88cdaf37db59` | да |
| `task-68-e3-session-access` | `c5f1355dbd8da5389852691af68004150d9bb11e` | да |
| `task-69-w11-device-validation` | `9ea5360` | да |
| `w11-e1-read-only-precheck` | `5936e257211e7ded7f2880fca5c046fac49f8be7` | да |

---

## 3. Аудит истории: что фактически попало в `main`

`main..task-67` содержал **не один**, а пять коммитов. Наследование проверено по графу, а не по вершине ветки.

| Коммит | Содержимое | Оценка |
|---|---|---|
| `efaf010` | новый `analysis/64-w11-device-validation-report.md` (+486) | документ подготовки W-11, ожидаем |
| `eab409e` | новый `analysis/65-w11-spec-reconciliation.md` (+335) | документ, ожидаем |
| `8fe3dfd` | новый `analysis/66-w11-decisions-and-e2-design.md` (+544) и правки №12, №23, №52, №60 | документ + точечные правки, ожидаем |
| `5936e25` | новый `analysis/e1-read-only-router-precheck.md` (+254) | READ-ONLY отчёт E1, ожидаем |
| `ad56669` | код E2 (`internal/ubus/*`, `cmd/vpnmand/main.go`, `Makefile`) + `analysis/67-e2-implementation-report.md` | целевой коммит #67 |
| `c5f1355` | код E3 (`sessionauth.go`, правки dispatch/server), `AGENTS.md`, №12, №66 + отчёт №68 | целевой коммит #68 |

Неожиданных коммитов нет. Коммиты #64, #65, #66 и E1 — только документы (`analysis/*.md`); код в них не менялся. `git merge-base main task-67` = `d72f8b2`, то есть база совпала с ожидаемым `main`.

**Правки нормативных документов (проверены по diff):**

- `analysis/12-stage2-ubus-api.md`: §9 п. 3 переписан под два независимых уровня проверки; добавлен §9.1 (граница проверок, identity, контракт `session.access`, таймауты).
- `analysis/60-w11-acl-preparation-report.md`: §9 уточнение механизма W11-07 (`params[0]`, SID по умолчанию, `unauthenticated`), §9.2 — таймауты уровней и коды 2/4.
- `analysis/23-test-plan.md`: одна строка-уточнение к карточке W-11.
- `analysis/52-runtime-integration-plan.md`: вариант A помечен **superseded** (переход на чистый Go), история сохранена.
- `AGENTS.md`: блок «Статус» обновлён — E2/E3 реализованы, procd/`flock`/gRPC/сеть отсутствуют; добавлен раздел «Главная продуктовая цель» (+20/−1).

Противоречий между кодом и документацией не обнаружено: §9.1 №12 и §9 №60 описывают ровно то, что реализовано (`scope:"ubus"`, `object`/`function`, отказ при любом исходе кроме `access:true`, дедлайн 2 с без повторов) и что подтверждено на устройстве в #69.

**Коммиты #69 в интеграцию не попали:** `HEAD..task-69` содержит `3706fb1` и `9ea5360`, в дереве `main` нет `analysis/69-w11-device-validation-report.md` (`git ls-tree HEAD analysis/ | grep 69-w11` → 0).

---

## 4. Проверка содержимого

| Требование | Факт |
|---|---|
| Чистый Go, без CGO | `go.mod` без зависимостей; `import "C"` отсутствует; в сборке `CGO_ENABLED=0`; внешних модулей нет (только `github.com/vvidomina/...`) |
| Кодек blob/blobmsg | `blob.go`, `blobmsg.go` + golden-тесты подписи объекта |
| Протокольные сообщения | `const.go` (типы 0–11, атрибуты 0–13, статусы 0–13, заголовок 8 байт), `message.go` |
| Реестр 13 объектов / 48 методов | `registry.go`, `registry_test.go` (`expectedMethods`) |
| INVOKE → DATA → STATUS | `server.go`: `request` собирает `DATA`, завершает по `STATUS`, ключ ожидания `(seq, peer)` |
| Регистрация, снятие, переподключение | `connect`/`serve`/`setCaller(nil)`; подтверждено на устройстве в #69 |
| `SessionAuthorizer` | `sessionauth.go`: `LOOKUP "session"` + `INVOKE "access"`, поля `ubus_rpc_session`, `scope:"ubus"`, `object`, `function` |
| Fail-closed | `parseAccessReply` требует ровно один `DATA` с булевым `access`; статусы 2/4 → deny, прочие → unavailable; всё, кроме allow, → `VM_ERR_FORBIDDEN` |
| Дедлайн 2 с | `AuthorizeTimeout = 2s` (`auth.go`), общий контекст на `LOOKUP`+`INVOKE` (`dispatch.go`), приоритет над `RequestTimeout` (`server.go`) |
| Защита SID | `RedactSID` → `sid:<8>`/`sid:<none>`/`sid:<invalid>`; полный SID не журналируется |
| Бинарники в Git | `build/` в `.gitignore`; `git status --porcelain --untracked-files=all` пуст |

---

## 5. Сверка с фактическим поведением на устройстве (#69)

| Проверка | Результат |
|---|---|
| Cross-build итогового `main` | SHA256 `8fa544814e444e1d0c2c6c0e9f32a326aee47a3fa167909c02d3e78d10283dd1`, 4 863 812 байт |
| Бинарник, проверенный на AX3000T (#69) | **тот же SHA256** — интегрированный код побайтово соответствует проверенному на устройстве |
| 13 объектов, реальные OBJID | подтверждены в #69; код не менялся |
| uhttpd на устройстве | `2026.11.05~93b05e0b-r1` (не совпадает с пином `373145f7`, B-7 остаётся) |
| libubox | `2026.11.02~ff13b89e-r1` (пин `7dd12784`), на протокол не влияет |

---

## 6. Обязательные проверки

Выполнены на итоговом `main` (`4dfab3f`) и на промежуточном (`966443f`).

| Проверка | Результат |
|---|---|
| `go test ./...` (Windows) | 16 пакетов ok; на итоговом дереве 5/5 полных прогонов успешны |
| `go test ./...` (WSL Ubuntu 24.04, Go 1.27.4) | exit 0, 16 пакетов ok |
| `go vet ./...` | без замечаний |
| `gofmt -l .` | чисто на содержимом индекса (LF) |
| `git diff --check` | exit 0 |
| Cross-build `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0` | успешно, SHA256 выше |
| `file` | `ELF 64-bit LSB executable, ARM aarch64, statically linked` |
| `readelf -h` / `readelf -d` | `Class: ELF64`, `Machine: AArch64`, `Type: EXEC`; **динамической секции нет** (нет `NEEDED`) |

После слияний `git status` чист; `build/` игнорируется.

---

## 7. Особенности, выявленные при проверке (не дефекты интеграции)

### 7.1. CRLF и `core.autocrlf=true`

В репозитории нет `.gitattributes`, а в рабочей копии Windows включён `core.autocrlf=true`: индекс хранит LF, рабочее дерево — CRLF.

Следствия, зафиксированные фактически:

- `gofmt -l .` в CRLF-дереве перечисляет все `.go`-файлы, затронутые merge (#67 — 18 файлов, итог — 6), хотя форматирование корректно; на содержимом индекса (LF) — чисто.
- Cross-build из CRLF-дерева даёт другой SHA256 (`e8eace…`, затем `cf3be1…`), чем из LF-дерева (`8fa544…`), потому что хеш сборки Go зависит от байтов исходников. Ни один из этих вариантов не является «другим кодом»: дерево git идентично.
- `git status` из WSL (`core.autocrlf` не задан) показывает десятки «изменённых» файлов; `git diff --ignore-space-at-eol` пуст — изменения только в переводах строк. Git-операции из WSL в этой рабочей копии не выполнялись.

**Рекомендация (не выполнена):** добавить `.gitattributes` с `*.go text eol=lf` (и `* text=auto`), чтобы `gofmt`, сборка и `git status` были одинаковыми в Windows и WSL. Это изменение конфигурации репозитория требует отдельного решения владельца.

### 7.2. Нестабильный тест `TestValidConfigStarts` (существовал до интеграции)

Тест проверяет наличие строки `health-ping` в журнале. `runWith` получает уже закрытый канал завершения, поэтому результат гонки между отменой контекста и вызовом `svc.Health(ctx)` определяет, будет ли строка записана: при отменённом контексте `Health` возвращает ошибку и `log.Debug` не выполняется.

Измерения (изолированный запуск `-run TestValidConfigStarts -count=1`, по 20 прогонов в LF-дереве):

| Дерево | Успешно | Падений |
|---|---|---|
| `main` до интеграции (`d72f8b2`) | 8 | 12 |
| после merge #67 (`966443f`) | 16 | 4 |
| после merge #68 (`4dfab3f`) | 16 | 4 |

Полный `go test ./...` при этом стабилен: 3/3 до слияния, 3/3 после #67, 3/3 и 5/5 на итоговом `main`; один провал полного прогона наблюдался в CRLF-рабочей копии на промежуточном коммите — с тем же `TestValidConfigStarts`.

Дефект относится к синхронизации теста, существует в `main` до интеграции и не внесён merge-коммитами. В рамках задания код не исправлялся.

**Рекомендация:** отдельным заданием сделать тест детерминированным — например, дождаться записи `health-ping` в `syncBuffer` с таймаутом вместо немедленного закрытия канала, либо проверять состояние ядра, а не строку журнала.

---

## 8. Merge-коммиты

| Шаг | Коммит |
|---|---|
| `git merge --no-ff task-67-e2-ubus-skeleton` | `966443fc2c22068ac2cd2497617616e2fd49bfaf` (дерево совпало с `0f82fda08bbeea60e756cdba1f541d852958555a`, деревом #67) |
| `git merge --no-ff task-68-e3-session-access` | `4dfab3fedb9eae1bfff4bd639d7d5b25341c8455` |

Граф после слияний:

```
*   4dfab3f Merge branch 'task-68-e3-session-access' into main
|\
| * c5f1355 feat: authorize ubus calls via rpcd session.access
* | 966443f Merge branch 'task-67-e2-ubus-skeleton' into main
|\|
| * ad56669 feat: implement pure Go ubus E2 skeleton
| * 5936e25 docs: record W-11 E1 read-only router precheck
| * 8fe3dfd docs: document W-11 authorization decisions and E2 design
| * eab409e docs: reconcile W-11 specification and authorization flow
| * efaf010 docs: prepare W-11 device validation
|/
* d72f8b2 docs: add integration report for tasks 60-62
```

Конфликтов при слиянии не было.

---

## 9. Что осталось ограничением

1. **W-11 — NOT PASSED.** Критерии 11 (audit actor, `sid:<8>`) и 12 (таймаут rpcd, некорректный ответ) не закрыты; состояние по #69: 10 PASS, 1 PARTIAL, 1 BLOCKED. Критерии не изменялись, обходных путей не добавлялось.
2. **ACL-файл приложения на устройстве не установлен**, root = `'*'`; разделение групп проверено через `session.grant`, а не через login (B-2/B-3).
3. **Расхождение пинов**: `uhttpd` `93b05e0b` ≠ `373145f7`, `libubox` `ff13b89e` ≠ `7dd12784`.
4. **Нет `.gitattributes`** — расхождение поведения `gofmt`/сборки/`git status` между Windows и WSL (§7.1).
5. **Флак `TestValidConfigStarts`** (§7.2) — требует отдельного исправления теста.
6. Procd-интеграция, `flock`, gRPC `ObservatoryService`, сетевая политика, APK и Xray — по-прежнему отсутствуют; этот merge их не добавляет.

---

## 10. Следующие шаги

1. Отдельным заданием закрыть критерий 11 (audit actor) и подготовить разрешённую проверку критерия 12 (таймаут/искажённый ответ через test double).
2. Отдельным заданием стабилизировать `TestValidConfigStarts` и добавить `.gitattributes`.
3. Полный последовательный прогон 12 критериев W-11 — только после этого возможен PASS.
