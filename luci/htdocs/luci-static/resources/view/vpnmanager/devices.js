'use strict';
'require view';
'require rpc';
'require ui';

/*
 * Devices. Read-only discovery is aggregated by the daemon; this page calls
 * only vpnmanager.devices and never reads system files or runs commands.
 * Online devices are shown first, offline devices second. There is no polling:
 * data loads on page open, on manual Refresh and after a mutation.
 */

var callList = rpc.declare({
	object: 'vpnmanager.devices',
	method: 'list',
	expect: { '': { items: [], discovery: {}, permissions: {} } }
});

var callRename = rpc.declare({
	object: 'vpnmanager.devices',
	method: 'rename',
	params: [ 'mac', 'label' ]
});

var callSetMode = rpc.declare({
	object: 'vpnmanager.devices',
	method: 'set_mode',
	params: [ 'mac', 'mode' ]
});

var callDelete = rpc.declare({
	object: 'vpnmanager.devices',
	method: 'delete',
	params: [ 'mac', 'confirm' ]
});

// D-56: warn before any policy-changing operation is confirmed.
var connectionAffinityWarning = _('Изменения политики вступают в силу немедленно для новых соединений. Существующие соединения могут продолжать использовать предыдущую политику, пока они не завершатся или не истечёт срок их состояния соединения. При переключении с DIRECT на PROXY существующие соединения могут временно продолжать передавать трафик напрямую, без использования VPN.');

function errorText(err) {
	if (!err)
		return _('Неизвестная ошибка');
	var text = String(err.message || err);
	var newline = text.indexOf('\n');
	if (newline >= 0)
		text = text.slice(0, newline);
	text = text.trim();
	if (err.code && text.indexOf(err.code) < 0)
		text = err.code + ': ' + text;
	return text;
}

function notifyError(err) {
	ui.addNotification(null, E('p', {}, text(errorText(err))), 'danger');
}

function rpcFailure(value) {
	if (value && typeof value.code === 'string' && value.code.indexOf('VM_ERR_') === 0) {
		var err = new Error(value.message || value.code);
		err.code = value.code;
		return err;
	}
	return null;
}

function checked(promise) {
	return promise.then(function(value) {
		var err = rpcFailure(value);
		if (err)
			throw err;
		return value;
	});
}

function settle(promise) {
	return promise.then(function(value) {
		var err = rpcFailure(value);
		if (err)
			return { ok: false, error: err };
		return { ok: true, data: value };
	}, function(err) {
		return { ok: false, error: err };
	});
}

function reload() {
	window.location.reload();
}

function isValidList(value) {
	return value && Array.isArray(value.items) && value.discovery &&
		typeof value.discovery === 'object';
}

function modeText(mode) {
	return mode === 'always_direct' ? 'Always DIRECT' : 'Follow routing';
}

// LuCI E() treats a bare string child as HTML. Wrap dynamic values in an
// array so E() creates text nodes and never interprets device data as markup.
function text(value) {
	return [ String(value == null ? '' : value) ];
}

function presenceText(presence) {
	if (presence === 'online')
		return _('Онлайн');
	if (presence === 'offline')
		return _('Офлайн');
	return _('Статус неизвестен');
}

return view.extend({
	load: function() {
		return settle(callList()).then(function(res) {
			return { list: res };
		});
	},

	render: function(data) {
		var listResult = (data && data.list) || { ok: false, error: null };
		if (!listResult.ok || !isValidList(listResult.data)) {
			var err = listResult.error || new Error(_('Некорректный ответ списка устройств.'));
			return E('div', { 'class': 'cbi-map' }, [
				E('h2', {}, _('VPN Manager: устройства')),
				E('p', { 'class': 'alert-message danger' },
					text(_('Не удалось загрузить устройства: %s').format(errorText(err))))
			]);
		}

		var result = listResult.data;
		var items = result.items;
		var discovery = result.discovery || {};
		var permissions = result.permissions || {};
		var canControl = permissions.control === true;
		var canAdmin = permissions.admin === true;
		var degraded = discovery.state === 'degraded';
		var limited = discovery.state === 'limited';

		function rename(device, input) {
			checked(callRename(device.mac, input.value)).then(function() {
				ui.addNotification(null, E('p', {}, _('Имя устройства сохранено.')), 'info');
				reload();
			}).catch(notifyError);
		}

		function changeMode(device, select) {
			if (select.value === device.mode)
				return;
			if (!window.confirm(connectionAffinityWarning)) {
				select.value = device.mode;
				return;
			}
			checked(callSetMode(device.mac, select.value)).then(function() {
				ui.addNotification(null, E('p', {}, _('Режим устройства сохранён.')), 'info');
				reload();
			}).catch(function(err) {
				select.value = device.mode;
				notifyError(err);
			});
		}

		function remove(device) {
			if (!window.confirm(_('Удалить устройство %s? Все его настройки будут потеряны; при повторном обнаружении оно появится с настройками по умолчанию.').format(device.display_name || device.mac)))
				return;
			checked(callDelete(device.mac, true)).then(function() {
				ui.addNotification(null, E('p', {}, _('Устройство удалено.')), 'info');
				reload();
			}).catch(notifyError);
		}

		function card(device) {
			var alwaysDirect = device.mode === 'always_direct';
			var children = [
				E('div', {}, [
					E('strong', {}, text(device.display_name || device.mac)),
					' — ',
					E('code', {}, text(device.mac))
				]),
				E('div', {}, text(_('Режим: %s').format(modeText(device.mode))))
			];
			if (device.ip)
				children.push(E('div', {}, text(_('IP-адрес: %s').format(device.ip))));
			if (device.hostname)
				children.push(E('div', {}, text(_('Имя в сети: %s').format(device.hostname))));
			if (device.presence === 'unknown')
				children.push(E('p', { 'class': 'alert-message warning' },
					_('Статус неизвестен: часть источников обнаружения временно недоступна.')));
			if (alwaysDirect)
				children.push(E('p', { 'class': 'alert-message note' },
					_('Устройство обходит VPN-маршрутизацию: его трафик не направляется через VPN и не блокируется VPN Manager. DNS остаётся стандартным DNS OpenWrt.')));

			if (canControl) {
				var nameInput = E('input', {
					'class': 'cbi-input-text',
					'type': 'text',
					'value': device.label || '',
					'placeholder': _('Пользовательское имя')
				});
				var modeSelect = E('select', { 'class': 'cbi-input-select' }, [
					E('option', { 'value': 'follow', 'selected': alwaysDirect ? null : 'selected' }, 'Follow routing'),
					E('option', { 'value': 'always_direct', 'selected': alwaysDirect ? 'selected' : null }, 'Always DIRECT')
				]);
				children.push(E('div', { 'style': 'margin-top:8px' }, [
					nameInput,
					' ',
					E('button', {
						'class': 'btn cbi-button cbi-button-action',
						'click': function() { rename(device, nameInput); }
					}, _('Переименовать')),
					' ',
					modeSelect,
					' ',
					E('button', {
						'class': 'btn cbi-button cbi-button-action',
						'click': function() { changeMode(device, modeSelect); }
					}, _('Сохранить режим'))
				]));
			}

			if (device.presence === 'offline' && device.deletable === true && canAdmin) {
				children.push(E('div', { 'style': 'margin-top:8px' }, [
					E('button', {
						'class': 'btn cbi-button cbi-button-remove',
						'click': function() { remove(device); }
					}, _('Удалить'))
				]));
			}
			return E('div', { 'class': 'cbi-section', 'style': 'margin-bottom:12px; padding:10px; border:1px solid #ccc; border-radius:4px;' }, children);
		}

		var online = items.filter(function(d) { return d.section === 'online'; });
		var offline = items.filter(function(d) { return d.section !== 'online'; });

		var root = [
			E('h2', {}, _('VPN Manager: устройства')),
			E('div', {}, [
				E('button', {
					'class': 'btn cbi-button cbi-button-action',
					'click': function() { reload(); }
				}, _('Обновить'))
			]),
			E('p', {}, _('Устройства определяются по MAC-адресу. При рандомизации MAC клиент может появиться как несколько записей; объединение записей не поддерживается.')),
			E('p', {}, _('Always DIRECT имеет приоритет над маршрутизацией VPN: трафик такого устройства идёт напрямую и не блокируется. DNS остаётся стандартным DNS OpenWrt.'))
		];

		if (degraded) {
			root.push(E('p', { 'class': 'alert-message warning' },
				_('Часть данных об устройствах временно недоступна; показанные статусы могут быть неполными. Устройства без подтверждённого статуса не считаются отключёнными.')));
		} else if (limited) {
			root.push(E('p', { 'class': 'alert-message note' },
				_('Дополнительный источник данных об устройствах недоступен; основные данные получены.')));
		}
		if (discovery.limit_reached === true) {
			root.push(E('p', { 'class': 'alert-message warning' },
				_('Достигнут предел в %s устройств. Новые устройства не добавляются, существующие записи сохранены.').format(String(discovery.max_devices || 256))));
		}

		if (items.length === 0) {
			root.push(E('p', { 'class': 'alert-message note' }, degraded
				? _('Список устройств недоступен: часть источников обнаружения не работает, поэтому пустой список не подтверждает отсутствие устройств.')
				: _('Устройства ещё не обнаружены.')));
			return E('div', { 'class': 'cbi-map' }, root);
		}

		root.push(E('h3', {}, _('Онлайн')));
		if (online.length === 0)
			root.push(E('p', {}, _('Нет устройств онлайн.')));
		else
			online.forEach(function(d) { root.push(card(d)); });

		root.push(E('h3', {}, _('Офлайн')));
		if (offline.length === 0)
			root.push(E('p', {}, _('Нет устройств офлайн.')));
		else
			offline.forEach(function(d) { root.push(card(d)); });

		return E('div', { 'class': 'cbi-map' }, root);
	}
});
