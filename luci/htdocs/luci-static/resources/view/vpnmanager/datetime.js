'use strict';
'require baseclass';
'require rpc';

/*
 * Shared VPN Manager date/time presentation.
 *
 * All API and stored timestamps stay unchanged in UTC (RFC 3339 or Unix
 * seconds). This helper only formats them for display in the router's
 * configured timezone: DD.MM.YYYY HH:mm:ss UTC+3 / UTC-5 / UTC.
 *
 * The router timezone comes from the native LuCI timezone list
 * (luci.getTimezones): its `active: true` entry is the zone configured in
 * /etc/config/system (`system.@system[0].zonename`). If that RPC is denied or
 * fails, returns no single valid active zone, or the browser cannot format the
 * zone, the helper displays UTC explicitly. It never uses the browser timezone
 * or a hardcoded offset.
 */

var callTimezones = rpc.declare({
	object: 'luci',
	method: 'getTimezones',
	expect: { '': {} }
});

function pad2(value) {
	var text = String(value);
	return text.length < 2 ? '0' + text : text;
}

function pad4(value) {
	var text = String(value);
	while (text.length < 4)
		text = '0' + text;
	return text;
}

function isValidZone(zone) {
	if (typeof zone !== 'string' || zone === '')
		return false;
	try {
		new Intl.DateTimeFormat('en-US', { timeZone: zone }).format(0);
		return true;
	} catch (e) {
		return false;
	}
}

function resolveZone(timezones) {
	if (!timezones || typeof timezones !== 'object' || Array.isArray(timezones))
		return 'UTC';
	var active = [];
	var names = Object.keys(timezones);
	for (var i = 0; i < names.length; i++) {
		var entry = timezones[names[i]];
		if (entry && entry.active === true)
			active.push(names[i]);
	}
	if (active.length !== 1 || !isValidZone(active[0]))
		return 'UTC';
	return active[0];
}

function load() {
	try {
		return callTimezones().then(function(timezones) {
			return resolveZone(timezones);
		}, function() {
			return 'UTC';
		});
	} catch (e) {
		return Promise.resolve('UTC');
	}
}

function toDate(value) {
	if (value == null || value === '')
		return null;
	var d;
	if (Object.prototype.toString.call(value) === '[object Date]') {
		d = new Date(value.getTime());
	} else if (typeof value === 'number') {
		if (!isFinite(value))
			return null;
		d = new Date(value);
	} else if (typeof value === 'string') {
		var text = value.trim();
		if (text === '')
			return null;
		d = new Date(text);
	} else {
		return null;
	}
	if (isNaN(d.getTime()) || Math.abs(d.getTime()) > 8640000000000000)
		return null;
	return d;
}

function localParts(date, zone) {
	var formatter = new Intl.DateTimeFormat('en-US', {
		timeZone: zone,
		year: 'numeric',
		month: '2-digit',
		day: '2-digit',
		hour: '2-digit',
		minute: '2-digit',
		second: '2-digit',
		hourCycle: 'h23'
	});
	var parts = formatter.formatToParts(date);
	var out = {};
	for (var i = 0; i < parts.length; i++) {
		var type = parts[i].type;
		if (type === 'year' || type === 'month' || type === 'day' ||
			type === 'hour' || type === 'minute' || type === 'second')
			out[type] = Number(parts[i].value);
	}
	if (!isFinite(out.year) || !isFinite(out.month) || !isFinite(out.day) ||
		!isFinite(out.hour) || !isFinite(out.minute) || !isFinite(out.second))
		return null;
	return out;
}

function offsetMinutes(date, parts) {
	var wall = new Date(Date.UTC(2000, parts.month - 1, parts.day,
		parts.hour, parts.minute, parts.second));
	wall.setUTCFullYear(parts.year);
	var instantSeconds = Math.floor(date.getTime() / 1000) * 1000;
	return Math.round((wall.getTime() - instantSeconds) / 60000);
}

function offsetLabel(minutes) {
	if (minutes === 0)
		return 'UTC';
	var sign = minutes < 0 ? '-' : '+';
	var abs = Math.abs(minutes);
	var hours = Math.floor(abs / 60);
	var rest = abs % 60;
	return 'UTC' + sign + String(hours) + (rest ? ':' + pad2(rest) : '');
}

function format(value, zone) {
	var date = toDate(value);
	if (!date)
		return '—';
	var useZone = isValidZone(zone) ? zone : 'UTC';
	var utcYear = date.getUTCFullYear();
	if (utcYear < 1 || utcYear > 9999)
		return '—';
	try {
		var parts = localParts(date, useZone);
		if (!parts || parts.year < 1 || parts.year > 9999)
			return '—';
		var minutes = offsetMinutes(date, parts);
		return pad2(parts.day) + '.' + pad2(parts.month) + '.' + pad4(parts.year) +
			' ' + pad2(parts.hour) + ':' + pad2(parts.minute) + ':' + pad2(parts.second) +
			' ' + offsetLabel(minutes);
	} catch (e) {
		return '—';
	}
}

return baseclass.extend({
	format: format,
	load: load,
	resolveZone: resolveZone
});
