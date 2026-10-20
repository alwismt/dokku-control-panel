import { expect, test, type Page } from '@playwright/test';

async function tlsPage(
	page: Page,
	options: {
		tls?: boolean | null;
		installed?: boolean;
		enabled?: boolean;
		restricted?: boolean;
		deployed?: boolean;
	} = {}
) {
	const state = {
		tls: options.tls === undefined ? false : options.tls,
		installed: options.installed ?? false,
		enabled: options.enabled ?? false,
		deployed: options.deployed ?? false,
		jobStatus: 'running' as 'running' | 'success' | 'error',
		phase: 'installing_plugin',
		starts: 0,
		jobMissing: false,
		certificateRequests: 0
	};
	await page.route('**/api/**', async (route) => {
		const path = new URL(route.request().url()).pathname;
		let data: unknown = {};
		if (path === '/api/setup/status') data = { required: false };
		else if (path === '/api/auth/session') data = { user: { id: 'admin' } };
		else if (path === '/api/layout')
			data = {
				user: { id: 'admin', name: 'Admin', email: 'admin@test', role: 'admin' },
				activeServer: { id: 'remote', name: 'Remote', host: 'remote.test', kind: 'ssh' },
				servers: []
			};
		else if (path === '/api/server/status')
			data = {
				connected: true,
				fixtures: false,
				dokkuVersion: '0.38.31',
				sshCommandMode: options.restricted ? 'dokku' : 'shell',
				capabilities: {
					letsencrypt: state.installed && state.enabled,
					hostShell: !options.restricted
				},
				plugins: state.installed
					? [{ name: 'letsencrypt', enabled: state.enabled, version: '0.9.4', description: 'TLS' }]
					: [],
				error: null
			};
		else if (path === '/api/apps/example')
			data = {
				app: {
					name: 'example',
					status: state.deployed ? 'running' : 'not-deployed',
					deployed: state.deployed,
					running: state.deployed,
					domains: ['example.test'],
					processes: [],
					metadata: null,
					report: null,
					domainsReport: null,
					sslEnabled: state.tls,
					ssl:
						state.tls === null
							? null
							: {
									enabled: state.tls,
									hostnames: state.tls ? ['example.test'] : [],
									issuer: state.tls ? 'Test CA' : null,
									subject: state.tls ? 'CN=example.test' : null,
									startsAt: null,
									expiresAt: null,
									verified: null
								}
				}
			};
		else if (path === '/api/plugins/letsencrypt/install') {
			state.starts++;
			state.jobStatus = 'running';
			data = { success: true, jobId: `setup-${state.starts}` };
		} else if (path.startsWith('/api/operations/jobs/') && state.jobMissing) {
			await route.fulfill({ status: 404, json: { error: 'not_found' } });
			return;
		} else if (path.startsWith('/api/operations/jobs/'))
			data = {
				id: path.split('/').at(-1),
				serverId: 'remote',
				kind: 'plugin.install',
				plugin: 'letsencrypt',
				resourceName: 'letsencrypt',
				status: state.jobStatus,
				phase:
					state.jobStatus === 'running'
						? state.phase
						: state.jobStatus === 'error'
							? 'failed'
							: 'done',
				logs:
					state.jobStatus === 'error'
						? 'Plugin installed; renewal setup failed'
						: 'Plugin setup output',
				error: state.jobStatus === 'error' ? 'Renewal setup failed' : null,
				redirectTo: '',
				live: state.jobStatus === 'running',
				createdAt: new Date().toISOString(),
				updatedAt: new Date().toISOString(),
				finishedAt: null,
				successMessage: "Let's Encrypt installed and automatic renewal configured"
			};
		else if (path.endsWith('/tls/enable')) {
			state.certificateRequests++;
			data = { success: true };
		} else if (path === '/api/apps') data = { apps: [], jobs: [] };
		await route.fulfill({ json: data });
	});
	await page.goto('/apps/example/tls');
	return state;
}

test('disabled TLS stays disabled after one-click install, progress survives reload, and no certificate is issued', async ({
	page
}) => {
	const state = await tlsPage(page);
	await expect(page.getByText('Disabled', { exact: true })).toBeVisible();
	await expect(page.getByText('Enabled', { exact: true })).toHaveCount(0);
	await expect(page.getByRole('link', { name: 'Open app', exact: true })).toHaveAttribute(
		'href',
		'http://example.test'
	);
	await expect(
		page.getByRole('button', { name: "Enable Let's Encrypt", exact: true })
	).toBeDisabled();
	await expect(page.getByText('Deploy this app before requesting a certificate.')).toBeVisible();
	await page.getByRole('button', { name: "Install Let's Encrypt", exact: true }).click();
	await expect(page).toHaveURL(/job=setup-1/);
	await expect(page.getByText('Installing letsencrypt plugin…', { exact: false })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Setting up…', exact: true })).toBeDisabled();
	await page.reload();
	await expect(page.getByText('Installing letsencrypt plugin…', { exact: false })).toBeVisible();
	expect(state.starts).toBe(1);
	state.installed = true;
	state.enabled = true;
	state.jobStatus = 'success';
	await expect(page.getByRole('heading', { name: "Let's Encrypt setup complete" })).toBeVisible();
	await expect(
		page.getByText("Let's Encrypt plugin not installed", { exact: true })
	).not.toBeVisible();
	await expect(page.getByText('Disabled', { exact: true })).toBeVisible();
	await expect(page.getByRole('link', { name: 'Open app', exact: true })).toHaveAttribute(
		'href',
		'http://example.test'
	);
	await expect(
		page.getByRole('button', { name: "Enable Let's Encrypt", exact: true })
	).toBeDisabled();
	expect(state.certificateRequests).toBe(0);
	state.deployed = true;
	await page.reload();
	await expect(
		page.getByRole('button', { name: "Enable Let's Encrypt", exact: true })
	).toBeEnabled();
});

test('unknown TLS still offers setup and a partial failure can be retried after installation', async ({
	page
}) => {
	const state = await tlsPage(page, { tls: null });
	await expect(page.getByText('Unknown', { exact: true })).toBeVisible();
	await expect(page.getByRole('heading', { name: 'TLS status unknown' })).toBeVisible();
	await page.getByRole('button', { name: "Install Let's Encrypt", exact: true }).click();
	await expect(page.getByText('Installing letsencrypt plugin…', { exact: false })).toBeVisible();
	state.installed = true;
	state.enabled = true;
	state.jobStatus = 'error';
	await expect(page.getByRole('heading', { name: 'Operation failed' })).toBeVisible();
	await expect(page.getByRole('button', { name: 'Retry plugin setup' })).toBeEnabled();
	await page.getByRole('button', { name: 'Retry plugin setup' }).click();
	await expect(page).toHaveURL(/job=setup-2/);
	state.jobStatus = 'success';
	await expect(page.getByRole('heading', { name: "Let's Encrypt setup complete" })).toBeVisible();
	await expect(page.getByText('Unknown', { exact: true })).toBeVisible();
	expect(state.starts).toBe(2);
	expect(state.certificateRequests).toBe(0);
});

test('restricted SSH explains disabled setup while a real certificate remains enabled without the plugin', async ({
	page
}) => {
	await tlsPage(page, { tls: true, restricted: true, deployed: true });
	await expect(page.getByText('Enabled', { exact: true })).toBeVisible();
	await expect(page.getByRole('link', { name: 'Open app', exact: true })).toHaveAttribute(
		'href',
		'https://example.test'
	);
	await expect(page.getByText('Test CA', { exact: true })).toBeVisible();
	await expect(
		page.getByRole('button', { name: "Install Let's Encrypt", exact: true })
	).toBeDisabled();
	await expect(
		page.getByText('Plugin setup requires a shell SSH connection', { exact: false })
	).toBeVisible();
	await expect(page.getByRole('button', { name: 'Disable TLS', exact: true })).toBeDisabled();
});

test('installed but disabled plugins offer enablement instead of being labeled missing', async ({
	page
}) => {
	await tlsPage(page, { installed: true, enabled: false, deployed: true });
	await expect(page.getByText("Let's Encrypt plugin disabled", { exact: true })).toBeVisible();
	await expect(
		page.getByText("Let's Encrypt plugin not installed", { exact: true })
	).not.toBeVisible();
	await expect(
		page.getByRole('button', { name: "Enable Let's Encrypt plugin", exact: true })
	).toBeEnabled();
	await expect(
		page.getByRole('button', { name: "Enable Let's Encrypt", exact: true })
	).toBeDisabled();
});

test('missing job progress does not leave setup permanently disabled', async ({ page }) => {
	const state = await tlsPage(page);
	state.jobMissing = true;
	await page.getByRole('button', { name: "Install Let's Encrypt", exact: true }).click();
	await expect(page.getByRole('button', { name: 'Retry plugin setup' })).toBeEnabled();
	state.jobMissing = false;
	await page.getByRole('button', { name: 'Retry plugin setup' }).click();
	await expect(page).toHaveURL(/job=setup-2/);
	await expect(page.getByText('Installing letsencrypt plugin…', { exact: false })).toBeVisible();
	state.installed = true;
	state.enabled = true;
	state.jobStatus = 'success';
	await expect(page.getByRole('heading', { name: "Let's Encrypt setup complete" })).toBeVisible();
	expect(state.starts).toBe(2);
});
