include $(TOPDIR)/rules.mk

PKG_NAME:=vpnmanager
PKG_VERSION:=0.2.0
PKG_RELEASE:=1
PKG_LICENSE:=MIT

include $(INCLUDE_DIR)/package.mk

define Package/vpnmanager
  SECTION:=net
  CATEGORY:=Network
  TITLE:=VPN Manager for OpenWrt
  CONFLICTS:=xray-core
  # OpenWrt 25.12 SDKs before the CONFLICTS→apk backport pass only DEPENDS to
  # apk mkpkg. "!xray-core" is apk's conflict dependency and is harmless on
  # SDKs that already translate CONFLICTS themselves.
  DEPENDS:=!xray-core
endef

define Package/vpnmanager/description
 VPN Manager lifecycle package. The payload is prepared by tools/build-test.sh;
 the package intentionally conflicts with the external xray-core package.
endef

define Build/Prepare
	mkdir -p $(PKG_BUILD_DIR)/payload
	@test -d $(CURDIR)/root || (echo "packaging/vpnmanager/root отсутствует; заполните из build/test/root" >&2; false)
	$(CP) $(CURDIR)/root/. $(PKG_BUILD_DIR)/payload/
endef

define Build/Compile
endef

define Package/vpnmanager/install
	$(CP) $(PKG_BUILD_DIR)/payload/. $(1)/
endef

define Package/vpnmanager/postinst
#!/bin/sh
# default_postinst уже выполнил enable/start. Не создаём данные и не
# перезаписываем settings. На upgrade гарантируем новый бинарник.
if [ -n "$${PKG_UPGRADE:-}" ]; then
	/etc/init.d/vpnmanager restart >/dev/null 2>&1 || {
		echo "vpnmanager: сервис не перезапущен после upgrade" >&2
		exit 1
	}
fi
if ! /etc/init.d/vpnmanager running >/dev/null 2>&1; then
	echo "vpnmanager: пакет установлен, но сервис не запущен; проверьте logread" >&2
fi
exit 0
endef

define Package/vpnmanager/prerm
#!/bin/sh
# default_prerm уже выполнил disable/stop. Проверяем фактическое завершение;
# пользовательские данные не удаляем.
if pidof vpnmand >/dev/null 2>&1; then
	echo "vpnmanager: vpnmand всё ещё запущен; удаление остановлено" >&2
	exit 1
fi
exit 0
endef

$(eval $(call BuildPackage,vpnmanager))
