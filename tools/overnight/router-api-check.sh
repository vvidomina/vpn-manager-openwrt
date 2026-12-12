#!/bin/sh
# Read-only API/ACL check for the installed Test Build. Runs on the router.
SID=$(ubus call session create '{}' | sed -n 's/.*"ubus_rpc_session": *"\([^"]*\)".*/\1/p')
echo "sid_present=$([ -n "$SID" ] && echo yes || echo no) sid_len=${#SID}"
ubus call session grant "{\"ubus_rpc_session\":\"$SID\",\"scope\":\"ubus\",\"objects\":[[\"vpnmanager\",\"status\"],[\"vpnmanager.servers\",\"list\"],[\"vpnmanager.subscriptions\",\"list\"],[\"vpnmanager.subscriptions\",\"get_autoupdate\"],[\"vpnmanager.profiles\",\"list\"],[\"vpnmanager.servers\",\"get_strategy\"],[\"vpnmanager.logs\",\"tail\"]]}" >/dev/null
echo "--access"
ubus call session access "{\"ubus_rpc_session\":\"$SID\",\"scope\":\"ubus\",\"object\":\"vpnmanager\",\"function\":\"status\"}"
ubus call session access "{\"ubus_rpc_session\":\"$SID\",\"scope\":\"ubus\",\"object\":\"vpnmanager\",\"function\":\"enable\"}"
echo "--status"
ubus call vpnmanager status "{\"ubus_rpc_session\":\"$SID\"}"
echo "--servers"
ubus call vpnmanager.servers list "{\"ubus_rpc_session\":\"$SID\"}"
echo "--subscriptions"
ubus call vpnmanager.subscriptions list "{\"ubus_rpc_session\":\"$SID\"}"
echo "--autoupdate"
ubus call vpnmanager.subscriptions get_autoupdate "{\"ubus_rpc_session\":\"$SID\"}"
echo "--strategy"
ubus call vpnmanager.servers get_strategy "{\"ubus_rpc_session\":\"$SID\"}"
echo "--profiles"
ubus call vpnmanager.profiles list "{\"ubus_rpc_session\":\"$SID\"}"
echo "--logs"
ubus call vpnmanager.logs tail "{\"ubus_rpc_session\":\"$SID\",\"file\":\"error.log\",\"lines\":20}"
echo "--no-session"
ubus call vpnmanager status '{}'
ubus call session destroy "{\"ubus_rpc_session\":\"$SID\"}" >/dev/null
echo "--destroyed"
ubus call vpnmanager status "{\"ubus_rpc_session\":\"$SID\"}"
