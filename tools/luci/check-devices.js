#!/usr/bin/env node
'use strict';

/*
 * Host checks for the Phase 5 Devices page. The view runs in the shared LuCI
 * sandbox with the real rpc.js `expect` transformation. No browser, uhttpd or
 * rpcd is involved.
 */

const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { collect, createSession, findButton, hasButton, renderView, text } = require('./rpc-sandbox');

function tick() {
	return new Promise((resolve) => setImmediate(resolve));
}

const ONLINE = {
	mac: 'aa:bb:cc:dd:ee:01', label: '', display_name: 'laptop.lan',
	hostname: 'laptop.lan', ip: '192.168.1.10', mode: 'follow',
	presence: 'online', section: 'online', deletable: false
};
const OFFLINE = {
	mac: 'aa:bb:cc:dd:ee:02', label: 'TV', display_name: 'TV',
	hostname: null, ip: null, mode: 'always_direct',
	presence: 'offline', section: 'offline', deletable: true
};
const UNKNOWN = {
	mac: 'aa:bb:cc:dd:ee:03', label: '', display_name: 'aa:bb:cc:dd:ee:03',
	hostname: null, ip: null, mode: 'follow',
	presence: 'unknown', section: 'offline', deletable: false
};

function base(overrides) {
	const data = {
		discovery: {
			state: 'complete', max_devices: 256, limit_reached: false,
			sources: [{ name: 'wifi', status: 'ok' }]
		},
		permissions: { control: true, admin: true },
		items: [ONLINE, OFFLINE]
	};
	return Object.assign(data, overrides || {});
}

async function main() {
	// 1. Online section renders before Offline even if items arrive reversed.
	const first = await renderView('devices', {
		'vpnmanager.devices.list': () => base({ items: [OFFLINE, ONLINE] })
	});
	assert.ok(first.calls.some((c) => c.key === 'vpnmanager.devices.list'), 'list must be called');
	assert.ok(first.text.indexOf('Онлайн') >= 0 && first.text.indexOf('Офлайн') >= 0,
		'both sections must render');
	assert.ok(first.text.indexOf('laptop.lan') < first.text.indexOf('TV'),
		'Online cards must render before Offline cards');
	assert.ok(first.text.indexOf('Follow routing') >= 0 && first.text.indexOf('Always DIRECT') >= 0,
		'both permanent modes must be displayed');
	assert.ok(first.text.indexOf('обходит VPN-маршрутизацию') >= 0,
		'Always DIRECT must explain that it bypasses VPN routing');
	assert.ok(first.text.indexOf('рандомизации MAC') >= 0,
		'MAC randomisation note must be present');
	assert.ok(first.text.indexOf('dhcp_leases') < 0 && first.text.indexOf('wifi') < 0,
		'raw discovery source details must not be shown');
	assert.ok(first.text.indexOf('null') < 0, 'null optional values must not render');

	// 2. Rename sends mac and the edited label.
	{
		const session = createSession('devices', {
			'vpnmanager.devices.list': () => base(),
			'vpnmanager.devices.rename': () => ({ item: ONLINE })
		});
		const tree = session.view.render(await session.view.load());
		const input = collect(tree, (n) => n.tag === 'input' && n.attrs && n.attrs.type === 'text')[0];
		assert.ok(input, 'rename input must exist');
		input.value = 'My laptop';
		const button = findButton(tree, 'Переименовать');
		assert.ok(button, 'rename button must exist');
		button.attrs.click();
		await tick();
		const call = session.calls.filter((c) => c.key === 'vpnmanager.devices.rename').pop();
		assert.ok(call && call.args[0] === ONLINE.mac && call.args[1] === 'My laptop',
			'rename must send mac and label');
	}

	// 3. Mode change sends the selected permanent mode.
	{
		const session = createSession('devices', {
			'vpnmanager.devices.list': () => base(),
			'vpnmanager.devices.set_mode': () => ({ item: OFFLINE })
		});
		const tree = session.view.render(await session.view.load());
		const select = collect(tree, (n) => n.tag === 'select')[0];
		assert.ok(select, 'mode select must exist');
		const values = select.children.map((c) => c.attrs && c.attrs.value);
		assert.deepStrictEqual(values, ['follow', 'always_direct'],
			'only the two permanent modes may be offered');
		select.value = 'always_direct';
		findButton(tree, 'Сохранить режим').attrs.click();
		await tick();
		const call = session.calls.filter((c) => c.key === 'vpnmanager.devices.set_mode').pop();
		assert.ok(call && call.args[0] === ONLINE.mac && call.args[1] === 'always_direct',
			'mode change must send mac and mode');
	}

	// 4. Delete is offered only on confirmed-offline cards.
	{
		const session = createSession('devices', {
			'vpnmanager.devices.list': () => base({ items: [ONLINE, OFFLINE, UNKNOWN] }),
			'vpnmanager.devices.delete': () => ({ ok: true })
		});
		const tree = session.view.render(await session.view.load());
		const deletes = collect(tree, (n) => n.tag === 'button' && text(n) === 'Удалить');
		assert.strictEqual(deletes.length, 1, 'only confirmed offline device may have Delete');
		deletes[0].attrs.click();
		await tick();
		const call = session.calls.filter((c) => c.key === 'vpnmanager.devices.delete').pop();
		assert.ok(call && call.args[0] === OFFLINE.mac && call.args[1] === true,
			'delete must send mac and explicit confirm');
	}

	// 5. Read-only users see no mutation controls.
	{
		const ro = await renderView('devices', {
			'vpnmanager.devices.list': () => base({ permissions: { control: false, admin: false } })
		});
		assert.ok(ro.text.indexOf('laptop.lan') >= 0, 'read-only user still sees devices');
		assert.ok(!hasButton(ro.tree, 'Переименовать') && !hasButton(ro.tree, 'Сохранить режим') &&
			!hasButton(ro.tree, 'Удалить'), 'read-only user must not see mutation buttons');
	}

	// 6. Complete empty state and degraded empty state are distinguishable.
	{
		const empty = await renderView('devices', {
			'vpnmanager.devices.list': () => base({ items: [] })
		});
		assert.ok(empty.text.indexOf('Устройства ещё не обнаружены') >= 0,
			'complete empty state must be shown');
		const degraded = await renderView('devices', {
			'vpnmanager.devices.list': () => base({
				items: [],
				discovery: {
					state: 'degraded', max_devices: 256, limit_reached: false,
					sources: [{ name: 'wifi', status: 'unavailable', reason: 'call_failed' }]
				}
			})
		});
		assert.ok(degraded.text.indexOf('временно недоступна') >= 0,
			'degraded warning must be shown');
		assert.ok(degraded.text.indexOf('пустой список не подтверждает отсутствие устройств') >= 0,
			'a degraded empty list must not be a verified empty network');
		assert.ok(degraded.text.indexOf('Устройства ещё не обнаружены') < 0,
			'degraded discovery must not show the verified empty message');
	}

	// 7. Unknown presence is labelled uncertain and has no Delete.
	{
		const unk = await renderView('devices', {
			'vpnmanager.devices.list': () => base({ items: [UNKNOWN] })
		});
		assert.ok(unk.text.indexOf('Статус неизвестен') >= 0, 'unknown must be labelled');
		assert.ok(!hasButton(unk.tree, 'Удалить'), 'unknown device must not be deletable');
	}

	// 8. List failure is an error state, not an empty device list.
	{
		const failed = await renderView('devices', {
			'vpnmanager.devices.list': () => ({ code: 'VM_ERR_STORAGE', message: 'device storage cannot be read' })
		});
		assert.ok(failed.text.indexOf('Не удалось загрузить устройства') >= 0,
			'failed list must show an error');
		assert.ok(failed.text.indexOf('VM_ERR_STORAGE') >= 0, 'error code must be kept');
		assert.ok(failed.text.indexOf('Устройства ещё не обнаружены') < 0,
			'failed list must not look like an empty network');
	}

	// 8b. Device data and error text are rendered as text, never as HTML.
	{
		const marker = '<img src=x onerror=alert(1)>';
		const xss = await renderView('devices', {
			'vpnmanager.devices.list': () => base({ items: [Object.assign({}, ONLINE, {
				label: marker, display_name: marker, hostname: marker
			})] })
		});
		const raw = collect(xss.tree, (n) => n.rawHtml && n.rawHtml.indexOf('onerror') >= 0);
		assert.strictEqual(raw.length, 0, 'device label/hostname must be text nodes, not HTML');
		assert.ok(xss.text.indexOf(marker) >= 0, 'literal device label must remain visible as text');
		const failed = await renderView('devices', {
			'vpnmanager.devices.list': () => ({ code: 'VM_ERR_INVALID_ARGUMENT', message: 'bad ' + marker })
		});
		const errRaw = collect(failed.tree, (n) => n.rawHtml && n.rawHtml.indexOf('onerror') >= 0);
		assert.strictEqual(errRaw.length, 0, 'RPC error text must be a text node, not HTML');
		assert.ok(failed.text.indexOf('onerror') >= 0, 'RPC error text must remain visible');
	}

	// 9. No Temporary DIRECT, group, profile, merge or bulk UI exists.
	const source = fs.readFileSync(path.join(__dirname, '..', '..', 'luci', 'htdocs',
		'luci-static', 'resources', 'view', 'vpnmanager', 'devices.js'), 'utf8');
	for (const forbidden of ['temp_direct', 'enable_temp_direct', 'cancel_temp_direct',
		'expires_at', 'merge', 'group', 'profile', 'bulk']) {
		assert.ok(source.toLowerCase().indexOf(forbidden) < 0,
			'devices view must not contain ' + forbidden);
	}

	console.log('PASS devices view integration (sections, modes, actions, permissions, degraded, errors, exclusions)');
}

main().catch((err) => {
	console.error('FAIL devices view integration: ' + (err && err.stack || err));
	process.exit(1);
});
