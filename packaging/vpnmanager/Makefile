include $(TOPDIR)/rules.mk

PKG_NAME:=vpnmanager
PKG_VERSION:=0.2.0
PKG_RELEASE:=2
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
# not create data and does not overwrite settings. On upgrade it restarts the
# service so the new binary replaces the running one.
# The OpenWrt 25.12.6 SDK does not pass CONFLICTS into the apk metadata; this
# check keeps a co-installed external xray-core from being reported as a
# successful installation.
if command -v apk >/dev/null 2>&1 && apk info -e xray-core >/dev/null 2>&1; then
	echo "vpnmanager: the xray-core package is installed; use only the bundled Xray" >&2
	exit 1
fi
if [ -n "$${PKG_UPGRADE:-}" ]; then
	/etc/init.d/vpnmanager restart >/dev/null 2>&1 || {
		echo "vpnmanager: the service did not restart after the upgrade" >&2
		exit 1
	}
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
