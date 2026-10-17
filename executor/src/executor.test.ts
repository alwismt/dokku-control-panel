import assert from 'node:assert/strict';
import { createConnection } from 'node:net';
import { mkdtempSync, rmSync, statSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, before, describe, test } from 'node:test';
import type { AuditEntry } from './audit/index.ts';
import { OPERATIONS, prepareOperation } from './operations/index.ts';
import { loadConfig, startServer } from './server.ts';
import type { ExecutorHandle } from './server.ts';
import { ValidationError } from './validators/index.ts';

describe('allowlist & validation', () => {
	test('unknown operations are rejected', () => {
		for (const op of [
			'rm',
			'run',
			'enter',
			'docker.rm',
			'docker.exec',
			'shell',
			'__proto__',
			'constructor',
			'toString',
			''
		]) {
			assert.throws(() => prepareOperation(op, {}), /operation not allowed/);
		}
		assert.throws(() => prepareOperation(undefined, {}), /operation not allowed/);
	});

	test('argv is built as arrays; metacharacters never reach a shell string', () => {
		const { argv } = prepareOperation('config.set', {
			app: 'my-app',
			vars: { FOO: 'a; rm -rf / $(id) `id` && x' }
		});
		assert.deepEqual(argv, ['config:set', 'my-app', 'FOO=a; rm -rf / $(id) `id` && x']);
	});

	test('option injection and metacharacters in identifiers are rejected', () => {
		const bad = [
			'--force',
			'-t',
			'-app',
			'app;ls',
			'app name',
			'App',
			'app$(id)',
			'a/b',
			'../x',
			'',
			'a'.repeat(64),
			'app-'
		];
		for (const app of bad) {
			assert.throws(
				() => prepareOperation('apps.destroy', { app }),
				ValidationError,
				`should reject ${JSON.stringify(app)}`
			);
		}
	});

	test('unknown / extra fields are rejected', () => {
		assert.throws(() => prepareOperation('apps.exists', { app: 'x', extra: 1 }), ValidationError);
		assert.throws(() => prepareOperation('version', { app: 'x' }), ValidationError);
	});

	test('reserved DOKKU_ variables and bad keys are rejected', () => {
		assert.throws(
			() => prepareOperation('config.set', { app: 'x', vars: { DOKKU_FOO: '1' } }),
			ValidationError
		);
		assert.throws(
			() => prepareOperation('config.set', { app: 'x', vars: { '--x': '1' } }),
			ValidationError
		);
		assert.throws(
			() => prepareOperation('config.unset', { app: 'x', keys: ['A B'] }),
			ValidationError
		);
	});

	test('every operation builds a safe argv for representative input', () => {
		const app = { app: 'x' };
		const svc = { plugin: 'redis', name: 'cache' };
		const sample: Record<string, unknown> = {
			version: {},
			report: {},
			'plugin.list': {},
			'apps.list': {},
			'apps.exists': app,
			'apps.create': app,
			'apps.destroy': app,
			'ps.report': {},
			'ps.scale.show': app,
			'ps.scale.set': { app: 'x', scale: { web: 1 } },
			'ps.restart': app,
			'ps.stop': app,
			'ps.start': app,
			'ps.rebuild': app,
			'config.show': app,
			'config.get': { app: 'x', key: 'K' },
			'config.set': { app: 'x', vars: { K: 'v' } },
			'config.unset': { app: 'x', keys: ['K'] },
			'domains.report': {},
			'domains.add': { app: 'x', domains: ['a.example.com'] },
			'domains.remove': { app: 'x', domains: ['a.example.com'] },
			'domains.set': { app: 'x', domains: ['a.example.com'] },
			'logs.tail': app,
			'logs.follow': app,
			'service.list': { plugin: 'redis' },
			'service.create': svc,
			'service.destroy': svc,
			'service.info': svc,
			'service.logs': svc,
			'service.link': { ...svc, app: 'x' },
			'service.unlink': { ...svc, app: 'x' },
			'certs.report': {},
			'letsencrypt.list': {},
			'letsencrypt.enable': app,
			'letsencrypt.disable': app,
			'plugin.install': { plugin: 'postgres' },
			'nginx.show-config': app,
			'docker.version': {},
			'docker.ps': {},
			'docker.inspect': { container: 'abc123def456' },
			'docker.stats': {},
			'docker.logs.tail': { container: 'abc123def456', lines: 50 },
			'docker.logs.follow': { container: 'abc123def456', lines: 10 },
			'host.ss': {}
		};
		assert.deepEqual(
			Object.keys(sample).sort(),
			Object.keys(OPERATIONS).sort(),
			'sample must cover every operation'
		);
		for (const name of Object.keys(OPERATIONS)) {
			const { argv } = prepareOperation(name, sample[name]);
			assert.ok(
				argv.every((a) => typeof a === 'string' && a.length > 0),
				name
			);
		}
	});

	test('plugins outside the datastore allowlist are rejected', () => {
		assert.throws(() => prepareOperation('service.list', { plugin: 'rm' }), ValidationError);
		assert.throws(
			() => prepareOperation('service.list', { plugin: 'postgres:list; id' }),
			ValidationError
		);
	});
});

describe('socket server', () => {
	let dir: string;
	let handle: ExecutorHandle;
	let socketPath: string;
	const audit: AuditEntry[] = [];

	// `/bin/echo` stands in for dokku: it prints its argv, proving what would have been executed.
	before(async () => {
		dir = mkdtempSync(join(tmpdir(), 'dokku-panel-executor-'));
		socketPath = join(dir, 'executor.sock');
		const config = {
			...loadConfig({
				EXECUTOR_SOCKET: socketPath,
				DOKKU_BIN: '/bin/echo',
				EXECUTOR_AUDIT_LOG: '-'
			})
		};
		handle = await startServer(config, { audit: { write: (e) => void audit.push(e) } });
	});
	after(async () => {
		await handle.close();
		rmSync(dir, { recursive: true, force: true });
	});

	function call(
		request: unknown
	): Promise<{ type: string; code?: string; result: { ok: boolean; stdout: string } }> {
		return new Promise((resolve, reject) => {
			const socket = createConnection({ path: socketPath });
			let data = '';
			socket.setEncoding('utf8');
			socket.on('data', (c: string) => (data += c));
			socket.on('error', reject);
			socket.on('close', () => resolve(JSON.parse(data.split('\n')[0])));
			socket.on('connect', () => socket.write(JSON.stringify(request) + '\n'));
		});
	}

	test('socket is not accessible to "other"', () => {
		assert.equal(statSync(socketPath).mode & 0o007, 0);
	});

	test('runs an allowlisted op', async () => {
		const res = await call({ requestId: 'r1', op: 'apps.exists', args: { app: 'my-app' } });
		assert.equal(res.type, 'result');
		assert.equal(res.result.ok, true);
		assert.equal(res.result.stdout.trim(), 'apps:exists my-app');
	});

	test('rejects non-allowlisted op and invalid args', async () => {
		const a = await call({ op: 'run', args: { app: 'x', command: 'id' } });
		assert.equal(a.type, 'error');
		assert.equal(a.code, 'NOT_ALLOWED');
		const b = await call({ op: 'apps.destroy', args: { app: '--force' } });
		assert.equal(b.code, 'VALIDATION');
	});

	test('malformed JSON is rejected', async () => {
		const res = await call('not-json-but-stringified');
		assert.equal(res.type, 'error');
	});

	test('audit log never contains config values', async () => {
		const secret = 'S3CR3T-VALUE-123';
		await call({
			requestId: 'r-secret',
			op: 'config.set',
			args: { app: 'my-app', vars: { API_KEY: secret } },
			actor: 'admin@example.com'
		});
		const entry = audit.find((e) => e.requestId === 'r-secret');
		assert.ok(entry);
		assert.deepEqual(entry.params, { app: 'my-app', keys: ['API_KEY'], restart: true });
		assert.ok(!JSON.stringify(audit).includes(secret));
	});
});
