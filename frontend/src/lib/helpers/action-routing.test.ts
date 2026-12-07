import { describe, expect, it } from 'vitest';
import { resolveAction } from './action-routing.ts';

describe('Go action routing', () => {
	it('sends a numeric SSH port and preserves private key and passphrase text', () => {
		const secret = '-----BEGIN OPENSSH PRIVATE KEY-----\nkey\n-----END OPENSSH PRIVATE KEY-----';
		const passphrase = '  secret\t ';
		expect(
			resolveAction('/servers?/create', {
				authType: 'privateKey',
				port: '3022',
				secret,
				passphrase
			})
		).toEqual({
			path: '/api/servers',
			method: 'POST',
			body: { authType: 'privateKey', port: 3022, secret, passphrase }
		});
	});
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
	it('serializes the domain form as a string array for the Go API', () => {
		for (const [value, domains] of [
			['app.example.com', ['app.example.com']],
			['app.example.com, www.example.com', ['app.example.com', 'www.example.com']],
			['app.example.com\twww.example.com', ['app.example.com', 'www.example.com']],
			['*.example.com', ['*.example.com']]
		] as const) {
			expect(resolveAction('?/add', { domains: value }, '/apps/web/domains')).toEqual({
				path: '/api/apps/web/domains/add',
				method: 'POST',
				body: { domains: [...domains] }
			});
		}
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
