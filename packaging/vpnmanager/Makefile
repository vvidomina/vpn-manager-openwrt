include $(TOPDIR)/rules.mk

PKG_NAME:=vpnmanager
PKG_VERSION:=0.2.0
PKG_RELEASE:=3
PKG_LICENSE:=MIT

include $(INCLUDE_DIR)/package.mk

define Package/vpnmanager
  SECTION:=net
  CATEGORY:=Network
  TITLE:=VPN Manager for OpenWrt
  CONFLICTS:=xray-core
endef

define Package/vpnmanager/description
 VPN Manager lifecycle package. The payload is prepared by tools/build-test.sh;
 the package intentionally conflicts with the external xray-core package.
endef

define Build/Prepare
	mkdir -p $(PKG_BUILD_DIR)/payload
	@test -d $(CURDIR)/root || (echo "packaging/vpnmanager/root is missing; generate it from build/test/root" >&2; false)
	$(CP) $(CURDIR)/root/. $(PKG_BUILD_DIR)/payload/
endef

define Build/Compile
endef

define Package/vpnmanager/install
	$(CP) $(PKG_BUILD_DIR)/payload/. $(1)/
	rm -f $(1)/usr/libexec/vpnmanager/vpmtestctl
	rmdir $(1)/usr/libexec/vpnmanager 2>/dev/null || true
endef

define Package/vpnmanager/postinst
#!/bin/sh
# The generated post-install script runs default_postinst first: it enables and
# starts the init script (see analysis/71 section 8). This hook therefore does
# not create data and does not overwrite settings.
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

define Package/vpnmanager/prerm
#!/bin/sh
# The generated pre-deinstall script runs default_prerm first: it disables and
# stops the init script. This hook verifies that the daemon really stopped and
# never deletes user data.
if pidof vpnmand >/dev/null 2>&1; then
	echo "vpnmanager: vpnmand is still running; removal stopped" >&2
	exit 1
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
