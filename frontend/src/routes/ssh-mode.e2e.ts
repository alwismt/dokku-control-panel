import { expect, test } from '@playwright/test';

const shellGuidance =
	'This connection supports Dokku commands only. Connect with an SSH account that provides shell access to use host metrics and direct Docker tools.';

test('restricted SSH stays connected, explains unavailable tools, and switches cleanly to shell SSH', async ({
	page
}) => {
	let active = 'restricted';
	const servers = [
		{
			id: 'restricted',
			name: 'Restricted host',
			host: 'restricted.test',
			username: 'dokku',
			port: 22,
			authType: 'privateKey'
		},
		{
			id: 'shell',
			name: 'Shell host',
			host: 'shell.test',
			username: 'root',
			port: 22,
			authType: 'privateKey'
		}
	];
	await page.route('**/api/**', async (route) => {
		const request = route.request();
		const path = new URL(request.url()).pathname;
		const restricted = active === 'restricted';
		let data: unknown = {};
		if (path === '/api/setup/status') data = { required: false };
		else if (path === '/api/auth/session') data = { user: { id: 'admin' } };
		else if (path === '/api/servers/select') {
			active = request.postDataJSON().serverId;
			data = { success: true, serverId: active };
		} else if (path === '/api/layout')
			data = {
				user: { id: 'admin', name: 'Admin', email: 'admin@test', role: 'admin' },
				activeServer: { ...servers.find((server) => server.id === active), kind: 'ssh' },
				servers: servers.map((server) => ({ ...server, kind: 'ssh' }))
			};
		else if (path === '/api/server/status')
			data = {
				connected: true,
				fixtures: false,
				dokkuVersion: '0.38.31',
				sshCommandMode: restricted ? 'dokku' : 'shell',
				capabilities: { hostShell: !restricted },
				plugins: [],
				error: null
			};
		else if (path === '/api/servers')
			data = {
				servers,
				managedServers: servers,
				activeServerId: active,
				executorMode: 'ssh',
				isRemote: true
			};
		else if (path === '/api/system/metrics')
			data = restricted
				? {
						ok: false,
						data: null,
						code: 'SSH_SHELL_REQUIRED',
						error: shellGuidance,
						disconnected: false
					}
				: {
						ok: true,
						data: {
							cpu: {
								cores: 4,
								usagePercent: 12,
								model: 'Shell CPU',
								load1: 0.1,
								load5: 0.2,
								load15: 0.3
							},
							memory: {
								totalBytes: 16000000,
								usedBytes: 8000000,
								availableBytes: 8000000,
								usedPercent: 50
							},
							disks: [
								{
									mount: '/',
									totalBytes: 10000000,
									usedBytes: 1000000,
									usedPercent: 10,
									filesystem: '/dev/root'
								}
							],
							loadAverage: [0.1, 0.2, 0.3],
							uptimeSeconds: 1234,
							hostname: 'shell.test',
							platform: 'linux',
							release: '6.8',
							collectedAt: new Date().toISOString()
						}
					};
		else if (path === '/api/docker')
			data = {
				snapshot: {
					serverId: active,
					discoveredAt: new Date().toISOString(),
					dockerAvailable: !restricted,
					dockerError: restricted ? shellGuidance : null,
					containers: []
				},
				composeProjects: [],
				ungrouped: [],
				warnings: restricted ? [shellGuidance] : []
			};
		else if (path === '/api/apps/progress' || path === '/api/services/progress') {
			const value = path.startsWith('/api/apps')
				? { apps: [], jobs: [] }
				: { services: [], jobs: [] };
			await route.fulfill({
				contentType: 'text/event-stream',
				body: `event: result\ndata: ${JSON.stringify(value)}\n\n`
			});
			return;
		} else if (path === '/api/apps') data = { apps: [], jobs: [] };
		else if (path === '/api/services') data = { services: [] };
		else if (path === '/api/activity') data = { activity: [] };
		await route.fulfill({ json: data });
	});

	await page.goto('/servers');
	await expect(page.getByText('Dokku commands only', { exact: true })).toBeVisible();
	await expect(page.getByRole('heading', { name: 'Metrics require shell access' })).toHaveCount(3);
	await expect(page.getByText("Can't reach Dokku", { exact: true })).not.toBeVisible();
	await expect(page.getByText('Disconnected', { exact: true })).toHaveCount(0);
	const metricState = page
		.getByRole('heading', { name: 'Metrics require shell access' })
		.first()
		.locator('../..');
	await expect(metricState.locator('.text-destructive')).toHaveCount(0);
	await page.getByRole('link', { name: 'Docker', exact: true }).click();
	await expect(page.getByRole('heading', { name: 'Docker requires shell access' })).toBeVisible();
	await expect(page.getByText('Disconnected', { exact: true })).toHaveCount(0);

	await page.getByRole('link', { name: 'Dashboard', exact: true }).click();
	await expect(page.getByText(shellGuidance, { exact: true })).toBeVisible();
	await expect(page.getByText('Offline', { exact: true })).not.toBeVisible();
	await page.getByRole('link', { name: 'Servers', exact: true }).click();
	const shellCard = page
		.locator('[data-slot="card"]')
		.filter({ has: page.getByText('Shell host', { exact: true }) });
	await shellCard.getByRole('button', { name: 'Switch to', exact: true }).click();
	await expect(page.getByText('Dokku commands only', { exact: true })).not.toBeVisible();
	await expect(page.getByText('Shell CPU', { exact: true })).toBeVisible();
	await expect(page.getByRole('heading', { name: 'Metrics require shell access' })).toHaveCount(0);
	await page.getByRole('link', { name: 'Docker', exact: true }).click();
	await expect(page.getByRole('heading', { name: 'No containers found' })).toBeVisible();
	await expect(
		page.getByRole('heading', { name: 'Docker requires shell access' })
	).not.toBeVisible();

	await page.getByRole('link', { name: 'Servers', exact: true }).click();
	const restrictedCard = page
		.locator('[data-slot="card"]')
		.filter({ has: page.getByText('Restricted host', { exact: true }) });
	await restrictedCard.getByRole('button', { name: 'Switch to', exact: true }).click();
	await expect(page.getByText('Dokku commands only', { exact: true })).toBeVisible();
	await expect(page.getByRole('heading', { name: 'Metrics require shell access' })).toHaveCount(3);
	await page.screenshot({ path: test.info().outputPath('restricted-ssh.png'), fullPage: true });
});
