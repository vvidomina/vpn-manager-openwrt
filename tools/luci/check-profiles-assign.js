#!/usr/bin/env node
'use strict';

/*
 * Automated check of the LuCI server/profile assignment workflow.
 *
 * The LuCI view is not an ES module: it uses the classic `'require ...'` lines
 * and ends with a top-level `return view.extend(...)`. The check runs it in a
 * small sandbox with stubbed LuCI globals and inspects the produced elements.
 *
 * It verifies:
 *   - the view loads profiles, assignments and servers;
 *   - every server gets a profile select with only permitted profiles;
 *   - the restricted server select cannot be changed;
 *   - the assign action calls vpnmanager.profiles.assign;
 *   - a refused assignment shows an error notification;
 *   - a stale assignment is shown, not hidden.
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

function collect(node, predicate) {
	const out = [];
	walk(node, (n) => { if (predicate(n)) out.push(n); });
	return out;
}

function tableRows(tree) {
	return collect(tree, (n) => n.tag === 'tr');
}

function selectIn(row) {
	const found = collect(row, (n) => n.tag === 'select');
	return found.length ? found[0] : null;
}

function buttonIn(row, label) {
	const found = collect(row, (n) => n.tag === 'button' && text(n) === label);
	return found.length ? found[0] : null;
}

async function main() {
	const srcPath = path.join(__dirname, '..', '..', 'luci', 'htdocs', 'luci-static',
		'resources', 'view', 'vpnmanager', 'profiles.js');
	const src = fs.readFileSync(srcPath, 'utf8');

	const calls = [];
	const notifications = [];
	let failAssign = false;

	const responses = {
		'vpnmanager.profiles.list': {
			items: [
				{ id: 'prf_default', name: 'Default', mode: 'global_proxy', rules: [], default_action: 'proxy', domain_strategy: 'IPIfNonMatch', revision: 1, state: 'applied', restricted: false },
				{ id: 'prf_work', name: 'Work', mode: 'selective', rules: [{ id: 'rule_1', action: 'proxy', domain_suffixes: ['example.org'] }], default_action: 'direct', domain_strategy: 'AsIs', revision: 2, state: 'saved', restricted: false },
				{ id: 'prf_restricted', name: 'Restricted', mode: 'global_proxy', rules: [], default_action: 'proxy', domain_strategy: 'IPIfNonMatch', revision: 1, state: 'applied', restricted: true }
			],
			assignments: [
				{ server_id: 'srv_1', profile_id: 'prf_default' },
				{ server_id: 'srv_gone', profile_id: 'prf_work' }
			],
			active_profile_id: 'prf_default',
			config_revision: 5
		},
		'vpnmanager.servers.list': {
			total: 2,
			items: [
				{ id: 'srv_1', name: 'Node A', host: 'a.example', port: 443, restricted: false },
				{ id: 'srv_r', name: 'Provider', host: 'p.example', port: 443, restricted: true }
			]
		}
	};

	// The response passes through the target LuCI 25.12 `expect`
	// transformation before the view reads it (see analysis/117).
	const rpc = {
		declare(cfg) {
			return function () {
				const key = cfg.object + '.' + cfg.method;
				calls.push({ key, args: Array.prototype.slice.call(arguments) });
				if (key === 'vpnmanager.profiles.assign') {
					if (failAssign) {
						const err = new Error('VM_ERR_STORAGE: assignment was not saved');
						return Promise.reject(err);
					}
					return Promise.resolve({ ok: true });
				}
				return Promise.resolve(responses[key] || {})
					.then((value) => applyExpect(value, cfg.expect));
			};
		}
	};

	// LuCI translates() returns a string with a format() helper.
	String.prototype.format = function () {
		const args = arguments;
		let i = 0;
		return String(this).replace(/%s/g, () => {
			const next = args[i++];
			return next === undefined ? '' : String(next);
		});
	};
	const translate = (value) => String(value);

	const sandbox = {
		view: { extend: (def) => def },
		rpc,
		ui: {
			addNotification: (_node, body, kind) => { notifications.push({ kind, text: text(body) }); }
		},
		E: element,
		_: translate,
		L: { resolveDefault: (value, fallback) => Promise.resolve(value == null ? fallback : value) },
		window: { setTimeout: () => {}, location: { reload: () => {} }, confirm: () => true },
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

	assert.ok(view && typeof view.render === 'function', 'the view must expose render');
	const data = await view.load();
	assert.ok(data.profiles && data.servers, 'load must return profiles and servers');
	assert.ok(calls.some((c) => c.key === 'vpnmanager.profiles.list'), 'load must read profiles');
	assert.ok(calls.some((c) => c.key === 'vpnmanager.servers.list'), 'load must read servers');

	const tree = view.render(data);
	const rows = tableRows(tree);
	const rowA = rows.find((r) => text(r).indexOf('srv_1') >= 0);
	const rowR = rows.find((r) => text(r).indexOf('srv_r') >= 0);
	assert.ok(rowA, 'a row for srv_1 is required');
	assert.ok(rowR, 'a row for the restricted server is required');

	const selectA = selectIn(rowA);
	assert.ok(selectA, 'srv_1 needs a profile select');
	const optionValues = collect(selectA, (n) => n.tag === 'option').map((o) => o.attrs.value);
	assert.ok(optionValues.indexOf('prf_default') >= 0, 'the default profile must be offered');
	assert.ok(optionValues.indexOf('prf_work') >= 0, 'a custom profile must be offered');
	assert.strictEqual(optionValues.indexOf('prf_restricted'), -1,
		'a restricted profile must not be offered to a custom server');

	const selectR = selectIn(rowR);
	assert.ok(selectR, 'the restricted server row needs a select');
	const optionR = collect(selectR, (n) => n.tag === 'option').map((o) => o.attrs.value);
	assert.deepStrictEqual(optionR, ['prf_restricted'], 'the restricted server uses only the restricted profile');
	assert.ok(selectR.attrs.disabled, 'the restricted select must be disabled');

	// Assign prf_work to srv_1 through the real handler.
	const button = buttonIn(rowA, 'Назначить');
	assert.ok(button, 'srv_1 needs an assign action');
	selectA.attrs.value = undefined;
	selectA.value = 'prf_work';
	button.attrs.click();
	await new Promise((resolve) => setImmediate(resolve));
	const assignCall = calls.filter((c) => c.key === 'vpnmanager.profiles.assign').pop();
	assert.ok(assignCall, 'the assign RPC must be called');
	assert.deepStrictEqual(assignCall.args, ['srv_1', 'prf_work']);

	// A refused assign shows an error and does not claim success.
	notifications.length = 0;
	failAssign = true;
	const buttonAgain = buttonIn(rowA, 'Назначить');
	buttonAgain.attrs.click();
	await new Promise((resolve) => setImmediate(resolve));
	assert.ok(notifications.some((n) => n.kind === 'danger'),
		'a failed assignment must show an error notification');
	assert.ok(!notifications.some((n) => n.kind === 'info'),
		'a failed assignment must not show a success notification');

	// A stale assignment is visible.
	const staleRow = rows.find((r) => text(r).indexOf('srv_gone') >= 0);
	assert.ok(staleRow, 'a stale assignment must be shown');
	assert.ok(text(staleRow).indexOf('устаревшее') >= 0, 'a stale assignment must be marked');

	console.log('PASS LuCI assignment workflow (' + rows.length + ' rows checked)');
}

main().catch((err) => {
	console.error('FAIL LuCI assignment workflow:', err && err.message ? err.message : err);
	process.exit(1);
});
