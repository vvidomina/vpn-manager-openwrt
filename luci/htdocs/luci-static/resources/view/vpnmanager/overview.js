'use strict';
'require view';
'require rpc';
'require ui';
'require view.vpnmanager.datetime as datetime';

/*
 * Overview. Every value comes from the application's own ubus methods. The
 * page keeps three things apart: configuration validation, process state and
 * observed outbound state. It never claims that device traffic is routed
 * through the VPN: system-wide interception belongs to Phase 6.
 */

var callStatus = rpc.declare({
	object: 'vpnmanager',
	method: 'status'
});

/*
 * The empty key keeps the whole response object. With `expect: { items: [] }`
 * LuCI 25.12 rpc.js returns the `items` array itself, and the consumer below
 * would read `result.items` as undefined. The declaration still validates the
 * response type. See analysis/117 and tools/luci/rpc-sandbox.js.
 */
var callServers = rpc.declare({
	object: 'vpnmanager.servers',
	method: 'list',
	expect: { '': { items: [] } }
});

var callStrategy = rpc.declare({
	object: 'vpnmanager.servers',
	method: 'get_strategy'
});

var callSetStrategy = rpc.declare({
	object: 'vpnmanager.servers',
	method: 'set_strategy',
	params: [ 'strategy' ]
});

var callSetOverride = rpc.declare({
	object: 'vpnmanager.servers',
	method: 'set_override',
	params: [ 'server_id' ]
});

var callEnable = rpc.declare({
	object: 'vpnmanager',
	method: 'enable',
	params: [ 'server_id', 'profile_id' ]
});

var callDisable = rpc.declare({
	object: 'vpnmanager',
	method: 'disable'
});

var callConfigGet = rpc.declare({
	object: 'vpnmanager.config',
	method: 'get'
});

var callConfigSet = rpc.declare({
	object: 'vpnmanager.config',
	method: 'set',
	params: [ 'patch', 'expected_revision' ]
});

var callConfigDiscard = rpc.declare({
	object: 'vpnmanager.config',
	method: 'discard',
	params: [ 'expected_revision' ]
});

var callConfigApply = rpc.declare({
	object: 'vpnmanager.config',
	method: 'apply',
	params: [ 'expected_revision', 'client_token' ]
});

var callOpStatus = rpc.declare({
	object: 'vpnmanager.operation',
	method: 'status',
	params: [ 'op_id' ]
});

function row(label, value) {
	return E('tr', { 'class': 'tr' }, [
		E('td', { 'class': 'td left', 'width': '33%' }, label),
		E('td', { 'class': 'td left' }, value)
	]);
}

/*
 * rpc.js appends a JavaScript stack trace to the message of a transport
 * failure. Only the first line is user-facing: internal paths and frames must
 * not reach the page. The stable VM_ERR_* code stays visible.
 */
function errorText(err) {
	if (!err)
		return _('Неизвестная ошибка');
	var text = String(err.message || err);
	var newline = text.indexOf('\n');
	if (newline >= 0)
		text = text.slice(0, newline);
	text = text.trim();
	if (err.code && text.indexOf(err.code) < 0)
		text = err.code + ': ' + text;
	return text;
}

/* E() renders a null child as the text "null"; optional notes are omitted. */
function isPresent(node) {
	return node != null;
}

function notifyError(err) {
	ui.addNotification(null, E('p', {}, errorText(err)), 'danger');
}

/*
 * The daemon reports an application error as a successful ubus reply whose
 * payload is {code, message} (analysis/12 §1). LuCI does not reject such a
 * reply, so every consumer must inspect the envelope itself.
 */
function rpcFailure(value) {
	if (value && typeof value.code === 'string' && value.code.indexOf('VM_ERR_') === 0) {
		var err = new Error(value.message || value.code);
		err.code = value.code;
		return err;
	}
	return null;
}

function checked(promise) {
	return promise.then(function(value) {
		var err = rpcFailure(value);
		if (err)
			throw err;
		return value;
	});
}

/* Keep a failed RPC result as a failure; never substitute a valid default. */
function settle(promise) {
	return promise.then(function(value) {
		var err = rpcFailure(value);
		if (err)
			return { ok: false, error: err };
		return { ok: true, data: value };
	}, function(err) {
		return { ok: false, error: err };
	});
}

function pollOperation(opId, done) {
	var tries = 0;

	function step() {
		callOpStatus(opId).then(function(st) {
			var opError = rpcFailure(st);
			if (opError) {
				done(opError);
				return;
			}
			if (st && st.state === 'running') {
				if (++tries > 120) {
					done(new Error(_('Превышено время ожидания операции.')), st);
					return;
				}
				window.setTimeout(step, 500);
				return;
			}
			if (st && st.state === 'failed')
				done(new Error(st.error || _('Операция не выполнена.')), st);
			else
				done(null, st);
		}).catch(done);
	}

	step();
}

function offloadStateText(value) {
	if (value === 'disabled')
		return _('выключено');
	if (value === 'enabled')
		return _('включено');
	return _('неизвестно');
}

function observabilityText(obs) {
	if (!obs)
		return _('нет данных');
	if (obs.engine_down)
		return _('процесс Xray не запущен');
	if (obs.cold_start)
		return _('холодный старт: наблюдений для выбранного набора серверов ещё нет');
	switch (obs.state) {
	case 'ok':
		return _('данные получены');
	case 'no_data':
		return _('первый цикл наблюдения ещё не завершён');
	case 'stale':
		return _('данные устарели');
	case 'error':
		return _('служба наблюдения недоступна') + (obs.error_code ? ' (' + obs.error_code + ')' : '');
	default:
		return obs.state;
	}
}

return view.extend({
	load: function() {
		return Promise.all([
			settle(callStatus()),
			settle(callServers()),
			settle(callStrategy()),
			datetime.load(),
			settle(callConfigGet())
		]);
	},

	render: function(data) {
		var statusResult = (data && data[0]) || { ok: false, error: null };
		if (!statusResult.ok) {
			// A failed status request says nothing about the Xray process. It
			// must not be shown as a stopped engine.
			return E('div', { 'class': 'cbi-map' }, [
				E('h2', {}, _('VPN Manager: состояние')),
				E('p', { 'class': 'alert-message danger' },
					_('Состояние VPN Manager недоступно: %s').format(errorText(statusResult.error)))
			]);
		}
		var status = statusResult.data || {};
		var zone = (data && data[3]) || 'UTC';
		var serversResult = (data && data[1]) || { ok: false, error: null };
		var servers = serversResult.ok ? ((serversResult.data && serversResult.data.items) || []) : [];
		var strategyResult = (data && data[2]) || { ok: false, error: null };
		var configResult = (data && data[4]) || { ok: false, error: null };
		var configData = configResult.ok ? (configResult.data || {}) : {};
		var configSettings = (configData.settings && typeof configData.settings === 'object') ? configData.settings : null;
		var configKnown = !!configSettings && typeof configSettings.direct_on_failure === 'boolean';
		var directOnFailure = configKnown ? configSettings.direct_on_failure : false;
		// S-3 candidate model: candidate revision is the optimistic-concurrency
		// token for set/discard; the confirmed baseline and runtime state are
		// separate and never inferred from the candidate.
		var candidateRevision = (typeof configData.candidate_revision === 'number')
			? configData.candidate_revision
			: (typeof configData.revision === 'number' ? configData.revision : null);
		var candidateState = typeof configData.candidate_state === 'string' ? configData.candidate_state : 'unknown';
		var confirmedState = typeof configData.confirmed_state === 'string' ? configData.confirmed_state : 'unknown';
		var confirmedRevision = (typeof configData.confirmed_revision === 'number') ? configData.confirmed_revision : null;
		var configRuntime = (configData.runtime && typeof configData.runtime === 'object') ? configData.runtime : null;
		// The status selection block and the config.get runtime block come from
		// the same engine observation; when the status is loaded it is the
		// runtime authority for the page. config.get remains the fallback.
		var transaction = (status.transaction && typeof status.transaction === 'object') ? status.transaction : null;
		var transactionActive = !!transaction && ['preparing', 'validating', 'preflight', 'staging', 'starting', 'applying', 'trial', 'committing', 'rolling_back'].indexOf(transaction.state) >= 0;
		var statusSelection = status.selection || null;
		var runtimeApplication = statusSelection && typeof statusSelection.application_state === 'string'
			? statusSelection.application_state
			: (configRuntime && typeof configRuntime.application_state === 'string'
				? configRuntime.application_state : 'unknown');
		var runtimeProcessKnown = !!configRuntime && typeof configRuntime.process_running === 'boolean';
		var runtimeAppliedRevision = configRuntime && typeof configRuntime.applied_revision === 'number'
			? configRuntime.applied_revision : null;
		var candidateStateText;
		switch (candidateState) {
		case 'modified':
			candidateStateText = _('изменён и отличается от подтверждённой конфигурации');
			break;
		case 'unchanged':
			candidateStateText = _('совпадает с подтверждённой конфигурацией');
			break;
		default:
			candidateStateText = _('отличие от подтверждённой конфигурации неизвестно');
			break;
		}
		var confirmedStateText;
		if (confirmedState === 'confirmed' && confirmedRevision != null)
			confirmedStateText = _('подтверждена (ревизия %s)').format(String(confirmedRevision));
		else if (confirmedState === 'confirmed')
			confirmedStateText = _('подтверждена');
		else
			confirmedStateText = _('неизвестна: подтверждённая базовая конфигурация не установлена');
		var runtimeConfigText;
		switch (runtimeApplication) {
		case 'applied':
			runtimeConfigText = runtimeAppliedRevision != null
				? _('применена (ревизия %s)').format(String(runtimeAppliedRevision))
				: _('применена');
			break;
		case 'pending_reconnect':
			runtimeConfigText = _('ожидает перезапуска: Xray использует предыдущую конфигурацию');
			break;
		case 'not_applied':
			runtimeConfigText = _('не активна: Xray не запущен');
			break;
		default:
			runtimeConfigText = _('неизвестно после перезапуска демона');
			break;
		}
		if (!configRuntime || !runtimeProcessKnown)
			runtimeConfigText = _('нет данных');
		var candidateMismatchNote = configResult.ok && candidateState === 'modified'
			? E('p', { 'class': 'alert-message warning' },
				_('Кандидат изменён и отличается от подтверждённой конфигурации. Изменения кандидата не применены и не изменяют запущенный Xray или политику.'))
			: null;
		var confirmedUnknownNote = configResult.ok && confirmedState !== 'confirmed'
			? E('p', { 'class': 'alert-message warning' },
				_('Подтверждённая конфигурация неизвестна: сохранённый файл настроек не доказывает, что конфигурация была применена. Сброс кандидата невозможен до появления подтверждённой базовой конфигурации.'))
			: null;
		var discardAvailable = configResult.ok && configKnown && confirmedState === 'confirmed' &&
			confirmedRevision != null && candidateRevision != null;
		var savedStrategy = strategyResult.ok ? (strategyResult.data || {}) : {};
		var runtimeSelection = status.selection || null;
		var selection = runtimeSelection || savedStrategy;
		var selectionKnown = !!runtimeSelection;
		var processKnown = !!status.process && typeof status.process.running === 'boolean';
		var process = status.process || {};
		var obs = status.observability || null;
		var applied = selection.applied || null;
		var applicationText;
		switch (selectionKnown ? selection.application_state : null) {
		case 'applied':
			applicationText = _('применена: профиль %s, серверов: %s').format(
				applied && applied.profile_id || '—', applied ? String(applied.servers) : '—');
			break;
		case 'pending_reconnect':
			applicationText = _('сохранённые изменения не применены; Xray использует предыдущую конфигурацию');
			break;
		case 'unknown':
			applicationText = _('неизвестно после перезапуска демона');
			break;
		case 'not_applied':
			applicationText = _('нет; Xray не запущен');
			break;
		default:
			applicationText = _('нет данных');
		}
		var pendingNote = selectionKnown && selection.application_state === 'pending_reconnect'
			? E('p', { 'class': 'alert-message warning' },
				_('Сохранённые настройки не действуют. Xray использует конфигурацию, с которой был запущен. Чтобы применить сохранённые настройки, остановите и снова запустите Xray.'))
			: null;

		// D-27/D-54: the Flow Offload warning comes from the same capability
		// probe Policy Manager uses for Apply. An unknown state is never shown as
		// disabled, and the UI never changes these OpenWrt settings.
		var flowOffload = (status.flow_offload && typeof status.flow_offload === 'object') ? status.flow_offload : null;
		var flowSoftware = flowOffload ? flowOffload.software : null;
		var flowHardware = flowOffload ? flowOffload.hardware : null;
		var flowWarning = !flowOffload || flowOffload.warning === true ||
			flowSoftware !== 'disabled' || flowHardware !== 'disabled';
		var flowDetail = flowOffload && typeof flowOffload.detail === 'string' && flowOffload.detail !== ''
			? flowOffload.detail : null;
		var flowWarningNote = flowWarning
			? E('div', { 'class': 'alert-message warning' }, [
				E('p', {}, _('Обнаружена несовместимость Flow Offload. Системное ускорение сетевого трафика может обходить VPN-перехват. Проблема связана с настройками OpenWrt и не устраняется включением или выключением VPN Manager.')),
				E('p', {}, _('Отключите программное и аппаратное ускорение Flow Offload в настройках OpenWrt вручную, прежде чем VPN Manager сможет включить перехват. VPN Manager не изменяет эти параметры.')),
				flowDetail ? E('p', {}, flowDetail) : null
			].filter(isPresent))
			: null;

		var nameByID = {};
		servers.forEach(function(s) { nameByID[s.id] = s.name; });

		var observationRows = [];
		if (obs && (obs.servers || []).length) {
			observationRows = obs.servers.map(function(rec) {
				return E('tr', { 'class': 'tr' }, [
					E('td', { 'class': 'td left' }, nameByID[rec.server_id] || rec.server_id),
					E('td', { 'class': 'td left' }, rec.selected ? _('выбран селектором') : _('не выбран селектором')),
					E('td', { 'class': 'td left' }, rec.alive ? _('доступен') : _('недоступен')),
					E('td', { 'class': 'td left' }, rec.alive && rec.delay_ms ? String(rec.delay_ms) + ' ms' : '—'),
					E('td', { 'class': 'td left' }, rec.fresh ? _('актуально') : _('устарело'))
				]);
			});
		}

		// Fallback and cold-start notes are application diagnostics derived from
		// the running Xray balancer and fresh Observatory data. They do not prove
		// packet routing; the page keeps that distinction explicit.
		var fallbackNote = null;
		var obsStrategy = (obs && obs.strategy) || selection.strategy || '';
		if (obs && obs.cold_start && (obsStrategy === 'leastPing' || obsStrategy === 'leastLoad')) {
			if (obs.fallback && obs.fallback.active) {
				fallbackNote = E('p', { 'class': 'alert-message warning' },
					obs.fallback.mode === 'block'
						? _('Холодный старт: наблюдений ещё нет, стратегия %s не может выбрать сервер, поэтому трафик направляется в blackhole (fallback-заглушка).').format(obsStrategy)
						: _('Холодный старт: наблюдений ещё нет, стратегия %s не может выбрать сервер, поэтому трафик направляется напрямую (DIRECT, direct_on_failure).').format(obsStrategy));
			} else {
				fallbackNote = E('p', { 'class': 'alert-message warning' },
					_('Холодный старт для стратегии %s: наблюдений ещё нет. Режим fallback не подтверждён, поскольку настройки недоступны или не прочитаны; не считайте это подтверждением DIRECT.').format(obsStrategy));
			}
		} else if (obs && obs.cold_start) {
			fallbackNote = E('p', { 'class': 'alert-message warning' },
				_('Холодный старт: наблюдений ещё нет. Стратегия %s считает непроверенные серверы доступными и не переключается на fallback.').format(obsStrategy || '—'));
		} else if (obs && obs.fallback && obs.fallback.active) {
			fallbackNote = E('p', { 'class': 'alert-message warning' },
				obs.fallback.mode === 'block'
					? _('Выбранные серверы недоступны. Трафик, предназначенный для VPN, не выходит напрямую (blackhole).')
					: _('Выбранные серверы недоступны. Трафик, предназначенный для VPN, идёт напрямую (DIRECT, direct_on_failure).'));
		}

		var selectionControls = serversResult.ok && strategyResult.ok && selectionKnown;
		var strategySelect = E('select', { 'class': 'cbi-input-select', 'disabled': selectionControls ? null : 'disabled' }, [
			[ 'random', _('Случайный выбор') ],
			[ 'roundRobin', _('По очереди') ],
			[ 'leastPing', _('По минимальной задержке') ],
			[ 'leastLoad', _('По доступной оценке Xray') ]
		].map(function(pair) {
			return E('option', { 'value': pair[0], 'selected': ((selection.strategy || 'random') === pair[0]) ? 'selected' : null }, pair[1]);
		}));

		var overrideSelect = E('select', { 'class': 'cbi-input-select', 'disabled': selectionControls ? null : 'disabled' }, [
			E('option', { 'value': '', 'selected': (selection.mode !== 'manual') ? 'selected' : null }, _('Автоматически (по стратегии)'))
		].concat(servers.map(function(s) {
			return E('option', {
				'value': s.id,
				'selected': (selection.mode === 'manual' && selection.override_server_id === s.id) ? 'selected' : null
			}, s.name);
		})));

		var directOnFailureCheckbox = E('input', {
			'type': 'checkbox',
			'checked': directOnFailure ? 'checked' : null,
			'disabled': configKnown ? null : 'disabled'
		});

		function saveConfig() {
			if (!configKnown || candidateRevision == null) {
				notifyError(new Error(_('Настройки недоступны.')));
				return;
			}
			checked(callConfigSet({ direct_on_failure: !!directOnFailureCheckbox.checked }, candidateRevision)).then(function(res) {
				ui.addNotification(null, E('p', {}, _('Кандидат сохранён. Подтверждённая конфигурация, запущенный Xray, политика и намерение включения VPN не изменялись; для активации используйте «Применить конфигурацию».')), 'info');
				window.setTimeout(function() { window.location.reload(); }, 600);
			}).catch(notifyError);
		}

		function applyCandidate() {
			if (!configKnown || candidateRevision == null) {
				notifyError(new Error(_('Настройки недоступны.')));
				return;
			}
			if (!window.confirm(_('Применить кандидат и подтвердить конфигурацию? Транзакция проверит локальную готовность Xray, TPROXY и политики (P6 READY_LOCAL). Это не проверяет внешнее VPN-подключение, доступность сервера или выход трафика.')))
				return;
			var token = 'apply-' + Date.now() + '-' + Math.random().toString(36).slice(2);
			checked(callConfigApply(candidateRevision, token)).then(function(res) {
				if (!res || !res.op_id) {
					notifyError(new Error(_('Операция Apply не создана.')));
					return;
				}
				return new Promise(function(resolve, reject) {
					pollOperation(res.op_id, function(err, st) {
						if (err) {
							reject(err);
							return;
						}
						if (st && st.transaction && st.transaction.state !== 'committed') {
							reject(new Error(_('Применение не подтверждено: транзакция завершилась в состоянии %s.').format(String(st.transaction.state))));
							return;
						}
						resolve(st);
					});
				});
			}).then(function() {
				ui.addNotification(null, E('p', {}, _('Кандидат применён и подтверждён. Локальная готовность READY_LOCAL подтверждена; внешнее VPN-подключение и выход трафика этой проверкой не подтверждаются.')), 'info');
				window.setTimeout(function() { window.location.reload(); }, 600);
			}).catch(notifyError);
		}

		function discardCandidate() {
			if (!discardAvailable) {
				notifyError(new Error(_('Сброс кандидата невозможен: подтверждённая базовая конфигурация не установлена.')));
				return;
			}
			checked(callConfigDiscard(candidateRevision)).then(function(res) {
				ui.addNotification(null, E('p', {}, _('Кандидат восстановлен из подтверждённой конфигурации. Запущенный Xray, политика и намерение включения VPN не изменялись.')), 'info');
				window.setTimeout(function() { window.location.reload(); }, 600);
			}).catch(notifyError);
		}

		function saveSelection() {
			if (!selectionControls) {
				ui.addNotification(null, E('p', {}, _('Выбор сервера недоступен: данные состояния не загружены.')), 'warning');
				return;
			}
			var override = overrideSelect.value;
			checked(callSetStrategy(strategySelect.value)).then(function(res) {
				return res && res.op_id ? new Promise(function(resolve, reject) {
					pollOperation(res.op_id, function(err) { err ? reject(err) : resolve(); });
				}) : null;
			}).then(function() {
				return checked(callSetOverride(override));
			}).then(function(res) {
				if (res && res.op_id) {
					return new Promise(function(resolve, reject) {
						pollOperation(res.op_id, function(err) { err ? reject(err) : resolve(); });
					});
				}
				return null;
			}).then(function() {
				ui.addNotification(null, E('p', {}, _('Выбор сервера сохранён.')), 'info');
				window.setTimeout(function() { window.location.reload(); }, 600);
			}).catch(notifyError);
		}

		function engineAction(action) {
			// D-56: confirm after showing the connection-affinity warning.
			if (!window.confirm(_('Изменения политики вступают в силу немедленно для новых соединений. Существующие соединения могут продолжать использовать предыдущую политику, пока они не завершатся или не истечёт срок их состояния соединения. При переключении с DIRECT на PROXY существующие соединения могут временно продолжать передавать трафик напрямую, без использования VPN.')))
				return;
			var call = action === 'enable' ? callEnable() : callDisable();
			checked(call).then(function(res) {
				if (!res || !res.op_id) {
					notifyError(new Error(_('Операция не создана.')));
					return;
				}
				pollOperation(res.op_id, function(err) {
					if (err) {
						notifyError(err);
						return;
					}
					ui.addNotification(null, E('p', {}, action === 'enable'
						? _('Xray запущен с проверенной конфигурацией.')
						: _('Xray остановлен.')), 'info');
					window.setTimeout(function() { window.location.reload(); }, 600);
				});
			}).catch(notifyError);
		}

		var transactionRows = [];
		if (transaction) {
			var txStateText;
			switch (transaction.state) {
			case 'committed':
				txStateText = _('подтверждена (Commit завершён)');
				break;
			case 'rolled_back':
				txStateText = _('отменена откатом P8');
				break;
			case 'rollback_failed':
				txStateText = _('критическое состояние: откат P8 не подтверждён');
				break;
			case 'recovery_failed':
				txStateText = _('ошибка восстановления после сбоя');
				break;
			default:
				txStateText = transactionActive
					? _('выполняется: %s').format(String(transaction.phase || transaction.state))
					: String(transaction.state || '—');
				break;
			}
			transactionRows.push(row(_('Транзакция Apply (D-06)'), txStateText));
			if (transaction.p2) {
				var p2Text = String(transaction.p2.status || '—') + (transaction.p2.reason ? ': ' + transaction.p2.reason : '');
				transactionRows.push(row(_('P2 (проверка выхода)'), p2Text));
			}
			if (transaction.p6) {
				var p6Text = String(transaction.p6.status || '—');
				if (transaction.p6.status === 'READY_LOCAL') {
					p6Text = _('READY_LOCAL: подтверждена только локальная готовность Xray, TCP/UDP TPROXY, IP_TRANSPARENT и применённой политики. Внешнее VPN-подключение, доступность сервера и выход трафика не проверяются.');
				} else if (transaction.p6.reason) {
					p6Text += ': ' + transaction.p6.reason;
				}
				transactionRows.push(row(_('P6 (локальная готовность)'), p6Text));
			}
			if (transaction.rollback) {
				var rbText = transaction.rollback.succeeded ? _('выполнен') : _('не подтверждён');
				if (transaction.rollback.error)
					rbText += ': ' + transaction.rollback.error;
				transactionRows.push(row(_('Откат P8'), rbText));
			}
			if (transaction.recovery) {
				var recText = transaction.recovery.succeeded ? _('успешно') : _('ошибка');
				if (transaction.recovery.reason)
					recText += ': ' + transaction.recovery.reason;
				transactionRows.push(row(_('Восстановление после сбоя'), recText));
			}
			if (transaction.error) {
				transactionRows.push(row(_('Ошибка транзакции'), String(transaction.error)));
			}
		}

		return E('div', { 'class': 'cbi-map' }, [
			E('h2', {}, _('VPN Manager: состояние')),
			E('table', { 'class': 'table' }, [
				row(_('Состояние демона'), status.state || _('нет данных')),
				row(_('Причина'), status.reason || '—'),
				row(_('Конфигурация'), status.config ? (status.config + (status.config_error ? ': ' + status.config_error : '')) : '—'),
				row(_('Процесс Xray'), !processKnown
					? _('нет данных')
					: process.running ? _('запущен, PID %s').format(String(process.pid || '—')) : _('остановлен')),
				row(_('Применённая конфигурация'), applicationText),
				row(_('Наблюдение'), observabilityText(obs)),
				row(_('Кандидат конфигурации'), candidateStateText),
				row(_('Подтверждённая конфигурация'), confirmedStateText),
				row(_('Состояние применения настроек'), runtimeConfigText),
				row(_('Стратегия'), selection.strategy || '—'),
				row(_('Режим выбора'), selection.mode === 'manual'
					? _('вручную: %s').format(nameByID[selection.override_server_id] || selection.override_server_id)
					: selection.mode === 'auto' ? _('автоматически') : _('нет данных')),
				row(_('Flow Offload (программный)'), offloadStateText(flowSoftware)),
				row(_('Flow Offload (аппаратный)'), offloadStateText(flowHardware)),
				row(_('Наблюдение за состоянием'), datetime.format(status.observed_at, zone))
			].concat(transactionRows)),
			flowWarningNote,
			candidateMismatchNote,
			confirmedUnknownNote,
			pendingNote,
			E('p', { 'class': 'cbi-section-descr' },
				_('Состояние процесса и наблюдение за серверами не доказывают, что трафик устройств направлен через VPN.')),
			E('div', { 'class': 'cbi-page-actions' }, [
				E('button', { 'class': 'btn cbi-button cbi-button-apply', 'click': function() { engineAction('enable'); } }, _('Запустить Xray')),
				' ',
				E('button', { 'class': 'btn cbi-button cbi-button-reset', 'click': function() { engineAction('disable'); } }, _('Остановить Xray'))
			]),
			E('div', { 'class': 'cbi-section' }, [
				E('h3', {}, _('Кандидат конфигурации')),
				!configResult.ok
					? E('p', { 'class': 'alert-message warning' },
						_('Состояние кандидата не загружено: %s').format(errorText(configResult.error)))
					: null,
				E('p', { 'class': 'cbi-section-descr' },
					_('Изменения сохраняются только в кандидате. Они не меняют подтверждённую конфигурацию, запущенный Xray, политику и намерение включения VPN. Применение кандидата выполняется только подтверждённой транзакцией D-06.')),
				E('p', { 'class': 'cbi-section-descr' },
					_('«Применить конфигурацию» запускает единый pipeline P0–P8 для LuCI, ubus и CLI: проверка кандидата, staging политики, запуск Xray, применение политики, локальная готовность P6 READY_LOCAL и Commit с полным last-good снимком. READY_LOCAL не подтверждает внешнее VPN-подключение или выход трафика.')),
				E('div', { 'class': 'cbi-page-actions' }, [
					E('button', {
						'class': 'btn cbi-button cbi-button-reset',
						'disabled': discardAvailable ? null : 'disabled',
						'click': discardCandidate
					}, _('Сбросить кандидата')),
					' ',
					E('button', {
						'class': 'btn cbi-button cbi-button-apply',
						'disabled': (configKnown && candidateRevision != null && !transactionActive) ? null : 'disabled',
						'click': applyCandidate
					}, _('Применить конфигурацию'))
				])
			].filter(isPresent)),
			E('div', { 'class': 'cbi-section' }, [
				E('h3', {}, _('При недоступности серверов')),
				!configResult.ok
					? E('p', { 'class': 'alert-message warning' },
						_('Настройки недоступны: %s').format(errorText(configResult.error)))
					: null,
				!configKnown
					? E('p', { 'class': 'alert-message warning' },
						_('Сохранённое значение direct_on_failure не загружено; изменение недоступно.'))
					: null,
				E('div', { 'class': 'cbi-value' }, [
					E('label', { 'class': 'cbi-value-title' }, _('Направлять трафик напрямую (DIRECT)')),
					directOnFailureCheckbox
				]),
				E('p', { 'class': 'cbi-section-descr' },
					_('Если флажок снят, при недоступности всех серверов трафик направляется в blackhole. Значение сохраняется только в кандидате; оно не меняет подтверждённую конфигурацию и не применяется к запущенному Xray.')),
				E('div', { 'class': 'cbi-page-actions' },
					E('button', {
						'class': 'btn cbi-button cbi-button-save',
						'disabled': configKnown ? null : 'disabled',
						'click': saveConfig
					}, _('Сохранить настройку')))
			].filter(isPresent)),
			E('div', { 'class': 'cbi-section' }, [
				E('h3', {}, _('Выбор сервера')),
				!strategyResult.ok
					? E('p', { 'class': 'alert-message warning' },
						_('Настройки выбора сервера недоступны: %s').format(errorText(strategyResult.error)))
					: null,
				!selectionKnown
					? E('p', { 'class': 'alert-message warning' },
						_('Состояние применения не загружено; изменение выбора недоступно.'))
					: null,
				!serversResult.ok
					? E('p', { 'class': 'alert-message warning' },
						_('Список серверов недоступен: %s. Изменение выбора недоступно.').format(errorText(serversResult.error)))
					: null,
				E('div', { 'class': 'cbi-value' }, [
					E('label', { 'class': 'cbi-value-title' }, _('Стратегия')),
					strategySelect
				]),
				E('div', { 'class': 'cbi-value' }, [
					E('label', { 'class': 'cbi-value-title' }, _('Сервер')),
					overrideSelect
				]),
				E('div', { 'class': 'cbi-page-actions' },
					E('button', {
						'class': 'btn cbi-button cbi-button-save',
						'disabled': selectionControls ? null : 'disabled',
						'click': saveSelection
					}, _('Сохранить выбор')))
			].filter(isPresent)),
			E('div', { 'class': 'cbi-section' }, [
				E('h3', {}, _('Наблюдение за серверами (Xray Observatory)')),
				fallbackNote,
				observationRows.length
					? E('table', { 'class': 'table' }, [
						E('tr', { 'class': 'tr' }, [
							E('th', { 'class': 'th' }, _('Сервер')),
							E('th', { 'class': 'th' }, _('В селекторе')),
							E('th', { 'class': 'th' }, _('Состояние')),
							E('th', { 'class': 'th' }, _('Задержка')),
							E('th', { 'class': 'th' }, _('Свежесть'))
						])
					].concat(observationRows))
					: E('p', {}, observabilityText(obs))
			].filter(isPresent))
		].filter(isPresent));
	},

	handleSaveApply: null,
	handleSave: null,
	handleReset: null
});
