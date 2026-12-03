# №73. Сравнение вариантов сборки Xray для OpenWrt

> **Document status (Task 77, 2026-12-02).** Historical technical study executed
> on 2026-12-01. It records build measurements made before decision D-15 and is
> **not** the current build authority: D-15 fixed the full unmodified upstream
> Xray build, and the Minimal variant was rejected. Its Russian body is retained
> unchanged until the historical translation pass (Task 78); this notice is the
> authoritative current-status statement for the document.

Дата: 01.12.2026.

**Исторический статус.** Техническое исследование завершено; вариант выбран владельцем. Решением D-15 (01.12.2026, №14 §12) принята только полная штатная upstream-сборка Xray; Minimal был экспериментом и **отвергнут**. Сравнение воспроизводимо в описанной среде. D-04, функциональный scope v1, UI, API, модели, валидаторы, lifecycle №72, APK packaging и основной код проекта не изменялись. Выбор зафиксирован документально: интеграция Xray в продукт, сборка Release APK и lifecycle не начинались. Тестовые APK не устанавливались на роутер, `sysupgrade`, `apk add/del` и сетевые изменения на AX3000T не выполнялись.

## 1. Цель и определения

Цель — измерить, насколько уменьшение Xray за счёт исключения ненужной функциональности уменьшает размер бинарника, тестового APK и установленного payload, и определить цену этого уменьшения для VPN Manager.

Критерий выбора в задании — **экономия постоянного хранилища (flash) и размера пакета**. Производительность (throughput, latency, CPU, RAM) не измерялась и не является критерием.

- **Full** — базовая штатная upstream-сборка `XTLS/Xray-core` `v26.11.9` без исключения функциональных модулей, с upstream registry `main/distro/all`.
- **Minimal** — производная экспериментальная сборка того же commit с локальным registry для VPN Manager: VLESS, REALITY, XHTTP, обязательные app-компоненты, `freedom`, `blackhole`, TPROXY-inbound (`dokodemo-door`), SOCKS для проектного preflight/health-пути, API и Observatory. VMess и Trojan исключены из registry **и из JSON-декодера**, а не отключены пользовательской конфигурацией.

Minimal не является постоянным форком и не предлагается как замена upstream. Это изолированный эксперимент с временным patch вне Git.

> **О названиях.** Обозначения `Full` и `Minimal` — исторические метки эксперимента; они сохранены только для сравнительных таблиц и измерений. `Full` в таблицах означает базовую штатную upstream-сборку, а не отдельный продуктовый вариант: продуктовый компонент называется `xray` и поставляется как штатная полная сборка upstream. `Minimal` — отвергнутый экспериментальный вариант, в продукт он не входит. Термины `Full Xray`, `Xray Full`, `xray-full` как название компонента, бинарника или варианта поставки не используются.

## 2. Источники и точная ревизия

| Параметр | Значение |
|---|---|
| Upstream | `https://github.com/XTLS/Xray-core` |
| Тег | `v26.11.9` |
| Ожидаемый commit | `676eaf66f8f05d4d558ee7a74b4736623d3feeb9` |
| Фактический commit после checkout | `676eaf66f8f05d4d558ee7a74b4736623d3feeb9` — совпал |
| Дата commit | 2026-11-09 05:27:09 +0000 |
| Автор | RPRX `<63339210+RPRX@users.noreply.github.com>` |
| Тег | lightweight tag, указывает непосредственно на commit; `git verify-tag` возвращает `cannot verify a non-tag object of type commit` |
| Подпись commit | commit содержит RSA-подпись ключом `B5690EEEBB952194`. GitHub API для commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9` возвращает `verified: true`, `reason: valid`. Локально `git verify-commit` — `Can't check signature: No public key`: публичный ключ не получен, `https://github.com/RPRX.gpg` сообщает, что пользователь не загрузил GPG-ключи |
| Архив исходников | `https://github.com/XTLS/Xray-core/archive/refs/tags/v26.11.9.tar.gz` |
| SHA-256 архива | `d5a47bed1b85e1cdfe3cb2f88a02e2db7144f0f8bee541d20b84fafa8fdf6c8d` |
| Размер архива | 1 318 102 байта |

SHA-256 архива вычислен локально для скачанного GitHub-архива; upstream не публикует отдельную контрольную сумму именно source-архива, поэтому это **не** называется официальной опубликованной суммой. Подпись commit подтверждена только по пометке GitHub API (`verified: true`, `reason: valid`); локальная криптографическая проверка не выполнялась, потому что публичный ключ недоступен. Тег `v26.11.9` остаётся lightweight и отдельно не подписан. Provenance ограничен проверкой tag → commit по GitHub, пометкой GitHub API и локальным SHA-256 архива. Это ограничение существенно и не скрывается.

Изученные upstream-файлы:

- `main/main.go` — импортирует `main/commands/base` и blank import `main/distro/all`;
- `main/distro/all/all.go` — регистрирует приложения, inbound/outbound, транспорты, JSON/TOML/YAML и CLI через blank imports;
- `main/json/json.go` — JSON loader вызывает `infra/conf` и `infra/conf/serial`;
- `infra/conf/xray.go` — карты `protocol` → config builder;
- `infra/conf/vmess.go`, `infra/conf/trojan.go` — protocol-specific JSON config;
- `README.md` — upstream-команды сборки и `-trimpath -buildvcs=false -ldflags="-s -w -buildid="`.

## 3. Среда и параметры сборки

| Параметр | Значение |
|---|---|
| Среда | WSL2 Ubuntu 24.04.5 LTS (Noble), x86_64 |
| Go | `go1.27.4 linux/amd64`, `GOROOT=/usr/lib/go-1.27`, `GOTOOLCHAIN=auto` |
| OpenWrt SDK | `openwrt-sdk-25.12.6-mediatek-filogic_gcc-14.3.0_musl.Linux-x86_64` |
| apk-tools | 3.0.5 |
| Целевая платформа | `mediatek/filogic`, `aarch64_cortex-a53` |
| `GOOS` | `linux` |
| `GOARCH` | `arm64` |
| `GOARM64` | `v8.0` |
| `CGO_ENABLED` | `0` |
| Компилятор | Go, без OpenWrt GCC; Xray статический |
| Commit | `676eaf66f8f05d4d558ee7a74b4736623d3feeb9` для обоих вариантов |

Одинаковые параметры для Full и Minimal:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 \
go build -o <output> -trimpath -buildvcs=false \
  -gcflags="all=-l=4" \
  -ldflags="-X github.com/xtls/xray-core/core.build=676eaf6 -s -w -buildid=" \
  ./main
```

Full:

```text
/home/user/xray-73 → commit 676eaf6 → xray-full
```

Minimal:

```text
/home/user/xray-73-min2 → тот же commit + minimal-v2.patch → xray-minimal-v2
```

Для функциональных проверок собраны host-бинарники `linux/amd64` из тех же двух деревьев с теми же флагами. Целевые ARM64-бинарники не запускались на x86: QEMU в WSL отсутствует. Проверка функциональности ниже относится к исходникам и host-сборке, а не к исполнению ARM64 на роутере.

## 4. Архитектурный анализ: почему одного `-tags` недостаточно

В `v26.11.9` нет upstream build tags для исключения VMess/Trojan. `main/main.go` безусловно импортирует `main/distro/all`; `all.go` регистрирует функции через blank imports. Удаление строки из `all.go` убирает регистрацию handler-а, но **не обязательно** убирает код из бинарника: JSON-декодер `infra/conf` — единый Go-пакет, который импортирует почти все протоколы и транспорты.

Проверка это подтвердила:

- после удаления VMess/Trojan только из `all.go` их пакеты всё ещё попадали в `go list -deps ./main` через `infra/conf`;
- поэтому Minimal v1 дал лишь 32 702 588 байт против 32 964 732 байт Full (около 0,8 %);
- для Minimal v2 удалены `infra/conf/vmess.go`, `infra/conf/trojan.go` и соответствующие записи в `infra/conf/xray.go`; после этого `go list -deps ./main` для Minimal больше не содержит `proxy/vmess*` и `proxy/trojan`.

Полностью исключить все неиспользуемые протоколы и транспорты из общего `infra/conf` без более широкого локального патча не удалось. В Minimal остаются пакеты `proxy/shadowsocks`, `proxy/hysteria`, `proxy/masque`, `proxy/wireguard`, `proxy/http`, `proxy/dns`, `proxy/loopback`, `proxy/tun`, поскольку их config-типы импортируются общим `infra/conf` и частично `infra/conf/transport_method.go`. Это **не** означает, что они зарегистрированы как рабочие протоколы Minimal; это означает, что их код присутствует в бинарнике через JSON-декодер. Дальнейшая чистка требует более инвазивного изменения decoder/transport config и в этом задании не выдаётся за выполненную.

Следовательно, Minimal v2 — корректно проверенный вариант с фактическим исключением VMess/Trojan, CLI, TOML и YAML, но не «идеально минимальный» бинарник по всем optional-компонентам.

## 5. Способ получения Minimal и точный diff

Использован временный patch в отдельной копии исходников, без fork и без изменений в основном репозитории. `git diff` сохранён вне Git:

```text
/home/user/xray-73-artifacts/minimal-v2.patch
SHA-256: b2b65b70df5bdf7990e5e62f9fcc04909b2c3708a0bbcbb654d1dfb340ccb304
Размер: 17 195 байт
```

Статистика патча:

```text
infra/conf/trojan.go   | 205 -------------------------------------------------
infra/conf/vmess.go    | 185 --------------------------------------------
infra/conf/xray.go     |  10 ---
main/distro/all/all.go |  60 +++------------
4 files changed, 11 insertions(+), 449 deletions(-)
```

Ключевой фрагмент `infra/conf/xray.go`:

```diff
@@ -33,8 +33,6 @@ var (
		"mixed":         func() interface{} { return new(SocksServerConfig) },
		"socks":         func() interface{} { return new(SocksServerConfig) },
		"vless":         func() interface{} { return new(VLessInboundConfig) },
-		"vmess":         func() interface{} { return new(VMessInboundConfig) },
-		"trojan":        func() interface{} { return new(TrojanServerConfig) },
		"wireguard":     func() interface{} { return &WireGuardConfig{IsClient: false} },
@@ -51,8 +49,6 @@ var (
		"shadowsocks": func() interface{} { return new(ShadowsocksClientConfig) },
		"socks":       func() interface{} { return new(SocksClientConfig) },
		"vless":       func() interface{} { return new(VLessOutboundConfig) },
-		"vmess":       func() interface{} { return new(VMessOutboundConfig) },
-		"trojan":      func() interface{} { return new(TrojanClientConfig) },
		"hysteria":    func() interface{} { return new(HysteriaClientConfig) },
@@ -261,12 +257,6 @@ func validateOutboundTransportSecurity(...)
-	if tjCfg, ok := rawConfig.(*TrojanClientConfig); ok {
-		if requiresTransportSecurity(tjCfg.Servers[0].Address) {
-			return errors.New("trojan without TLS is prohibited unless the server address is a private IP or domain")
-		}
-	}
-
	return nil
 }
```

Minimal `main/distro/all/all.go` содержит только:

```go
package all

import (
	// Mandatory core features.
	_ "github.com/xtls/xray-core/app/dispatcher"
	_ "github.com/xtls/xray-core/app/proxyman/inbound"
	_ "github.com/xtls/xray-core/app/proxyman/outbound"

	// VPN Manager API: only ObservatoryService is required.
	_ "github.com/xtls/xray-core/app/commander"
	_ "github.com/xtls/xray-core/app/observatory/command"

	// VPN Manager features.
	_ "github.com/xtls/xray-core/app/geodata"
	_ "github.com/xtls/xray-core/app/log"
	_ "github.com/xtls/xray-core/app/observatory"
	_ "github.com/xtls/xray-core/app/policy"
	_ "github.com/xtls/xray-core/app/router"
	_ "github.com/xtls/xray-core/app/stats"
	_ "github.com/xtls/xray-core/transport/internet/tagged/taggedimpl"

	// Project inbound/outbound set. dokodemo-door is the TPROXY inbound;
	// socks remains for the project preflight/health path.
	_ "github.com/xtls/xray-core/proxy/blackhole"
	_ "github.com/xtls/xray-core/proxy/dokodemo"
	_ "github.com/xtls/xray-core/proxy/freedom"
	_ "github.com/xtls/xray-core/proxy/socks"
	_ "github.com/xtls/xray-core/proxy/vless/inbound"
	_ "github.com/xtls/xray-core/proxy/vless/outbound"

	// Required transports: TCP, TLS, REALITY, XHTTP (splithttp), UDP.
	_ "github.com/xtls/xray-core/transport/internet/headers/http"
	_ "github.com/xtls/xray-core/transport/internet/headers/noop"
	_ "github.com/xtls/xray-core/transport/internet/reality"
	_ "github.com/xtls/xray-core/transport/internet/splithttp"
	_ "github.com/xtls/xray-core/transport/internet/tcp"
	_ "github.com/xtls/xray-core/transport/internet/tls"
	_ "github.com/xtls/xray-core/transport/internet/udp"

	// JSON config and file loader.
	_ "github.com/xtls/xray-core/main/confloader/external"
	_ "github.com/xtls/xray-core/main/json"
)
```

Удалённые `infra/conf/vmess.go` и `infra/conf/trojan.go` целиком содержатся в patch-файле; их удаление обязательно, иначе `infra/conf` продолжает импортировать protocol packages. Это локальное изменение upstream, а не поддержанный upstream режим.

## 6. Состав Full и Minimal

### 6.1. Full

Full сохраняет upstream `main/distro/all/all.go`: все app-компоненты, все inbound/outbound, все транспорты, JSON/TOML/YAML, CLI `main/commands/all` и API-команды. В dependency-графе — **163** пакета `github.com/xtls/xray-core/*` и **168** Go-модулей (включая транзитивные).

### 6.2. Minimal

Оставлены:

- обязательные app: `dispatcher`, `proxyman/inbound`, `proxyman/outbound`;
- API: `commander`, `observatory/command`;
- проект: `geodata`, `log`, `observatory`, `policy`, `router`, `stats`, `taggedimpl`;
- inbound/outbound: `blackhole`, `dokodemo`, `freedom`, `socks`, `vless/inbound`, `vless/outbound`;
- транспорты: `tcp`, `tls`, `reality`, `splithttp` (XHTTP), `udp`, headers `http`/`noop`;
- JSON loader: `main/json`, `main/confloader/external`.

Исключены из registry:

- VMess (`inbound`, `outbound`, protocol/encoding/aead);
- Trojan;
- HTTP, Shadowsocks, Loopback, MASQUE, WireGuard, DNS outbound, TUN; `socks` оставлен как проектный inbound/outbound, `dokodemo-door` — как TPROXY inbound;
- gRPC, HTTPUpgrade, KCP, MASQUE transport, WebSocket, XDrive;
- app DNS/fakedns, metrics, reverse, log/proxyman/stats command; `geodata` оставлен для routing;
- CLI `main/commands/all`, TOML, YAML.

Удалённые из dependency-графа пакеты Minimal относительно Full:

```text
main/commands/all
main/commands/all/api
main/commands/all/base64
main/commands/all/convert
main/commands/all/tls
main/toml
main/yaml
proxy/trojan
proxy/vmess
proxy/vmess/aead
proxy/vmess/encoding
proxy/vmess/inbound
proxy/vmess/outbound
```

`go list -deps ./main`: Full — 163, Minimal — 150 пакетов Xray. Go-модулей в обоих — 168: удалённые пакеты не удалили транзитивные module requirements, а общий `infra/conf` сохраняет часть optional protocol packages.

Остаточные optional-пакеты в Minimal (код присутствует через общий decoder, но не зарегистрирован как рабочий протокол): `proxy/dns`, `proxy/http`, `proxy/hysteria`, `proxy/hysteria/account`, `proxy/loopback`, `proxy/masque`, `proxy/shadowsocks`, `proxy/shadowsocks_2022`, `proxy/tun`, `proxy/wireguard`. Это ограничение состава и потенциальный резерв дальнейшей оптимизации, а не заявление о полноте Minimal.

## 7. Точные размеры

### 7.1. Бинарник

| Вариант | До strip, байт | После strip, байт | После strip, KiB | После strip, MiB |
|---|---:|---:|---:|---:|
| Full | 48 415 538 | 32 964 732 | 32 192.121 | 31.4376 |
| Minimal v2 | 47 499 940 | 32 309 372 | 31 552.121 | 30.8126 |

`size` для stripped-файлов:

| Вариант | text | data | bss |
|---|---:|---:|---:|
| Full | 31 832 181 | 988 571 | 34 056 800 |
| Minimal | 31 300 985 | 976 923 | 34 056 064 |

Разница unstripped-файлов: 915 598 байт. Разница stripped-файлов: **655 360 байт**. Размер удалённой отладочной/символьной части (разность unstripped и stripped) — примерно 15,45 MB у Full и 15,19 MB у Minimal; это не отдельный «debug-only» артефакт, а разница файлов после `-s -w`.

Оба файла:

```text
ELF 64-bit LSB executable, ARM aarch64, version 1 (SYSV), statically linked, stripped
```

`readelf -d` не находит dynamic section; `NEEDED`-библиотек нет.

### 7.2. Сжатый тестовый APK

Подготовлены два контролируемых пакета `xray-build-test-26.11.9-r0`, arch `aarch64_cortex-a53`, одинаковые metadata, структура, `/etc/xray-test/common.json` (14 байт), одинаковый `apk mkpkg`, единственное содержательное различие — `/usr/bin/xray`.

| Вариант | APK, байт | APK, KiB | APK, MiB | SHA-256 |
|---|---:|---:|---:|---|
| Full | 12 140 328 | 11 855.789 | 11.5779 | `9f3c5adfc12f93f6bba46a6e5ca6fbeffc8c084a3edc2a29b8d8134adaf5503f` |
| Minimal | 11 942 829 | 11 662.919 | 11.3896 | `23155a50a4a8498cf6593e1704f18abe64885be10a80b7d3aabd6dc203673f8c` |

Metadata пакета: `depends` пустой, `provides` пустой; оба пакета содержат только `etc/xray-test/common.json` и `usr/bin/xray`. Это **тестовые пакеты для измерения**, а не Release APK `vpnmanager`; размер будущего единого APK будет больше за счёт `vpnmand`, defaults, LuCI/ACL, init-скриптов, конфигурации и других файлов.

### 7.3. Установленный payload

| Вариант | `/usr/bin/xray`, байт | `common.json`, байт | Логический payload, байт | Выделено ФС (`du -B1`), байт |
|---|---:|---:|---:|---:|
| Full | 32 964 732 | 14 | 32 964 746 | 32 972 800 |
| Minimal | 32 309 372 | 14 | 32 309 386 | 32 317 440 |

`apk info` после локальной установки в отдельный root сообщает округлённо `31 MiB` для Full и `30 MiB` для Minimal. Точные значения — в таблице; округление APK не используется для расчёта экономии.

Дополнительные runtime-файлы Xray: только сам бинарник. `geosite.dat`/`geoip.dat`, конфигурация, логи и каталоги VPN Manager в тестовые APK не включались; для реального проекта они добавляются отдельно и не входят в измеренную разницу.

### 7.4. Зависимости

- ELF: статическая сборка, dynamic section отсутствует, `NEEDED` нет.
- APK metadata: `depends` пустой; тестовые пакеты не требуют runtime-библиотек.
- Go modules: 168 в обоих деревьях; это build-time module graph, а не runtime-зависимости установленного файла.
- Xray packages: 163 Full / 150 Minimal.
- Внешние assets: в тестовых APK отсутствуют; `geodata` оставлен в Minimal как компонент routing, но `.dat`-файлы не включены.

## 8. Экономия

Формула: `(Full - Minimal) / Full × 100 %`.

| Показатель | Full | Minimal | Абсолютная разница | Экономия |
|---|---:|---:|---:|---:|
| Бинарник после strip | 32 964 732 B | 32 309 372 B | 655 360 B | **1.9881 %** |
| Бинарник до strip | 48 415 538 B | 47 499 940 B | 915 598 B | 1.8911 % |
| Сжатый тестовый APK | 12 140 328 B | 11 942 829 B | 197 499 B | **1.6268 %** |
| Логический установленный payload | 32 964 746 B | 32 309 386 B | 655 360 B | **1.9881 %** |
| Выделено ФС (`du`) | 32 972 800 B | 32 317 440 B | 655 360 B | **1.9881 %** |

Экономия не смешивается: 1,99 % относится к бинарнику/установленному payload, 1,63 % — к сжатому APK. В будущем едином APK вклад Xray в сжатый размер ориентировочно соответствует разнице тестовых APK (около 0,20 MB), но итоговый размер APK не равен 11,94 MB и в этом задании не прогнозируется как Release-размер.

## 9. Функциональные проверки

Тестовые конфигурации лежат вне Git: `/home/user/xray-73-tests/`. Использованы фиктивные UUID, тестовый public key REALITY, фиктивные адреса и пароль; реальные секреты, private keys и токены подписок не применялись.

Общий тест `vless-reality-xhttp.json` содержит:

- `dokodemo-door` TPROXY inbound на `127.0.0.1:12345`;
- SOCKS inbound на `127.0.0.1:10808` для preflight/health-пути;
- VLESS outbound с `network: "xhttp"`, `security: "reality"`, `realitySettings`, `xhttpSettings`;
- `freedom` и `blackhole`;
- routing с direct-правилом и balancer/catch-all, `fallbackTag: "block"`;
- API `127.0.0.1:18080` только с `ObservatoryService`;
- `observatory` с `probeUrl`, `probeInterval: "300s"`, `enableConcurrency: true`.

| Проверка | Full | Minimal | Примечание |
|---|---|---|---|
| VLESS outbound, `run -test` | PASS | PASS | `Configuration OK.` |
| REALITY распознаётся | PASS | PASS | в составе stream settings |
| XHTTP (`xhttp` → `splithttp`) распознаётся | PASS | PASS | `Configuration OK.` |
| VLESS + REALITY + XHTTP вместе | PASS | PASS | `Configuration OK.` |
| `freedom`/`blackhole` и routing/balancer | PASS | PASS | конфигурация собирается |
| API listener | PASS | PASS | порт `127.0.0.1:18080` слушается |
| `ObservatoryService.GetOutboundStatus` | PASS (RPC) | PASS (RPC) | RPC вернул status; probe ожидаемо dead из-за фиктивного сервера |
| Запуск процесса | PASS | PASS | процесс жив, слушатели 12345/10808/18080 |
| Остановка SIGTERM | PASS, `wait_rc=0` | PASS, `wait_rc=0` | оба варианта |
| VMess config | PASS | **FAIL**, rc 23 | `unknown config id: vmess` |
| Trojan config | PASS | **FAIL**, rc 23 | `unknown config id: trojan` |

Вывод Minimal для VMess:

```text
Failed to start: main: failed to load config files: [...]
> infra/conf: failed to build outbound config with tag vmess-out
> infra/conf: failed to load outbound detour config for protocol vmess
> infra/conf: unknown config id: vmess
```

Вывод Minimal для Trojan — аналогичный, `unknown config id: trojan`. Ошибка однозначна: протокол не зарегистрирован в JSON-декодере.

`xray run -test` проверяет конфигурацию, но не сетевое соединение. Реального тестового сервера VLESS+REALITY+XHTTP не было; end-to-end проверка **BLOCKED**. Observatory RPC вернул ошибку пробы (фиктивный outbound), что подтверждает регистрацию сервиса, но не доступность реального сервера.

Функциональные проверки выполнены на `linux/amd64` host-бинарниках, собранных из тех же исходников. Целевые ARM64-бинарники проверены только как ELF (архитектура, статическая линковка, отсутствие dynamic section); запуск ARM64 на целевом CPU/в QEMU не выполнялся.

## 10. Ограничения и непроверенные сценарии

- Реальный AX3000T, установка APK, `apk add/del/upgrade`, procd, firewall, TPROXY, `sysupgrade` и сетевой трафик не проверялись.
- Тестовые APK не устанавливались на роутер; локальная установка в отдельный root WSL — только проверка метаданных/размера.
- Нет end-to-end соединения с реальным VLESS+REALITY+XHTTP сервером.
- ARM64-бинарники не исполнялись; функциональность подтверждена host-сборкой.
- Подпись commit не проверена криптографически; tag lightweight; SHA-256 source-архива вычислен локально, не является опубликованной upstream-суммой.
- Minimal не исключает все optional protocol packages из общего `infra/conf`; полный «идеально минимальный» состав не получен. Более широкая чистка decoder/transport config не выполнялась.
- Не проверялись обновления upstream, совместимость с будущими тегами и поведение минимального registry при изменении `infra/conf`.
- W-15/logrotate, lifecycle №72, APK packaging и реальные hooks не являются предметом №73 и не проверялись.

## 11. Риски сопровождения Minimal

1. **Конфликт с upstream.** `main/distro/all/all.go`, `infra/conf/xray.go` и удалённые protocol-файлы придётся сверять при каждом обновлении Xray; upstream не поддерживает такой режим.
2. **Скрытое расширение decoder.** Даже при минимальном registry общий `infra/conf` подключает optional protocols; обновление upstream может вернуть пакеты или изменить зависимости без изменения registry.
3. **Функциональный разрыв.** VMess/Trojan перестают быть рабочими; D-04 требует их в v1. Без изменения решения владельца Minimal нельзя считать совместимым с текущим scope.
4. **Диагностика.** Ошибки `unknown config id` понятны, но пользовательские сценарии импорта VMess/Trojan должны получать явное сообщение, а не выглядеть как повреждённая подписка.
5. **Проверки.** Каждый релиз требует повторного `xray -test`, проверки зависимостей, реального соединения и целевого APK; текущая экономия ~2 % не окупает рост сопровождаемой поверхности без отдельного решения.
6. **Отсутствие постоянного fork.** Патч нельзя терять; его SHA и процедура rebase должны храниться вне Git-истории основного проекта.

## 12. Влияние на D-04 и функциональный scope v1

Сейчас D-04 утверждает для v1:

- VLESS + REALITY;
- VMess;
- Trojan.

Minimal исключает VMess и Trojan из бинарника. Поэтому выбор Minimal — **изменение утверждённого функционального состава**, а не только техническая оптимизация. В №73 D-04 не изменялся; UI, API, модели подписок, валидаторы и тестовые сценарии не затрагивались. **Решение принято:** Minimal отвергнут (D-15, §13), поэтому описанные ниже изменения D-04, импорта, UI/API, тестов и документации не применялись и не требуются; раздел сохранён как объяснение цены урезанной сборки.

Если бы владелец выбрал Minimal, потребовались бы отдельное решение и синхронное изменение:

1. D-04: «v1 поддерживает VLESS + REALITY; VMess и Trojan не входят в v1 и не активируются».
2. Импорт подписок: VMess/Trojan-строки отклоняются с понятным сообщением либо сохраняются как неактивные только при явном продуктовом решении; нельзя молча превращать их в неработающие профили.
3. UI/API/модели: убрать обещания работы VMess/Trojan, обновить статусы, валидаторы и отчёты импорта.
4. Тесты и приёмка: заменить W-06/T-04 и сценарии с VMess/Trojan на проверки отклонения; сохранить VLESS+REALITY+XHTTP.
5. Документация: №14 D-04, №17 матрица требований, №23 тест-план, №05/№07 и связанные ссылки — только после отдельного решения владельца.

Предлагаемая точная формулировка для случая выбора Minimal (не применена):

> **D-04 (предложение, требует решения владельца).** В v1 поддерживаются VLESS + REALITY; VMess и Trojan не входят в функциональный состав v1. Импорт VMess/Trojan отклоняется с явной ошибкой; существующие записи не считаются рабочими и не участвуют в выборе сервера. Xray Minimal не содержит VMess/Trojan; изменение вступает в силу только вместе с обновлением требований, UI/API, моделей, валидаторов и тестов.

Такое изменение D-04 не принято: решением D-15 (§13) D-04 сохраняется без изменений.

## 13. Результат и решение владельца

**Решение владельца (01.12.2026, D-15).** Для VPN Manager принята только полная штатная upstream-сборка Xray: `XTLS/Xray-core`, `v26.11.9`, commit `676eaf66…`, штатный registry `main/distro/all`, без локального patch. Продуктовый бинарник называется `xray` (`/usr/bin/xray`); `Full Xray`, `Xray Full`, `xray-full` не используются.

**Minimal отвергнут.** Измеренная экономия не окупает потерю двух утверждённых протоколов и появление локального патча, который нужно сопровождать при каждом обновлении upstream: 655 360 байт бинарника (1,99 %) и 197 499 байт сжатого тестового APK (1,63 %). Minimal остаётся историческим материалом исследования и в продукт не входит; к тому же он не был полностью очищен — часть optional protocol code оставалась через `infra/conf`.

**D-04 сохраняется без изменений:** в v1 работают VLESS + REALITY, VMess и Trojan. Выбор полной сборки не сужает и не расширяет функциональный состав v1.

**Границы решения.** Решение документальное. Интеграция Xray в APK, сборка Release APK, procd-интеграция и lifecycle не начинались; отчёт не является проверкой ARM64 runtime на роутере или end-to-end соединения.

## 14. Воспроизводимость и артефакты

Экспериментальные артефакты находятся только в WSL, вне Git:

```text
/home/user/xray-73/                 Full upstream checkout
/home/user/xray-73-min2/            Minimal checkout (v2 patch)
/home/user/xray-73-artifacts/
  xray-full                         ARM64 stripped Full
  xray-full-unstripped              ARM64 Full without strip
  xray-minimal-v2                   ARM64 stripped Minimal
  xray-minimal-v2-unstripped        ARM64 Minimal without strip
  xray-full-amd64                   host test build
  xray-minimal-amd64                host test build
  minimal-v2.patch                  exact local diff
  Xray-core-v26.11.9.tar.gz         source archive
  full-deps.txt, min-deps.txt       go list -deps
  removed-packages.txt              package diff
/home/user/xray-73-apk/
  xray-test-full.apk
  xray-test-min.apk
/home/user/xray-73-tests/
  vless-reality-xhttp.json
  vmess.json
  trojan.json
  obsclient/                        temporary gRPC client
  start-full.log, start-minimal.log
```

Контрольные SHA-256:

```text
xray-full (ARM64 stripped):       ed9966026940a7900f61c2d93b32118ff3f1697e00b1e504a8cfd56a24dfd165
xray-minimal-v2 (ARM64 stripped): 6f3523e33f3b3fccd84450ebb5e40325a13b9276a0e2c7d0d72324097702d84a
xray-test-full.apk:               9f3c5adfc12f93f6bba46a6e5ca6fbeffc8c084a3edc2a29b8d8134adaf5503f
xray-test-min.apk:                23155a50a4a8498cf6593e1704f18abe64885be10a80b7d3aabd6dc203673f8c
minimal-v2.patch:                 b2b65b70df5bdf7990e5e62f9fcc04909b2c3708a0bbcbb654d1dfb340ccb304
source archive:                   d5a47bed1b85e1cdfe3cb2f88a02e2db7144f0f8bee541d20b84fafa8fdf6c8d
```

Основные команды:

```bash
# checkout
git clone https://github.com/XTLS/Xray-core.git ~/xray-73
git -C ~/xray-73 checkout v26.11.9
test "$(git -C ~/xray-73 rev-parse HEAD)" = 676eaf66f8f05d4d558ee7a74b4736623d3feeb9

# Full
cd ~/xray-73
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 \
  go build -o ~/xray-73-artifacts/xray-full -trimpath -buildvcs=false \
  -gcflags="all=-l=4" \
  -ldflags="-X github.com/xtls/xray-core/core.build=676eaf6 -s -w -buildid=" ./main

# Minimal: применить minimal-v2.patch к копии и собрать тем же способом
```

Проверки:

```bash
xray-full-amd64 run -test -c vless-reality-xhttp.json   # Configuration OK
xray-minimal-amd64 run -test -c vless-reality-xhttp.json # Configuration OK
xray-minimal-amd64 run -test -c vmess.json               # rc 23, unknown config id
xray-minimal-amd64 run -test -c trojan.json              # rc 23, unknown config id
```

## 15. Git и итог

- Базовая ветка: `task-73-xray-build-comparison`, создана от `origin/main` = `e65f29c0543571dde421afe1c01ada2695a8723c`.
- HEAD на начало задания: `e65f29c0543571dde421afe1c01ada2695a8723c`.
- В Git добавлены только документы; бинарники, APK, исходный архив, patch и тестовые конфигурации не добавлены. Patch Minimal и экспериментальные артефакты остаются вне Git в каталогах §14 как исторические материалы исследования.
- `main` не изменялся; merge и PR не выполнялись.
- Ветка `task-72-lifecycle-implementation` и Ruleset `protect-task-72-branch` не затрагивались.
- Первый коммит отчёта: `ab285469b2310dce57c95382f9ffece38274d416` (`docs: compare full and minimal Xray builds (task 73)`).
- Дополнение к заданию №73 (01.12.2026) фиксирует решение владельца D-15 и обновляет `analysis/14-stage2-decisions.md`, `analysis/52-runtime-integration-plan.md`, `AGENTS.md`, этот отчёт и `analysis/00-README.md`; SHA коммита дополнения фиксируется в ответе исполнителя и в `git log`, отчёт не содержит вымышленного SHA.
- №73 завершён на уровне исследования и зафиксированного выбора. Интеграция Xray в APK и lifecycle №72 без отдельного поручения не начинаются.
