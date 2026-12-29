#!/usr/bin/env node
'use strict';

/*
 * Regression tests for the Task 118 UI findings:
 *
 *   118-m1  a null optional child is rendered as the literal text "null";
 *   118-m2  a transport error shows a JavaScript stack trace to the user.
 *
 * The views run in the shared sandbox, whose E() now turns a null child into
 * the text "null" exactly as LuCI does. A view that passes null in a children
 * array therefore fails here.
 *
 * Covered:
 *   - overview and subscriptions empty states have no null/undefined leaf;
 *   - conditional warnings and status notes still render when their condition
 *     is true;
 *   - legitimate false and zero values still render (revision 0, servers 0,
 *     order 0, enabled false);
 *   - transport errors are reduced to their first line for all four views;
 *   - an application error envelope keeps its VM_ERR_* code;
 *   - an ordinary application error keeps its message;
 *   - no error page contains a stack frame, a source path or a newline.
 *
 * It does not run a browser, uhttpd or rpcd.
 */

const assert = require('assert');
const { collect, renderView, text } = require('./rpc-sandbox');

const ROUTE = ['admin', 'services', 'vpnmanager', 'server'];

const STACK = 'RPC call to vpnmanager/status failed with error -32000: Object not found\n' +
	'  at ClassConstructor.handleCallReply (http://192.168.1.1/luci-static/resources/rpc.js:11:3)';

function leaves(node, out) {
	out = out || [];
	if (typeof node === 'string' || typeof node === 'number' || typeof node === 'boolean')
		out.push(String(node));
	else if (node && node.children)
		node.children.forEach((child) => leaves(child, out));
	return out;
}

function assertNoNull(tree, label) {
	const bad = leaves(tree).filter((value) => value === 'null' || value === 'undefined');
	assert.deepStrictEqual(bad, [], label + ' must not render a null/undefined leaf');
}

function assertCleanError(result, label) {
	assert.ok(result.text.indexOf('\n') < 0, label + ' must not contain a newline');
	assert.ok(result.text.indexOf(' at ') < 0, label + ' must not contain a stack frame');
	assert.ok(result.text.indexOf('luci.js') < 0, label + ' must not contain a source path');
	assert.ok(result.text.indexOf('rpc.js') < 0, label + ' must not contain a source path');
	assertNoNull(result.tree, label);
}

function overviewHandlers(overrides) {
	return Object.assign({
		'vpnmanager.status': () => ({
			state: 'DISABLED_BY_USER',
			process: { running: false, pid: 0 },
			selection: {
				application_state: 'not_applied',
				strategy: 'random',
				mode: 'auto'
			}
		}),
		'vpnmanager.servers.list': () => ({ total: 0, items: [] }),
		'vpnmanager.servers.get_strategy': () => ({ strategy: 'random', mode: 'auto' }),
		'vpnmanager.config.get': () => ({
			revision: 5, candidate_revision: 5,
			settings: { direct_on_failure: true },
			candidate_state: 'unchanged', confirmed_state: 'confirmed', confirmed_revision: 5,
			runtime: { process_running: false, application_state: 'not_applied', applied_revision: null }
		})
	}, overrides || {});
}

function subscriptionHandlers(overrides) {
	return Object.assign({
		'vpnmanager.subscriptions.list': () => ({ items: [] }),
		'vpnmanager.subscriptions.get_autoupdate': () => ({ enabled: false, interval_hours: 24 })
	}, overrides || {});
}

function profilesHandlers(overrides) {
	return Object.assign({
		'vpnmanager.profiles.list': () => ({
			items: [{
				id: 'prf_default', name: 'Default', route_order: ['direct', 'proxy'],
				lists: { direct: [], proxy: [] }, revision: 0, state: 'saved',
				restricted: false, builtin: true
			}],
			assignments: []
		}),
		'vpnmanager.servers.list': () => ({ total: 0, items: [] }),
		'vpnmanager.status': () => ({ selection: { application_state: 'not_applied' } })
	}, overrides || {});
}

async function main() {
	// 1. Overview empty state: no server, no pending note, no fallback note.
	const overview = await renderView('overview', overviewHandlers());
	assertNoNull(overview.tree, 'overview empty state');
	assert.ok(overview.text.indexOf('остановлен') >= 0,
		'a false process.running must render as stopped, not as null');

	// 2. Overview pending note still renders when the condition is true.
	const pending = await renderView('overview', overviewHandlers({
		'vpnmanager.status': () => ({
			state: 'ACTIVE',
			process: { running: true, pid: 4211 },
			selection: {
				application_state: 'pending_reconnect',
				strategy: 'random',
				mode: 'auto',
				applied: { profile_id: 'prf_default', servers: 1 }
			}
		})
	}));
	assert.ok(pending.text.indexOf('Сохранённые настройки не действуют') >= 0,
		'the pending warning must still render');
	assertNoNull(pending.tree, 'overview pending state');

	// 3. Overview server-list warning still renders when the read fails.
	const serversFailed = await renderView('overview', overviewHandlers({
		'vpnmanager.servers.list': () => Promise.reject(new Error('VM_ERR_STORAGE: unavailable'))
	}));
	assert.ok(serversFailed.text.indexOf('Список серверов недоступен') >= 0,
		'the server-list warning must still render');
	assertNoNull(serversFailed.tree, 'overview server-list failure');

	// 4. Subscriptions empty state: no null leaf, false checkbox stays false.
	const subscriptions = await renderView('subscriptions', subscriptionHandlers());
	assertNoNull(subscriptions.tree, 'subscriptions empty state');
	const checkboxes = collect(subscriptions.tree,
		(node) => node.tag === 'input' && node.attrs && node.attrs.type === 'checkbox');
	assert.ok(checkboxes.some((input) => !input.attrs.checked),
		'a false checkbox must not be checked');
	assert.ok(subscriptions.text.indexOf('Подписок нет.') >= 0,
		'the empty subscription state must render');

	// 5. Subscriptions autoupdate warning still renders when the read fails.
	const autoFailed = await renderView('subscriptions', subscriptionHandlers({
		'vpnmanager.subscriptions.get_autoupdate': () => Promise.reject(
			new Error('VM_ERR_STORAGE: settings unavailable'))
	}));
	assert.ok(autoFailed.text.indexOf('Настройка автообновления недоступна') >= 0,
		'the autoupdate warning must still render');
	assertNoNull(autoFailed.tree, 'subscriptions autoupdate failure');

	// 6. Zero values are data, not empty values.
	const profiles = await renderView('profiles', profilesHandlers());
	assert.ok(leaves(profiles.tree).indexOf('0') >= 0,
		'a zero revision must render as 0');
	assertNoNull(profiles.tree, 'profiles with revision 0');

	const zeroServers = await renderView('subscriptions', subscriptionHandlers({
		'vpnmanager.subscriptions.list': () => ({
			items: [{
				id: 'sub_1', name: 'Main', state: 'saved', servers: 0,
				updated_at: '2026-12-13T00:00:00Z', last_error: ''
			}]
		})
	}));
	assert.ok(leaves(zeroServers.tree).indexOf('0') >= 0,
		'a zero server count must render as 0');
	assertNoNull(zeroServers.tree, 'subscriptions with zero servers');

	const detail = await renderView('server', {
		'vpnmanager.servers.get': () => ({
			server: {
				id: 'srv_1', name: 'Node A', protocol: 'vless', host: 'a.example',
				port: 443, transport: 'tcp', security: 'reality', order: 0,
				enabled: false, restricted: false, has_credentials: false
			}
		})
	}, { env: { requestpath: ROUTE.concat(['srv_1']) } });
	assert.ok(leaves(detail.tree).indexOf('0') >= 0, 'a zero order must render as 0');
	assert.ok(detail.text.indexOf('нет') >= 0, 'false flags must render as нет');
	assertNoNull(detail.tree, 'server detail with false flags');

	// 7. Transport errors: first line only, no stack, no source path.
	const overviewError = await renderView('overview', overviewHandlers({
		'vpnmanager.status': () => Promise.reject(new Error(STACK))
	}));
	assert.ok(overviewError.text.indexOf('RPC call to vpnmanager/status failed') >= 0,
		'the transport message must be shown');
	assertCleanError(overviewError, 'overview transport error');

	const profilesError = await renderView('profiles', profilesHandlers({
		'vpnmanager.profiles.list': () => Promise.reject(new Error(STACK))
	}));
	assert.ok(profilesError.text.indexOf('RPC call to vpnmanager/status failed') >= 0,
		'the transport message must be shown');
	assertCleanError(profilesError, 'profiles transport error');

	const subscriptionsError = await renderView('subscriptions', subscriptionHandlers({
		'vpnmanager.subscriptions.list': () => Promise.reject(new Error(STACK))
	}));
	assert.ok(subscriptionsError.text.indexOf('RPC call to vpnmanager/status failed') >= 0,
		'the transport message must be shown');
	assertCleanError(subscriptionsError, 'subscriptions transport error');

	const serverError = await renderView('server', {
		'vpnmanager.servers.get': () => Promise.reject(new Error(STACK))
	}, { env: { requestpath: ROUTE.concat(['srv_1']) } });
	assert.ok(serverError.text.indexOf('RPC call to vpnmanager/status failed') >= 0,
		'the transport message must be shown');
	assertCleanError(serverError, 'server transport error');

	// 8. Application error envelope keeps its code and message.
	const envelope = await renderView('server', {
		'vpnmanager.servers.get': () => ({
			code: 'VM_ERR_NOT_FOUND',
			message: 'unknown server'
		})
	}, { env: { requestpath: ROUTE.concat(['srv_missing']) } });
	assert.ok(envelope.text.indexOf('VM_ERR_NOT_FOUND') >= 0,
		'the application error code must be preserved');
	assert.ok(envelope.text.indexOf('unknown server') >= 0,
		'the application error message must be preserved');
	assertCleanError(envelope, 'server application error');

	// 9. An ordinary application error keeps its message.
	const ordinary = await renderView('server', {
		'vpnmanager.servers.get': () => Promise.reject(new Error('boom'))
	}, { env: { requestpath: ROUTE.concat(['srv_1']) } });
	assert.ok(ordinary.text.indexOf('boom') >= 0, 'the error message must be preserved');
	assertCleanError(ordinary, 'server ordinary error');

	// Auto-update display must follow API values, including enabled=false/interval=6.
	const autoSix = await renderView('subscriptions', subscriptionHandlers({
		'vpnmanager.subscriptions.get_autoupdate': () => ({ enabled: false, interval_hours: 6 })
	}));
	const autoCheckboxes = collect(autoSix.tree,
		(node) => node.tag === 'input' && node.attrs && node.attrs.type === 'checkbox');
	assert.ok(autoCheckboxes.some((input) => !input.attrs.checked),
		'auto-update checkbox must be unchecked when enabled=false');
	const sixOptions = collect(autoSix.tree,
		(node) => node.tag === 'option' && node.attrs && node.attrs.value === '6');
	assert.ok(sixOptions.some((opt) => opt.attrs.selected === 'selected' || opt.attrs.selected === true),
		'interval 6 must be selected when interval_hours=6');
	assertNoNull(autoSix.tree, 'subscriptions auto-update six');

	console.log('PASS LuCI UI hygiene (null children, falsy values, error text)');
}

main().catch((err) => {
	console.error('FAIL LuCI UI hygiene:', err && err.message ? err.message : err);
	process.exit(1);
});
