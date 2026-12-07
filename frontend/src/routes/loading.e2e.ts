import { expect, test, type Page } from '@playwright/test';

const status = {
	connected: true,
	fixtures: false,
	dokkuVersion: '0.38.31',
	error: null,
	capabilities: { letsencrypt: true },
	plugins: []
};
const app = {
	name: 'demo',
	status: 'running',
	deployed: true,
	running: true,
	domains: ['demo.test'],
	processes: [{ type: 'web', quantity: 1 }],
	sslEnabled: true,
	metadata: null,
	report: {
		deployed: true,
		running: true,
		processCount: 1,
		restartPolicy: 'always',
		restoreOnBoot: true
	},
	domainsReport: { appEnabled: true, globalEnabled: true, globalDomains: ['test'] },
	ssl: {
		enabled: true,
		hostnames: ['demo.test'],
		expiresAt: null,
		startsAt: null,
		issuer: null,
		subject: null,
		verified: null
	}
};
const settled = (data: unknown) => ({ ok: true, data });
const metrics = {
	hostname: 'remote',
	platform: 'linux',
	release: '6',
	collectedAt: new Date().toISOString(),
	uptimeSeconds: 100,
	cpu: { cores: 6, model: 'CPU', usagePercent: 10 },
	memory: {
		totalBytes: 12000000000,
		usedBytes: 6000000000,
		availableBytes: 6000000000,
		usedPercent: 50
	},
	disks: [],
	loadAverage: [0, 0, 0]
};

async function mockBackend(page: Page, wait: (path?: string) => Promise<void>) {
	const servers = [
		{ id: 'remote', name: 'SSH Server', host: 'remote.test', kind: 'ssh' },
		{ id: 'second', name: 'Second server', host: 'second.test', kind: 'ssh' }
	];
	let selected = 'remote';
	await page.route('**/api/**', async (route) => {
		const url = new URL(route.request().url());
		const server = selected;
		let data: unknown;
		if (url.pathname === '/api/setup/status') data = { required: false };
		else if (url.pathname === '/api/auth/session') data = { user: { id: 'admin' } };
		else if (url.pathname === '/api/layout')
			data = {
				user: { id: 'admin', name: 'Admin', email: 'admin@test', role: 'admin' },
				activeServer: servers.find((s) => s.id === selected),
				servers
			};
		else if (url.pathname === '/api/servers/select') {
			selected = route.request().postDataJSON().serverId;
			data = { success: true, serverId: selected };
		} else if (url.pathname === '/api/servers')
			data = {
				managedServers: servers.map((s) => ({
					...s,
					port: 22,
					username: 'root',
					authType: 'privateKey'
				})),
				activeServerId: selected,
				executorMode: 'ssh',
				isRemote: true
			};
		else {
			await wait(url.pathname);
			if (url.pathname === '/api/server/status') data = status;
			else if (url.pathname === '/api/system/metrics') data = settled(metrics);
			else if (url.pathname === '/api/apps/progress') {
				const result = {
					apps: [{ ...app, name: server === 'second' ? 'second-app' : 'demo' }],
					jobs: []
				};
				await route
					.fulfill({
						contentType: 'text/event-stream',
						body: `event: stage\ndata: {"id":"connecting","message":"Connecting to Dokku…"}\n\nevent: partial\ndata: ${JSON.stringify({ apps: [{ name: result.apps[0].name, status: 'unknown', domains: [], processes: [] }], jobs: [] })}\n\nevent: result\ndata: ${JSON.stringify(result)}\n\n`
					})
					.catch(() => {});
				return;
			} else if (url.pathname === '/api/apps')
				data = { apps: [{ ...app, name: server === 'second' ? 'second-app' : 'demo' }], jobs: [] };
			else if (url.pathname === '/api/apps/demo') data = { app };
			else if (url.pathname === '/api/apps/demo/overview/progress') {
				const result = {
					deployments: settled([]),
					activity: settled([]),
					linked: settled([]),
					infrastructure: {
						ok: false,
						error: 'Unavailable',
						code: 'UNSUPPORTED',
						disconnected: false
					}
				};
				await route.fulfill({
					contentType: 'text/event-stream',
					body:
						Object.entries(result)
							.map(
								([key, value]) => `event: partial\ndata: ${JSON.stringify({ [key]: value })}\n\n`
							)
							.join('') + `event: result\ndata: ${JSON.stringify(result)}\n\n`
				});
				return;
			} else if (url.pathname.endsWith('/env')) data = { env: [] };
			else if (url.pathname.endsWith('/activity') || url.pathname === '/api/activity')
				data = { activity: [], page: 1 };
			else if (url.pathname === '/api/services/progress') {
				await route
					.fulfill({
						contentType: 'text/event-stream',
						body: `event: result\ndata: ${JSON.stringify({ services: [], jobs: [] })}\n\n`
					})
					.catch(() => {});
				return;
			} else if (url.pathname === '/api/services') data = { services: [], jobs: [] };
			else if (url.pathname === '/api/services/postgres/main')
				data = {
					plugin: 'postgres',
					name: 'main',
					isHost: false,
					service: {
						plugin: 'postgres',
						name: 'main',
						status: 'running',
						version: '16',
						links: []
					},
					host: null,
					loadError: null,
					pluginMissing: false
				};
			else if (url.pathname.endsWith('/logs')) data = { logs: '' };
			else if (url.pathname === '/api/docker')
				data = {
					snapshot: {
						serverId: server,
						dockerAvailable: true,
						containers: [],
						discoveredAt: new Date().toISOString(),
						dockerError: null
					}
				};
			else if (url.pathname === '/api/users') data = { users: [] };
			else data = { success: true };
		}
		await route.fulfill({ json: data }).catch(() => {});
	});
}

test('application progress is visible before the streamed results arrive', async ({ page }) => {
	await mockBackend(page, async () => {});
	await page.addInitScript((application) => {
		const nativeFetch = window.fetch.bind(window);
		window.fetch = async (input, init) => {
			const rawUrl =
				typeof input === 'string' ? input : input instanceof Request ? input.url : String(input);
			const url = new URL(rawUrl, location.href);
			if (url.pathname !== '/api/apps/progress') return nativeFetch(input, init);
			const encoder = new TextEncoder();
			const stream = new ReadableStream<Uint8Array>({
				start(controller) {
					controller.enqueue(
						encoder.encode(
							'event: stage\ndata: {"id":"connecting","message":"Connecting to Dokku…"}\n\n'
						)
					);
					setTimeout(() => {
						controller.enqueue(
							encoder.encode(
								'event: stage\ndata: {"id":"app-list","message":"Fetching application list…"}\n\n'
							)
						);
					}, 300);
					setTimeout(() => {
						controller.enqueue(
							encoder.encode(
								`event: partial\ndata: ${JSON.stringify({ apps: [{ name: application.name, status: 'unknown', domains: [], processes: [] }], jobs: [] })}\n\n`
							)
						);
					}, 500);
					setTimeout(() => {
						controller.enqueue(
							encoder.encode(
								'event: stage\ndata: {"id":"reports","message":"Loading application reports…"}\n\n'
							)
						);
					}, 700);
					setTimeout(() => {
						controller.enqueue(
							encoder.encode(
								`event: partial\ndata: ${JSON.stringify({ apps: [{ ...application, status: 'running' }], jobs: [] })}\n\n`
							)
						);
					}, 900);
					setTimeout(() => {
						controller.enqueue(
							encoder.encode(
								`event: result\ndata: ${JSON.stringify({ apps: [application], jobs: [] })}\n\n`
							)
						);
						controller.close();
					}, 2800);
				}
			});
			return new Response(stream, { headers: { 'content-type': 'text/event-stream' } });
		};
	}, app);
	await page.goto('/apps');
	await expect(page.getByRole('heading', { name: 'Applications', exact: true })).toBeVisible();
	await expect(page.getByText('Connecting to Dokku…', { exact: true })).toBeVisible();
	await expect(page.getByRole('progressbar', { name: 'Loading applications' })).toBeVisible();
	await expect(page.getByRole('link', { name: 'demo', exact: true })).toBeVisible();
	await expect(page.getByTestId('apps-load-elapsed')).toContainText(/Elapsed\s+[1-9]\s+seconds?/);
	await expect(page.getByText('Loading application reports…', { exact: true })).toBeVisible();
	await expect(page.getByRole('article').getByText('Running', { exact: true })).toBeVisible();
});

test('all navigation frames render while SSH responses are held for 15 seconds', async ({
	page
}) => {
	test.setTimeout(45000);
	let release!: () => void;
	const gate = new Promise<void>((resolve) => {
		release = resolve;
	});
	const timer = setTimeout(release, 15000);
	await mockBackend(page, () => gate);
	try {
		await page.goto('/');
		await expect(page.getByRole('heading', { name: 'Dashboard', exact: true })).toBeVisible({
			timeout: 1000
		});
		await expect(page.getByText('Checking…', { exact: true }).first()).toBeVisible();
		for (const name of ['Applications', 'Services', 'Docker', 'Servers', 'Dashboard']) {
			const before = Date.now();
			await page
				.getByRole('navigation', { name: 'Main', exact: true })
				.getByRole('link', { name, exact: true })
				.click();
			await expect(page.getByRole('heading', { name, exact: true })).toBeVisible({ timeout: 1000 });
			expect(Date.now() - before).toBeLessThan(1500);
			await expect(page.locator('[data-slot="skeleton"]').first()).toBeVisible();
		}
		await page.goto('/apps/demo');
		for (const tab of [
			'Overview',
			'Activity',
			'Logs',
			'Environment',
			'Domains',
			'TLS',
			'Processes',
			'Settings'
		]) {
			await page
				.getByRole('navigation', { name: 'Application sections' })
				.getByRole('link', { name: tab, exact: true })
				.click();
			await expect(page.getByRole('heading', { name: 'demo', exact: true })).toBeVisible();
			await expect(page.getByRole('heading', { name: tab, exact: true })).toBeVisible({
				timeout: 1000
			});
			await expect(page.getByRole('status', { name: new RegExp(`Loading ${tab}`) })).toBeVisible();
		}
		await page.goto('/services/postgres/main');
		for (const tab of ['Overview', 'Activity', 'Logs', 'Settings']) {
			await page
				.getByRole('navigation', { name: 'Service sections' })
				.getByRole('link', { name: tab, exact: true })
				.click();
			await expect(page.getByRole('heading', { name: tab, exact: true })).toBeVisible({
				timeout: 1000
			});
			await expect(page.getByRole('status', { name: `Loading ${tab}` })).toBeVisible();
		}
	} finally {
		clearTimeout(timer);
		release();
	}
});

test('switching servers cancels stale page data and reveals only the new server results', async ({
	page
}) => {
	let release!: () => void;
	const gate = new Promise<void>((resolve) => {
		release = resolve;
	});
	await mockBackend(page, () => gate);
	await page.goto('/apps');
	await expect(page.getByRole('heading', { name: 'Applications', exact: true })).toBeVisible();
	await page.getByRole('button', { name: 'Switch server', exact: true }).click();
	await page.getByRole('menuitemradio', { name: /Second server/ }).click();
	await expect(page.getByRole('button', { name: 'Switch server', exact: true })).toContainText(
		'Second server'
	);
	release();
	await expect(page.getByRole('link', { name: 'second-app', exact: true })).toBeVisible();
	await expect(page.getByRole('link', { name: 'demo', exact: true })).toHaveCount(0);
});

test('fully loaded application and service tabs render without client errors', async ({ page }) => {
	const errors: string[] = [];
	page.on('pageerror', (error) => errors.push(error.message));
	page.on('request', (request) => {
		if (request.url().endsWith('/api/client-errors')) errors.push(request.postDataJSON().message);
	});
	await mockBackend(page, async () => {});
	await page.goto('/apps/demo');
	for (const tab of [
		'Overview',
		'Activity',
		'Logs',
		'Environment',
		'Domains',
		'TLS',
		'Processes',
		'Settings'
	]) {
		await page
			.getByRole('navigation', { name: 'Application sections' })
			.getByRole('link', { name: tab, exact: true })
			.click();
		await expect(page.getByRole('heading', { name: 'demo', exact: true })).toBeVisible();
		await expect(page.locator('main [aria-busy="true"]')).toHaveCount(0);
	}
	await page.goto('/services/postgres/main');
	for (const tab of ['Overview', 'Activity', 'Logs', 'Settings']) {
		await page
			.getByRole('navigation', { name: 'Service sections' })
			.getByRole('link', { name: tab, exact: true })
			.click();
		await expect(page.getByRole('heading', { name: 'main', exact: true })).toBeVisible();
		await expect(page.locator('main [aria-busy="true"]')).toHaveCount(0);
	}
	expect(errors).toEqual([]);
});

test('app overview renders cached application data with only one progress bar', async ({
	page
}) => {
	let release!: () => void;
	const gate = new Promise<void>((resolve) => {
		release = resolve;
	});
	await mockBackend(page, (path) =>
		path?.endsWith('/overview/progress') ? gate : Promise.resolve()
	);
	await page.goto('/apps');
	const appLink = page.getByRole('link', { name: 'demo', exact: true });
	await appLink.waitFor();
	await appLink.click();

	await expect(page.getByRole('heading', { name: 'demo', exact: true })).toBeVisible();
	await expect(page.getByText('Running', { exact: true }).first()).toBeVisible();
	await expect(page.getByRole('link', { name: 'demo.test', exact: true }).first()).toBeVisible();
	await expect(page.getByRole('progressbar', { name: 'Loading page data' })).toHaveCount(1);
	await expect(page.getByText('Processes', { exact: true }).first()).toBeVisible();
	await expect(page.getByText('web', { exact: true })).toBeVisible();

	release();
	await expect(page.getByText('No deployments recorded')).toBeVisible();
});

test('opening an application reuses its loaded list report and returning keeps the list cached', async ({
	page
}) => {
	let appListRequests = 0;
	let appHeaderRequests = 0;
	page.on('request', (request) => {
		const path = new URL(request.url()).pathname;
		if (path === '/api/apps/progress') appListRequests++;
		if (path === '/api/apps/demo') appHeaderRequests++;
	});
	await mockBackend(page, async () => {});
	await page.goto('/apps');
	await page.getByRole('link', { name: 'demo', exact: true }).waitFor();
	await page.getByRole('link', { name: 'demo', exact: true }).click();
	await expect(page.getByRole('heading', { name: 'demo', exact: true })).toBeVisible();
	expect(appHeaderRequests).toBe(0);
	await page.goBack();
	await expect(page.getByRole('link', { name: 'demo', exact: true })).toBeVisible();
	expect(appListRequests).toBe(1);
});

test('retry and refresh stay responsive while waiting for fresh data', async ({ page }) => {
	await mockBackend(page, async () => {});
	let release!: () => void;
	const gate = new Promise<void>((r) => {
		release = r;
	});
	let requests = 0;
	await page.route('**/api/apps/progress', async (route) => {
		requests++;
		if (requests === 1)
			await route.fulfill({
				status: 503,
				json: { code: 'EXECUTOR_UNAVAILABLE', message: 'SSH offline' }
			});
		else {
			await gate;
			await route.fulfill({
				contentType: 'text/event-stream',
				body: `event: result\ndata: ${JSON.stringify({ apps: [app], jobs: [] })}\n\n`
			});
		}
	});
	await page.goto('/apps');
	await expect(page.getByText('SSH offline', { exact: true })).toBeVisible();
	const refresh = page.getByRole('button', { name: 'Refresh', exact: true });
	await refresh.click();
	await expect(refresh).toBeDisabled();
	await expect(page.getByRole('heading', { name: 'Applications', exact: true })).toBeVisible();
	release();
	await expect(page.getByRole('link', { name: 'demo', exact: true })).toBeVisible();
	await expect(refresh).toBeEnabled();
});

test('command buttons acknowledge clicks immediately and wait for real completion', async ({
	page
}) => {
	await mockBackend(page, async () => {});
	let release!: () => void;
	const gate = new Promise<void>((r) => {
		release = r;
	});
	await page.route('**/api/apps/demo/restart', async (route) => {
		await gate;
		await route.fulfill({ json: { success: true, message: 'Restart requested' } });
	});
	await page.goto('/apps/demo');
	const restart = page.getByRole('button', { name: 'Restart', exact: true });
	await expect(restart).toBeEnabled();
	await restart.click();
	await expect(restart).toBeDisabled();
	await expect(restart.locator('svg')).toHaveClass(/animate-spin/);
	await expect(page.getByText('Restart requested', { exact: true })).toHaveCount(0);
	release();
	await expect(page.getByText('Restart requested', { exact: true })).toBeVisible();
	await expect(restart).toBeEnabled();
});

test('mobile navigation closes as soon as a menu item is selected', async ({ page }) => {
	let release!: () => void;
	const gate = new Promise<void>((r) => {
		release = r;
	});
	await mockBackend(page, () => gate);
	await page.setViewportSize({ width: 390, height: 844 });
	await page.goto('/');
	await page.getByRole('button', { name: 'Open navigation', exact: true }).click();
	const nav = page.getByRole('navigation', { name: 'Main', exact: true });
	await nav.getByRole('link', { name: 'Applications', exact: true }).click();
	await expect(page.getByRole('heading', { name: 'Applications', exact: true })).toBeVisible({
		timeout: 1000
	});
	await expect(nav).not.toBeVisible();
	release();
});
