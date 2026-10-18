import { describe, expect, it } from 'vitest';
import { resolveAction } from './action-routing.ts';

describe('Go action routing', () => {
	it('resolves actions from detail tabs against the current page', () => {
		expect(resolveAction('?/link', { app: 'web' }, '/services/postgres/main/settings')).toEqual({
			path: '/api/services/postgres/main/link',
			method: 'POST',
			body: { app: 'web' }
		});
		expect(resolveAction('?/restart', {}, '/services/redis/cache/settings').path).toBe(
			'/api/services/redis/cache/restart'
		);
		expect(resolveAction('?/scale', { web: '2' }, '/apps/web/processes').path).toBe(
			'/api/apps/web/processes/scale'
		);
	});
	it('sends the typed deletion confirmation using the API field', () => {
		expect(resolveAction('/apps?/startDestroy', { name: 'web', confirmName: 'web' })).toEqual({
			path: '/api/apps/web',
			method: 'DELETE',
			body: { confirm: 'web' }
		});
		expect(
			resolveAction('?/startDestroy', { confirmName: 'main' }, '/services/postgres/main/settings')
		).toMatchObject({
			path: '/api/services/postgres/main',
			method: 'DELETE',
			body: { confirm: 'main' }
		});
	});
	it('preserves explicit confirmations and encodes resource paths', () => {
		expect(
			resolveAction('/apps?/startDestroy', { name: 'web', confirm: 'wrong', confirmName: 'web' })
				.body.confirm
		).toBe('wrong');
		expect(
			resolveAction('?/unlink', { app: 'web' }, '/services/postgres/my%20db/settings').path
		).toBe('/api/services/postgres/my%20db/unlink');
	});
});
