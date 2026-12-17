#!/usr/bin/env node
'use strict';

/*
 * Static consistency check of the installed LuCI artifacts and the Test Build
 * allowlist. It runs on the host and needs no router, uhttpd or browser.
 *
 * Covered:
 *   - every menu entry of type "view" has a view file in luci/htdocs and that
 *     file is copied by tools/build-test.sh;
 *   - every view and shared helper file in the repository is installed, so no
 *     Phase 4 page or helper is silently left out of the package;
 *   - menu paths are unique and their ACL groups are declared;
 *   - every rpc.declare object used by an installed view is in an ACL group;
 *   - the read ACL group and the write ACL groups do not overlap;
 *   - the ACL grants only application ubus methods and read-only LuCI
 *     timezone discovery (no UCI, no file, no shell);
 *   - every allowlist source is a real repository file or a generated binary,
 *     and every allowlist target has a mapping rule, so a removal rule cannot
 *     reference a path that is no longer shipped;
 *   - every internal L.url() target in a view is a menu entry.
 *
 * It does not prove that a browser or rpcd accept the files.
 */

const fs = require('fs');
const path = require('path');

const ROOT = path.join(__dirname, '..', '..');
const VIEW_DIR = path.join(ROOT, 'luci', 'htdocs', 'luci-static', 'resources',
	'view', 'vpnmanager');
const MENU_FILE = path.join(ROOT, 'luci', 'menu.d', 'luci-app-vpnmanager.json');
const ACL_FILE = path.join(ROOT, 'luci', 'acl.d', 'luci-app-vpnmanager.json');
const BUILD_SCRIPT = path.join(ROOT, 'tools', 'build-test.sh');
const COMMON_SH = path.join(ROOT, 'tools', 'lib', 'common.sh');

const GENERATED_SOURCES = new Set([
	'usr/bin/xray',
	'usr/sbin/vpnmand',
	'usr/libexec/vpnmanager/vpmtestctl'
]);

let failures = 0;
function check(ok, message) {
	if (ok) {
		console.log('PASS ' + message);
	} else {
		failures++;
		console.log('FAIL ' + message);
	}
}

function read(file) {
	return fs.readFileSync(file, 'utf8');
}

// ---- menu ---------------------------------------------------------------

const menuText = read(MENU_FILE);
const menu = JSON.parse(menuText);

// JSON.parse keeps the last duplicate key silently; scan the raw text so a
// duplicate menu node is a failure, not a silent replacement.
function duplicateKeys(text) {
	const seen = new Set();
	const dup = [];
	const re = /^\t"([^"]+)":\s*\{/gm;
	let match;
	while ((match = re.exec(text)) !== null) {
		if (seen.has(match[1])) dup.push(match[1]);
		seen.add(match[1]);
	}
	return dup;
}

const menuKeys = Object.keys(menu);
check(duplicateKeys(menuText).length === 0,
	'menu has no duplicate node keys' +
	(duplicateKeys(menuText).length ? ': ' + duplicateKeys(menuText).join(', ') : ''));

const menuPaths = [];
const hiddenPaths = [];
for (const key of menuKeys) {
	const entry = menu[key];
	if (!entry.action || entry.action.type !== 'view') continue;
	check(typeof entry.action.path === 'string' && entry.action.path !== '',
		'menu ' + key + ' has a view path');
	menuPaths.push(entry.action.path);
	if (entry.title === undefined) {
		hiddenPaths.push(entry.action.path);
		// A hidden node is reachable only by URL: without wildcard the dispatcher
		// stops at the parent and renders the parent view instead.
		check(entry.wildcard === true,
			'hidden node ' + key + ' accepts trailing path segments (wildcard)');
	}
}

check(menuPaths.length === new Set(menuPaths).size,
	'menu view paths are unique');
check(menuKeys.some((key) => key === 'admin/services/vpnmanager'),
	'the overview is registered under admin/services (LuCI Services)');

const allFiles = fs.readdirSync(VIEW_DIR).filter((name) => name.endsWith('.js')).sort();
const viewFiles = allFiles.filter((name) =>
	/\breturn\s+view\.extend\s*\(/.test(read(path.join(VIEW_DIR, name))));
const helperFiles = allFiles.filter((name) => viewFiles.indexOf(name) < 0);
const installedViews = menuPaths.slice();

for (const viewPath of menuPaths) {
	const file = path.join(VIEW_DIR, path.basename(viewPath) + '.js');
	check(fs.existsSync(file), 'menu path ' + viewPath + ' has a view file');
}

// Every view file must be shipped. The server detail page has a hidden menu
// node, so each view file has exactly one route and every route one file.
const buildScript = read(BUILD_SCRIPT);
const common = read(COMMON_SH);

for (const name of allFiles) {
	const src = 'www/luci-static/resources/view/vpnmanager/' + name;
	check(buildScript.indexOf(src) >= 0, 'build-test.sh copies ' + src);
	check(common.indexOf(src) >= 0, 'Test Build allowlist contains ' + src);
}

// LuCI module factories must return a baseclass subclass; a helper that returns
// a plain object fails in the real browser loader.
for (const name of helperFiles) {
	const srcText = read(path.join(VIEW_DIR, name));
	check(/'require\s+baseclass'/.test(srcText) && /\breturn\s+baseclass\.extend\s*\(/.test(srcText),
		'helper ' + name + ' returns a LuCI baseclass constructor');
}

check(viewFiles.length === installedViews.length,
	'every view file has exactly one menu route (' + viewFiles.length + ' files, ' +
	installedViews.length + ' routes, ' + helperFiles.length + ' helpers); hidden routes: ' +
	hiddenPaths.length);
check(hiddenPaths.length === 1 && hiddenPaths[0] === 'vpnmanager/server',
	'only the server detail page is a hidden route');

// ---- ACL ----------------------------------------------------------------

const acl = JSON.parse(read(ACL_FILE));
const aclGroups = Object.keys(acl);

for (const key of menuKeys) {
	const groups = (menu[key].depends && menu[key].depends.acl) || [];
	for (const group of groups) {
		check(aclGroups.indexOf(group) >= 0,
			'menu ' + key + ' references an existing ACL group: ' + group);
	}
}

function methods(group, section) {
	const out = [];
	const ubus = (acl[group] && acl[group][section] && acl[group][section].ubus) || {};
	for (const object of Object.keys(ubus)) {
		for (const method of ubus[object]) out.push(object + '.' + method);
	}
	return out;
}

const readMethods = new Set(methods('luci-app-vpnmanager', 'read'));
const writeMethods = new Set([
	...methods('luci-app-vpnmanager-control', 'write'),
	...methods('luci-app-vpnmanager-admin', 'write')
]);

const overlap = [...readMethods].filter((m) => writeMethods.has(m));
check(overlap.length === 0,
	'the read group grants no mutation' + (overlap.length ? ': ' + overlap.join(', ') : ''));
check(readMethods.size > 0 && writeMethods.size > 0,
	'read and write ACL groups are both populated');

for (const group of aclGroups) {
	const read = methods(group, 'read');
	check(read.indexOf('luci.getTimezones') >= 0,
		'ACL group ' + group + ' grants read-only luci.getTimezones for router time display');
	const sections = Object.keys(acl[group]).filter((key) => key !== 'description');
	for (const section of sections) {
		check(section === 'read' || section === 'write',
			'ACL group ' + group + ' uses only read/write sections');
		for (const name of Object.keys(acl[group][section] || {})) {
			check(name === 'ubus',
				'ACL group ' + group + ' ' + section + ' grants no UCI or file access');
		}
	}
}

// Logs are read-only: the ACL must not grant set_rotation or any write method,
// and the view must declare only list, tail and get_rotation on vpnmanager.logs.
const logsRead = methods('luci-app-vpnmanager', 'read').filter((m) => m.indexOf('vpnmanager.logs.') === 0).sort();
check(JSON.stringify(logsRead) === JSON.stringify([
	'vpnmanager.logs.get_rotation', 'vpnmanager.logs.list', 'vpnmanager.logs.tail'
]), 'read ACL grants exactly the three read-only logs methods');

const rpcObjects = new Set();
const rpcMethods = new Set();
const rpcRe = /rpc\.declare\(\{\s*object:\s*'([^']+)'\s*,\s*method:\s*'([^']+)'/g;

for (const name of allFiles) {
	const src = read(path.join(VIEW_DIR, name));
	let match;
	while ((match = rpcRe.exec(src)) !== null) {
		rpcObjects.add(match[1]);
		rpcMethods.add(match[1] + '.' + match[2]);
	}
	rpcRe.lastIndex = 0;
}

const aclAllMethods = new Set([...readMethods, ...writeMethods]);
for (const method of rpcMethods) {
	check(aclAllMethods.has(method), 'ACL covers the view RPC ' + method);
}

// A mutation may take no parameters (`enable`, `disable`), so parameters are
// not a way to tell reads from writes. The least-privilege property that can be
// checked statically is the disjointness of the read and write groups above.

// ---- Test Build allowlist ----------------------------------------------

const sourcesBlock = /testbuild_sources\(\) \{\n\tcat <<'EOF'\n([\s\S]*?)\nEOF/.exec(common);
check(sourcesBlock !== null, 'Test Build allowlist is readable');
const allowlist = sourcesBlock ? sourcesBlock[1].trim().split('\n') : [];

// The allowlist names the installed relative path. The repository file that
// produces it is read from build-test.sh, so a renamed source or a missing copy
// step is a failure instead of a silent gap.
const copyMap = new Map();
{
	const re = /^cp (\S+) "\$OUT\/root\/([^"]+)"$/gm;
	let match;
	while ((match = re.exec(buildScript)) !== null) copyMap.set(match[2], match[1]);
}

for (const src of allowlist) {
	if (GENERATED_SOURCES.has(src)) {
		check(buildScript.indexOf('"$OUT/root/' + src + '"') >= 0,
			'build-test.sh generates the allowlist binary: ' + src);
		continue;
	}
	const repoPath = copyMap.get(src);
	check(repoPath !== undefined,
		'build-test.sh copies the allowlist source: ' + src);
	if (repoPath !== undefined) {
		check(fs.existsSync(path.join(ROOT, repoPath)),
			'allowlist source exists in the repository: ' + repoPath);
	}
}

const targetBlock = /testbuild_target_for\(\) \{([\s\S]*?)\n\}/.exec(common);
check(targetBlock !== null, 'Test Build target mapping is readable');
for (const src of allowlist) {
	check(targetBlock && targetBlock[1].indexOf(src + ')') >= 0,
		'allowlist source has a removal mapping: ' + src);
}

const targetPairs = [];
if (targetBlock) {
	const re = /^\t\t([^)\s]+)\) printf '%s' (\/[^ ]+)/gm;
	let match;
	while ((match = re.exec(targetBlock[1])) !== null) {
		targetPairs.push({ src: match[1], target: match[2] });
	}
}
check(targetPairs.length === allowlist.filter((src) => src.indexOf('/') > 0).length,
	'every allowlist source has exactly one target');
for (const pair of targetPairs) {
	check(pair.target.indexOf('/usr/share/ucode') !== 0,
		'no legacy ucode controller is shipped: ' + pair.target);
}

// ---- internal navigation ------------------------------------------------

const menuRouteSet = new Set(menuKeys);
for (const name of allFiles) {
	const src = read(path.join(VIEW_DIR, name));
	const re = /L\.url\('([^']+)'/g;
	let match;
	while ((match = re.exec(src)) !== null) {
		const target = match[1].replace(/\/$/, '');
		if (!target.startsWith('admin/')) continue;
		// Exact match: a prefix match would not catch a link to a route that does
		// not exist and would silently render the parent page instead.
		check(menuRouteSet.has(target),
			'L.url target is a registered menu route: ' + target);
	}
}

// ---- result -------------------------------------------------------------

if (failures) {
	console.error('FAIL artifact and LuCI consistency: ' + failures + ' check(s) failed');
	process.exit(1);
}
console.log('PASS artifact and LuCI consistency (menu, views, ACL, allowlist)');
