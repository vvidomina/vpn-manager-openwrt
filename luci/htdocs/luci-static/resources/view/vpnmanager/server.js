'use strict';
'require view';
'require rpc';
'require ui';

/*
 * Server detail. Only approved display fields are shown; credentials are
 * reported as present or absent and are never displayed.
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

return view.extend({
	load: function() {
		var path = (L.env.requestpath || []);
		var id = path.length ? path[path.length - 1] : '';
		if (!id)
			return Promise.resolve(null);
		return L.resolveDefault(callGet(id), null);
	},

	render: function(data) {
		if (!data || !data.server) {
			return E('p', { 'class': 'alert-message warning' },
				_('Сервер не найден или недоступен.'));
		}
		var s = data.server;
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
