'use strict';
'require view';
'require rpc';
'require ui';

/*
 * Profiles. A profile is routing rules and their behavior; it is not a server
 * and it has no VPN/Direct mode. Server selection lives on the overview page.
 * The built-in Restricted profile is read-only and cannot be removed.
 */

var callList = rpc.declare({
	object: 'vpnmanager.profiles',
	method: 'list',
	expect: { items: [] }
});

var callSave = rpc.declare({
	object: 'vpnmanager.profiles',
	method: 'save',
	params: [ 'profile', 'expected_revision' ]
});

var callRemove = rpc.declare({
	object: 'vpnmanager.profiles',
	method: 'remove',
	params: [ 'id', 'confirm' ]
});

var callAssign = rpc.declare({
	object: 'vpnmanager.profiles',
	method: 'assign',
	params: [ 'server_id', 'profile_id' ]
});

var callServers = rpc.declare({
	object: 'vpnmanager.servers',
	method: 'list',
	expect: { items: [] }
});

var callStatus = rpc.declare({
	object: 'vpnmanager',
	method: 'status'
});

function errorText(err) {
	return err && (err.message || err.toString()) || _('Неизвестная ошибка');
}

function notifyError(err) {
	ui.addNotification(null, E('p', {}, errorText(err)), 'danger');
}

function cell(text) {
	return E('td', { 'class': 'td left' }, text == null || text === '' ? '—' : text);
}

/*
 * The API reports the profile application state. "saved" means the profile
 * exists on disk; "applied" is reported only while Xray runs a configuration
 * that still matches the saved inputs.
 */
function stateText(state) {
	switch (state) {
	case 'applied':
		return _('применён');
	case 'pending_reconnect':
		return _('ожидает перезапуска');
	case 'saved':
		return _('сохранён');
	case 'draft':
		return _('черновик');
	case 'invalid':
		return _('недействителен');
	default:
		return state == null || state === '' ? '—' : state;
	}
}

/*
 * Rule text format, one rule per line: type:value. The port type uses
 * port:<number>. Unsupported types are refused by the daemon, not silently
 * accepted here.
 */
function parseRules(text) {
	return (text || '').split('\n').map(function(line) {
		line = line.trim();
		if (!line)
			return null;
		var idx = line.indexOf(':');
		if (idx <= 0)
			throw new Error(_('Неверное правило: %s').format(line));
		var rule = { type: line.slice(0, idx).trim(), value: line.slice(idx + 1).trim() };
		if (rule.type === 'port')
			rule.port = parseInt(rule.value, 10);
		return rule;
	}).filter(function(r) { return r !== null; });
}

function rulesText(list) {
	return (list || []).map(function(r) {
		return r.type + ':' + (r.type === 'port' && r.port ? r.port : r.value);
	}).join('\n');
}

return view.extend({
	load: function() {
		return Promise.all([
			L.resolveDefault(callList(), { items: [], assignments: [] }),
			L.resolveDefault(callServers(), { items: [] }),
			L.resolveDefault(callStatus(), null)
		]).then(function(res) {
			return { profiles: res[0], servers: res[1], status: res[2] };
		});
	},

	render: function(data) {
		var items = (data && data.profiles && data.profiles.items) || [];
		var assignments = (data && data.profiles && data.profiles.assignments) || [];
		var servers = (data && data.servers && data.servers.items) || [];
		var selection = (data && data.status && data.status.selection) || {};
		var applied = selection.applied || null;

		var nameInput = E('input', { 'class': 'cbi-input-text', 'type': 'text' });
		var orderSelect = E('select', { 'class': 'cbi-input-select' }, [
			E('option', { 'value': 'direct,proxy' }, _('Сначала DIRECT, затем PROXY')),
			E('option', { 'value': 'proxy,direct' }, _('Сначала PROXY, затем DIRECT'))
		]);
		var strategySelect = E('select', { 'class': 'cbi-input-select' }, [
			E('option', { 'value': 'AsIs' }, 'AsIs'),
			E('option', { 'value': 'IPIfNonMatch', 'selected': true }, 'IPIfNonMatch'),
			E('option', { 'value': 'IPOnDemand' }, 'IPOnDemand')
		]);
		var globalInput = E('input', { 'type': 'checkbox', 'checked': true });
		var directArea = E('textarea', { 'class': 'cbi-input-textarea', 'rows': '4', 'placeholder': 'domain:example.org' });
		var proxyArea = E('textarea', { 'class': 'cbi-input-textarea', 'rows': '4', 'placeholder': 'geosite:netflix' });
		var editing = null;

		function resetForm() {
			editing = null;
			nameInput.value = '';
			orderSelect.value = 'direct,proxy';
			strategySelect.value = 'IPIfNonMatch';
			globalInput.checked = true;
			directArea.value = '';
			proxyArea.value = '';
		}

		function edit(profile) {
			editing = profile;
			nameInput.value = profile.name || '';
			orderSelect.value = (profile.route_order || [ 'direct', 'proxy' ]).join(',');
			strategySelect.value = profile.domain_strategy || 'IPIfNonMatch';
			globalInput.checked = !!profile.global_proxy;
			directArea.value = rulesText(profile.lists && profile.lists.direct);
			proxyArea.value = rulesText(profile.lists && profile.lists.proxy);
			window.scrollTo(0, 0);
		}

		function save() {
			var profile = {
				'name': nameInput.value.trim(),
				'route_order': orderSelect.value.split(','),
				'domain_strategy': strategySelect.value,
				'global_proxy': globalInput.checked,
				'lists': {}
			};
			if (editing) {
				profile.id = editing.id;
				profile.expected_revision = editing.revision;
			}
			try {
				profile.lists.direct = parseRules(directArea.value);
				profile.lists.proxy = parseRules(proxyArea.value);
			} catch (err) {
				notifyError(err);
				return;
			}
			callSave(profile, editing ? editing.revision : 0).then(function() {
				ui.addNotification(null, E('p', {}, _('Профиль сохранён.')), 'info');
				window.setTimeout(function() { window.location.reload(); }, 600);
			}).catch(notifyError);
		}

		function remove(profile) {
			if (!window.confirm(_('Удалить профиль «%s»?').format(profile.name)))
				return;
			callRemove(profile.id, true).then(function() {
				ui.addNotification(null, E('p', {}, _('Профиль удалён.')), 'info');
				window.setTimeout(function() { window.location.reload(); }, 600);
			}).catch(notifyError);
		}

		function assignmentOf(serverID) {
			for (var i = 0; i < assignments.length; i++)
				if (assignments[i].server_id === serverID)
					return assignments[i].profile_id;
			return '';
		}

		function profileName(id) {
			for (var i = 0; i < items.length; i++)
				if (items[i].id === id)
					return items[i].name;
			return id;
		}

		function assign(server, select) {
			if (!select.value) {
				ui.addNotification(null, E('p', {}, _('Выберите профиль.')), 'warning');
				return;
			}
			callAssign(server.id, select.value).then(function() {
				ui.addNotification(null, E('p', {}, _('Назначение сохранено. Оно начнёт действовать после явного запуска.')), 'info');
				window.setTimeout(function() { window.location.reload(); }, 600);
			}).catch(notifyError);
		}

		var assignRows = servers.map(function(s) {
			var current = assignmentOf(s.id);
			var select = E('select', { 'class': 'cbi-input-select', 'disabled': s.restricted ? 'disabled' : null });
			items.filter(function(p) {
				// A restricted subscription uses only the restricted profile, and
				// a custom subscription never uses it.
				return s.restricted ? !!p.restricted : !p.restricted;
			}).forEach(function(p) {
				select.appendChild(E('option', { 'value': p.id, 'selected': p.id === current ? 'selected' : null }, p.name));
			});
			var action = s.restricted
				? E('span', { 'class': 'cbi-value-description' }, _('ограниченный провайдером профиль назначен автоматически'))
				: E('button', { 'class': 'btn cbi-button cbi-button-apply', 'click': function() { assign(s, select); } }, _('Назначить'));
			return E('tr', { 'class': 'tr' }, [
				cell(s.name + ' (' + s.id + ')'),
				cell(s.host + ':' + s.port),
				cell(current || _('не назначен')),
				E('td', { 'class': 'td' }, select),
				E('td', { 'class': 'td' }, action)
			]);
		});

		// An assignment that references a server not in the current set is shown,
		// not hidden: it is stale and the daemon refuses to use it.
		var knownServers = {};
		servers.forEach(function(s) { knownServers[s.id] = true; });
		var staleRows = assignments.filter(function(a) {
			return !knownServers[a.server_id];
		}).map(function(a) {
			return E('tr', { 'class': 'tr' }, [
				cell(a.server_id),
				cell('—'),
				cell(profileName(a.profile_id)),
				E('td', { 'class': 'td' }, _('устаревшее назначение')),
				E('td', { 'class': 'td' }, _('сервер отсутствует в текущем наборе; запуск будет отклонён'))
			]);
		});

		var rows = items.map(function(p) {
			var actions = [];
			if (!p.restricted)
				actions.push(E('button', { 'class': 'btn cbi-button', 'click': function() { edit(p); } }, _('Изменить')));
			if (!p.restricted && !p.builtin)
				actions.push(E('button', { 'class': 'btn cbi-button cbi-button-remove', 'click': function() { remove(p); } }, _('Удалить')));
			return E('tr', { 'class': 'tr' }, [
				cell(p.name),
				cell((p.route_order || []).join(' → ')),
				cell(p.domain_strategy),
				cell(p.global_proxy ? _('да') : _('нет')),
				cell(String((p.lists && p.lists.direct ? p.lists.direct.length : 0) + '/' +
					(p.lists && p.lists.proxy ? p.lists.proxy.length : 0))),
				cell(p.revision),
				cell(stateText(p.state)),
				cell(p.restricted ? _('ограниченный провайдером') : ''),
				E('td', { 'class': 'td' }, actions)
			]);
		});

		var appliedDescription = applied
			? _('профиль %s, серверов: %s').format(profileName(applied.profile_id), String(applied.servers))
			: '';
		var applicationNote;
		switch (selection.application_state) {
		case 'pending_reconnect':
			applicationNote = E('p', { 'class': 'alert-message warning' },
				_('Сохранённые изменения не действуют. Xray использует %s. Чтобы применить изменения, остановите и запустите Xray на странице состояния.').format(appliedDescription));
			break;
		case 'applied':
			applicationNote = E('p', { 'class': 'alert-message success' },
				_('Xray использует сохранённую конфигурацию: %s.').format(appliedDescription));
			break;
		case 'unknown':
			applicationNote = E('p', { 'class': 'alert-message warning' },
				_('Состояние применения неизвестно после перезапуска демона. Остановите и запустите Xray, чтобы зафиксировать настройки.'));
			break;
		default:
			applicationNote = E('p', { 'class': 'alert-message' },
				_('Xray не запущен. Сохранённые настройки не действуют.'));
		}

		return E('div', { 'class': 'cbi-map' }, [
			E('h2', {}, _('VPN Manager: профили')),
			E('p', { 'class': 'cbi-section-descr' },
				_('Профиль задаёт правила маршрутизации. Сервер выбирается отдельно на странице состояния.')),
			E('div', { 'class': 'cbi-section' }, [ applicationNote ]),
			E('div', { 'class': 'cbi-section' }, [
				E('h3', {}, _('Серверы и профили')),
				E('p', { 'class': 'cbi-section-descr' },
					_('Назначение связывает сервер с правилами профиля. Один запущенный балансировщик содержит только серверы одного профиля. Изменение вступает в силу после явного запуска.')),
				E('table', { 'class': 'table' }, [
					E('tr', { 'class': 'tr' }, [
						E('th', { 'class': 'th' }, _('Сервер')),
						E('th', { 'class': 'th' }, _('Адрес')),
						E('th', { 'class': 'th' }, _('Назначенный профиль')),
						E('th', { 'class': 'th' }, _('Профиль')),
						E('th', { 'class': 'th' }, '')
					])
				].concat(assignRows).concat(staleRows))
			]),
			E('div', { 'class': 'cbi-section' }, [
				E('h3', {}, _('Сохранённые профили')),
				E('table', { 'class': 'table' }, [
					E('tr', { 'class': 'tr' }, [
						E('th', { 'class': 'th' }, _('Название')),
						E('th', { 'class': 'th' }, _('Порядок')),
						E('th', { 'class': 'th' }, _('Domain strategy')),
						E('th', { 'class': 'th' }, _('Global proxy')),
						E('th', { 'class': 'th' }, _('Правила DIRECT/PROXY')),
						E('th', { 'class': 'th' }, _('Ревизия')),
						E('th', { 'class': 'th' }, _('Состояние')),
						E('th', { 'class': 'th' }, ''),
						E('th', { 'class': 'th' }, '')
					])
				].concat(rows))
			]),
			E('div', { 'class': 'cbi-section' }, [
				E('h3', {}, _('Профиль')),
				E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Название')), nameInput ]),
				E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Порядок категорий')), orderSelect ]),
				E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Domain strategy')), strategySelect ]),
				E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Global proxy')), globalInput ]),
				E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Правила DIRECT')), directArea ]),
				E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Правила PROXY')), proxyArea ]),
				E('div', { 'class': 'cbi-page-actions' }, [
					E('button', { 'class': 'btn cbi-button cbi-button-save', 'click': save }, _('Сохранить')),
					' ',
					E('button', { 'class': 'btn cbi-button', 'click': resetForm }, _('Новый профиль'))
				])
			])
		]);
	},

	handleSaveApply: null,
	handleSave: null,
	handleReset: null
});
