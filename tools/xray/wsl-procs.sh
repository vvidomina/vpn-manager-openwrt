#!/bin/sh
# Start and stop the WSL2-side processes of a Stage-2 scenario with a verified
# identity for each one.
#
# This runs in WSL2 (the build host). The device side has its own helper,
# router-tier2/cleanup.sh, because the two environments have different tools.
#
# Usage:
#   wsl-procs.sh start --record FILE --role NAME [--timeout SECONDS] [--log FILE] -- CMD [ARG...]
#   wsl-procs.sh stop  --record FILE
#   wsl-procs.sh list  --record FILE
#
# Each started process is appended to the record as one line:
#
#   role=server pid=1234 exe=/path/xray start=1767225600 argv=<sha256> [child=1235 childexe=/usr/bin/xray]
#
# `start` is the shell's start time (epoch, from /proc/<pid>/stat plus btime) and
# `argv` is the sha256 of the NUL-separated command line, so a process with the
# same executable but a different job is not mistaken for this one.
#
# `stop` verifies every recorded process *before* it signals anything: the PID must
# exist, /proc/<pid>/exe must equal the recorded path, the start time must match and
# the command line hash must match. Only then SIGTERM, a bounded wait, a repeated
# verification and, if needed, SIGKILL. A PID that does not pass every check is
# never signalled and the record is left in place for inspection.
#
# Process names are never matched by pattern: only recorded PIDs are ever killed,
# and only after the checks above.
set -eu

TERM_WAIT=10
KILL_WAIT=3

fail() {
	echo "FAIL: $*" >&2
	exit 1
}
abort() {
	echo "ABORT: $*" >&2
	exit 1
}

usage() {
	cat >&2 <<'EOF'
usage:
  wsl-procs.sh start --record FILE --role NAME [--timeout SECONDS] [--log FILE] -- CMD [ARG...]
  wsl-procs.sh stop  --record FILE
  wsl-procs.sh list  --record FILE
EOF
	exit 2
}

btime() {
	awk '/^btime / {print $2}' /proc/stat
}

clk_tck() {
	getconf CLK_TCK 2>/dev/null || echo 100
}

# Start time in epoch seconds; empty when the process is gone.
start_epoch() {
	pid=$1
	[ -r "/proc/$pid/stat" ] || return 1
	tics=$(awk '{sub(/.*\) /, ""); print $20}' "/proc/$pid/stat" 2>/dev/null) || return 1
	[ -n "$tics" ] || return 1
	echo $(($(btime) + tics / $(clk_tck)))
}

exe_of() {
	readlink "/proc/$1/exe" 2>/dev/null
}

argv_hash() {
	pid=$1
	[ -r "/proc/$pid/cmdline" ] || return 1
	tr '\0' '\n' <"/proc/$pid/cmdline" | sha256sum | awk '{print $1}'
}

# First child of a process, if any (used for the `timeout` wrapper).
first_child() {
	cat "/proc/$1/task/$1/children" 2>/dev/null | awk '{print $1}'
}

alive() {
	[ -d "/proc/$1" ]
}

case "${1:-}" in
start)
	shift
	RECORD=""
	ROLE=""
	TIMEOUT=""
	LOG=""
	while [ $# -gt 0 ]; do
		case "$1" in
		--record) RECORD=${2:-}; shift 2 ;;
		--role) ROLE=${2:-}; shift 2 ;;
		--timeout) TIMEOUT=${2:-}; shift 2 ;;
		--log) LOG=${2:-}; shift 2 ;;
		--) shift; break ;;
		*) usage ;;
		esac
	done
	[ -n "$RECORD" ] && [ -n "$ROLE" ] && [ $# -gt 0 ] || usage
	case "$ROLE" in
	*[!a-zA-Z0-9_-]*) fail "role '$ROLE' must be letters, digits, '-' or '_'" ;;
	esac
	case "$RECORD" in
	*" "*) fail "record path must not contain spaces" ;;
	esac
	if [ -n "$TIMEOUT" ]; then
		case "$TIMEOUT" in
		'' | *[!0-9]*) fail "--timeout must be a whole number of seconds" ;;
		esac
		[ "$TIMEOUT" -ge 1 ] || fail "--timeout must be at least 1 second"
		set -- timeout -s TERM "$TIMEOUT" "$@"
	fi
	[ -n "$LOG" ] || LOG="$RECORD.log"
	mkdir -p "$(dirname "$RECORD")"
	# nohup keeps the process alive when the caller's shell exits; the optional
	# `timeout` wrapper gives it a hard deadline that also outlives that shell.
	nohup "$@" >>"$LOG" 2>&1 &
	pid=$!
	sleep 1
	alive "$pid" || {
		echo "--- $LOG (tail) ---" >&2
		tail -5 "$LOG" >&2 || true
		fail "process '$ROLE' exited immediately (pid $pid)"
	}
	exe=$(exe_of "$pid")
	[ -n "$exe" ] || fail "cannot read the executable of pid $pid"
	case "$exe" in
	*" (deleted)") fail "pid $pid runs a deleted executable ($exe)" ;;
	esac
	start=$(start_epoch "$pid") || fail "cannot read the start time of pid $pid"
	hash=$(argv_hash "$pid") || fail "cannot read the command line of pid $pid"
	line="role=$ROLE pid=$pid exe=$exe start=$start argv=$hash"
	if [ -n "$TIMEOUT" ]; then
		child=$(first_child "$pid")
		if [ -n "$child" ] && alive "$child"; then
			childexe=$(exe_of "$child")
			[ -n "$childexe" ] && line="$line child=$child childexe=$childexe"
		fi
	fi
	printf '%s\n' "$line" >>"$RECORD"
	echo "started $line"
	;;

stop)
	shift
	RECORD=""
	while [ $# -gt 0 ]; do
		case "$1" in
		--record) RECORD=${2:-}; shift 2 ;;
		*) usage ;;
		esac
	done
	[ -n "$RECORD" ] || usage
	if [ ! -e "$RECORD" ] && [ ! -L "$RECORD" ]; then
		echo "nothing to stop: $RECORD does not exist"
		exit 0
	fi
	[ -f "$RECORD" ] && [ ! -L "$RECORD" ] || abort "$RECORD is not a regular file; nothing was signalled"
	[ -s "$RECORD" ] || abort "$RECORD is empty; no process can be identified, nothing was signalled"

	VERIFIED=""
	CHILDREN=""
	SEEN=0
	echo "== verify every recorded process =="
	while IFS= read -r line || [ -n "$line" ]; do
		line=$(printf '%s' "$line" | tr -d '\r')
		[ -n "$line" ] || continue
		r_role=$(printf '%s\n' "$line" | sed -n 's/.*role=\([^ ]*\).*/\1/p')
		r_pid=$(printf '%s\n' "$line" | sed -n 's/.*pid=\([^ ]*\).*/\1/p')
		r_exe=$(printf '%s\n' "$line" | sed -n 's/.*exe=\([^ ]*\).*/\1/p')
		r_start=$(printf '%s\n' "$line" | sed -n 's/.*start=\([^ ]*\).*/\1/p')
		r_argv=$(printf '%s\n' "$line" | sed -n 's/.*argv=\([^ ]*\).*/\1/p')
		case "$r_pid" in
		'' | *[!0-9]*) abort "record line has no usable pid: '$line'; nothing was signalled" ;;
		esac
		[ -n "$r_role" ] && [ -n "$r_exe" ] && [ -n "$r_start" ] && [ -n "$r_argv" ] ||
			abort "incomplete record line: '$line'; nothing was signalled"
		# A parsed line counts even when its process has already exited: an
		# exhausted record is a normal end, an unparseable one is an abort.
		SEEN=$((SEEN + 1))

		if ! alive "$r_pid"; then
			echo "role=$r_role pid=$r_pid already exited (nothing to stop)"
			continue
		fi
		cur_exe=$(exe_of "$r_pid")
		[ "$cur_exe" = "$r_exe" ] ||
			abort "pid $r_pid now runs '$cur_exe', not the recorded '$r_exe'; nothing was signalled and $RECORD was kept"
		cur_start=$(start_epoch "$r_pid") || abort "cannot read the start time of pid $r_pid; nothing was signalled"
		[ "$cur_start" = "$r_start" ] ||
			abort "pid $r_pid started at $cur_start, not the recorded $r_start (the PID was reused); nothing was signalled and $RECORD was kept"
		cur_argv=$(argv_hash "$r_pid") || abort "cannot read the command line of pid $r_pid; nothing was signalled"
		[ "$cur_argv" = "$r_argv" ] ||
			abort "pid $r_pid runs a different command line than recorded; nothing was signalled and $RECORD was kept"
		echo "role=$r_role pid=$r_pid exe=$r_exe verified"
		VERIFIED="$VERIFIED $r_pid|$r_exe|$r_start"
		r_child=$(printf '%s\n' "$line" | sed -n 's/.*child=\([^ ]*\).*/\1/p')
		if [ -n "$r_child" ] && alive "$r_child"; then
			r_childexe=$(printf '%s\n' "$line" | sed -n 's/.*childexe=\([^ ]*\).*/\1/p')
			c_exe=$(exe_of "$r_child")
			if [ "$c_exe" = "$r_childexe" ]; then
				CHILDREN="$CHILDREN $r_child:$r_childexe"
			fi
		fi
	done <"$RECORD"

	[ "$SEEN" -gt 0 ] || abort "$RECORD has no usable record line; nothing was signalled"

	if [ -z "$VERIFIED" ]; then
		echo "no recorded process is still running"
		rm -f -- "$RECORD"
		echo "record removed: $RECORD"
		exit 0
	fi

	echo "== stop =="
	for item in $VERIFIED; do
		pid=${item%%|*}
		kill "$pid" 2>/dev/null || true
		echo "SIGTERM pid=$pid"
	done
	i=0
	while [ $i -lt "$TERM_WAIT" ]; do
		left=0
		for item in $VERIFIED; do
			alive "${item%%|*}" && left=1
		done
		[ "$left" -eq 0 ] && break
		i=$((i + 1))
		sleep 1
	done

	# Re-verify the executable and start time before escalating: the PID may have
	# been reused during the wait.
	for item in $VERIFIED; do
		pid=${item%%|*}
		rest=${item#*|}
		exe=${rest%|*}
		start=${rest#*|}
		alive "$pid" || continue
		if [ "$(exe_of "$pid")" = "$exe" ] && [ "$(start_epoch "$pid" 2>/dev/null)" = "$start" ]; then
			kill -9 "$pid" 2>/dev/null || true
			echo "SIGKILL pid=$pid"
		fi
	done
	i=0
	while [ $i -lt "$KILL_WAIT" ]; do
		left=0
		for item in $VERIFIED; do
			alive "${item%%|*}" && left=1
		done
		[ "$left" -eq 0 ] && break
		i=$((i + 1))
		sleep 1
	done

	# A `timeout` wrapper forwards SIGTERM, but a child that ignored it would be
	# left behind; stop it only when its executable is still the recorded one.
	for entry in $CHILDREN; do
		cpid=${entry%%:*}
		cexe=${entry#*:}
		alive "$cpid" || continue
		[ "$(exe_of "$cpid")" = "$cexe" ] || continue
		kill "$cpid" 2>/dev/null || true
		echo "SIGTERM child pid=$cpid"
		sleep 1
		if alive "$cpid" && [ "$(exe_of "$cpid")" = "$cexe" ]; then
			kill -9 "$cpid" 2>/dev/null || true
			echo "SIGKILL child pid=$cpid"
		fi
	done

	left=""
	for item in $VERIFIED; do
		pid=${item%%|*}
		alive "$pid" && left="$left $pid"
	done
	[ -z "$left" ] || {
		echo "FAIL: recorded processes still running:$left" >&2
		echo "Nothing was removed from $RECORD; inspect them before any further action." >&2
		exit 1
	}
	echo "all recorded processes are gone"
	rm -f -- "$RECORD"
	echo "record removed: $RECORD"
	;;

list)
	shift
	RECORD=""
	while [ $# -gt 0 ]; do
		case "$1" in
		--record) RECORD=${2:-}; shift 2 ;;
		*) usage ;;
		esac
	done
	[ -n "$RECORD" ] || usage
	[ -f "$RECORD" ] || {
		echo "no record at $RECORD"
		exit 0
	}
	cat "$RECORD"
	;;

*) usage ;;
esac
