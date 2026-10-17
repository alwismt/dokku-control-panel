import { z } from 'zod';
import {
	appNameSchema,
	containerRefSchema,
	domainListSchema,
	envKeyListSchema,
	envKeySchema,
	envSetSchema,
	logLinesSchema,
	processTypeSchema,
	scaleMapSchema,
	serviceNameSchema,
	servicePluginSchema,
	ValidationError
} from '$lib/server/dokku/validation.ts';

/**
 * Parameter schemas for every allowlisted operation. This file is the single place that decides
 * what an argument may look like; `operations.ts` only ever builds argv from VALIDATED output.
 *
 * All objects are strict: unknown keys are rejected, never silently ignored.
 *
 * NOTE: `executor/src/validators/` contains an independent implementation of the same rules for
 * the privileged process (which must not trust anything the web app already validated). A test
 * (`executor-parity.test.ts`) keeps the two in sync.
 */
const noArgs = z.strictObject({});
const app = z.strictObject({ app: appNameSchema });
const optionalApp = z.strictObject({ app: appNameSchema.optional() });

export const operationArgSchemas = {
	version: noArgs,
	report: noArgs,
	'plugin.list': noArgs,
	/** Install one of the four official datastore plugins (URL hardcoded in operations). */
	'plugin.install': z.strictObject({ plugin: servicePluginSchema }),

	'apps.list': noArgs,
	'apps.exists': app,
	'apps.create': app,
	'apps.destroy': app,

	'ps.report': optionalApp,
	'ps.scale.show': app,
	'ps.scale.set': z.strictObject({ app: appNameSchema, scale: scaleMapSchema }),
	'ps.restart': z.strictObject({ app: appNameSchema, process: processTypeSchema.optional() }),
	'ps.stop': app,
	'ps.start': app,
	'ps.rebuild': app,

	'config.show': app,
	'config.get': z.strictObject({ app: appNameSchema, key: envKeySchema }),
	'config.set': z.strictObject({
		app: appNameSchema,
		vars: envSetSchema,
		restart: z.boolean().default(true)
	}),
	'config.unset': z.strictObject({
		app: appNameSchema,
		keys: envKeyListSchema,
		restart: z.boolean().default(true)
	}),

	'domains.report': optionalApp,
	'domains.add': z.strictObject({ app: appNameSchema, domains: domainListSchema }),
	'domains.remove': z.strictObject({ app: appNameSchema, domains: domainListSchema }),
	'domains.set': z.strictObject({ app: appNameSchema, domains: domainListSchema }),

	'logs.tail': z.strictObject({
		app: appNameSchema,
		lines: logLinesSchema.default(100),
		process: processTypeSchema.optional()
	}),
	'logs.follow': z.strictObject({
		app: appNameSchema,
		lines: logLinesSchema.default(100),
		process: processTypeSchema.optional()
	}),

	'service.list': z.strictObject({ plugin: servicePluginSchema }),
	'service.create': z.strictObject({ plugin: servicePluginSchema, name: serviceNameSchema }),
	'service.destroy': z.strictObject({ plugin: servicePluginSchema, name: serviceNameSchema }),
	'service.info': z.strictObject({ plugin: servicePluginSchema, name: serviceNameSchema }),
	'service.logs': z.strictObject({
		plugin: servicePluginSchema,
		name: serviceNameSchema,
		lines: logLinesSchema.default(100)
	}),
	'service.link': z.strictObject({
		plugin: servicePluginSchema,
		name: serviceNameSchema,
		app: appNameSchema
	}),
	'service.unlink': z.strictObject({
		plugin: servicePluginSchema,
		name: serviceNameSchema,
		app: appNameSchema
	}),

	'certs.report': optionalApp,
	'letsencrypt.list': noArgs,
	'letsencrypt.enable': app,
	'letsencrypt.disable': app,

	/** Read-only: `dokku nginx:show-config <app>`. */
	'nginx.show-config': app,

	/** Read-only Docker Engine / host discovery (non-Dokku binaries). */
	'docker.version': noArgs,
	'docker.ps': noArgs,
	'docker.inspect': z.strictObject({ container: containerRefSchema }),
	'docker.stats': z.strictObject({ container: containerRefSchema.optional() }),
	'docker.logs.tail': z.strictObject({
		container: containerRefSchema,
		lines: logLinesSchema.default(100)
	}),
	'docker.logs.follow': z.strictObject({
		container: containerRefSchema,
		lines: logLinesSchema.default(100)
	}),
	/** Read-only: `ss -tlnp` — listening TCP sockets. */
	'host.ss': noArgs
} as const;

export type OperationName = keyof typeof operationArgSchemas;
/** What callers pass in (defaults optional). */
export type OperationInput<K extends OperationName> = z.input<(typeof operationArgSchemas)[K]>;
/** What argv builders receive (defaults applied). */
export type OperationArgs<K extends OperationName> = z.output<(typeof operationArgSchemas)[K]>;

export const OPERATION_NAMES = Object.keys(operationArgSchemas) as OperationName[];

export function isOperationName(value: unknown): value is OperationName {
	return typeof value === 'string' && Object.hasOwn(operationArgSchemas, value);
}

export class UnknownOperationError extends Error {
	constructor() {
		super('Operation is not allowed');
		this.name = 'UnknownOperationError';
	}
}

/** Re-validate `rawArgs` for `op`. Throws `UnknownOperationError` / `ValidationError`. */
export function validateOperationArgs<K extends OperationName>(
	op: K,
	rawArgs: unknown
): OperationArgs<K> {
	if (!isOperationName(op)) throw new UnknownOperationError();
	const schema = operationArgSchemas[op] as unknown as z.ZodType<OperationArgs<K>>;
	const result = schema.safeParse(rawArgs ?? {});
	if (result.success) return result.data;
	throw new ValidationError(
		result.error.issues.map((issue) => {
			const path = issue.path.length ? `${issue.path.join('.')}: ` : '';
			return `${path}${issue.message}`;
		})
	);
}
