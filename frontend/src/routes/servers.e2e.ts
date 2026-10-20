import { expect, test, type Page } from '@playwright/test';

const opensshKey =
	'-----BEGIN OPENSSH PRIVATE KEY-----\ndGVzdA==\n-----END OPENSSH PRIVATE KEY-----';
const pemKey = '-----BEGIN RSA PRIVATE KEY-----\ndGVzdA==\n-----END RSA PRIVATE KEY-----';

async function openDialog(page: Page, save: (body: Record<string, unknown>) => void = () => {}) {
	await page.route('**/api/**', async (route) => {
		const request = route.request();
		const path = new URL(request.url()).pathname;
		let data: unknown = {};
		if (path === '/api/setup/status') data = { required: false };
		else if (path === '/api/auth/session') data = { user: { id: 'admin' } };
		else if (path === '/api/layout')
			data = {
				user: { id: 'admin', name: 'Admin', email: 'admin@test', role: 'admin' },
				activeServer: { id: 'local', name: 'Local server', host: 'localhost', kind: 'local' },
				servers: []
			};
		else if (path === '/api/server/status')
			data = { connected: true, fixtures: true, capabilities: {}, plugins: [] };
		else if (path === '/api/servers' && request.method() === 'POST') {
			save(request.postDataJSON());
			data = { success: true, message: 'Server added' };
		} else if (path === '/api/servers')
			data = {
				servers: [],
				managedServers: [],
				activeServerId: 'local',
				executorMode: 'fixtures',
				isRemote: false
			};
		else if (path === '/api/system/metrics')
			data = { status: 'error', data: null, error: 'Unavailable' };
		await route.fulfill({ json: data });
	});
	await page.goto('/servers');
	await page.getByRole('button', { name: 'Add server', exact: true }).click();
	const dialog = page.getByRole('dialog');
	await dialog.getByLabel('Display name').fill('Remote');
	await dialog.getByLabel('Host', { exact: true }).fill('host.test');
	await dialog.getByLabel('Authentication method').click();
	await page.getByRole('option', { name: 'Private key', exact: true }).click();
	return dialog;
}

test('uploads extensionless OpenSSH and PEM keys and submits passphrases verbatim', async ({
	page
}) => {
	let saved: Record<string, unknown> | undefined;
	const dialog = await openDialog(page, (body) => (saved = body));
	const file = dialog.locator('input[type=file]');
	expect(await file.getAttribute('accept')).toBeNull();
	for (const name of ['id_ed25519', 'id_rsa', 'server.pem', 'id_ecdsa']) {
		const key = name === 'server.pem' ? pemKey : opensshKey;
		await file.setInputFiles({
			name,
			mimeType: 'application/octet-stream',
			buffer: Buffer.from(key)
		});
		await expect(dialog.locator('p.truncate')).toHaveText(name);
		await expect(dialog.getByRole('button', { name: 'Add server', exact: true })).toBeEnabled();
		await dialog.getByLabel('Key passphrase').fill('temporary');
		await dialog.getByRole('button', { name: 'Clear private key' }).click();
		await expect(dialog.getByLabel('Key passphrase')).toHaveValue('');
	}
	await file.setInputFiles({ name: 'id_ed25519', mimeType: '', buffer: Buffer.from(opensshKey) });
	await expect(dialog.getByText('Key loaded — contents are not shown')).toBeVisible();
	const passphrase = '  passphrase with whitespace\t ';
	await dialog.getByLabel('Key passphrase').fill(passphrase);
	await expect(dialog.getByLabel('Key passphrase')).toHaveAttribute('type', 'password');
	await dialog.getByRole('button', { name: 'Add server', exact: true }).click();
	await expect(dialog).not.toBeVisible();
	expect(saved).toMatchObject({ authType: 'privateKey', port: 22, secret: opensshKey, passphrase });
});

test('rejects empty, public, malformed, and oversized files or pasted keys', async ({ page }) => {
	const dialog = await openDialog(page);
	const submit = dialog.getByRole('button', { name: 'Add server', exact: true });
	const file = dialog.locator('input[type=file]');
	for (const [text, message] of [
		['', 'The private key is empty.'],
		['ssh-ed25519 dGVzdA== user@host', 'Use an OpenSSH or PEM private key'],
		['-----BEGIN OPENSSH PRIVATE KEY-----\nincomplete', 'Use an OpenSSH or PEM private key'],
		['x'.repeat(65537), 'too large']
	]) {
		await file.setInputFiles({ name: 'arbitrary-name', mimeType: '', buffer: Buffer.from(text) });
		await expect(dialog.getByText(message, { exact: false })).toBeVisible();
		await expect(submit).toBeDisabled();
	}
	await dialog.getByRole('button', { name: 'Paste key instead' }).click();
	const paste = dialog.getByLabel('Paste private key');
	await paste.fill('public-key');
	await expect(submit).toBeDisabled();
	await paste.fill('é'.repeat(32769));
	await expect(dialog.getByText('Private key is too large (max 64 KiB).')).toBeVisible();
	await expect(submit).toBeDisabled();
	await paste.fill('');
	await expect(dialog.getByText('The private key is empty.')).toBeVisible();
	await expect(submit).toBeDisabled();
	await paste.fill(opensshKey);
	await expect(dialog.getByText('Pasted key', { exact: true })).toBeVisible();
	await expect(submit).toBeEnabled();
});

test('clears passphrases when replacing keys, switching authentication, and closing', async ({
	page
}) => {
	const dialog = await openDialog(page);
	const file = dialog.locator('input[type=file]');
	await file.setInputFiles({ name: 'id_rsa', mimeType: '', buffer: Buffer.from(opensshKey) });
	await expect(dialog.getByText('Key loaded — contents are not shown')).toBeVisible();
	await dialog.getByLabel('Key passphrase').fill('old-passphrase');
	await file.setInputFiles({ name: 'server.pem', mimeType: '', buffer: Buffer.from(pemKey) });
	await expect(dialog.locator('p.truncate')).toHaveText('server.pem');
	await expect(dialog.getByLabel('Key passphrase')).toHaveValue('');
	await dialog.getByLabel('Key passphrase').fill('old-passphrase');
	await dialog.getByLabel('Authentication method').click();
	await page.getByRole('option', { name: 'Password', exact: true }).click();
	await expect(dialog.getByLabel('Password', { exact: true })).toHaveValue('');
	await dialog.getByLabel('Authentication method').click();
	await page.getByRole('option', { name: 'Private key', exact: true }).click();
	await expect(dialog.getByLabel('Key passphrase')).toHaveValue('');
	await dialog.getByRole('button', { name: 'Paste key instead' }).click();
	await dialog.getByLabel('Paste private key').fill(opensshKey);
	await dialog.getByLabel('Key passphrase').fill('close-passphrase');
	await dialog.getByRole('button', { name: 'Cancel', exact: true }).click();
	await expect(dialog).not.toBeVisible();
	await page.getByRole('button', { name: 'Add server', exact: true }).click();
	await expect(dialog.getByLabel('Display name')).toHaveValue('');
	await expect(dialog.getByLabel('Authentication method')).toHaveText('Password');
	await dialog.getByLabel('Authentication method').click();
	await page.getByRole('option', { name: 'Private key', exact: true }).click();
	await expect(dialog.getByLabel('Key passphrase')).toHaveValue('');
	await expect(dialog.getByRole('button', { name: 'Choose private key file' })).toBeVisible();
});

test('keeps a failed unlock editable and fits a mobile viewport', async ({ page }) => {
	await page.setViewportSize({ width: 390, height: 844 });
	const dialog = await openDialog(page);
	let attempts = 0;
	await page.route('**/api/servers', async (route) => {
		if (route.request().method() !== 'POST') return route.fallback();
		attempts++;
		const body = route.request().postDataJSON();
		if (body.passphrase !== 'correct-passphrase') {
			return route.fulfill({
				status: 400,
				json: {
					success: false,
					message: 'SSH private key could not be unlocked. Check the passphrase and key format'
				}
			});
		}
		return route.fulfill({ json: { success: true, message: 'Server added' } });
	});
	await dialog.getByRole('button', { name: 'Paste key instead' }).click();
	await dialog.getByLabel('Paste private key').fill(opensshKey);
	await dialog.getByLabel('Key passphrase').fill('incorrect-passphrase');
	await dialog.getByRole('button', { name: 'Add server', exact: true }).click();
	await expect(
		dialog.getByText('SSH private key could not be unlocked.', { exact: false })
	).toBeVisible();
	await expect(dialog.getByText('Pasted key', { exact: true })).toBeVisible();
	await expect(dialog.getByLabel('Key passphrase')).toHaveValue('incorrect-passphrase');
	const bounds = await dialog.boundingBox();
	expect(bounds).not.toBeNull();
	expect(bounds!.x).toBeGreaterThanOrEqual(0);
	expect(bounds!.y).toBeGreaterThanOrEqual(0);
	expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(390);
	expect(bounds!.y + bounds!.height).toBeLessThanOrEqual(844);
	await dialog.getByLabel('Key passphrase').fill('correct-passphrase');
	await dialog.screenshot({ path: test.info().outputPath('ssh-server-dialog.png') });
	await dialog.getByRole('button', { name: 'Add server', exact: true }).click();
	await expect(dialog).not.toBeVisible();
	expect(attempts).toBe(2);
});
