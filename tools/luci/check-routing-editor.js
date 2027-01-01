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
		'vpnmanager.profiles.happ_preview': {
			report: {
				fields: [{ field: 'FakeDNS', category: 'deferred_phase7', message: 'FakeDNS is deferred to Phase 7' }],
				unsupported: ['UseChunkFiles: unsupported'], attention: [], semantic_differences: [],
				sources: [{ kind: 'geosite', url: 'https://thirdparty.example/geosite.dat', message: 'needs confirmation' }],
				needs_url_confirmation: true, needs_route_order: false
			}
		},
		'vpnmanager.profiles.happ_import': {
			id: 'prf_happ', revision: 1, profile: Object.assign({}, work, { id: 'prf_happ', name: 'HAPP imported' }),
			geodata_ready: false,
			geodata_pending: [{ dataset_id: 'happ_geosite_x', reason: 'Required local .dat is missing', next_action: 'Press Download in the Builder for this dataset or import a matching local .dat' }]
		},
		'vpnmanager.profiles.apply': { op_id: 'op_1' },
		'vpnmanager.profiles.geodata_register_url': { dataset: geodata.datasets[2] },
		'vpnmanager.profiles.geodata_download': { dataset: Object.assign({}, geodata.datasets[2], { available: true, download_state: 'ready', categories: ['custom'] }) },
		'vpnmanager.profiles.geodata_delete': { ok: true }
	};
	const rpc = {
		declare(cfg) {
			return function() {
				const key = cfg.object + '.' + cfg.method;
				calls.push({ key, args: Array.prototype.slice.call(arguments) });
				return Promise.resolve(responses[key] || {}).then((v) => applyExpect(v, cfg.expect));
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
		window: { setTimeout: () => {}, location: { reload: () => {} }, confirm: () => true, scrollTo: () => {}, btoa: (s) => Buffer.from(s, 'binary').toString('base64') },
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

	// Edit the Work profile and verify the visual editor fills the full JSON model.
	const workRow = collect(tree, (n) => n.tag === 'tr' && text(n).indexOf('Work') >= 0)[0];
	assert.ok(workRow, 'Work profile row is required');
	button(workRow, 'Изменить').click();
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

	// Apply calls the transactional endpoint with candidate config revision.
	button(workRow, 'Применить').click();
	await tick();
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
	happLink.value = '{"Name":"Provider JSON"}';
	button(tree, 'Предпросмотр импорта').click();
	await tick();
	previewCall = calls.filter((c) => c.key === 'vpnmanager.profiles.happ_preview').pop();
	assert.deepStrictEqual(previewCall.args, ['', 'proxy-direct-block', '{"Name":"Provider JSON"}']);
	happLink.value = 'happ://routing/onadd/AAA';
	happConfirm.checked = true;
	button(tree, 'Импортировать профиль').click();
	await tick();
	const importCall = calls.filter((c) => c.key === 'vpnmanager.profiles.happ_import').pop();
	assert.deepStrictEqual(importCall.args, ['happ://routing/onadd/AAA', 'proxy-direct-block', true, '']);
	assert.ok(notifications.some((n) => n.kind === 'warning' && n.text.indexOf('GeoData') >= 0),
		'HAPP import with missing GeoData must warn instead of reporting plain success');
	assert.ok(collect(tree, (n) => text(n).indexOf('PENDING GeoData') >= 0).length > 0,
		'HAPP diagnostics must show pending GeoData datasets');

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
