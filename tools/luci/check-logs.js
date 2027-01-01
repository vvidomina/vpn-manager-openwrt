#!/usr/bin/env node
'use strict';

/*
 * Host integration checks for the Logs LuCI view. The view runs in the shared
 * rpc-sandbox with stubbed LuCI globals and the same expect transformation as
 * LuCI 25.12 rpc.js. Covered:
 *   - menu route and read-only ACL methods;
 *   - initial list/tail/get_rotation calls and manual refresh;
 *   - all three fixed sources, line limits, empty/missing/permission/backend
 *     failures, stale data indication, rotation display;
 *   - long and multiline entries with wrapping style;
 *   - no accidental secret/stack leakage, no polling and no file controls.
 *
 * It does not run a browser, uhttpd or rpcd.
 */

const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { collect, findButton, findSelect, renderView, text } = require('./rpc-sandbox');

const ROOT = path.join(__dirname, '..', '..');
const VIEW_DIR = path.join(ROOT, 'luci', 'htdocs', 'luci-static', 'resources',
	'view', 'vpnmanager');
const STACK = 'RPC call to vpnmanager.logs/tail failed with error -32000: Object not found\n' +
	'  at ClassConstructor.handleCallReply (http://192.168.1.1/luci-static/resources/rpc.js:11:3)';

const LIST_OK = {
	files: [
		{ name: 'vpnmanager.log', size: 4096, mtime: 1797393600, available: true },
		{ name: 'access.log', size: 1024, mtime: 1797393600, available: true },
		{ name: 'error.log', size: 0, available: false }
	]
};

const ROTATION_OK = { threshold_mb: 1, last_run: '2026-12-16T04:00:00Z' };

function baseHandlers(overrides) {
	return Object.assign({
		'luci.getTimezones': () => ({
			UTC: { tzstring: 'UTC0', active: false },
			'Europe/Moscow': { tzstring: 'MSK-3', active: true }
		}),
		'vpnmanager.logs.list': () => LIST_OK,
		'vpnmanager.logs.tail': (file) => {
			if (file === 'access.log')
				return { lines: [ 'access line 1', 'access line 2' ] };
			if (file === 'error.log')
				return { lines: [] };
			return { lines: [ 'daemon line 1', 'daemon line 2' ] };
		},
		'vpnmanager.logs.get_rotation': () => ROTATION_OK
	}, overrides || {});
}

function hasLeaf(tree, value) {
	let found = false;
	(function walk(node) {
		if (node == null || found) return;
		if (typeof node === 'string' || typeof node === 'number' || typeof node === 'boolean') {
			if (String(node) === value) found = true;
			return;
		}
		(node.children || []).forEach(walk);
	})(tree);
	return found;
}

function assertNoNull(tree, label) {
	assert.ok(!hasLeaf(tree, 'null'), label + ' must not render a null leaf');
	assert.ok(!hasLeaf(tree, 'undefined'), label + ' must not render an undefined leaf');
}

async function main() {
	// 1. Artifacts: dedicated menu entry, view file and read-only ACL methods.
	const menu = JSON.parse(fs.readFileSync(path.join(ROOT, 'luci', 'menu.d',
		'luci-app-vpnmanager.json'), 'utf8'));
	const logsMenu = menu['admin/services/vpnmanager/logs'];
	assert.ok(logsMenu, 'Logs menu node must exist');
	assert.strictEqual(logsMenu.action.type, 'view');
	assert.strictEqual(logsMenu.action.path, 'vpnmanager/logs');
	const acl = JSON.parse(fs.readFileSync(path.join(ROOT, 'luci', 'acl.d',
		'luci-app-vpnmanager.json'), 'utf8'));
	for (const group of Object.keys(acl)) {
		const read = (((acl[group] || {}).read || {}).ubus || {})['vpnmanager.logs'];
		if (group.indexOf('luci-app-vpnmanager') === 0) {
			assert.deepStrictEqual(read, [ 'list', 'tail', 'get_rotation' ],
				group + ' must grant exactly the three read-only logs methods');
			assert.deepStrictEqual((((acl[group] || {}).read || {}).ubus || {})['luci'],
				[ 'getTimezones' ], group + ' must grant only read-only luci.getTimezones');
			assert.ok(!((((acl[group] || {}).write || {}).ubus) || {})['vpnmanager.logs'],
				group + ' must not grant write methods for logs');
		}
	}
	const source = fs.readFileSync(path.join(VIEW_DIR, 'logs.js'), 'utf8');
	assert.ok(source.indexOf('setInterval') < 0 && source.indexOf('setTimeout') < 0,
		'Logs view must not poll on a timer');
	assert.ok(source.indexOf('console.') < 0, 'Logs view must not write client debug output');
	assert.ok(source.indexOf("type: 'file'") < 0 && source.indexOf('cbi-input-file') < 0,
		'Logs view must not expose a file picker');

	// 2. Initial load: list + tail(default) + rotation, rendered entries.
	const initial = await renderView('logs', baseHandlers());
	const keys = initial.calls.map((c) => c.key);
	assert.ok(keys.indexOf('vpnmanager.logs.list') >= 0, 'list must be called');
	assert.ok(keys.indexOf('vpnmanager.logs.tail') >= 0, 'tail must be called');
	assert.ok(keys.indexOf('vpnmanager.logs.get_rotation') >= 0, 'get_rotation must be called');
	const tailCall = initial.calls.find((c) => c.key === 'vpnmanager.logs.tail');
	assert.deepStrictEqual(tailCall.args, [ 'vpnmanager.log', 20 ]);
	assert.ok(initial.text.indexOf('VPN Manager (журнал демона)') >= 0, 'source label');
	assert.ok(initial.text.indexOf('daemon line 1') >= 0, 'entries shown');
	assert.ok(initial.text.indexOf('Порог ротации: 1 МБ') >= 0, 'rotation threshold shown');
	assert.ok(initial.text.indexOf('16.12.2026 07:00:00 UTC+3') >= 0,
		'last rotation shown in router timezone');
	assert.ok(initial.text.indexOf('изменение: 16.12.2026 07:00:00 UTC+3') >= 0,
		'file mtime shown in router timezone');
	assert.ok(initial.text.indexOf('2026-12-16T04:00:00Z') < 0,
		'raw ISO timestamp must not be displayed');
	assert.ok(initial.text.indexOf('только вручную') >= 0, 'manual refresh explained');
	const offsetRotation = await renderView('logs', baseHandlers({
		'vpnmanager.logs.get_rotation': () => ({ threshold_mb: 1, last_run: '2026-12-16T20:00:00+03:00' })
	}));
	assert.ok(offsetRotation.text.indexOf('Последний запуск: 16.12.2026 20:00:00 UTC+3') >= 0,
		'router-local rotation instant must display the original wall time');
	assert.ok(offsetRotation.text.indexOf('23:00:00') < 0,
		'corrected rotation display must not show the old +3 shift');
	assert.ok(hasLeaf(initial.tree, '20') && hasLeaf(initial.tree, '50') && hasLeaf(initial.tree, '100'),
		'line limits 20/50/100 must be offered');
	const sourceSelect = findSelect(initial.tree, 'vpnmanager.log');
	const linesSelect = findSelect(initial.tree, '100');
	assert.ok(sourceSelect && linesSelect, 'source and line selects must exist');
	const listedValues = (linesSelect.children || []).map((o) => o.getAttribute('value'));
	assert.deepStrictEqual(listedValues, [ '20', '50', '100' ]);
	assertNoNull(initial.tree, 'initial logs render');

	// 3. Each fixed source and the line limit reach the backend.
	let current = initial;
	const accessSelect = findSelect(current.tree, 'access.log');
	accessSelect.value = 'access.log';
	await accessSelect.dispatchEvent('change');
	const accessCall = current.calls.filter((c) => c.key === 'vpnmanager.logs.tail').pop();
	assert.deepStrictEqual(accessCall.args, [ 'access.log', 20 ]);
	assert.ok(text(current.tree).indexOf('access line 1') >= 0, 'access log shown');

	const errorSelect = findSelect(current.tree, 'error.log');
	errorSelect.value = 'error.log';
	await errorSelect.dispatchEvent('change');
	const errorCall = current.calls.filter((c) => c.key === 'vpnmanager.logs.tail').pop();
	assert.deepStrictEqual(errorCall.args, [ 'error.log', 20 ]);
	assert.ok(text(current.tree).indexOf('Журнал Xray: журнал ошибок отсутствует или ещё не создан.') >= 0 ||
		text(current.tree).indexOf('отсутствует') >= 0, 'unavailable source metadata shown');

	const lines100 = findSelect(current.tree, '100');
	lines100.value = '100';
	await lines100.dispatchEvent('change');
	const limitCall = current.calls.filter((c) => c.key === 'vpnmanager.logs.tail').pop();
	assert.deepStrictEqual(limitCall.args, [ 'error.log', 100 ]);
	assert.ok(text(current.tree).indexOf('Записей нет. Журнал пуст.') >= 0, 'empty state shown');

	// 4. Manual refresh calls the backend again (no automatic timer needed).
	const beforeRefresh = current.calls.length;
	const refresh = findButton(current.tree, 'Обновить');
	assert.ok(refresh, 'Refresh button must exist');
	await refresh.click();
	assert.ok(current.calls.length > beforeRefresh, 'refresh must call the backend');
	assertNoNull(current.tree, 'after refresh');

	// 5. Missing log: VM_ERR_NOT_FOUND error state, no false empty result.
	const missing = await renderView('logs', baseHandlers({
		'vpnmanager.logs.tail': () => ({ code: 'VM_ERR_NOT_FOUND', message: 'log file not found' })
	}));
	assert.ok(missing.text.indexOf('Не удалось загрузить журнал') >= 0, 'missing error state');
	assert.ok(missing.text.indexOf('VM_ERR_NOT_FOUND') >= 0, 'missing error code kept');
	assert.ok(missing.text.indexOf('Записей нет') < 0, 'missing must not look empty');
	assertNoNull(missing.tree, 'missing state');

	// 6. Permission denied and invalid source errors are rendered clearly.
	const denied = await renderView('logs', baseHandlers({
		'vpnmanager.logs.tail': () => ({ code: 'VM_ERR_FORBIDDEN', message: 'log file is not readable' })
	}));
	assert.ok(denied.text.indexOf('Не удалось загрузить журнал') >= 0, 'permission error state');
	assert.ok(denied.text.indexOf('VM_ERR_FORBIDDEN') >= 0, 'permission error code kept');
	assertNoNull(denied.tree, 'permission state');

	const invalid = await renderView('logs', baseHandlers({
		'vpnmanager.logs.tail': () => ({ code: 'VM_ERR_INVALID_ARGUMENT', message: 'unsupported log source' })
	}));
	assert.ok(invalid.text.indexOf('VM_ERR_INVALID_ARGUMENT') >= 0, 'invalid source error shown');

	// 7. Backend unavailable: clean transport error, no stack trace/path.
	const unavailable = await renderView('logs', baseHandlers({
		'vpnmanager.logs.list': () => Promise.reject(new Error(STACK)),
		'vpnmanager.logs.tail': () => Promise.reject(new Error(STACK)),
		'vpnmanager.logs.get_rotation': () => Promise.reject(new Error(STACK))
	}));
	assert.ok(unavailable.text.indexOf('RPC call to vpnmanager.logs/tail failed') >= 0,
		'transport error shown');
	assert.ok(unavailable.text.indexOf('\n') < 0, 'no newline in error state');
	assert.ok(unavailable.text.indexOf(' at ') < 0, 'no stack frame in error state');
	assert.ok(unavailable.text.indexOf('rpc.js') < 0, 'no source path in error state');
	assertNoNull(unavailable.tree, 'backend unavailable state');

	// 8. Stale data: a failed refresh keeps the last good entries and marks them.
	let failTail = false;
	const staleHandlers = baseHandlers({
		'vpnmanager.logs.tail': (file) => {
			if (failTail)
				return { code: 'VM_ERR_INTERNAL', message: 'log file could not be read' };
			return { lines: [ 'last good line' ] };
		}
	});
	const stale = await renderView('logs', staleHandlers);
	const staleTextBefore = text(stale.tree);
	assert.ok(staleTextBefore.indexOf('last good line') >= 0, 'good data displayed first');
	failTail = true;
	await findButton(stale.tree, 'Обновить').click();
	const staleText = text(stale.tree);
	assert.ok(staleText.indexOf('Показанные данные могут быть устаревшими') >= 0,
		'stale indication must be visible');
	assert.ok(staleText.indexOf('last good line') >= 0, 'last good entries kept on failure');
	assert.ok(staleText.indexOf('VM_ERR_INTERNAL') >= 0, 'refresh error shown');
	assertNoNull(stale.tree, 'stale state');

	// 8b. Switching source clears the previous source's entries and refresh
	// timestamp; a failed request for the new source must not present the old
	// timestamp as a successful refresh of the new source.
	let switchFail = false;
	const switchHandlers = baseHandlers({
		'vpnmanager.logs.tail': (file) => {
			if (file === 'access.log' && switchFail)
				return { code: 'VM_ERR_INTERNAL', message: 'access log could not be read' };
			if (file === 'access.log')
				return { lines: [ 'access line 1' ] };
			return { lines: [ 'daemon line 1' ] };
		}
	});
	const switched = await renderView('logs', switchHandlers);
	assert.ok(text(switched.tree).indexOf('Последнее успешное обновление:') >= 0,
		'initial source shows its refresh timestamp');
	assert.ok(/\d{2}\.\d{2}\.\d{4} \d{2}:\d{2}:\d{2} UTC\+3/.test(text(switched.tree)),
		'refresh timestamp uses the shared format and router timezone');
	switchFail = true;
	const switchedSelect = findSelect(switched.tree, 'access.log');
	switchedSelect.value = 'access.log';
	await switchedSelect.dispatchEvent('change');
	const switchedText = text(switched.tree);
	assert.ok(switchedText.indexOf('daemon line 1') < 0,
		'previous source entries are cleared on source switch');
	assert.ok(switchedText.indexOf('Показанные данные могут быть устаревшими') < 0,
		'failed new source is not shown as stale data from the previous source');
	assert.ok(switchedText.indexOf('Не удалось загрузить журнал') >= 0 &&
		switchedText.indexOf('access log could not be read') >= 0,
		'new source failure is shown as an error');
	assert.ok(switchedText.indexOf('Последнее успешное обновление:') < 0,
		'previous source timestamp is cleared after source switch');
	assertNoNull(switched.tree, 'source-switch failure state');

	// 9. Rotation status failure is visible but does not hide logs.
	const rotationFailed = await renderView('logs', baseHandlers({
		'vpnmanager.logs.get_rotation': () => Promise.reject(new Error('VM_ERR_INTERNAL: unavailable'))
	}));
	assert.ok(rotationFailed.text.indexOf('Состояние ротации недоступно') >= 0,
		'rotation error must be shown');
	assert.ok(rotationFailed.text.indexOf('daemon line 1') >= 0, 'logs remain visible');

	// 10. Long and multiline entries use wrapping and bounded display style.
	const longLine = 'L'.repeat(5000);
	const large = await renderView('logs', baseHandlers({
		'vpnmanager.logs.tail': () => ({
			lines: [ longLine, 'second line', 'https://sub.example.com/sub?token=***' ]
		})
	}));
	assert.ok(large.text.indexOf(longLine) >= 0, 'long line is rendered (bounded by API)');
	assert.ok(large.text.indexOf('second line') >= 0, 'subsequent line rendered');
	const pre = [];
	(function walk(node) {
		if (!node || typeof node !== 'object') return;
		if (node.tag === 'pre') pre.push(node);
		(node.children || []).forEach(walk);
	})(large.tree);
	assert.ok(pre.length === 1, 'log output uses a pre element');
	assert.ok(pre[0].getAttribute('style').indexOf('white-space: pre-wrap') >= 0, 'log wraps long lines');
	assert.ok(pre[0].getAttribute('style').indexOf('overflow-wrap: anywhere') >= 0, 'log breaks long words');
	assert.ok(pre[0].getAttribute('style').indexOf('overflow-y: auto') >= 0, 'log area is vertically bounded');
	assert.ok(large.text.indexOf('token=***') >= 0, 'masked token is shown as masked');
	assert.ok(large.text.indexOf('secret') < 0, 'no unmasked secret');
	assertNoNull(large.tree, 'long/multiline state');

	// 11. Unknown router timezone falls back to explicit UTC, never browser time.
	const noZone = await renderView('logs', baseHandlers({
		'luci.getTimezones': () => Promise.reject(new Error('VM_ERR_FORBIDDEN: denied'))
	}));
	assert.ok(noZone.text.indexOf('16.12.2026 04:00:00 UTC') >= 0,
		'failed router timezone RPC falls back to explicit UTC');
	assert.ok(noZone.text.indexOf('UTC+3') < 0,
		'fallback must not invent a positive offset');
	const noActive = await renderView('logs', baseHandlers({
		'luci.getTimezones': () => ({ 'Europe/Moscow': { tzstring: 'MSK-3' } })
	}));
	assert.ok(noActive.text.indexOf('16.12.2026 04:00:00 UTC') >= 0,
		'missing active timezone falls back to explicit UTC');

	// 12. Invalid or missing metadata timestamps are shown safely.
	const invalidMeta = await renderView('logs', baseHandlers({
		'vpnmanager.logs.list': () => ({
			files: [{ name: 'vpnmanager.log', size: 10, mtime: 0, available: true }]
		}),
		'vpnmanager.logs.get_rotation': () => ({ threshold_mb: 1, last_run: 'not-a-date' })
	}));
	assert.ok(invalidMeta.text.indexOf('not-a-date') < 0,
		'invalid rotation timestamp must not be shown raw');
	assert.ok(invalidMeta.text.indexOf('изменение: —') >= 0,
		'missing mtime is shown as a placeholder');
	assert.ok(invalidMeta.text.indexOf('Последний запуск: —') >= 0,
		'invalid rotation timestamp is shown as a placeholder');

	// 13. Raw Xray entries (and raw daemon log entries) are displayed unchanged.
	const rawAccess = [
		'2026/12/16 04:00:00 from 192.0.2.10:1234 accepted tcp:example.org:443',
		'2026-12-16T04:00:00Z raw ISO-like payload in access log'
	];
	const rawError = [
		'2026/12/16 04:00:01 [Warning] something at 2026-12-16T04:00:00Z'
	];
	const rawApp = [
		'2026-12-16T04:00:00Z INF daemon line with timestamp',
		'2026/12/16 04:00:01 another raw line'
	];
	function preText(result) {
		const pre = collect(result.tree, (node) => node.tag === 'pre');
		assert.strictEqual(pre.length, 1, 'one pre element must render the log');
		return text(pre[0]);
	}
	const rawView = await renderView('logs', baseHandlers({
		'vpnmanager.logs.tail': (file) => {
			if (file === 'access.log') return { lines: rawAccess };
			if (file === 'error.log') return { lines: rawError };
			return { lines: rawApp };
		}
	}));
	assert.strictEqual(preText(rawView), rawApp.join('\n'),
		'application log lines must remain byte-for-byte unchanged');
	const rawAccessSelect = findSelect(rawView.tree, 'access.log');
	rawAccessSelect.value = 'access.log';
	await rawAccessSelect.dispatchEvent('change');
	assert.strictEqual(preText(rawView), rawAccess.join('\n'),
		'Xray access log lines must remain byte-for-byte unchanged');
	const rawErrorSelect = findSelect(rawView.tree, 'error.log');
	rawErrorSelect.value = 'error.log';
	await rawErrorSelect.dispatchEvent('change');
	assert.strictEqual(preText(rawView), rawError.join('\n'),
		'Xray error log lines must remain byte-for-byte unchanged');

	console.log('PASS logs view integration (menu, ACL, sources, errors, stale, wrapping, timezone, raw lines)');
}

main().catch((err) => {
	console.error('FAIL logs view integration: ' + (err && err.stack || err));
	process.exit(1);
});
