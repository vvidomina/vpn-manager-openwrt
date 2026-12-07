#!/bin/sh
# Проверка harness-контракта analysis/80 §7 на настоящем xray.ProcessManager.
# Запускается на Linux-хосте (WSL2) во временном корне; роутер не затрагивается.
# Xray подменяется stub-скриптом: проверяется проводка менеджера, не сеть.
set -eu

ROOT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$ROOT_DIR"
T=$(mktemp -d "${TMPDIR:-/tmp}/vpm-harness.XXXXXX")
PASS=0
FAIL=0
BLOCKED=0
trap 'rm -rf "$T"' EXIT HUP INT TERM

ok() { PASS=$((PASS + 1)); printf 'PASS %s\n' "$1"; }
bad() { FAIL=$((FAIL + 1)); printf 'FAIL %s\n' "$1"; }
blocked() { BLOCKED=$((BLOCKED + 1)); printf 'BLOCKED %s\n' "$1"; }
check() { if [ "$2" = "$3" ]; then ok "$1"; else bad "$1 (ожидалось '$3', получено '$2')"; fi; }
contains() { case "$2" in *"$3"*) ok "$1" ;; *) bad "$1 (нет '$3' в '${2:-<пусто>}')" ;; esac; }
rc_of() { "$@" >/dev/null 2>&1 && echo 0 || echo $?; }
wait_state() { i=0; while [ "$i" -lt 60 ]; do [ -s "$1" ] && return 0; sleep 0.1; i=$((i + 1)); done; return 1; }
settle() { sleep 0.4; }

CTL="$T/vpmtestctl"
go build -o "$CTL" ./cmd/vpmtestctl || { echo "сборка vpmtestctl не удалась" >&2; exit 3; }

case "$(uname -s)" in
	Linux | Darwin) : ;;
	*)
		blocked "harness проверяется только на unix-хосте"
		exit 0
		;;
esac

BIN="$T/bin"
RT="$T/run"
mkdir -p "$BIN" "$RT"
XRAY="$BIN/xray"
CFG="$T/config.json"
LOCK="$RT/xray.lock"
PIDF="$RT/xray.pid"
printf '{"inbounds":[]}\n' > "$CFG"

# stub: живёт до Stop. exec исключает потомков, которые унаследовали бы lock-fd
# и удерживали бы лок после остановки ребёнка.
printf '#!/bin/sh\nexec sleep 30\n' > "$XRAY"
chmod 0755 "$XRAY"

common="--binary $XRAY --config $CFG --runtime-dir $RT --lock $LOCK --pid $PIDF"

# 1. --version.
out=$("$CTL" --version) && rc=0 || rc=$?
check "version: код 0" "$rc" 0
contains "version: содержит версию" "$out" "vpmtestctl"

# 2. lockprobe на свободном локе.
check "lockprobe свободного лока: 0" "$(rc_of "$CTL" lockprobe --lock "$LOCK")" 0

# 3. once: старт, статус, остановка, отсутствие остатков.
ST="$T/once-state.json"
check "once: код 0" "$(rc_of "$CTL" once $common --state "$ST")" 0
check "once: state STOPPED" "$(sed -n 's/.*"state":"\([A-Z_]*\)".*/\1/p' "$ST")" STOPPED
check "once: нет остатков" "$(find "$RT" -name '.xray-*.json' | wc -l | tr -d ' ')" 0
check "once: PID-файл убран" "$([ -e "$PIDF" ] && echo yes || echo no)" no
settle

# 4. Повторные циклы: новый PID на цикл, нет утечки runtime-файлов.
out=$("$CTL" cycle $common --count 3 2>"$T/cycle.err") && rc=0 || rc=$?
check "cycle: код 0" "$rc" 0
check "cycle: три цикла" "$(printf '%s\n' "$out" | grep -c '^cycle ')" 3
check "cycle: три разных PID" "$(printf '%s\n' "$out" | awk '/^cycle /{print $4}' | sort -u | wc -l | tr -d ' ')" 3
contains "cycle: остатки 0" "$out" "residue 0"
settle

# 5. Независимая проба лока: удержанный лок обязан быть виден.
"$CTL" lockprobe --lock "$LOCK" --hold 3s >/dev/null 2>&1 &
holder=$!
sleep 0.5
check "lockprobe удержанного лока: не 0" "$([ "$(rc_of "$CTL" lockprobe --lock "$LOCK")" -ne 0 ] && echo nonzero || echo zero)" nonzero
wait "$holder" 2>/dev/null || true
settle
check "lockprobe после освобождения: 0" "$(rc_of "$CTL" lockprobe --lock "$LOCK")" 0

# 6. Singleton: работающий Xray держит flock(2); второй Start отклоняется.
ST="$T/serve-live.json"
"$CTL" serve $common --state "$ST" >"$T/live.out" 2>"$T/live.err" &
live=$!
if wait_state "$ST"; then ok "serve: состояние записано"; else bad "serve: состояние не появилось"; fi
contains "serve: state file RUNNING" "$(cat "$ST")" '"running":true'
check "lockprobe при работающем Xray: не 0 (flock(2))" "$([ "$(rc_of "$CTL" lockprobe --lock "$LOCK")" -ne 0 ] && echo nonzero || echo zero)" nonzero
check "второй Start при занятом локе: код 3" "$(rc_of "$CTL" once $common)" 3
check "второй Start: VM_ERR_CONFLICT" "$(sed -n 's/.*\(VM_ERR_CONFLICT\).*/\1/p' "$T/live.err"; "$CTL" once $common 2>&1 >/dev/null | sed -n 's/.*\(VM_ERR_CONFLICT\).*/\1/p')" VM_ERR_CONFLICT
kill -TERM "$live" 2>/dev/null || true
wait "$live" 2>/dev/null && rc=0 || rc=$?
check "serve: штатный выход по SIGTERM" "$rc" 0
settle
check "serve: остатки убраны" "$(find "$RT" \( -name '.xray-*.json' -o -name 'xray.pid' \) | wc -l | tr -d ' ')" 0
check "serve: лок освобождён" "$(rc_of "$CTL" lockprobe --lock "$LOCK")" 0

# 7. D-16: неожиданное завершение ребёнка → событие и DEGRADED/ENGINE_DOWN, без перезапуска.
printf '#!/bin/sh\nsleep 0.8\nexit 1\n' > "$XRAY"
ST="$T/serve-state.json"
"$CTL" serve $common --state "$ST" >"$T/serve.out" 2>"$T/serve.err" &
srv=$!
sleep 2.2
contains "serve: состояние DEGRADED" "$(cat "$ST" 2>/dev/null)" '"state":"DEGRADED"'
contains "serve: причина ENGINE_DOWN" "$(cat "$ST" 2>/dev/null)" "DEGRADED/ENGINE_DOWN"
contains "serve: событие child-exit" "$(cat "$ST.events" 2>/dev/null)" '"event":"child-exit"'
contains "serve: событие помечено unexpected" "$(cat "$ST.events" 2>/dev/null)" '"unexpected":true'
check "serve: один запуск, без автоперезапуска" "$(grep -c '"event":"start"' "$ST.events" 2>/dev/null || echo 0)" 1
kill -TERM "$srv" 2>/dev/null || true
wait "$srv" 2>/dev/null && rc=0 || rc=$?
check "serve: штатный выход по SIGTERM" "$rc" 0
settle
check "serve: остатки убраны" "$(find "$RT" \( -name '.xray-*.json' -o -name 'xray.pid' \) | wc -l | tr -d ' ')" 0

# 8. То, что нельзя воспроизвести без реального /proc и ядра роутера.
blocked "проверка чужого Xray-процесса требует реального /proc и ядра роутера"

printf '\nPASS=%d FAIL=%d BLOCKED=%d\n' "$PASS" "$FAIL" "$BLOCKED"
[ "$FAIL" -eq 0 ]
