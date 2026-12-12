#!/usr/bin/env node
'use strict';

/*
 * Regression test for tools/luci/check-artifacts.js.
 *
 * The checker reads the menu, the view files, the ACL file, tools/build-test.sh
 * and tools/lib/common.sh. This test copies that tree into a temporary
 * directory, mutates one artifact at a time and asserts the result:
 *
 *   - the unmodified copy passes;
 *   - a view that the build no longer copies is a failure;
 *   - a view that the Test Build allowlist no longer lists is a failure;
 *   - a new view that is wired through the menu, the build, the allowlist and
 *     the removal mapping passes;
 *   - a new view that is only dropped into the repository is a failure.
 *
 * It proves that the build inventory, the allowlist and the removal mapping
 * cannot silently disagree. It does not prove browser or rpcd behaviour.
 */

const fs = require('fs');
const os = require('os');
const path = require('path');
const { execFileSync } = require('child_process');

const ROOT = path.join(__dirname, '..', '..');
const TMP = fs.mkdtempSync(path.join(os.tmpdir(), 'vpm-artifacts-'));

let pass = 0;
let fail = 0;

function check(ok, name) {
	if (ok) {
		pass++;
		console.log('PASS ' + name);
	} else {
		fail++;
		console.log('FAIL ' + name);
	}
}

function makeTree() {
	const dir = fs.mkdtempSync(path.join(TMP, 'tree-'));
	fs.cpSync(path.join(ROOT, 'luci'), path.join(dir, 'luci'), { recursive: true });
	fs.cpSync(path.join(ROOT, 'files'), path.join(dir, 'files'), { recursive: true });
	fs.mkdirSync(path.join(dir, 'tools', 'lib'), { recursive: true });
	fs.mkdirSync(path.join(dir, 'tools', 'luci'), { recursive: true });
	fs.copyFileSync(path.join(ROOT, 'tools', 'build-test.sh'),
		path.join(dir, 'tools', 'build-test.sh'));
	fs.copyFileSync(path.join(ROOT, 'tools', 'lib', 'common.sh'),
		path.join(dir, 'tools', 'lib', 'common.sh'));
	fs.copyFileSync(path.join(ROOT, 'tools', 'luci', 'check-artifacts.js'),
		path.join(dir, 'tools', 'luci', 'check-artifacts.js'));
	return dir;
}

function run(dir) {
	try {
		execFileSync(process.execPath,
			[path.join(dir, 'tools', 'luci', 'check-artifacts.js')],
			{ stdio: 'pipe' });
		return 0;
	} catch (error) {
		return error.status || 1;
	}
}

function edit(file, change) {
	fs.writeFileSync(file, change(fs.readFileSync(file, 'utf8')));
}

const VIEW = 'www/luci-static/resources/view/vpnmanager/';

function addAllowlistEntry(dir, name) {
	const common = path.join(dir, 'tools', 'lib', 'common.sh');
	edit(common, (text) => text.replace(
		'\nEOF\n}',
		'\n' + VIEW + name + '\nEOF\n}'
	).replace(
		'\t\t*) return 1 ;;',
		'\t\t' + VIEW + name + ") printf '%s' /" + VIEW + name + ' ;;\n\t\t*) return 1 ;;'
	));
}

function addBuildCopy(dir, name) {
	const build = path.join(dir, 'tools', 'build-test.sh');
	edit(build, (text) => text.replace(
		/(cp luci\/htdocs\/luci-static\/resources\/view\/vpnmanager\/server\.js [^\n]*\n)/,
		'$1cp luci/htdocs/luci-static/resources/view/vpnmanager/' + name +
		' "$OUT/root/' + VIEW + name + '"\n'
	));
}

function addMenuNode(dir, name) {
	const menuFile = path.join(dir, 'luci', 'menu.d', 'luci-app-vpnmanager.json');
	const menu = JSON.parse(fs.readFileSync(menuFile, 'utf8'));
	menu['admin/services/vpnmanager/' + name.replace(/\.js$/, '')] = {
		title: 'Probe',
		action: { type: 'view', path: 'vpnmanager/' + name.replace(/\.js$/, '') },
		depends: { acl: ['luci-app-vpnmanager'] }
	};
	fs.writeFileSync(menuFile, JSON.stringify(menu, null, '\t') + '\n');
}

function addView(dir, name) {
	fs.writeFileSync(path.join(dir, 'luci', 'htdocs', 'luci-static', 'resources',
		'view', 'vpnmanager', name),
	"'use strict';\nreturn view.extend({ render() { return E('div'); } });\n");
}

// 1. The unmodified copy is consistent.
let tree = makeTree();
check(run(tree) === 0, 'baseline tree passes the artifact check');

// 2. A view that the build no longer copies is detected.
tree = makeTree();
edit(path.join(tree, 'tools', 'build-test.sh'), (text) => text.replace(
	/^cp luci\/htdocs\/luci-static\/resources\/view\/vpnmanager\/server\.js .*\n/m, ''));
check(run(tree) !== 0, 'missing build copy is detected');

// 3. A view that the allowlist no longer lists is detected.
tree = makeTree();
edit(path.join(tree, 'tools', 'lib', 'common.sh'), (text) => text.replace(
	VIEW + 'server.js\n', ''));
check(run(tree) !== 0, 'missing allowlist entry is detected');

// 4. A new artifact wired through every inventory passes.
tree = makeTree();
addView(tree, 'extra.js');
addMenuNode(tree, 'extra.js');
addBuildCopy(tree, 'extra.js');
addAllowlistEntry(tree, 'extra.js');
check(run(tree) === 0, 'a fully wired new artifact passes');

// 5. The same artifact without the build, allowlist and menu is detected.
tree = makeTree();
addView(tree, 'extra.js');
check(run(tree) !== 0, 'an unwired new artifact is detected');

fs.rmSync(TMP, { recursive: true, force: true });
console.log('RESULT pass=' + pass + ' fail=' + fail);
process.exit(fail === 0 ? 0 : 1);
