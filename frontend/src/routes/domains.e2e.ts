import { expect, test } from '@playwright/test';

test('adds domains as an array, refreshes the app, validates duplicates, and removes safely', async ({
	page
}) => {
	const state = {
		domains: ['existing.example.test'],
		addRequests: [] as unknown[],
		removeRequests: [] as unknown[],
		failNextAdd: false
	};

	await page.route('**/api/**', async (route) => {
		const request = route.request();
		const path = new URL(request.url()).pathname;
		let data: unknown = {};
		if (path === '/api/setup/status') data = { required: false };
		else if (path === '/api/layout')
			data = {
				user: { id: 'admin', name: 'Admin', email: 'admin@test', role: 'admin' },
				activeServer: { id: 'local', name: 'Local', host: null, kind: 'local' },
				servers: []
			};
		else if (path === '/api/server/status')
			data = {
				connected: true,
				fixtures: true,
				dokkuVersion: '0.38.31',
				sshCommandMode: null,
				capabilities: {},
				plugins: [],
				error: null
			};
		else if (path === '/api/apps/example')
			data = {
				app: {
					name: 'example',
					status: 'running',
					deployed: true,
					running: true,
					domains: [...state.domains],
					processes: [],
					metadata: null,
					report: null,
					domainsReport: { appEnabled: true, globalEnabled: false, globalDomains: [] },
					sslEnabled: false,
					ssl: { enabled: false, hostnames: [] }
				}
			};
		else if (path === '/api/apps/example/domains/add' && request.method() === 'POST') {
			const body = request.postDataJSON() as { domains?: string[] };
			state.addRequests.push(body);
			if (state.failNextAdd) {
				state.failNextAdd = false;
				await route.fulfill({
					status: 502,
					json: { success: false, message: 'Dokku rejected the domain' }
				});
				return;
			}
			state.domains.push(...(body.domains ?? []).map((domain) => domain.toLowerCase()));
			data = { success: true, message: 'Domain added' };
		} else if (path === '/api/apps/example/domains/remove' && request.method() === 'POST') {
			const body = request.postDataJSON() as { domain?: string; domains?: string[] };
			state.removeRequests.push(body);
			const removing = new Set(body.domains ?? (body.domain ? [body.domain] : []));
			state.domains = state.domains.filter((domain) => !removing.has(domain));
			data = { success: true, message: 'Domain removed' };
		}
		await route.fulfill({ json: data });
	});

	await page.goto('/apps/example/domains');
	await expect(page.getByRole('heading', { name: 'Domains' })).toBeVisible();
	const input = page.getByLabel('Add domain');
	await input.fill('Alpha.Example.Test, *.beta.example.test');
	await page.getByRole('button', { name: 'Add domain' }).click();
	await expect(page.getByRole('link', { name: 'alpha.example.test', exact: true })).toBeVisible();
	await expect(page.getByRole('link', { name: '*.beta.example.test', exact: true })).toBeVisible();
	expect(state.addRequests).toEqual([{ domains: ['Alpha.Example.Test', '*.beta.example.test'] }]);
	await expect(page.getByText('Domain added', { exact: true })).toBeVisible();

	await input.fill('existing.example.test, DUP.example.test, dup.example.test');
	await expect(page.getByRole('button', { name: 'Add domain' })).toBeDisabled();
	await input.fill('https://bad.example.test');
	await expect(page.getByRole('button', { name: 'Add domain' })).toBeDisabled();
	await input.fill('');
	await expect(page.getByRole('button', { name: 'Add domain' })).toBeDisabled();

	state.failNextAdd = true;
	await input.fill('failure.example.test');
	await page.getByRole('button', { name: 'Add domain' }).click();
	await expect(page.getByText('Dokku rejected the domain', { exact: true })).toBeVisible();
	await expect(input).toHaveValue('failure.example.test');

	const remove = page.getByRole('button', { name: 'Remove alpha.example.test' });
	await remove.click();
	await expect(page.getByRole('heading', { name: 'Remove alpha.example.test?' })).toBeVisible();
	await page.getByRole('button', { name: 'Cancel' }).click();
	await expect(remove).toBeVisible();
	expect(state.removeRequests).toHaveLength(0);
	await remove.click();
	await page.getByRole('button', { name: 'Remove domain', exact: true }).click();
	await expect(page.getByRole('link', { name: 'alpha.example.test', exact: true })).toHaveCount(0);
	expect(state.removeRequests).toEqual([{ domain: 'alpha.example.test' }]);
});
