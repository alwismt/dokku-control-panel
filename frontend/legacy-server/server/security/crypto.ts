import { createCipheriv, createDecipheriv, createHash, randomBytes } from 'node:crypto';
import { BETTER_AUTH_SECRET } from '$app/env/private';

/**
 * Symmetric encryption for secrets stored in the database (SSH passwords / private keys).
 * Key material is derived from BETTER_AUTH_SECRET — rotating that secret makes stored
 * credentials undecryptable (re-enter them after rotation).
 */

const ALGO = 'aes-256-gcm';
const IV_LENGTH = 12;
const TAG_LENGTH = 16;
const VERSION = 1;

function keyBytes(): Buffer {
	return createHash('sha256').update(`dokku-ui:servers:v${VERSION}:`).update(BETTER_AUTH_SECRET).digest();
}

/** Encrypt plaintext → `v1.<iv_b64>.<tag_b64>.<cipher_b64>`. */
export function encryptSecret(plaintext: string): string {
	const iv = randomBytes(IV_LENGTH);
	const cipher = createCipheriv(ALGO, keyBytes(), iv);
	const encrypted = Buffer.concat([cipher.update(plaintext, 'utf8'), cipher.final()]);
	const tag = cipher.getAuthTag();
	return `v${VERSION}.${iv.toString('base64url')}.${tag.toString('base64url')}.${encrypted.toString('base64url')}`;
}

/** Decrypt a value produced by `encryptSecret`. Throws if the payload is corrupt or the key changed. */
export function decryptSecret(payload: string): string {
	const parts = payload.split('.');
	if (parts.length !== 4 || parts[0] !== `v${VERSION}`) {
		throw new Error('Unrecognized encrypted secret format');
	}
	const [, ivB64, tagB64, dataB64] = parts;
	const iv = Buffer.from(ivB64, 'base64url');
	const tag = Buffer.from(tagB64, 'base64url');
	const data = Buffer.from(dataB64, 'base64url');
	if (iv.length !== IV_LENGTH || tag.length !== TAG_LENGTH) {
		throw new Error('Corrupt encrypted secret');
	}
	const decipher = createDecipheriv(ALGO, keyBytes(), iv);
	decipher.setAuthTag(tag);
	return Buffer.concat([decipher.update(data), decipher.final()]).toString('utf8');
}
