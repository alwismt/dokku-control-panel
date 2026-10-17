import { describe, expect, it } from 'vitest';
import { createRunner } from './runner.ts';

// `/bin/echo` stands in for the dokku binary: it prints its arguments, which shows exactly what
// reached the OS. If a shell were involved, metacharacters would be interpreted.
const ECHO = '/bin/echo';

describe('runner (execFile, shell: false)', () => {
	it('passes arguments verbatim without shell interpretation', async () => {
		const runner = createRunner({ dokkuBin: ECHO });
		const result = await runner.run({
			argv: ['config:set', 'app', 'X=$(id); `id` && echo pwned > /tmp/x | cat'],
			timeoutMs: 5000,
			maxBuffer: 1024 * 1024
		});
		expect(result.ok).toBe(true);
		expect(result.stdout.trim()).toBe('config:set app X=$(id); `id` && echo pwned > /tmp/x | cat');
	});

	it('requires an absolute binary path', () => {
		expect(() => createRunner({ dokkuBin: 'dokku' })).toThrow(/absolute/);
	});

	it('reports a missing binary without throwing', async () => {
		const runner = createRunner({ dokkuBin: '/nonexistent/dokku' });
		const result = await runner.run({ argv: ['version'], timeoutMs: 5000, maxBuffer: 1024 });
		expect(result.ok).toBe(false);
		expect(result.stderr).toContain('ENOENT');
	});

	it('does not leak the parent environment to the child', async () => {
		process.env.BETTER_AUTH_SECRET_TEST_LEAK = 'leak-me';
		const runner = createRunner({ dokkuBin: '/usr/bin/env' });
		// `env` with no arguments prints the environment it was started with.
		const result = await runner.run({ argv: [], timeoutMs: 5000, maxBuffer: 1024 * 1024 });
		delete process.env.BETTER_AUTH_SECRET_TEST_LEAK;
		expect(result.ok).toBe(true);
		expect(result.stdout).toContain('PATH=');
		expect(result.stdout).not.toContain('leak-me');
		expect(result.stdout).not.toContain('BETTER_AUTH_SECRET');
	});

	it('enforces the output limit', async () => {
		const runner = createRunner({ dokkuBin: ECHO });
		const result = await runner.run({ argv: ['x'.repeat(5000)], timeoutMs: 5000, maxBuffer: 100 });
		expect(result.ok).toBe(false);
		expect(result.truncated).toBe(true);
	});

	it('streams output and can be closed', async () => {
		const runner = createRunner({ dokkuBin: ECHO });
		const chunks: string[] = [];
		const end = await new Promise<{ reason: string }>((resolve) => {
			runner.stream(
				{ argv: ['logs', 'my-app', '-t'], timeoutMs: 5000 },
				{ onData: ({ data }) => chunks.push(data), onEnd: resolve }
			);
		});
		expect(chunks.join('').trim()).toBe('logs my-app -t');
		expect(end.reason).toBe('exit');

		let ended = 0;
		const handle = runner.stream(
			{ argv: ['x'], timeoutMs: 5000 },
			{ onData: () => {}, onEnd: () => void (ended += 1) }
		);
		handle.close();
		handle.close();
		await new Promise((r) => setTimeout(r, 50));
		expect(ended).toBe(1); // onEnd fires exactly once, even with repeated close()
	});
});
