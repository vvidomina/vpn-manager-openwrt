#!/usr/bin/env node
'use strict';

/*
 * Shared sandbox for the host checks of the LuCI views. It runs a classic
 * `'require view'` script with stubbed LuCI globals and applies the same
 * `expect` transformation that the target LuCI 25.12 rpc.js applies to a real
 * ubus response.
 *
 * The transformation is copied from the installed
 * /www/luci-static/resources/rpc.js of OpenWrt 25.12.6 r18511-9781c... (the
 * exact file is recorded in analysis/117). It must stay behaviourally
 * identical, because the defect this harness guards against is a mismatch
 * between an `expect` declaration and the consumer of the response:
 *
 *   if (req.expect) {
 *     for (const key in req.expect) {
 *       if (ret != null && key != '')
 *         ret = ret[key];
 *       if (ret == null || type.call(ret) != type.call(req.expect[key]))
 *         ret = req.expect[key];
 *       break;
 *     }
 *   }
 *
 * Consequences:
 *   - `expect: { items: [] }` returns the `items` array, not the response
 *     object, so a consumer that reads `result.items` gets undefined;
 *   - `expect: { '': { items: [] } }` keeps the whole response and still
 *     validates its type;
 *   - no `expect` (or `expect: {}`) returns the whole response unchanged.
 *
 * VPNM_LUCI_VIEW_DIR points the harness at another view directory. It exists
 * only to run the regression tests against a previous implementation and prove
 * that they fail there; production checks use the repository views.
 */

const fs = require('fs');
const path = require('path');
const vm = require('vm');

const RESOURCE_ROOT = path.join(__dirname, '..', '..', 'luci', 'htdocs',
	'luci-static', 'resources');
const DEFAULT_VIEW_DIR = path.join(RESOURCE_ROOT, 'view', 'vpnmanager');

function viewPath(name) {
	const dir = process.env.VPNM_LUCI_VIEW_DIR || DEFAULT_VIEW_DIR;
	return path.join(dir, name + '.js');
}

function installFormat(sandbox) {
	// LuCI translates() returns a string with a format() helper. The helper is
	// installed inside the sandbox realm, where the view's strings live.
	vm.runInNewContext(
		'String.prototype.format = function() { var args = arguments, i = 0; ' +
		'return String(this).replace(/%s/g, function() { var next = args[i++]; ' +
		'return next === undefined ? "" : String(next); }); };',
		sandbox);
}

function createRpc(calls, handlers) {
	return {
		declare(cfg) {
			return function () {
				const args = Array.prototype.slice.call(arguments);
				const key = cfg.object + '.' + cfg.method;
				calls.push({ key, args, expect: cfg.expect });
				const handler = handlers[key];
				let result;
				try {
					result = handler ? handler.apply(null, args) : {};
				} catch (err) {
					return Promise.reject(err);
				}
				return Promise.resolve(result).then((value) => applyExpect(value, cfg.expect));
			};
		}
	};
}

function createBaseclass() {
	function Base() {}
	Base.extend = function(def) {
		function Sub() {}
		Sub.prototype = def || {};
		Object.setPrototypeOf(Sub.prototype, Base.prototype);
		return Sub;
	};
	return Base;
}

function loadModule(moduleName, sandbox) {
	const modulePath = path.join(RESOURCE_ROOT,
		moduleName.replace(/\./g, '/') + '.js');
	const source = fs.readFileSync(modulePath, 'utf8');
	const wrapped = '(function(view, rpc, ui, E, _, L, window, baseclass) {\n' + source + '\n})';
	const factory = vm.runInNewContext(wrapped, sandbox, { filename: modulePath });
	const result = factory(sandbox.view, sandbox.rpc, sandbox.ui, sandbox.E,
		sandbox._, sandbox.L, sandbox.window, sandbox.baseclass);
	// LuCI requires every module factory to return a baseclass subclass; a plain
	// object fails in the real loader with "factory yields invalid constructor".
	if (typeof result !== 'function')
		throw new TypeError('"' + moduleName + '" factory yields invalid constructor');
	return new result();
}

// Load a LuCI helper module (for example view.vpnmanager.datetime) with a
// minimal RPC sandbox so its functions can be tested directly.
function loadViewModule(moduleName, handlers) {
	const calls = [];
	const rpc = createRpc(calls, handlers || {});
	const sandbox = {
		view: { extend: (def) => def },
		baseclass: createBaseclass(),
		rpc,
		ui: { addNotification: () => {} },
		E: element,
		_: (value) => String(value),
		L: {
			resolveDefault: (value, fallback) => Promise.resolve(value).then(
				(res) => (res == null ? fallback : res)),
			url: (target) => String(target),
			env: {}
		},
		window: { setTimeout: () => {}, location: { reload: () => {} } },
		console
	};
	installFormat(sandbox);
	return loadModule(moduleName, sandbox);
}

function element(tag, attrs, children) {
	const rawAttrs = attrs || {};
	const attrMap = Object.create(null);
	const listeners = Object.create(null);
	let value = rawAttrs.value != null ? String(rawAttrs.value) : '';
	let styleText = typeof rawAttrs.style === 'string' ? rawAttrs.style : '';
	const el = { tag, children: [], parent: null };

	function addListener(type, fn) {
		if (typeof fn !== 'function') return;
		if (!listeners[type]) listeners[type] = [];
		listeners[type].push(fn);
	}
	function setAttr(name, raw) {
		if (raw == null) return;
		if (typeof raw === 'function') {
			addListener(name, raw);
			return;
		}
		if (typeof raw === 'object')
			raw = JSON.stringify(raw);
		else
			raw = String(raw);
		attrMap[name] = raw;
		if (name === 'value') value = raw;
		if (name === 'style') styleText = raw;
	}
	for (const name in rawAttrs) {
		if (Object.prototype.hasOwnProperty.call(rawAttrs, name))
			setAttr(name, rawAttrs[name]);
	}

	// LuCI E() returns a real DOM element: there is no `.attrs` property.
	// Attributes are read with getAttribute() and events use addEventListener().
	el.style = {
		get cssText() { return styleText; },
		set cssText(v) { styleText = String(v); attrMap.style = styleText; }
	};
	Object.defineProperty(el, 'value', {
		get() { return value; },
		set(v) { value = v == null ? '' : String(v); }
	});
	Object.defineProperty(el, 'checked', {
		get() { return !!this._checked; },
		set(v) { this._checked = !!v; }
	});
	if (Object.prototype.hasOwnProperty.call(attrMap, 'checked'))
		el._checked = true;
	Object.defineProperty(el, 'disabled', {
		get() { return Object.prototype.hasOwnProperty.call(attrMap, 'disabled'); },
		set(v) { if (v) attrMap.disabled = 'disabled'; else delete attrMap.disabled; }
	});
	Object.defineProperty(el, 'firstChild', {
		get() { return el.children[0] || null; }
	});
	Object.defineProperty(el, 'textContent', {
		get() { return el.children.map(text).join(''); },
		set(v) { el.children = v == null ? [] : [String(v)]; }
	});
	el.getAttribute = (name) => (Object.prototype.hasOwnProperty.call(attrMap, name) ? String(attrMap[name]) : null);
	el.setAttribute = (name, v) => { setAttr(name, v); };
	el.hasAttribute = (name) => Object.prototype.hasOwnProperty.call(attrMap, name);
	el.removeAttribute = (name) => { delete attrMap[name]; };
	el.addEventListener = addListener;
	el.removeEventListener = (type, fn) => {
		const list = listeners[type];
		if (!list) return;
		const i = list.indexOf(fn);
		if (i >= 0) list.splice(i, 1);
	};
	el.dispatchEvent = (ev) => {
		const type = typeof ev === 'string' ? ev : (ev && ev.type);
		const event = typeof ev === 'string' ? { type, target: el } : ev;
		const results = (listeners[type] || []).slice().map((fn) => fn.call(el, event));
		const pending = results.filter((r) => r && typeof r.then === 'function');
		return pending.length ? Promise.all(pending) : undefined;
	};
	el.click = () => el.dispatchEvent('click');
	el.appendChild = (child) => {
		// LuCI's E() creates a text node from a null or undefined child, so the
		// page shows the literal word "null". The sandbox must do the same,
		// otherwise it cannot catch that defect. Numbers and booleans keep
		// their own text form, and 0/false are not dropped.
		if (child == null) {
			el.children.push(String(child));
			return child;
		}
		el.children.push(child);
		if (child && typeof child === 'object') child.parent = el;
		return child;
	};
	el.removeChild = (child) => {
		const i = el.children.indexOf(child);
		if (i >= 0) el.children.splice(i, 1);
		if (child && typeof child === 'object') child.parent = null;
		return child;
	};
	el.replaceChildren = function() {
		el.children = [];
		Array.prototype.slice.call(arguments).forEach(el.appendChild);
	};
	const list = Array.isArray(children) ? children : (children == null ? [] : [children]);
	list.forEach(el.appendChild);
	// LuCI E() assigns a bare string child to innerHTML. Record that form so
	// tests can detect device data that must be passed as an array text node.
	if (typeof children === 'string')
		el.rawHtml = children;
	return el;
}

function text(node) {
	if (node == null) return '';
	if (typeof node === 'string' || typeof node === 'number') return String(node);
	return (node.children || []).map(text).join('');
}

function walk(node, visit) {
	if (!node || typeof node !== 'object') return;
	visit(node);
	(node.children || []).forEach((child) => walk(child, visit));
}

function collect(node, predicate) {
	const out = [];
	walk(node, (n) => { if (predicate(n)) out.push(n); });
	return out;
}

function hasButton(tree, label) {
	return collect(tree, (n) => n.tag === 'button' && text(n) === label).length > 0;
}

function findButton(tree, label) {
	const found = collect(tree, (n) => n.tag === 'button' && text(n) === label);
	return found.length ? found[0] : null;
}

// findSelect returns the select control that offers a specific option value.
function findSelect(tree, optionValue) {
	let found = null;
	walk(tree, (node) => {
		if (found || !node || node.tag !== 'select') return;
		if ((node.children || []).some((child) => child && typeof child.getAttribute === 'function' &&
			child.getAttribute('value') === optionValue))
			found = node;
	});
	return found;
}

// applyExpect mirrors the `expect` branch of rpc.js handleCallReply().
function applyExpect(ret, expect) {
	const type = Object.prototype.toString;
	if (!expect) return ret;
	for (const key in expect) {
		if (ret != null && key != '')
			ret = ret[key];
		if (ret == null || type.call(ret) != type.call(expect[key]))
			ret = expect[key];
		break;
	}
	return ret;
}

function createSession(kind, handlers) {
	const srcPath = viewPath(kind);
	const src = fs.readFileSync(srcPath, 'utf8');
	const calls = [];
	const notifications = [];
	const rpc = createRpc(calls, handlers);

	const sandbox = {
		view: { extend: (def) => def },
		baseclass: createBaseclass(),
		rpc,
		ui: {
			addNotification: (_node, body, kind) => {
				notifications.push({ kind, text: text(body) });
			}
		},
		E: element,
		_: (value) => String(value),
		L: {
			resolveDefault: (value, fallback) => Promise.resolve(value).then(
				(res) => (res == null ? fallback : res)),
			url: (target) => String(target),
			env: {}
		},
		window: {
			setTimeout: () => {},
			location: { reload: () => {} },
			confirm: () => true,
			scrollTo: () => {}
		},
		console
	};

	installFormat(sandbox);

	// Local LuCI helper modules use a classic require directive with an alias:
	// `'require view.vpnmanager.datetime as datetime';`. Load them into the same
	// sandbox so the view resolves the alias exactly as the browser loader does.
	const aliasRe = /^'require\s+([^'\s]+)\s+as\s+([A-Za-z_$][\w$]*)';/gm;
	let alias;
	while ((alias = aliasRe.exec(src)) !== null)
		sandbox[alias[2]] = loadModule(alias[1], sandbox);

	const wrapped = '(function(view, rpc, ui, E, _, L, window) {\n' + src + '\n})';
	const factory = vm.runInNewContext(wrapped, sandbox, { filename: srcPath });
	const instance = factory(sandbox.view, rpc, sandbox.ui, sandbox.E,
		sandbox._, sandbox.L, sandbox.window);

	return { view: instance, sandbox, calls, notifications, srcPath };
}

async function renderView(kind, handlers, options) {
	const session = createSession(kind, handlers || {});
	if (options && options.env)
		session.sandbox.L.env = options.env;
	const data = await session.view.load();
	const tree = session.view.render(data);
	return {
		tree,
		text: text(tree),
		calls: session.calls,
		notifications: session.notifications
	};
}

module.exports = {
	applyExpect,
	collect,
	createSession,
	element,
	findButton,
	findSelect,
	hasButton,
	loadViewModule,
	renderView,
	text,
	viewPath,
	walk
};
