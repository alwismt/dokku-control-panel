import { expect, test } from '@playwright/test';

// `/` is protected: unauthenticated visitors are redirected to `/setup` (first run) or `/login`.
// `/login` is public and always renders a heading, so it is the stable smoke test.
test('login page has a heading', async ({ page }) => {
	await page.route('**/api/setup/status', (route) => route.fulfill({ json: { required: false } }));
	await page.route('**/api/auth/session', (route) => route.fulfill({ json: { user: null } }));
	await page.goto('/login');
	await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
});
