export const MAX_KEY_BYTES = 64 * 1024;

// This checks the text envelope only; the backend parses and unlocks the actual key.
const PRIVATE_KEY_RE =
	/^-----BEGIN ((?:OPENSSH |RSA |EC |DSA )?PRIVATE KEY)-----\r?\n[\s\S]+\r?\n-----END \1-----$/;

export function validatePrivateKey(text: string): string | null {
	if (!text.trim()) return 'The private key is empty.';
	if (new TextEncoder().encode(text).byteLength > MAX_KEY_BYTES) {
		return 'Private key is too large (max 64 KiB).';
	}
	if (!PRIVATE_KEY_RE.test(text.trim())) {
		return 'Use an OpenSSH or PEM private key, including its BEGIN and END lines.';
	}
	return null;
}
