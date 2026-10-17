import { describe, expect, it } from 'vitest';
import { buildRemoteCommand, shellEscape } from './ssh-runner.ts';

describe('shellEscape', () => {
	it('leaves safe tokens alone', () => {
		expect(shellEscape('apps:list')).toBe('apps:list');
		expect(shellEscape('/usr/bin/dokku')).toBe('/usr/bin/dokku');
		expect(shellEscape('FOO=bar')).toBe('FOO=bar');
	});

	it('single-quotes values with spaces or metacharacters', () => {
		expect(shellEscape('hello world')).toBe("'hello world'");
		expect(shellEscape("it's")).toBe("'it'\\''s'");
		expect(shellEscape('a;b')).toBe("'a;b'");
	});

	it('quotes the empty string', () => {
		expect(shellEscape('')).toBe("''");
	});
});

describe('buildRemoteCommand', () => {
	it('joins dokku bin and argv safely', () => {
		expect(buildRemoteCommand('/usr/bin/dokku', ['config:set', 'my-app', 'SECRET=a b'])).toBe(
			"/usr/bin/dokku config:set my-app 'SECRET=a b'"
		);
	});
});
