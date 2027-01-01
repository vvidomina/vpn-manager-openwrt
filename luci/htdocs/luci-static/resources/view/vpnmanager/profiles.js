'use strict';
'require view';
'require rpc';
'require ui';

/*
 * Routing profiles, shared GeoData library and HAPP import.
 *
 * One normalized profile model is edited by both the visual editor and the
 * full JSON editor. The visual editor never keeps a second representation:
 * every edit changes the same draft object and refreshes the JSON view.
 */

var callList = rpc.declare({
	object: 'vpnmanager.profiles',
	method: 'list',
	expect: { '': { items: [] } }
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
var callApply = rpc.declare({
	object: 'vpnmanager.profiles',
	method: 'apply',
	params: [ 'id', 'expected_revision' ]
});
var callHappPreview = rpc.declare({
	object: 'vpnmanager.profiles',
	method: 'happ_preview',
	params: [ 'link', 'route_order', 'provider_json' ]
});
var callHappImport = rpc.declare({
	object: 'vpnmanager.profiles',
	method: 'happ_import',
	params: [ 'link', 'route_order', 'confirm_urls', 'provider_json' ]
});
var callGeoList = rpc.declare({
	object: 'vpnmanager.profiles',
	method: 'geodata_list',
	expect: { '': { datasets: [] } }
});
var callGeoRegister = rpc.declare({
	object: 'vpnmanager.profiles',
	method: 'geodata_register_url',
	params: [ 'id', 'name', 'kind', 'source_name', 'source_url' ]
});
var callGeoDownload = rpc.declare({
	object: 'vpnmanager.profiles',
	method: 'geodata_download',
	params: [ 'id' ]
});
var callGeoDelete = rpc.declare({
	object: 'vpnmanager.profiles',
	method: 'geodata_delete',
	params: [ 'id', 'confirm' ]
});
var callGeoUploadBegin = rpc.declare({
	object: 'vpnmanager.profiles',
	method: 'geodata_upload_begin',
	params: [ 'kind', 'name', 'dataset_id', 'filename', 'total_bytes' ]
});
var callGeoUploadChunk = rpc.declare({
	object: 'vpnmanager.profiles',
	method: 'geodata_upload_chunk',
	params: [ 'upload_id', 'offset', 'data' ]
});
var callGeoUploadFinish = rpc.declare({
	object: 'vpnmanager.profiles',
	method: 'geodata_upload_finish',
	params: [ 'upload_id' ]
});
var callGeoUploadCancel = rpc.declare({
	object: 'vpnmanager.profiles',
	method: 'geodata_upload_cancel',
	params: [ 'upload_id' ]
});
var callServers = rpc.declare({
	object: 'vpnmanager.servers',
	method: 'list',
	expect: { '': { items: [] } }
});
var callStatus = rpc.declare({
	object: 'vpnmanager',
	method: 'status'
});
var callOperationStatus = rpc.declare({
	object: 'vpnmanager.operation',
	method: 'status',
	params: [ 'op_id' ]
});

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
	ui.addNotification(null, E('p', {}, errorText(err)), 'danger');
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

function cell(text) {
	return E('td', { 'class': 'td left' }, text == null || text === '' ? '—' : text);
}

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

function splitValues(text) {
	return String(text || '').split(/[\n,]+/).map(function(v) {
		return v.trim();
	}).filter(function(v) { return v !== ''; });
}

function joinValues(list) {
	return (list || []).join('\n');
}

function parsePorts(text) {
	var out = [];
	splitValues(text).forEach(function(part) {
		var m = /^([0-9]+)(?:\s*-\s*([0-9]+))?$/.exec(part);
		if (!m)
			throw new Error(_('Неверный диапазон портов: %s').format(part));
		var from = parseInt(m[1], 10);
		var to = m[2] ? parseInt(m[2], 10) : from;
		out.push({ 'from': from, 'to': to });
	});
	return out;
}

function portsText(list) {
	return (list || []).map(function(p) {
		return p.from === p.to ? String(p.from) : p.from + '-' + p.to;
	}).join(', ');
}

function cloneRule(r) {
	var out = {
		'id': r.id || '',
		'action': r.action || 'proxy'
	};
	if (r.exact_domains && r.exact_domains.length)
		out.exact_domains = r.exact_domains.slice();
	if (r.domain_suffixes && r.domain_suffixes.length)
		out.domain_suffixes = r.domain_suffixes.slice();
	if (r.ips && r.ips.length)
		out.ips = r.ips.slice();
	if (r.geoip && r.geoip.dataset_id && r.geoip.category)
		out.geoip = { 'dataset_id': r.geoip.dataset_id, 'category': r.geoip.category };
	if (r.geosite && r.geosite.dataset_id && r.geosite.category)
		out.geosite = { 'dataset_id': r.geosite.dataset_id, 'category': r.geosite.category };
	if (r.ports && r.ports.length) {
		out.ports = r.ports.map(function(p) {
			return { 'from': p.from, 'to': p.to };
		});
	}
	return out;
}

function cloneModel(p) {
	var model = {
		'id': p.id || '',
		'name': p.name || '',
		'mode': p.mode || 'global_proxy',
		'rules': (p.rules || []).map(cloneRule),
		'default_action': p.default_action || (p.mode === 'global_direct' ? 'direct' : 'proxy'),
		'domain_strategy': p.domain_strategy || 'IPIfNonMatch',
		'revision': p.revision || 0,
		'state': p.state || 'saved'
	};
	if (p.restricted)
		model.restricted = true;
	if (p.builtin)
		model.builtin = true;
	return model;
}

function nextRuleID(rules) {
	var max = 0;
	(rules || []).forEach(function(r) {
		var m = /^rule_([0-9]+)$/.exec(r.id || '');
		if (m && parseInt(m[1], 10) > max)
			max = parseInt(m[1], 10);
	});
	return 'rule_' + String(max + 1);
}

function normalizeModelInput(parsed) {
	if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed))
		throw new Error(_('JSON профиля должен быть объектом.'));
	var out = cloneModel(parsed);
	out.name = String(out.name || '').trim();
	out.mode = String(out.mode || '');
	out.default_action = String(out.default_action || '');
	out.domain_strategy = String(out.domain_strategy || '');
	out.rules = (Array.isArray(parsed.rules) ? parsed.rules : []).map(function(r, idx) {
		if (!r || typeof r !== 'object' || Array.isArray(r))
			throw new Error(_('Правило %s должно быть объектом.').format(String(idx + 1)));
		var rule = cloneRule(r);
		if (!rule.id)
			rule.id = 'rule_' + String(idx + 1);
		if (r.ports && r.ports.length) {
			rule.ports = r.ports.map(function(p) {
				var from = Number(p.from);
				var to = Number(p.to);
				if (!isFinite(from) || !isFinite(to))
					throw new Error(_('Неверный диапазон портов в правиле %s.').format(rule.id));
				return { 'from': from, 'to': to };
			});
		}
		return rule;
	});
	return out;
}

function clearNode(node) {
	if (!node)
		return;
	if (node.replaceChildren) {
		node.replaceChildren();
		return;
	}
	while (node.firstChild)
		node.removeChild(node.firstChild);
	if (!node.firstChild)
		node.children = [];
}

function setSelectOptions(select, labels, values, current) {
	clearNode(select);
	values.forEach(function(value, idx) {
		select.appendChild(E('option', {
			'value': value,
			'selected': value === current ? 'selected' : null
		}, labels[idx]));
	});
	select.value = current || '';
}

return view.extend({
	load: function() {
		return Promise.all([
			settle(callList()),
			settle(callServers()),
			settle(callStatus()),
			settle(callGeoList())
		]).then(function(res) {
			return { profiles: res[0], servers: res[1], status: res[2], geodata: res[3] };
		});
	},

	render: function(data) {
		var profilesResult = (data && data.profiles) || { ok: false, error: null };
		if (!profilesResult.ok) {
			return E('div', { 'class': 'cbi-map' }, [
				E('h2', {}, _('VPN Manager: профили')),
				E('p', { 'class': 'alert-message danger' },
					_('Не удалось загрузить профили и назначения: %s').format(errorText(profilesResult.error)))
			]);
		}
		var profilesData = profilesResult.data || {};
		var items = profilesData.items || [];
		var assignments = profilesData.assignments || [];
		var geodataResult = (data && data.geodata) || { ok: false, error: null };
		var geo = geodataResult.ok ? (geodataResult.data || {}) : {};
		var datasets = geo.datasets || [];
		var refs = geo.references || {};

		var serversResult = (data && data.servers) || { ok: false, error: null };
		var servers = serversResult.ok ? ((serversResult.data && serversResult.data.items) || []) : [];
		var statusResult = (data && data.status) || { ok: false, error: null };
		var selection = statusResult.ok && statusResult.data ? statusResult.data.selection : null;
		var applied = (selection && selection.applied) || null;

		var editing = null;
		var draft = cloneModel({
			name: '', mode: 'global_proxy', default_action: 'proxy',
			domain_strategy: 'IPIfNonMatch', rules: []
		});
		var profileInputs = {};
		var rulesHost = E('div', { 'class': 'routing-rules', 'id': 'vpnmanager-rules' });
		var jsonArea = E('textarea', { 'class': 'cbi-input-textarea', 'id': 'vpnmanager-profile-json', 'rows': '18', 'spellcheck': 'false' });
		var jsonError = E('p', { 'class': 'alert-message danger', 'style': { 'display': 'none' } });
		var jsonErrorText = '';
		var editorHost = E('div', { 'id': 'vpnmanager-routing-editor' });
		var jsonView = E('div', { 'class': 'cbi-section' }, [
			E('h3', {}, _('JSON профиля (полная нормализованная модель)')),
			E('p', { 'class': 'cbi-section-descr' },
				_('JSON и визуальный редактор изменяют одну модель. Неизвестные поля и несовместимые типы отклоняются при сохранении.')),
			jsonArea,
			jsonError
		]);

		function setJSONError(message) {
			jsonErrorText = message || '';
			jsonError.style.display = message ? '' : 'none';
			jsonError.textContent = message || '';
		}

		function refreshJSON() {
			jsonArea.value = JSON.stringify(draft, null, 2);
		}

		function findDataset(id) {
			for (var i = 0; i < datasets.length; i++)
				if (datasets[i].id === id)
					return datasets[i];
			return null;
		}

		function datasetOptions(kind) {
			return datasets.filter(function(ds) { return ds.kind === kind; });
		}

		function geoEditor(rule, fieldName, kind) {
			var current = rule[fieldName] || { dataset_id: '', category: '' };
			var list = datasetOptions(kind);
			var dsSelect = E('select', { 'class': 'cbi-input-select', 'data-geo-dataset': kind });
			var catSelect = E('select', { 'class': 'cbi-input-select', 'data-geo-category': kind });
			var dsValues = [ '' ].concat(list.map(function(ds) { return ds.id; }));
			var dsLabels = [ _('не используется') ].concat(list.map(function(ds) {
				return ds.name + (ds.available ? '' : ' — ' + _('файл не импортирован'));
			}));
			setSelectOptions(dsSelect, dsLabels, dsValues, current.dataset_id || '');
			function fillCategories(datasetID, wanted) {
				var ds = findDataset(datasetID);
				var cats = (ds && ds.categories) ? ds.categories.slice() : [];
				var values = [ '' ].concat(cats);
				var labels = [ _('категория не выбрана') ].concat(cats);
				if (wanted && cats.indexOf(wanted) < 0) {
					values.push(wanted);
					labels.push(wanted + ' — ' + _('нет в локальном файле'));
				}
				setSelectOptions(catSelect, labels, values, wanted || '');
			}
			fillCategories(current.dataset_id || '', current.category || '');
			function commit() {
				if (dsSelect.value && catSelect.value)
					rule[fieldName] = { 'dataset_id': dsSelect.value, 'category': catSelect.value };
				else
					delete rule[fieldName];
				refreshJSON();
			}
			dsSelect.addEventListener('change', function() {
				var ds = findDataset(dsSelect.value);
				var first = (ds && ds.categories && ds.categories.length) ? ds.categories[0] : '';
				fillCategories(dsSelect.value, first);
				commit();
			});
			catSelect.addEventListener('change', commit);
			return E('span', { 'class': 'routing-geo' }, [ dsSelect, ' ', catSelect ]);
		}

		function valueInput(label, text, handler, field) {
			var input = E('input', { 'class': 'cbi-input-text', 'data-field': field || '', 'type': 'text', 'value': text || '' });
			function run() { handler(input.value); }
			input.addEventListener('change', run);
			input.addEventListener('input', run);
			return E('label', { 'class': 'routing-field' }, [ E('span', {}, label), ' ', input ]);
		}

		function ruleRow(rule, idx) {
			var actionSelect = E('select', { 'class': 'cbi-input-select' });
			setSelectOptions(actionSelect, [ 'DIRECT', 'PROXY', 'BLOCK' ], [ 'direct', 'proxy', 'block' ], rule.action || 'proxy');
			actionSelect.addEventListener('change', function() {
				rule.action = actionSelect.value;
				refreshJSON();
			});
			var exactInput = valueInput(_('Точные домены'), joinValues(rule.exact_domains), function(value) {
				var v = splitValues(value);
				if (v.length) rule.exact_domains = v; else delete rule.exact_domains;
				refreshJSON();
			}, 'exact_domains');
			var suffixInput = valueInput(_('Суффиксы доменов'), joinValues(rule.domain_suffixes), function(value) {
				var v = splitValues(value);
				if (v.length) rule.domain_suffixes = v; else delete rule.domain_suffixes;
				refreshJSON();
			}, 'domain_suffixes');
			var ipInput = valueInput(_('IPv4 / CIDR'), joinValues(rule.ips), function(value) {
				var v = splitValues(value);
				if (v.length) rule.ips = v; else delete rule.ips;
				refreshJSON();
			}, 'ips');
			var portsInput = valueInput(_('Порты (например 80,443-8443)'), portsText(rule.ports), function(value) {
				try {
					var p = parsePorts(value);
					if (p.length) rule.ports = p; else delete rule.ports;
					setJSONError('');
					refreshJSON();
				} catch (err) {
					setJSONError(errorText(err));
				}
			}, 'ports');
			var moveUp = E('button', { 'class': 'btn cbi-button', 'disabled': idx === 0 ? 'disabled' : null,
				'click': function() {
					if (idx <= 0) return;
					var tmp = draft.rules[idx - 1];
					draft.rules[idx - 1] = draft.rules[idx];
					draft.rules[idx] = tmp;
					renderRules();
					refreshJSON();
				} }, _('Выше'));
			var moveDown = E('button', { 'class': 'btn cbi-button', 'disabled': idx === draft.rules.length - 1 ? 'disabled' : null,
				'click': function() {
					if (idx >= draft.rules.length - 1) return;
					var tmp = draft.rules[idx + 1];
					draft.rules[idx + 1] = draft.rules[idx];
					draft.rules[idx] = tmp;
					renderRules();
					refreshJSON();
				} }, _('Ниже'));
			var removeRule = E('button', { 'class': 'btn cbi-button cbi-button-remove',
				'click': function() {
					draft.rules.splice(idx, 1);
					renderRules();
					refreshJSON();
				} }, _('Удалить правило'));
			var idInput = E('input', { 'class': 'cbi-input-text routing-rule-id', 'type': 'text', 'value': rule.id || '' });
			idInput.addEventListener('change', function() {
				rule.id = idInput.value.trim();
				refreshJSON();
			});
			return E('div', { 'class': 'routing-rule', 'data-rule-id': rule.id || '' }, [
				E('div', { 'class': 'routing-rule-head' }, [
					E('strong', {}, _('Правило %s').format(String(idx + 1))), ' ',
					E('span', {}, _('Действие')), ' ', actionSelect, ' ',
					E('span', {}, _('ID')), ' ', idInput, ' ',
					moveUp, ' ', moveDown, ' ', removeRule
				]),
				E('div', { 'class': 'routing-rule-grid' }, [
					exactInput, suffixInput, ipInput, portsInput,
					E('label', { 'class': 'routing-field' }, [ E('span', {}, 'GeoIP'), ' ', geoEditor(rule, 'geoip', 'geoip') ]),
					E('label', { 'class': 'routing-field' }, [ E('span', {}, 'GeoSite'), ' ', geoEditor(rule, 'geosite', 'geosite') ])
				]),
				E('p', { 'class': 'cbi-section-descr' },
					_('Условия разных типов объединяются по AND, значения одного типа — по OR; правила проверяются сверху вниз до первого совпадения.'))
			]);
		}

		function renderRules() {
			clearNode(rulesHost);
			if (!draft.rules.length) {
				rulesHost.appendChild(E('p', { 'class': 'cbi-section-descr' }, _('Правил нет; действует действие по умолчанию.')));
				return;
			}
			draft.rules.forEach(function(rule, idx) {
				rulesHost.appendChild(ruleRow(rule, idx));
			});
		}

		var nameInput = E('input', { 'class': 'cbi-input-text', 'id': 'vpnmanager-profile-name', 'type': 'text' });
		var modeSelect = E('select', { 'class': 'cbi-input-select', 'id': 'vpnmanager-profile-mode' });
		setSelectOptions(modeSelect, [ _('Global Proxy'), _('Global Direct'), _('Selective') ],
			[ 'global_proxy', 'global_direct', 'selective' ], 'global_proxy');
		var defaultSelect = E('select', { 'class': 'cbi-input-select', 'id': 'vpnmanager-profile-default' });
		setSelectOptions(defaultSelect, [ 'PROXY', 'DIRECT' ], [ 'proxy', 'direct' ], 'proxy');
		var strategySelect = E('select', { 'class': 'cbi-input-select', 'id': 'vpnmanager-profile-strategy' });
		setSelectOptions(strategySelect, [ 'AsIs', 'IPIfNonMatch', 'IPOnDemand' ],
			[ 'AsIs', 'IPIfNonMatch', 'IPOnDemand' ], 'IPIfNonMatch');
		profileInputs.name = nameInput;
		profileInputs.mode = modeSelect;
		profileInputs.defaultAction = defaultSelect;
		profileInputs.strategy = strategySelect;

		function readVisualProfile() {
			draft.name = nameInput.value.trim();
			draft.mode = modeSelect.value || draft.mode;
			if (draft.mode === 'global_proxy') {
				defaultSelect.value = 'proxy';
			} else if (draft.mode === 'global_direct') {
				defaultSelect.value = 'direct';
			}
			draft.default_action = defaultSelect.value || '';
			draft.domain_strategy = strategySelect.value || '';
			refreshJSON();
		}
		nameInput.addEventListener('input', readVisualProfile);
		nameInput.addEventListener('change', readVisualProfile);
		modeSelect.addEventListener('change', function() {
			modeSelect.value = modeSelect.value;
			readVisualProfile();
		});
		defaultSelect.addEventListener('change', function() {
			draft.default_action = defaultSelect.value;
			refreshJSON();
		});
		strategySelect.addEventListener('change', function() {
			draft.domain_strategy = strategySelect.value;
			refreshJSON();
		});

		function applyModelToVisual() {
			nameInput.value = draft.name || '';
			modeSelect.value = draft.mode || 'global_proxy';
			defaultSelect.value = draft.default_action || (draft.mode === 'global_direct' ? 'direct' : 'proxy');
			strategySelect.value = draft.domain_strategy || 'IPIfNonMatch';
			renderRules();
			refreshJSON();
		}

		jsonArea.addEventListener('change', function() {
			try {
				var parsed = JSON.parse(jsonArea.value);
				draft = normalizeModelInput(parsed);
				setJSONError('');
				applyModelToVisual();
			} catch (err) {
				setJSONError(errorText(err));
			}
		});

		function edit(profile) {
			editing = profile;
			draft = cloneModel(profile);
			setJSONError('');
			applyModelToVisual();
			if (window.scrollTo) window.scrollTo(0, 0);
		}

		function resetForm() {
			editing = null;
			draft = cloneModel({
				name: '', mode: 'global_proxy', default_action: 'proxy',
				domain_strategy: 'IPIfNonMatch', rules: []
			});
			setJSONError('');
			applyModelToVisual();
		}

		function save() {
			readVisualProfile();
			var payload = JSON.parse(JSON.stringify(draft));
			if (editing) {
				payload.id = editing.id;
				if (editing.revision != null) payload.revision = editing.revision;
			} else {
				delete payload.id;
				delete payload.revision;
				delete payload.restricted;
				delete payload.builtin;
				delete payload.state;
			}
			checked(callSave(payload, editing ? editing.revision : 0)).then(function() {
				ui.addNotification(null, E('p', {}, _('Профиль сохранён.')), 'info');
				window.setTimeout(function() { window.location.reload(); }, 600);
			}).catch(notifyError);
		}

		function remove(profile) {
			if (!window.confirm(_('Удалить профиль «%s»?').format(profile.name)))
				return;
			checked(callRemove(profile.id, true)).then(function() {
				ui.addNotification(null, E('p', {}, _('Профиль удалён.')), 'info');
				window.setTimeout(function() { window.location.reload(); }, 600);
			}).catch(notifyError);
		}

		function reportOperation(opID, tries) {
			if (!opID)
				return;
			if (tries > 30)
				return;
			window.setTimeout(function() {
				checked(callOperationStatus(opID)).then(function(st) {
					var state = st && ((st.transaction && st.transaction.state) || st.state);
					if (state === 'committed') {
						ui.addNotification(null, E('p', {}, _('Профиль применён транзакцией.')), 'info');
						window.setTimeout(function() { window.location.reload(); }, 600);
					} else if (state === 'rolled_back' || state === 'failed' || state === 'rollback_failed') {
						var msg = (st && (st.error || (st.transaction && st.transaction.error))) || state;
						ui.addNotification(null, E('p', {}, _('Применение не выполнено, прежняя конфигурация сохранена: %s').format(msg)), 'danger');
					} else {
						reportOperation(opID, tries + 1);
					}
				}).catch(function() {
					reportOperation(opID, tries + 1);
				});
			}, 500);
		}

		function apply(profile) {
			var rev = (profilesData.config_revision != null) ? profilesData.config_revision : 0;
			checked(callApply(profile.id, rev)).then(function(res) {
				ui.addNotification(null, E('p', {}, _('Запрос на транзакционное применение отправлен.')), 'info');
				if (res && res.op_id)
					reportOperation(res.op_id, 0);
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
			checked(callAssign(server.id, select.value)).then(function() {
				ui.addNotification(null, E('p', {}, _('Назначение сохранено. Оно начнёт действовать после явного запуска.')), 'info');
				window.setTimeout(function() { window.location.reload(); }, 600);
			}).catch(notifyError);
		}

		var assignRows = serversResult.ok ? servers.map(function(s) {
			var current = assignmentOf(s.id);
			var select = E('select', { 'class': 'cbi-input-select', 'disabled': s.restricted ? 'disabled' : null });
			items.filter(function(p) {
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
		}) : [];

		var knownServers = {};
		servers.forEach(function(s) { knownServers[s.id] = true; });
		var staleRows = !serversResult.ok ? [] : assignments.filter(function(a) {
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

		function modeText(mode) {
			switch (mode) {
			case 'global_proxy': return _('Global Proxy');
			case 'global_direct': return _('Global Direct');
			case 'selective': return _('Selective');
			default: return mode || '—';
			}
		}

		var activeProfileID = profilesData.active_profile_id || '';
		var rows = items.map(function(p) {
			var actions = [];
			if (!p.restricted)
				actions.push(E('button', { 'class': 'btn cbi-button', 'click': function() { edit(p); } }, _('Изменить')));
			if (!p.restricted)
				actions.push(E('button', { 'class': 'btn cbi-button cbi-button-apply', 'click': function() { apply(p); } }, _('Применить')));
			if (!p.restricted && !p.builtin)
				actions.push(E('button', { 'class': 'btn cbi-button cbi-button-remove', 'click': function() { remove(p); } }, _('Удалить')));
			return E('tr', { 'class': 'tr' }, [
				cell(p.name),
				cell(modeText(p.mode)),
				cell(p.domain_strategy),
				cell(String((p.rules || []).length)),
				cell(p.revision),
				cell(stateText(p.state)),
				cell(activeProfileID === p.id ? _('активный') : (p.restricted ? _('ограниченный провайдером') : '')),
				E('td', { 'class': 'td' }, actions)
			]);
		});

		var appliedDescription = applied
			? _('профиль %s, серверов: %s').format(profileName(applied.profile_id), String(applied.servers))
			: '';
		var applicationNote;
		var applicationState = statusResult.ok ? (selection && selection.application_state) : null;
		switch (applicationState) {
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
		case 'not_applied':
			applicationNote = E('p', { 'class': 'alert-message' },
				_('Xray не запущен. Сохранённые настройки не действуют.'));
			break;
		case null:
			applicationNote = E('p', { 'class': 'alert-message warning' },
				statusResult.ok
					? _('Демон не вернул состояние применения. Настройки не подтверждены.')
					: _('Состояние применения недоступно: %s').format(errorText(statusResult.error)));
			break;
		default:
			applicationNote = E('p', { 'class': 'alert-message warning' },
				_('Демон вернул неизвестное состояние применения.'));
		}

		/* HAPP/provider JSON import: preview diagnostics, explicit RouteOrder, URL confirmation. */
		var happLinkArea = E('textarea', { 'class': 'cbi-input-textarea', 'id': 'vpnmanager-happ-link', 'rows': '6', 'placeholder': 'happ://routing/onadd/... или JSON провайдера (RoscomVPN DEFAULT.JSON)' });
		var happOrderSelect = E('select', { 'class': 'cbi-input-select', 'id': 'vpnmanager-happ-order' });
		setSelectOptions(happOrderSelect, [
			_('Из ссылки (если есть)'), 'block → proxy → direct', 'block → direct → proxy',
			'proxy → block → direct', 'proxy → direct → block', 'direct → block → proxy', 'direct → proxy → block'
		], [ '', 'block-proxy-direct', 'block-direct-proxy', 'proxy-block-direct', 'proxy-direct-block', 'direct-block-proxy', 'direct-proxy-block' ], '');
		var happConfirm = E('input', { 'type': 'checkbox', 'id': 'vpnmanager-happ-confirm' });
		var happReportHost = E('div', { 'class': 'cbi-section' });
		var happPreviewData = null;

		function happOrder() {
			return happOrderSelect.value || '';
		}

		function importInput() {
			var value = happLinkArea.value.trim();
			if (!value)
				return null;
			if (value.indexOf('happ://') === 0)
				return { link: value, provider_json: '' };
			return { link: '', provider_json: value };
		}

		function renderHappReport(report, pending) {
			clearNode(happReportHost);
			if (!report && !(pending && pending.length))
				return;
			report = report || {};
			var lines = [];
			(report.fields || []).forEach(function(f) {
				lines.push(f.field + ' [' + f.category + ']: ' + f.message);
			});
			(report.unsupported || []).forEach(function(item) { lines.push('UNSUPPORTED: ' + item); });
			if ((report.deferred_phase7 || []).length)
				lines.push('DEFERRED PHASE 7: ' + report.deferred_phase7.join(', '));
			(report.attention || []).forEach(function(item) { lines.push('ATTENTION: ' + item); });
			(report.semantic_differences || []).forEach(function(item) { lines.push('DIFF: ' + item); });
			(report.sources || []).forEach(function(s) {
				lines.push('SOURCE ' + s.kind + ': ' + s.url + ' — ' + s.message);
			});
			(pending || []).forEach(function(p) {
				lines.push('PENDING GeoData ' + (p.dataset_id || '') + ': ' + (p.reason || '') + ' — ' + (p.next_action || ''));
			});
			happReportHost.appendChild(E('h4', {}, _('Диагностика импорта HAPP / JSON')));
			if (report.needs_route_order)
				happReportHost.appendChild(E('p', { 'class': 'alert-message warning' }, _('В данных нет понятного RouteOrder: выберите явный порядок групп.')));
			if (report.needs_url_confirmation)
				happReportHost.appendChild(E('p', { 'class': 'alert-message warning' }, _('GeoData URL требуют явного подтверждения регистрации; загрузка выполняется только кнопкой Download в разделе GeoData.')));
			if (report.complete === false)
				happReportHost.appendChild(E('p', { 'class': 'alert-message warning' }, _('Импорт неполный: часть полей не применена (см. UNSUPPORTED / DEFERRED PHASE 7 / ATTENTION).')));
			if (pending && pending.length)
				happReportHost.appendChild(E('p', { 'class': 'alert-message warning' }, _('Профиль сохранён, но GeoData не готова к применению: нажмите Download для набора в разделе GeoData или импортируйте локальный .dat.')));
			happReportHost.appendChild(E('pre', { 'style': 'white-space: pre-wrap' }, lines.join('\n')));
		}

		function happPreview() {
			var input = importInput();
			if (!input) {
				ui.addNotification(null, E('p', {}, _('Вставьте ссылку happ://routing/onadd/... или JSON провайдера.')), 'warning');
				return;
			}
			checked(callHappPreview(input.link, happOrder(), input.provider_json)).then(function(res) {
				happPreviewData = res || {};
				renderHappReport(happPreviewData.report);
			}).catch(notifyError);
		}

		function happImport() {
			var input = importInput();
			if (!input) {
				ui.addNotification(null, E('p', {}, _('Вставьте ссылку happ://routing/onadd/... или JSON провайдера.')), 'warning');
				return;
			}
			checked(callHappImport(input.link, happOrder(), !!happConfirm.checked, input.provider_json)).then(function(res) {
				if (res && res.requires_route_order) {
					ui.addNotification(null, E('p', {}, _('Выберите явный порядок групп RouteOrder.')), 'warning');
					return;
				}
				if (res && res.requires_confirmation) {
					ui.addNotification(null, E('p', {}, _('Подтвердите регистрацию GeoData URL перед импортом.')), 'warning');
					renderHappReport(res.report);
					return;
				}
				renderHappReport(res && res.report, res && res.geodata_pending);
				if (res && res.geodata_pending && res.geodata_pending.length) {
					ui.addNotification(null, E('p', {}, _('Профиль сохранён, но GeoData не готова: нажмите Download для набора в разделе GeoData или импортируйте локальный .dat. Применение заблокировано до установки GeoData.')), 'warning');
				} else if (res && res.complete === false) {
					ui.addNotification(null, E('p', {}, _('Профиль импортирован и сохранён с замечаниями: проверьте отчёт о неприменённых полях.')), 'warning');
				} else {
					ui.addNotification(null, E('p', {}, _('Профиль импортирован и сохранён.')), 'info');
				}
				if (res && res.profile)
					edit(res.profile);
			}).catch(notifyError);
		}

		/* Shared GeoData library UI: shared datasets, categories and references. */
		var geoSearch = E('input', { 'class': 'cbi-input-text', 'type': 'text', 'placeholder': _('Поиск по имени, типу, источнику или категории') });
		var geoListHost = E('div', { 'class': 'geodata-list' });
		var geoCatSearch = E('input', { 'class': 'cbi-input-text', 'type': 'text', 'placeholder': _('Поиск категорий GeoIP/GeoSite') });
		var geoCatHost = E('div', { 'class': 'geodata-categories' });
		var geoKind = E('select', { 'class': 'cbi-input-select' });
		setSelectOptions(geoKind, [ 'GeoIP', 'GeoSite' ], [ 'geoip', 'geosite' ], 'geoip');
		var geoID = E('input', { 'class': 'cbi-input-text', 'type': 'text', 'placeholder': _('необязательный стабильный ID') });
		var geoName = E('input', { 'class': 'cbi-input-text', 'type': 'text', 'placeholder': _('название набора') });
		var geoSourceName = E('input', { 'class': 'cbi-input-text', 'type': 'text', 'placeholder': _('название источника') });
		var geoURL = E('input', { 'class': 'cbi-input-text', 'type': 'text', 'placeholder': 'https://example.org/geoip.dat.gz' });
		var geoFileKind = E('select', { 'class': 'cbi-input-select' });
		setSelectOptions(geoFileKind, [ 'GeoIP', 'GeoSite' ], [ 'geoip', 'geosite' ], 'geoip');
		var geoFileName = E('input', { 'class': 'cbi-input-text', 'type': 'text', 'placeholder': _('название нового набора (необязательно)') });
		var geoFileDataset = E('input', { 'class': 'cbi-input-text', 'type': 'text', 'placeholder': _('ID существующего набора (необязательно)') });
		var geoFileInput = E('input', { 'type': 'file', 'accept': '.dat,.dat.gz' });

		function refsText(datasetID) {
			var uses = refs[datasetID] || [];
			if (!uses.length)
				return _('не используется профилями');
			return uses.map(function(u) {
				return u.profile_name + ' / ' + u.rule_id + ' → ' + u.field + ':' + u.category;
			}).join('; ');
		}

		function deleteGeoDataset(ds) {
			if (ds.system)
				return;
			if (!window.confirm(_('Удалить пользовательский набор «%s»?').format(ds.name)))
				return;
			checked(callGeoDelete(ds.id, true)).then(function() {
				ui.addNotification(null, E('p', {}, _('Набор GeoData удалён.')), 'info');
				window.setTimeout(function() { window.location.reload(); }, 600);
			}).catch(notifyError);
		}

		function downloadGeoDataset(ds) {
			if (!ds.source_url || ds.download_state === 'downloading')
				return;
			ui.addNotification(null, E('p', {}, _('Загрузка GeoData «%s» началась. Профили не применяются и Xray не перезапускается.').format(ds.name)), 'info');
			checked(callGeoDownload(ds.id)).then(function(res) {
				var view = (res && res.dataset) || {};
				ui.addNotification(null, E('p', {}, _('GeoData «%s» загружен и опубликован в общей библиотеке.').format(view.name || ds.name)), 'info');
				window.setTimeout(function() { window.location.reload(); }, 600);
			}).catch(function(err) {
				notifyError(err);
				window.setTimeout(function() { window.location.reload(); }, 900);
			});
		}

		function renderGeoDatasets() {
			clearNode(geoListHost);
			if (!geodataResult.ok) {
				geoListHost.appendChild(E('p', { 'class': 'alert-message warning' },
					_('Библиотека GeoData недоступна: %s').format(errorText(geodataResult.error))));
				return;
			}
			var q = (geoSearch.value || '').trim().toLowerCase();
			var list = datasets.filter(function(ds) {
				if (!q)
					return true;
				var hay = [ ds.id, ds.name, ds.kind, ds.source_name, ds.source_url, (ds.categories || []).join(' ') ].join(' ').toLowerCase();
				return hay.indexOf(q) >= 0;
			});
			if (!list.length) {
				geoListHost.appendChild(E('p', { 'class': 'cbi-section-descr' }, _('Наборы GeoData не найдены.')));
				return;
			}
			var table = E('table', { 'class': 'table' }, [
				E('tr', { 'class': 'tr' }, [
					E('th', { 'class': 'th' }, _('Набор')),
					E('th', { 'class': 'th' }, _('Тип')),
					E('th', { 'class': 'th' }, _('Происхождение')),
					E('th', { 'class': 'th' }, _('Локальный файл')),
					E('th', { 'class': 'th' }, _('Категории')),
					E('th', { 'class': 'th' }, _('Источник / обновление')),
					E('th', { 'class': 'th' }, _('Использование и ограничения')),
					E('th', { 'class': 'th' }, '')
				])
			]);
			list.forEach(function(ds) {
				var origin = ds.system ? _('системный') : (ds.origin || _('пользовательский'));
				var avail = ds.available ? _('доступен') : _('недоступен');
				if (ds.download_state === 'downloading')
					avail += _(' (идёт загрузка)');
				else if (ds.download_state === 'failed')
					avail += _(' (последняя загрузка не удалась)');
				else if (ds.download_state === 'url_registered')
					avail += _(' (только URL зарегистрирован)');
				var cats = ds.categories || [];
				var catText = cats.length ? (cats.length + ': ' + cats.slice(0, 8).join(', ') + (cats.length > 8 ? '…' : '')) : (ds.category_error || '—');
				var source = ds.source_url ? ds.source_url : _('локальный импорт');
				var upd = ds.update_configured ? _('нативное обновление Xray настроено') : _('нативное обновление не настроено');
				var notes = [ refsText(ds.id) ];
				if (ds.pinned_revision || ds.pinned_commit)
					notes.push('pin: ' + (ds.pinned_revision || '') + ' / ' + (ds.pinned_commit || ''));
				if (ds.license)
					notes.push('license: ' + ds.license);
				if (ds.modified_at)
					notes.push(_('файл изменён: %s').format(ds.modified_at));
				if (ds.download_state === 'failed' && ds.download_error)
					notes.push(_('ошибка загрузки: %s').format(ds.download_error));
				if (ds.limitation)
					notes.push(ds.limitation);
				var action;
				if (ds.system) {
					action = E('td', { 'class': 'td' }, E('span', { 'class': 'cbi-value-description' }, _('системный набор защищён')));
				} else {
					action = E('td', { 'class': 'td' }, []);
					if (ds.source_url) {
						var dl = ds.download_state === 'downloading' ? E('span', { 'class': 'cbi-value-description' }, _('Загрузка…'))
							: E('button', { 'class': 'btn cbi-button cbi-button-action', 'click': function() { downloadGeoDataset(ds); } }, ds.download_state === 'failed' ? _('Повторить загрузку') : _('Скачать'));
						action.appendChild(dl);
						action.appendChild(E('span', {}, ' '));
					}
					action.appendChild(E('button', { 'class': 'btn cbi-button cbi-button-remove', 'click': function() { deleteGeoDataset(ds); } }, _('Удалить')));
				}
				table.appendChild(E('tr', { 'class': 'tr' }, [
					cell(ds.name + ' (' + ds.id + ')'),
					cell(ds.kind),
					cell(origin),
					cell(avail + (ds.size ? ', ' + String(ds.size) + ' B' : '')),
					cell(catText),
					cell(source + ' — ' + upd),
					cell(notes.join(' | ')),
					action
				]));
			});
			geoListHost.appendChild(table);
		}

		function renderGeoCategories() {
			clearNode(geoCatHost);
			if (!geodataResult.ok)
				return;
			var q = (geoCatSearch.value || '').trim().toLowerCase();
			var count = 0;
			datasets.forEach(function(ds) {
				(ds.categories || []).forEach(function(cat) {
					if (q && cat.toLowerCase().indexOf(q) < 0 && (ds.name || '').toLowerCase().indexOf(q) < 0)
						return;
					count++;
					geoCatHost.appendChild(E('div', { 'class': 'geodata-category' },
						ds.kind + ' / ' + ds.name + ': ' + cat + (ds.available ? '' : ' — ' + _('файл не импортирован'))));
				});
			});
			if (!count)
				geoCatHost.appendChild(E('p', { 'class': 'cbi-section-descr' }, _('Категории не найдены.')));
		}

		geoSearch.addEventListener('input', renderGeoDatasets);
		geoSearch.addEventListener('change', renderGeoDatasets);
		geoCatSearch.addEventListener('input', renderGeoCategories);
		geoCatSearch.addEventListener('change', renderGeoCategories);

		function registerGeoURL() {
			var url = geoURL.value.trim();
			var name = geoName.value.trim();
			if (!url || !name) {
				ui.addNotification(null, E('p', {}, _('Укажите название набора и HTTPS URL источника.')), 'warning');
				return;
			}
			checked(callGeoRegister(geoID.value.trim(), name, geoKind.value, geoSourceName.value.trim(), url)).then(function() {
				ui.addNotification(null, E('p', {}, _('URL GeoData зарегистрирован как метаданные. Автоматической загрузки нет; нажмите «Скачать» для установки .dat в общую библиотеку.')), 'info');
				window.setTimeout(function() { window.location.reload(); }, 600);
			}).catch(notifyError);
		}

		function bytesToBase64(bytes) {
			var binary = '';
			var step = 0x8000;
			for (var i = 0; i < bytes.length; i += step)
				binary += String.fromCharCode.apply(null, bytes.subarray(i, Math.min(i + step, bytes.length)));
			if (typeof btoa === 'function')
				return btoa(binary);
			return window.btoa(binary);
		}

		function importGeoFile() {
			var file = geoFileInput.files && geoFileInput.files[0];
			if (!file) {
				ui.addNotification(null, E('p', {}, _('Выберите локальный .dat или .dat.gz файл.')), 'warning');
				return;
			}
			if (typeof FileReader !== 'function') {
				ui.addNotification(null, E('p', {}, _('Чтение файла недоступно в этом браузере.')), 'danger');
				return;
			}
			var reader = new FileReader();
			reader.onerror = function() {
				notifyError(new Error(_('Не удалось прочитать выбранный файл.')));
			};
			reader.onload = function() {
				var bytes = new Uint8Array(reader.result);
				var name = geoFileName.value.trim() || file.name;
				checked(callGeoUploadBegin(geoFileKind.value, name, geoFileDataset.value.trim(), file.name, bytes.length)).then(function(sess) {
					var uploadID = sess.upload_id;
					var chunkSize = sess.max_chunk_bytes || 262144;
					function sendChunk(offset) {
						if (offset >= bytes.length)
							return checked(callGeoUploadFinish(uploadID));
						var end = Math.min(offset + chunkSize, bytes.length);
						return checked(callGeoUploadChunk(uploadID, offset, bytesToBase64(bytes.subarray(offset, end)))).then(function() {
							return sendChunk(end);
						});
					}
					return sendChunk(0).catch(function(err) {
						checked(callGeoUploadCancel(uploadID)).catch(function() {});
						throw err;
					});
				}).then(function() {
					ui.addNotification(null, E('p', {}, _('Локальный набор GeoData импортирован.')), 'info');
					window.setTimeout(function() { window.location.reload(); }, 600);
				}).catch(notifyError);
			};
			reader.readAsArrayBuffer(file);
		}

		var addRule = E('button', { 'class': 'btn cbi-button', 'click': function() {
			draft.rules.push(cloneRule({ 'id': nextRuleID(draft.rules), 'action': 'proxy' }));
			renderRules();
			refreshJSON();
		} }, _('Добавить правило'));

		var editorSection = E('div', { 'class': 'cbi-section' }, [
			E('h3', {}, _('Редактор профиля')),
			E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Название')), nameInput ]),
			E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Режим маршрутизации')), modeSelect ]),
			E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Действие по умолчанию')), defaultSelect ]),
			E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Domain strategy')), strategySelect ]),
			E('p', { 'class': 'cbi-section-descr' },
				_('Domain strategy передаётся в Xray без замены: AsIs, IPIfNonMatch или IPOnDemand. BLOCK компилируется в blackhole.')),
			E('h4', {}, _('Упорядоченные правила')),
			rulesHost,
			E('p', {}, [ addRule ]),
			jsonView,
			E('div', { 'class': 'cbi-page-actions' }, [
				E('button', { 'class': 'btn cbi-button cbi-button-save', 'click': save }, _('Сохранить')),
				' ',
				E('button', { 'class': 'btn cbi-button', 'click': resetForm }, _('Новый профиль'))
			])
		]);

		var happSection = E('div', { 'class': 'cbi-section' }, [
			E('h3', {}, _('Импорт HAPP / JSON (RoscomVPN DEFAULT.JSON)')),
			E('p', { 'class': 'cbi-section-descr' },
				_('Вставьте ссылку happ://routing/onadd/... или сырой JSON провайдера (RoscomVPN DEFAULT.JSON). Оба формата приводятся к одной нормализованной модели профиля; предпросмотр выполняется до сохранения. Импорт сохраняет порядок правил, RouteOrder, DomainStrategy и URL GeoData, регистрирует источники только после явного подтверждения и показывает неподдерживаемые/отложенные поля. DNS, DnsHosts и FakeDNS отложены до Phase 7; UseChunkFiles не поддерживается. Автоматической загрузки GeoData нет.')),
			happLinkArea,
			E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Порядок групп RouteOrder')), happOrderSelect ]),
			E('label', { 'class': 'cbi-value-title' }, [ happConfirm, ' ', _('Подтверждаю регистрацию GeoData URL из импорта (без автоматической загрузки)') ]),
			E('p', {}, [
				E('button', { 'class': 'btn cbi-button', 'click': happPreview }, _('Предпросмотр импорта')),
				' ',
				E('button', { 'class': 'btn cbi-button cbi-button-save', 'click': happImport }, _('Импортировать профиль'))
			]),
			happReportHost
		]);

		var geoInfo = [];
		if (geodataResult.ok) {
			var upstream = geo.upstream || {};
			var updater = geo.updater || {};
			geoInfo.push(E('p', { 'class': 'cbi-section-descr' },
				_('Общий набор данных для всех профилей. Поставка: %s, release %s, commit %s.').format(
					upstream.repository || '—', upstream.release || '—', upstream.commit || '—')));
			geoInfo.push(E('p', { 'class': 'cbi-section-descr' },
				_('Нативное обновление Xray: cron %s, outbound %s. Обновление выполняет только Xray Core по своему расписанию; немедленного запуска, прогресса и статуса обновления нет.').format(
					updater.cron || '—', updater.outbound || '—')));
			(updater.limitations || []).forEach(function(line) {
				geoInfo.push(E('p', { 'class': 'cbi-section-descr' }, line));
			});
			if ((geo.notices || []).length)
				geoInfo.push(E('p', { 'class': 'cbi-section-descr' }, _('Уведомления и лицензии: %s').format((geo.notices || []).join(', '))));
		} else {
			geoInfo.push(E('p', { 'class': 'alert-message warning' },
				_('Библиотека GeoData недоступна: %s').format(errorText(geodataResult.error))));
		}

		var geoSection = E('div', { 'class': 'cbi-section' }, [
			E('h3', {}, _('Библиотека GeoData')),
			E('p', { 'class': 'cbi-section-descr' },
				_('Наборы принадлежат общей библиотеке, а не отдельному профилю. URL-источник регистрируется как метаданные; загрузка выполняется только явной кнопкой «Скачать» непосредственно на роутер, с проверкой формата и атомарной публикацией в общую библиотеку. Импорт, предпросмотр и Apply ничего не скачивают. Системные и используемые наборы удалить нельзя.'))
		].concat(geoInfo).concat([
			E('h4', {}, _('Доступные наборы')),
			geoSearch,
			geoListHost,
			E('h4', {}, _('Категории GeoIP/GeoSite')),
			geoCatSearch,
			geoCatHost,
			E('h4', {}, _('Регистрация URL источника')),
			E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Тип')), geoKind ]),
			E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('ID набора')), geoID ]),
			E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Название')), geoName ]),
			E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Название источника')), geoSourceName ]),
			E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, 'HTTPS URL'), geoURL ]),
			E('p', {}, [ E('button', { 'class': 'btn cbi-button', 'click': registerGeoURL }, _('Зарегистрировать URL')) ]),
			E('h4', {}, _('Импорт локального .dat / .dat.gz')),
			E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Тип')), geoFileKind ]),
			E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Название')), geoFileName ]),
			E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('ID существующего набора')), geoFileDataset ]),
			E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Файл')), geoFileInput ]),
			E('p', {}, [ E('button', { 'class': 'btn cbi-button cbi-button-save', 'click': importGeoFile }, _('Импортировать .dat')) ])
		]));

		applyModelToVisual();
		renderGeoDatasets();
		renderGeoCategories();

		return E('div', { 'class': 'cbi-map' }, [
			E('h2', {}, _('VPN Manager: профили')),
			E('p', { 'class': 'cbi-section-descr' },
				_('Профиль задаёт режим маршрутизации и упорядоченные правила. Один Xray Routing Profile активен одновременно; серверы выбираются через Xray Balancer и Observatory.')),
			E('p', { 'class': 'cbi-section-descr' },
				_('Правила проверяются сверху вниз до первого совпадения. Условия разных типов объединяются по AND, значения одного типа — по OR. Тип BLOCK компилируется в blackhole, а PROXY при сбое не переключается на DIRECT (fail-closed).')),
			E('p', { 'class': 'cbi-section-descr' },
				_('Начальные наборы GeoIP и GeoSite из XTLS/Xray-rules-dat поставляются в пакете и доступны общей библиотеке сразу после установки.')),
			E('div', { 'class': 'cbi-section' }, [ applicationNote ]),
			E('div', { 'class': 'cbi-section' }, [
				E('h3', {}, _('Сохранённые профили')),
				E('table', { 'class': 'table' }, [
					E('tr', { 'class': 'tr' }, [
						E('th', { 'class': 'th' }, _('Название')),
						E('th', { 'class': 'th' }, _('Режим')),
						E('th', { 'class': 'th' }, _('Domain strategy')),
						E('th', { 'class': 'th' }, _('Правила')),
						E('th', { 'class': 'th' }, _('Ревизия')),
						E('th', { 'class': 'th' }, _('Состояние')),
						E('th', { 'class': 'th' }, _('Активность')),
						E('th', { 'class': 'th' }, '')
					])
				].concat(rows))
			]),
			editorSection,
			happSection,
			geoSection,
			E('div', { 'class': 'cbi-section' }, [
				E('h3', {}, _('Серверы и профили')),
				E('p', { 'class': 'cbi-section-descr' },
					_('Назначение сохранено для совместимости и используется при явном выборе профиля сервера. Активный профиль применяется ко всем совместимым серверам; ограниченный провайдером профиль доступен только ограниченным серверам.')),
				serversResult.ok
					? E('table', { 'class': 'table' }, [
						E('tr', { 'class': 'tr' }, [
							E('th', { 'class': 'th' }, _('Сервер')),
							E('th', { 'class': 'th' }, _('Адрес')),
							E('th', { 'class': 'th' }, _('Назначенный профиль')),
							E('th', { 'class': 'th' }, _('Профиль')),
							E('th', { 'class': 'th' }, '')
						])
					].concat(assignRows).concat(staleRows))
					: E('p', { 'class': 'alert-message warning' },
						_('Не удалось загрузить серверы: %s. Назначения недоступны.').format(errorText(serversResult.error)))
			])
		]);
	},

	handleSaveApply: null,
	handleSave: null,
	handleReset: null
});
