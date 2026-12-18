include $(TOPDIR)/rules.mk

PKG_NAME:=vpnmanager
PKG_VERSION:=0.2.0
PKG_RELEASE:=3
PKG_LICENSE:=MIT

include $(INCLUDE_DIR)/package.mk

# Both binaries are already built with -ldflags "-s -w" (owner decision O-2)
# and the Xray artifact is pinned by SHA-256. The SDK's default RSTRIP rewrites
# static ELF files (patchelf/strip) and would silently change /usr/bin/xray away
# from the pinned binary, so package stripping is disabled for this package.
RSTRIP:=:

define Package/vpnmanager
  SECTION:=net
  CATEGORY:=Network
  TITLE:=VPN Manager for OpenWrt
  DEPENDS:=+logrotate
  CONFLICTS:=xray-core
endef

define Package/vpnmanager/description
 VPN Manager lifecycle package. The payload is prepared by tools/build-test.sh;
 the package intentionally conflicts with the external xray-core package.
endef

define Build/Prepare
	mkdir -p $(PKG_BUILD_DIR)/payload
	@test -d $(CURDIR)/root || (echo "packaging/vpnmanager/root is missing; generate it from build/test/root" >&2; false)
	@test -f $(CURDIR)/root/usr/bin/xray || (echo "vpnmanager: mandatory engine /usr/bin/xray is missing from the payload; refusing to package without Xray" >&2; false)
	@test -x $(CURDIR)/root/usr/bin/xray || (echo "vpnmanager: /usr/bin/xray is not executable" >&2; false)
	@sha256sum $(CURDIR)/root/usr/bin/xray | grep -q '^1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca ' || (echo "vpnmanager: /usr/bin/xray does not match the pinned Xray v26.11.9 arm64 binary" >&2; false)
	@test -f $(CURDIR)/root/etc/logrotate.d/vpnmanager || (echo "vpnmanager: /etc/logrotate.d/vpnmanager is missing from the payload" >&2; false)
	$(CP) $(CURDIR)/root/. $(PKG_BUILD_DIR)/payload/
	@test -f $(PKG_BUILD_DIR)/payload/usr/bin/xray || (echo "vpnmanager: /usr/bin/xray was not copied into the package build" >&2; false)
	@test -x $(PKG_BUILD_DIR)/payload/usr/bin/xray || (echo "vpnmanager: copied /usr/bin/xray is not executable" >&2; false)
	@sha256sum $(PKG_BUILD_DIR)/payload/usr/bin/xray | grep -q '^1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca ' || (echo "vpnmanager: copied /usr/bin/xray does not match the pinned Xray v26.11.9 arm64 binary" >&2; false)
endef

define Build/Compile
endef

define Package/vpnmanager/install
	$(CP) $(PKG_BUILD_DIR)/payload/. $(1)/
	@test -f $(1)/usr/bin/xray || (echo "vpnmanager: packaged payload has no /usr/bin/xray" >&2; false)
	@test -x $(1)/usr/bin/xray || (echo "vpnmanager: packaged /usr/bin/xray is not executable" >&2; false)
	rm -f $(1)/usr/libexec/vpnmanager/vpmtestctl
	rmdir $(1)/usr/libexec/vpnmanager 2>/dev/null || true
endef

define Package/vpnmanager/postinst
#!/bin/sh
# The generated post-install script runs default_postinst first: it enables and
# starts the init script (see analysis/71 section 8). This hook therefore does
# not create data and does not overwrite settings.
#
# The standard OpenWrt crond runs logrotate once a day. The package owns exactly
# one marked line in /etc/crontabs/root; every other line is preserved and the
# entry is never duplicated. Installing logrotate does not schedule it, so this
# hook adds the schedule. A running cron service is reloaded; a stopped service
# is left stopped (the package does not own the system cron service).
CRONTAB=/etc/crontabs/root
CRON_MARKER='# vpnmanager-logrotate'
CRON_LINE='0 4 * * * /usr/sbin/logrotate /etc/logrotate.d/vpnmanager >/dev/null 2>&1 # vpnmanager-logrotate'
cron_owned() {
	case "$$1" in
		*'/usr/sbin/logrotate'*'/etc/logrotate.d/vpnmanager'*"$$CRON_MARKER") return 0 ;;
	esac
	return 1
}
reload_cron() {
	[ -x /etc/init.d/cron ] || return 0
	/etc/init.d/cron running >/dev/null 2>&1 || return 0
	/etc/init.d/cron reload >/dev/null 2>&1 || /etc/init.d/cron restart >/dev/null 2>&1 || true
}
install_cron() {
	dir=$$(dirname "$$CRONTAB")
	[ -L "$$CRONTAB" ] && return 1
	if [ -e "$$CRONTAB" ] && [ ! -f "$$CRONTAB" ]; then return 1; fi
	if [ ! -d "$$dir" ]; then
		mkdir -p "$$dir" || return 1
		chmod 0755 "$$dir" || return 1
	fi
	[ -d "$$dir" ] && [ ! -L "$$dir" ] || return 1
	tmp="$$dir/.vpnmanager-cron.$$$$"
	: > "$$tmp" || return 1
	if [ -f "$$CRONTAB" ]; then
		while IFS= read -r line || [ -n "$$line" ]; do
			cron_owned "$$line" && continue
			printf '%s\n' "$$line" >> "$$tmp" || { rm -f "$$tmp"; return 1; }
		done < "$$CRONTAB"
	fi
	printf '%s\n' "$$CRON_LINE" >> "$$tmp" || { rm -f "$$tmp"; return 1; }
	if [ -f "$$CRONTAB" ] && cmp -s "$$CRONTAB" "$$tmp"; then
		rm -f "$$tmp"
		return 0
	fi
	chmod 0600 "$$tmp" || { rm -f "$$tmp"; return 1; }
	chown 0:0 "$$tmp" || { rm -f "$$tmp"; return 1; }
	sync "$$tmp" 2>/dev/null || true
	mv "$$tmp" "$$CRONTAB" || { rm -f "$$tmp"; return 1; }
	sync "$$dir" 2>/dev/null || true
	reload_cron
	return 0
}
if ! install_cron; then
	echo "vpnmanager: cannot install the logrotate crontab entry" >&2
	exit 1
fi
#
# On upgrade default_postinst starts the service but does not change autostart,
# so the rc.d link still describes the state before the upgrade:
#   - enabled before the upgrade: restart, so the new binary replaces the
#     running one;
#   - disabled before the upgrade: stop, so a disabled service stays stopped;
#   - restart failure: stop, so no unintended process is left running.
if [ -n "$${PKG_UPGRADE:-}" ]; then
	if /etc/init.d/vpnmanager enabled; then
		/etc/init.d/vpnmanager restart >/dev/null 2>&1 || {
			/etc/init.d/vpnmanager stop >/dev/null 2>&1
			echo "vpnmanager: the service did not restart after the upgrade" >&2
			exit 1
		}
	else
		/etc/init.d/vpnmanager stop >/dev/null 2>&1 || {
			echo "vpnmanager: the disabled service did not stop after the upgrade" >&2
			exit 1
		}
		exit 0
	fi
fi
if ! /etc/init.d/vpnmanager running >/dev/null 2>&1; then
	echo "vpnmanager: the package is installed but the service is not running; check logread" >&2
fi
exit 0
endef

define Package/vpnmanager/postrm
#!/bin/sh
# The generated post-deinstall script runs default_postrm first. On upgrade the
# new package's postinst repairs the entry, so this hook leaves it alone. On a
# real removal it deletes only the exact VPN Manager-owned crontab line and
# preserves every unrelated entry; an empty crontab file is kept.
[ -n "$${PKG_UPGRADE:-}" ] && exit 0
CRONTAB=/etc/crontabs/root
CRON_MARKER='# vpnmanager-logrotate'
cron_owned() {
	case "$$1" in
		*'/usr/sbin/logrotate'*'/etc/logrotate.d/vpnmanager'*"$$CRON_MARKER") return 0 ;;
	esac
	return 1
}
reload_cron() {
	[ -x /etc/init.d/cron ] || return 0
	/etc/init.d/cron running >/dev/null 2>&1 || return 0
	/etc/init.d/cron reload >/dev/null 2>&1 || /etc/init.d/cron restart >/dev/null 2>&1 || true
}
remove_cron() {
	[ -e "$$CRONTAB" ] || [ -L "$$CRONTAB" ] || return 0
	[ -L "$$CRONTAB" ] && return 1
	[ -f "$$CRONTAB" ] || return 1
	dir=$$(dirname "$$CRONTAB")
	tmp="$$dir/.vpnmanager-cron.$$$$"
	: > "$$tmp" || return 1
	found=0
	while IFS= read -r line || [ -n "$$line" ]; do
		if cron_owned "$$line"; then
			found=1
			continue
		fi
		printf '%s\n' "$$line" >> "$$tmp" || { rm -f "$$tmp"; return 1; }
	done < "$$CRONTAB"
	if [ "$$found" -eq 0 ]; then
		rm -f "$$tmp"
		return 0
	fi
	chmod 0600 "$$tmp" || { rm -f "$$tmp"; return 1; }
	chown 0:0 "$$tmp" || { rm -f "$$tmp"; return 1; }
	sync "$$tmp" 2>/dev/null || true
	mv "$$tmp" "$$CRONTAB" || { rm -f "$$tmp"; return 1; }
	sync "$$dir" 2>/dev/null || true
	reload_cron
	return 0
}
if ! remove_cron; then
	echo "vpnmanager: cannot remove the logrotate crontab entry" >&2
	exit 1
fi
exit 0
endef

define Package/vpnmanager/prerm
#!/bin/sh
# The generated pre-deinstall script runs default_prerm first: it disables and
# stops the init script. This hook independently verifies that vpnmand and its
# owned Xray are stopped, that the Xray singleton lock is free and that the PID
# file (diagnostics only) does not describe a live or ambiguous process
# (analysis/71 sections 4.7 and 7). It never kills by PID file, never removes
# locks or state and never deletes user data; unverifiable state fails closed.
RUNTIME_DIR=/var/run/vpn-manager
LOCK_FILE=$$RUNTIME_DIR/xray.lock
PID_FILE=$$RUNTIME_DIR/xray.pid

fail_removal() {
	echo "vpnmanager: $$*; removal stopped" >&2
	exit 1
}

command -v pidof >/dev/null 2>&1 || fail_removal "pidof is unavailable; process ownership cannot be verified"
# default_prerm stops the procd instance asynchronously; give vpnmand a short
# bounded interval to exit before treating it as a live residual process.
i=0
while pidof vpnmand >/dev/null 2>&1; do
	i=$$((i + 1))
	[ "$$i" -lt 5 ] || fail_removal "vpnmand is still running"
	sleep 1
done
if pidof xray >/dev/null 2>&1; then
	fail_removal "xray is still running or has an unknown owner; orphan or foreign process requires intervention"
fi
if [ -L "$$LOCK_FILE" ] || { [ -e "$$LOCK_FILE" ] && [ ! -f "$$LOCK_FILE" ]; }; then
	fail_removal "xray lock path is not a regular file"
fi
if [ -e "$$LOCK_FILE" ]; then
	command -v flock >/dev/null 2>&1 || fail_removal "flock is unavailable; the Xray lock cannot be verified"
	if ! flock -n "$$LOCK_FILE" true >/dev/null 2>&1; then
		fail_removal "the Xray singleton lock is held or inherited; process ownership is ambiguous"
	fi
fi
if [ -L "$$PID_FILE" ] || { [ -e "$$PID_FILE" ] && [ ! -f "$$PID_FILE" ]; }; then
	fail_removal "xray PID path is not a regular file"
fi
if [ -e "$$PID_FILE" ]; then
	[ -d /proc ] || fail_removal "process state cannot be verified without /proc"
	pid=$$(cat "$$PID_FILE" 2>/dev/null) || fail_removal "xray PID file is unreadable"
	case "$$pid" in
		''|0*|*[!0-9]*) fail_removal "xray PID file is invalid or ambiguous" ;;
	esac
	if [ -d "/proc/$$pid" ]; then
		fail_removal "xray PID file names a live process ($$pid); ownership is ambiguous"
	fi
fi
exit 0
endef

$(eval $(call BuildPackage,vpnmanager))

# OpenWrt 25.12.6 generates apk metadata without the CONFLICTS field: its
# package-pack.mk passes only name, version, arch, description, license,
# origin, url, maintainer, provides and depends to `apk mkpkg`, and apk-tools
# 3.0.5 rejects a `conflicts` info field. The apk-native conflict is a negative
# dependency, so it is appended to the generated dependency list. apk then
# refuses the transaction before it unpacks any file, which is earlier than any
# package hook. CONFLICTS stays for the ipk path.
ifneq ($(CONFIG_USE_APK),)
Package/vpnmanager/DEPENDS += $(comma)!xray-core
endif
