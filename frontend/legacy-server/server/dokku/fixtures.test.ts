import { describe, expect, it } from 'vitest';
import { buildOperation } from '$lib/server/executor/operations.ts';
import type { OperationName } from '$lib/server/executor/validation.ts';
import {
	createFixtureExecutor,
	FixturesDisabledError,
	isFixtureModeAllowed,
	type FixtureExecutor
} from './fixtures.ts';
import {
	parseConfigKeys,
	parseLetsEncryptList,
	parseNameList,
	parsePluginList,
	parseReport,
	parseScale,
	parseVersion
} from './parse.ts';
import { parseServiceInfo } from './services.ts';

describe('fixture gating', () => {
	it('is enabled only for USE_FIXTURES === true outside production', () => {
		expect(isFixtureModeAllowed({ useFixtures: true, nodeEnv: 'development' })).toBe(true);
		expect(isFixtureModeAllowed({ useFixtures: true, nodeEnv: 'test' })).toBe(true);
		expect(isFixtureModeAllowed({ useFixtures: true, nodeEnv: undefined })).toBe(true);
	});

	it('is NEVER enabled in production, even with USE_FIXTURES=true', () => {
		expect(isFixtureModeAllowed({ useFixtures: true, nodeEnv: 'production' })).toBe(false);
		expect(() => createFixtureExecutor({ useFixtures: true, nodeEnv: 'production' })).toThrow(
			FixturesDisabledError
		);
	});

	it('requires the strict boolean true (truthy strings do not count)', () => {
		for (const useFixtures of [false, undefined, null, 'true', 'TRUE', 1, '1', 'yes', {}, []]) {
			expect(isFixtureModeAllowed({ useFixtures, nodeEnv: 'development' })).toBe(false);
			expect(() => createFixtureExecutor({ useFixtures, nodeEnv: 'development' })).toThrow(
				FixturesDisabledError
			);
		}
	});
});

describe('fixture executor (output parses with the real parsers)', () => {
	const make = (): FixtureExecutor => createFixtureExecutor({ useFixtures: true, nodeEnv: 'test' });
	const run = (fx: FixtureExecutor, op: OperationName, input: unknown = {}) => {
		const { args } = buildOperation(op, input);
		return fx.run(op, args as Record<string, unknown>);
	};

	it('lists apps and reports', () => {
		const fx = make();
		const apps = parseNameList(run(fx, 'apps.list').stdout);
		expect(apps).toContain('web-frontend');
		expect(apps).not.toContain('My');

		const ps = parseReport(run(fx, 'ps.report').stdout);
		expect(ps.get('web-frontend')?.['running']).toBe('true');
		expect(ps.get('fresh-app')?.['deployed']).toBe('false');

		const domains = parseReport(run(fx, 'domains.report', { app: 'web-frontend' }).stdout);
		expect(domains.get('web-frontend')?.['domains app vhosts']).toBe(
			'app.example.com www.example.com'
		);
	});

	it('is stateful: create, scale, domains and destroy', async () => {
		const fx = make();
		const streamOp = (op: OperationName, input: unknown) =>
			new Promise<number | null>((resolve) => {
				const { args } = buildOperation(op, input);
				fx.stream(op, args as Record<string, unknown>, {
					onData: () => {},
					onEnd: (info) => resolve(info.exitCode)
				});
			});

		expect(await streamOp('apps.create', { app: 'new-app' })).toBe(0);
		expect(await streamOp('apps.create', { app: 'new-app' })).not.toBe(0);
		expect(parseNameList(run(fx, 'apps.list').stdout)).toContain('new-app');

		expect(run(fx, 'ps.scale.set', { app: 'new-app', scale: { web: 3 } }).ok).toBe(true);
		expect(parseScale(`${run(fx, 'ps.scale.show', { app: 'new-app' }).stdout}`)).toEqual([
			{ type: 'web', quantity: 3 }
		]);

		run(fx, 'domains.add', { app: 'new-app', domains: ['n.example.com'] });
		const d = parseReport(run(fx, 'domains.report', { app: 'new-app' }).stdout).get('new-app');
		expect(d?.['domains app vhosts']).toBe('n.example.com');

		expect(await streamOp('apps.destroy', { app: 'new-app' })).toBe(0);
		expect(run(fx, 'apps.exists', { app: 'new-app' }).ok).toBe(false);
	});

	it('config:show output yields names only', () => {
		const fx = make();
		const out = run(fx, 'config.show', { app: 'api-service' }).stdout;
		expect(out).toContain('fixture-token'); // raw fixture output has values...
		const keys = parseConfigKeys(out);
		expect(keys).toEqual(['API_TOKEN', 'LOG_LEVEL']); // ...parsed result has none
		expect(JSON.stringify(keys)).not.toContain('fixture-token');
	});

	it('plugins, version, letsencrypt and service info', () => {
		const fx = make();
		expect(parseVersion(run(fx, 'version').stdout)).toBe('0.38.31');
		const plugins = parsePluginList(run(fx, 'plugin.list').stdout);
		expect(plugins.find((p) => p.name === 'postgres')?.enabled).toBe(true);
		expect(plugins.find((p) => p.name === 'mysql')).toBeUndefined();

		const le = parseLetsEncryptList(run(fx, 'letsencrypt.list').stdout);
		expect(le.map((e) => e.app)).toContain('web-frontend');
		expect(le.map((e) => e.app)).not.toContain('mailcow');

		const info = parseServiceInfo(
			'postgres',
			'main-db',
			run(fx, 'service.info', { plugin: 'postgres', name: 'main-db' }).stdout
		);
		expect(info.links).toEqual(['web-frontend']);
		expect(info.status).toBe('running');
		expect(JSON.stringify(info)).not.toContain('fixture-pass'); // DSN credentials never surface
	});

	it('exposes docker / nginx / ss discovery fixtures for mailcow', () => {
		const fx = make();
		expect(run(fx, 'docker.version').ok).toBe(true);
		const ps = run(fx, 'docker.ps');
		expect(ps.ok).toBe(true);
		expect(ps.stdout).toContain('nginx-mailcow');
		expect(ps.stdout).not.toContain('should-never-leak');

		const nginx = run(fx, 'nginx.show-config', { app: 'mailcow' });
		expect(nginx.ok).toBe(true);
		expect(nginx.stdout).toContain('127.0.0.1:5000');
		expect(nginx.stdout).toContain('mail.example.com');

		const ss = run(fx, 'host.ss');
		expect(ss.ok).toBe(true);
		expect(ss.stdout).toContain(':5000');

		const inspect = run(fx, 'docker.inspect', { container: 'nginx-mailcow' });
		expect(inspect.ok).toBe(true);
		// Env secrets are present in raw docker inspect fixture output; the discovery
		// service strips them before returning to the UI.
		expect(inspect.stdout).toContain('mailcowdockerized');
	});

	it('plugin.install enables a missing datastore plugin via stream', async () => {
		const fx = make();
		expect(run(fx, 'service.list', { plugin: 'mysql' }).ok).toBe(false);
		const { args } = buildOperation('plugin.install', { plugin: 'mysql' });
		const chunks: string[] = [];
		await new Promise<void>((resolve, reject) => {
			fx.stream('plugin.install', args as Record<string, unknown>, {
				onData: ({ data }) => chunks.push(data),
				onEnd: (info) => {
					if (info.exitCode === 0) resolve();
					else reject(new Error(`install failed: ${info.reason}`));
				}
			});
		});
		expect(chunks.join('')).toContain('Installing mysql');
		const plugins = parsePluginList(run(fx, 'plugin.list').stdout);
		expect(plugins.find((p) => p.name === 'mysql')?.enabled).toBe(true);
		expect(run(fx, 'service.list', { plugin: 'mysql' }).ok).toBe(true);
		expect(run(fx, 'service.create', { plugin: 'mysql', name: 'app-db' }).ok).toBe(true);
	});

	it('missing plugin behaves like real dokku (command not found)', () => {
		const fx = make();
		const result = run(fx, 'service.list', { plugin: 'mysql' });
		expect(result.ok).toBe(false);
	});

	it('rebuilds deployed apps and refuses undeployed or unknown ones', () => {
		const fx = make();
		expect(run(fx, 'ps.rebuild', { app: 'staging-site' }).ok).toBe(true);
		expect(parseReport(run(fx, 'ps.report', { app: 'staging-site' }).stdout).get('staging-site')?.[
			'deployed'
		]).toBe('true');
		expect(run(fx, 'ps.rebuild', { app: 'fresh-app' }).ok).toBe(false);
		expect(run(fx, 'ps.rebuild', { app: 'nope' }).ok).toBe(false);
	});

	it('returns bounded service logs', () => {
		const fx = make();
		const ok = run(fx, 'service.logs', { plugin: 'postgres', name: 'main-db', lines: 10 });
		expect(ok.ok).toBe(true);
		expect(ok.stdout.trim().split('\n')).toHaveLength(10);
		expect(run(fx, 'service.logs', { plugin: 'postgres', name: 'missing' }).ok).toBe(false);
		expect(run(fx, 'service.logs', { plugin: 'mysql', name: 'x' }).ok).toBe(false);
	});

	it('streams logs and stops on close', async () => {
		const fx = make();
		const lines: string[] = [];
		const { args } = buildOperation('logs.follow', { app: 'web-frontend', lines: 3 });
		let ends = 0;
		const handle = fx.stream('logs.follow', args as Record<string, unknown>, {
			onData: ({ data }) => lines.push(data),
			onEnd: () => void (ends += 1)
		});
		await new Promise((r) => setTimeout(r, 20));
		handle.close();
		handle.close();
		expect(lines.length).toBeGreaterThan(0);
		expect(ends).toBe(1);
	});
});
