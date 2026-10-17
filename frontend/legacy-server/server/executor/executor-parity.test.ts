import { describe, expect, it } from 'vitest';
// The privileged executor is a separate package with its own allowlist and validators. This test
// guards against the two implementations drifting apart.
import {
	OPERATIONS as EXECUTOR_OPS,
	prepareOperation as executorPrepare
} from '../../../../executor/src/operations/index.ts';
import { buildArgv } from './operations.ts';
import { OPERATION_NAMES } from './validation.ts';

const app = { app: 'my-app' };
const svc = { plugin: 'redis', name: 'cache' };
const samples: Record<string, unknown> = {
	version: {},
	report: {},
	'plugin.list': {},
	'plugin.install': { plugin: 'postgres' },
	'apps.list': {},
	'apps.exists': app,
	'apps.create': app,
	'apps.destroy': app,
	'ps.report': {},
	'ps.scale.show': app,
	'ps.scale.set': { app: 'my-app', scale: { web: 2, worker: 0 } },
	'ps.restart': { app: 'my-app', process: 'web' },
	'ps.stop': app,
	'ps.start': app,
	'ps.rebuild': app,
	'config.show': app,
	'config.get': { app: 'my-app', key: 'FOO' },
	'config.set': { app: 'my-app', vars: { A: '1', B: 'x y' }, restart: false },
	'config.unset': { app: 'my-app', keys: ['A', 'B'] },
	'domains.report': app,
	'domains.add': { app: 'my-app', domains: ['a.example.com', '*.b.example.com'] },
	'domains.remove': { app: 'my-app', domains: ['a.example.com'] },
	'domains.set': { app: 'my-app', domains: ['a.example.com'] },
	'logs.tail': { app: 'my-app', lines: 25, process: 'web' },
	'logs.follow': { app: 'my-app', lines: 5 },
	'service.list': { plugin: 'postgres' },
	'service.create': svc,
	'service.destroy': svc,
	'service.info': svc,
	'service.logs': { ...svc, lines: 50 },
	'service.link': { ...svc, app: 'my-app' },
	'service.unlink': { ...svc, app: 'my-app' },
	'certs.report': app,
	'letsencrypt.list': {},
	'letsencrypt.enable': app,
	'letsencrypt.disable': app,
	'nginx.show-config': app,
	'docker.version': {},
	'docker.ps': {},
	'docker.inspect': { container: 'abc123def456' },
	'docker.stats': { container: 'nginx-mailcow' },
	'docker.logs.tail': { container: 'nginx-mailcow', lines: 50 },
	'docker.logs.follow': { container: 'nginx-mailcow', lines: 25 },
	'host.ss': {}
};

describe('web allowlist <-> executor allowlist parity', () => {
	it('define exactly the same operations', () => {
		expect([...OPERATION_NAMES].sort()).toEqual(Object.keys(EXECUTOR_OPS).sort());
		expect(Object.keys(samples).sort()).toEqual([...OPERATION_NAMES].sort());
	});

	it.each(Object.keys(samples))('%s builds identical argv on both sides', (op) => {
		const web = buildArgv(op as never, samples[op]);
		const exec = executorPrepare(op, samples[op]).argv;
		expect(exec).toEqual(web);
	});

	it('agree on mode, mutability and binary', () => {
		// Imported lazily to keep the comparison next to the data it compares.
		return import('./operations.ts').then(({ OPERATIONS }) => {
			for (const op of OPERATION_NAMES) {
				expect(EXECUTOR_OPS[op].mode, op).toBe(OPERATIONS[op].mode);
				expect(EXECUTOR_OPS[op].mutating, op).toBe(OPERATIONS[op].mutating);
				expect(EXECUTOR_OPS[op].timeoutMs, op).toBe(OPERATIONS[op].timeoutMs);
				expect(EXECUTOR_OPS[op].binary ?? 'dokku', op).toBe(OPERATIONS[op].binary ?? 'dokku');
			}
		});
	});

	it('reject the same hostile inputs', () => {
		const hostile: Array<[string, unknown]> = [
			['apps.destroy', { app: '--force' }],
			['apps.create', { app: 'UPPER' }],
			['config.set', { app: 'a', vars: { DOKKU_X: '1' } }],
			['config.set', { app: 'a', vars: { 'bad key': '1' } }],
			['domains.add', { app: 'a', domains: ['-x.com'] }],
			['ps.scale.set', { app: 'a', scale: { web: -1 } }],
			['service.list', { plugin: 'evil' }],
			['logs.tail', { app: 'a', lines: 0 }],
			['service.logs', { plugin: 'redis', name: 'x', lines: 0 }],
			['service.logs', { plugin: 'redis', name: 'x', follow: true }],
			['ps.rebuild', { app: '--force' }],
			['apps.exists', { app: 'a', extra: true }]
		];
		for (const [op, args] of hostile) {
			expect(() => buildArgv(op as never, args), `web ${op}`).toThrow();
			expect(() => executorPrepare(op, args), `executor ${op}`).toThrow();
		}
	});
});
