#!/usr/bin/env node
'use strict';

/*
 * Focused checks for the shared VPN Manager date/time presentation helper and
 * all views that display application timestamps.
 *
 * Covered:
 *   - DD.MM.YYYY HH:mm:ss with an explicit router timezone suffix;
 *   - the router timezone comes from luci.getTimezones active zone, not the
 *     browser timezone;
 *   - positive, negative and fractional UTC offsets;
 *   - daylight-saving transitions;
 *   - missing, invalid, out-of-range and zero timestamps;
 *   - fallback to explicit UTC when the router timezone is unavailable;
 *   - consistent formatting in Logs, Overview and Subscriptions;
 *   - raw Xray log lines are not reformatted.
 *
 * It does not run a browser, uhttpd or rpcd.
 */

const assert = require('assert');
const { execFileSync } = require('child_process');
const { collect, findSelect, loadViewModule, renderView, text } = require('./rpc-sandbox');

const ZONES_OK = {
	UTC: { tzstring: 'UTC0', active: false },
	'Europe/Moscow': { tzstring: 'MSK-3', active: true },
	'America/New_York': { tzstring: 'EST5EDT,M3.2.0,M11.1.0', active: false }
};

function handlers(overrides) {
	return Object.assign({
		'luci.getTimezones': () => ZONES_OK,
		'vpnmanager.logs.list': () => ({
			files: [{ name: 'vpnmanager.log', size: 100, mtime: 1797430226, available: true }]
		}),
		'vpnmanager.logs.tail': () => ({ lines: [ 'raw line 2026-12-16T14:10:26Z' ] }),
		'vpnmanager.logs.get_rotation': () => ({
			threshold_mb: 1, last_run: '2026-12-16T14:10:26Z'
		}),
		'vpnmanager.status': () => ({
			state: 'READY',
			process: { running: false, pid: 0 },
			observed_at: '2026-12-16T14:10:26Z',
			selection: { application_state: 'not_applied', strategy: 'random', mode: 'auto' }
		}),
		'vpnmanager.servers.list': () => ({ total: 0, items: [] }),
		'vpnmanager.servers.get_strategy': () => ({ strategy: 'random', mode: 'auto' }),
		'vpnmanager.subscriptions.list': () => ({
			items: [{
				id: 'sub_1', name: 'Main', state: 'saved', servers: 1,
				updated_at: '2026-12-16T14:10:26Z', last_error: ''
			}]
		}),
		'vpnmanager.subscriptions.get_autoupdate': () => ({ enabled: false, interval_hours: 24 })
	}, overrides || {});
}

async function main() {
	const dt = loadViewModule('view.vpnmanager.datetime', {
		'luci.getTimezones': () => ZONES_OK
	});

	// 1. Router timezone resolution and fallback.
	assert.strictEqual(dt.resolveZone(ZONES_OK), 'Europe/Moscow');
	assert.strictEqual(dt.resolveZone({ UTC: { active: false } }), 'UTC');
	assert.strictEqual(dt.resolveZone({}), 'UTC');
	assert.strictEqual(dt.resolveZone(null), 'UTC');
	assert.strictEqual(dt.resolveZone([]), 'UTC');
	assert.strictEqual(dt.resolveZone({
		'Europe/Moscow': { active: true },
		'Europe/Berlin': { active: true }
	}), 'UTC', 'multiple active zones are not reliable');
	assert.strictEqual(dt.resolveZone({ 'Not/AZone': { active: true } }), 'UTC',
		'invalid IANA zone falls back to UTC');
	assert.strictEqual(await dt.load(), 'Europe/Moscow');

	const denied = loadViewModule('view.vpnmanager.datetime', {
		'luci.getTimezones': () => Promise.reject(new Error('VM_ERR_FORBIDDEN: denied'))
	});
	assert.strictEqual(await denied.load(), 'UTC', 'denied timezone RPC falls back to UTC');
	const noActive = loadViewModule('view.vpnmanager.datetime', {
		'luci.getTimezones': () => ({ 'Europe/Moscow': { tzstring: 'MSK-3' } })
	});
	assert.strictEqual(await noActive.load(), 'UTC', 'missing active zone falls back to UTC');

	// 2. Standard conversion and explicit offset suffix.
	assert.strictEqual(dt.format('2026-12-16T14:10:26Z', 'Europe/Moscow'),
		'16.12.2026 17:10:26 UTC+3');
	assert.strictEqual(dt.format('2026-12-16T20:00:00+03:00', 'Europe/Moscow'),
		'16.12.2026 20:00:00 UTC+3', 'router-local RFC3339 offset displays the original wall time');
	assert.strictEqual(dt.format(1797430226000, 'Europe/Moscow'),
		'16.12.2026 17:10:26 UTC+3');
	assert.strictEqual(dt.format(new Date('2026-12-16T14:10:26Z'), 'Europe/Moscow'),
		'16.12.2026 17:10:26 UTC+3');
	assert.strictEqual(dt.format('2026-12-16T14:10:26Z', 'UTC'),
		'16.12.2026 14:10:26 UTC');
	assert.strictEqual(dt.format('2026-12-16T14:10:26Z', 'Not/AZone'),
		'16.12.2026 14:10:26 UTC', 'invalid zone must fall back to explicit UTC');

	// 3. Positive, negative and fractional offsets.
	assert.strictEqual(dt.format('2026-12-16T14:10:26Z', 'Asia/Kolkata'),
		'16.12.2026 19:40:26 UTC+5:30');
	assert.strictEqual(dt.format('2026-12-16T14:10:26Z', 'America/New_York'),
		'16.12.2026 09:10:26 UTC-5');
	assert.strictEqual(dt.format('2026-07-16T14:10:26Z', 'America/New_York'),
		'16.07.2026 10:10:26 UTC-4');
	assert.strictEqual(dt.format('2026-12-16T14:10:26Z', 'Pacific/Honolulu'),
		'16.12.2026 04:10:26 UTC-10');

	// 4. Daylight-saving transitions use the offset at the given instant.
	assert.strictEqual(dt.format('2026-03-29T00:59:59Z', 'Europe/Berlin'),
		'29.03.2026 01:59:59 UTC+1');
	assert.strictEqual(dt.format('2026-03-29T01:00:00Z', 'Europe/Berlin'),
		'29.03.2026 03:00:00 UTC+2');
	assert.strictEqual(dt.format('2026-10-25T00:59:59Z', 'Europe/Berlin'),
		'25.10.2026 02:59:59 UTC+2');
	assert.strictEqual(dt.format('2026-10-25T01:00:00Z', 'Europe/Berlin'),
		'25.10.2026 02:00:00 UTC+1');

	// 5. Missing, invalid and out-of-range values are safe.
	for (const value of [ null, undefined, '', '   ', 'not-a-date', '2026-13-01T00:00:00Z',
		NaN, Infinity, -Infinity, 8640000000000001, -8640000000000001, {}, true ]) {
		assert.strictEqual(dt.format(value, 'Europe/Moscow'), '—',
			'invalid timestamp must render a placeholder: ' + String(value));
	}
	assert.strictEqual(dt.format(0, 'Europe/Moscow'), '01.01.1970 03:00:00 UTC+3',
		'Unix epoch zero is a valid timestamp, not missing');
	assert.strictEqual(dt.format('0000-01-01T00:00:00Z', 'UTC'), '—',
		'year zero is outside the supported 4-digit display range');
	assert.strictEqual(dt.format('0001-01-01T00:00:00Z', 'UTC'),
		'01.01.0001 00:00:00 UTC');
	assert.strictEqual(dt.format('9999-12-31T23:59:59Z', 'UTC'),
		'31.12.9999 23:59:59 UTC');

	// 6. Router timezone differs from the browser timezone.
	const browserZone = Intl.DateTimeFormat().resolvedOptions().timeZone;
	const routerText = dt.format('2026-12-16T14:10:26Z', 'Europe/Moscow');
	assert.strictEqual(routerText, '16.12.2026 17:10:26 UTC+3');
	if (browserZone && browserZone !== 'Europe/Moscow') {
		const browserText = dt.format('2026-12-16T14:10:26Z', browserZone);
		assert.notStrictEqual(routerText, browserText,
			'router time must not follow the browser timezone');
	}
	if (!process.env.VPM_DATETIME_TZ_CHILD) {
		const child = execFileSync(process.execPath, [ __filename ], {
			env: Object.assign({}, process.env, {
				VPM_DATETIME_TZ_CHILD: '1',
				TZ: 'America/Los_Angeles'
			}),
			encoding: 'utf8'
		});
		assert.ok(child.indexOf('PASS') >= 0, 'child process with another TZ must pass');
	}

	// 7. All affected views use the same format and router timezone.
	const logs = await renderView('logs', handlers());
	assert.ok(logs.text.indexOf('16.12.2026 17:10:26 UTC+3') >= 0,
		'Logs metadata/rotation use the shared format');
	assert.ok(logs.text.indexOf('2026-12-16T14:10:26Z') >= 0,
		'raw log line timestamp stays unchanged');
	assert.ok(logs.text.indexOf('изменение: 16.12.2026 17:10:26 UTC+3') >= 0,
		'Logs mtime uses the shared format');
	assert.ok(logs.text.indexOf('Последний запуск: 16.12.2026 17:10:26 UTC+3') >= 0,
		'Logs rotation time uses the shared format');

	const overview = await renderView('overview', handlers());
	assert.ok(overview.text.indexOf('16.12.2026 17:10:26 UTC+3') >= 0,
		'Overview observed_at uses the shared format');
	assert.ok(overview.text.indexOf('2026-12-16T14:10:26Z') < 0,
		'Overview must not expose raw ISO');

	const subscriptions = await renderView('subscriptions', handlers());
	assert.ok(subscriptions.text.indexOf('16.12.2026 17:10:26 UTC+3') >= 0,
		'Subscriptions updated_at uses the shared format');
	assert.ok(subscriptions.text.indexOf('2026-12-16T14:10:26Z') < 0,
		'Subscriptions must not expose raw ISO');

	// 8. Fallback is consistent across views and never uses browser time.
	const fallback = {
		'luci.getTimezones': () => Promise.reject(new Error('VM_ERR_FORBIDDEN: denied'))
	};
	const logsUtc = await renderView('logs', handlers(fallback));
	const overviewUtc = await renderView('overview', handlers(fallback));
	const subsUtc = await renderView('subscriptions', handlers(fallback));
	for (const [ label, result ] of [
		[ 'Logs', logsUtc ], [ 'Overview', overviewUtc ], [ 'Subscriptions', subsUtc ]
	]) {
		assert.ok(result.text.indexOf('16.12.2026 14:10:26 UTC') >= 0,
			label + ' falls back to explicit UTC');
		assert.ok(result.text.indexOf('UTC+3') < 0,
			label + ' fallback must not use a hardcoded offset');
	}

	// 9. Raw Xray access/error lines are byte-for-byte unchanged.
	const accessLines = [
		'2026/12/16 14:10:26 from 192.0.2.1:1234 accepted tcp:example.org:443',
		'2026-12-16T14:10:26Z raw access timestamp'
	];
	const errorLines = [
		'2026/12/16 14:10:27 [Warning] raw error at 2026-12-16T14:10:26Z'
	];
	const raw = await renderView('logs', handlers({
		'vpnmanager.logs.tail': (file) => {
			if (file === 'access.log') return { lines: accessLines };
			if (file === 'error.log') return { lines: errorLines };
			return { lines: [ 'app 2026-12-16T14:10:26Z' ] };
		}
	}));
	function preText(result) {
		const pre = collect(result.tree, (node) => node.tag === 'pre');
		assert.strictEqual(pre.length, 1);
		return text(pre[0]);
	}
	const accessSelect = findSelect(raw.tree, 'access.log');
	accessSelect.value = 'access.log';
	await accessSelect.dispatchEvent('change');
	assert.strictEqual(preText(raw), accessLines.join('\n'),
		'Xray access lines must remain byte-for-byte unchanged');
	const errorSelect = findSelect(raw.tree, 'error.log');
	errorSelect.value = 'error.log';
	await errorSelect.dispatchEvent('change');
	assert.strictEqual(preText(raw), errorLines.join('\n'),
		'Xray error lines must remain byte-for-byte unchanged');

	console.log('PASS shared date/time formatting (timezone, offsets, DST, fallback, views, raw lines)');
}

main().catch((err) => {
	console.error('FAIL shared date/time formatting:', err && err.stack || err);
	process.exit(1);
});
