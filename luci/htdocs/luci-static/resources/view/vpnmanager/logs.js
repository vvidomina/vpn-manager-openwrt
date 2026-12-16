'use strict';
'require view';
'require rpc';
'require ui';

/*
 * Logs. Read-only, bounded log viewer for the three fixed approved sources:
 * the VPN Manager daemon log and the two Xray logs. Logs are fetched only on
 * page load and by explicit user action (Refresh or changing the source/limit);
 * there is no automatic polling, file browsing, editing or deletion.
 */

var callList = rpc.declare({
	object: 'vpnmanager.logs',
	method: 'list',
	expect: { '': { files: [] } }
});

var callTail = rpc.declare({
	object: 'vpnmanager.logs',
	method: 'tail',
	params: [ 'file', 'lines' ],
	expect: { '': { lines: [] } }
});

var callRotation = rpc.declare({
	object: 'vpnmanager.logs',
	method: 'get_rotation'
});

var SOURCE_APP = 'vpnmanager.log';
var SOURCE_NAMES = [ 'vpnmanager.log', 'access.log', 'error.log' ];
var LINE_LIMITS = [ 20, 50, 100 ];

function sourceLabel(name) {
	switch (name) {
	case 'vpnmanager.log':
		return _('VPN Manager (журнал демона)');
	case 'access.log':
		return _('Xray: журнал доступа');
	case 'error.log':
		return _('Xray: журнал ошибок');
	default:
		return name;
	}
}

/*
 * rpc.js appends a JavaScript stack trace to a transport failure message.
 * Only the first line is user-facing; internal paths and frames must not
 * reach the page. The stable VM_ERR_* code stays visible.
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

/* The daemon reports an application error as a successful ubus reply. */
function rpcFailure(value) {
	if (value && typeof value.code === 'string' && value.code.indexOf('VM_ERR_') === 0) {
		var err = new Error(value.message || value.code);
		err.code = value.code;
		return err;
	}
	return null;
}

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

function isValidList(value) {
	return value && Array.isArray(value.files);
}

function isValidTail(value) {
	return value && Array.isArray(value.lines);
}

function isValidRotation(value) {
	return value && typeof value.threshold_mb === 'number';
}

function formatBytes(size) {
	var n = Number(size);
	if (!isFinite(n) || n < 0)
		return '—';
	if (n < 1024)
		return String(n) + ' Б';
	if (n < 1024 * 1024)
		return (n / 1024).toFixed(1) + ' КБ';
	return (n / (1024 * 1024)).toFixed(2) + ' МБ';
}

function isoTime(value) {
	if (value == null || value === '')
		return '—';
	var d = new Date(value);
	if (isNaN(d.getTime()))
		return String(value);
	return d.toISOString().replace('T', ' ').slice(0, 19) + ' UTC';
}

function foundFile(files, name) {
	for (var i = 0; i < files.length; i++) {
		if (files[i] && files[i].name === name)
			return files[i];
	}
	return null;
}

var LOG_STYLE = 'white-space: pre-wrap; overflow-wrap: anywhere; word-break: break-word; ' +
	'max-height: 70vh; overflow-y: auto; padding: 8px; margin: 0; ' +
	'font-family: monospace; font-size: 12px;';

return view.extend({
	load: function() {
		return Promise.all([
			settle(callList()),
			settle(callTail(SOURCE_APP, 20)),
			settle(callRotation())
		]).then(function(res) {
			return { list: res[0], tail: res[1], rotation: res[2] };
		});
	},

	render: function(data) {
		var initial = data || {};
		var state = {
			source: SOURCE_APP,
			lines: 20,
			files: null,
			listError: null,
			rotation: null,
			rotationError: null,
			entries: null,
			tailError: null,
			loadedSource: null,
			lastSuccess: null,
			stale: false,
			loading: false
		};
		var requestSeq = 0;

		function applyList(res) {
			if (res && res.ok && isValidList(res.data)) {
				state.files = res.data.files;
				state.listError = null;
			} else {
				state.listError = (res && res.error) ||
					new Error(_('Некорректный ответ списка журналов.'));
			}
		}

		function applyRotation(res) {
			if (res && res.ok && isValidRotation(res.data)) {
				state.rotation = res.data;
				state.rotationError = null;
			} else {
				state.rotationError = (res && res.error) ||
					new Error(_('Некорректный ответ состояния ротации.'));
			}
		}

		function applyTail(res, source) {
			if (res && res.ok && isValidTail(res.data)) {
				state.entries = res.data.lines.slice();
				state.tailError = null;
				state.loadedSource = source;
				state.lastSuccess = new Date();
				state.stale = false;
				return;
			}
			var err = (res && res.error) || new Error(_('Некорректный ответ журнала.'));
			state.tailError = err;
			if (state.loadedSource === source && state.entries !== null) {
				// Keep the last successfully loaded entries and mark them stale.
				state.stale = true;
			} else {
				state.entries = null;
				state.loadedSource = null;
				state.stale = false;
			}
		}

		applyList(initial.list);
		applyRotation(initial.rotation);
		applyTail(initial.tail, SOURCE_APP);

		var sourceSelect = E('select', {
			'class': 'cbi-input-select',
			'change': function() {
				state.source = sourceSelect.value;
				state.entries = null;
				state.loadedSource = null;
				state.tailError = null;
				state.lastSuccess = null;
				state.stale = false;
				return refresh();
			}
		}, SOURCE_NAMES.map(function(name) {
			return E('option', { 'value': name, 'selected': name === state.source ? 'selected' : null },
				sourceLabel(name) + ' (' + name + ')');
		}));
		sourceSelect.value = state.source;

		var linesSelect = E('select', {
			'class': 'cbi-input-select',
			'change': function() {
				var wanted = parseInt(linesSelect.value, 10);
				state.lines = LINE_LIMITS.indexOf(wanted) >= 0 ? wanted : 20;
				return refresh();
			}
		}, LINE_LIMITS.map(function(n) {
			return E('option', { 'value': String(n), 'selected': n === state.lines ? 'selected' : null },
				String(n));
		}));
		linesSelect.value = String(state.lines);

		var refreshButton = E('button', {
			'class': 'btn cbi-button cbi-button-apply',
			'click': function() { return refresh(); }
		}, _('Обновить'));

		var metaEl = E('div', {});
		var rotationEl = E('div', {});
		var noticeEl = E('div', {});
		var statusEl = E('p', { 'class': 'cbi-section-descr' });
		var logEl = E('pre', { 'class': 'cbi-section', 'style': LOG_STYLE });

		function renderMeta() {
			var nodes = [];
			if (state.listError) {
				nodes.push(E('p', { 'class': 'alert-message danger' },
					_('Список источников журналов недоступен: %s').format(errorText(state.listError))));
				metaEl.replaceChildren.apply(metaEl, nodes);
				return;
			}
			if (!state.files) {
				nodes.push(E('p', { 'class': 'cbi-section-descr' },
					_('Сведения об источниках журналов отсутствуют.')));
				metaEl.replaceChildren.apply(metaEl, nodes);
				return;
			}
			var info = foundFile(state.files, state.source);
			if (!info) {
				nodes.push(E('p', { 'class': 'cbi-section-descr' },
					_('Источник отсутствует в списке журналов.')));
			} else if (!info.available) {
				nodes.push(E('p', { 'class': 'cbi-section-descr' },
					_('Журнал %s отсутствует или ещё не создан.').format(sourceLabel(state.source))));
			} else {
				nodes.push(E('p', { 'class': 'cbi-section-descr' },
					_('Источник: %s (%s), размер: %s, изменение: %s.').format(
						sourceLabel(state.source), info.name, formatBytes(info.size),
						info.mtime ? isoTime(Number(info.mtime) * 1000) : '—')));
			}
			metaEl.replaceChildren.apply(metaEl, nodes);
		}

		function renderRotation() {
			if (state.rotationError) {
				rotationEl.replaceChildren(E('p', { 'class': 'cbi-section-descr' },
					_('Состояние ротации недоступно: %s').format(errorText(state.rotationError))));
				return;
			}
			if (!state.rotation) {
				rotationEl.replaceChildren();
				return;
			}
			rotationEl.replaceChildren(E('p', { 'class': 'cbi-section-descr' },
				_('Порог ротации: %s МБ на каждый из трёх файлов; ротация выполняется logrotate по расписанию. Последний запуск: %s.').format(
					String(state.rotation.threshold_mb),
					state.rotation.last_run ? isoTime(state.rotation.last_run) : _('данных нет'))));
		}

		function renderNotices() {
			var nodes = [];
			if (state.stale) {
				nodes.push(E('p', { 'class': 'alert-message warning' },
					_('Показанные данные могут быть устаревшими. Последнее успешное обновление: %s. Ошибка обновления: %s.').format(
						isoTime(state.lastSuccess), errorText(state.tailError))));
			} else if (state.tailError) {
				nodes.push(E('p', { 'class': 'alert-message danger' },
					_('Не удалось загрузить журнал %s: %s.').format(
						sourceLabel(state.source), errorText(state.tailError))));
			}
			if (state.loadedSource === state.source && state.entries && state.entries.length === 0) {
				nodes.push(E('p', { 'class': 'cbi-section-descr' },
					_('Записей нет. Журнал пуст.')));
			}
			noticeEl.replaceChildren.apply(noticeEl, nodes);
		}

		function renderLog() {
			var lines = (state.loadedSource === state.source && state.entries) ? state.entries : null;
			if (!lines || lines.length === 0) {
				logEl.style.cssText = LOG_STYLE + 'display: none;';
				logEl.replaceChildren('');
				return;
			}
			logEl.style.cssText = LOG_STYLE;
			logEl.replaceChildren(lines.join('\n'));
		}

		function renderStatus() {
			if (state.loading) {
				statusEl.replaceChildren(_('Обновление...'));
				return;
			}
			if (state.lastSuccess) {
				statusEl.replaceChildren(_('Последнее успешное обновление: %s. Обновление выполняется только вручную.').format(
					isoTime(state.lastSuccess)));
				return;
			}
			statusEl.replaceChildren(_('Обновление выполняется только вручную.'));
		}

		function update() {
			renderMeta();
			renderRotation();
			renderNotices();
			renderLog();
			renderStatus();
		}

		function refresh() {
			var seq = ++requestSeq;
			var source = state.source;
			var lines = state.lines;
			state.loading = true;
			update();
			return Promise.all([
				settle(callList()),
				settle(callTail(source, lines)),
				settle(callRotation())
			]).then(function(res) {
				if (seq !== requestSeq)
					return;
				state.loading = false;
				applyList(res[0]);
				applyRotation(res[2]);
				applyTail(res[1], source);
				update();
			});
		}

		update();

		return E('div', { 'class': 'cbi-map' }, [
			E('h2', {}, _('VPN Manager: логи')),
			E('p', { 'class': 'cbi-section-descr' },
				_('Показаны последние строки выбранного журнала: не более 100 строк и 256 КБ. Журнал VPN Manager пишет сам демон; журналы Xray создаёт процесс Xray. Обновление выполняется только вручную.')),
			E('div', { 'class': 'cbi-section' }, [
				E('div', { 'class': 'cbi-value' }, [
					E('label', { 'class': 'cbi-value-title' }, _('Источник журнала')),
					sourceSelect
				]),
				E('div', { 'class': 'cbi-value' }, [
					E('label', { 'class': 'cbi-value-title' }, _('Строк')),
					linesSelect
				]),
				E('div', { 'class': 'cbi-page-actions' }, [
					refreshButton
				])
			]),
			metaEl,
			rotationEl,
			noticeEl,
			statusEl,
			logEl
		]);
	},

	handleSaveApply: null,
	handleSave: null,
	handleReset: null
});
