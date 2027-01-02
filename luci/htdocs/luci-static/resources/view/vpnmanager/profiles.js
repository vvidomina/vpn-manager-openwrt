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
var callPreviewXray = rpc.declare({
	object: 'vpnmanager.profiles',
	method: 'preview',
	params: [ 'profile' ]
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

function previewErrorKind(err) {
	var text = errorText(err).toLowerCase();
	var code = (err && err.code) || '';
	if (code === 'VM_ERR_FORBIDDEN')
		return _('Доступ запрещён');
	if (text.indexOf('geodata unavailable') >= 0 || text.indexOf('geo asset unavailable') >= 0 ||
		text.indexOf('dataset does not exist') >= 0)
		return _('GeoData недоступна');
	if (text.indexOf('xray binary is unavailable') >= 0)
		return _('Двоичный файл Xray недоступен');
	if (text.indexOf('version mismatch') >= 0)
		return _('Неверная версия Xray (требуется v26.11.9)');
	if (text.indexOf('run -test rejected') >= 0)
		return _('Xray отклонил конфигурацию');
	if (code === 'VM_ERR_VALIDATION' || code === 'VM_ERR_INVALID_ARGUMENT')
		return _('Неверный профиль или правило');
	return _('Внутренняя ошибка API');
}

function previewValidationText(err) {
	var text = errorText(err).toLowerCase();
	var code = (err && err.code) || '';
	if (code === 'VM_ERR_FORBIDDEN')
		return _('Доступ запрещён. Проверка Xray не выполнялась. Внесённые изменения сохранены в редакторе.');
	if (text.indexOf('run -test rejected') >= 0)
		return _('Проверка Xray не пройдена. Внесённые изменения сохранены в редакторе.');
	if (text.indexOf('xray.validate') >= 0 || text.indexOf('xray.version') >= 0)
		return _('Проверка Xray не выполнена. Внесённые изменения сохранены в редакторе.');
	if (code === 'VM_ERR_VALIDATION' || code === 'VM_ERR_INVALID_ARGUMENT')
		return _('Профиль или правило не прошли проверку. Проверка Xray не выполнялась. Внесённые изменения сохранены в редакторе.');
	return _('Проверка Xray не выполнена. Внесённые изменения сохранены в редакторе.');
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
	return (list || []).join(', ');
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

var VPM_STYLES = [
	'.vpm-app{max-width:1180px;}',
	'.vpm-app .vpm-hero{padding:18px 20px;margin-bottom:14px;border:1px solid rgba(128,128,128,.28);border-radius:10px;background:linear-gradient(135deg,rgba(52,101,164,.12),rgba(52,101,164,.02));}',
	'.vpm-app .vpm-hero h2{margin:0 0 6px;font-size:1.45em;}',
	'.vpm-app .vpm-lead{margin:0;max-width:80ch;line-height:1.45;opacity:.9;}',
	'.vpm-app .vpm-tabs{display:flex;flex-wrap:wrap;gap:8px;margin:0 0 16px;padding:6px;border:1px solid rgba(128,128,128,.25);border-radius:10px;background:rgba(128,128,128,.06);}',
	'.vpm-app .vpm-tab{flex:1 1 auto;min-width:130px;justify-content:center;border-radius:7px;}',
	'.vpm-app .vpm-tab.active{font-weight:600;box-shadow:inset 0 0 0 1px rgba(52,101,164,.55);}',
	'.vpm-app .vpm-panel{border:1px solid rgba(128,128,128,.24);border-radius:10px;padding:18px 20px;margin-bottom:16px;background:rgba(128,128,128,.035);}',
	'.vpm-app .vpm-panel[hidden]{display:none;}',
	'.vpm-app .vpm-panel h3{margin-top:0;}',
	'.vpm-app .vpm-toolbar{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:12px;margin:0 0 14px;padding:10px 12px;border:1px solid rgba(128,128,128,.2);border-radius:8px;background:rgba(128,128,128,.05);}',
	'.vpm-app .vpm-toolbar-note{font-size:.92em;opacity:.8;}',
	'.vpm-app .vpm-toolbar-actions{display:flex;flex-wrap:wrap;gap:8px;}',
	'.vpm-app .vpm-card{border:1px solid rgba(128,128,128,.24);border-radius:9px;padding:14px 16px;margin:12px 0;background:rgba(128,128,128,.035);}',
	'.vpm-app .vpm-card h4{margin:0 0 8px;}',
	'.vpm-app .vpm-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(230px,1fr));gap:12px 16px;}',
	'.vpm-app .vpm-field{display:flex;flex-direction:column;gap:4px;}',
	'.vpm-app .vpm-field>span{font-weight:600;font-size:.93em;}',
	'.vpm-app .vpm-field .cbi-input-text,.vpm-app .vpm-field .cbi-input-select{width:100%;box-sizing:border-box;}',
	'.vpm-app .vpm-hint{margin:0;font-size:.86em;opacity:.78;line-height:1.35;}',
	'.vpm-app .vpm-rules{display:flex;flex-direction:column;gap:12px;}',
	'.vpm-app .vpm-rule{border:1px solid rgba(128,128,128,.3);border-left:4px solid rgba(52,101,164,.65);border-radius:9px;padding:12px 14px;background:rgba(128,128,128,.04);}',
	'.vpm-app .vpm-rule.vpm-action-direct{border-left-color:#2e7d32;}',
	'.vpm-app .vpm-rule.vpm-action-proxy{border-left-color:#2f6fb3;}',
	'.vpm-app .vpm-rule.vpm-action-block{border-left-color:#b33a3a;}',
	'.vpm-app .vpm-rule-head{display:flex;flex-wrap:wrap;align-items:flex-start;justify-content:space-between;gap:10px;margin-bottom:8px;}',
	'.vpm-app .vpm-rule-title{display:flex;flex-wrap:wrap;align-items:center;gap:8px;}',
	'.vpm-app .vpm-rule-order{display:inline-flex;align-items:center;justify-content:center;min-width:26px;height:26px;padding:0 6px;border-radius:999px;font-weight:700;background:rgba(52,101,164,.16);}',
	'.vpm-app .vpm-rule-summary{margin:0 0 10px;padding:8px 10px;border-radius:7px;background:rgba(128,128,128,.09);line-height:1.4;}',
	'.vpm-app .vpm-rule-actions{display:flex;flex-wrap:wrap;gap:6px;}',
	'.vpm-app .vpm-details{margin:12px 0;border:1px solid rgba(128,128,128,.22);border-radius:8px;padding:8px 12px;background:rgba(128,128,128,.025);}',
	'.vpm-app .vpm-details>summary{cursor:pointer;font-weight:600;padding:2px 0;}',
	'.vpm-app .vpm-details[open]>summary{margin-bottom:8px;}',
	'.vpm-app .vpm-details pre{margin:8px 0 0;padding:10px;border-radius:6px;background:rgba(0,0,0,.06);font-size:.86em;line-height:1.4;overflow:auto;}',
	'.vpm-app .vpm-happ-block{margin:12px 0;padding:12px 14px;border:1px solid rgba(128,128,128,.25);border-radius:8px;}',
	'.vpm-app .vpm-happ-block h4{margin:0 0 6px;}',
	'.vpm-app .vpm-happ-block ul{margin:6px 0 0 1.2em;padding:0;line-height:1.45;}',
	'.vpm-app .vpm-happ-imported{border-left:4px solid #2e7d32;}',
	'.vpm-app .vpm-happ-deferred{border-left:4px solid #b7791f;}',
	'.vpm-app .vpm-happ-unsupported{border-left:4px solid #b33a3a;}',
	'.vpm-app .vpm-happ-attention{border-left:4px solid #8a6d3b;}',
	'.vpm-app .vpm-overview-meta{display:flex;flex-wrap:wrap;gap:8px 16px;margin:8px 0 14px;font-size:.92em;opacity:.88;}',
	'.vpm-app .vpm-pill{display:inline-block;padding:2px 8px;border-radius:999px;border:1px solid rgba(128,128,128,.35);font-size:.86em;}',
	'@media (max-width:700px){.vpm-app .vpm-panel{padding:12px}.vpm-app .vpm-tab{min-width:auto}}'
].join('\n');

function detailsBlock(title, children, attrs) {
	var a = {};
	if (attrs)
		Object.keys(attrs).forEach(function(k) { a[k] = attrs[k]; });
	a['class'] = 'vpm-details' + (a['class'] ? ' ' + a['class'] : '');
	return E('details', a, [ E('summary', {}, title) ].concat(children || []));
}

function cardBlock(title, description, children) {
	var items = [ E('h4', {}, title) ];
	if (description)
		items.push(E('p', { 'class': 'vpm-hint' }, description));
	return E('div', { 'class': 'vpm-card' }, items.concat(children || []));
}

function actionLabel(action) {
	switch (action) {
	case 'direct': return _('Напрямую');
	case 'proxy': return _('Через VPN');
	case 'block': return _('Блокировать');
	default: return action || '—';
	}
}

function actionOptionLabel(action) {
	switch (action) {
	case 'direct': return _('Напрямую (DIRECT)');
	case 'proxy': return _('Через VPN (PROXY)');
	case 'block': return _('Блокировать (BLOCK)');
	default: return action || '—';
	}
}

function actionHelp(action) {
	switch (action) {
	case 'direct': return _('Трафик идёт напрямую, без VPN.');
	case 'proxy': return _('Трафик идёт через выбранный VPN-сервер. При его сбое трафик не уходит в DIRECT.');
	case 'block': return _('Трафик блокируется.');
	default: return '';
	}
}

function modeLabel(mode) {
	switch (mode) {
	case 'global_proxy': return _('Весь трафик через VPN');
	case 'global_direct': return _('Весь трафик напрямую');
	case 'selective': return _('Только по правилам');
	default: return mode || '—';
	}
}

function modeHelp(mode) {
	switch (mode) {
	case 'global_proxy': return _('Все подключения направляются через VPN; правила не используются.');
	case 'global_direct': return _('Все подключения идут напрямую; правила не используются.');
	case 'selective': return _('Сначала проверяются правила сверху вниз. Если ни одно не совпало, применяется действие по умолчанию.');
	default: return '';
	}
}

function strategyLabel(value) {
	switch (value) {
	case 'AsIs': return _('Не определять IP по домену (AsIs)');
	case 'IPIfNonMatch': return _('Определять IP, если правило не совпало (IPIfNonMatch)');
	case 'IPOnDemand': return _('Определять IP по требованию (IPOnDemand)');
	default: return value || '—';
	}
}

function strategyHelp(value) {
	switch (value) {
	case 'AsIs': return _('IP-условия проверяются только для подключений, где адрес уже известен.');
	case 'IPIfNonMatch': return _('Если ни одно правило не совпало, Xray определяет IP домена и проверяет IP-условия ещё раз.');
	case 'IPOnDemand': return _('Xray определяет IP домена только тогда, когда доходит до IP-условия.');
	default: return '';
	}
}

function happFieldLabel(field) {
	var key = String(field || '').toLowerCase().replace(/[^a-z0-9]/g, '');
	var map = {
		name: _('Название профиля'), routeorder: _('Порядок групп правил'), ruleorder: _('Порядок правил'),
		domainstrategy: _('Определение IP по домену'), dns: _('DNS'), dnshosts: _('Локальные DNS-имена'),
		fakedns: _('FakeDNS'), usechunkfiles: _('Файлы по частям (UseChunkFiles)'),
		rules: _('Правила маршрутизации'), outbounds: _('Серверы и подключения'),
		url: _('URL источника GeoData'), urls: _('URL источников GeoData'),
		geodata: _('Ссылки GeoData'), geosite: _('GeoSite'), geoip: _('GeoIP'),
		defaultaction: _('Действие по умолчанию'), version: _('Версия формата'), provider: _('Провайдер')
	};
	return map[key] || _('Поле «%s»').format(String(field || ''));
}

function happFieldConsequence(field, category) {
	var key = String(field || '').toLowerCase().replace(/[^a-z0-9]/g, '');
	if (category === 'deferred_phase7') {
		if (key === 'fakedns')
			return _('Распознан, но в текущей версии не применяется: правила будут работать без FakeDNS.');
		if (key === 'dns')
			return _('DNS-настройки из импорта не применяются: используется DNS роутера.');
		if (key === 'dnshosts')
			return _('Локальные DNS-имена не переносятся в профиль.');
		return _('Распознано, но в текущей версии не применяется и в профиль не переносится.');
	}
	switch (category) {
	case 'imported': return _('Будет перенесено в профиль.');
	case 'metadata': return _('Сохраняется как справочные данные импорта.');
	case 'source': return _('Источник GeoData сохраняется как метаданные; файл автоматически не скачивается.');
	case 'unsupported': return _('Не поддерживается и не сохраняется в профиле.');
	case 'attention': return _('Требует проверки перед подтверждением импорта.');
	default: return '';
	}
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
		var ruleSummaries = [];
		var rulesError = E('p', { 'class': 'alert-message danger', 'id': 'vpnmanager-rules-error', 'style': { 'display': 'none' } });
		var rulesHost = E('div', { 'class': 'routing-rules vpm-rules', 'id': 'vpnmanager-rules' });
		var jsonArea = E('textarea', { 'class': 'cbi-input-textarea', 'id': 'vpnmanager-profile-json', 'rows': '18', 'spellcheck': 'false' });
		var jsonError = E('p', { 'class': 'alert-message danger', 'style': { 'display': 'none' } });
		var jsonErrorText = '';
		var editorTitle = E('h3', { 'id': 'vpnmanager-editor-title' }, _('Новый профиль'));
		var jsonView = E('div', { 'class': 'vpm-json-view' }, [
			E('p', { 'class': 'vpm-hint' },
				_('JSON и визуальный редактор изменяют одну модель. Неизвестные поля и несовместимые типы отклоняются при сохранении.')),
			jsonArea,
			jsonError
		]);
		var jsonDetails = detailsBlock(_('JSON профиля (для технических специалистов)'), [ jsonView ], { 'id': 'vpm-builder-json' });

		function setJSONError(message) {
			jsonErrorText = message || '';
			jsonError.style.display = message ? '' : 'none';
			jsonError.textContent = message || '';
		}

		function setRulesError(message) {
			rulesError.style.display = message ? '' : 'none';
			rulesError.textContent = message || '';
		}

		function refreshRuleSummaries() {
			(draft.rules || []).forEach(function(rule, idx) {
				if (ruleSummaries[idx])
					ruleSummaries[idx].textContent = ruleSummaryText(rule, idx);
			});
		}

		function refreshJSON() {
			jsonArea.value = JSON.stringify(draft, null, 2);
			refreshRuleSummaries();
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

		function ruleSummaryText(rule, idx) {
			var parts = [];
			if (rule.exact_domains && rule.exact_domains.length)
				parts.push(_('точные сайты: %s').format(joinValues(rule.exact_domains)));
			if (rule.domain_suffixes && rule.domain_suffixes.length)
				parts.push(_('сайты и поддомены: %s').format(joinValues(rule.domain_suffixes)));
			if (rule.ips && rule.ips.length)
				parts.push(_('IP-адреса и подсети: %s').format(joinValues(rule.ips)));
			if (rule.geoip && rule.geoip.category) {
				var gip = findDataset(rule.geoip.dataset_id);
				parts.push(_('GeoIP: %s%s').format(rule.geoip.category, gip ? ' (' + gip.name + ')' : ''));
			}
			if (rule.geosite && rule.geosite.category) {
				var gsite = findDataset(rule.geosite.dataset_id);
				parts.push(_('GeoSite: %s%s').format(rule.geosite.category, gsite ? ' (' + gsite.name + ')' : ''));
			}
			if (rule.ports && rule.ports.length)
				parts.push(_('порты: %s').format(portsText(rule.ports)));
			var conditions = parts.length ? parts.join('; ') : _('условия пока не выбраны');
			return _('Правило %s: %s → %s (%s).').format(String(idx + 1), conditions,
				actionLabel(rule.action), String(rule.action || 'proxy').toUpperCase());
		}

		function valueInput(label, text, handler, field, hint, placeholder) {
			var attrs = { 'class': 'cbi-input-text', 'data-field': field || '', 'type': 'text', 'value': text || '' };
			if (placeholder)
				attrs.placeholder = placeholder;
			var input = E('input', attrs);
			function run() { handler(input.value); }
			input.addEventListener('change', run);
			input.addEventListener('input', run);
			var items = [ E('span', {}, label), input ];
			if (hint)
				items.push(E('span', { 'class': 'vpm-hint' }, hint));
			return E('label', { 'class': 'vpm-field routing-field' }, items);
		}

		function ruleRow(rule, idx) {
			var actionSelect = E('select', { 'class': 'cbi-input-select', 'data-rule-action': 'action' });
			setSelectOptions(actionSelect, [ actionOptionLabel('direct'), actionOptionLabel('proxy'), actionOptionLabel('block') ],
				[ 'direct', 'proxy', 'block' ], rule.action || 'proxy');
			var summaryNode = E('p', { 'class': 'vpm-rule-summary' }, ruleSummaryText(rule, idx));
			ruleSummaries[idx] = summaryNode;
			var actionHelpNode = E('p', { 'class': 'vpm-hint vpm-action-help' }, actionHelp(rule.action || 'proxy'));
			var card = E('div', { 'class': 'vpm-rule routing-rule vpm-action-' + (rule.action || 'proxy'), 'data-rule-id': rule.id || '' });
			actionSelect.addEventListener('change', function() {
				rule.action = actionSelect.value;
				card.setAttribute('class', 'vpm-rule routing-rule vpm-action-' + (rule.action || 'proxy'));
				actionHelpNode.textContent = actionHelp(rule.action);
				setRulesError('');
				refreshJSON();
			});
			var exactInput = valueInput(_('Точные сайты'), joinValues(rule.exact_domains), function(value) {
				var v = splitValues(value);
				if (v.length) rule.exact_domains = v; else delete rule.exact_domains;
				setRulesError('');
				refreshJSON();
			}, 'exact_domains', _('Один адрес сайта, например: video.example'), 'video.example, stream.example');
			var suffixInput = valueInput(_('Сайты и поддомены'), joinValues(rule.domain_suffixes), function(value) {
				var v = splitValues(value);
				if (v.length) rule.domain_suffixes = v; else delete rule.domain_suffixes;
				setRulesError('');
				refreshJSON();
			}, 'domain_suffixes', _('example.com совпадает с сайтом и всеми его поддоменами'), 'example.com');
			var ipInput = valueInput(_('IP-адреса и подсети'), joinValues(rule.ips), function(value) {
				var v = splitValues(value);
				if (v.length) rule.ips = v; else delete rule.ips;
				setRulesError('');
				refreshJSON();
			}, 'ips', _('IPv4 или CIDR, например: 198.51.100.0/24'), '198.51.100.0/24');
			var portsInput = valueInput(_('Порты'), portsText(rule.ports), function(value) {
				try {
					var p = parsePorts(value);
					if (p.length) rule.ports = p; else delete rule.ports;
					setRulesError('');
					setJSONError('');
					refreshJSON();
				} catch (err) {
					setRulesError(errorText(err));
				}
			}, 'ports', _('Через запятую: 80, 443, 8443-8444'), '80, 443, 8443-8444');
			var moveUp = E('button', { 'class': 'btn cbi-button', 'type': 'button', 'disabled': idx === 0 ? 'disabled' : null,
				'click': function() {
					if (idx <= 0) return;
					var tmp = draft.rules[idx - 1];
					draft.rules[idx - 1] = draft.rules[idx];
					draft.rules[idx] = tmp;
					renderRules();
					refreshJSON();
				} }, _('Выше'));
			var moveDown = E('button', { 'class': 'btn cbi-button', 'type': 'button', 'disabled': idx === draft.rules.length - 1 ? 'disabled' : null,
				'click': function() {
					if (idx >= draft.rules.length - 1) return;
					var tmp = draft.rules[idx + 1];
					draft.rules[idx + 1] = draft.rules[idx];
					draft.rules[idx] = tmp;
					renderRules();
					refreshJSON();
				} }, _('Ниже'));
			var removeRule = E('button', { 'class': 'btn cbi-button cbi-button-remove', 'type': 'button',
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
			var geoIPField = E('div', { 'class': 'vpm-field routing-field' }, [
				E('span', {}, _('GeoIP (страны и сети)')), geoEditor(rule, 'geoip', 'geoip'),
				E('span', { 'class': 'vpm-hint' }, _('Категория GeoIP из общей библиотеки'))
			]);
			var geoSiteField = E('div', { 'class': 'vpm-field routing-field' }, [
				E('span', {}, _('GeoSite (сайты и сервисы)')), geoEditor(rule, 'geosite', 'geosite'),
				E('span', { 'class': 'vpm-hint' }, _('Категория GeoSite из общей библиотеки'))
			]);
			card.appendChild(E('div', { 'class': 'vpm-rule-head' }, [
				E('div', { 'class': 'vpm-rule-title' }, [
					E('span', { 'class': 'vpm-rule-order' }, String(idx + 1)),
					E('strong', {}, _('Правило %s').format(String(idx + 1))),
					actionSelect
				]),
				E('div', { 'class': 'vpm-rule-actions' }, [ moveUp, moveDown, removeRule ])
			]));
			card.appendChild(summaryNode);
			card.appendChild(actionHelpNode);
			card.appendChild(E('div', { 'class': 'vpm-grid routing-rule-grid' }, [
				exactInput, suffixInput, ipInput, portsInput, geoIPField, geoSiteField
			]));
			card.appendChild(E('p', { 'class': 'vpm-hint' },
				_('Условия разных типов объединяются по AND (должны совпасть все выбранные типы), значения одного типа — по OR. Правила проверяются сверху вниз до первого совпадения.')));
			card.appendChild(detailsBlock(_('Технические детали правила'), [
				E('label', { 'class': 'vpm-field routing-field' }, [
					E('span', {}, _('ID правила (технический идентификатор)')), idInput
				])
			], { 'class': 'vpm-rule-tech' }));
			return card;
		}

		function renderRules() {
			clearNode(rulesHost);
			ruleSummaries = [];
			if (!draft.rules.length) {
				rulesHost.appendChild(E('p', { 'class': 'vpm-hint' }, _('Правил нет; действует действие по умолчанию.')));
				return;
			}
			draft.rules.forEach(function(rule, idx) {
				rulesHost.appendChild(ruleRow(rule, idx));
			});
		}

		var nameInput = E('input', { 'class': 'cbi-input-text', 'id': 'vpnmanager-profile-name', 'type': 'text', 'placeholder': _('Например: Домашний или Рабочий') });
		var modeSelect = E('select', { 'class': 'cbi-input-select', 'id': 'vpnmanager-profile-mode' });
		setSelectOptions(modeSelect, [ modeLabel('global_proxy'), modeLabel('global_direct'), modeLabel('selective') ],
			[ 'global_proxy', 'global_direct', 'selective' ], 'global_proxy');
		var modeHelpNode = E('p', { 'class': 'vpm-hint' }, modeHelp('global_proxy'));
		var defaultSelect = E('select', { 'class': 'cbi-input-select', 'id': 'vpnmanager-profile-default' });
		setSelectOptions(defaultSelect, [ actionOptionLabel('proxy'), actionOptionLabel('direct') ], [ 'proxy', 'direct' ], 'proxy');
		var strategySelect = E('select', { 'class': 'cbi-input-select', 'id': 'vpnmanager-profile-strategy' });
		setSelectOptions(strategySelect, [ strategyLabel('AsIs'), strategyLabel('IPIfNonMatch'), strategyLabel('IPOnDemand') ],
			[ 'AsIs', 'IPIfNonMatch', 'IPOnDemand' ], 'IPIfNonMatch');
		var strategyHelpNode = E('p', { 'class': 'vpm-hint' }, strategyHelp('IPIfNonMatch'));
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
			modeHelpNode.textContent = modeHelp(draft.mode);
			strategyHelpNode.textContent = strategyHelp(draft.domain_strategy);
			refreshJSON();
		}
		nameInput.addEventListener('input', readVisualProfile);
		nameInput.addEventListener('change', readVisualProfile);
		modeSelect.addEventListener('change', function() {
			readVisualProfile();
		});
		defaultSelect.addEventListener('change', function() {
			draft.default_action = defaultSelect.value;
			refreshJSON();
		});
		strategySelect.addEventListener('change', function() {
			draft.domain_strategy = strategySelect.value;
			strategyHelpNode.textContent = strategyHelp(draft.domain_strategy);
			refreshJSON();
		});

		function applyModelToVisual() {
			nameInput.value = draft.name || '';
			modeSelect.value = draft.mode || 'global_proxy';
			defaultSelect.value = draft.default_action || (draft.mode === 'global_direct' ? 'direct' : 'proxy');
			strategySelect.value = draft.domain_strategy || 'IPIfNonMatch';
			modeHelpNode.textContent = modeHelp(draft.mode);
			strategyHelpNode.textContent = strategyHelp(draft.domain_strategy);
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
			setRulesError('');
			editorTitle.textContent = _('Редактирование профиля: %s').format(profile.name || '');
			applyModelToVisual();
			showPanel('builder');
			if (window.scrollTo) window.scrollTo(0, 0);
		}

		function resetForm() {
			editing = null;
			draft = cloneModel({
				name: '', mode: 'global_proxy', default_action: 'proxy',
				domain_strategy: 'IPIfNonMatch', rules: []
			});
			setJSONError('');
			setRulesError('');
			editorTitle.textContent = _('Новый профиль');
			applyModelToVisual();
			showPanel('builder');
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
			if (!window.confirm(_('Изменения политики могут прервать установленные соединения: применение профиля маршрутизации перезапускает Xray с новой конфигурацией. Новые соединения после успешного применения используют новую политику. Текущая конфигурация сохраняется до успешной проверки новой конфигурации.')))
				return;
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
			return modeLabel(mode);
		}

		var activeProfileID = profilesData.active_profile_id || '';
		var rows = items.map(function(p) {
			var actions = [];
			if (!p.restricted)
				actions.push(E('button', { 'class': 'btn cbi-button', 'type': 'button', 'click': function() { edit(p); } }, _('Изменить')));
			if (!p.restricted)
				actions.push(E('button', { 'class': 'btn cbi-button cbi-button-apply', 'type': 'button', 'click': function() { apply(p); } }, _('Применить')));
			if (!p.restricted && !p.builtin)
				actions.push(E('button', { 'class': 'btn cbi-button cbi-button-remove', 'type': 'button', 'click': function() { remove(p); } }, _('Удалить')));
			var behavior = modeText(p.mode);
			if (p.mode === 'selective')
				behavior += _(': по умолчанию %s').format(actionLabel(p.default_action));
			return E('tr', { 'class': 'tr' }, [
				cell(p.name),
				cell(behavior),
				cell(_('Правил: %s').format(String((p.rules || []).length))),
				cell(String(p.revision)),
				cell(stateText(p.state)),
				cell(activeProfileID === p.id ? _('активный') : (p.restricted ? _('ограниченный провайдером') : '')),
				E('td', { 'class': 'td vpm-row-actions' }, actions)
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
		var happReportHost = E('div', { 'class': 'cbi-section', 'id': 'vpnmanager-happ-report' });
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
			var fields = report.fields || [];
			var lines = [];
			fields.forEach(function(f) {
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

			happReportHost.appendChild(E('h4', {}, _('Результат импорта HAPP / JSON')));
			if (report.needs_route_order)
				happReportHost.appendChild(E('p', { 'class': 'alert-message warning' }, _('В данных нет понятного RouteOrder: выберите явный порядок групп правил перед импортом.')));
			if (report.needs_url_confirmation)
				happReportHost.appendChild(E('p', { 'class': 'alert-message warning' }, _('GeoData URL требуют явного подтверждения регистрации. Автоматической загрузки нет: файл можно скачать только отдельной кнопкой в разделе GeoData.')));
			if (report.complete === false)
				happReportHost.appendChild(E('p', { 'class': 'alert-message warning' }, _('Импорт неполный: часть настроек не перенесена в профиль. Проверьте разделы «Отложено», «Не поддерживается» и «Требует внимания».')));
			if (pending && pending.length)
				happReportHost.appendChild(E('p', { 'class': 'alert-message warning' }, _('Профиль сохранён, но GeoData не готова к применению: нажмите «Скачать» для набора в разделе GeoData или импортируйте локальный .dat.')));

			function fieldList(list, category) {
				if (!list.length) return null;
				return E('ul', {}, list.map(function(f) {
					var consequence = happFieldConsequence(f.field, f.category || category);
					if ((f.category || category) === 'attention') {
						if (/user order was applied/i.test(String(f.message || '')))
							consequence = _('Порядок групп взят из выбранного вами варианта.');
						else if (String(f.field || '').toLowerCase().indexOf('routeorder') >= 0)
							consequence = _('Порядок групп правил требует явного выбора перед импортом или взят из вашего выбора.');
						else
							consequence = _('Требует проверки перед подтверждением импорта: подробности в технических деталях.');
					}
					return E('li', {}, [
						E('strong', {}, happFieldLabel(f.field)), ' — ',
						consequence || f.message || ''
					]);
				}));
			}

			function appendBlock(css, title, children, emptyText) {
				var body = children.filter(function(x) { return !!x; });
				if (!body.length)
					body.push(E('p', { 'class': 'vpm-hint' }, emptyText));
				happReportHost.appendChild(E('section', { 'class': 'vpm-happ-block ' + css }, [ E('h4', {}, title) ].concat(body)));
			}

			// 1. Imported: fields really represented in the profile, plus import metadata/sources.
			var importedBody = [];
			var importedFields = fields.filter(function(f) { return f.category === 'imported'; });
			var serviceFields = fields.filter(function(f) { return f.category === 'metadata' || f.category === 'source'; });
			if (importedFields.length)
				importedBody.push(fieldList(importedFields, 'imported'));
			if (serviceFields.length) {
				importedBody.push(E('p', { 'class': 'vpm-hint' }, _('Служебные данные импорта:')));
				importedBody.push(fieldList(serviceFields, 'metadata'));
			}
			appendBlock('vpm-happ-imported', _('Будет импортировано'), importedBody,
				_('В профиль не переносится ни одного параметра из перечисленных ниже.'));

			// 2. Deferred: recognized, but not applied by the current implementation.
			var deferredBody = [];
			var deferredFields = fields.filter(function(f) { return f.category === 'deferred_phase7'; });
			if (deferredFields.length)
				deferredBody.push(fieldList(deferredFields, 'deferred_phase7'));
			var deferredNames = report.deferred_phase7 || [];
			if (deferredNames.length) {
				deferredBody.push(E('ul', {}, deferredNames.map(function(item) {
					var key = String(item || '').toLowerCase().replace(/[^a-z0-9]/g, '');
					var label = (key === 'dns' || key === 'dnshosts' || key === 'fakedns') ? happFieldLabel(item) : String(item || '');
					return E('li', {}, [ E('strong', {}, label), ' — ', happFieldConsequence(item, 'deferred_phase7') ]);
				})));
			}
			appendBlock('vpm-happ-deferred', _('Отложено (распознано, но не применяется сейчас)'), deferredBody,
				_('Отложенных параметров нет.'));

			// 3. Unsupported / not preserved: material loss must be visible before confirmation.
			var unsupportedBody = [];
			var unsupportedFields = fields.filter(function(f) { return f.category === 'unsupported'; });
			if (unsupportedFields.length)
				unsupportedBody.push(fieldList(unsupportedFields, 'unsupported'));
			var unsupportedItems = report.unsupported || [];
			if (unsupportedItems.length) {
				unsupportedBody.push(E('ul', {}, unsupportedItems.map(function(item) {
					return E('li', {}, [ E('strong', {}, String(item || '')), ' — ', _('не поддерживается и не сохраняется в профиле.') ]);
				})));
			}
			appendBlock('vpm-happ-unsupported', _('Не поддерживается / не сохраняется'), unsupportedBody,
				_('Неподдерживаемых параметров нет.'));

			// 4. Attention: confirmation requirements, semantic differences and pending GeoData.
			var attentionBody = [];
			var attentionFields = fields.filter(function(f) { return f.category === 'attention'; });
			if (attentionFields.length)
				attentionBody.push(fieldList(attentionFields, 'attention'));
			if ((report.semantic_differences || []).length) {
				attentionBody.push(E('p', { 'class': 'vpm-hint' },
					_('Импортированный профиль будет отличаться от исходных данных в %s пунктах(ах). Подробности — в технических деталях. Источники GeoData сохраняются как метаданные и автоматически не скачиваются.').format(String(report.semantic_differences.length))));
			}
			if ((report.attention || []).length && !attentionFields.length) {
				attentionBody.push(E('p', { 'class': 'vpm-hint' },
					_('Есть дополнительные замечания к импорту (%s). Подробности — в технических деталях.').format(String(report.attention.length))));
			}
			if ((report.sources || []).length) {
				attentionBody.push(E('p', { 'class': 'vpm-hint' }, _('Источники GeoData из импорта (URL указаны в технических деталях):')));
				attentionBody.push(E('ul', {}, report.sources.map(function(s) {
					var consequence = s.supported === false
						? _('не поддерживается и не регистрируется.')
						: _('будет зарегистрирован как метаданные только после подтверждения; автоматической загрузки нет.');
					return E('li', {}, [ E('strong', {}, String(s.kind || _('источник GeoData'))), ' — ', consequence ]);
				})));
			}
			if (pending && pending.length) {
				attentionBody.push(E('p', { 'class': 'vpm-hint' }, _('Не хватает наборов GeoData:')));
				attentionBody.push(E('ul', {}, pending.map(function(p) {
					var ds = findDataset(p.dataset_id);
					var name = ds ? ds.name + ' (' + p.dataset_id + ')' : String(p.dataset_id || _('набор GeoData'));
					return E('li', {}, [ E('strong', {}, name), ': ', _('локальный файл не установлен. Установите его кнопкой «Скачать» в разделе GeoData или импортируйте локальный .dat.') ]);
				})));
			}
			appendBlock('vpm-happ-attention', _('Требует внимания'), attentionBody,
				_('Дополнительных замечаний нет.'));

			happReportHost.appendChild(detailsBlock(_('Технические детали импорта (для специалистов)'), [
				E('pre', { 'style': 'white-space: pre-wrap' }, lines.join('\n'))
			], { 'class': 'vpm-happ-raw' }));
		}

		function happPreview() {
			var input = importInput();
			if (!input) {
				ui.addNotification(null, E('p', {}, _('Вставьте ссылку happ://routing/onadd/... или JSON провайдера.')), 'warning');
				return;
			}
			checked(callHappPreview(input.link, happOrder(), input.provider_json)).then(function(res) {
				happPreviewData = res || {};
				showPanel('import');
				renderHappReport(happPreviewData.report, happPreviewData.geodata_pending);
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
					renderHappReport(res.report, res.geodata_pending);
					return;
				}
				showPanel('import');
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

		var addRule = E('button', { 'class': 'btn cbi-button cbi-button-add', 'type': 'button', 'click': function() {
			draft.rules.push(cloneRule({ 'id': nextRuleID(draft.rules), 'action': 'proxy' }));
			renderRules();
			refreshJSON();
		} }, _('Добавить правило'));
		var saveButton = E('button', { 'class': 'btn cbi-button cbi-button-save', 'type': 'button', 'click': save }, _('Сохранить'));
		var newButton = E('button', { 'class': 'btn cbi-button', 'type': 'button', 'click': resetForm }, _('Новый профиль'));
		var previewStatus = E('p', { 'class': 'vpm-hint', 'id': 'vpm-builder-preview-status' }, _('Предпросмотр не выполнялся.'));
		var previewValidation = E('p', { 'class': 'vpm-hint', 'id': 'vpm-builder-preview-validation' }, '');
		var previewConfig = E('pre', { 'class': 'vpm-code', 'id': 'vpm-builder-preview-config', 'style': 'white-space:pre-wrap;overflow:auto;' }, '');
		var previewButton = E('button', { 'class': 'btn cbi-button cbi-button-action', 'type': 'button', 'id': 'vpm-preview-xray-button', 'click': previewXrayConfig }, _('Предпросмотр конфигурации Xray'));

		function previewXrayConfig() {
			try {
				readVisualProfile();
			} catch (err) {
				previewStatus.setAttribute('class', 'alert-message danger');
				previewStatus.textContent = _('Неверный профиль: %s').format(errorText(err));
				previewValidation.setAttribute('class', 'vpm-hint');
				previewValidation.textContent = _('Проверка Xray не выполнялась.');
				previewConfig.textContent = '';
				return;
			}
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
			previewStatus.setAttribute('class', 'vpm-hint');
			previewStatus.textContent = _('Выполняется компиляция и проверка Xray…');
			previewValidation.setAttribute('class', 'vpm-hint');
			previewValidation.textContent = '';
			previewConfig.textContent = '';
			checked(callPreviewXray(payload)).then(function(res) {
				var data = res || {};
				var validation = data.validation || {};
				previewStatus.setAttribute('class', 'vpm-hint');
				previewStatus.textContent = _('Предпросмотр выполнен. Профиль не сохранён и не применён; активная конфигурация не изменилась.');
				previewValidation.setAttribute('class', 'alert-message success');
				previewValidation.textContent = _('Проверка Xray %s (run -test): успешно. %s').format(validation.version || '26.11.9', data.xray_version || '');
				previewConfig.textContent = data.config || '';
			}).catch(function(err) {
				previewStatus.setAttribute('class', 'alert-message danger');
				previewStatus.textContent = _('Ошибка предпросмотра (%s): %s').format(previewErrorKind(err), errorText(err));
				previewValidation.setAttribute('class', 'vpm-hint');
				previewValidation.textContent = previewValidationText(err);
				previewConfig.textContent = '';
			});
		}

		var editorSection = E('section', { 'class': 'vpm-panel', 'id': 'vpm-panel-builder' }, [
			E('div', { 'class': 'vpm-toolbar' }, [
				E('span', { 'class': 'vpm-toolbar-note' }, _('Изменения сохраняются в профиль. Применение к Xray выполняется отдельно.')),
				E('span', { 'class': 'vpm-toolbar-actions' }, [ saveButton, ' ', newButton ])
			]),
			editorTitle,
			cardBlock(_('Основные настройки'), _('Название и общий режим определяют, как профиль обрабатывает трафик.'), [
				E('div', { 'class': 'vpm-grid' }, [
					E('label', { 'class': 'vpm-field' }, [ E('span', {}, _('Название')), nameInput ]),
					E('label', { 'class': 'vpm-field' }, [ E('span', {}, _('Режим маршрутизации')), modeSelect ]),
					E('label', { 'class': 'vpm-field' }, [ E('span', {}, _('Действие по умолчанию')), defaultSelect ])
				]),
				modeHelpNode,
				E('p', { 'class': 'vpm-hint' }, _('Действие по умолчанию применяется, если ни одно правило не совпало.'))
			]),
			E('div', { 'class': 'vpm-card' }, [
				E('div', { 'class': 'vpm-rule-head' }, [ E('h4', {}, _('Упорядоченные правила')), addRule ]),
				E('p', { 'class': 'vpm-hint' }, _('Правила проверяются сверху вниз. Первое совпавшее правило задаёт действие для трафика.')),
				rulesError,
				rulesHost
			]),
			E('div', { 'class': 'vpm-card', 'id': 'vpm-builder-preview' }, [
				E('div', { 'class': 'vpm-rule-head' }, [ E('h4', {}, _('Предпросмотр конфигурации Xray')), previewButton ]),
				E('p', { 'class': 'vpm-hint' }, _('Показывает редактируемую конфигурацию Xray без сохранения и без применения. Проверка выполняется установленным Xray v26.11.9 (run -test); активный профиль, Xray и трафик не меняются.')),
				previewStatus,
				previewValidation,
				previewConfig
			]),
			detailsBlock(_('Дополнительные настройки маршрутизации'), [
				E('label', { 'class': 'vpm-field' }, [ E('span', {}, _('Определение IP по домену')), strategySelect ]),
				strategyHelpNode,
				E('p', { 'class': 'vpm-hint' }, _('Domain strategy передаётся в Xray без замены: AsIs, IPIfNonMatch или IPOnDemand. BLOCK компилируется в blackhole, а PROXY при сбое не переключается на DIRECT (fail-closed).'))
			], { 'id': 'vpm-builder-advanced' }),
			jsonDetails
		]);

		var happSection = E('section', { 'class': 'vpm-panel', 'id': 'vpm-panel-import' }, [
			E('h3', {}, _('Импорт правил из HAPP или JSON')),
			E('p', { 'class': 'vpm-lead' },
				_('Вставьте ссылку happ://routing/onadd/... или JSON маршрутизации провайдера (например, RoscomVPN DEFAULT.JSON). Сначала нажмите «Предпросмотр импорта»: вы увидите, что будет перенесено в профиль, что отложено и что не сохраняется.')),
			E('div', { 'class': 'vpm-card' }, [
				E('label', { 'class': 'vpm-field' }, [ E('span', {}, _('Ссылка или JSON')), happLinkArea ]),
				E('label', { 'class': 'vpm-field' }, [ E('span', {}, _('Порядок групп правил, если его нет в данных')), happOrderSelect ]),
				E('label', { 'class': 'vpm-check' }, [ happConfirm, ' ', _('Подтверждаю регистрацию GeoData URL из импорта (без автоматической загрузки)') ]),
				E('div', { 'class': 'vpm-toolbar-actions' }, [
					E('button', { 'class': 'btn cbi-button', 'type': 'button', 'click': happPreview }, _('Предпросмотр импорта')),
					E('button', { 'class': 'btn cbi-button cbi-button-save', 'type': 'button', 'click': happImport }, _('Импортировать профиль'))
				])
			]),
			happReportHost,
			detailsBlock(_('Как работает импорт HAPP / JSON'), [
				E('p', { 'class': 'vpm-hint' },
					_('Оба формата приводятся к одной модели профиля. Импорт сохраняет порядок правил, RouteOrder, DomainStrategy и URL GeoData. Источники GeoData регистрируются только после явного подтверждения; автоматической загрузки нет. DNS, DnsHosts и FakeDNS отложены до Phase 7 и сейчас не применяются; UseChunkFiles не поддерживается.')),
				E('p', { 'class': 'vpm-hint' },
					_('Связь подписки с маршрутизацией HAPP (DEFAULT.JSON / happy-routing) пока не настраивается автоматически: импорт выполняется вручную в этом разделе.'))
			])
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

		var geoSection = E('section', { 'class': 'vpm-panel', 'id': 'vpm-panel-geodata' }, [
			E('h3', {}, _('Библиотека GeoData')),
			E('p', { 'class': 'vpm-lead' },
				_('Общие наборы GeoIP и GeoSite для всех профилей. Импорт, предпросмотр и применение профиля ничего не скачивают: файл устанавливается только по явной кнопке «Скачать» или импортом локального .dat.')),
			cardBlock(_('Доступные наборы'), _('Системные и используемые наборы удалить нельзя.'), [
				geoSearch, geoListHost
			]),
			detailsBlock(_('Категории GeoIP/GeoSite'), [
				geoCatSearch, geoCatHost
			]),
			detailsBlock(_('Добавить набор по URL'), [
				E('p', { 'class': 'vpm-hint' }, _('URL регистрируется как метаданные. Автоматической загрузки нет: после регистрации нажмите «Скачать» в списке наборов.')),
				E('div', { 'class': 'vpm-grid' }, [
					E('label', { 'class': 'vpm-field' }, [ E('span', {}, _('Тип')), geoKind ]),
					E('label', { 'class': 'vpm-field' }, [ E('span', {}, _('ID набора')), geoID ]),
					E('label', { 'class': 'vpm-field' }, [ E('span', {}, _('Название')), geoName ]),
					E('label', { 'class': 'vpm-field' }, [ E('span', {}, _('Название источника')), geoSourceName ]),
					E('label', { 'class': 'vpm-field' }, [ E('span', {}, 'HTTPS URL'), geoURL ])
				]),
				E('p', {}, [ E('button', { 'class': 'btn cbi-button', 'type': 'button', 'click': registerGeoURL }, _('Зарегистрировать URL')) ])
			], { 'id': 'vpm-geo-add-url' }),
			detailsBlock(_('Импортировать локальный .dat / .dat.gz'), [
				E('p', { 'class': 'vpm-hint' }, _('Локальный файл публикуется в общую библиотеку с проверкой формата и атомарной записью.')),
				E('div', { 'class': 'vpm-grid' }, [
					E('label', { 'class': 'vpm-field' }, [ E('span', {}, _('Тип')), geoFileKind ]),
					E('label', { 'class': 'vpm-field' }, [ E('span', {}, _('Название')), geoFileName ]),
					E('label', { 'class': 'vpm-field' }, [ E('span', {}, _('ID существующего набора')), geoFileDataset ]),
					E('label', { 'class': 'vpm-field' }, [ E('span', {}, _('Файл')), geoFileInput ])
				]),
				E('p', {}, [ E('button', { 'class': 'btn cbi-button cbi-button-save', 'type': 'button', 'click': importGeoFile }, _('Импортировать .dat')) ])
			], { 'id': 'vpm-geo-add-file' }),
			detailsBlock(_('О хранении, обновлении и ограничениях'), [
				E('p', { 'class': 'vpm-hint' },
					_('Наборы принадлежат общей библиотеке, а не отдельному профилю. URL-источник регистрируется как метаданные; загрузка выполняется только явной кнопкой «Скачать» непосредственно на роутер, с проверкой формата и атомарной публикацией в общую библиотеку. Импорт, предпросмотр и Apply ничего не скачивают. Системные и используемые наборы удалить нельзя.'))
			].concat(geoInfo))
		]);

		var overviewSection = E('section', { 'class': 'vpm-panel', 'id': 'vpm-panel-overview' }, [
			applicationNote,
			E('div', { 'class': 'vpm-overview-meta' }, [
				E('span', { 'class': 'vpm-pill' }, _('Активный профиль: %s').format(activeProfileID ? profileName(activeProfileID) : _('не выбран'))),
				E('span', { 'class': 'vpm-pill' }, _('Профилей: %s').format(String(items.length))),
				E('span', { 'class': 'vpm-pill' }, _('Наборов GeoData: %s').format(String(datasets.length)))
			]),
			E('h3', {}, _('Сохранённые профили')),
			E('p', { 'class': 'vpm-hint' }, _('Выберите профиль, чтобы изменить его правила, или примените его к Xray.')),
			items.length
				? E('table', { 'class': 'table' }, [
					E('tr', { 'class': 'tr' }, [
						E('th', { 'class': 'th' }, _('Профиль')),
						E('th', { 'class': 'th' }, _('Поведение')),
						E('th', { 'class': 'th' }, _('Правила')),
						E('th', { 'class': 'th' }, _('Ревизия')),
						E('th', { 'class': 'th' }, _('Состояние')),
						E('th', { 'class': 'th' }, _('Активность')),
						E('th', { 'class': 'th' }, '')
					])
				].concat(rows))
				: E('p', { 'class': 'cbi-section-descr' }, _('Профилей пока нет. Создайте первый профиль в разделе «Конструктор».')),
			detailsBlock(_('Как выбираются правила и серверы'), [
				E('p', { 'class': 'vpm-hint' },
					_('Профиль задаёт режим маршрутизации и упорядоченные правила. Один Xray Routing Profile активен одновременно; серверы выбираются через Xray Balancer и Observatory.')),
				E('p', { 'class': 'vpm-hint' },
					_('Правила проверяются сверху вниз до первого совпадения. Условия разных типов объединяются по AND, значения одного типа — по OR. Тип BLOCK компилируется в blackhole, а PROXY при сбое не переключается на DIRECT (fail-closed).')),
				E('p', { 'class': 'vpm-hint' },
					_('Начальные наборы GeoIP и GeoSite из XTLS/Xray-rules-dat поставляются в пакете и доступны общей библиотеке сразу после установки.'))
			])
		]);

		var serverSection = E('section', { 'class': 'vpm-panel', 'id': 'vpm-panel-servers' }, [
			E('h3', {}, _('Серверы и профили')),
			E('p', { 'class': 'vpm-lead' },
				_('Назначение сервера сохранено для совместимости и используется при явном выборе профиля сервера. Активный профиль применяется ко всем совместимым серверам; ограниченный провайдером профиль доступен только ограниченным серверам.')),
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
		]);

		var panels = {
			overview: overviewSection,
			builder: editorSection,
			import: happSection,
			geodata: geoSection,
			servers: serverSection
		};
		var navButtons = {};
		function showPanel(name) {
			if (!panels[name])
				name = 'overview';
			Object.keys(panels).forEach(function(key) {
				if (key === name)
					panels[key].removeAttribute('hidden');
				else
					panels[key].setAttribute('hidden', 'hidden');
			});
			Object.keys(navButtons).forEach(function(key) {
				navButtons[key].setAttribute('class', 'btn cbi-button vpm-tab' + (key === name ? ' active' : ''));
			});
		}
		function tabButton(name, label) {
			var button = E('button', { 'class': 'btn cbi-button vpm-tab', 'type': 'button', 'data-panel': name,
				'click': function() { showPanel(name); } }, label);
			navButtons[name] = button;
			return button;
		}
		var nav = E('nav', { 'class': 'vpm-tabs', 'aria-label': _('Разделы профилей') }, [
			tabButton('overview', _('Профили')),
			tabButton('builder', _('Конструктор')),
			tabButton('import', _('Импорт HAPP')),
			tabButton('geodata', _('GeoData')),
			tabButton('servers', _('Серверы'))
		]);

		applyModelToVisual();
		renderGeoDatasets();
		renderGeoCategories();
		showPanel('overview');

		return E('div', { 'class': 'cbi-map vpm-app' }, [
			E('style', {}, [ VPM_STYLES ]),
			E('div', { 'class': 'vpm-hero' }, [
				E('h2', {}, _('VPN Manager: профили')),
				E('p', { 'class': 'vpm-lead' },
					_('Выберите готовый профиль или соберите правила: что идёт через VPN, что напрямую, что блокируется. Настройки сохраняются отдельно от применения к Xray.'))
			]),
			nav,
			overviewSection,
			editorSection,
			happSection,
			geoSection,
			serverSection
		]);
	},

	handleSaveApply: null,
	handleSave: null,
	handleReset: null
});
