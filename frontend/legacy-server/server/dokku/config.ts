import type { RequestMeta } from '$lib/server/executor/types.ts';
import { MASK } from '$lib/server/security/redact.ts';
import { runOp } from './client.ts';
import { parseConfigKeys } from './parse.ts';
import { DokkuError, type EnvVar, type RevealedEnvVar } from './types.ts';
import {
	appNameSchema,
	envKeyListSchema,
	envKeySchema,
	envSetSchema,
	parseOrThrow
} from './validation.ts';

/**
 * Environment variable (Dokku "config") access.
 *
 * Values are secrets. Rules enforced here:
 *  - `listEnv` returns names + a fixed-width mask only; real values are dropped by the parser.
 *  - `revealEnvVar` is the single explicit path that returns a value (callers must be admin-only
 *    and must audit the access - without logging the value).
 *  - Nothing in this module logs or throws values.
 */

export const MASKED_VALUE = MASK;

export async function listEnv(app: string, meta?: RequestMeta): Promise<EnvVar[]> {
	const name = parseOrThrow(appNameSchema, app);
	const stdout = await runOp('config.show', { app: name }, meta);
	return parseConfigKeys(stdout).map((key) => ({
		name: key,
		masked: true,
		maskedValue: MASKED_VALUE
	}));
}

/** Return one variable's real value. Explicit, audited, admin-only at the call site. */
export async function revealEnvVar(
	app: string,
	key: string,
	meta?: RequestMeta
): Promise<RevealedEnvVar> {
	const name = parseOrThrow(appNameSchema, app);
	const envKey = parseOrThrow(envKeySchema, key);
	let stdout: string;
	try {
		stdout = await runOp('config.get', { app: name, key: envKey }, meta);
	} catch (error) {
		// `config:get` exits non-zero with no output for an unset key.
		if (error instanceof DokkuError && error.code === 'FAILED') {
			throw new DokkuError('NOT_FOUND', `Variable ${envKey} is not set`);
		}
		throw error;
	}
	return { name: envKey, value: stdout.replace(/\r?\n$/, '') };
}

/** `dokku config:set [--no-restart] <app> KEY=VALUE...`. Returns the names that were set. */
export async function setEnv(
	app: string,
	vars: Record<string, string>,
	options: { restart?: boolean } = {},
	meta?: RequestMeta
): Promise<string[]> {
	const name = parseOrThrow(appNameSchema, app);
	const validated = parseOrThrow(envSetSchema, vars);
	await runOp('config.set', { app: name, vars: validated, restart: options.restart ?? true }, meta);
	return Object.keys(validated);
}

export async function unsetEnv(
	app: string,
	keys: string[],
	options: { restart?: boolean } = {},
	meta?: RequestMeta
): Promise<string[]> {
	const name = parseOrThrow(appNameSchema, app);
	const validated = parseOrThrow(envKeyListSchema, keys);
	await runOp(
		'config.unset',
		{ app: name, keys: validated, restart: options.restart ?? true },
		meta
	);
	return validated;
}
