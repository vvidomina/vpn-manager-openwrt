'use strict';
'require view';
'require rpc';
'require ui';

/*
 * Overview. Every value comes from the application's own ubus methods. The
 * page keeps three things apart: configuration validation, process state and
 * observed outbound state. It never claims that device traffic is routed
 * through the VPN: system-wide interception belongs to Phase 6.
 */

var callStatus = rpc.declare({
	object: 'vpnmanager',
	method: 'status',
	expect: { }
});

var callServers = rpc.declare({
	object: 'vpnmanager.servers',
	method: 'list',
	expect: { items: [] }
});

var callStrategy = rpc.declare({
	object: 'vpnmanager.servers',
	method: 'get_strategy'
});

var callSetStrategy = rpc.declare({
	object: 'vpnmanager.servers',
	method: 'set_strategy',
	params: [ 'strategy' ]
});

var callSetOverride = rpc.declare({
	object: 'vpnmanager.servers',
	method: 'set_override',
	params: [ 'server_id' ]
});

var callEnable = rpc.declare({
	object: 'vpnmanager',
	method: 'enable',
	params: [ 'server_id', 'profile_id' ]
});

var callDisable = rpc.declare({
	object: 'vpnmanager',
	method: 'disable'
});

var callOpStatus = rpc.declare({
	object: 'vpnmanager.operation',
	method: 'status',
	params: [ 'op_id' ]
});

function row(label, value) {
	return E('tr', { 'class': 'tr' }, [
		E('td', { 'class': 'td left', 'width': '33%' }, label),
		E('td', { 'class': 'td left' }, value)
	]);
}

function errorText(err) {
	return err && (err.message || err.toString()) || _('Неизвестная ошибка');
}

function notifyError(err) {
	ui.addNotification(null, E('p', {}, errorText(err)), 'danger');
}

function pollOperation(opId, done) {
	var tries = 0;

	function step() {
		callOpStatus(opId).then(function(st) {
			if (st && st.state === 'running') {
				if (++tries > 120) {
					done(new Error(_('Превышено время ожидания операции.')));
					return;
				}
				window.setTimeout(step, 500);
				return;
			}
			if (st && st.state === 'failed')
				done(new Error(st.error || _('Операция не выполнена.')));
			else
				done(null);
		}).catch(done);
	}

	step();
}

function observabilityText(obs) {
	if (!obs)
		return _('нет данных');
	if (obs.engine_down)
		return _('процесс Xray не запущен');
	switch (obs.state) {
	case 'ok':
		return _('данные получены');
	case 'no_data':
		return _('первый цикл наблюдения ещё не завершён');
	case 'stale':
		return _('данные устарели');
	case 'error':
		return _('служба наблюдения недоступна') + (obs.error_code ? ' (' + obs.error_code + ')' : '');
	default:
		return obs.state;
	}
}

return view.extend({
	load: function() {
		return Promise.all([
			L.resolveDefault(callStatus(), null),
			L.resolveDefault(callServers(), { items: [] }),
			L.resolveDefault(callStrategy(), {})
		]);
	},

	render: function(data) {
		var status = data[0];
		var servers = (data[1] && data[1].items) || [];
		var selection = data[2] || {};

		if (!status) {
			return E('p', { 'class': 'alert-message warning' },
				_('Демон VPN Manager недоступен: ubus-объект vpnmanager не зарегистрирован.'));
		}

		var process = status.process || {};
		var obs = status.observability || null;
		var applied = selection.applied || null;
		var applicationText;
		switch (selection.application_state) {
		case 'applied':
			applicationText = _('применена: профиль %s, серверов: %s').format(
				applied && applied.profile_id || '—', applied ? String(applied.servers) : '—');
			break;
		case 'pending_reconnect':
			applicationText = _('сохранённые изменения не применены; Xray использует предыдущую конфигурацию');
			break;
		case 'unknown':
			applicationText = _('неизвестно после перезапуска демона');
			break;
		default:
			applicationText = _('нет; Xray не запущен');
		}
		var pendingNote = selection.application_state === 'pending_reconnect'
			? E('p', { 'class': 'alert-message warning' },
				_('Сохранённые настройки не действуют. Xray использует конфигурацию, с которой был запущен. Чтобы применить сохранённые настройки, остановите и снова запустите Xray.'))
			: null;

		var nameByID = {};
		servers.forEach(function(s) { nameByID[s.id] = s.name; });

		var observationRows = [];
		if (obs && (obs.servers || []).length) {
			observationRows = obs.servers.map(function(rec) {
				return E('tr', { 'class': 'tr' }, [
					E('td', { 'class': 'td left' }, nameByID[rec.server_id] || rec.server_id),
					E('td', { 'class': 'td left' }, rec.alive ? _('доступен') : _('недоступен')),
					E('td', { 'class': 'td left' }, rec.delay_ms ? String(rec.delay_ms) + ' ms' : '—'),
					E('td', { 'class': 'td left' }, rec.fresh ? _('актуально') : _('устарело'))
				]);
			});
		}

		var fallbackNote = null;
		if (obs && obs.fallback && obs.fallback.active) {
			fallbackNote = E('p', { 'class': 'alert-message warning' },
				obs.fallback.mode === 'block'
					? _('Нет доступных серверов. Трафик, предназначенный для VPN, не выходит напрямую.')
					: _('Нет доступных серверов. Трафик, предназначенный для VPN, может идти напрямую (direct_on_failure).'));
		}

		var strategySelect = E('select', { 'class': 'cbi-input-select' }, [
			[ 'random', _('Случайный выбор') ],
			[ 'roundRobin', _('По очереди') ],
			[ 'leastPing', _('По минимальной задержке') ],
			[ 'leastLoad', _('По доступной оценке Xray') ]
		].map(function(pair) {
			return E('option', { 'value': pair[0], 'selected': (selection.strategy || 'random') === pair[0] }, pair[1]);
		}));

		var overrideSelect = E('select', { 'class': 'cbi-input-select' }, [
			E('option', { 'value': '', 'selected': selection.mode !== 'manual' }, _('Автоматически (по стратегии)'))
		].concat(servers.map(function(s) {
			return E('option', {
				'value': s.id,
				'selected': selection.mode === 'manual' && selection.override_server_id === s.id
			}, s.name);
		})));

		function saveSelection() {
			var override = overrideSelect.value;
			callSetStrategy(strategySelect.value).then(function(res) {
				return res && res.op_id ? new Promise(function(resolve, reject) {
					pollOperation(res.op_id, function(err) { err ? reject(err) : resolve(); });
				}) : null;
			}).then(function() {
				return callSetOverride(override);
			}).then(function(res) {
				if (res && res.op_id) {
					return new Promise(function(resolve, reject) {
						pollOperation(res.op_id, function(err) { err ? reject(err) : resolve(); });
					});
				}
				return null;
			}).then(function() {
				ui.addNotification(null, E('p', {}, _('Выбор сервера сохранён.')), 'info');
				window.setTimeout(function() { window.location.reload(); }, 600);
			}).catch(notifyError);
		}

		function engineAction(action) {
			var call = action === 'enable' ? callEnable() : callDisable();
			call.then(function(res) {
				if (!res || !res.op_id) {
					notifyError(new Error(_('Операция не создана.')));
					return;
				}
				pollOperation(res.op_id, function(err) {
					if (err) {
						notifyError(err);
						return;
					}
					ui.addNotification(null, E('p', {}, action === 'enable'
						? _('Xray запущен с проверенной конфигурацией.')
						: _('Xray остановлен.')), 'info');
					window.setTimeout(function() { window.location.reload(); }, 600);
				});
			}).catch(notifyError);
		}

		return E('div', { 'class': 'cbi-map' }, [
			E('h2', {}, _('VPN Manager: состояние')),
			E('table', { 'class': 'table' }, [
				row(_('Состояние демона'), status.state || _('нет данных')),
				row(_('Причина'), status.reason || '—'),
				row(_('Конфигурация'), status.config ? (status.config + (status.config_error ? ': ' + status.config_error : '')) : '—'),
				row(_('Процесс Xray'), process.running ? _('запущен, PID %s').format(String(process.pid || '—')) : _('остановлен')),
				row(_('Применённая конфигурация'), applicationText),
				row(_('Наблюдение'), observabilityText(obs)),
				row(_('Стратегия'), selection.strategy || '—'),
				row(_('Режим выбора'), selection.mode === 'manual'
					? _('вручную: %s').format(nameByID[selection.override_server_id] || selection.override_server_id)
					: _('автоматически')),
				row(_('Наблюдение за состоянием'), status.observed_at || '—')
			]),
			pendingNote,
			E('p', { 'class': 'cbi-section-descr' },
				_('Состояние процесса и наблюдение за серверами не доказывают, что трафик устройств направлен через VPN.')),
			E('div', { 'class': 'cbi-page-actions' }, [
				E('button', { 'class': 'btn cbi-button cbi-button-apply', 'click': function() { engineAction('enable'); } }, _('Запустить Xray')),
				' ',
				E('button', { 'class': 'btn cbi-button cbi-button-reset', 'click': function() { engineAction('disable'); } }, _('Остановить Xray'))
			]),
			E('div', { 'class': 'cbi-section' }, [
				E('h3', {}, _('Выбор сервера')),
				E('div', { 'class': 'cbi-value' }, [
					E('label', { 'class': 'cbi-value-title' }, _('Стратегия')),
					strategySelect
				]),
				E('div', { 'class': 'cbi-value' }, [
					E('label', { 'class': 'cbi-value-title' }, _('Сервер')),
					overrideSelect
				]),
				E('div', { 'class': 'cbi-page-actions' },
					E('button', { 'class': 'btn cbi-button cbi-button-save', 'click': saveSelection }, _('Сохранить выбор')))
			]),
			E('div', { 'class': 'cbi-section' }, [
				E('h3', {}, _('Наблюдение за серверами (Xray Observatory)')),
				fallbackNote,
				observationRows.length
					? E('table', { 'class': 'table' }, [
						E('tr', { 'class': 'tr' }, [
							E('th', { 'class': 'th' }, _('Сервер')),
							E('th', { 'class': 'th' }, _('Состояние')),
							E('th', { 'class': 'th' }, _('Задержка')),
							E('th', { 'class': 'th' }, _('Свежесть'))
						])
					].concat(observationRows))
					: E('p', {}, observabilityText(obs))
			])
		]);
	},

	handleSaveApply: null,
	handleSave: null,
	handleReset: null
});
