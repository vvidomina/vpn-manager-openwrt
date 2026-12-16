'use strict';
'require view';
'require rpc';
'require ui';
'require view.vpnmanager.datetime as datetime';

/*
 * Subscriptions and the server registry. Every value on this page comes from
 * the application's own ubus methods; the page has no UCI or filesystem access.
 * Secrets (URLs, UUIDs, passwords) are never returned by the API.
 */

/*
 * The empty key keeps the whole response object. With `expect: { items: [] }`
 * LuCI 25.12 rpc.js returns the `items` array itself, so `result.items` below
 * would be undefined and a successful response would render as "no
 * subscriptions". See analysis/117 and tools/luci/rpc-sandbox.js.
 */
var callList = rpc.declare({
	object: 'vpnmanager.subscriptions',
	method: 'list',
	expect: { '': { items: [] } }
});

var callAdd = rpc.declare({
	object: 'vpnmanager.subscriptions',
	method: 'add',
	params: [ 'url', 'file', 'json', 'name', 'restricted' ]
});

var callPreview = rpc.declare({
	object: 'vpnmanager.subscriptions',
	method: 'preview',
	params: [ 'url', 'file', 'json', 'name', 'restricted' ]
});

var callConfirm = rpc.declare({
	object: 'vpnmanager.subscriptions',
	method: 'confirm',
	params: [ 'preview_id', 'allow_partial' ]
});

var callCancelPreview = rpc.declare({
	object: 'vpnmanager.subscriptions',
	method: 'cancel_preview',
	params: [ 'preview_id' ]
});

var callUpdate = rpc.declare({
	object: 'vpnmanager.subscriptions',
	method: 'update',
	params: [ 'id' ]
});

var callRemove = rpc.declare({
	object: 'vpnmanager.subscriptions',
	method: 'remove',
	params: [ 'id', 'confirm' ]
});

var callReport = rpc.declare({
	object: 'vpnmanager.subscriptions',
	method: 'report',
	params: [ 'id' ]
});

var callOpStatus = rpc.declare({
	object: 'vpnmanager.operation',
	method: 'status',
	params: [ 'op_id' ]
});

var callServers = rpc.declare({
	object: 'vpnmanager.servers',
	method: 'list',
	params: [ 'subscription_id' ],
	expect: { '': { items: [] } }
});

var callGetAuto = rpc.declare({
	object: 'vpnmanager.subscriptions',
	method: 'get_autoupdate',
	expect: { '': { enabled: false, interval_hours: 24 } }
});

var callSetAuto = rpc.declare({
	object: 'vpnmanager.subscriptions',
	method: 'set_autoupdate',
	params: [ 'enabled', 'interval_hours' ]
});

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
 * reply, so every consumer must inspect the envelope itself; a failed read is
 * never a valid empty value.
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

/*
 * The update is a long operation: the call returns op_id, the state is polled
 * through vpnmanager.operation.status, and the final import report is read
 * through vpnmanager.subscriptions.report. The wait is bounded.
 */
function pollOperation(opId, done) {
	var tries = 0;
	var MAX_TRIES = 120;

	function step() {
		callOpStatus(opId).then(function(st) {
			var opError = rpcFailure(st);
			if (opError) {
				done(opError);
				return;
			}
			if (st && st.state === 'running') {
				tries++;
				if (tries > MAX_TRIES) {
					done(new Error(_('Превышено время ожидания обновления.')));
					return;
				}
				window.setTimeout(step, 500);
				return;
			}
			if (st && st.state === 'failed') {
				done(new Error(st.error || _('Обновление не выполнено.')));
				return;
			}
			done(null);
		}).catch(function(err) {
			done(err || new Error(_('Не удалось получить состояние операции.')));
		});
	}

	step();
}

function cell(text) {
	return E('td', { 'class': 'td left' }, text == null || text === '' ? '—' : text);
}

function reportBox(report) {
	var entries = report.rejected || [];
	var rows = [
		E('p', {}, _('Принято: %d, отклонено: %d').format(report.accepted || 0, entries.length))
	];
	if (report.format)
		rows.push(E('p', {}, _('Формат: %s').format(report.format)));
	if (entries.length) {
		rows.push(E('ul', {}, entries.map(function(entry) {
			return E('li', {}, _('Строка %d: %s').format(entry.index, entry.reason));
		})));
	}
	var warnings = report.warnings || [];
	if (warnings.length) {
		rows.push(E('ul', {}, warnings.map(function(warning) {
			return E('li', {}, warning);
		})));
	}
	return E('div', { 'class': 'cbi-section' }, rows);
}

return view.extend({
	load: function() {
		return Promise.all([
			settle(callList()),
			settle(callGetAuto()),
			datetime.load()
		]).then(function(res) {
			return { list: res[0], auto: res[1], zone: res[2] };
		});
	},

	render: function(data) {
		var listResult = (data && data.list) || { ok: false, error: null };
		if (!listResult.ok) {
			// The subscription list is the page's primary data. A failed read is
			// not an empty registry, and it must not leave editing controls that
			// suggest the stored state is known.
			return E('div', { 'class': 'cbi-map' }, [
				E('h2', {}, _('VPN Manager: подписки')),
				E('p', { 'class': 'alert-message danger' },
					_('Не удалось загрузить подписки: %s').format(errorText(listResult.error)))
			]);
		}
		var subs = (listResult.data && listResult.data.items) || [];
		var autoResult = (data && data.auto) || { ok: false, error: null };
		var auto = autoResult.ok ? (autoResult.data || {}) : {};
		var zone = (data && data.zone) || 'UTC';
		var autoEditable = autoResult.ok;
		var self = this;

		var nameInput = E('input', { 'class': 'cbi-input-text', 'type': 'text', 'placeholder': _('Название') });
		var urlInput = E('input', { 'class': 'cbi-input-text', 'type': 'text', 'placeholder': 'https://…' });
		var jsonInput = E('textarea', { 'class': 'cbi-input-text', 'rows': '6', 'placeholder': _('Xray JSON: один outbound, массив или полная конфигурация') });
		var jsonFileInput = E('input', { 'type': 'file', 'accept': '.json,.txt,application/json,text/plain', 'change': function() {
			var file = jsonFileInput.files && jsonFileInput.files[0];
			if (!file)
				return;
			if (file.size > 1024 * 1024) {
				ui.addNotification(null, E('p', {}, _('Файл слишком большой.')), 'warning');
				return;
			}
			var reader = new FileReader();
			reader.onload = function() { jsonInput.value = String(reader.result || ''); };
			reader.onerror = function() { notifyError(new Error(_('Не удалось прочитать файл.'))); };
			reader.readAsText(file);
		} });
		var serverInput = E("input", { "class": "cbi-input-text", "type": "text", "placeholder": "vless://... / vmess://... / trojan://... / hysteria2://..." });
		var textFileContent = "";
		var textFileName = "";
		var textFileInput = E("input", { "type": "file", "accept": ".txt,text/plain", "change": function() {
			var file = textFileInput.files && textFileInput.files[0];
			if (!file) return;
			if (file.size > 1024 * 1024) { ui.addNotification(null, E("p", {}, _("Файл слишком большой.")), "warning"); return; }
			var reader = new FileReader();
			reader.onload = function() { textFileContent = String(reader.result || ""); textFileName = file.name; ui.addNotification(null, E("p", {}, _("Прочитан файл: %s").format(file.name)), "info"); };
			reader.onerror = function() { notifyError(new Error(_("Не удалось прочитать файл."))); };
			reader.readAsText(file);
		} });
		var restrictedInput = E('input', { 'type': 'checkbox' });
		var previewArea = E('div', {});
		var reportArea = E('div', {});
		var serversArea = E('div', {});
		var currentPreview = null;
		var updating = false;

		function sourceValues() {
			var urlValue = (urlInput.value || '').trim();
			var serverValue = (serverInput.value || '').trim();
			var jsonValue = (jsonInput.value || '').trim();
			var textValue = textFileContent ? String(textFileContent).trim() : '';
			var active = 0;
			if (urlValue) active++;
			if (serverValue) active++;
			if (jsonValue) active++;
			if (textValue) active++;
			if (active > 1)
				return { conflict: true, name: (nameInput.value || '').trim(), url: urlValue, server: serverValue, json: jsonValue, text: textValue };
			var jsonContent = '';
			if (serverValue)
				jsonContent = serverValue;
			else if (textValue)
				jsonContent = textValue;
			else if (jsonValue)
				jsonContent = jsonValue;
			return {
				name: (nameInput.value || '').trim(),
				url: urlValue,
				file: '',
				json: jsonContent,
				conflict: false
			};
		}

		function isServerUri(value) {
			return /^(vless|vmess|trojan|hysteria2|hy2):\/\//i.test((value || '').trim());
		}
		function addSubscription() {
			var src = sourceValues();
			if (src.conflict) {
				ui.addNotification(null, E('p', {}, _('Используйте только один источник: URL, Сервер, текстовый файл или Xray JSON.')), 'warning');
				return;
			}
			if (isServerUri(src.url)) {
				ui.addNotification(null, E('p', {}, _('Ссылка сервера должна вводиться в поле «Сервер», а не в URL.')), 'warning');
				return;
			}
			if (!src.name || (!src.url && !src.file && !src.json)) {
				ui.addNotification(null, E('p', {}, _('Укажите название и один источник: URL, файл или Xray JSON.')), 'warning');
				return;
			}
			if (src.json) {
				previewImport();
				return;
			}
			checked(callAdd(src.url, src.file, '', src.name, restrictedInput.checked)).then(function(res) {
				reportArea.replaceChildren(reportBox(res.report || {}));
				ui.addNotification(null, E('p', {}, _('Подписка добавлена.')), 'info');
				window.setTimeout(function() { window.location.reload(); }, 800);
			}).catch(notifyError);
		}

		function previewImport() {
			var src = sourceValues();
			if (src.conflict) {
				ui.addNotification(null, E('p', {}, _('Используйте только один источник: URL, Сервер, текстовый файл или Xray JSON.')), 'warning');
				return;
			}
			if (isServerUri(src.url)) {
				ui.addNotification(null, E('p', {}, _('Ссылка сервера должна вводиться в поле «Сервер», а не в URL.')), 'warning');
				return;
			}
			if (!src.name || (!src.url && !src.file && !src.json)) {
				ui.addNotification(null, E('p', {}, _('Укажите название и один источник: URL, файл или Xray JSON.')), 'warning');
				return;
			}
			checked(callPreview(src.url, src.file, src.json, src.name, restrictedInput.checked)).then(function(preview) {
				currentPreview = preview;
				previewArea.replaceChildren(previewBox(preview));
			}).catch(notifyError);
		}

		function previewBox(preview) {
			var servers = preview.servers || [];
			var rejections = preview.rejections || [];
			var counts = preview.protocol_counts || {};
			var countText = Object.keys(counts).map(function(key) {
				return key + ': ' + counts[key];
			}).join(', ');
			var rows = [
				E('p', {}, _('Формат: %s; кандидатов: %d; серверов: %d; отклонено: %d').format(
					preview.format || '—', preview.candidates || 0, preview.accepted || 0, preview.rejected_count || 0)),
				E('p', {}, _('Протоколы: %s').format(countText || '—'))
			];
			if (servers.length) {
				rows.push(E('table', { 'class': 'table' }, [
					E('tr', { 'class': 'tr' }, [
						E('th', { 'class': 'th' }, _('Название')),
						E('th', { 'class': 'th' }, _('Протокол')),
						E('th', { 'class': 'th' }, _('Адрес')),
						E('th', { 'class': 'th' }, _('Транспорт'))
					])
				].concat(servers.map(function(srv) {
					return E('tr', { 'class': 'tr' }, [
						cell(srv.name),
						cell(srv.protocol),
						cell(srv.host + ':' + srv.port),
						cell(srv.transport + ' / ' + srv.security)
					]);
				}))));
			} else {
				rows.push(E('p', {}, _('Нет серверов для импорта.')));
			}
			var warnings = preview.warnings || [];
			if (warnings.length)
				rows.push(E('ul', {}, warnings.map(function(w) { return E('li', {}, w); })));
			if ((preview.ignored_sections || []).length)
				rows.push(E('p', {}, _('Игнорируются системные разделы: %s').format(preview.ignored_sections.join(', '))));
			if (rejections.length)
				rows.push(E('ul', {}, rejections.map(function(entry) {
					return E('li', {}, _('Outbound %d: %s').format(entry.index, entry.reason));
				})));
			var partial = E('input', { 'type': 'checkbox' });
			if (rejections.length)
				rows.push(E('label', {}, [ partial, ' ', _('Подтвердить частичный импорт') ]));
			rows.push(E('div', { 'class': 'cbi-page-actions' }, [
				E('button', { 'class': 'btn cbi-button cbi-button-apply', 'disabled': servers.length ? null : 'disabled', 'click': function() {
					confirmedImport(preview.preview_id, partial.checked);
				} }, _('Подтвердить импорт')),
				' ',
				E('button', { 'class': 'btn cbi-button', 'click': function() { cancelPreview(preview.preview_id); } }, _('Отмена'))
			]));
			return E('div', { 'class': 'cbi-section' }, rows);
		}

		function confirmedImport(previewId, allowPartial) {
			checked(callConfirm(previewId, !!allowPartial)).then(function(res) {
				currentPreview = null;
				previewArea.replaceChildren();
				reportArea.replaceChildren(reportBox(res.report || {}));
				ui.addNotification(null, E('p', {}, _('Импорт подтверждён.')), 'info');
				window.setTimeout(function() { window.location.reload(); }, 800);
			}).catch(function(err) {
				previewArea.replaceChildren(E('p', { 'class': 'alert-message danger' }, errorText(err)));
				notifyError(err);
			});
		}

		function cancelPreview(previewId) {
			checked(callCancelPreview(previewId)).then(function() {
				currentPreview = null;
				previewArea.replaceChildren();
				ui.addNotification(null, E('p', {}, _('Предпросмотр отменён.')), 'info');
			}).catch(notifyError);
		}

		function updateSubscription(id) {
			if (updating)
				return;
			updating = true;
			reportArea.replaceChildren(E('p', {}, _('Обновление подписки…')));
			checked(callUpdate(id)).then(function(res) {
				if (!res || !res.op_id) {
					updating = false;
					notifyError(new Error(_('Операция обновления не создана.')));
					return;
				}
				pollOperation(res.op_id, function(err) {
					if (err) {
						updating = false;
						reportArea.replaceChildren(E('p', {}, errorText(err)));
						notifyError(err);
						return;
					}
					checked(callReport(id)).then(function(report) {
						updating = false;
						reportArea.replaceChildren(reportBox(report || {}));
						ui.addNotification(null, E('p', {}, _('Подписка обновлена.')), 'info');
						window.setTimeout(function() { window.location.reload(); }, 800);
					}).catch(function(fetchErr) {
						updating = false;
						notifyError(fetchErr);
					});
				});
			}).catch(function(err) {
				updating = false;
				notifyError(err);
			});
		}

		function removeSubscription(id, name) {
			if (!window.confirm(_('Удалить подписку «%s» и её серверы?').format(name)))
				return;
			checked(callRemove(id, true)).then(function() {
				ui.addNotification(null, E('p', {}, _('Подписка удалена.')), 'info');
				window.setTimeout(function() { window.location.reload(); }, 600);
			}).catch(notifyError);
		}

		function showReport(id) {
			checked(callReport(id)).then(function(res) {
				reportArea.replaceChildren(reportBox(res || {}));
			}).catch(notifyError);
		}

		function showServers(id) {
			checked(callServers(id)).then(function(res) {
				var items = (res && res.items) || [];
				if (!items.length) {
					serversArea.replaceChildren(E('p', {}, _('Серверы не найдены.')));
					return;
				}
				var rows = items.map(function(srv) {
					return E('tr', { 'class': 'tr' }, [
						cell(srv.name),
						cell(srv.protocol),
						cell(srv.host + ':' + srv.port),
						cell(srv.transport + ' / ' + srv.security),
						E('td', { 'class': 'td' }, E('a', {
							'href': L.url('admin/services/vpnmanager/server', srv.id)
						}, _('Подробнее')))
					]);
				});
				serversArea.replaceChildren(E('table', { 'class': 'table' }, [
					E('tr', { 'class': 'tr' }, [
						E('th', { 'class': 'th' }, _('Название')),
						E('th', { 'class': 'th' }, _('Протокол')),
						E('th', { 'class': 'th' }, _('Адрес')),
						E('th', { 'class': 'th' }, _('Транспорт')),
						E('th', { 'class': 'th' }, '')
					])
				].concat(rows)));
			}).catch(notifyError);
		}

		var rows = subs.map(function(sub) {
			return E('tr', { 'class': 'tr' }, [
				cell(sub.name),
				cell(sub.state),
				cell(String(sub.servers || 0)),
				cell(datetime.format(sub.updated_at, zone)),
				cell(sub.last_error),
				E('td', { 'class': 'td' }, [
					E('button', { 'class': 'btn cbi-button', 'click': function() { updateSubscription(sub.id); } }, _('Обновить')),
					' ',
					E('button', { 'class': 'btn cbi-button', 'click': function() { showReport(sub.id); } }, _('Отчёт')),
					' ',
					E('button', { 'class': 'btn cbi-button', 'click': function() { showServers(sub.id); } }, _('Серверы')),
					' ',
					E('button', { 'class': 'btn cbi-button cbi-button-remove', 'click': function() { removeSubscription(sub.id, sub.name); } }, _('Удалить'))
				])
			]);
		});

		var intervalSelect = E('select', { 'class': 'cbi-input-select', 'disabled': autoEditable ? null : 'disabled' }, [ 6, 12, 24 ].map(function(hours) {
			return E('option', { 'value': String(hours), 'selected': ((auto.interval_hours || 24) === hours) ? 'selected' : null }, _('%d часов').format(hours));
		}));
		var autoCheckbox = E('input', { 'type': 'checkbox', 'checked': auto.enabled ? 'checked' : null, 'disabled': autoEditable ? null : 'disabled' });

		function saveAuto() {
			if (!autoEditable) {
				ui.addNotification(null, E('p', {}, _('Настройка автообновления недоступна.')), 'warning');
				return;
			}
			checked(callSetAuto(autoCheckbox.checked, parseInt(intervalSelect.value, 10))).then(function() {
				ui.addNotification(null, E('p', {}, _('Настройка сохранена.')), 'info');
			}).catch(notifyError);
		}

		return E('div', { 'class': 'cbi-map' }, [
			E('h2', {}, _('VPN Manager: подписки')),
			E('div', { 'class': 'cbi-section' }, [
				E('h3', {}, _('Добавить подписку')),
				E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Название')), nameInput ]),
				E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, 'URL'), urlInput ]),
				E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, 'Server'), serverInput ]),
				E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Xray JSON')), jsonInput ]),
				E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Выбрать JSON-файл')), jsonFileInput ]),
				E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Текстовый файл URI')), textFileInput ]),
				E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Ограниченная')), restrictedInput ]),
				E('div', { 'class': 'cbi-page-actions' }, [
					E('button', { 'class': 'btn cbi-button', 'click': previewImport }, _('Предпросмотр')),
					' ',
					E('button', { 'class': 'btn cbi-button cbi-button-apply', 'click': addSubscription }, _('Добавить'))
				])
			]),
			previewArea,
			E('div', { 'class': 'cbi-section' }, [
				E('h3', {}, _('Сохранённые подписки')),
				subs.length ? E('table', { 'class': 'table' }, [
					E('tr', { 'class': 'tr' }, [
						E('th', { 'class': 'th' }, _('Название')),
						E('th', { 'class': 'th' }, _('Состояние')),
						E('th', { 'class': 'th' }, _('Серверов')),
						E('th', { 'class': 'th' }, _('Обновлено')),
						E('th', { 'class': 'th' }, _('Последняя ошибка')),
						E('th', { 'class': 'th' }, '')
					])
				].concat(rows)) : E('p', {}, _('Подписок нет.'))
			]),
			reportArea,
			serversArea,
			E('div', { 'class': 'cbi-section' }, [
				E('h3', {}, _('Автообновление')),
				!autoResult.ok
					? E('p', { 'class': 'alert-message warning' },
						_('Настройка автообновления недоступна: %s').format(errorText(autoResult.error)))
					: null,
				E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Включено')), autoCheckbox ]),
				E('div', { 'class': 'cbi-value' }, [ E('label', { 'class': 'cbi-value-title' }, _('Интервал')), intervalSelect ]),
				E('div', { 'class': 'cbi-page-actions' }, E('button', { 'class': 'btn cbi-button cbi-button-save', 'disabled': autoEditable ? null : 'disabled', 'click': saveAuto }, _('Сохранить')))
			].filter(isPresent))
		].filter(isPresent));
	},

	handleSaveApply: null,
	handleSave: null,
	handleReset: null
});
