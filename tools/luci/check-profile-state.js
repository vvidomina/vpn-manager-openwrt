#!/usr/bin/env node
'use strict';

/*
 * Automated check of the LuCI applied/pending presentation on the profiles page.
 *
 * The view is run in a small sandbox with stubbed LuCI globals. The check uses
 * the same API fields the daemon returns and verifies that:
 *   - the page reads vpnmanager.status;
 *   - pending_reconnect is shown as a warning that saved changes are inactive;
 *   - applied is shown as a confirmed running configuration;
 *   - unknown after a daemon restart is not presented as applied;
 *   - a stopped engine is presented as not active;
 *   - profile state labels follow the returned state strings.
 *
 * It does not run a browser or uhttpd/rpcd.
 */

const fs = require('fs');
const path = require('path');
const vm = require('vm');
const assert = require('assert');
const { applyExpect } = require('./rpc-sandbox');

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

async function renderWith(status) {
	const srcPath = path.join(__dirname, '..', '..', 'luci', 'htdocs', 'luci-static',
		'resources', 'view', 'vpnmanager', 'profiles.js');
	const src = fs.readFileSync(srcPath, 'utf8');

	const calls = [];
	const responses = {
		'vpnmanager.profiles.list': {
			items: [
				{ id: 'prf_default', name: 'Default', route_order: ['direct', 'proxy'], lists: { direct: [], proxy: [] }, revision: 2, state: status.profileState || 'saved', restricted: false }
			],
			assignments: [{ server_id: 'srv_1', profile_id: 'prf_default' }]
		},
		'vpnmanager.servers.list': {
			total: 1,
			items: [{ id: 'srv_1', name: 'Node A', host: 'a.example', port: 443, restricted: false }]
		},
		'vpnmanager.status': status.body
	};

	// The response passes through the target LuCI 25.12 `expect`
	// transformation before the view reads it (see analysis/117).
	const rpc = {
		declare(cfg) {
			return function () {
				const key = cfg.object + '.' + cfg.method;
				calls.push(key);
				return Promise.resolve(responses[key] || {})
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
		window: { setTimeout: () => {}, location: { reload: () => {} }, confirm: () => true },
		console
	};

	// LuCI translates() returns a string with a format() helper. The helper is
	// installed inside the sandbox realm, where the view's strings live.
	vm.runInNewContext(
		'String.prototype.format = function() { var args = arguments, i = 0; ' +
		'return String(this).replace(/%s/g, function() { var next = args[i++]; ' +
		'return next === undefined ? "" : String(next); }); };',
		sandbox);

	const wrapped = '(function(view, rpc, ui, E, _, L, window) {\n' + src + '\n})';
	const factory = vm.runInNewContext(wrapped, sandbox, { filename: srcPath });
	const view = factory(sandbox.view, rpc, sandbox.ui, sandbox.E, sandbox._, sandbox.L, sandbox.window);
	const data = await view.load();
	assert.ok(calls.indexOf('vpnmanager.status') >= 0, 'the page must read the application state');
	return { tree: view.render(data), text: text(view.render(data)) };
}

async function main() {
	const pending = await renderWith({
		profileState: 'pending_reconnect',
		body: {
			selection: {
				application_state: 'pending_reconnect',
				applied: { profile_id: 'prf_default', servers: 1 }
			}
		}
	});
	assert.ok(pending.text.indexOf('Сохранённые изменения не действуют') >= 0,
		'pending must be shown as inactive saved changes');
	assert.ok(pending.text.indexOf('ожидает перезапуска') >= 0,
		'the pending profile state must be labelled');

	const applied = await renderWith({
		profileState: 'applied',
		body: {
			selection: {
				application_state: 'applied',
				applied: { profile_id: 'prf_default', servers: 1 }
			}
		}
	});
	assert.ok(applied.text.indexOf('Xray использует сохранённую конфигурацию') >= 0,
		'an applied configuration must be stated');
	assert.ok(applied.text.indexOf('Сохранённые изменения не действуют') < 0,
		'an applied configuration must not show the pending warning');
	assert.ok(applied.text.indexOf('применён') >= 0, 'the applied profile state must be labelled');

	const unknown = await renderWith({
		profileState: 'saved',
		body: { selection: { application_state: 'unknown' } }
	});
	assert.ok(unknown.text.indexOf('Состояние применения неизвестно') >= 0,
		'a daemon restart must be reported as unknown');
	assert.ok(unknown.text.indexOf('Xray использует сохранённую конфигурацию') < 0,
		'an unknown state must not claim the configuration is applied');

	const stopped = await renderWith({
		profileState: 'saved',
		body: { selection: { application_state: 'not_applied' } }
	});
	assert.ok(stopped.text.indexOf('Xray не запущен') >= 0,
		'a stopped engine must be reported as not active');

	console.log('PASS LuCI profile application state (pending, applied, unknown, stopped)');
}

main().catch((err) => {
	console.error('FAIL LuCI profile application state:', err && err.message ? err.message : err);
	process.exit(1);
});
