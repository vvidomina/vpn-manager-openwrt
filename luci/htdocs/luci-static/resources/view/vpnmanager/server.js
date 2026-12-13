'use strict';
'require view';
'require rpc';
'require ui';

/*
 * Server detail. Only approved display fields are shown; credentials are
 * reported as present or absent and are never displayed.
 *
 * The page keeps a failed RPC apart from a server that does not exist: an
 * error is not a successful "not found" state and must stay visible.
 */

var callGet = rpc.declare({
	object: 'vpnmanager.servers',
	method: 'get',
	params: [ 'id' ]
});

function row(label, value) {
	return E('tr', { 'class': 'tr' }, [
		E('td', { 'class': 'td left', 'width': '33%' }, label),
		E('td', { 'class': 'td left' }, value == null || value === '' ? '—' : value)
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

/*
 * The daemon reports an application error as a successful ubus reply whose
 * payload is {code, message} (analysis/12 §1); LuCI does not reject it.
 */
function rpcFailure(value) {
	if (value && typeof value.code === 'string' && value.code.indexOf('VM_ERR_') === 0) {
		var err = new Error(value.message || value.code);
		err.code = value.code;
		return err;
	}
	return null;
}

/*
 * The hidden menu node is admin/services/vpnmanager/server. LuCI puts the whole
 * request path into L.env.requestpath, so the node name is the last segment of
 * /server and the first segment after the node is the ID of /server/<id>. The
 * node name is never an ID. A trailing slash produces either the same path or
 * one empty segment, and both mean "no ID".
 */
var ROUTE = [ 'admin', 'services', 'vpnmanager', 'server' ];

function routeServerId(path) {
	if (!Array.isArray(path) || path.length <= ROUTE.length)
		return '';
	for (var i = 0; i < ROUTE.length; i++)
		if (path[i] !== ROUTE[i])
			return '';
	return path.slice(ROUTE.length).join('/');
}

return view.extend({
	load: function() {
		var id = routeServerId(L.env.requestpath);
		if (!id)
			return Promise.resolve({ ok: false, missing_id: true });
		return callGet(id).then(function(value) {
			var err = rpcFailure(value);
			if (err)
				return { ok: false, error: err };
			return { ok: true, data: value };
		}, function(err) {
			return { ok: false, error: err };
		});
	},

	render: function(data) {
		var result = data || { ok: false, error: null };
		if (result.missing_id) {
			return E('div', { 'class': 'cbi-map' }, [
				E('h2', {}, _('VPN Manager: сервер')),
				E('p', { 'class': 'alert-message warning' }, _('Сервер не указан.'))
			]);
		}
		if (!result.ok) {
			return E('div', { 'class': 'cbi-map' }, [
				E('h2', {}, _('VPN Manager: сервер')),
				E('p', { 'class': 'alert-message danger' },
					_('Не удалось загрузить сервер: %s').format(errorText(result.error)))
			]);
		}
		var s = result.data && result.data.server;
		if (!s) {
			return E('div', { 'class': 'cbi-map' }, [
				E('h2', {}, _('VPN Manager: сервер')),
				E('p', { 'class': 'alert-message warning' }, _('Сервер не найден.'))
			]);
		}
		return E('div', { 'class': 'cbi-map' }, [
			E('h2', {}, _('VPN Manager: сервер')),
			E('table', { 'class': 'table' }, [
				row(_('Название'), s.name),
				row(_('Протокол'), s.protocol),
				row(_('Адрес'), s.host + ':' + s.port),
				row(_('Транспорт'), s.transport),
				row(_('Безопасность'), s.security),
				row('SNI', s.sni),
				row(_('Отпечаток'), s.fingerprint),
				row(_('Flow'), s.flow),
				row(_('Путь'), s.path),
				row(_('Host'), s.host_header),
				row(_('Service name'), s.service_name),
				row('ALPN', s.alpn),
				row(_('Порядок'), String(s.order)),
				row(_('Включён'), s.enabled ? _('да') : _('нет')),
				row(_('Ограниченная подписка'), s.restricted ? _('да') : _('нет')),
				row(_('Учётные данные'), s.has_credentials ? _('сохранены') : _('нет'))
			]),
			E('div', { 'class': 'cbi-page-actions' },
				E('a', { 'class': 'btn cbi-button', 'href': L.url('admin/services/vpnmanager/subscriptions') }, _('Назад')))
		]);
	},

	handleSaveApply: null,
	handleSave: null,
	handleReset: null
});
