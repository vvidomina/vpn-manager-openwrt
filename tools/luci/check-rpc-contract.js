#!/usr/bin/env node
'use strict';

/*
 * Regression tests for the LuCI RPC response contract of every view.
 *
 * The views run in the shared sandbox, which applies the real LuCI 25.12
 * `expect` transformation to the handler result before the view sees it. A
 * test therefore fails when a declaration and its consumer disagree about the
 * response shape; returning the expected object directly would hide exactly the
 * defect this file must catch.
 *
 * Covered declaration-consumer pairs:
 *   - vpnmanager.subscriptions.list: one, several and no subscriptions;
 *     an RPC failure is an explicit error, not an empty registry;
 *   - vpnmanager.subscriptions.get_autoupdate: a failure disables the controls;
 *   - vpnmanager.servers.list (subscriptions page): several servers, no
 *     servers and an RPC failure;
 *   - vpnmanager.profiles.list: data, valid empty result and RPC failure;
 *   - vpnmanager.servers.list (profiles page): failure removes assignment;
 *   - vpnmanager.status, servers.list and servers.get_strategy (overview):
 *     loaded controls, and a failed RPC keeps them disabled;
 *   - vpnmanager.servers.get (server detail): success, no such server, RPC
 *     failure and a missing id are four different states.
 *
 * It does not run a browser, uhttpd or rpcd.
 */

const assert = require('assert');
const {
	collect,
	findButton,
	findSelect,
	hasButton,
	renderView,
	text
} = require('./rpc-sandbox');

function tick() {
	return new Promise((resolve) => setImmediate(resolve));
}

function inputsOfType(tree, type) {
	return collect(tree, (n) => n.tag === 'input' && n.getAttribute('type') === type);
}

function sub(id, name) {
	return {
		id,
		name,
		state: 'saved',
		servers: 2,
		updated_at: '2026-12-12T23:03:00Z',
		last_error: ''
	};
}

function server(id, name, host) {
	return {
		id,
		name,
		protocol: 'vless',
		host,
		port: 443,
		transport: 'tcp',
		security: 'reality',
		restricted: false
	};
}

function subscriptionHandlers(overrides) {
	return Object.assign({
		'vpnmanager.subscriptions.list': () => ({ items: [sub('sub_1', 'Main')] }),
		'vpnmanager.subscriptions.get_autoupdate': () => ({ enabled: true, interval_hours: 12 })
	}, overrides || {});
}

const PROFILE_ITEMS = [
	{
		id: 'prf_default', name: 'Default', route_order: ['direct', 'proxy'],
		lists: { direct: [], proxy: [] }, revision: 1, state: 'saved',
		restricted: false, builtin: true
	},
	{
		id: 'prf_work', name: 'Work', route_order: ['proxy', 'direct'],
		lists: { direct: [], proxy: [] }, revision: 1, state: 'saved',
		restricted: false, builtin: false
	}
];

function profilesHandlers(overrides) {
	return Object.assign({
		'vpnmanager.profiles.list': () => ({
			items: PROFILE_ITEMS,
			assignments: [{ server_id: 'srv_1', profile_id: 'prf_default' }]
		}),
		'vpnmanager.servers.list': () => ({
			total: 2,
			items: [server('srv_1', 'Node A', 'a.example'), server('srv_2', 'Node B', 'b.example')]
		}),
		'vpnmanager.status': () => ({ selection: { application_state: 'not_applied' } })
	}, overrides || {});
}

function overviewHandlers(overrides) {
	return Object.assign({
		'vpnmanager.status': () => ({
			state: 'ACTIVE',
			process: { running: true, pid: 4211 },
			selection: {
				application_state: 'applied',
				strategy: 'random',
				mode: 'auto',
				applied: { profile_id: 'prf_default', servers: 2 }
			}
		}),
		'vpnmanager.servers.list': () => ({
			total: 2,
			items: [server('srv_1', 'Node A', 'a.example'), server('srv_2', 'Node B', 'b.example')]
		}),
		'vpnmanager.servers.get_strategy': () => ({ strategy: 'random', mode: 'auto' }),
		'vpnmanager.config.get': () => ({
			revision: 5, candidate_revision: 5,
			settings: { direct_on_failure: true },
			candidate_state: 'unchanged', confirmed_state: 'confirmed', confirmed_revision: 5,
			runtime: { process_running: true, application_state: 'applied', applied_revision: 5 }
		})
	}, overrides || {});
}

const SERVER_DETAIL = {
	server: {
		id: 'srv_1',
		name: 'Node A',
		protocol: 'vless',
		host: 'a.example',
		port: 443,
		transport: 'tcp',
		security: 'reality',
		order: 1,
		enabled: true,
		restricted: false,
		has_credentials: true
	}
};

async function main() {
	// 1. One subscription: the returned subscription is rendered.
	const one = await renderView('subscriptions', subscriptionHandlers());
	assert.ok(one.calls.some((c) => c.key === 'vpnmanager.subscriptions.list'),
		'the page must read the subscription list');
	assert.ok(one.text.indexOf('Main') >= 0, 'a returned subscription must be rendered');
	assert.ok(one.text.indexOf('Подписок нет') < 0, 'a non-empty result must not render the empty state');
	assert.ok(hasButton(one.tree, 'Обновить'), 'a subscription row must offer its actions');

	// 2. Several subscriptions: every one is rendered.
	const many = await renderView('subscriptions', subscriptionHandlers({
		'vpnmanager.subscriptions.list': () => ({
			items: [sub('sub_1', 'Main'), sub('sub_2', 'Backup')]
		})
	}));
	assert.ok(many.text.indexOf('Main') >= 0 && many.text.indexOf('Backup') >= 0,
		'every returned subscription must be rendered');

	// 3. Empty subscription list: a genuine empty state, not an error.
	const emptySubs = await renderView('subscriptions', subscriptionHandlers({
		'vpnmanager.subscriptions.list': () => ({ items: [] })
	}));
	assert.ok(emptySubs.text.indexOf('Подписок нет') >= 0, 'an empty list must render the empty state');
	assert.ok(emptySubs.text.indexOf('Не удалось загрузить') < 0,
		'a valid empty result is not an error');

	// 4. Subscription list failure: explicit error, no empty state, no editing.
	const listFailed = await renderView('subscriptions', subscriptionHandlers({
		'vpnmanager.subscriptions.list': () => Promise.reject(
			new Error('VM_ERR_STORAGE: subscriptions cannot be read'))
	}));
	assert.ok(listFailed.text.indexOf('Не удалось загрузить подписки') >= 0,
		'a failed subscription list must show an error');
	assert.ok(listFailed.text.indexOf('VM_ERR_STORAGE') >= 0, 'the RPC error must be preserved');
	assert.ok(listFailed.text.indexOf('Подписок нет') < 0,
		'a failed list must not render the empty state');
	assert.ok(!hasButton(listFailed.tree, 'Добавить'),
		'adding a subscription must be unavailable while the stored state is unknown');
	assert.ok(!hasButton(listFailed.tree, 'Сохранить'),
		'the autoupdate control must be unavailable while the stored state is unknown');

	// 4a. Application errors arrive as {code, message} in a successful ubus
	// reply, not as a rejected promise. They must not render an empty list.
	const listEnvelope = await renderView('subscriptions', subscriptionHandlers({
		'vpnmanager.subscriptions.list': () => ({
			code: 'VM_ERR_STORAGE',
			message: 'saved subscriptions cannot be read'
		})
	}));
	assert.ok(listEnvelope.text.indexOf('Не удалось загрузить подписки') >= 0,
		'an application error envelope must show an error');
	assert.ok(listEnvelope.text.indexOf('VM_ERR_STORAGE') >= 0,
		'the application error code must be preserved');
	assert.ok(listEnvelope.text.indexOf('Подписок нет') < 0,
		'an application error envelope must not render the empty state');

	// 5. Autoupdate failure: explicit error, controls disabled.
	const autoFailed = await renderView('subscriptions', subscriptionHandlers({
		'vpnmanager.subscriptions.get_autoupdate': () => Promise.reject(
			new Error('VM_ERR_STORAGE: settings cannot be read'))
	}));
	assert.ok(autoFailed.text.indexOf('Настройка автообновления недоступна') >= 0,
		'a failed autoupdate read must show an error');
	assert.ok(autoFailed.text.indexOf('VM_ERR_STORAGE') >= 0, 'the RPC error must be preserved');
	const autoCheckboxes = inputsOfType(autoFailed.tree, 'checkbox');
	assert.ok(autoCheckboxes.some((input) => input.getAttribute('disabled') === 'disabled'),
		'the autoupdate checkbox must be disabled');
	assert.strictEqual(findButton(autoFailed.tree, 'Сохранить').getAttribute('disabled'), 'disabled',
		'the autoupdate save button must be disabled');

	// 5a. Autoupdate application error envelope disables the controls.
	const autoEnvelope = await renderView('subscriptions', subscriptionHandlers({
		'vpnmanager.subscriptions.get_autoupdate': () => ({
			code: 'VM_ERR_STORAGE',
			message: 'settings cannot be read'
		})
	}));
	assert.ok(autoEnvelope.text.indexOf('Настройка автообновления недоступна') >= 0,
		'an autoupdate error envelope must show an error');
	assert.strictEqual(findButton(autoEnvelope.tree, 'Сохранить').getAttribute('disabled'), 'disabled',
		'the autoupdate save button must be disabled on an error envelope');

	// 5b. A mutation error envelope must not be reported as success.
	const addFailed = await renderView('subscriptions', subscriptionHandlers({
		'vpnmanager.subscriptions.add': () => ({
			code: 'VM_ERR_VALIDATION',
			message: 'subscription is invalid'
		})
	}));
	collect(addFailed.tree, (n) => n.tag === 'input' && n.getAttribute('type') === 'text')
		.forEach((input) => { input.value = ''; });
	collect(addFailed.tree, (n) => n.tag === 'input' && n.getAttribute('placeholder') === 'Название')
		.forEach((input) => { input.value = 'Main'; });
	collect(addFailed.tree, (n) => n.tag === 'input' && n.getAttribute('placeholder') === 'https://…')
		.forEach((input) => { input.value = 'https://example.invalid/sub'; });
	findButton(addFailed.tree, 'Добавить').click();
	await tick();
	assert.ok(addFailed.notifications.some((n) => n.kind === 'danger' &&
		n.text.indexOf('VM_ERR_VALIDATION') >= 0),
		'a mutation error envelope must show an error');
	assert.ok(!addFailed.notifications.some((n) => n.kind === 'info'),
		'a mutation error envelope must not show a success notification');

	// 5c. Preview and confirmation use the previewed content, not the form.
	const preview = await renderView('subscriptions', subscriptionHandlers({
		'vpnmanager.subscriptions.preview': () => ({
			preview_id: 'prv_1', format: 'xray-json-config', candidates: 1, accepted: 1,
			rejected_count: 0, expanded: 1, protocol_counts: { vless: 1 },
			servers: [{ name: 'Preview Node', protocol: 'vless', host: 'p.example', port: 443, transport: 'tcp', security: 'tls' }],
			rejections: [], warnings: ['ignored system section: dns'], ignored_sections: ['dns']
		}),
		'vpnmanager.subscriptions.confirm': () => ({ id: 'sub_2', report: { accepted: 1, rejected: [], reasons: [] } }),
		'vpnmanager.subscriptions.cancel_preview': () => ({ ok: true })
	}));
	collect(preview.tree, (n) => n.tag === 'input' && n.getAttribute('placeholder') === 'Название')
		.forEach((input) => { input.value = 'Manual'; });
	collect(preview.tree, (n) => n.tag === 'input' && n.getAttribute('placeholder') === 'https://…')
		.forEach((input) => { input.value = 'https://example.invalid/sub'; });
	findButton(preview.tree, 'Предпросмотр').click();
	for (let i = 0; i < 5; i++) await tick();
	assert.ok(preview.calls.some((c) => c.key === 'vpnmanager.subscriptions.preview'),
		'the preview button must call the preview method');
	assert.ok(text(preview.tree).indexOf('Preview Node') >= 0, 'preview servers must be rendered');
	assert.ok(text(preview.tree).indexOf('ignored system section: dns') >= 0,
		'ignored sections must be visible');
	findButton(preview.tree, 'Подтвердить импорт').click();
	for (let i = 0; i < 5; i++) await tick();
	assert.ok(preview.calls.some((c) => c.key === 'vpnmanager.subscriptions.confirm' && c.args[0] === 'prv_1'),
		'confirmation must consume the preview id');

	// 6. Several servers on the subscriptions page.
	const withServers = await renderView('subscriptions', subscriptionHandlers({
		'vpnmanager.servers.list': () => ({
			total: 2,
			items: [server('srv_1', 'Node A', 'a.example'), server('srv_2', 'Node B', 'b.example')]
		})
	}));
	findButton(withServers.tree, 'Серверы').click();
	await tick();
	assert.ok(text(withServers.tree).indexOf('Node A') >= 0 &&
		text(withServers.tree).indexOf('Node B') >= 0,
		'every server returned for a subscription must be rendered');
	assert.ok(text(withServers.tree).indexOf('a.example:443') >= 0,
		'the server address must come from the response');

	// 7. Empty server list for a subscription.
	const noServers = await renderView('subscriptions', subscriptionHandlers({
		'vpnmanager.servers.list': () => ({ total: 0, items: [] })
	}));
	findButton(noServers.tree, 'Серверы').click();
	await tick();
	assert.ok(text(noServers.tree).indexOf('Серверы не найдены.') >= 0,
		'an empty server list must render the empty state');

	// 8. Server list failure for a subscription.
	const serversFailed = await renderView('subscriptions', subscriptionHandlers({
		'vpnmanager.servers.list': () => Promise.reject(
			new Error('VM_ERR_STORAGE: servers cannot be read'))
	}));
	findButton(serversFailed.tree, 'Серверы').click();
	await tick();
	assert.ok(serversFailed.notifications.some((n) => n.kind === 'danger' &&
		n.text.indexOf('VM_ERR_STORAGE') >= 0), 'a failed server list must show an error');
	assert.ok(text(serversFailed.tree).indexOf('Серверы не найдены.') < 0,
		'a failed server list must not render the empty state');

	// 9. Profiles with data: rows, editing and assignment are available.
	const profiles = await renderView('profiles', profilesHandlers());
	assert.ok(profiles.text.indexOf('Default') >= 0 && profiles.text.indexOf('Work') >= 0,
		'every returned profile must be rendered');
	assert.ok(hasButton(profiles.tree, 'Изменить'), 'profile editing must be available');
	assert.ok(hasButton(profiles.tree, 'Назначить'), 'assignment editing must be available');
	const assignSelect = findSelect(profiles.tree, 'prf_work');
	assert.ok(assignSelect, 'the assignment select must offer the returned profiles');
	assert.ok(!assignSelect.getAttribute('disabled'), 'the assignment select must be enabled');
	assert.ok(profiles.text.indexOf('srv_1') >= 0 && profiles.text.indexOf('prf_default') >= 0,
		'the returned assignment must be shown');

	// 10. Profiles with a valid empty result: a real empty state.
	const noProfiles = await renderView('profiles', profilesHandlers({
		'vpnmanager.profiles.list': () => ({ items: [], assignments: [] })
	}));
	assert.ok(noProfiles.text.indexOf('Не удалось загрузить') < 0,
		'a valid empty result is not an error');
	assert.ok(hasButton(noProfiles.tree, 'Сохранить'),
		'creating the first profile must stay possible');

	// 10a. Profiles list application error envelope: no data, no editing.
	const profilesEnvelope = await renderView('profiles', profilesHandlers({
		'vpnmanager.profiles.list': () => ({
			code: 'VM_ERR_STORAGE',
			message: 'profiles cannot be read'
		})
	}));
	assert.ok(profilesEnvelope.text.indexOf('Не удалось загрузить профили и назначения') >= 0,
		'a profiles error envelope must show an error');
	assert.ok(!hasButton(profilesEnvelope.tree, 'Сохранить'),
		'profile editing must be disabled on an error envelope');

	// 11. Profiles list failure: no data and no editing.
	const profilesFailed = await renderView('profiles', profilesHandlers({
		'vpnmanager.profiles.list': () => Promise.reject(
			new Error('VM_ERR_STORAGE: profiles cannot be read'))
	}));
	assert.ok(profilesFailed.text.indexOf('Не удалось загрузить профили и назначения') >= 0,
		'a failed profiles list must show an error');
	assert.ok(!hasButton(profilesFailed.tree, 'Сохранить'), 'profile editing must be disabled');
	assert.ok(!hasButton(profilesFailed.tree, 'Изменить'), 'profile editing must be disabled');
	assert.ok(!hasButton(profilesFailed.tree, 'Назначить'), 'assignment editing must be disabled');

	// 12. Profiles page: a failed server list removes assignment only.
	const profilesNoServers = await renderView('profiles', profilesHandlers({
		'vpnmanager.servers.list': () => Promise.reject(
			new Error('VM_ERR_STORAGE: server list unavailable'))
	}));
	assert.ok(profilesNoServers.text.indexOf('Не удалось загрузить серверы') >= 0,
		'a failed server list must show an error');
	assert.ok(!hasButton(profilesNoServers.tree, 'Назначить'), 'assignment editing must be disabled');
	assert.ok(hasButton(profilesNoServers.tree, 'Сохранить'),
		'profile editing is independent of the server list');

	// 13. Overview with data: both servers and the controls are available.
	const overview = await renderView('overview', overviewHandlers());
	assert.ok(overview.text.indexOf('Node A') >= 0 && overview.text.indexOf('Node B') >= 0,
		'every returned server must be offered');
	const strategySelect = findSelect(overview.tree, 'leastPing');
	assert.ok(strategySelect && !strategySelect.getAttribute('disabled'),
		'the strategy selector must be enabled with loaded state');
	const saveSelection = findButton(overview.tree, 'Сохранить выбор');
	assert.ok(saveSelection && !saveSelection.getAttribute('disabled'),
		'the selection save button must be enabled with loaded state');

	// 14. Overview: a failed server list disables the selection controls.
	const overviewNoServers = await renderView('overview', overviewHandlers({
		'vpnmanager.servers.list': () => Promise.reject(
			new Error('VM_ERR_STORAGE: server list unavailable'))
	}));
	assert.ok(overviewNoServers.text.indexOf('Список серверов недоступен') >= 0,
		'a failed server list must be reported');
	assert.strictEqual(findButton(overviewNoServers.tree, 'Сохранить выбор').getAttribute('disabled'),
		'disabled', 'the selection save button must be disabled without servers');

	// 14a. Overview: a server-list error envelope disables the controls.
	const overviewEnvelope = await renderView('overview', overviewHandlers({
		'vpnmanager.servers.list': () => ({
			code: 'VM_ERR_STORAGE',
			message: 'servers cannot be read'
		})
	}));
	assert.ok(overviewEnvelope.text.indexOf('Список серверов недоступен') >= 0,
		'a server-list error envelope must be reported');
	assert.strictEqual(findButton(overviewEnvelope.tree, 'Сохранить выбор').getAttribute('disabled'),
		'disabled', 'the selection save button must be disabled on an error envelope');

	// 14b. Overview: a status error envelope is an explicit error.
	const overviewStatusEnvelope = await renderView('overview', overviewHandlers({
		'vpnmanager.status': () => ({
			code: 'VM_ERR_INTERNAL',
			message: 'state is unavailable'
		})
	}));
	assert.ok(overviewStatusEnvelope.text.indexOf('Состояние VPN Manager недоступно') >= 0,
		'a status error envelope must be reported');
	assert.ok(overviewStatusEnvelope.text.indexOf('VM_ERR_INTERNAL') >= 0,
		'the application error code must be preserved');

	// 15. Overview: a failed strategy read disables the selection controls.
	const overviewNoStrategy = await renderView('overview', overviewHandlers({
		'vpnmanager.servers.get_strategy': () => Promise.reject(
			new Error('VM_ERR_STORAGE: strategy unavailable'))
	}));
	assert.ok(overviewNoStrategy.text.indexOf('Настройки выбора сервера недоступны') >= 0,
		'a failed strategy read must be reported');
	assert.strictEqual(findButton(overviewNoStrategy.tree, 'Сохранить выбор').getAttribute('disabled'),
		'disabled', 'the selection save button must be disabled without the strategy');

	// 16. Overview: a failed status is an explicit error, never a stopped engine.
	const overviewNoStatus = await renderView('overview', overviewHandlers({
		'vpnmanager.status': () => Promise.reject(new Error('ubus request failed'))
	}));
	assert.ok(overviewNoStatus.text.indexOf('Состояние VPN Manager недоступно') >= 0,
		'a failed status must be reported');
	assert.ok(overviewNoStatus.text.indexOf('остановлен') < 0,
		'a failed status must not claim that Xray is stopped');
	assert.ok(!hasButton(overviewNoStatus.tree, 'Запустить Xray'),
		'a failed status must not leave engine controls available');

	// 16a. Server detail: an application error envelope is not "not found".
	const detailEnvelope = await renderView('server', {
		'vpnmanager.servers.get': () => ({
			code: 'VM_ERR_NOT_FOUND',
			message: 'unknown server'
		})
	}, { env: { requestpath: ['admin', 'services', 'vpnmanager', 'server', 'srv_1'] } });
	assert.ok(detailEnvelope.text.indexOf('Не удалось загрузить сервер') >= 0,
		'a server error envelope must show an error');
	assert.ok(detailEnvelope.text.indexOf('Сервер не найден.') < 0,
		'a server error envelope must not be presented as not found');

	// 17-20. Server detail: four distinct states.
	const env = { requestpath: ['admin', 'services', 'vpnmanager', 'server', 'srv_1'] };
	const detail = await renderView('server', {
		'vpnmanager.servers.get': () => SERVER_DETAIL
	}, { env });
	assert.ok(detail.text.indexOf('Node A') >= 0 && detail.text.indexOf('a.example:443') >= 0,
		'a returned server must be rendered');
	assert.ok(detail.text.indexOf('сохранены') >= 0, 'the credential presence must be shown');

	const missing = await renderView('server', {
		'vpnmanager.servers.get': () => ({ server: null })
	}, { env });
	assert.ok(missing.text.indexOf('Сервер не найден.') >= 0,
		'an empty response is a not-found state');
	assert.ok(missing.text.indexOf('Не удалось загрузить') < 0,
		'a not-found response is not an RPC error');

	const detailFailed = await renderView('server', {
		'vpnmanager.servers.get': () => Promise.reject(new Error('ubus request failed'))
	}, { env });
	assert.ok(detailFailed.text.indexOf('Не удалось загрузить сервер') >= 0,
		'a failed server read must show an error');
	assert.ok(detailFailed.text.indexOf('ubus request failed') >= 0,
		'the RPC error must be preserved');
	assert.ok(detailFailed.text.indexOf('Сервер не найден.') < 0,
		'a failed read must not be presented as not found');

	// The hidden node is admin/services/vpnmanager/server. LuCI supplies the
	// whole request path in L.env.requestpath (observed on the target in Task
	// 118), so the node name is the last segment of /server and the ID follows
	// it. The node name must never be sent as an ID.
	const ROUTE = ['admin', 'services', 'vpnmanager', 'server'];
	const noId = await renderView('server', {}, { env: { requestpath: ROUTE } });
	assert.ok(noId.text.indexOf('Сервер не указан.') >= 0, 'a missing id must be stated');
	assert.strictEqual(noId.calls.length, 0, 'a missing id must not issue an RPC call');

	// /server/ is the same route with a trailing slash. LuCI either drops the
	// empty segment or keeps it; both forms must mean "no ID".
	const trailing = await renderView('server', {}, {
		env: { requestpath: ROUTE.concat(['']) }
	});
	assert.ok(trailing.text.indexOf('Сервер не указан.') >= 0,
		'a trailing slash must be a missing id');
	assert.strictEqual(trailing.calls.length, 0,
		'a trailing slash must not issue an RPC call');

	// An unknown ID is a request for that ID, not a missing parameter.
	const unknownId = await renderView('server', {
		'vpnmanager.servers.get': () => ({
			code: 'VM_ERR_NOT_FOUND',
			message: 'unknown server'
		})
	}, { env: { requestpath: ROUTE.concat(['srv_missing']) } });
	assert.strictEqual(unknownId.calls.length, 1, 'an unknown id must be requested');
	assert.strictEqual(unknownId.calls[0].args[0], 'srv_missing',
		'the id after the node must be sent unchanged');
	assert.ok(unknownId.text.indexOf('Не удалось загрузить сервер') >= 0,
		'an unknown id must show the application error');
	assert.ok(unknownId.text.indexOf('Сервер не указан.') < 0,
		'an unknown id is not a missing parameter');

	// A path that does not match the node is not a server route.
	const wrongNode = await renderView('server', {}, {
		env: { requestpath: ['admin', 'services', 'vpnmanager', 'servers', 'srv_1'] }
	});
	assert.ok(wrongNode.text.indexOf('Сервер не указан.') >= 0,
		'a path outside the node must be a missing id');
	assert.strictEqual(wrongNode.calls.length, 0,
		'a path outside the node must not issue an RPC call');

	console.log('PASS LuCI RPC contract (' + [
		'subscriptions list/add/preview/confirm/cancel/autoupdate',
		'subscription servers list',
		'profiles list and assignment',
		'overview status/servers/strategy',
		'server detail'
	].join(', ') + ')');
}

main().catch((err) => {
	console.error('FAIL LuCI RPC contract:', err && err.message ? err.message : err);
	process.exit(1);
});
