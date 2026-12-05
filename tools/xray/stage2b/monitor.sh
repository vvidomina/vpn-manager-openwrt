#!/bin/sh
# External monitor for the Stage 2B router run. Runs in WSL2 as one systemd
# transient unit, never on the device, so it survives whatever the scenario does
# to its own processes and keeps its log on the build host.
#
# Every INTERVAL seconds it checks the router itself from outside:
#   * ICMP to the router and a TCP connect to its SSH port — reachability and the
#     administrative path;
#   * once per SAMPLE_EVERY iterations, one SSH sample: boot_id, uptime, load,
#     MemAvailable, WAN `up`, a ping to 1.1.1.1 from the device and a DNS query
#     against the device's own resolver. Those are the signals that matter for the
#     router's clients, and the build host cannot measure them: it has no
#     dig/nslookup, and its own default route goes through the host tunnel rather
#     than through this router.
#   * once per LOGREAD_EVERY iterations, a `logread` snapshot to a file, so that
#     pre-crash device logs are already on the build host.
#
# Everything it runs on the device is read-only. It never changes device state
# and never restarts anything. The loop ends when <diag>/STOP exists or when the
# unit's RuntimeMaxSec fires; an unexpected boot_id change writes
# <diag>/REBOOT-DETECTED, which the orchestrator treats as a stop condition.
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

echo "monitor: start pid=$$ interval=${INTERVAL}s router=$ROUTER"
prev_boot=""
prev_state=""
prev_sample=""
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

	state="ping=$ping_ok ssh22=$ssh_ok"
	echo "$ts alive $state"
	if [ -n "$prev_state" ] && [ "$state" != "$prev_state" ]; then
		echo "$ts CHANGE reachability $prev_state -> $state"
	fi
	prev_state=$state
	printf '%s %s\n' "$(date +%s)" "$state" >"$DIAG/monitor.heartbeat"

	if [ $((i % SAMPLE_EVERY)) -eq 0 ]; then
		out=$(remote_sample)
		rc=$?
		boot=$(printf '%s\n' "$out" | sed -n 's/.*boot=\([^ ]*\).*/\1/p')
		if [ "$rc" -ne 0 ] || [ -z "$boot" ] || [ "$boot" = "boot=" ]; then
			echo "$ts ssh-sample FAILED rc=$rc: $(printf '%s' "$out" | tr '\n' ' ')"
		else
			echo "$ts ssh-sample $out"
			sig=$(printf '%s' "$out" | sed -n 's/.*\(wan_up=[^ ]* wanping=[^ ]* dns=[^ ]*\).*/\1/p')
			if [ -n "$prev_sample" ] && [ "$sig" != "$prev_sample" ]; then
				echo "$ts CHANGE device state: was [$prev_sample] now [$sig]"
			fi
			prev_sample=$sig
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
