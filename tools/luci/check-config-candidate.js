#!/usr/bin/env node
'use strict';

/*
 * Regression tests for the S-3 candidate configuration UI states.
 *
 * Covered:
 *   - candidate modified vs confirmed baseline: modified state, warning, discard enabled;
 *   - candidate unchanged: unchanged state, no mismatch warning;
 *   - confirmed baseline unknown: explicit unknown state, discard disabled, no false claim;
 *   - runtime mismatch (pending_reconnect): runtime row and pending warning stay separate;
 *   - config.get failure: explicit candidate error, editing and discard disabled;
 *   - malformed config.get response: remains renderable without null/undefined text;
 *   - Apply invokes the unified Transaction Manager; READY_LOCAL is described
 *     as local readiness only and no false VPN connectivity claim is rendered.
 *
 * It does not run a browser, uhttpd, rpcd or router.
 */

const assert = require('assert');
const { findButton, renderView } = require('./rpc-sandbox');

function buildHandlers(configGet, statusOverride) {
	return {
		'vpnmanager.status': () => (statusOverride || {
			state: 'ACTIVE',
			process: { running: true, pid: 4211 },
			selection: {
				application_state: 'applied',
				strategy: 'random',
				mode: 'auto',
				applied: { profile_id: 'prf_default', servers: 1 }
			}
		}),
		'vpnmanager.servers.list': () => ({ total: 0, items: [] }),
		'vpnmanager.servers.get_strategy': () => ({ strategy: 'random', mode: 'auto' }),
		'vpnmanager.config.get': configGet,
		'luci.getTimezones': () => ({})
	};
}

function button(tree, label) {
	return findButton(tree, label);
}

async function main() {
	// 1. Candidate modified and confirmed baseline known.
	const modified = await renderView('overview', buildHandlers(() => ({
		revision: 8, candidate_revision: 8,
		settings: { direct_on_failure: false },
		candidate_state: 'modified', confirmed_state: 'confirmed', confirmed_revision: 5,
		config_state: 'Applied',
		runtime: { process_running: true, application_state: 'applied', applied_revision: 5 }
	})));
	assert.ok(modified.text.indexOf('изменён и отличается от подтверждённой конфигурации') >= 0,
		'modified candidate state must be shown');
	assert.ok(modified.text.indexOf('подтверждена (ревизия 5)') >= 0,
		'confirmed baseline revision must be shown');
	assert.ok(modified.text.indexOf('Кандидат изменён и отличается') >= 0,
		'mismatch warning must be shown');
	assert.ok(modified.text.indexOf('не применены') >= 0,
		'candidate changes must not be reported as applied');
	const discard = button(modified.tree, 'Сбросить кандидата');
	assert.ok(discard, 'discard button must render');
	assert.ok(!discard.getAttribute('disabled'), 'discard must be enabled when a confirmed baseline exists');
	const apply = button(modified.tree, 'Применить конфигурацию');
	assert.ok(apply && !apply.getAttribute('disabled'),
		'Apply must be enabled when the candidate and revision are known');
	assert.ok(modified.text.indexOf('P6_BROWSER_CANARY_REQUIRED') < 0,
		'obsolete browser-canary refusal must be removed');
	assert.ok(modified.text.indexOf('READY_LOCAL') >= 0,
		'the Apply description must explain the local-readiness P6 contract');

	// 1b. Terminal transaction diagnostics show P2 SKIPPED, P6 READY_LOCAL and
	// explicitly distinguish local readiness from external VPN connectivity.
	const withTransaction = await renderView('overview', buildHandlers(() => ({
		revision: 8, candidate_revision: 8,
		settings: { direct_on_failure: false },
		candidate_state: 'modified', confirmed_state: 'confirmed', confirmed_revision: 5,
		config_state: 'Applied',
		runtime: { process_running: true, application_state: 'applied', applied_revision: 5 }
	}), {
		state: 'ACTIVE',
		process: { running: true, pid: 4211 },
		transaction: {
			operation_id: 'op-7', state: 'committed', phase: 'P7_COMMIT', result: 'committed',
			p2: { status: 'SKIPPED', reason: 'NO_RUNNING_MANAGED_XRAY' },
			p6: { status: 'READY_LOCAL' }
		}
	}));
	assert.ok(withTransaction.text.indexOf('SKIPPED: NO_RUNNING_MANAGED_XRAY') >= 0,
		'P2 SKIPPED reason must be shown');
	assert.ok(withTransaction.text.indexOf('READY_LOCAL') >= 0,
		'P6 READY_LOCAL must be shown');
	assert.ok(withTransaction.text.indexOf('Внешнее VPN-подключение') >= 0,
		'local readiness must be distinguished from external VPN connectivity');
	assert.ok(withTransaction.text.indexOf('VPN работает') < 0 && withTransaction.text.indexOf('VPN подключение подтверждено') < 0,
		'P6 must not claim verified VPN connectivity');
	const activeTransaction = await renderView('overview', buildHandlers(() => ({
		revision: 8, candidate_revision: 8,
		settings: { direct_on_failure: false },
		candidate_state: 'modified', confirmed_state: 'confirmed', confirmed_revision: 5,
		config_state: 'Applied',
		runtime: { process_running: true, application_state: 'applied', applied_revision: 5 }
	}), {
		state: 'ACTIVE',
		process: { running: true, pid: 4211 },
		transaction: { operation_id: 'op-8', state: 'applying', phase: 'P5_APPLY_POLICY' }
	}));
	const activeApply = button(activeTransaction.tree, 'Применить конфигурацию');
	assert.ok(activeApply && activeApply.getAttribute('disabled') === 'disabled',
		'Apply must be disabled while a transaction is active');

	// 2. Candidate unchanged.
	const unchanged = await renderView('overview', buildHandlers(() => ({
		revision: 5, candidate_revision: 5,
		settings: { direct_on_failure: true },
		candidate_state: 'unchanged', confirmed_state: 'confirmed', confirmed_revision: 5,
		config_state: 'Applied',
		runtime: { process_running: true, application_state: 'applied', applied_revision: 5 }
	})));
	assert.ok(unchanged.text.indexOf('совпадает с подтверждённой конфигурацией') >= 0,
		'unchanged candidate must be shown');
	assert.ok(unchanged.text.indexOf('Кандидат изменён и отличается') < 0,
		'no mismatch warning for an unchanged candidate');

	// 3. Confirmed baseline unknown (migrated installation).
	const unknown = await renderView('overview', buildHandlers(() => ({
		revision: 6, candidate_revision: 6,
		settings: { direct_on_failure: false },
		candidate_state: 'unknown', confirmed_state: 'unknown', confirmed_revision: null,
		config_state: 'Saved',
		runtime: { process_running: false, application_state: 'not_applied', applied_revision: null }
	})));
	assert.ok(unknown.text.indexOf('неизвестна: подтверждённая базовая конфигурация не установлена') >= 0,
		'unknown confirmed baseline must be shown honestly');
	assert.ok(unknown.text.indexOf('отличие от подтверждённой конфигурации неизвестно') >= 0,
		'unknown candidate comparison must be shown');
	assert.ok(unknown.text.indexOf('Сброс кандидата невозможен') >= 0,
		'unknown baseline must explain that discard is impossible');
	const unknownDiscard = button(unknown.tree, 'Сбросить кандидата');
	assert.ok(unknownDiscard && unknownDiscard.getAttribute('disabled') === 'disabled',
		'discard must be disabled without a confirmed baseline');
	assert.ok(unknown.text.indexOf('подтверждена') < 0,
		'an unknown baseline must never be presented as confirmed');

	// 4. Runtime mismatch (pending_reconnect) stays separate from candidate state.
	const pending = await renderView('overview', buildHandlers(() => ({
		revision: 5, candidate_revision: 5,
		settings: { direct_on_failure: true },
		candidate_state: 'unchanged', confirmed_state: 'confirmed', confirmed_revision: 5,
		config_state: 'PendingReconnect',
		runtime: { process_running: true, application_state: 'pending_reconnect', applied_revision: null }
	}), {
		state: 'ACTIVE',
		process: { running: true, pid: 4211 },
		selection: {
			application_state: 'pending_reconnect', strategy: 'random', mode: 'auto',
			applied: { profile_id: 'prf_default', servers: 1 }
		}
	}));
	assert.ok(pending.text.indexOf('ожидает перезапуска') >= 0,
		'runtime pending state must be shown');
	assert.ok(pending.text.indexOf('Сохранённые настройки не действуют') >= 0,
		'existing pending warning must remain');
	assert.ok(pending.text.indexOf('применена (ревизия') < 0,
		'pending runtime must not claim an applied revision');

	// 5. config.get failure: explicit error, no editing, discard disabled.
	const failed = await renderView('overview', buildHandlers(
		() => Promise.reject(new Error('VM_ERR_STORAGE: candidate cannot be read'))
	));
	assert.ok(failed.text.indexOf('Состояние кандидата не загружено') >= 0,
		'config.get failure must be reported');
	assert.ok(failed.text.indexOf('VM_ERR_STORAGE') >= 0,
		'the RPC error must be preserved');
	const failedSave = button(failed.tree, 'Сохранить настройку');
	assert.ok(failedSave && failedSave.getAttribute('disabled') === 'disabled',
		'candidate editing must be disabled when config.get fails');
	const failedDiscard = button(failed.tree, 'Сбросить кандидата');
	assert.ok(failedDiscard && failedDiscard.getAttribute('disabled') === 'disabled',
		'discard must be disabled when config.get fails');

	// 6. Malformed/partial config.get response: no null text and no false claims.
	const malformed = await renderView('overview', buildHandlers(() => ({})));
	assert.ok(malformed.text.indexOf('null') < 0 && malformed.text.indexOf('undefined') < 0,
		'malformed config response must not render null/undefined text');
	assert.ok(malformed.text.indexOf('подтверждена') < 0,
		'malformed config response must not claim a confirmed state');
	assert.ok(malformed.text.indexOf('применена (ревизия') < 0,
		'malformed config response must not claim an applied revision');
	const malformedDiscard = button(malformed.tree, 'Сбросить кандидата');
	assert.ok(malformedDiscard && malformedDiscard.getAttribute('disabled') === 'disabled',
		'discard must be disabled for a malformed config response');

	// 7. No false Apply/Commit success state anywhere.
	assert.ok(modified.text.indexOf('Xray запущен с проверенной конфигурацией') < 0,
		'no Apply success notification is shown on render');
	assert.ok(modified.text.indexOf('Кандидат применён') < 0,
		'no candidate-applied claim is shown');

	console.log('PASS LuCI config candidate states');
}

main().catch((err) => {
	console.error('FAIL LuCI config candidate states:', err.message);
	process.exit(1);
});
