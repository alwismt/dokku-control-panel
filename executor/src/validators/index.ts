/**
 * Independent argument validators for the privileged executor.
 *
 * This is intentionally a SEPARATE implementation from the web app's zod schemas: the executor
 * runs with Dokku privileges and must not trust that the caller validated anything. It has no
 * dependencies. Keep the rules in sync with `src/lib/server/dokku/validation.ts` (a parity test in
 * the web app compares both).
 *
 * Universal rule: identifiers must START with an alphanumeric, so no value can ever be parsed by
 * Dokku as an option (`--force`, `-t`, ...).
 */

export class ValidationError extends Error {
	constructor(message: string) {
		super(message);
		this.name = 'ValidationError';
	}
}

const fail: (message: string) => never = (message) => {
	throw new ValidationError(message);
};

export const APP_NAME = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;
export const PROCESS_TYPE = /^[a-z0-9][a-z0-9_-]{0,31}$/;
export const ENV_KEY = /^[A-Za-z_][A-Za-z0-9_]{0,127}$/;
const LABEL = '[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?';
export const DOMAIN = new RegExp(`^(?:\\*\\.)?(?:${LABEL}\\.)+${LABEL}$`);

export const SERVICE_PLUGINS = ['postgres', 'redis', 'mysql', 'mariadb'] as const;
export type ServicePlugin = (typeof SERVICE_PLUGINS)[number];

export const LIMITS = {
	maxScale: 100,
	maxProcessTypes: 20,
	maxEnvValue: 16 * 1024,
	maxEnvKeys: 50,
	maxDomains: 20,
	maxLines: 1000
} as const;

export function str(value: unknown, field: string): string {
	if (typeof value !== 'string') return fail(`${field}: must be a string`);
	return value;
}

export function appName(value: unknown, field = 'app'): string {
	const v = str(value, field);
	if (!APP_NAME.test(v)) fail(`${field}: invalid app name`);
	return v;
}

export function serviceName(value: unknown, field = 'name'): string {
	const v = str(value, field);
	if (!APP_NAME.test(v)) fail(`${field}: invalid service name`);
	return v;
}

export function servicePlugin(value: unknown): ServicePlugin {
	const v = str(value, 'plugin');
	if (!(SERVICE_PLUGINS as readonly string[]).includes(v)) fail('plugin: unsupported plugin');
	return v as ServicePlugin;
}

export function processType(value: unknown, field = 'process'): string {
	const v = str(value, field);
	if (!PROCESS_TYPE.test(v)) fail(`${field}: invalid process type`);
	return v;
}

export function domain(value: unknown): string {
	const v = str(value, 'domain');
	if (v.length > 253 || !DOMAIN.test(v)) return fail('domain: invalid domain name');
	if (!/[a-z]/.test(v.slice(v.lastIndexOf('.') + 1))) fail('domain: invalid top-level domain');
	return v;
}

export function domainList(value: unknown): string[] {
	if (!Array.isArray(value) || value.length < 1 || value.length > LIMITS.maxDomains) {
		return fail(`domains: expected 1-${LIMITS.maxDomains} domains`);
	}
	return value.map(domain);
}

export function envKey(value: unknown, field = 'key'): string {
	const v = str(value, field);
	if (!ENV_KEY.test(v)) fail(`${field}: invalid variable name`);
	if (v.toUpperCase().startsWith('DOKKU_')) fail(`${field}: reserved variable prefix`);
	return v;
}

export function envKeyList(value: unknown): string[] {
	if (!Array.isArray(value) || value.length < 1 || value.length > LIMITS.maxEnvKeys) {
		return fail(`keys: expected 1-${LIMITS.maxEnvKeys} names`);
	}
	return value.map((k) => envKey(k, 'keys'));
}

export function envVars(value: unknown): Record<string, string> {
	if (!isPlainObject(value)) return fail('vars: must be an object');
	const entries = Object.entries(value);
	if (entries.length < 1 || entries.length > LIMITS.maxEnvKeys) {
		fail(`vars: expected 1-${LIMITS.maxEnvKeys} variables`);
	}
	const out: Record<string, string> = Object.create(null);
	for (const [key, raw] of entries) {
		envKey(key, 'vars');
		const v = str(raw, 'vars');
		if (v.length > LIMITS.maxEnvValue) fail('vars: value too long');
		if (v.includes('\0')) fail('vars: value contains NUL');
		out[key] = v;
	}
	return out;
}

export function scaleMap(value: unknown): Record<string, number> {
	if (!isPlainObject(value)) return fail('scale: must be an object');
	const entries = Object.entries(value);
	if (entries.length < 1 || entries.length > LIMITS.maxProcessTypes) {
		fail(`scale: expected 1-${LIMITS.maxProcessTypes} process types`);
	}
	const out: Record<string, number> = Object.create(null);
	for (const [type, count] of entries) {
		processType(type, 'scale');
		if (
			typeof count !== 'number' ||
			!Number.isInteger(count) ||
			count < 0 ||
			count > LIMITS.maxScale
		) {
			fail(`scale: count must be an integer 0-${LIMITS.maxScale}`);
		}
		out[type] = count;
	}
	return out;
}

export function lines(value: unknown, fallback = 100): number {
	const v = value === undefined ? fallback : value;
	if (typeof v !== 'number' || !Number.isInteger(v) || v < 1 || v > LIMITS.maxLines) {
		return fail(`lines: expected an integer 1-${LIMITS.maxLines}`);
	}
	return v;
}

/** Docker container ID or name — must start alphanumeric (cannot be a CLI flag). */
export const CONTAINER_REF = /^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$/;

export function containerRef(value: unknown, field = 'container'): string {
	const v = str(value, field);
	if (!CONTAINER_REF.test(v)) fail(`${field}: invalid container reference`);
	return v;
}

export function bool(value: unknown, field: string, fallback: boolean): boolean {
	if (value === undefined) return fallback;
	if (typeof value !== 'boolean') return fail(`${field}: must be a boolean`);
	return value;
}

export function isPlainObject(value: unknown): value is Record<string, unknown> {
	return typeof value === 'object' && value !== null && !Array.isArray(value);
}

/**
 * Require `value` to be an object containing exactly the given keys (optional ones may be absent).
 * Unknown keys are rejected rather than ignored.
 */
export function exact(
	value: unknown,
	required: readonly string[],
	optional: readonly string[] = []
): Record<string, unknown> {
	const obj = value === undefined || value === null ? {} : value;
	if (!isPlainObject(obj)) return fail('args: must be an object');
	const allowed = new Set([...required, ...optional]);
	for (const key of Object.keys(obj))
		if (!allowed.has(key)) fail(`args: unknown field "${key.slice(0, 32)}"`);
	for (const key of required) if (!(key in obj)) fail(`args: missing field "${key}"`);
	return obj;
}
