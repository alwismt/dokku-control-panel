import { expect, test } from '@playwright/test';

test('shows active SSH response time and session pressure', async ({ page }) => {
	await page.route('**/api/**', async (route) => {
		const path = new URL(route.request().url()).pathname;
		let data: unknown = {};
		if (path === '/api/setup/status') data = { required: false };
		else if (path === '/api/auth/session') data = { user: { id: 'admin' } };
		else if (path === '/api/layout')
			data = {
				user: { id: 'admin', name: 'Admin', email: 'admin@test', role: 'admin' },
				activeServer: { id: 'remote', name: 'Remote Dokku', host: 'dokku.test', kind: 'ssh' },
				servers: [{ id: 'remote', name: 'Remote Dokku', host: 'dokku.test', kind: 'ssh' }]
			};
		else if (path === '/api/server/status')
			data = {
				connected: true,
				sshCommandMode: 'shell',
				sshResponseMs: 42,
				sshCheckedAt: new Date().toISOString(),
				sshSessions: { limit: 10, active: 3, waiting: 1, lastQueueWaitMs: 18 },
				fixtures: false,
				dokkuVersion: '0.38.31',
				capabilities: {},
				plugins: [],
				error: null
			};
		else if (path === '/api/servers')
			data = {
				managedServers: [
					{
						id: 'remote',
						name: 'Remote Dokku',
						host: 'dokku.test',
						username: 'dokku',
						port: 2222,
						authType: 'privateKey'
					}
				],
				activeServerId: 'remote',
				executorMode: 'ssh',
				isRemote: true
			};
		else if (path === '/api/system/metrics')
			data = { ok: false, data: null, error: 'Metrics unavailable' };
		await route.fulfill({ json: data });
	});

	await page.goto('/servers');
	await expect(page.locator('body')).toContainText('SSH response: 42 ms');
	await expect(page.getByText('Shell and Dokku commands')).toBeVisible();
	await expect(page.locator('body')).toContainText(
		'SSH sessions: 3/10 active · 1 waiting · last queue 18 ms'
	);
	await expect(page.getByText('dokku@dokku.test:2222')).toBeVisible();
	await expect(page.getByText('SSH key', { exact: true })).toBeVisible();
});
