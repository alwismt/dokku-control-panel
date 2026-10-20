import { describe, expect, it } from 'vitest';
import { MAX_KEY_BYTES, validatePrivateKey } from './private-key.ts';

describe('private key envelope validation', () => {
	for (const type of ['OPENSSH PRIVATE KEY', 'RSA PRIVATE KEY', 'EC PRIVATE KEY', 'PRIVATE KEY']) {
		it(`accepts ${type} with Unix or Windows line endings`, () => {
			for (const newline of ['\n', '\r\n']) {
				const key = [`-----BEGIN ${type}-----`, 'dGVzdA==', `-----END ${type}-----`].join(newline);
				expect(validatePrivateKey(`  ${key}\n`)).toBeNull();
			}
		});
	}
	it('rejects empty, public, incomplete, and mismatched keys', () => {
		for (const text of [
			'',
			'  \n',
			'ssh-ed25519 dGVzdA== user@host',
			'-----BEGIN OPENSSH PRIVATE KEY-----\ndGVzdA==',
			'-----BEGIN RSA PRIVATE KEY-----\ndGVzdA==\n-----END EC PRIVATE KEY-----'
		]) {
			expect(validatePrivateKey(text)).not.toBeNull();
		}
	});
	it('enforces the byte limit for both ASCII and multibyte text', () => {
		const envelope = '-----BEGIN OPENSSH PRIVATE KEY-----\n\n-----END OPENSSH PRIVATE KEY-----';
		const key = envelope.replace('\n\n', '\n' + 'a'.repeat(MAX_KEY_BYTES - envelope.length) + '\n');
		expect(validatePrivateKey(key)).toBeNull();
		expect(validatePrivateKey(key + ' ')).toContain('64 KiB');
		expect(validatePrivateKey('é'.repeat(MAX_KEY_BYTES / 2 + 1))).toContain('64 KiB');
	});
});
