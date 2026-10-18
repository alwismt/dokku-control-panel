import { expect, test } from '@playwright/test';

test('production CSP permits the SPA and blocks injected inline scripts', async ({ page }) => {
	const violations: string[] = [];
	await page.exposeFunction('recordPolicyViolation', (directive: string) =>
		violations.push(directive)
	);
	await page.addInitScript(() => {
		document.addEventListener('securitypolicyviolation', (event) => {
			(
				window as unknown as { recordPolicyViolation: (value: string) => void }
			).recordPolicyViolation(event.effectiveDirective);
		});
	});
	await page.route('**/api/setup/status', (route) => route.fulfill({ json: { required: false } }));
	await page.route('**/api/auth/session', (route) => route.fulfill({ json: { user: null } }));
	const response = await page.goto('/login');
	await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
	// Preview sends the policy as a header; the static adapter puts it in index.html.
	const meta = page.locator('meta[http-equiv="content-security-policy"]');
	const policy =
		response?.headers()['content-security-policy'] ??
		((await meta.count()) ? await meta.getAttribute('content') : null);
	expect(policy).toContain("script-src 'self' 'sha256-");
	expect(policy?.match(/script-src[^;]+/)?.[0]).not.toContain('unsafe-inline');
	expect(violations).toEqual([]);
	await page.evaluate(() => {
		const script = document.createElement('script');
		script.textContent = 'window.__injectedScriptExecuted = true';
		document.body.append(script);
	});
	await expect.poll(() => violations).toContain('script-src-elem');
	expect(
		await page.evaluate(
			() => (window as unknown as { __injectedScriptExecuted?: boolean }).__injectedScriptExecuted
		)
	).toBeUndefined();
});
