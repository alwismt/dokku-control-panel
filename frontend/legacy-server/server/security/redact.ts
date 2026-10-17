/**
 * Secret scrubbing helpers. Pure, no I/O, no environment access.
 *
 * Rule of thumb for the whole code base: env var VALUES, passwords, tokens and DSNs must never
 * reach logs, the activity table or error messages. Everything that is persisted or logged goes
 * through one of these helpers first.
 */

export const REDACTED = '[redacted]';
export const MASK = '********';

const SENSITIVE_KEY =
	/(pass(word|phrase)?|secret|token|api[-_]?key|private[-_]?key|credential|authorization|cookie|dsn|connection[-_]?string|session)/i;
const ALWAYS_REDACT_KEYS = new Set(['value', 'values', 'env', 'envvars', 'config']);

export function isSensitiveKey(key: string): boolean {
	return SENSITIVE_KEY.test(key) || ALWAYS_REDACT_KEYS.has(key.toLowerCase());
}

const MAX_STRING = 500;
const MAX_ARRAY = 50;
const MAX_DEPTH = 4;
const MAX_KEYS = 50;

/** Recursively copy `input`, redacting sensitive keys and bounding size. Output is JSON-safe. */
export function sanitizeMetadata(input: unknown, depth = 0): unknown {
	if (input === null || input === undefined) return null;
	switch (typeof input) {
		case 'string':
			return redactSecretsInText(
				input.length > MAX_STRING ? `${input.slice(0, MAX_STRING)}…` : input
			);
		case 'number':
			return Number.isFinite(input) ? input : null;
		case 'boolean':
			return input;
		case 'bigint':
			return input.toString();
		case 'object':
			break;
		default:
			return null; // functions, symbols
	}
	if (depth >= MAX_DEPTH) return '[truncated]';
	if (Array.isArray(input)) {
		return input.slice(0, MAX_ARRAY).map((item) => sanitizeMetadata(item, depth + 1));
	}
	if (input instanceof Date) return input.toISOString();
	const out: Record<string, unknown> = {};
	for (const [key, value] of Object.entries(input as Record<string, unknown>).slice(0, MAX_KEYS)) {
		out[key] = isSensitiveKey(key) ? REDACTED : sanitizeMetadata(value, depth + 1);
	}
	return out;
}

/** JSON-encode sanitized metadata; returns null for empty input. Never throws. */
export function serializeMetadata(input: unknown): string | null {
	if (input === undefined || input === null) return null;
	try {
		const json = JSON.stringify(sanitizeMetadata(input));
		if (!json || json === '{}' || json === 'null') return null;
		return json.length > 4000 ? JSON.stringify({ truncated: true }) : json;
	} catch {
		return null;
	}
}

/** Mask credentials inside free-form text (URLs with userinfo, bearer tokens, SECRET=... pairs). */
export function redactSecretsInText(text: string): string {
	return text
		.replace(/([a-z][a-z0-9+.-]*:\/\/)([^\s/:@]+):([^\s/@]+)@/gi, `$1$2:${MASK}@`)
		.replace(/\b(Bearer|Basic)\s+[A-Za-z0-9._~+/=-]{8,}/gi, `$1 ${MASK}`)
		.replace(
			/\b([A-Za-z0-9_]*(?:PASS(?:WORD)?|SECRET|TOKEN|API_?KEY|PRIVATE_?KEY|CREDENTIAL)[A-Za-z0-9_]*)\s*[=:]\s*\S+/gi,
			`$1=${MASK}`
		);
}

/** Strip ANSI escape sequences (Dokku colours some output even without a TTY in odd setups). */
export function stripAnsi(text: string): string {
	// eslint-disable-next-line no-control-regex
	return text.replace(/\u001b\[[0-9;?]*[ -/]*[@-~]/g, '').replace(/\r(?!\n)/g, '');
}

/** Short, safe single-line description of an unknown error for logs and activity messages. */
export function safeErrorMessage(error: unknown, fallback = 'Unexpected error'): string {
	const message = error instanceof Error ? error.message : typeof error === 'string' ? error : '';
	const cleaned = redactSecretsInText(stripAnsi(message)).replace(/\s+/g, ' ').trim();
	if (!cleaned) return fallback;
	return cleaned.length > 300 ? `${cleaned.slice(0, 300)}…` : cleaned;
}
