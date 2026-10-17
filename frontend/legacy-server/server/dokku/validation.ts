import { z } from 'zod';

/**
 * Input validation for everything that ends up as a Dokku argv element.
 *
 * Design rules (security):
 *  - Every identifier must START with an alphanumeric character, so it can never be parsed by
 *    Dokku as an option flag (`--force`, `-t`, ...). This is the primary argument-injection guard.
 *  - Allowed character sets are deliberately narrower than what Dokku accepts.
 *  - No shell is ever involved (`execFile`, `shell: false`), but validation is still strict
 *    because Dokku itself re-parses its arguments.
 */

export const APP_NAME_MAX = 63;
export const MAX_SCALE = 100;
export const MAX_PROCESS_TYPES = 20;
export const MAX_CONFIG_VALUE_LENGTH = 16 * 1024;
export const MAX_CONFIG_KEYS_PER_REQUEST = 50;
export const MAX_DOMAINS_PER_REQUEST = 20;

/** Lowercase alphanumerics and hyphens; starts and ends alphanumeric; max 63 (DNS label). */
export const APP_NAME_REGEX = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;
/** Procfile process types, e.g. `web`, `worker`, `release-task`, `cron_1`. */
export const PROCESS_TYPE_REGEX = /^[a-z0-9][a-z0-9_-]{0,31}$/;
/** Environment variable names (POSIX-ish). */
export const ENV_KEY_REGEX = /^[A-Za-z_][A-Za-z0-9_]{0,127}$/;
/** Env var names that Dokku itself interprets and the UI must not touch. */
export const RESERVED_ENV_PREFIX = 'DOKKU_';

const DOMAIN_LABEL = '[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?';
const DOMAIN_REGEX = new RegExp(`^(?:\\*\\.)?(?:${DOMAIN_LABEL}\\.)+${DOMAIN_LABEL}$`);

export const appNameSchema = z
	.string()
	.min(1, 'App name is required')
	.max(APP_NAME_MAX, `App name must be at most ${APP_NAME_MAX} characters`)
	.regex(
		APP_NAME_REGEX,
		'App name may only contain lowercase letters, numbers and hyphens, and must start and end with a letter or number'
	);

/** Service instance names (postgres/redis/...) follow the same rules as app names. */
export const serviceNameSchema = appNameSchema;

export const servicePluginSchema = z.enum(['postgres', 'redis', 'mysql', 'mariadb']);
export type ServicePluginName = z.infer<typeof servicePluginSchema>;

export const processTypeSchema = z
	.string()
	.regex(
		PROCESS_TYPE_REGEX,
		'Process type must be lowercase letters, numbers, `-` or `_` and start with a letter or number'
	);

export const domainSchema = z
	.string()
	.trim()
	.toLowerCase()
	.min(3)
	.max(253, 'Domain is too long')
	.regex(DOMAIN_REGEX, 'Invalid domain name')
	.refine((value) => /[a-z]/.test(value.slice(value.lastIndexOf('.') + 1)), {
		message: 'Domain must end with a valid top-level domain (IP addresses are not allowed)'
	});

export const domainListSchema = z.array(domainSchema).min(1).max(MAX_DOMAINS_PER_REQUEST);

/** `{ web: 2, worker: 1 }` */
export const scaleMapSchema = z
	.record(processTypeSchema, z.number().int().min(0).max(MAX_SCALE))
	.refine((map) => Object.keys(map).length > 0, {
		message: 'At least one process type is required'
	})
	.refine((map) => Object.keys(map).length <= MAX_PROCESS_TYPES, {
		message: `At most ${MAX_PROCESS_TYPES} process types`
	});
export type ScaleMap = z.infer<typeof scaleMapSchema>;

export const envKeySchema = z
	.string()
	.regex(ENV_KEY_REGEX, 'Environment variable names must match [A-Za-z_][A-Za-z0-9_]*')
	.refine((key) => !key.toUpperCase().startsWith(RESERVED_ENV_PREFIX), {
		message: `Variables starting with ${RESERVED_ENV_PREFIX} are managed by Dokku and cannot be changed here`
	});

export const envValueSchema = z
	.string()
	.max(MAX_CONFIG_VALUE_LENGTH, 'Value is too long')
	.refine((value) => !value.includes('\0'), { message: 'Value must not contain NUL bytes' });

export const envSetSchema = z
	.record(envKeySchema, envValueSchema)
	.refine((map) => Object.keys(map).length > 0, { message: 'At least one variable is required' })
	.refine((map) => Object.keys(map).length <= MAX_CONFIG_KEYS_PER_REQUEST, {
		message: `At most ${MAX_CONFIG_KEYS_PER_REQUEST} variables per request`
	});

export const envKeyListSchema = z.array(envKeySchema).min(1).max(MAX_CONFIG_KEYS_PER_REQUEST);

export const logLinesSchema = z.coerce.number().int().min(1).max(1000);

/**
 * Docker container ID (short/long hex) or name. Must start with an alphanumeric so the value
 * can never be parsed as a CLI flag (`-f`, `--tail`, …).
 */
export const CONTAINER_REF_REGEX = /^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$/;
export const containerRefSchema = z
	.string()
	.min(1)
	.max(128)
	.regex(
		CONTAINER_REF_REGEX,
		'Container reference must be a Docker ID or name starting with a letter or number'
	);

export const emailSchema = z.string().trim().toLowerCase().email().max(254);
export const passwordSchema = z
	.string()
	.min(12, 'Password must be at least 12 characters')
	.max(128);

/** Parse with a schema and throw a `ValidationError` with a safe, aggregated message. */
export class ValidationError extends Error {
	readonly issues: string[];
	constructor(issues: string[]) {
		super(issues.join('; '));
		this.name = 'ValidationError';
		this.issues = issues;
	}
}

export function parseOrThrow<T extends z.ZodType>(schema: T, value: unknown): z.infer<T> {
	const result = schema.safeParse(value);
	if (result.success) return result.data;
	throw new ValidationError(
		result.error.issues.map((issue) => {
			const path = issue.path.length ? `${issue.path.join('.')}: ` : '';
			return `${path}${issue.message}`;
		})
	);
}

export function isValidAppName(value: unknown): value is string {
	return appNameSchema.safeParse(value).success;
}
