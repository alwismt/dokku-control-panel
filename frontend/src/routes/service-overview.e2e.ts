import { expect, test, type Page } from '@playwright/test';
import type { ServiceInfo } from '#lib/api/types.ts';

async function mockOverview(page: Page, load: () => Promise<ServiceInfo> | ServiceInfo) {
	await page.route('**/api/**', async (route) => {
		const path = new URL(route.request().url()).pathname;
		let data: unknown = {};
		if (path === '/api/setup/status') data = { required: false };
		else if (path === '/api/auth/session') data = { user: { id: 'admin' } };
		else if (path === '/api/layout')
			data = {
				user: { id: 'admin', name: 'Admin', email: 'admin@test', role: 'admin' },
				activeServer: { id: 'remote', name: 'Server', host: 'remote.test', kind: 'ssh' },
				servers: []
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
		else if (path === '/api/services/redis/cache')
			data = {
				plugin: 'redis',
				name: 'cache',
				isHost: false,
				service: await load(),
				host: null,
				loadError: null,
				pluginMissing: false
			};
		else if (path === '/api/apps') data = { apps: [], jobs: [] };
		await route.fulfill({ json: data });
	});
}
const base: ServiceInfo = {
	plugin: 'redis',
	name: 'cache',
	status: 'running',
	version: 'redis:7.4',
	links: ['web']
};
const primaryLabels = [
	'Status',
	'Docker image',
	'Internal IP',
	'Exposed ports',
	'Config directory',
	'Data directory',
	'Service directory'
];

test('service overview displays primary and additional details and refreshes them', async ({
	page
}) => {
	let requestCount = 0;
	let release!: () => void;
	const gate = new Promise<void>((resolve) => {
		release = resolve;
	});
	await mockOverview(page, async () => {
		requestCount++;
		if (requestCount > 1) await gate;
		return {
			...base,
			details: {
				status: 'running',
				version: 'redis:7.4',
				'internal ip': requestCount === 1 ? '172.18.0.2' : '172.18.0.3',
				'exposed ports': '',
				'config dir': '/var/lib/dokku/services/redis/cache/config',
				'data dir': '/var/lib/dokku/services/redis/cache/data',
				'service root': '/var/lib/dokku/services/redis/cache',
				id: 'abc123def456',
				backend: 'docker',
				'image version': '7.4',
				definition: 'redis-7',
				memory: '256m',
				'shm size': '64m',
				'restart policy': 'unless-stopped',
				'log driver': 'json-file',
				'initial network': 'bridge',
				'post create network': 'private',
				'post start network': 'shared'
			}
		};
	});
	await page.goto('/services/redis/cache');
	const list = page.locator('dl[aria-label="Service details"]');
	await expect(list.locator('dt')).toHaveText([
		...primaryLabels,
		'Container ID',
		'Configured image version',
		'Backend',
		'Definition',
		'Memory limit',
		'Shared-memory limit',
		'Restart policy',
		'Log driver',
		'Initial network',
		'Post-create network',
		'Post-start network'
	]);
	await expect(list.locator('dd').nth(1)).toHaveText('redis:7.4');
	await expect(list.locator('dd').nth(2)).toHaveText('172.18.0.2');
	await expect(list.locator('dd').nth(3)).toHaveText('Service not currently exposed');
	await expect(list.locator('dd').nth(6)).toHaveText('/var/lib/dokku/services/redis/cache');
	await expect(page.getByRole('link', { name: 'web', exact: true })).toHaveAttribute(
		'href',
		'/apps/web'
	);
	const refresh = page.getByRole('button', { name: 'Refresh service details' });
	await refresh.click();
	await expect(refresh).toBeDisabled();
	await expect(list.locator('dd').nth(2)).toHaveText('172.18.0.2');
	release();
	await expect(list.locator('dd').nth(2)).toHaveText('172.18.0.3');
	await expect(refresh).toBeEnabled();
	expect(requestCount).toBe(2);
});

test('partial reports show placeholders and long paths fit a mobile viewport', async ({ page }) => {
	const path = '/var/lib/dokku/services/redis/' + 'very-long-service-name-'.repeat(10) + '/data';
	await page.setViewportSize({ width: 390, height: 844 });
	let includePorts = false;
	await mockOverview(page, () => ({
		...base,
		status: null,
		version: null,
		links: [],
		details: {
			image: 'redis',
			'image version': '7.4',
			'data dir': path,
			...(includePorts ? { 'exposed ports': '6379->16379' } : {})
		}
	}));
	await page.goto('/services/redis/cache');
	const list = page.locator('dl[aria-label="Service details"]');
	await expect(list.locator('dt')).toHaveText([...primaryLabels, 'Configured image version']);
	await expect(list.locator('dd').nth(0)).toHaveText('—');
	await expect(list.locator('dd').nth(1)).toHaveText('redis:7.4');
	await expect(list.locator('dd').nth(2)).toHaveText('—');
	await expect(list.locator('dd').nth(3)).toHaveText('—');
	await expect(list.locator('dd').nth(5)).toHaveText(path);
	expect(await list.evaluate((element) => element.scrollWidth <= element.clientWidth)).toBe(true);
	includePorts = true;
	await page.getByRole('button', { name: 'Refresh service details' }).click();
	await expect(list.locator('dd').nth(3)).toHaveText('6379->16379');
});
