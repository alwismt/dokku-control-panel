/**
 * Client-side mirrors of the server validation rules (`backend/internal/validation`).
 * These only provide instant feedback - the server always re-validates.
 */

export const APP_NAME_MAX = 63;
export const APP_NAME_REGEX = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;
export const ENV_KEY_REGEX = /^[A-Za-z_][A-Za-z0-9_]{0,127}$/;
export const DOMAIN_REGEX =
	/^(?:\*\.)?(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;

/** Returns an error message, or `null` when the name is valid. */
export function validateAppName(value: string): string | null {
	if (!value) return 'A name is required.';
	if (value.length > APP_NAME_MAX) return `Use at most ${APP_NAME_MAX} characters.`;
	if (!APP_NAME_REGEX.test(value)) {
		return 'Use lowercase letters, numbers and hyphens; start and end with a letter or number.';
	}
	return null;
}

export function validateEnvKey(key: string): string | null {
	if (!key) return 'A name is required.';
	if (!ENV_KEY_REGEX.test(key)) return 'Names must match [A-Za-z_][A-Za-z0-9_]*.';
	if (key.toUpperCase().startsWith('DOKKU_')) return 'DOKKU_ variables are managed by Dokku.';
	return null;
}

export function validateDomain(value: string): string | null {
	const domain = value.trim().toLowerCase();
	if (!domain) return 'Enter a domain name.';
	if (domain.length > 253 || !DOMAIN_REGEX.test(domain))
		return 'Enter a valid domain, e.g. app.example.com.';
	if (!/[a-z]/.test(domain.slice(domain.lastIndexOf('.') + 1)))
		return 'IP addresses are not allowed.';
	return null;
}

export interface ParsedEnv {
	vars: Record<string, string>;
	errors: string[];
}

/**
 * Parse `KEY=value` lines (dotenv-ish): ignores blank lines and `#` comments, accepts an optional
 * `export ` prefix and strips one pair of matching quotes around the value.
 */
export function parseEnvText(text: string): ParsedEnv {
	const vars: Record<string, string> = {};
	const errors: string[] = [];
	text.split(/\r?\n/).forEach((raw, index) => {
		const line = raw.trim();
		if (!line || line.startsWith('#')) return;
		const withoutExport = line.replace(/^export\s+/, '');
		const eq = withoutExport.indexOf('=');
		if (eq <= 0) {
			errors.push(`Line ${index + 1}: expected KEY=value`);
			return;
		}
		const key = withoutExport.slice(0, eq).trim();
		let value = withoutExport.slice(eq + 1).trim();
		if (
			value.length >= 2 &&
			((value.startsWith('"') && value.endsWith('"')) ||
				(value.startsWith("'") && value.endsWith("'")))
		) {
			value = value.slice(1, -1);
		}
		const problem = validateEnvKey(key);
		if (problem) errors.push(`Line ${index + 1} (${key || '?'}): ${problem}`);
		else vars[key] = value;
	});
	return { vars, errors };
}
