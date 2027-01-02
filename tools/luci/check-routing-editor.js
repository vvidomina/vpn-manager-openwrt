#!/usr/bin/env node
'use strict';

/*
 * Focused LuCI check for the Phase 6 routing editor.
 * Verifies visual <-> JSON synchronization on one normalized model, GeoData
 * category selection, HAPP preview/import flags, shared GeoData library UI and
 * transactional profile apply wiring. It uses a DOM-like stub, not a browser.
 */

const fs = require('fs');
const path = require('path');
const vm = require('vm');
const assert = require('assert');
const { applyExpect, element } = require('./rpc-sandbox');

function text(node) {
	if (node == null) return '';
	if (typeof node === 'string' || typeof node === 'number') return String(node);
	if (node.children) return node.children.map(text).join('');
	return node._text || '';
}

function walk(node, visit) {
	if (!node || typeof node !== 'object') return;
	visit(node);
	(node.children || []).forEach((c) => walk(c, visit));
}

function collect(node, pred) {
	const out = [];
	walk(node, (n) => { if (pred(n)) out.push(n); });
	return out;
}

function findById(tree, id) {
	return collect(tree, (n) => n.getAttribute('id') === id)[0] || null;
}

function button(node, label) {
	return collect(node, (n) => n.tag === 'button' && text(n) === label)[0] || null;
}

function tick() {
	return new Promise((resolve) => setImmediate(resolve));
}

async function main() {
	const srcPath = path.join(__dirname, '..', '..', 'luci', 'htdocs', 'luci-static',
		'resources', 'view', 'vpnmanager', 'profiles.js');
	const src = fs.readFileSync(srcPath, 'utf8');
	const calls = [];
	const notifications = [];
	const confirmations = [];
	let confirmResult = true;
	const geodata = {
		datasets: [
			{ id: 'system_geoip', kind: 'geoip', name: 'GeoIP', origin: 'system', system: true, available: true,
				categories: ['private', 'ru'], pinned_revision: '20261230232635', pinned_commit: '0f8082e3b11bbe8ee65f26de86cbd2e0d510c983',
				license: 'GPL-3.0', update_configured: true },
			{ id: 'system_geosite', kind: 'geosite', name: 'GeoSite', origin: 'system', system: true, available: true,
				categories: ['youtube', 'category-ads-all'], pinned_revision: '20261230232635', pinned_commit: '0f8082e3b11bbe8ee65f26de86cbd2e0d510c983',
				license: 'GeoSite MIT', update_configured: true },
			{ id: 'user_site', kind: 'geosite', name: 'User Site', origin: 'user', system: false, available: false,
				source_name: 'thirdparty.example', source_url: 'https://thirdparty.example/geosite.dat',
				download_state: 'url_registered', categories: [], limitation: 'Registered URL only', update_configured: false }
		],
		references: { system_geosite: [{ profile_id: 'prf_work', profile_name: 'Work', rule_id: 'rule_2', field: 'geosite', category: 'youtube' }] },
		updater: { cron: '@every 24h', outbound: 'direct', assets: [], limitations: ['Native updater limitation text'] },
		upstream: { repository: 'XTLS/Xray-rules-dat', release: '20261230232635', commit: '0f8082e3b11bbe8ee65f26de86cbd2e0d510c983' },
		notices: ['GPL-3.0.txt']
	};
	const work = {
		id: 'prf_work', name: 'Work', mode: 'selective',
		rules: [
			{ id: 'rule_1', action: 'proxy', exact_domains: ['exact.example', 'two.example'], domain_suffixes: ['example.org', 'two.example'], ips: ['198.51.100.0/24', '203.0.113.0/24'], ports: [{ from: 443, to: 443 }] },
			{ id: 'rule_2', action: 'block', geosite: { dataset_id: 'system_geosite', category: 'youtube' } }
		],
		default_action: 'direct', domain_strategy: 'AsIs', revision: 3, state: 'saved', builtin: false, restricted: false
	};
	const previewReport = {
		complete: false,
		fields: [
			{ field: 'Name', category: 'imported', message: 'Profile name imported' },
			{ field: 'DomainStrategy', category: 'imported', message: 'DomainStrategy imported' },
			{ field: 'FakeDNS', category: 'deferred_phase7', message: 'FakeDNS is deferred to Phase 7' },
			{ field: 'DNS', category: 'deferred_phase7', message: 'DNS is deferred to Phase 7' },
			{ field: 'UseChunkFiles', category: 'unsupported', message: 'UseChunkFiles is unsupported' },
			{ field: 'RouteOrder', category: 'attention', message: 'Unrecognized RouteOrder; explicit user order is required' },
			{ field: 'Geoipurl', category: 'source', message: 'URL registered as metadata' }
		],
		deferred_phase7: ['DNS', 'FakeDNS'],
		unsupported: ['UseChunkFiles: unsupported'],
		attention: ['Geoipurl source https://thirdparty.example/geoip.dat requires explicit confirmation'],
		semantic_differences: ['GeoData source URLs are represented as metadata'],
		sources: [{ kind: 'geosite', url: 'https://thirdparty.example/geosite.dat', message: 'needs confirmation', supported: true }],
		needs_url_confirmation: true, needs_route_order: false
	};
	let previewResponse = {
		valid: true,
		config: '{\n  "outbounds": [\n    {"tag": "srv-1", "settings": {"vnext": [{"address": "[REDACTED]", "users": [{"id": "[REDACTED]"}]}]}}\n  ],\n  "routing": {"domainStrategy": "IPIfNonMatch"}\n}\n',
		config_sha256: 'task266-preview-sha',
		xray_version: 'Xray 26.11.9 (Xray, Penetrates Everything.) Custom (go1.27.5 linux/amd64)',
		validation: { valid: true, version: '26.11.9', result: 'ok' }
	};
	const responses = {
		'vpnmanager.profiles.list': {
			items: [
				{ id: 'prf_default', name: 'Default', mode: 'global_proxy', rules: [], default_action: 'proxy', domain_strategy: 'IPIfNonMatch', revision: 1, state: 'applied', restricted: false },
				work,
				{ id: 'prf_restricted', name: 'Restricted', mode: 'global_proxy', rules: [], default_action: 'proxy', domain_strategy: 'IPIfNonMatch', revision: 1, state: 'saved', restricted: true }
			],
			assignments: [{ server_id: 'srv_1', profile_id: 'prf_default' }],
			active_profile_id: 'prf_default', config_revision: 7
		},
		'vpnmanager.servers.list': { items: [{ id: 'srv_1', name: 'Node A', host: 'a.example', port: 443, restricted: false }] },
		'vpnmanager': { selection: { application_state: 'applied', applied: { profile_id: 'prf_default', servers: 1 } } },
		'vpnmanager.profiles.geodata_list': geodata,
		'vpnmanager.profiles.happ_preview': { report: previewReport },
		'vpnmanager.profiles.happ_import': {
			id: 'prf_happ', revision: 1, report: previewReport,
			profile: Object.assign({}, work, { id: 'prf_happ', name: 'HAPP imported' }),
			geodata_ready: false,
			geodata_pending: [{ dataset_id: 'happ_geosite_x', reason: 'Required local .dat is missing', next_action: 'Press Download in the Builder for this dataset or import a matching local .dat' }]
		},
		'vpnmanager.profiles.apply': { op_id: 'op_1' },
		'vpnmanager.profiles.preview': previewResponse,
		'vpnmanager.profiles.geodata_register_url': { dataset: geodata.datasets[2] },
		'vpnmanager.profiles.geodata_download': { dataset: Object.assign({}, geodata.datasets[2], { available: true, download_state: 'ready', categories: ['custom'] }) },
		'vpnmanager.profiles.geodata_delete': { ok: true }
	};
	const rpc = {
		declare(cfg) {
			return function() {
				const key = cfg.object + '.' + cfg.method;
				const args = Array.prototype.slice.call(arguments);
				calls.push({ key, args });
				let result = responses[key] || {};
				if (key === 'vpnmanager.profiles.happ_import' && args[2] === false)
					result = { requires_confirmation: true, report: previewReport, geodata_pending: [] };
				return Promise.resolve(result).then((v) => applyExpect(v, cfg.expect));
			};
		}
	};
	const sandbox = {
		view: { extend: (def) => def },
		rpc,
		ui: { addNotification: (_n, body, kind) => { notifications.push({ kind, text: text(body) }); } },
		E: element,
		_: (v) => String(v),
		L: { resolveDefault: (v, f) => Promise.resolve(v == null ? f : v) },
		window: { setTimeout: () => {}, location: { reload: () => {} }, confirm: (msg) => { confirmations.push(String(msg)); return confirmResult; }, scrollTo: () => {}, btoa: (s) => Buffer.from(s, 'binary').toString('base64') },
		console
	};
	sandbox.global = sandbox;
	vm.runInNewContext(
		'String.prototype.format = function() { var args = arguments, i = 0; ' +
		'return String(this).replace(/%s/g, function() { var next = args[i++]; ' +
		'return next === undefined ? "" : String(next); }); };',
		sandbox);
	const wrapped = '(function(view, rpc, ui, E, _, L, window) {\n' + src + '\n})';
	const factory = vm.runInNewContext(wrapped, sandbox, { filename: srcPath });
	const view = factory(sandbox.view, rpc, sandbox.ui, sandbox.E, sandbox._, sandbox.L, sandbox.window);
	const data = await view.load();
	const tree = view.render(data);

	const jsonArea = findById(tree, 'vpnmanager-profile-json');
	const nameInput = findById(tree, 'vpnmanager-profile-name');
	const modeSelect = findById(tree, 'vpnmanager-profile-mode');
	const defaultSelect = findById(tree, 'vpnmanager-profile-default');
	const strategySelect = findById(tree, 'vpnmanager-profile-strategy');
	const rulesHost = findById(tree, 'vpnmanager-rules');
	assert.ok(jsonArea && nameInput && modeSelect && defaultSelect && strategySelect && rulesHost,
		'visual and JSON editors must be rendered with stable controls');
	assert.ok(!('attrs' in jsonArea) && !('attrs' in nameInput),
		'sandbox E() elements must not expose a synthetic attrs property');
	assert.throws(() => { nameInput.attrs.input = () => {}; }, TypeError,
		'the old .attrs.input mutation must fail like real LuCI');

	// Task-oriented panels: overview is the default; workflow tabs switch panels.
	const panelOverview = findById(tree, 'vpm-panel-overview');
	const panelBuilder = findById(tree, 'vpm-panel-builder');
	const panelImport = findById(tree, 'vpm-panel-import');
	const panelGeo = findById(tree, 'vpm-panel-geodata');
	const panelServers = findById(tree, 'vpm-panel-servers');
	assert.ok(panelOverview && panelBuilder && panelImport && panelGeo && panelServers,
		'task-oriented profile panels must be rendered');
	assert.strictEqual(panelOverview.getAttribute('hidden'), null, 'profiles overview must be visible by default');
	assert.strictEqual(panelBuilder.getAttribute('hidden'), 'hidden', 'builder must start collapsed behind its tab');
	assert.ok(button(tree, 'Профили') && button(tree, 'Конструктор') && button(tree, 'Импорт HAPP') &&
		button(tree, 'GeoData') && button(tree, 'Серверы'), 'workflow tabs are required');
	button(tree, 'Конструктор').click();
	assert.strictEqual(panelBuilder.getAttribute('hidden'), null, 'builder tab must reveal the builder panel');
	assert.strictEqual(panelOverview.getAttribute('hidden'), 'hidden', 'overview must hide when another tab is active');
	button(tree, 'Импорт HAPP').click();
	assert.strictEqual(panelImport.getAttribute('hidden'), null, 'import tab must reveal the import panel');
	button(tree, 'GeoData').click();
	assert.strictEqual(panelGeo.getAttribute('hidden'), null, 'GeoData tab must reveal the library panel');
	button(tree, 'Серверы').click();
	assert.strictEqual(panelServers.getAttribute('hidden'), null, 'servers tab must reveal the assignments panel');
	button(tree, 'Профили').click();
	assert.strictEqual(panelOverview.getAttribute('hidden'), null, 'profiles tab must return to the overview');

	// Edit the Work profile and verify the visual editor fills the full JSON model.
	const workRow = collect(tree, (n) => n.tag === 'tr' && text(n).indexOf('Work') >= 0)[0];
	assert.ok(workRow, 'Work profile row is required');
	assert.ok(text(workRow).indexOf('Только по правилам') >= 0 && text(workRow).indexOf('Правил: 2') >= 0,
		'the profile list must describe behavior in user language');
	button(workRow, 'Изменить').click();
	assert.strictEqual(panelBuilder.getAttribute('hidden'), null, 'editing a profile must open the builder tab');
	assert.strictEqual(panelOverview.getAttribute('hidden'), 'hidden', 'editing a profile must leave the overview');
	assert.ok(findById(tree, 'vpnmanager-editor-title') &&
		text(findById(tree, 'vpnmanager-editor-title')).indexOf('Work') >= 0, 'builder must name the profile being edited');

	// Progressive disclosure: raw JSON and technical rule ID are closed advanced details.
	const jsonDetails = findById(tree, 'vpm-builder-json');
	assert.ok(jsonDetails && jsonDetails.tag === 'details', 'raw JSON must live in an advanced details block');
	assert.strictEqual(jsonDetails.getAttribute('open'), null, 'raw JSON details must be closed by default');
	assert.strictEqual(collect(jsonDetails, (n) => n === jsonArea).length, 1, 'raw JSON editor must be inside its details block');
	let parsed = JSON.parse(jsonArea.value);
	assert.strictEqual(parsed.name, 'Work');
	assert.strictEqual(parsed.mode, 'selective');
	assert.strictEqual(parsed.domain_strategy, 'AsIs');
	assert.strictEqual(parsed.rules.length, 2);
	assert.strictEqual(nameInput.value, 'Work');
	assert.strictEqual(modeSelect.value, 'selective');
	const exactLoaded = collect(rulesHost, (n) => n.tag === 'input' && n.getAttribute('data-field') === 'exact_domains')[0];
	const suffixLoaded = collect(rulesHost, (n) => n.tag === 'input' && n.getAttribute('data-field') === 'domain_suffixes')[0];
	const ipsLoaded = collect(rulesHost, (n) => n.tag === 'input' && n.getAttribute('data-field') === 'ips')[0];
	assert.ok(exactLoaded && suffixLoaded && ipsLoaded, 'multi-value rule inputs must be rendered');
	assert.strictEqual(exactLoaded.value, 'exact.example, two.example',
		'multi-value exact-domain input must keep comma-space separators in a text input');
	assert.strictEqual(suffixLoaded.value, 'example.org, two.example',
		'multi-value domain-suffix input must keep comma-space separators in a text input');
	assert.strictEqual(ipsLoaded.value, '198.51.100.0/24, 203.0.113.0/24',
		'multi-value IP input must keep comma-space separators in a text input');

	// Visual edit updates the same model and the JSON editor.
	nameInput.value = 'Work Edited';
	nameInput.dispatchEvent('input');
	parsed = JSON.parse(jsonArea.value);
	assert.strictEqual(parsed.name, 'Work Edited');
	nameInput.value = 'Work Changed';
	nameInput.dispatchEvent('change');
	parsed = JSON.parse(jsonArea.value);
	assert.strictEqual(parsed.name, 'Work Changed');
	const exact = collect(rulesHost, (n) => n.tag === 'input' && n.getAttribute('data-field') === 'exact_domains')[0];
	assert.ok(exact, 'rule exact-domain input is required');
	exact.value = 'edited.example';
	exact.dispatchEvent('change');
	parsed = JSON.parse(jsonArea.value);
	assert.deepStrictEqual(parsed.rules[0].exact_domains, ['edited.example']);

	// Visual rule cards: order badge, human summary, actions and condition hints.
	let summaries = collect(rulesHost, (n) => n.getAttribute('class') === 'vpm-rule-summary');
	assert.strictEqual(summaries.length, 2, 'each rule must have a readable summary');
	assert.ok(text(summaries[0]).indexOf('edited.example') >= 0 && text(summaries[0]).indexOf('Через VPN (PROXY)') >= 0,
		'rule summary must reflect matching conditions and action');
	const actionSelect = collect(rulesHost, (n) => n.tag === 'select' && n.getAttribute('data-rule-action') === 'action')[0];
	assert.ok(actionSelect, 'each rule must expose its action selector');
	const actionOptions = collect(actionSelect, (n) => n.tag === 'option');
	assert.deepStrictEqual(actionOptions.map((o) => o.getAttribute('value')), ['direct', 'proxy', 'block']);
	assert.ok(actionOptions.some((o) => text(o).indexOf('Напрямую (DIRECT)') >= 0) &&
		actionOptions.some((o) => text(o).indexOf('Через VPN (PROXY)') >= 0) &&
		actionOptions.some((o) => text(o).indexOf('Блокировать (BLOCK)') >= 0),
	'the action selector must explain DIRECT/PROXY/BLOCK in user language');
	actionSelect.value = 'block';
	actionSelect.dispatchEvent('change');
	parsed = JSON.parse(jsonArea.value);
	assert.strictEqual(parsed.rules[0].action, 'block');
	assert.ok(text(summaries[0]).indexOf('Блокировать (BLOCK)') >= 0, 'summary must update when action changes');

	// Task 266: generated Xray configuration Preview uses current unsaved Builder
	// contents, shows redacted output and validation, and does not call Save/Apply.
	const previewButton = findById(tree, 'vpm-preview-xray-button');
	assert.ok(previewButton, 'Preview Xray configuration button is required');
	const savesBeforePreview = calls.filter((c) => c.key === 'vpnmanager.profiles.save').length;
	const appliesBeforePreview = calls.filter((c) => c.key === 'vpnmanager.profiles.apply').length;
	button(tree, 'Предпросмотр конфигурации Xray').click();
	await tick();
	const xrayPreviewCall = calls.filter((c) => c.key === 'vpnmanager.profiles.preview').pop();
	assert.ok(xrayPreviewCall, 'Preview must call vpnmanager.profiles.preview');
	assert.strictEqual(xrayPreviewCall.args.length, 1, 'preview must pass one profile argument');
	assert.strictEqual(xrayPreviewCall.args[0].name, 'Work Changed', 'preview must use the current unsaved Builder name');
	assert.strictEqual(xrayPreviewCall.args[0].rules[0].action, 'block', 'preview must use the current unsaved rule edits');
	const previewPanel = findById(tree, 'vpm-builder-preview');
	assert.ok(previewPanel, 'preview result panel must be present');
	assert.ok(collect(previewPanel, (n) => n.getAttribute('class') === 'alert-message success').length > 0,
		'preview must show an explicit Xray validation success');
	assert.ok(text(previewPanel).indexOf('Проверка Xray 26.11.9') >= 0, 'preview must show pinned Xray validation result');
	assert.ok(text(findById(tree, 'vpm-builder-preview-config')).indexOf('[REDACTED]') >= 0 &&
		text(findById(tree, 'vpm-builder-preview-config')).indexOf('outbounds') >= 0,
		'preview must display the redacted generated configuration');
	assert.strictEqual(calls.filter((c) => c.key === 'vpnmanager.profiles.save').length, savesBeforePreview,
		'preview must not call Save');
	assert.strictEqual(calls.filter((c) => c.key === 'vpnmanager.profiles.apply').length, appliesBeforePreview,
		'preview must not call Apply');
	responses['vpnmanager.profiles.preview'] = {
		code: 'VM_ERR_NOT_FOUND',
		message: 'VM_ERR_NOT_FOUND: vpnmanager.profiles.preview: geodata unavailable: dataset does not exist'
	};
	button(tree, 'Предпросмотр конфигурации Xray').click();
	await tick();
	const failedPreviewPanel = findById(tree, 'vpm-builder-preview');
	assert.ok(text(failedPreviewPanel).indexOf('GeoData недоступна') >= 0,
		'preview failure must distinguish unavailable GeoData');
	assert.strictEqual(JSON.parse(jsonArea.value).rules[0].action, 'block',
		'preview failure must preserve unsaved Builder edits');
	responses['vpnmanager.profiles.preview'] = {
		code: 'VM_ERR_VALIDATION',
		message: 'VM_ERR_VALIDATION: vpnmanager.profiles.preview: profiles.validate: rule 2 (rule_2): matcher required'
	};
	button(tree, 'Предпросмотр конфигурации Xray').click();
	await tick();
	const profileErrorPanel = findById(tree, 'vpm-builder-preview');
	const profileErrorValidation = text(findById(tree, 'vpm-builder-preview-validation'));
	assert.ok(text(profileErrorPanel).indexOf('Неверный профиль или правило') >= 0,
		'pre-profile validation error must be classified as profile/rule validation');
	assert.ok(profileErrorValidation.indexOf('Профиль или правило не прошли проверку') >= 0 &&
		profileErrorValidation.indexOf('Проверка Xray не выполнялась') >= 0,
		'pre-profile validation error must state that Xray validation did not run');
	assert.ok(profileErrorValidation.indexOf('Проверка Xray не пройдена') < 0,
		'pre-profile validation error must not claim Xray rejected the configuration');
	assert.strictEqual(JSON.parse(jsonArea.value).rules[0].action, 'block',
		'profile validation failure must preserve unsaved Builder edits');
	responses['vpnmanager.profiles.preview'] = {
		code: 'VM_ERR_VALIDATION',
		message: 'VM_ERR_VALIDATION: xray.validate: xray run -test rejected the configuration (exit code 1)'
	};
	button(tree, 'Предпросмотр конфигурации Xray').click();
	await tick();
	const xrayErrorPanel = findById(tree, 'vpm-builder-preview');
	const xrayErrorValidation = text(findById(tree, 'vpm-builder-preview-validation'));
	assert.ok(text(xrayErrorPanel).indexOf('Xray отклонил конфигурацию') >= 0,
		'Xray rejection must be classified as Xray validation failure');
	assert.ok(xrayErrorValidation.indexOf('Проверка Xray не пройдена') >= 0,
		'Xray rejection must state that Xray validation failed');
	assert.ok(xrayErrorValidation.indexOf('Проверка Xray не выполнялась') < 0,
		'Xray rejection must not claim that Xray validation did not run');
	assert.strictEqual(JSON.parse(jsonArea.value).rules[0].action, 'block',
		'Xray rejection must preserve unsaved Builder edits');
	responses['vpnmanager.profiles.preview'] = {
		code: 'VM_ERR_FORBIDDEN',
		message: 'VM_ERR_FORBIDDEN: vpnmanager.profiles.preview: access denied'
	};
	button(tree, 'Предпросмотр конфигурации Xray').click();
	await tick();
	const forbiddenPanel = findById(tree, 'vpm-builder-preview');
	const forbiddenValidation = text(findById(tree, 'vpm-builder-preview-validation'));
	assert.ok(text(forbiddenPanel).indexOf('Доступ запрещён') >= 0,
		'forbidden preview error must be reported as a permission failure');
	assert.ok(text(forbiddenPanel).indexOf('Неверный профиль или правило') < 0,
		'forbidden preview error must not be classified as profile/rule validation');
	assert.ok(forbiddenValidation.indexOf('Доступ запрещён') >= 0 &&
		forbiddenValidation.indexOf('Проверка Xray не выполнялась') >= 0,
		'forbidden preview error must state that permission was denied and Xray validation did not run');
	assert.ok(forbiddenValidation.indexOf('Профиль или правило не прошли проверку') < 0,
		'forbidden preview error must not claim profile/rule validation failure');
	assert.strictEqual(JSON.parse(jsonArea.value).rules[0].action, 'block',
		'forbidden preview error must preserve unsaved Builder edits');
	assert.strictEqual(calls.filter((c) => c.key === 'vpnmanager.profiles.save').length, savesBeforePreview,
		'preview errors must not call Save');
	assert.strictEqual(calls.filter((c) => c.key === 'vpnmanager.profiles.apply').length, appliesBeforePreview,
		'preview errors must not call Apply');
	responses['vpnmanager.profiles.preview'] = previewResponse;
	assert.ok(collect(rulesHost, (n) => n.getAttribute('class') === 'vpm-rule-order')[0],
		'rule order badge must be visible');
	const firstCard = collect(rulesHost, (n) => n.tag === 'div' && n.getAttribute('data-rule-id') === 'rule_1')[0];
	assert.ok(firstCard, 'rule card with data-rule-id is required');
	const techDetails = collect(firstCard, (n) => n.tag === 'details')[0];
	assert.ok(techDetails && techDetails.getAttribute('open') === null &&
		text(techDetails).indexOf('Технические детали правила') >= 0,
	'rule technical ID must be in a closed advanced details block');
	assert.strictEqual(collect(techDetails, (n) => n.tag === 'input' &&
		(n.getAttribute('class') || '').indexOf('routing-rule-id') >= 0).length, 1,
	'the technical rule ID input must remain available in advanced details');
	const portsInput = collect(firstCard, (n) => n.tag === 'input' && n.getAttribute('data-field') === 'ports')[0];
	assert.ok(portsInput, 'ports input is required');
	portsInput.value = '99999-x';
	portsInput.dispatchEvent('change');
	const rulesError = findById(tree, 'vpnmanager-rules-error');
	assert.ok(rulesError && text(rulesError).indexOf('Неверный диапазон портов') >= 0,
		'port validation must be visible in the primary rule editor, not only in advanced JSON');
	assert.deepStrictEqual(JSON.parse(jsonArea.value).rules[0].ports, [{ from: 443, to: 443 }]);
	portsInput.value = '443';
	portsInput.dispatchEvent('change');
	assert.strictEqual(text(rulesError), '', 'valid ports must clear the visible rule error');

	// GeoData category selector is populated from the shared library and updates JSON.
	const geoDS = collect(rulesHost, (n) => n.tag === 'select' && n.getAttribute('data-geo-dataset') === 'geoip')[0];
	assert.ok(geoDS, 'GeoIP dataset selector is required');
	const dsOptions = collect(geoDS, (n) => n.tag === 'option').map((o) => o.getAttribute('value'));
	assert.ok(dsOptions.indexOf('system_geoip') >= 0, 'shared system GeoIP dataset must be selectable');
	geoDS.value = 'system_geoip';
	geoDS.dispatchEvent('change');
	parsed = JSON.parse(jsonArea.value);
	assert.deepStrictEqual(parsed.rules[0].geoip, { dataset_id: 'system_geoip', category: 'private' });

	// Ordering controls update the single model.
	const firstRuleRow = collect(rulesHost, (n) => n.tag === 'div' && n.getAttribute('data-rule-id'))[0];
	button(firstRuleRow, 'Ниже').click();
	parsed = JSON.parse(jsonArea.value);
	assert.strictEqual(parsed.rules[0].id, 'rule_2');
	assert.strictEqual(parsed.rules[1].id, 'rule_1');
	button(tree, 'Добавить правило').click();
	parsed = JSON.parse(jsonArea.value);
	assert.strictEqual(parsed.rules.length, 3, 'adding a rule must append to the ordered model');
	const addedSummaries = collect(rulesHost, (n) => n.getAttribute('class') === 'vpm-rule-summary');
	assert.strictEqual(addedSummaries.length, 3, 'new rule must get a summary card');
	assert.ok(text(addedSummaries[2]).indexOf('условия пока не выбраны') >= 0,
		'empty new rule must clearly state that conditions are not selected yet');
	button(collect(rulesHost, (n) => n.tag === 'div' && n.getAttribute('data-rule-id') === 'rule_3')[0], 'Удалить правило').click();
	parsed = JSON.parse(jsonArea.value);
	assert.strictEqual(parsed.rules.length, 2, 'deleting a rule must remove it from the ordered model');

	// JSON edit updates the visual editor and the rule list.
	const fromJSON = {
		id: 'prf_work', name: 'From JSON', mode: 'selective', default_action: 'proxy',
		domain_strategy: 'IPOnDemand', revision: 3, state: 'saved',
		rules: [{ id: 'jr1', action: 'block', domain_suffixes: ['json.example'], geosite: { dataset_id: 'system_geosite', category: 'youtube' } }]
	};
	jsonArea.value = JSON.stringify(fromJSON);
	jsonArea.dispatchEvent('change');
	assert.strictEqual(nameInput.value, 'From JSON');
	assert.strictEqual(defaultSelect.value, 'proxy');
	assert.strictEqual(strategySelect.value, 'IPOnDemand');
	assert.ok(collect(rulesHost, (n) => n.getAttribute('data-rule-id') === 'jr1').length === 1,
		'JSON rules must be rendered in the visual editor');
	const catOptions = collect(rulesHost, (n) => n.tag === 'select' && n.getAttribute('data-geo-category') === 'geosite')
		.flatMap((s) => collect(s, (o) => o.tag === 'option').map((o) => o.getAttribute('value')));
	assert.ok(catOptions.indexOf('youtube') >= 0, 'GeoSite categories must be supplied to the visual editor');

	// Invalid JSON is reported and does not overwrite the visual model.
	jsonArea.value = '{ broken';
	jsonArea.dispatchEvent('change');
	assert.ok(nameInput.value === 'From JSON', 'invalid JSON must not overwrite the visual model');
	assert.ok(jsonArea.parent && jsonArea.parent.children.some((c) => c.getAttribute('class') === 'alert-message danger' && text(c).length > 0),
		'invalid JSON must show an inline error');

	// Apply shows the exact D-56 warning before confirmation. Cancel must not
	// call Apply; confirmation calls the existing transactional endpoint once.
	const applyWarning = 'Изменения политики могут прервать установленные соединения: применение профиля маршрутизации перезапускает Xray с новой конфигурацией. Новые соединения после успешного применения используют новую политику. Текущая конфигурация сохраняется до успешной проверки новой конфигурации.';
	const appliesBeforeCancel = calls.filter((c) => c.key === 'vpnmanager.profiles.apply').length;
	confirmResult = false;
	button(workRow, 'Применить').click();
	await tick();
	assert.strictEqual(confirmations[confirmations.length - 1], applyWarning,
		'Apply confirmation must use the exact D-56 warning text');
	assert.strictEqual(calls.filter((c) => c.key === 'vpnmanager.profiles.apply').length, appliesBeforeCancel,
		'cancelling Apply must not call vpnmanager.profiles.apply');
	const appliesBeforeConfirm = calls.filter((c) => c.key === 'vpnmanager.profiles.apply').length;
	confirmResult = true;
	button(workRow, 'Применить').click();
	await tick();
	assert.strictEqual(calls.filter((c) => c.key === 'vpnmanager.profiles.apply').length, appliesBeforeConfirm + 1,
		'confirmed Apply must call vpnmanager.profiles.apply exactly once');
	const applyCall = calls.filter((c) => c.key === 'vpnmanager.profiles.apply').pop();
	assert.ok(applyCall, 'Apply must call vpnmanager.profiles.apply');
	assert.deepStrictEqual(applyCall.args, ['prf_work', 7]);

	// HAPP and provider JSON preview/import use the same normalized import path
	// and pass explicit RouteOrder and URL confirmation.
	const happLink = findById(tree, 'vpnmanager-happ-link');
	const happOrder = findById(tree, 'vpnmanager-happ-order');
	const happConfirm = findById(tree, 'vpnmanager-happ-confirm');
	assert.ok(happLink && happOrder && happConfirm, 'HAPP/JSON import controls are required');
	assert.ok(text(tree).indexOf('RoscomVPN DEFAULT.JSON') >= 0, 'provider JSON input must be described');
	happLink.value = 'happ://routing/onadd/AAA';
	happOrder.value = 'proxy-direct-block';
	button(tree, 'Предпросмотр импорта').click();
	await tick();
	let previewCall = calls.filter((c) => c.key === 'vpnmanager.profiles.happ_preview').pop();
	assert.deepStrictEqual(previewCall.args, ['happ://routing/onadd/AAA', 'proxy-direct-block', '']);
	assert.ok(button(tree, 'Импортировать профиль'), 'import button is required');
	assert.ok(collect(tree, (n) => text(n).indexOf('FakeDNS is deferred') >= 0).length > 0,
		'import diagnostics must be shown');

	// HAPP preview must classify imported, deferred, unsupported and attention
	// information in user language, keeping raw diagnostics in closed details.
	const happReport = findById(tree, 'vpnmanager-happ-report');
	assert.ok(happReport, 'HAPP report host is required');
	const happText = text(happReport);
	assert.ok(happText.indexOf('Будет импортировано') >= 0, 'import preview must name imported information');
	assert.ok(happText.indexOf('Отложено') >= 0, 'import preview must name deferred information');
	assert.ok(happText.indexOf('Не поддерживается / не сохраняется') >= 0, 'import preview must name unsupported information');
	assert.ok(happText.indexOf('Требует внимания') >= 0, 'import preview must name attention items');
	const importedBlock = collect(happReport, (n) => n.tag === 'section' &&
		(n.getAttribute('class') || '').indexOf('vpm-happ-imported') >= 0)[0];
	const deferredBlock = collect(happReport, (n) => n.tag === 'section' &&
		(n.getAttribute('class') || '').indexOf('vpm-happ-deferred') >= 0)[0];
	const unsupportedBlock = collect(happReport, (n) => n.tag === 'section' &&
		(n.getAttribute('class') || '').indexOf('vpm-happ-unsupported') >= 0)[0];
	const attentionBlock = collect(happReport, (n) => n.tag === 'section' &&
		(n.getAttribute('class') || '').indexOf('vpm-happ-attention') >= 0)[0];
	assert.ok(importedBlock && deferredBlock && unsupportedBlock && attentionBlock,
		'all four classification sections are required');
	assert.ok(text(importedBlock).indexOf('Название профиля') >= 0 &&
		text(importedBlock).indexOf('Определение IP по домену') >= 0 &&
		text(importedBlock).indexOf('FakeDNS') < 0,
		'imported block must contain represented profile fields, not deferred ones');
	assert.ok(text(deferredBlock).indexOf('FakeDNS') >= 0 && text(deferredBlock).indexOf('DNS') >= 0 &&
		text(deferredBlock).indexOf('UseChunkFiles') < 0,
		'deferred block must contain recognized-but-unapplied fields only');
	assert.ok(text(unsupportedBlock).indexOf('UseChunkFiles') >= 0 &&
		text(unsupportedBlock).indexOf('FakeDNS') < 0,
		'unsupported block must identify information that will not be preserved');
	assert.ok(text(attentionBlock).indexOf('GeoData') >= 0 && text(attentionBlock).indexOf('Порядок групп') >= 0,
		'attention block must explain confirmation and route-order requirements');
	[importedBlock, deferredBlock, unsupportedBlock, attentionBlock].forEach((block) => {
		assert.ok(text(block).indexOf('https://thirdparty.example/geosite.dat') < 0,
			'raw source URLs must stay out of the primary import summary blocks');
	});
	const rawReportDetails = collect(happReport, (n) => n.tag === 'details')[0];
	assert.ok(rawReportDetails && rawReportDetails.getAttribute('open') === null &&
		text(rawReportDetails).indexOf('FakeDNS is deferred') >= 0 &&
		text(rawReportDetails).indexOf('https://thirdparty.example/geosite.dat') >= 0,
		'raw parser diagnostics and source URLs must remain in closed technical details');

	happLink.value = '{"Name":"Provider JSON"}';
	button(tree, 'Предпросмотр импорта').click();
	await tick();
	previewCall = calls.filter((c) => c.key === 'vpnmanager.profiles.happ_preview').pop();
	assert.deepStrictEqual(previewCall.args, ['', 'proxy-direct-block', '{"Name":"Provider JSON"}']);
	happLink.value = 'happ://routing/onadd/AAA';
	// Confirmation behavior: without the explicit URL confirmation the import
	// must stop with a warning and must not show success or edit the profile.
	happConfirm.checked = false;
	const notifyMark = notifications.length;
	const importsBefore = calls.filter((c) => c.key === 'vpnmanager.profiles.happ_import').length;
	button(tree, 'Импортировать профиль').click();
	await tick();
	assert.strictEqual(calls.filter((c) => c.key === 'vpnmanager.profiles.happ_import').length, importsBefore + 1,
		'import must call the backend even when confirmation is needed');
	const unconfirmedCall = calls.filter((c) => c.key === 'vpnmanager.profiles.happ_import').pop();
	assert.deepStrictEqual(unconfirmedCall.args, ['happ://routing/onadd/AAA', 'proxy-direct-block', false, '']);
	const confirmNotes = notifications.slice(notifyMark);
	assert.ok(confirmNotes.some((n) => n.kind === 'warning' && n.text.indexOf('Подтвердите') >= 0),
		'unconfirmed URL sources must produce an explicit confirmation warning');
	assert.ok(!confirmNotes.some((n) => n.kind === 'info' && n.text.indexOf('Профиль импортирован') >= 0),
		'unconfirmed import must not report success');
	assert.ok(text(findById(tree, 'vpnmanager-happ-report')).indexOf('GeoData URL требуют явного подтверждения') >= 0,
		'unconfirmed import report must explain why confirmation is required');
	happConfirm.checked = true;
	const confirmedMark = notifications.length;
	button(tree, 'Импортировать профиль').click();
	await tick();
	const importCall = calls.filter((c) => c.key === 'vpnmanager.profiles.happ_import').pop();
	assert.deepStrictEqual(importCall.args, ['happ://routing/onadd/AAA', 'proxy-direct-block', true, '']);
	const confirmedNotes = notifications.slice(confirmedMark);
	assert.ok(confirmedNotes.some((n) => n.kind === 'warning' && n.text.indexOf('GeoData') >= 0),
		'HAPP import with missing GeoData must warn instead of reporting plain success');
	assert.ok(!confirmedNotes.some((n) => n.kind === 'info' && n.text === 'Профиль импортирован и сохранён.'),
		'import with pending GeoData must not show a clean success notification');
	assert.ok(collect(tree, (n) => text(n).indexOf('PENDING GeoData') >= 0).length > 0,
		'HAPP diagnostics must show pending GeoData datasets');
	const finalReportText = text(findById(tree, 'vpnmanager-happ-report'));
	assert.ok(finalReportText.indexOf('Не хватает наборов GeoData') >= 0 &&
		finalReportText.indexOf('локальный файл не установлен') >= 0 &&
		finalReportText.indexOf('Будет импортировано') >= 0 &&
		finalReportText.indexOf('Отложено') >= 0,
		'confirmed import result must keep the same user-facing classification as preview');

	// Shared GeoData library UI: provenance, references, deletion guards and URL registration.
	const pageText = text(tree);
	assert.ok(pageText.indexOf('Библиотека GeoData') >= 0);
	assert.ok(pageText.indexOf('GeoIP (system_geoip)') >= 0 && pageText.indexOf('Work / rule_2') >= 0,
		'library must show datasets and profile references');
	const sysRow = collect(tree, (n) => n.tag === 'tr' && text(n).indexOf('GeoIP (system_geoip)') >= 0)[0];
	assert.ok(sysRow && !button(sysRow, 'Удалить'), 'system dataset must have no delete action');
	const userRow = collect(tree, (n) => n.tag === 'tr' && text(n).indexOf('User Site (user_site)') >= 0)[0];
	assert.ok(userRow && button(userRow, 'Удалить'), 'user dataset must offer deletion');
	assert.ok(button(userRow, 'Скачать'), 'URL-backed user dataset must offer explicit Download');
	button(userRow, 'Скачать').click();
	await tick();
	const downloadCall = calls.filter((c) => c.key === 'vpnmanager.profiles.geodata_download').pop();
	assert.deepStrictEqual(downloadCall.args, ['user_site']);
	assert.ok(notifications.some((n) => n.text.indexOf('загружен и опубликован') >= 0),
		'Download success must be reported explicitly');
	button(userRow, 'Удалить').click();
	await tick();
	const deleteCall = calls.filter((c) => c.key === 'vpnmanager.profiles.geodata_delete').pop();
	assert.deepStrictEqual(deleteCall.args, ['user_site', true]);
	const urlInput = collect(tree, (n) => n.tag === 'input' && n.getAttribute('placeholder') === 'https://example.org/geoip.dat.gz')[0];
	const geoNameInput = collect(tree, (n) => n.tag === 'input' && n.getAttribute('placeholder') === 'название набора')[0];
	assert.ok(urlInput && geoNameInput, 'URL registration inputs are required');
	geoNameInput.value = 'New Set';
	urlInput.value = 'https://example.org/custom.dat.gz';
	button(tree, 'Зарегистрировать URL').click();
	await tick();
	const registerCall = calls.filter((c) => c.key === 'vpnmanager.profiles.geodata_register_url').pop();
	assert.deepStrictEqual(registerCall.args, ['', 'New Set', 'geoip', '', 'https://example.org/custom.dat.gz']);
	assert.ok(button(tree, 'Импортировать .dat'), 'local .dat import button is required');
	assert.ok(collect(tree, (n) => n.tag === 'input' && n.getAttribute('type') === 'file').length === 1, 'local .dat file input is required');

	console.log('PASS LuCI routing editor (visual/JSON sync, GeoData, HAPP, transactional apply)');
}

main().catch((err) => {
	console.error('FAIL LuCI routing editor:', err && err.message ? err.message : err);
	process.exit(1);
});
