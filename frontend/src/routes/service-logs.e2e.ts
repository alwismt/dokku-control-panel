import { expect, test, type Page } from '@playwright/test';

type Source = { url: string; closed: boolean; emit: (type: string, payload?: unknown) => void };
type LogWindow = Window & typeof globalThis & { logSources: Source[] };
async function setup(page: Page) {
	await page.addInitScript(() => {
		const sources: Source[] = [];
		(window as LogWindow).logSources = sources;
		class LogSource extends EventTarget {
			closed = false;
			constructor(readonly url: string) {
				super();
				sources.push(this);
			}
			close() {
				this.closed = true;
			}
			emit(type: string, payload?: unknown) {
				this.dispatchEvent(new MessageEvent(type, { data: JSON.stringify(payload) }));
			}
		}
		window.EventSource = LogSource as unknown as typeof EventSource;
	});
	let selected = 'remote';
	const servers = [
		{ id: 'remote', name: 'SSH Server', host: 'remote.test', kind: 'ssh' },
		{ id: 'second', name: 'Second server', host: 'second.test', kind: 'ssh' }
	];
	await page.route('**/api/**', async (route) => {
		const path = new URL(route.request().url()).pathname;
		let data: unknown = {};
		if (path === '/api/setup/status') data = { required: false };
		else if (path === '/api/auth/session') data = { user: { id: 'admin' } };
		else if (path === '/api/layout')
			data = {
				user: { id: 'admin', name: 'Admin', email: 'admin@test', role: 'admin' },
				activeServer: servers.find((s) => s.id === selected),
				servers
			};
		else if (path === '/api/server/status')
			data = {
				connected: true,
				fixtures: false,
				dokkuVersion: '0.38.31',
				error: null,
				capabilities: {},
				plugins: []
			};
		else if (path === '/api/servers/select') {
			selected = route.request().postDataJSON().serverId;
			data = { success: true, serverId: selected };
		} else if (/^\/api\/services\/redis\/[^/]+$/.test(path))
			data = {
				plugin: 'redis',
				name: path.split('/').at(-1),
				isHost: false,
				service: {
					plugin: 'redis',
					name: path.split('/').at(-1),
					status: 'running',
					version: '8',
					links: []
				},
				host: null,
				loadError: null,
				pluginMissing: false
			};
		else if (path === '/api/services') data = { services: [], jobs: [] };
		else if (path.endsWith('/activity')) data = { activity: [] };
		await route.fulfill({ json: data });
	});
	await page.goto('/services/redis/cache/logs');
	await expect.poll(() => page.evaluate(() => (window as LogWindow).logSources.length)).toBe(1);
}
async function emit(page: Page, type: string, payload?: unknown) {
	await page.evaluate(
		({ type, payload }) => (window as LogWindow).logSources.at(-1)!.emit(type, payload),
		{ type, payload }
	);
}

test('live service log controls and terminal states', async ({ page }) => {
	await setup(page);
	const viewer = page.getByRole('log', { name: 'Service logs' });
	await expect(page.getByText('Connecting to the log stream…')).toBeVisible();
	await emit(page, 'ready');
	await emit(page, 'log', { text: 'initial backlog', stream: 'stdout' });
	await expect(viewer).toContainText('initial backlog');
	await page.getByRole('button', { name: 'Pause', exact: true }).click();
	await emit(page, 'log', { text: 'held diagnostic', stream: 'stderr' });
	await expect(page.getByText('Paused · 1 new')).toBeVisible();
	await expect(viewer).not.toContainText('held diagnostic');
	await page.getByRole('button', { name: 'Resume', exact: true }).click();
	await expect(viewer).toContainText('held diagnostic');
	await page.getByRole('button', { name: '500', exact: true }).click();
	await expect(viewer).not.toContainText('initial backlog');
	expect(await page.evaluate(() => (window as LogWindow).logSources[0].closed)).toBe(true);
	expect(await page.evaluate(() => (window as LogWindow).logSources.at(-1)!.url)).toContain(
		'lines=500'
	);
	await emit(page, 'ready');
	await emit(page, 'log', { text: 'new backlog' });
	await emit(page, 'end', { reason: 'timeout' });
	await expect(
		page.getByText('The 15-minute stream limit was reached.', { exact: false })
	).toBeVisible();
	await expect(viewer).toContainText('new backlog');
	await page.getByRole('button', { name: 'Reconnect', exact: true }).click();
	await emit(page, 'ready');
	await emit(page, 'log', { text: 'before error' });
	await emit(page, 'error', { message: 'container disappeared' });
	await expect(page.getByRole('alert')).toHaveText('container disappeared');
	await expect(viewer).toContainText('before error');
	expect(await page.evaluate(() => (window as LogWindow).logSources.at(-1)!.closed)).toBe(true);
	await page.getByRole('button', { name: 'Clear', exact: true }).click();
	await expect(viewer).not.toContainText('before error');
});

test('bounds service logs and closes on server changes and navigation', async ({ page }) => {
	await setup(page);
	await emit(page, 'ready');
	await page.evaluate(() => {
		const source = (window as LogWindow).logSources.at(-1)!;
		for (let i = 0; i < 5100; i++) source.emit('log', { text: `line ${i}` });
	});
	const rows = page.getByRole('log', { name: 'Service logs' }).locator('[data-stream]');
	await expect(rows).toHaveCount(5000);
	await expect(rows.first()).toHaveText('line 100');
	await page.getByRole('button', { name: 'Pause', exact: true }).click();
	await page.evaluate(() => {
		const source = (window as LogWindow).logSources.at(-1)!;
		for (let i = 0; i < 5100; i++) source.emit('log', { text: `held ${i}` });
	});
	await expect(page.getByText('Paused · 5000 new')).toBeVisible();
	await page.getByRole('button', { name: 'Resume', exact: true }).click();
	await expect(rows).toHaveCount(5000);
	await expect(rows.first()).toHaveText('held 100');
	await page.getByRole('button', { name: 'Switch server', exact: true }).click();
	await page.getByRole('menuitemradio', { name: 'Second server', exact: false }).click();
	await expect.poll(() => page.evaluate(() => (window as LogWindow).logSources.length)).toBe(2);
	expect(await page.evaluate(() => (window as LogWindow).logSources[0].closed)).toBe(true);
	await expect(rows).toHaveCount(0);
	await page.evaluate(() =>
		(window as LogWindow).logSources[0].emit('log', { text: 'stale server' })
	);
	await emit(page, 'ready');
	await expect(page.getByRole('log')).not.toContainText('stale server');
	await page.getByRole('button', { name: 'Disconnect', exact: true }).click();
	expect(await page.evaluate(() => (window as LogWindow).logSources.at(-1)!.closed)).toBe(true);
	await page.getByRole('button', { name: 'Reconnect', exact: true }).click();
	await emit(page, 'ready');
	await page.getByRole('link', { name: 'Overview', exact: true }).click();
	await expect
		.poll(() => page.evaluate(() => (window as LogWindow).logSources.every((s) => s.closed)))
		.toBe(true);
});

test('changing service closes the previous stream and ignores its late output', async ({
	page
}) => {
	await setup(page);
	await emit(page, 'ready');
	await emit(page, 'log', { text: 'cache output' });
	// An internal link exercises SvelteKit's reuse of this dynamic route.
	const link = page
		.getByRole('navigation', { name: 'Service sections' })
		.getByRole('link', { name: 'Logs', exact: true });
	await link.evaluate((element) => element.setAttribute('href', '/services/redis/queue/logs'));
	await link.click();
	await expect(page).toHaveURL(/\/services\/redis\/queue\/logs$/);
	await expect.poll(() => page.evaluate(() => (window as LogWindow).logSources.length)).toBe(2);
	expect(await page.evaluate(() => (window as LogWindow).logSources[0].closed)).toBe(true);
	expect(await page.evaluate(() => (window as LogWindow).logSources.at(-1)!.url)).toContain(
		'/redis/queue/logs/stream'
	);
	await page.evaluate(() =>
		(window as LogWindow).logSources[0].emit('log', { text: 'late cache output' })
	);
	await emit(page, 'ready');
	await emit(page, 'log', { text: 'queue output' });
	await expect(page.getByRole('log')).toContainText('queue output');
	await expect(page.getByRole('log')).not.toContainText('cache output');
});
