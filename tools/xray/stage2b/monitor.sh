#!/bin/sh
# External monitor for the Stage 2B router run. Runs in WSL2 as one systemd
# transient unit, never on the device, so it survives whatever the scenario does
# to its own processes and keeps its log on the build host.
#
# It is read-only towards the device: `ping`, a TCP connect to port 22 and, once
# per ~30 s, a single SSH sample (`boot_id`, uptime, load, MemAvailable) plus a
# `logread` snapshot. It never changes device state and never restarts anything.
#
# The loop ends when <diag>/STOP exists or when the unit's RuntimeMaxSec fires.
# Every line is timestamped and appended to the unit's log file, which lives
# outside /tmp on the build host.
set -u

DIAG=${DIAG:-/home/user/work/task78-stage2b}
ROUTER=${ROUTER:-192.168.1.1}
INTERVAL=${INTERVAL:-5}
SAMPLE_EVERY=${SAMPLE_EVERY:-6}     # SSH sample every N iterations (~30 s)
LOGREAD_EVERY=${LOGREAD_EVERY:-12}  # logread snapshot every N iterations (~60 s)
SSH_EXE=${SSH_EXE:-/mnt/c/Windows/System32/OpenSSH/ssh.exe}
SSH_ID=${SSH_ID:-C:/Users/user/.ssh/id_ax3000t}
SSH_KH=${SSH_KH:-C:/Users/user/.ssh/known_hosts}

mkdir -p "$DIAG/logs" || exit 1
STOPFILE="$DIAG/STOP"
BOOTFILE="$DIAG/boot-id"
REBOOTFILE="$DIAG/REBOOT-DETECTED"

# The device is reachable only through the Windows SSH client: the WSL2 side has
# no key and must not get a copy of one.
remote_sample() {
	printf '%s\n' \
		'cat /proc/sys/kernel/random/boot_id' \
		'cut -d" " -f1 /proc/uptime' \
		'cat /proc/loadavg' \
		'awk "/^MemAvailable:/ {print \$2}" /proc/meminfo' \
		'echo sample-end' |
		timeout 15 "$SSH_EXE" -o BatchMode=yes -o ConnectTimeout=5 \
			-o StrictHostKeyChecking=yes -o UserKnownHostsFile="$SSH_KH" \
			-i "$SSH_ID" "root@$ROUTER" sh -s 2>&1
}

snapshot_logs() {
	ts=$(date -u +%Y%m%dT%H%M%SZ)
	printf '%s\n' 'logread -l 400' |
		timeout 15 "$SSH_EXE" -o BatchMode=yes -o ConnectTimeout=5 \
			-o StrictHostKeyChecking=yes -o UserKnownHostsFile="$SSH_KH" \
			-i "$SSH_ID" "root@$ROUTER" sh -s \
			>"$DIAG/logs/logread-$ts.log" 2>&1 ||
		echo "monitor: logread snapshot $ts failed"
}

echo "monitor: start pid=$$ interval=${INTERVAL}s router=$ROUTER"
prev_boot=""
prev_state=""
i=0
started=$(date +%s)

while :; do
	if [ -e "$STOPFILE" ]; then
		echo "monitor: stop file present, exiting"
		break
	fi

	i=$((i + 1))
	ts=$(date -u +%Y-%m-%dT%H:%M:%SZ)

	ping_ok=no
	ping -c 1 -W 2 "$ROUTER" >/dev/null 2>&1 && ping_ok=yes

	ssh_ok=no
	timeout 3 bash -c "exec 3<>/dev/tcp/$ROUTER/22" >/dev/null 2>&1 && ssh_ok=yes

	dns_ok=no
	timeout 6 dig +short +time=2 +tries=1 "@$ROUTER" openwrt.org >/dev/null 2>&1 && dns_ok=yes

	inet_ok=no
	ping -c 1 -W 2 1.1.1.1 >/dev/null 2>&1 && inet_ok=yes

	state="$ping_ok/$ssh_ok/$dns_ok/$inet_ok"
	echo "$ts alive ping=$ping_ok ssh22=$ssh_ok dns=$dns_ok inet=$inet_ok"
	if [ -n "$prev_state" ] && [ "$state" != "$prev_state" ]; then
		echo "$ts CHANGE state $prev_state -> $state"
	fi
	prev_state=$state
	printf '%s %s\n' "$(date +%s)" "$state" >"$DIAG/monitor.heartbeat"

	if [ $((i % SAMPLE_EVERY)) -eq 0 ]; then
		out=$(remote_sample)
		rc=$?
		boot=$(printf '%s\n' "$out" | sed -n '1p')
		if [ "$rc" -ne 0 ] || [ -z "$boot" ]; then
			echo "$ts ssh-sample failed rc=$rc: $(printf '%s' "$out" | tr '\n' ' ')"
		else
			uptime=$(printf '%s\n' "$out" | sed -n '2p')
			load=$(printf '%s\n' "$out" | sed -n '3p')
			mem=$(printf '%s\n' "$out" | sed -n '4p')
			echo "$ts ssh-sample boot=$boot uptime=$uptime load=${load%% *} mem=$mem"
			if [ -n "$prev_boot" ] && [ "$boot" != "$prev_boot" ]; then
				echo "$ts REBOOT DETECTED previous=$prev_boot current=$boot"
				printf 'previous=%s\ncurrent=%s\nat=%s\n' \
					"$prev_boot" "$boot" "$ts" >"$REBOOTFILE"
			fi
			prev_boot=$boot
			printf '%s\n' "$boot" >"$BOOTFILE"
		fi
	fi

	if [ $((i % LOGREAD_EVERY)) -eq 0 ]; then
		snapshot_logs
	fi

	if [ $((i % 60)) -eq 0 ]; then
		echo "monitor: heartbeat iterations=$i elapsed=$(( $(date +%s) - started ))s"
	fi

	sleep "$INTERVAL"
done

echo "monitor: stopped after $i iterations"
