import { describe, expect, it } from 'vitest';
import { assertSafeArgv, buildArgv, buildOperation, OPERATIONS } from './operations.ts';
import { OPERATION_NAMES, UnknownOperationError, validateOperationArgs } from './validation.ts';
import { ValidationError } from '$lib/server/dokku/validation.ts';

describe('argv construction (Dokku 0.38.31 syntax)', () => {
	it.each([
		['version', {}, ['version']],
		['apps.list', {}, ['apps:list']],
		['apps.exists', { app: 'my-app' }, ['apps:exists', 'my-app']],
		['apps.create', { app: 'my-app' }, ['apps:create', 'my-app']],
		['apps.destroy', { app: 'my-app' }, ['apps:destroy', 'my-app', '--force']],
		['ps.report', {}, ['ps:report']],
		['ps.report', { app: 'my-app' }, ['ps:report', 'my-app']],
		['ps.scale.show', { app: 'my-app' }, ['ps:scale', 'my-app']],
		[
			'ps.scale.set',
			{ app: 'my-app', scale: { web: 2, worker: 1 } },
			['ps:scale', 'my-app', 'web=2', 'worker=1']
		],
		['ps.restart', { app: 'my-app' }, ['ps:restart', 'my-app']],
		['ps.restart', { app: 'my-app', process: 'web' }, ['ps:restart', 'my-app', 'web']],
		['ps.stop', { app: 'my-app' }, ['ps:stop', 'my-app']],
		['ps.start', { app: 'my-app' }, ['ps:start', 'my-app']],
		['config.show', { app: 'my-app' }, ['config:show', 'my-app']],
		['config.get', { app: 'my-app', key: 'FOO' }, ['config:get', 'my-app', 'FOO']],
		[
			'config.set',
			{ app: 'my-app', vars: { A: '1', B: 'two words' } },
			['config:set', 'my-app', 'A=1', 'B=two words']
		],
		[
			'config.set',
			{ app: 'my-app', vars: { A: '1' }, restart: false },
			['config:set', '--no-restart', 'my-app', 'A=1']
		],
		['config.unset', { app: 'my-app', keys: ['A', 'B'] }, ['config:unset', 'my-app', 'A', 'B']],
		[
			'config.unset',
			{ app: 'my-app', keys: ['A'], restart: false },
			['config:unset', '--no-restart', 'my-app', 'A']
		],
		['domains.report', { app: 'my-app' }, ['domains:report', 'my-app']],
		[
			'domains.add',
			{ app: 'my-app', domains: ['a.example.com', 'b.example.com'] },
			['domains:add', 'my-app', 'a.example.com', 'b.example.com']
		],
		[
			'domains.remove',
			{ app: 'my-app', domains: ['a.example.com'] },
			['domains:remove', 'my-app', 'a.example.com']
		],
		[
			'domains.set',
			{ app: 'my-app', domains: ['a.example.com'] },
			['domains:set', 'my-app', 'a.example.com']
		],
		['logs.tail', { app: 'my-app' }, ['logs', 'my-app', '-n', '100']],
		[
			'logs.tail',
			{ app: 'my-app', lines: 50, process: 'web' },
			['logs', 'my-app', '-n', '50', '-p', 'web']
		],
		['logs.follow', { app: 'my-app', lines: 10 }, ['logs', 'my-app', '-t', '-n', '10']],
		['plugin.list', {}, ['plugin:list']],
		[
			'plugin.install',
			{ plugin: 'postgres' },
			['plugin:install', 'https://github.com/dokku/dokku-postgres.git', 'postgres']
		],
		[
			'plugin.install',
			{ plugin: 'redis' },
			['plugin:install', 'https://github.com/dokku/dokku-redis.git', 'redis']
		],
		['report', {}, ['report']],
		['ps.rebuild', { app: 'my-app' }, ['ps:rebuild', 'my-app']],
		['service.list', { plugin: 'postgres' }, ['postgres:list']],
		[
			'service.logs',
			{ plugin: 'postgres', name: 'db', lines: 25 },
			['postgres:logs', 'db', '-n', '25']
		],
		['service.logs', { plugin: 'redis', name: 'cache' }, ['redis:logs', 'cache', '-n', '100']],
		['service.create', { plugin: 'redis', name: 'cache' }, ['redis:create', 'cache']],
		['service.destroy', { plugin: 'mysql', name: 'db' }, ['mysql:destroy', 'db', '--force']],
		['service.info', { plugin: 'mariadb', name: 'db' }, ['mariadb:info', 'db']],
		[
			'service.link',
			{ plugin: 'postgres', name: 'db', app: 'my-app' },
			['postgres:link', 'db', 'my-app']
		],
		[
			'service.unlink',
			{ plugin: 'postgres', name: 'db', app: 'my-app' },
			['postgres:unlink', 'db', 'my-app']
		],
		['certs.report', { app: 'my-app' }, ['certs:report', 'my-app']],
		['letsencrypt.list', {}, ['letsencrypt:list']],
		['letsencrypt.enable', { app: 'my-app' }, ['letsencrypt:enable', 'my-app']],
		['letsencrypt.disable', { app: 'my-app' }, ['letsencrypt:disable', 'my-app']],
		['nginx.show-config', { app: 'my-app' }, ['nginx:show-config', 'my-app']],
		['docker.version', {}, ['version', '--format', '{{json .}}']],
		['docker.ps', {}, ['ps', '-a', '--no-trunc', '--format', '{{json .}}']],
		['docker.inspect', { container: 'abc123' }, ['inspect', 'abc123']],
		[
			'docker.stats',
			{ container: 'web' },
			['stats', '--no-stream', '--format', '{{json .}}', 'web']
		],
		['docker.stats', {}, ['stats', '--no-stream', '--format', '{{json .}}']],
		['docker.logs.tail', { container: 'web', lines: 50 }, ['logs', '--tail', '50', 'web']],
		[
			'docker.logs.follow',
			{ container: 'web', lines: 10 },
			['logs', '-f', '--tail', '10', 'web']
		],
		['host.ss', {}, ['-tlnp']]
	] as const)('%s %j', (op, args, expected) => {
		expect(buildArgv(op, args)).toEqual(expected);
	});

	it('web allowlist table and validation schemas stay in sync', () => {
		// Every operation must have BOTH a spec (argv builder) and a parameter schema.
		expect(OPERATION_NAMES.slice().sort()).toEqual(Object.keys(OPERATIONS).sort());
		expect(new Set(OPERATION_NAMES).size).toBe(OPERATION_NAMES.length);
	});
});

describe('injection resistance', () => {
	const hostile = [
		'--force',
		'-t',
		'app; rm -rf /',
		'app && id',
		'app | cat /etc/passwd',
		'app$(id)',
		'app`id`',
		'app\nconfig:set',
		'../../etc',
		"app'; --",
		'app\0',
		' app',
		'APP'
	];

	it.each(hostile)('app name %j is rejected by every app-taking operation', (app) => {
		for (const op of [
			'apps.exists',
			'apps.create',
			'apps.destroy',
			'ps.stop',
			'ps.start',
			'config.show',
			'letsencrypt.enable'
		] as const) {
			expect(() => buildArgv(op, { app })).toThrow(ValidationError);
		}
	});

	it('keeps hostile config VALUES as a single argv element', () => {
		const value = '$(reboot); `id` && echo "x" | tee /tmp/pwn\n--force';
		const argv = buildArgv('config.set', { app: 'my-app', vars: { EVIL: value } });
		expect(argv).toEqual(['config:set', 'my-app', `EVIL=${value}`]);
		expect(argv).toHaveLength(3);
	});

	it('rejects flag-like config keys, process types, domains and plugins', () => {
		expect(() => buildArgv('config.set', { app: 'a', vars: { '--no-restart': 'x' } })).toThrow(
			ValidationError
		);
		expect(() =>
			buildArgv('config.set', { app: 'a', vars: { DOKKU_DOCKERFILE_PORTS: 'x' } })
		).toThrow(ValidationError);
		expect(() => buildArgv('ps.restart', { app: 'a', process: '--all' })).toThrow(ValidationError);
		expect(() => buildArgv('ps.scale.set', { app: 'a', scale: { '--skip-deploy': 1 } })).toThrow(
			ValidationError
		);
		expect(() => buildArgv('domains.add', { app: 'a', domains: ['--global'] })).toThrow(
			ValidationError
		);
		expect(() => buildArgv('service.list', { plugin: 'postgres:list; id' })).toThrow(
			ValidationError
		);
		expect(() => buildArgv('service.list', { plugin: '../bin/sh' })).toThrow(ValidationError);
	});

	it('rejects unknown operations and unknown arguments', () => {
		for (const op of [
			'run',
			'enter',
			'plugin.update',
			'plugin.uninstall',
			'docker-options.add',
			'ssh-keys.add',
			'__proto__',
			'constructor',
			''
		]) {
			expect(() => validateOperationArgs(op as never, {})).toThrow(UnknownOperationError);
		}
		expect(() => buildArgv('apps.exists', { app: 'a', command: 'id' })).toThrow(ValidationError);
		expect(() => buildArgv('version', { anything: 1 })).toThrow(ValidationError);
	});

	it('plugin.install only accepts official datastore plugins and hardcodes the URL', () => {
		expect(() => buildArgv('plugin.install', { plugin: 'nginx' })).toThrow(ValidationError);
		expect(() =>
			buildArgv('plugin.install', {
				plugin: 'postgres',
				url: 'https://evil.example/pwn.git'
			})
		).toThrow(ValidationError);
		expect(buildArgv('plugin.install', { plugin: 'mysql' })).toEqual([
			'plugin:install',
			'https://github.com/dokku/dokku-mysql.git',
			'mysql'
		]);
	});

	it('assertSafeArgv guards against malformed argv', () => {
		expect(() => assertSafeArgv([])).toThrow();
		expect(() => assertSafeArgv(['apps:list; id'])).toThrow();
		expect(() => assertSafeArgv(['-x'])).toThrow();
		expect(() => assertSafeArgv(['apps:exists', ''])).toThrow();
		expect(() => assertSafeArgv(['apps:exists', 'a\0b'])).toThrow();
		expect(() => assertSafeArgv(['apps:exists', 'my-app'])).not.toThrow();
		expect(() => assertSafeArgv(['-tlnp'], 'ss')).not.toThrow();
		expect(() => assertSafeArgv(['-tlnp'], 'dokku')).toThrow();
		expect(() => assertSafeArgv(['ps'], 'docker')).not.toThrow();
		expect(() => assertSafeArgv(['rm'], 'docker')).toThrow();
		expect(() => assertSafeArgv(['inspect', '--force'], 'docker')).not.toThrow(); // argv shape only
	});

	it('rejects hostile docker container refs', () => {
		expect(() => buildArgv('docker.inspect', { container: '--force' })).toThrow(ValidationError);
		expect(() => buildArgv('docker.logs.tail', { container: '-f' })).toThrow(ValidationError);
		expect(() => buildArgv('docker.inspect', { container: 'ok_name.1' })).not.toThrow();
	});
});

describe('audit descriptions never include secret values', () => {
	it('config.set describes keys only', () => {
		const { spec, args } = buildOperation('config.set', {
			app: 'my-app',
			vars: { API_KEY: 'hunter2-super-secret' }
		});
		const described = JSON.stringify(spec.describe(args));
		expect(described).toContain('API_KEY');
		expect(described).not.toContain('hunter2');
	});
});

describe('operation metadata', () => {
	it('marks mutating operations and bounds every run', () => {
		for (const [name, spec] of Object.entries(OPERATIONS)) {
			expect(spec.timeoutMs, name).toBeGreaterThan(0);
			expect(spec.timeoutMs, name).toBeLessThanOrEqual(15 * 60_000);
			if (spec.mode === 'unary') expect(spec.maxBuffer, name).toBeGreaterThan(0);
		}
		expect(OPERATIONS['apps.destroy'].mutating).toBe(true);
		expect(OPERATIONS['apps.list'].mutating).toBe(false);
		expect(OPERATIONS['logs.follow'].mode).toBe('stream');
	});
});
