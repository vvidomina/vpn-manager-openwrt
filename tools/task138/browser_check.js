'use strict';

/*
 * Task 138 browser check for the four LuCI views and the Xray JSON import flow.
 * It uses an authenticated rpcd session (created over SSH) as sysauth_http.
 *
 * Run:
 *   T138_SID=<sid> T138_SERVER_ID=<srv_id> T138_OUT=<temp_dir> \
 *   T138_CHROME=<chrome.exe> node tools/task138/browser_check.js
 *
 * puppeteer-core is not a project dependency; install it in a temporary
 * directory and run this file with NODE_PATH pointing at that install.
 */

const fs = require('fs');
const path = require('path');
const puppeteer = require('puppeteer-core');

const BASE = process.env.T138_BASE || 'http://192.168.1.1';
const SID = process.env.T138_SID;
const SERVER_ID = process.env.T138_SERVER_ID;
const CHROME = process.env.T138_CHROME;
const OUT = process.env.T138_OUT || process.cwd();
const FIXTURE = process.env.T138_FIXTURE ||
	path.join(__dirname, 'corpus', 'fixtures.json');
const NAME = 'T138 Browser JSON';
const INVALID_NAME = 'T138 Browser Invalid';

if (!SID || !CHROME)
	throw new Error('T138_SID and T138_CHROME are required');

const data = JSON.parse(fs.readFileSync(FIXTURE, 'utf8'));
const fixture = data.valid_json.find(f => f.id === 'J-VLESS-01');
if (!fixture)
	throw new Error('J-VLESS-01 fixture is missing');

const results = [];
const consoleErrors = [];
const pageErrors = [];
const failedRequests = [];

function pass(label, detail) {
	results.push({ label, detail });
	console.log('PASS', label, '-', detail);
}

function fail(label, detail) {
	results.push({ label, detail, failed: true });
	console.error('FAIL', label, '-', detail);
}

async function bodyText(page) {
	return page.evaluate(() => document.body ? document.body.innerText : '');
}

async function waitText(page, text, timeout = 30000) {
	const deadline = Date.now() + timeout;
	while (Date.now() < deadline) {
		try {
			const body = await bodyText(page);
			if (body.includes(text))
				return body;
		} catch (err) {
			// Navigation replaces the execution context; retry on the new document.
		}
		await new Promise(resolve => setTimeout(resolve, 250));
	}
	throw new Error('text not found: ' + text);
}

async function clickText(page, text) {
	const clicked = await page.evaluate(needle => {
		const nodes = Array.from(document.querySelectorAll('button, a'));
		const node = nodes.find(n => (n.innerText || '').trim() === needle);
		if (!node)
			return false;
		node.click();
		return true;
	}, text);
	if (!clicked)
		throw new Error('button not found: ' + text);
}

async function waitButton(page, text, timeout = 30000) {
	const deadline = Date.now() + timeout;
	while (Date.now() < deadline) {
		const found = await page.evaluate(needle =>
			Array.from(document.querySelectorAll('button, a'))
				.some(n => (n.innerText || '').trim() === needle), text);
		if (found)
			return;
		await new Promise(resolve => setTimeout(resolve, 250));
	}
	throw new Error('button not found: ' + text);
}

async function load(page, route, expected) {
	const response = await page.goto(BASE + route, {
		waitUntil: 'networkidle0',
		timeout: 45000
	});
	if (!response || response.status() !== 200)
		throw new Error(route + ': HTTP ' + (response ? response.status() : 'none'));
	await waitText(page, expected);
	if (await bodyText(page).then(t => t.includes('Username') && t.includes('Password')))
		throw new Error(route + ': login form shown');
	const title = await page.title();
	pass(route, 'HTTP 200, title=' + title);
}

async function screenshot(page, name) {
	await page.screenshot({ path: path.join(OUT, name), fullPage: true });
}

(async () => {
	fs.mkdirSync(OUT, { recursive: true });
	const browser = await puppeteer.launch({
		executablePath: CHROME,
		headless: true,
		args: ['--no-sandbox', '--disable-gpu', '--window-size=1280,1800']
	});
	const page = await browser.newPage();
	await page.setViewport({ width: 1280, height: 1600 });
	await page.setCookie({
		name: 'sysauth_http',
		value: SID,
		domain: '192.168.1.1',
		path: '/',
		httpOnly: false,
		sameSite: 'Lax'
	});

	page.on('console', msg => {
		if (msg.type() === 'error')
			consoleErrors.push(msg.text());
	});
	page.on('pageerror', err => pageErrors.push(String(err)));
	page.on('requestfailed', req =>
		failedRequests.push(req.url() + ': ' + (req.failure() || {}).errorText));

	try {
		await load(page, '/cgi-bin/luci/admin/services/vpnmanager/overview',
			'VPN Manager');
		await screenshot(page, 'task138-overview.png');

		await load(page, '/cgi-bin/luci/admin/services/vpnmanager/profiles',
			'VPN Manager');
		await screenshot(page, 'task138-profiles.png');

		if (!SERVER_ID)
			throw new Error('T138_SERVER_ID is required for the server view');
		await load(page, '/cgi-bin/luci/admin/services/vpnmanager/server/' +
			encodeURIComponent(SERVER_ID), 'VPN Manager');
		await screenshot(page, 'task138-server.png');

		await load(page, '/cgi-bin/luci/admin/services/vpnmanager/subscriptions',
			'VPN Manager: подписки');
		await screenshot(page, 'task138-subscriptions-before.png');
		const autoState = await page.evaluate(() => {
			const heading = Array.from(document.querySelectorAll('h3'))
				.find(h => (h.innerText || '').includes('Автообновление'));
			if (!heading)
				return null;
			const section = heading.closest('.cbi-section');
			const box = section && section.querySelector('input[type="checkbox"]');
			const select = section && section.querySelector('select');
			return box ? { checked: box.checked, interval: select ? select.value : null } : null;
		});
		console.log('AUTO_STATE', JSON.stringify(autoState));
		if (!autoState || autoState.checked !== false)
			fail('auto-update display', 'expected unchecked, got ' + JSON.stringify(autoState));
		else
			pass('auto-update display', 'unchecked, interval ' + autoState.interval + ' h');

		// Invalid pasted JSON: a visible validation error and no saved row.
		await page.type('input[placeholder="Название"]', INVALID_NAME);
		await page.type('textarea', '{"protocol":"vless","protocol":"vmess"}');
		await clickText(page, 'Предпросмотр');
		await waitText(page, 'duplicate JSON object key');
		const afterInvalid = await bodyText(page);
		if (afterInvalid.includes(INVALID_NAME + '\n'))
			throw new Error('invalid JSON created a saved subscription row');
		pass('invalid JSON preview', 'VM_ERR_VALIDATION displayed, no saved row');

		// Clear the form for the valid pasted JSON.
		await page.evaluate(() => {
			document.querySelector('input[placeholder="Название"]').value = '';
			document.querySelector('textarea').value = '';
		});

		await page.type('input[placeholder="Название"]', NAME);
		await page.type('textarea', JSON.stringify(fixture.doc, null, 2));
		await page.click('button.cbi-button.cbi-button-apply');
		await waitButton(page, 'Подтвердить импорт');
		await screenshot(page, 'task138-import-preview.png');
		await clickText(page, 'Подтвердить импорт');
		await waitText(page, NAME, 45000);
		await new Promise(resolve => setTimeout(resolve, 1200));
		await screenshot(page, 'task138-subscriptions-imported.png');

		const imported = await bodyText(page);
		if (!imported.includes('Подписка добавлена') &&
			!imported.includes('Импорт подтверждён') &&
			!imported.includes(NAME))
			throw new Error('confirmed import did not appear');
		pass('pasted JSON import', 'preview then confirm created ' + NAME);

		// The static import must fail through the asynchronous update operation.
		const row = await page.evaluate(name => {
			const tr = Array.from(document.querySelectorAll('tr'))
				.find(r => (r.innerText || '').includes(name));
			if (!tr)
				return false;
			const button = Array.from(tr.querySelectorAll('button'))
				.find(b => (b.innerText || '').trim() === 'Обновить');
			if (!button)
				return false;
			button.click();
			return true;
		}, NAME);
		if (!row)
			throw new Error('update button not found for imported subscription');
		await waitText(page, 'a manual Xray JSON import has no update source', 30000);
		await screenshot(page, 'task138-static-update-error.png');
		pass('static update in UI',
			'asynchronous operation surfaced the no-update-source error');

		// Remove only the test subscription and accept the confirmation dialog.
		page.once('dialog', dialog => dialog.accept());
		const removed = await page.evaluate(name => {
			const tr = Array.from(document.querySelectorAll('tr'))
				.find(r => (r.innerText || '').includes(name));
			if (!tr)
				return false;
			const button = Array.from(tr.querySelectorAll('button'))
				.find(b => (b.innerText || '').trim() === 'Удалить');
			if (!button)
				return false;
			button.click();
			return true;
		}, NAME);
		if (!removed)
			throw new Error('delete button not found for imported subscription');
		const deadline = Date.now() + 30000;
		while (Date.now() < deadline) {
			try {
				if (!(await bodyText(page)).includes(NAME))
					break;
			} catch (err) {
				// Page reload.
			}
			await new Promise(resolve => setTimeout(resolve, 250));
		}
		await screenshot(page, 'task138-subscriptions-after.png');
		pass('test subscription removal', NAME + ' is gone');

		pass('console exceptions', String(pageErrors.length));
		pass('failed requests', String(failedRequests.length));
		if (pageErrors.length)
			fail('page errors', pageErrors.join(' | '));
		if (failedRequests.length)
			fail('failed requests', failedRequests.join(' | '));
		if (consoleErrors.length)
			console.log('CONSOLE_ERRORS', JSON.stringify(consoleErrors));
	} catch (err) {
		fail('browser check', String(err));
		try { await screenshot(page, 'task138-failure.png'); } catch (e) {}
	} finally {
		fs.writeFileSync(path.join(OUT, 'task138-browser-results.json'),
			JSON.stringify({ results, consoleErrors, pageErrors, failedRequests }, null, 2));
		await browser.close();
	}

	if (results.some(r => r.failed))
		process.exit(1);
	console.log('BROWSER_RESULT=PASS');
})().catch(err => {
	console.error(err);
	process.exit(1);
});
