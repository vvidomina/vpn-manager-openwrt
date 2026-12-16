#!/usr/bin/env node
'use strict';

/*
 * Automated checks of LuCI RPC error handling for the profiles and overview
 * views. The views run in a small sandbox with stubbed LuCI globals.
 *
 * Covered:
 *   - profiles.list success with profiles and assignments;
 *   - profiles.list success with a valid empty result;
 *   - profiles.list failure: error page, no profile or assignment editing;
 *   - servers.list failure on the profiles page: no assignment editing;
 *   - status failure on the profiles page: explicit unavailable state, not
 *     "Xray is not running", profile editing still available;
 *   - overview status: applied, pending_reconnect, unknown, not_applied;
 *   - overview status failure: explicit unavailable state, never "stopped";
 *   - overview status without a process or selection block: "no data".
 *
 * It does not run a browser or uhttpd/rpcd.
 */

const fs = require('fs');
const path = require('path');
const vm = require('vm');
const assert = require('assert');
const { applyExpect, loadViewModule } = require('./rpc-sandbox');

const VIEWS = {
	profiles: path.join(__dirname, '..', '..', 'luci', 'htdocs', 'luci-static',
		'resources', 'view', 'vpnmanager', 'profiles.js'),
	overview: path.join(__dirname, '..', '..', 'luci', 'htdocs', 'luci-static',
		'resources', 'view', 'vpnmanager', 'overview.js')
};

function element(tag, attrs, children) {
	const el = { tag, attrs: attrs || {}, children: [], parent: null };
	el.appendChild = (child) => {
		if (child == null) return child;
		el.children.push(child);
		if (child && typeof child === 'object') child.parent = el;
		return child;
	};
	const list = Array.isArray(children) ? children : (children == null ? [] : [children]);
	list.forEach(el.appendChild);
	return el;
}

function text(node) {
	if (node == null) return '';
	if (typeof node === 'string' || typeof node === 'number') return String(node);
	return (node.children || []).map(text).join('');
}

function walk(node, visit) {
	if (!node || typeof node !== 'object') return;
	visit(node);
	(node.children || []).forEach((child) => walk(child, visit));
}

function collect(node, predicate) {
	const out = [];
	walk(node, (n) => { if (predicate(n)) out.push(n); });
	return out;
}

function hasButton(tree, label) {
	return collect(tree, (n) => n.tag === 'button' && text(n) === label).length > 0;
}

async function renderView(kind, handlers) {
	const srcPath = VIEWS[kind];
	const src = fs.readFileSync(srcPath, 'utf8');
	const calls = [];

	// The handler result is passed through the same `expect` transformation
	// as the target LuCI 25.12 rpc.js. Returning it directly would hide a
	// declaration/consumer mismatch (see analysis/117).
	const rpc = {
		declare(cfg) {
			return function () {
				const key = cfg.object + '.' + cfg.method;
				calls.push(key);
				const handler = handlers[key];
				return Promise.resolve().then(() => (handler ? handler() : {}))
					.then((value) => applyExpect(value, cfg.expect));
			};
		}
	};

	const sandbox = {
		view: { extend: (def) => def },
		rpc,
		ui: { addNotification: () => {} },
		E: element,
		_: (value) => String(value),
		L: { resolveDefault: (value, fallback) => Promise.resolve(value == null ? fallback : value) },
		window: { setTimeout: () => {}, location: { reload: () => {} }, confirm: () => true, scrollTo: () => {} },
		console
	};
	sandbox.datetime = loadViewModule('view.vpnmanager.datetime', {
		'luci.getTimezones': () => ({})
	});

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
	return { tree, text: text(tree), calls };
}

const LIST_OK = {
	items: [
		{ id: 'prf_default', name: 'Default', route_order: ['direct', 'proxy'], lists: { direct: [], proxy: [] }, revision: 1, state: 'saved', restricted: false, builtin: true },
		{ id: 'prf_work', name: 'Work', route_order: ['proxy', 'direct'], lists: { direct: [], proxy: [] }, revision: 1, state: 'saved', restricted: false, builtin: false }
	],
	assignments: [{ server_id: 'srv_1', profile_id: 'prf_default' }]
};

const SERVERS_OK = {
	total: 1,
	items: [{ id: 'srv_1', name: 'Node A', host: 'a.example', port: 443, restricted: false }]
};

const STRATEGY_OK = { strategy: 'random', mode: 'auto' };

// findSelect returns the select control that offers a specific option value.
function findSelect(tree, optionValue) {
	let found = null;
	(function visit(node) {
		if (!node || typeof node !== 'object' || found) return;
		if (node.tag === 'select' && (node.children || []).some(
			(child) => child && child.attrs && child.attrs.value === optionValue)) {
			found = node;
		}
		(node.children || []).forEach(visit);
	})(tree);
	return found;
}

function profilesHandlers(overrides) {
	return Object.assign({
		'vpnmanager.profiles.list': () => LIST_OK,
		'vpnmanager.servers.list': () => SERVERS_OK,
		'vpnmanager.status': () => ({ selection: { application_state: 'not_applied' } })
	}, overrides || {});
}

function overviewHandlers(overrides) {
	return Object.assign({
		'vpnmanager.status': () => ({
			state: 'ACTIVE',
			process: { running: true, pid: 4211 },
			selection: { application_state: 'applied', strategy: 'random', mode: 'auto', applied: { profile_id: 'prf_default', servers: 1 } }
		}),
		'vpnmanager.servers.list': () => SERVERS_OK,
		'vpnmanager.servers.get_strategy': () => STRATEGY_OK
	}, overrides || {});
}

async function main() {
	// 1. profiles.list success with data: rows and editing are available.
	const loaded = await renderView('profiles', profilesHandlers());
	assert.ok(loaded.calls.indexOf('vpnmanager.profiles.list') >= 0, 'profiles.list must be called');
	assert.ok(loaded.text.indexOf('Work') >= 0, 'saved profiles must be shown');
	assert.ok(hasButton(loaded.tree, 'Изменить'), 'profile editing must be available');
	assert.ok(hasButton(loaded.tree, 'Назначить'), 'assignment editing must be available');
	assert.ok(loaded.text.indexOf('Не удалось загрузить') < 0, 'no load error on success');

	// 2. profiles.list success with a valid empty result: a real empty state.
	const empty = await renderView('profiles', profilesHandlers({
		'vpnmanager.profiles.list': () => ({ items: [], assignments: [] })
	}));
	assert.ok(empty.text.indexOf('Не удалось загрузить') < 0, 'an empty result is not an error');
	assert.ok(hasButton(empty.tree, 'Сохранить'), 'creating the first profile must stay possible');
	assert.ok(empty.text.indexOf('Сохранённые профили') >= 0, 'the profiles section must still render');

	// 3. profiles.list failure: no data is rendered and nothing can be edited.
	const listFailed = await renderView('profiles', profilesHandlers({
		'vpnmanager.profiles.list': () => Promise.reject(new Error('VM_ERR_STORAGE: saved assignments cannot be read'))
	}));
	assert.ok(listFailed.text.indexOf('Не удалось загрузить профили и назначения') >= 0,
		'a failed profiles.list must show an error');
	assert.ok(listFailed.text.indexOf('VM_ERR_STORAGE') >= 0, 'the RPC error must be preserved');
	assert.ok(!hasButton(listFailed.tree, 'Сохранить'), 'profile editing must be unavailable without data');
	assert.ok(!hasButton(listFailed.tree, 'Изменить'), 'profile editing must be unavailable without data');
	assert.ok(!hasButton(listFailed.tree, 'Назначить'), 'assignment editing must be unavailable without data');

	// 4. servers.list failure: assignments are unavailable, profiles stay editable.
	const serversFailed = await renderView('profiles', profilesHandlers({
		'vpnmanager.servers.list': () => Promise.reject(new Error('VM_ERR_STORAGE: server list unavailable'))
	}));
	assert.ok(serversFailed.text.indexOf('Не удалось загрузить серверы') >= 0,
		'a failed servers.list must show an error');
	assert.ok(!hasButton(serversFailed.tree, 'Назначить'), 'assignment editing must be disabled');
	assert.ok(hasButton(serversFailed.tree, 'Сохранить'), 'profile editing is independent of the server list');

	// 5. status failure on the profiles page: explicit unavailable state.
	const statusFailed = await renderView('profiles', profilesHandlers({
		'vpnmanager.status': () => Promise.reject(new Error('ubus request failed'))
	}));
	assert.ok(statusFailed.text.indexOf('Состояние применения недоступно') >= 0,
		'a failed status must be reported as unavailable');
	assert.ok(statusFailed.text.indexOf('Xray не запущен') < 0,
		'a failed status must not claim that Xray is stopped');
	assert.ok(hasButton(statusFailed.tree, 'Сохранить'), 'profile editing does not depend on status');

	// 6-9. overview status states.
	const applied = await renderView('overview', overviewHandlers());
	assert.ok(applied.text.indexOf('применена') >= 0, 'applied must be presented');
	assert.ok(applied.text.indexOf('запущен') >= 0, 'a running process must be presented');
	assert.ok(applied.text.indexOf('недоступно') < 0, 'no error on success');
	const appliedStrategy = findSelect(applied.tree, 'roundRobin');
	assert.ok(appliedStrategy, 'the strategy selector must render');
	assert.ok(!appliedStrategy.attrs.disabled, 'the strategy selector must be enabled with loaded state');
	const appliedOverride = findSelect(applied.tree, '');
	assert.ok(appliedOverride, 'the override selector must render');
	assert.ok(!appliedOverride.attrs.disabled, 'the override selector must be enabled with loaded state');

	const pending = await renderView('overview', overviewHandlers({
		'vpnmanager.status': () => ({
			state: 'ACTIVE',
			process: { running: true, pid: 4211 },
			selection: { application_state: 'pending_reconnect', strategy: 'random', mode: 'auto', applied: { profile_id: 'prf_default', servers: 1 } }
		})
	}));
	assert.ok(pending.text.indexOf('Сохранённые настройки не действуют') >= 0, 'pending must be presented');
	assert.ok(pending.text.indexOf('не применены') >= 0, 'pending must say saved changes are not applied');

	const unknown = await renderView('overview', overviewHandlers({
		'vpnmanager.status': () => ({
			state: 'ACTIVE',
			process: { running: true, pid: 4211 },
			selection: { application_state: 'unknown', strategy: 'random', mode: 'auto' }
		})
	}));
	assert.ok(unknown.text.indexOf('неизвестно после перезапуска демона') >= 0, 'unknown must be presented');
	assert.ok(unknown.text.indexOf('применена') < 0, 'unknown must not claim applied');

	const notApplied = await renderView('overview', overviewHandlers({
		'vpnmanager.status': () => ({
			state: 'READY',
			process: { running: false },
			selection: { application_state: 'not_applied', strategy: 'random', mode: 'auto' }
		})
	}));
	assert.ok(notApplied.text.indexOf('нет; Xray не запущен') >= 0, 'not_applied must be presented');
	assert.ok(notApplied.text.indexOf('остановлен') >= 0, 'a stopped process must be presented');

	// 10. overview status failure: explicit error, never a stopped engine.
	const overviewFailed = await renderView('overview', overviewHandlers({
		'vpnmanager.status': () => Promise.reject(new Error('ubus request failed'))
	}));
	assert.ok(overviewFailed.text.indexOf('Состояние VPN Manager недоступно') >= 0,
		'a failed status must show an explicit error');
	assert.ok(overviewFailed.text.indexOf('ubus request failed') >= 0, 'the RPC error must be preserved');
	assert.ok(overviewFailed.text.indexOf('остановлен') < 0,
		'a failed status must not claim that Xray is stopped');
	assert.ok(overviewFailed.text.indexOf('применена') < 0,
		'a failed status must not claim an applied configuration');
	assert.ok(overviewFailed.text.indexOf('Сохранённые настройки не действуют') < 0,
		'a failed status must not claim pending changes');
	const failedStrategy = findSelect(overviewFailed.tree, 'leastPing');
	assert.ok(!failedStrategy || failedStrategy.attrs.disabled,
		'the strategy selector must be disabled when the state is unavailable');
	const failedOverride = findSelect(overviewFailed.tree, '');
	assert.ok(!failedOverride || failedOverride.attrs.disabled,
		'the override selector must be disabled when the state is unavailable');

	// 11. status success without process and selection blocks: no data.
	const noRuntime = await renderView('overview', overviewHandlers({
		'vpnmanager.status': () => ({ state: 'READY' })
	}));
	assert.ok(noRuntime.text.indexOf('остановлен') < 0,
		'absent process data must not be presented as stopped');
	assert.ok(noRuntime.text.indexOf('нет данных') >= 0, 'absent process data must be presented');

	console.log('PASS LuCI RPC errors (profiles list, servers list, status states and failures)');
}

main().catch((err) => {
	console.error('FAIL LuCI RPC errors:', err && err.message ? err.message : err);
	process.exit(1);
});
