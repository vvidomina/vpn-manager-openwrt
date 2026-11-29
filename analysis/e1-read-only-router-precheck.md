# E1. READ-ONLY предполётная проверка устройства перед E2

**Дата:** 30.11.2026 (локальное время и время устройства — MSK/UTC+3, совпадают)
**Тип:** предварительная диагностика, только чтение
**Связь:** W-11, подготовка к задаче №67 (E2)
**База:** `8fe3dfd2ce80246d226057fe0902594b7bbd7c02` (задача №66)
**Ветка:** `w11-e1-read-only-precheck`

**Статус E1:** T-00, T-02, T-03 выполнены с ожидаемыми результатами; **E1 полностью пройденным не объявляется** (см. §7, §10). **W-11 не пройден** и не может быть пройден на этом этапе: объекта `vpnmanager` на устройстве нет, E2/E3 не реализованы.

---

## 1. Основание и границы

Разрешено: подключение по SSH к целевому устройству, диагностические READ-ONLY команды T-00, предусловия, `session.access` в двух сценариях (T-02, T-03). Всё остальное — вне разрешения.

Команды и предусловия сверены с отчётами до подключения:

| Документ | Что взято |
|---|---|
| `analysis/64-w11-device-validation-report.md` §5, §7 | набор T-00/T-02/T-03, ожидаемые ответы, коды ошибок `session.access`, смысл сессии `000…0` |
| `analysis/66-w11-decisions-and-e2-design.md` D2, D4, R-4 | предусловия `no_ubusauth=0` и отсутствие `vpnmanager.*` в `unauthenticated`; пины версий |
| `analysis/60-w11-acl-preparation-report.md` §9, §9.2 | уточнённый механизм W11-07, коды 2/4, продление сессии |
| `analysis/12-stage2-ubus-api.md` §9.1 | контракт `session.access`, разделение таймаутов 2 с / `script_timeout × 500` |

Отличие от №64 §5: в №64 для инвентаризации указаны `opkg list-installed` и `uci show uhttpd.main`. Для OpenWrt 25.12.6 использован **APK**, а параметры uhttpd читались **отдельными ключами** (`uci -q get`), полные конфигурации не выводились.

---

## 2. Метод

- Канал: `ssh -o BatchMode=yes -o ConnectTimeout=12 ax3000t` (алиас из `~/.ssh/config`, `root@192.168.1.1`, ключ `~/.ssh/id_ax3000t` — как зафиксировано в `analysis/51-beta-v1-router-cleanup-report.md`).
- Каждая проверка — отдельный SSH-вызов; код возврата SSH равен коду возврата удалённой команды.
- Время фиксировалось локально перед вызовом той же секундой, что и на устройстве (часы совпадают с точностью до секунды).
- Секреты не выводились: конфигурации целиком не читались, SID созданные/логин-сессии не использовались, значения полей вне перечня задания не запрашивались.

---

## 3. T-00. Инвентаризация

### 3.1. Модель, версия, платформа (действие 1, 2)

| Параметр | Факт |
|---|---|
| Модель | Xiaomi Mi Router AX3000T |
| `board_name` | `xiaomi,mi-router-ax3000t` |
| Версия OpenWrt | 25.12.6, `r33311-981c978eff` |
| Сборка | `builddate` 1792273538 |
| Target | `mediatek/filogic` |
| `DISTRIB_ARCH` | `aarch64_cortex-a53` |
| `apk --print-arch` | `aarch64` |
| Ядро | `Linux OpenWrt 6.12.112 #0 SMP Sat Oct 17 21:45:38 2026 aarch64 GNU/Linux` |
| CPU | ARMv8 Processor rev 4 |
| Корневая ФС | squashfs |

`DISTRIB_TAINTS` пуст. Модель, версия и target совпадают с зафиксированными ранее (№64, №66); расхождений нет.

### 3.2. Пакеты (действие 3)

Вывод `apk list -I` отфильтрован по `^(rpcd|ubus|uhttpd|luci|libubus|libubox)`; полный список не сохранялся.

| Пакет | Версия |
|---|---|
| `rpcd` | `2026.10.04~d99f703e-r1` |
| `rpcd-mod-file`, `rpcd-mod-iwinfo`, `rpcd-mod-rpcsys`, `rpcd-mod-ucode` | `2026.10.04~d99f703e-r1` |
| `rpcd-mod-luci` | `20240305-r1` |
| `rpcd-mod-rrdns` | `20170710` |
| `ubus`, `ubusd` | `2026.06.28~24864e78-r2` |
| `libubus20251202` | `2026.06.28~24864e78-r2` |
| `uhttpd`, `uhttpd-mod-ubus` | `2026.11.05~93b05e0b-r1` |
| `libubox20260213` | `2026.11.02~ff13b89e-r1` |
| `luci`, `luci-base`, `luci-mod-admin-full`, `luci-mod-network`, `luci-mod-status`, `luci-mod-system`, `luci-app-firewall`, `luci-app-package-manager`, `luci-app-attendedsysupgrade`, `luci-ssl`, `luci-light`, `luci-theme-bootstrap` | `26.320.60423~5331286` |
| `luci-proto-ipv6`, `luci-proto-ppp` | `26.320.60423~5331286` |
| `luci-lib-uqr` | `26.320.60423~5331286` |

Пакета `luci-app-vpnmanager` нет. `luci-mod-rpc` не установлен и для `/ubus` не требуется: endpoint даёт `uhttpd-mod-ubus`.

### 3.3. ubus-сокет и процессы (действие 4)

| Объект | Факт |
|---|---|
| Сокет | `/var/run/ubus/ubus.sock`, `srw-rw-rw-` (тип `s`, владелец `ubus:ubus`) |
| ubusd | PID 884, `/sbin/ubusd` |
| rpcd | PID 1353, `/sbin/rpcd -s /var/run/ubus/ubus.sock -t 30` |
| uhttpd | PID 2046, `/usr/sbin/uhttpd -f -h /www -r OpenWrt -x /cgi-bin -u /ubus -t 60 -T 30 -k 20 -A 1 -n 50 -N 100 -R -p 0.0.0.0:80` (хвост `-p` обрезан `ps`) |

### 3.4. Параметры uhttpd (действие 5)

Читались только четыре ключа; `/etc/config/uhttpd` целиком не выводился.

| Ключ | Значение | `uci` rc |
|---|---|---|
| `uhttpd.main.ubus_prefix` | `/ubus` | 0 |
| `uhttpd.main.ubus_socket` | не задан | 1 |
| `uhttpd.main.script_timeout` | `60` | 0 |
| `uhttpd.main.no_ubusauth` | не задан | 1 |

Сопоставление с фактическим процессом: `-u /ubus` = `ubus_prefix`; `-t 60` = `script_timeout`; `ubus_socket` не задан → используется путь по умолчанию, и он совпадает с найденным файлом `/var/run/ubus/ubus.sock`.

### 3.5. ACL-файлы (действие 6)

`/usr/share/rpcd/acl.d/` содержит 9 файлов: `luci-app-attendedsysupgrade.json`, `luci-app-firewall.json`, `luci-app-package-manager.json`, `luci-base.json`, `luci-mod-network.json`, `luci-mod-status-index.json`, `luci-mod-status.json`, `luci-mod-system.json`, `unauthenticated.json`.

Файла `luci-app-vpnmanager.json` нет; поиск `vpnmanager` по `acl.d/*.json` совпадений не дал.

### 3.6. ubus-объекты (действие 7)

`ubus list` содержит `session` и `system`; объектов `vpnmanager.*` нет (`grep -i vpnmanager` — пусто). Это ожидаемо: транспорт E2 не реализован, пакет не установлен.

### 3.7. Группа `unauthenticated` (действие 8)

`/usr/share/rpcd/acl.d/unauthenticated.json`:

```json
{
	"unauthenticated": {
		"description": "Access controls for unauthenticated requests",
		"read": {
			"ubus": {
				"session": [
					"access",
					"login"
				]
			}
		}
	}
}
```

Разрешений на `vpnmanager.*` нет — предусловие W11-07 выполнено.

---

## 4. Предусловия (перед T-02/T-03)

| Предусловие | Проверка | Результат |
|---|---|---|
| uhttpd не отключает проверку ubus-сессий | в командной строке процесса нет `-a`; `/usr/sbin/uhttpd -h`: `-a  Do not authenticate JSON-RPC requests against UBUS session api` | **выполнено** |
| Эффективное `no_ubusauth` = 0 | ключ не задан (`uci` rc 1) → значение по умолчанию 0; флаг `-a` отсутствует | **выполнено** (0) |
| `-A` не влияет на авторизацию | `/usr/sbin/uhttpd -h`: `-A seconds  TCP keepalive timeout` | уточнено: `-A 1` — keepalive, не auth |
| `unauthenticated` без `vpnmanager.*` | §3.7 | **выполнено** |
| Объект `session` доступен | `ubus list` → `session` | **выполнено** |
| Версии позволяют интерпретировать результат | rpcd и ubus совпадают с пинами; uhttpd и libubox — нет (§7) | **частично**: для `session.access` (rpcd) значимо только совпадение rpcd; для HTTP-пути — нет |

Значение `no_ubusauth` не менялось. Единственная запись, которую пришлось уточнить: `-A 1` в строке процесса — таймаут TCP keepalive, а не режим авторизации; вопрос закрыт справкой самого бинарника, а не предположением.

---

## 5. T-02. Отрицательная проверка `session.access`

| Поле | Значение |
|---|---|
| Действие | 9 |
| Время | 2026-11-30 00:33:43 MSK (UTC+3) |
| Команда | `ubus call session access '{"ubus_rpc_session":"00000000000000000000000000000000","scope":"ubus","object":"vpnmanager","function":"status"}'` |
| Ожидалось | `{"access":false}` |
| Получено | `{"access": false}` |
| stderr | пусто |
| Код завершения | 0 |
| Связь | доступна |
| Результат | **PASS** |

Метод `vpnmanager.status` не вызывался: проверялось только решение rpcd о разрешении.

---

## 6. T-03. Положительная проверка `session.access`

| Поле | Значение |
|---|---|
| Действие | 10 |
| Время | 2026-11-30 00:33:44 MSK (UTC+3) |
| Команда | `ubus call session access '{"ubus_rpc_session":"00000000000000000000000000000000","scope":"ubus","object":"session","function":"access"}'` |
| Ожидалось | `{"access":true}` |
| Получено | `{"access": true}` |
| stderr | пусто |
| Код завершения | 0 |
| Связь | доступна |
| Результат | **PASS** |

Сессии не создавались, не логинились, не изменялись. Сессия `000…0` имеет `timeout 0`, поэтому `session.access` её не продлевает и следов не оставляет.

Пара T-02/T-03 подтверждает: ACL применяются к неаутентифицированной сессии, «нет сессии» = сессия по умолчанию с группой `unauthenticated`, механизм W11-07 воспроизводим на этом устройстве.

---

## 7. Отклонения и расхождения

| № | Что | Факт | Влияние |
|---|---|---|---|
| E1-D1 | Версия uhttpd | установлено `2026.11.05~93b05e0b-r1`; пин в №66 — `373145f72c884c36a2b16f7f47e74ffae06bd754` | Выводы №66 по HTTP-пути (`UH_UBUS_DEFAULT_SID`, `script_timeout × 500`, `-32002`) получены по другой ревизии. T-02/T-03 идут через rpcd и от uhttpd не зависят; **HTTP-путь (T-01) на этой сборке не проверялся** и до прогона W-11 требует сверки |
| E1-D2 | Версия libubox | установлено `2026.11.02~ff13b89e-r1`; пин в №66 — `7dd127841e82eb1cfb61185da37dde7b9bd9ba6d` | Влияет на сборку E2 против SDK, если E2 линкуется с libubox; для чистой Go-реализации (решение №66) не блокирует |
| E1-D3 | Версия LuCI | установлено `26.320.60423~5331286`; пин — `75a306df84a020c57a631ef5b4c02ace56d93387` | На ACL-механику не влияет; учитывать при сверке версий в прогоне W-11 |
| E1-D4 | `luci-mod-rpc` не установлен | `/ubus` обслуживает `uhttpd-mod-ubus` | Не отклонение от требований: W-11 проверяет `/ubus` (uhttpd-mod-ubus), а не rpcd-путь LuCI |
| E1-D5 | `-A 1` в строке uhttpd | `-A` = TCP keepalive timeout | Никакого отношения к авторизации; зафиксировано, чтобы не спутать с `-a` при будущих прогонах |

Совпадают с пинами: rpcd `d99f703e`, ubus `24864e78`. По rpcd — ключевому компоненту для `session.access` — расхождения нет.

---

## 8. Что не проверялось

- **T-01** (HTTP без `Authorization`, ожидается `-32002`) — не входил в разрешение этой задачи; на установленной сборке uhttpd не проверялся.
- **T-04…T-12**, включая создание сессий, `session.grant/revoke/destroy`, остановку rpcd, установку пакета.
- Любые вызовы бизнес-методов `vpnmanager.*` — объекта нет, вызовы запрещены.
- Значения `no_ubusauth` и `ubus_prefix` для других UCI-секций uhttpd — читался только `uhttpd.main`.

---

## 9. Сводка

| Проверка | Ожидание | Факт | Итог |
|---|---|---|---|
| T-00.1 модель/версия | AX3000T, 25.12.6 | AX3000T, 25.12.6 `r33311-981c978eff` | PASS |
| T-00.2 платформа/ядро | mediatek/filogic, aarch64 | `mediatek/filogic`, `aarch64_cortex-a53`, ядро 6.12.112 | PASS |
| T-00.3 пакеты | rpcd/ubus/uhttpd/LuCI установлены | установлены; версии в §3.2 | PASS (с отклонениями §7) |
| T-00.4 ubus-сокет | существует | `/var/run/ubus/ubus.sock` | PASS |
| T-00.5 параметры uhttpd | `ubus_prefix=/ubus`, `script_timeout=60` | `/ubus`, `60`, `ubus_socket`/`no_ubusauth` не заданы | PASS |
| T-00.6 ACL-файлы | список получен | 9 файлов, `vpnmanager` отсутствует | PASS |
| T-00.7 объекты | `session`, `system` есть, `vpnmanager` нет | так и есть | PASS |
| T-00.8 `unauthenticated` | без `vpnmanager.*` | только `session.access/login` | PASS |
| Предусловие `no_ubusauth=0` | 0 | 0 (ключ не задан, `-a` отсутствует) | PASS |
| T-02 | `access:false` | `{"access": false}` | PASS |
| T-03 | `access:true` | `{"access": true}` | PASS |

Неожиданных ответов, ошибок, обрывов связи и потери доступности устройства не было; повторных попыток не потребовалось.

---

## 10. Выводы

1. Устройство соответствует зафиксированному в №64/№66 профилю: AX3000T, OpenWrt 25.12.6, `mediatek/filogic`, ядро 6.12.112.
2. Предусловие W11-07 по конфигурации выполнено: `no_ubusauth` эффективно равен 0, группа `unauthenticated` не содержит `vpnmanager.*`.
3. Механизм отказа на уровне rpcd воспроизведён в обе стороны: `access:false` для `vpnmanager.status`, `access:true` для `session.access` при SID `000…0`.
4. **E1 не объявляется полностью пройденным**, потому что: (а) HTTP-путь (T-01) на установленной сборке uhttpd не проверялся и пин uhttpd не совпадает с установленной версией; (б) libubox и LuCI также отличаются от пинов №66. Для E2 (чистая Go-реализация ubus без libubox) эти расхождения не блокирующие, но должны быть учтены в прогоне W-11.
5. **W-11 не пройден.** Ни одна из 12 проверок §9 задания №60 в боевом виде не выполнялась: пакета `vpnmanager`, ACL-файла и ubus-объектов на устройстве нет, E2 и E3 не реализованы.
6. Влияние на задачу №67 (E2): подтверждены путь сокета `/var/run/ubus/ubus.sock`, наличие `ubusd`/`rpcd` и штатного `session`, отсутствие посторонних ACL на `vpnmanager`. Транспорт E2 может разрабатываться против зафиксированного протокола; для проверки на устройстве потребуется отдельное разрешение на установку пакета.
7. Для прогона W-11 потребуется заново зафиксировать версии uhttpd/libubox/LuCI и, при необходимости, перепроверить §4 №66 по установленной ревизии uhttpd.

---

## 11. Соблюдение запретов

Не выполнялось: `session.create/login/grant/revoke/destroy`; установка, обновление и удаление пакетов; изменение UCI; правка ACL и `/etc/config/rpcd`, `/etc/config/uhttpd`; изменения сети и firewall; запись файлов на устройство; остановка, запуск и перезапуск служб; изменение `no_ubusauth` и таймаутов; перезагрузка и сброс; T-04…T-12; вызовы методов `vpnmanager.*`.

Выполнялись только READ-ONLY команды: `date`, `ubus call system board`, `cat /etc/openwrt_release`, `uname -a`, `apk --print-arch`, `apk list -I` (с фильтром), `ls`, `ps w`, `uci -q get` (четыре ключа), `cat` одного ACL-файла, `grep`, `ubus list`, `/usr/sbin/uhttpd -h`, два вызова `session.access`.

Состояние устройства не изменилось: службы не перезапускались, конфигурация не менялась, сессии не создавались.

---

## 12. Git

Ветка `w11-e1-read-only-precheck` от `8fe3dfd2ce80246d226057fe0902594b7bbd7c02`. Добавлен только этот файл. Коммит: `docs: record W-11 E1 read-only router precheck`. Merge не выполняется.
