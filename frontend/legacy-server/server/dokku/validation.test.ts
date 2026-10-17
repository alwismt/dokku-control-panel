import { describe, expect, it } from 'vitest';
import {
	appNameSchema,
	domainSchema,
	envKeySchema,
	envSetSchema,
	isValidAppName,
	scaleMapSchema,
	servicePluginSchema
} from './validation.ts';

describe('app name validation', () => {
	it.each(['app', 'my-app', 'a1', '1app', 'web-frontend-2', 'a'.repeat(63)])(
		'accepts %s',
		(name) => {
			expect(appNameSchema.safeParse(name).success).toBe(true);
		}
	);

	it.each([
		['empty', ''],
		['uppercase', 'MyApp'],
		['leading hyphen (option injection)', '-app'],
		['--force', '--force'],
		['trailing hyphen', 'app-'],
		['underscore', 'my_app'],
		['space', 'my app'],
		['dot', 'my.app'],
		['slash / traversal', '../etc/passwd'],
		['semicolon', 'app;rm -rf /'],
		['command substitution', 'app$(id)'],
		['backtick', 'app`id`'],
		['newline', 'app\nother'],
		['NUL', 'app\0'],
		['unicode', 'äpp'],
		['too long', 'a'.repeat(64)]
	])('rejects %s', (_label, name) => {
		expect(appNameSchema.safeParse(name).success).toBe(false);
		expect(isValidAppName(name)).toBe(false);
	});

	it('rejects non-strings', () => {
		for (const value of [undefined, null, 1, {}, [], ['a']]) {
			expect(isValidAppName(value)).toBe(false);
		}
	});
});

describe('domain validation', () => {
	it('normalises case and whitespace', () => {
		expect(domainSchema.parse('  App.Example.COM ')).toBe('app.example.com');
	});
	it.each(['example.com', 'a.b.example.co.uk', '*.example.com', 'xn--bcher-kva.example'])(
		'accepts %s',
		(d) => {
			expect(domainSchema.safeParse(d).success).toBe(true);
		}
	);
	it.each([
		'localhost',
		'-evil.com',
		'a..b.com',
		'example.com/path',
		'exa mple.com',
		'192.168.1.1',
		'a.com;id',
		'*',
		'example.com.'
	])('rejects %s', (d) => {
		expect(domainSchema.safeParse(d).success).toBe(false);
	});
});

describe('scale map validation', () => {
	it('accepts valid maps', () => {
		expect(scaleMapSchema.safeParse({ web: 2, worker: 0 }).success).toBe(true);
	});
	it.each([
		['empty', {}],
		['negative', { web: -1 }],
		['fraction', { web: 1.5 }],
		['too large', { web: 1000 }],
		['string count', { web: '2' }],
		['bad process name', { '--skip-deploy': 1 }],
		['uppercase process', { Web: 1 }]
	])('rejects %s', (_label, value) => {
		expect(scaleMapSchema.safeParse(value).success).toBe(false);
	});
});

describe('env validation', () => {
	it('rejects reserved and malformed keys', () => {
		expect(envKeySchema.safeParse('DATABASE_URL').success).toBe(true);
		for (const key of ['DOKKU_PROXY_PORT', 'dokku_x', '1BAD', 'A-B', '--no-restart', 'A B', '']) {
			expect(envKeySchema.safeParse(key).success).toBe(false);
		}
	});
	it('rejects NUL bytes and oversized values, never echoing the value', () => {
		const nul = envSetSchema.safeParse({ SECRET: 'abc\0def' });
		expect(nul.success).toBe(false);
		expect(envSetSchema.safeParse({ BIG: 'x'.repeat(20_000) }).success).toBe(false);
		if (!nul.success) expect(JSON.stringify(nul.error.issues)).not.toContain('abc');
	});
});

describe('service plugins', () => {
	it('only allows known datastore plugins', () => {
		for (const p of ['postgres', 'redis', 'mysql', 'mariadb'])
			expect(servicePluginSchema.safeParse(p).success).toBe(true);
		for (const p of ['mongo', 'letsencrypt', 'postgres:list', 'apps', ''])
			expect(servicePluginSchema.safeParse(p).success).toBe(false);
	});
});
