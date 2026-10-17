import { describe, expect, it } from 'vitest';
import { RateLimiter } from './rate-limit.ts';
import {
	redactSecretsInText,
	safeErrorMessage,
	sanitizeMetadata,
	serializeMetadata
} from './redact.ts';
import { StreamLimiter } from '$lib/server/services/log-streams.ts';
import { cpuUsagePercent, parseDf, parseMeminfo } from '$lib/server/services/monitoring.ts';

describe('RateLimiter', () => {
	it('blocks after max failures and recovers after the block expires', () => {
		let now = 0;
		const rl = new RateLimiter({ max: 3, windowMs: 1000, blockMs: 5000, now: () => now });
		expect(rl.check('k').allowed).toBe(true);
		rl.recordFailure('k');
		rl.recordFailure('k');
		expect(rl.check('k').allowed).toBe(true);
		const blocked = rl.recordFailure('k');
		expect(blocked.allowed).toBe(false);
		expect(blocked.retryAfterSeconds).toBe(5);
		now = 4999;
		expect(rl.check('k').allowed).toBe(false);
		now = 5001;
		expect(rl.check('k').allowed).toBe(true);
	});

	it('resets on success, isolates keys and bounds memory', () => {
		const rl = new RateLimiter({ max: 2, windowMs: 1000, maxKeys: 3 });
		rl.recordFailure('a');
		rl.recordFailure('a');
		expect(rl.check('a').allowed).toBe(false);
		expect(rl.check('b').allowed).toBe(true);
		rl.reset('a');
		expect(rl.check('a').allowed).toBe(true);
		for (const k of ['1', '2', '3', '4', '5']) rl.recordFailure(k);
		expect(rl.size).toBeLessThanOrEqual(3);
	});

	it('forgets failures outside the window', () => {
		let now = 0;
		const rl = new RateLimiter({ max: 2, windowMs: 1000, now: () => now });
		rl.recordFailure('k');
		now = 1500;
		rl.recordFailure('k'); // new window, count restarts at 1
		expect(rl.check('k').allowed).toBe(true);
	});
});

describe('secret redaction', () => {
	it('redacts sensitive metadata keys and credentials in strings', () => {
		const out = sanitizeMetadata({
			app: 'my-app',
			keys: ['API_KEY'],
			password: 'p',
			nested: { token: 't', ok: 1 },
			value: 'raw',
			url: 'postgres://user:hunter2@host/db'
		}) as {
			app: string;
			keys: string[];
			password: string;
			nested: { token: string };
			value: string;
			url: string;
		};
		expect(out.app).toBe('my-app');
		expect(out.keys).toEqual(['API_KEY']);
		expect(out.password).toBe('[redacted]');
		expect(out.nested.token).toBe('[redacted]');
		expect(out.value).toBe('[redacted]');
		expect(out.url).not.toContain('hunter2');
	});

	it('serializes bounded JSON and never throws on cycles', () => {
		const cyclic: Record<string, unknown> = { a: 1 };
		cyclic.self = cyclic;
		expect(() => serializeMetadata(cyclic)).not.toThrow();
		expect(serializeMetadata({})).toBeNull();
		expect(serializeMetadata({ secret: 'x' })).toBe('{"secret":"[redacted]"}');
	});

	it('scrubs free text and error messages', () => {
		expect(redactSecretsInText('Authorization: Bearer abcdefghijklmnop')).not.toContain(
			'abcdefghijklmnop'
		);
		expect(redactSecretsInText('DB_PASSWORD=hunter2 other')).not.toContain('hunter2');
		expect(safeErrorMessage(new Error('connect mysql://root:secretpw@db/x failed'))).not.toContain(
			'secretpw'
		);
		expect(safeErrorMessage(undefined, 'fallback')).toBe('fallback');
	});
});

describe('log stream limiter', () => {
	it('enforces per-user and global limits and releases idempotently', () => {
		const l = new StreamLimiter(3, 2);
		const a1 = l.acquire('a')!;
		const a2 = l.acquire('a')!;
		expect(l.acquire('a')).toBeNull(); // per-user cap
		const b1 = l.acquire('b')!;
		expect(l.acquire('c')).toBeNull(); // global cap
		a1();
		a1(); // double release must not free extra capacity
		expect(l.active).toBe(2);
		expect(l.acquire('c')).not.toBeNull();
		a2();
		b1();
	});
});

describe('monitoring parsers', () => {
	it('parses df -kP output (including filesystems with spaces)', () => {
		const d = parseDf(
			'Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/sda1 1000 250 750 25% /\n',
			'/'
		);
		expect(d).toMatchObject({
			filesystem: '/dev/sda1',
			totalBytes: 1024000,
			usedBytes: 256000,
			availableBytes: 768000,
			usedPercent: 25
		});
		const spaced = parseDf(
			'Filesystem 1024-blocks Used Available Capacity Mounted on\nmy fs name 1000 500 500 50% /\n',
			'/'
		);
		expect(spaced?.filesystem).toBe('my fs name');
		expect(parseDf('garbage', '/')).toBeNull();
	});

	it('parses /proc/meminfo and computes CPU usage', () => {
		expect(parseMeminfo('MemTotal:  2000 kB\nMemFree: 100 kB\nMemAvailable: 500 kB\n')).toEqual({
			totalBytes: 2000 * 1024,
			availableBytes: 500 * 1024
		});
		expect(cpuUsagePercent({ idle: 100, total: 200 }, { idle: 150, total: 300 })).toBe(50);
		expect(cpuUsagePercent({ idle: 1, total: 1 }, { idle: 1, total: 1 })).toBe(0);
	});
});
