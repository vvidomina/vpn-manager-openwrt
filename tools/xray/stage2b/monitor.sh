#!/bin/sh
# External monitor for the Stage 2B router run. Runs in WSL2 as one systemd
# transient unit, never on the device, so it survives whatever the scenario does
# to its own processes and keeps its log on the build host.
#
# Every INTERVAL seconds it checks the router itself from outside:
#   * ICMP to the router and a TCP connect to its SSH port — reachability and the
#     administrative path;
#   * once per SAMPLE_EVERY iterations (and once at start), one SSH sample:
#     boot_id, uptime, load, MemAvailable, WAN `up`, a ping to 1.1.1.1 from the
#     device and a DNS query against the device's own resolver. Those are the
#     signals that matter for the router's clients, and the build host cannot
#     measure them: it has no dig/nslookup, and its own default route goes through
#     the host tunnel rather than through this router.
#   * once per LOGREAD_EVERY iterations, a `logread` snapshot to a file, so that
#     pre-crash device logs are already on the build host.
#
# Two files carry the result, and the orchestrator decides on the first one:
#
#   <diag>/monitor.status     key=value, rewritten atomically every iteration:
#                             ts, iter, state, reason, since, ping, ping_streak,
#                             ssh22, ssh_streak, sample, sample_age,
#                             sample_fail_streak, boot, wan_up, wanping, dns, xray.
#                             `state` is ok only when a control cycle succeeded and
#                             is not older than SAMPLE_MAX_AGE; `unknown` when the
#                             monitor cannot vouch for the router; `critical` once
#                             a stop condition was observed.
#   <diag>/monitor.heartbeat  the human-readable one-liner printed to the log.
#
# A critical event latches: `reason` keeps the first one and `state` stays
# `critical`, so a transient recovery cannot make a session that already lost
# control look healthy again. A single lost ICMP reply is not critical — only
# PING_FAIL_LIMIT consecutive misses are, so a short Wi-Fi hiccup does not abort a
# run while a real loss of the management path does. WAN, DNS and a reboot are
# reported on the first observation, because they are not packet-loss artefacts.
#
# Everything it runs on the device is read-only. It never changes device state
# and never restarts anything. The loop ends when <diag>/STOP exists or when the
# unit's RuntimeMaxSec fires; an unexpected boot_id change writes
# <diag>/REBOOT-DETECTED as well, for the transcript.
set -u

DIAG=${DIAG:-/home/user/work/task78-stage2b}
ROUTER=${ROUTER:-192.168.1.1}
SSH_PORT=${SSH_PORT:-22}
INTERVAL=${INTERVAL:-5}
SAMPLE_EVERY=${SAMPLE_EVERY:-6}     # SSH sample every N iterations (~30 s)
LOGREAD_EVERY=${LOGREAD_EVERY:-12}  # logread snapshot every N iterations (~60 s)
PING_FAIL_LIMIT=${PING_FAIL_LIMIT:-3}
SSH_FAIL_LIMIT=${SSH_FAIL_LIMIT:-3}
SAMPLE_FAIL_LIMIT=${SAMPLE_FAIL_LIMIT:-2}
SAMPLE_MAX_AGE=${SAMPLE_MAX_AGE:-$((SAMPLE_EVERY * INTERVAL * 3))}
SSH_EXE=${SSH_EXE:-/mnt/c/Windows/System32/OpenSSH/ssh.exe}
SSH_ID=${SSH_ID:-C:/Users/user/.ssh/id_ax3000t}
SSH_KH=${SSH_KH:-C:/Users/user/.ssh/known_hosts}

mkdir -p "$DIAG/logs" || exit 1
STOPFILE="$DIAG/STOP"
BOOTFILE="$DIAG/boot-id"
REBOOTFILE="$DIAG/REBOOT-DETECTED"
STATUSFILE="$DIAG/monitor.status"

ssh_device() {
	timeout 25 "$SSH_EXE" -o BatchMode=yes -o ConnectTimeout=5 \
		-o StrictHostKeyChecking=yes -o UserKnownHostsFile="$SSH_KH" \
		-i "$SSH_ID" "root@$ROUTER" sh -s
}

# One line, so a single log line carries the whole device picture.
remote_sample() {
	ssh_device 2>&1 <<'EOS'
b=$(cat /proc/sys/kernel/random/boot_id 2>/dev/null)
u=$(cut -d' ' -f1 /proc/uptime 2>/dev/null)
l=$(cut -d' ' -f1 /proc/loadavg 2>/dev/null)
m=$(awk '/^MemAvailable:/ {print $2}' /proc/meminfo 2>/dev/null)
w=$(ubus call network.interface.wan status 2>/dev/null | grep -c '"up": true')
wp=no; ping -c 1 -W 3 1.1.1.1 >/dev/null 2>&1 && wp=yes
d=no; nslookup openwrt.org 127.0.0.1 >/dev/null 2>&1 && d=yes
x=$(for p in /proc/[0-9]*; do [ "$(cat "$p/comm" 2>/dev/null)" = xray ] && echo yes; done | head -1)
echo "boot=$b uptime=$u load=$l mem=$m wan_up=$w wanping=$wp dns=$d xray=${x:-no}"
EOS
}

snapshot_logs() {
	ts=$(date -u +%Y%m%dT%H%M%SZ)
	printf '%s\n' 'logread -l 400' | ssh_device >"$DIAG/logs/logread-$ts.log" 2>&1 ||
		echo "monitor: logread snapshot $ts failed"
}

# One key from the single line a sample produces. An absent key yields nothing,
# which the completeness check below treats as missing data.
field() {
	printf '%s\n' "$1" | tr ' ' '\n' | sed -n "s/^$2=//p" | head -n 1
}

# /proc/sys/kernel/random/boot_id is a UUID: 8-4-4-4-12 hexadecimal characters.
# The value is split on '-' and every group length is checked, so a run of dashes
# or an ID with a dash in the wrong place is rejected. Only the function's own
# positional parameters and IFS are touched, and both are restored on return; no
# external command and no Bash-only syntax is used.
boot_id_ok() {
	case "$1" in '' | *[!0-9a-fA-F-]*) return 1 ;; esac
	[ "${#1}" -eq 36 ] || return 1
	boot_id_ifs=$IFS
	IFS=-
	# shellcheck disable=SC2086 # the split on '-' is the point here
	set -- $1
	IFS=$boot_id_ifs
	[ "$#" -eq 5 ] || return 1
	[ "${#1}" -eq 8 ] && [ "${#2}" -eq 4 ] && [ "${#3}" -eq 4 ] &&
		[ "${#4}" -eq 4 ] && [ "${#5}" -eq 12 ]
}

# A control cycle counts as successful only when every mandatory indicator is
# present, well-formed and in its allowed set. These are the fields the status
# file publishes for a decision; xray, uptime, load and mem are informational and
# are not part of it. An empty or malformed value leaves `incomplete_field` set so
# the log names what was missing.
sample_complete() {
	incomplete_field=""
	if ! boot_id_ok "$1"; then
		incomplete_field=boot
		return 1
	fi
	case "$2" in
	0 | 1) ;;
	*)
		incomplete_field=wan_up
		return 1
		;;
	esac
	case "$3" in
	yes | no) ;;
	*)
		incomplete_field=wanping
		return 1
		;;
	esac
	case "$4" in
	yes | no) ;;
	*)
		incomplete_field=dns
		return 1
		;;
	esac
	return 0
}

# Latch the first critical event. Later events are logged, never substituted.
crit() {
	[ "$crit_reason" = none ] || return 0
	crit_reason=$1
	crit_since=$(date +%s)
	echo "monitor: CRITICAL $crit_reason"
}

# The status is replaced in one rename, so the orchestrator never reads a
# half-written file.
write_status() {
	now=$(date +%s)
	if [ "$last_sample_ts" -gt 0 ]; then
		age=$((now - last_sample_ts))
	else
		age=-1
	fi
	if [ "$crit_reason" != none ]; then
		state=critical
	elif [ "$sample_state" != ok ] || [ "$age" -lt 0 ] || [ "$age" -gt "$SAMPLE_MAX_AGE" ]; then
		state=unknown
	else
		state=ok
	fi
	{
		printf 'ts=%s\n' "$now"
		printf 'iter=%s\n' "$i"
		printf 'state=%s\n' "$state"
		printf 'reason=%s\n' "$crit_reason"
		printf 'since=%s\n' "$crit_since"
		printf 'ping=%s\n' "$ping_ok"
		printf 'ping_streak=%s\n' "$ping_streak"
		printf 'ssh22=%s\n' "$ssh_ok"
		printf 'ssh_streak=%s\n' "$ssh_streak"
		printf 'sample=%s\n' "$sample_state"
		printf 'sample_age=%s\n' "$age"
		printf 'sample_fail_streak=%s\n' "$sample_fail_streak"
		printf 'boot=%s\n' "$last_boot"
		printf 'wan_up=%s\n' "$wan_up"
		printf 'wanping=%s\n' "$wanping"
		printf 'dns=%s\n' "$dns"
		printf 'xray=%s\n' "$xray"
	} >"$STATUSFILE.new" 2>/dev/null &&
		mv -f "$STATUSFILE.new" "$STATUSFILE" 2>/dev/null ||
		echo "monitor: FAILED to write $STATUSFILE" >&2
}

echo "monitor: start pid=$$ interval=${INTERVAL}s router=$ROUTER:$SSH_PORT sample_max_age=${SAMPLE_MAX_AGE}s"
prev_boot=""
prev_state=""
prev_sample=""
i=0
ping_streak=0
ssh_streak=0
sample_fail_streak=0
sample_state=pending
last_sample_ts=0
last_boot=-
wan_up=-
wanping=-
dns=-
xray=-
crit_reason=none
crit_since=0
started=$(date +%s)

while :; do
	if [ -e "$STOPFILE" ]; then
		echo "monitor: stop file present, exiting"
		break
	fi

	i=$((i + 1))
	ts=$(date -u +%Y-%m-%dT%H:%M:%SZ)

	ping_ok=no
	if ping -c 1 -W 2 "$ROUTER" >/dev/null 2>&1; then
		ping_ok=yes
		ping_streak=0
	else
		ping_streak=$((ping_streak + 1))
		[ "$ping_streak" -lt "$PING_FAIL_LIMIT" ] ||
			crit "icmp-loss: $ping_streak consecutive ICMP misses"
	fi

	ssh_ok=no
	if timeout 3 bash -c "exec 3<>/dev/tcp/$ROUTER/$SSH_PORT" >/dev/null 2>&1; then
		ssh_ok=yes
		ssh_streak=0
	else
		ssh_streak=$((ssh_streak + 1))
		[ "$ssh_streak" -lt "$SSH_FAIL_LIMIT" ] ||
			crit "ssh-loss: no TCP connection to $ROUTER:$SSH_PORT in $ssh_streak attempts"
	fi

	state="ping=$ping_ok ssh22=$ssh_ok"
	echo "$ts alive $state ping_streak=$ping_streak ssh_streak=$ssh_streak"
	if [ -n "$prev_state" ] && [ "$state" != "$prev_state" ]; then
		echo "$ts CHANGE reachability $prev_state -> $state"
	fi
	prev_state=$state
	printf '%s %s\n' "$(date +%s)" "$state" >"$DIAG/monitor.heartbeat"

	# The first cycle is sampled immediately: a monitor that has never obtained a
	# sample cannot vouch for the router, and the orchestrator refuses to start a
	# scenario on such a monitor.
	if [ "$i" -eq 1 ] || [ $((i % SAMPLE_EVERY)) -eq 0 ]; then
		out=$(remote_sample)
		rc=$?
		boot=$(field "$out" boot)
		wan_up=$(field "$out" wan_up)
		wanping=$(field "$out" wanping)
		dns=$(field "$out" dns)
		xray=$(field "$out" xray)
		sample_problem=""
		if [ "$rc" -ne 0 ]; then
			sample_problem="rc=$rc"
		elif ! sample_complete "$boot" "$wan_up" "$wanping" "$dns"; then
			sample_problem="incomplete:$incomplete_field"
		fi
		if [ -n "$sample_problem" ]; then
			# Missing or malformed data is missing evidence, not a confirmed fault:
			# the cycle fails, the published values stop claiming a measurement, and
			# no reboot, wan-down or dns-failed is raised from it. A cycle that keeps
			# failing still stops the session, because the router's state cannot be
			# established at all.
			sample_state=failed
			sample_fail_streak=$((sample_fail_streak + 1))
			wan_up=-
			wanping=-
			dns=-
			xray=-
			echo "$ts ssh-sample INCOMPLETE reason=$sample_problem: $(printf '%s' "$out" | tr '\n' ' ')"
			[ "$sample_fail_streak" -lt "$SAMPLE_FAIL_LIMIT" ] ||
				crit "ssh-sample-failed: $sample_fail_streak consecutive control cycles did not complete"
		else
			sample_state=ok
			sample_fail_streak=0
			last_sample_ts=$(date +%s)
			last_boot=$boot
			echo "$ts ssh-sample $out"
			sig="wan_up=$wan_up wanping=$wanping dns=$dns"
			if [ -n "$prev_sample" ] && [ "$sig" != "$prev_sample" ]; then
				echo "$ts CHANGE device state: was [$prev_sample] now [$sig]"
			fi
			prev_sample=$sig
			if [ -n "$prev_boot" ] && [ "$boot" != "$prev_boot" ]; then
				echo "$ts REBOOT DETECTED previous=$prev_boot current=$boot"
				printf 'previous=%s\ncurrent=%s\nat=%s\n' \
					"$prev_boot" "$boot" "$ts" >"$REBOOTFILE"
				crit "reboot: boot_id changed from $prev_boot to $boot"
			fi
			prev_boot=$boot
			printf '%s\n' "$boot" >"$BOOTFILE"
			[ "$wan_up" = 0 ] &&
				crit "wan-down: the WAN interface reports down"
			[ "$wanping" = no ] &&
				crit "wan-ping-failed: the device could not reach 1.1.1.1"
			[ "$dns" = no ] &&
				crit "dns-failed: the device resolver did not answer"
		fi
	fi

	if [ $((i % LOGREAD_EVERY)) -eq 0 ]; then
		snapshot_logs
	fi

	write_status

	if [ $((i % 60)) -eq 0 ]; then
		echo "monitor: heartbeat iterations=$i elapsed=$(( $(date +%s) - started ))s state=$state"
	fi

	sleep "$INTERVAL"
done

echo "monitor: stopped after $i iterations"
