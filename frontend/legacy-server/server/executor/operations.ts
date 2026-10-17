import { type OperationBinary } from './binaries.ts';
import { type OperationArgs, type OperationName, validateOperationArgs } from './validation.ts';

/**
 * ALLOWLIST of host operations (target: Dokku 0.38.31 + read-only Docker/host probes).
 *
 * Anything not in this table cannot be executed - there is no generic "run command <string>" path.
 * Each entry maps validated, typed arguments to an argv ARRAY (never a string, never a shell).
 * The binary is selected from a fixed set (`dokku` | `docker` | `ss`); paths are never request-derived.
 *
 * Flag placement follows the Dokku docs: for `config:set`/`config:unset` options precede the app
 * name; for `logs`, `apps:destroy` and `<service>:destroy` options follow the app/service name.
 *
 * See docs/SECURITY_MODEL.md for the list of commands that are intentionally NOT here.
 */

export type OperationMode = 'unary' | 'stream';

export interface OperationSpec<K extends OperationName> {
	name: K;
	mode: OperationMode;
	/** True when the operation changes server state (used for audit severity). */
	mutating: boolean;
	timeoutMs: number;
	maxBuffer: number;
	/**
	 * Which fixed binary to invoke. Defaults to `dokku`.
	 * Non-dokku binaries are read-only infrastructure probes only.
	 */
	binary?: OperationBinary;
	/** Build the argv passed to the selected binary (after validation). */
	argv(args: OperationArgs<K>): string[];
	/** Audit-safe description of the call. MUST NOT include secret values. */
	describe(args: OperationArgs<K>): Record<string, unknown>;
}

const SECOND = 1000;
const MINUTE = 60 * SECOND;
const MIB = 1024 * 1024;

/** Official Dokku datastore plugin repos — never accept a caller-supplied URL. */
const DATASTORE_PLUGIN_REPOS = {
	postgres: 'https://github.com/dokku/dokku-postgres.git',
	redis: 'https://github.com/dokku/dokku-redis.git',
	mysql: 'https://github.com/dokku/dokku-mysql.git',
	mariadb: 'https://github.com/dokku/dokku-mariadb.git'
} as const satisfies Record<string, string>;

function defineOp<K extends OperationName>(spec: OperationSpec<K>): OperationSpec<K> {
	return spec;
}

/** `{web: 2}` -> `['web=2']` */
export function scaleArgs(scale: Record<string, number>): string[] {
	return Object.entries(scale).map(([type, count]) => `${type}=${count}`);
}

/** `{FOO: 'bar'}` -> `['FOO=bar']`. Values are passed verbatim as a single argv element. */
export function envPairs(vars: Record<string, string>): string[] {
	return Object.entries(vars).map(([key, value]) => `${key}=${value}`);
}

const optApp = (args: { app?: string }): string[] => (args.app ? [args.app] : []);

export const OPERATIONS: { [K in OperationName]: OperationSpec<K> } = {
	version: defineOp({
		name: 'version',
		mode: 'unary',
		mutating: false,
		timeoutMs: 10 * SECOND,
		maxBuffer: MIB,
		argv: () => ['version'],
		describe: () => ({})
	}),
	report: defineOp({
		name: 'report',
		mode: 'unary',
		mutating: false,
		timeoutMs: 60 * SECOND,
		maxBuffer: 4 * MIB,
		argv: () => ['report'],
		describe: () => ({})
	}),
	'plugin.list': defineOp({
		name: 'plugin.list',
		mode: 'unary',
		mutating: false,
		timeoutMs: 20 * SECOND,
		maxBuffer: MIB,
		argv: () => ['plugin:list'],
		describe: () => ({})
	}),
	// Official datastore plugins only. URL is hardcoded so callers cannot inject a repo.
	// Stream mode so install output can be shown live during long installs.
	'plugin.install': defineOp({
		name: 'plugin.install',
		mode: 'stream',
		mutating: true,
		timeoutMs: 15 * MINUTE,
		maxBuffer: 0,
		argv: (a) => {
			const url = DATASTORE_PLUGIN_REPOS[a.plugin];
			return ['plugin:install', url, a.plugin];
		},
		describe: (a) => ({ plugin: a.plugin })
	}),

	'apps.list': defineOp({
		name: 'apps.list',
		mode: 'unary',
		mutating: false,
		timeoutMs: 20 * SECOND,
		maxBuffer: MIB,
		argv: () => ['apps:list'],
		describe: () => ({})
	}),
	'apps.exists': defineOp({
		name: 'apps.exists',
		mode: 'unary',
		mutating: false,
		timeoutMs: 20 * SECOND,
		maxBuffer: MIB,
		argv: (a) => ['apps:exists', a.app],
		describe: (a) => ({ app: a.app })
	}),
	'apps.create': defineOp({
		name: 'apps.create',
		mode: 'stream',
		mutating: true,
		timeoutMs: 2 * MINUTE,
		maxBuffer: 0,
		argv: (a) => ['apps:create', a.app],
		describe: (a) => ({ app: a.app })
	}),
	'apps.destroy': defineOp({
		name: 'apps.destroy',
		mode: 'stream',
		mutating: true,
		timeoutMs: 10 * MINUTE,
		maxBuffer: 0,
		// `--force` skips the interactive confirmation; the UI performs its own typed confirmation.
		argv: (a) => ['apps:destroy', a.app, '--force'],
		describe: (a) => ({ app: a.app })
	}),

	'ps.report': defineOp({
		name: 'ps.report',
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * SECOND,
		maxBuffer: 2 * MIB,
		argv: (a) => ['ps:report', ...optApp(a)],
		describe: (a) => ({ app: a.app ?? null })
	}),
	'ps.scale.show': defineOp({
		name: 'ps.scale.show',
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * SECOND,
		maxBuffer: MIB,
		argv: (a) => ['ps:scale', a.app],
		describe: (a) => ({ app: a.app })
	}),
	'ps.scale.set': defineOp({
		name: 'ps.scale.set',
		mode: 'unary',
		mutating: true,
		timeoutMs: 10 * MINUTE,
		maxBuffer: 2 * MIB,
		argv: (a) => ['ps:scale', a.app, ...scaleArgs(a.scale)],
		describe: (a) => ({ app: a.app, scale: a.scale })
	}),
	'ps.restart': defineOp({
		name: 'ps.restart',
		mode: 'unary',
		mutating: true,
		timeoutMs: 10 * MINUTE,
		maxBuffer: 2 * MIB,
		argv: (a) => ['ps:restart', a.app, ...(a.process ? [a.process] : [])],
		describe: (a) => ({ app: a.app, process: a.process ?? null })
	}),
	'ps.stop': defineOp({
		name: 'ps.stop',
		mode: 'unary',
		mutating: true,
		timeoutMs: 5 * MINUTE,
		maxBuffer: MIB,
		argv: (a) => ['ps:stop', a.app],
		describe: (a) => ({ app: a.app })
	}),
	'ps.start': defineOp({
		name: 'ps.start',
		mode: 'unary',
		mutating: true,
		timeoutMs: 10 * MINUTE,
		maxBuffer: 2 * MIB,
		argv: (a) => ['ps:start', a.app],
		describe: (a) => ({ app: a.app })
	}),

	'ps.rebuild': defineOp({
		name: 'ps.rebuild',
		mode: 'unary',
		mutating: true,
		// Rebuilds the image from the last deployed source and redeploys. Capped at the global
		// 15-minute maximum for any operation (see operations.test.ts).
		timeoutMs: 15 * MINUTE,
		maxBuffer: 4 * MIB,
		argv: (a) => ['ps:rebuild', a.app],
		describe: (a) => ({ app: a.app })
	}),

	'config.show': defineOp({
		name: 'config.show',
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * SECOND,
		maxBuffer: 2 * MIB,
		argv: (a) => ['config:show', a.app],
		describe: (a) => ({ app: a.app })
	}),
	'config.get': defineOp({
		name: 'config.get',
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * SECOND,
		maxBuffer: MIB,
		argv: (a) => ['config:get', a.app, a.key],
		describe: (a) => ({ app: a.app, key: a.key })
	}),
	'config.set': defineOp({
		name: 'config.set',
		mode: 'unary',
		mutating: true,
		timeoutMs: 10 * MINUTE,
		maxBuffer: 2 * MIB,
		argv: (a) => ['config:set', ...(a.restart ? [] : ['--no-restart']), a.app, ...envPairs(a.vars)],
		// Keys only. Values must never be written to an audit log.
		describe: (a) => ({ app: a.app, keys: Object.keys(a.vars), restart: a.restart })
	}),
	'config.unset': defineOp({
		name: 'config.unset',
		mode: 'unary',
		mutating: true,
		timeoutMs: 10 * MINUTE,
		maxBuffer: 2 * MIB,
		argv: (a) => ['config:unset', ...(a.restart ? [] : ['--no-restart']), a.app, ...a.keys],
		describe: (a) => ({ app: a.app, keys: a.keys, restart: a.restart })
	}),

	'domains.report': defineOp({
		name: 'domains.report',
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * SECOND,
		maxBuffer: 2 * MIB,
		argv: (a) => ['domains:report', ...optApp(a)],
		describe: (a) => ({ app: a.app ?? null })
	}),
	'domains.add': defineOp({
		name: 'domains.add',
		mode: 'unary',
		mutating: true,
		timeoutMs: 2 * MINUTE,
		maxBuffer: MIB,
		argv: (a) => ['domains:add', a.app, ...a.domains],
		describe: (a) => ({ app: a.app, domains: a.domains })
	}),
	'domains.remove': defineOp({
		name: 'domains.remove',
		mode: 'unary',
		mutating: true,
		timeoutMs: 2 * MINUTE,
		maxBuffer: MIB,
		argv: (a) => ['domains:remove', a.app, ...a.domains],
		describe: (a) => ({ app: a.app, domains: a.domains })
	}),
	'domains.set': defineOp({
		name: 'domains.set',
		mode: 'unary',
		mutating: true,
		timeoutMs: 2 * MINUTE,
		maxBuffer: MIB,
		argv: (a) => ['domains:set', a.app, ...a.domains],
		describe: (a) => ({ app: a.app, domains: a.domains })
	}),

	'logs.tail': defineOp({
		name: 'logs.tail',
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * SECOND,
		maxBuffer: 8 * MIB,
		argv: (a) => ['logs', a.app, '-n', String(a.lines), ...(a.process ? ['-p', a.process] : [])],
		describe: (a) => ({ app: a.app, lines: a.lines, process: a.process ?? null })
	}),
	'logs.follow': defineOp({
		name: 'logs.follow',
		mode: 'stream',
		mutating: false,
		timeoutMs: 15 * MINUTE, // hard cap on stream lifetime
		maxBuffer: 0,
		argv: (a) => [
			'logs',
			a.app,
			'-t',
			'-n',
			String(a.lines),
			...(a.process ? ['-p', a.process] : [])
		],
		describe: (a) => ({ app: a.app, lines: a.lines, process: a.process ?? null })
	}),

	'service.list': defineOp({
		name: 'service.list',
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * SECOND,
		maxBuffer: MIB,
		argv: (a) => [`${a.plugin}:list`],
		describe: (a) => ({ plugin: a.plugin })
	}),
	'service.create': defineOp({
		name: 'service.create',
		mode: 'unary',
		mutating: true,
		timeoutMs: 10 * MINUTE,
		maxBuffer: 2 * MIB,
		argv: (a) => [`${a.plugin}:create`, a.name],
		describe: (a) => ({ plugin: a.plugin, name: a.name })
	}),
	'service.destroy': defineOp({
		name: 'service.destroy',
		mode: 'stream',
		mutating: true,
		timeoutMs: 5 * MINUTE,
		maxBuffer: 0,
		argv: (a) => [`${a.plugin}:destroy`, a.name, '--force'],
		describe: (a) => ({ plugin: a.plugin, name: a.name })
	}),
	'service.info': defineOp({
		name: 'service.info',
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * SECOND,
		maxBuffer: MIB,
		argv: (a) => [`${a.plugin}:info`, a.name],
		describe: (a) => ({ plugin: a.plugin, name: a.name })
	}),
	'service.logs': defineOp({
		name: 'service.logs',
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * SECOND,
		maxBuffer: 8 * MIB,
		// No `--tail`: a bounded snapshot only.
		argv: (a) => [`${a.plugin}:logs`, a.name, '-n', String(a.lines)],
		describe: (a) => ({ plugin: a.plugin, name: a.name, lines: a.lines })
	}),
	'service.link': defineOp({
		name: 'service.link',
		mode: 'unary',
		mutating: true,
		timeoutMs: 10 * MINUTE,
		maxBuffer: 2 * MIB,
		argv: (a) => [`${a.plugin}:link`, a.name, a.app],
		describe: (a) => ({ plugin: a.plugin, name: a.name, app: a.app })
	}),
	'service.unlink': defineOp({
		name: 'service.unlink',
		mode: 'unary',
		mutating: true,
		timeoutMs: 10 * MINUTE,
		maxBuffer: 2 * MIB,
		argv: (a) => [`${a.plugin}:unlink`, a.name, a.app],
		describe: (a) => ({ plugin: a.plugin, name: a.name, app: a.app })
	}),

	'certs.report': defineOp({
		name: 'certs.report',
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * SECOND,
		maxBuffer: 2 * MIB,
		argv: (a) => ['certs:report', ...optApp(a)],
		describe: (a) => ({ app: a.app ?? null })
	}),
	'letsencrypt.list': defineOp({
		name: 'letsencrypt.list',
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * SECOND,
		maxBuffer: MIB,
		argv: () => ['letsencrypt:list'],
		describe: () => ({})
	}),
	'letsencrypt.enable': defineOp({
		name: 'letsencrypt.enable',
		mode: 'unary',
		mutating: true,
		timeoutMs: 5 * MINUTE,
		maxBuffer: 2 * MIB,
		argv: (a) => ['letsencrypt:enable', a.app],
		describe: (a) => ({ app: a.app })
	}),
	'letsencrypt.disable': defineOp({
		name: 'letsencrypt.disable',
		mode: 'unary',
		mutating: true,
		timeoutMs: 2 * MINUTE,
		maxBuffer: MIB,
		argv: (a) => ['letsencrypt:disable', a.app],
		describe: (a) => ({ app: a.app })
	}),

	'nginx.show-config': defineOp({
		name: 'nginx.show-config',
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * SECOND,
		maxBuffer: 4 * MIB,
		argv: (a) => ['nginx:show-config', a.app],
		describe: (a) => ({ app: a.app })
	}),

	'docker.version': defineOp({
		name: 'docker.version',
		mode: 'unary',
		mutating: false,
		binary: 'docker',
		timeoutMs: 15 * SECOND,
		maxBuffer: MIB,
		argv: () => ['version', '--format', '{{json .}}'],
		describe: () => ({})
	}),
	'docker.ps': defineOp({
		name: 'docker.ps',
		mode: 'unary',
		mutating: false,
		binary: 'docker',
		timeoutMs: 30 * SECOND,
		maxBuffer: 8 * MIB,
		// Fixed format string — never caller-supplied.
		argv: () => ['ps', '-a', '--no-trunc', '--format', '{{json .}}'],
		describe: () => ({})
	}),
	'docker.inspect': defineOp({
		name: 'docker.inspect',
		mode: 'unary',
		mutating: false,
		binary: 'docker',
		timeoutMs: 30 * SECOND,
		maxBuffer: 8 * MIB,
		argv: (a) => ['inspect', a.container],
		describe: (a) => ({ container: a.container })
	}),
	'docker.stats': defineOp({
		name: 'docker.stats',
		mode: 'unary',
		mutating: false,
		binary: 'docker',
		timeoutMs: 30 * SECOND,
		maxBuffer: 4 * MIB,
		argv: (a) =>
			a.container
				? ['stats', '--no-stream', '--format', '{{json .}}', a.container]
				: ['stats', '--no-stream', '--format', '{{json .}}'],
		describe: (a) => ({ container: a.container ?? null })
	}),
	'docker.logs.tail': defineOp({
		name: 'docker.logs.tail',
		mode: 'unary',
		mutating: false,
		binary: 'docker',
		timeoutMs: 30 * SECOND,
		maxBuffer: 8 * MIB,
		argv: (a) => ['logs', '--tail', String(a.lines), a.container],
		describe: (a) => ({ container: a.container, lines: a.lines })
	}),
	'docker.logs.follow': defineOp({
		name: 'docker.logs.follow',
		mode: 'stream',
		mutating: false,
		binary: 'docker',
		timeoutMs: 15 * MINUTE,
		maxBuffer: 0,
		argv: (a) => ['logs', '-f', '--tail', String(a.lines), a.container],
		describe: (a) => ({ container: a.container, lines: a.lines })
	}),

	'host.ss': defineOp({
		name: 'host.ss',
		mode: 'unary',
		mutating: false,
		binary: 'ss',
		timeoutMs: 15 * SECOND,
		maxBuffer: 4 * MIB,
		// Fixed argv — never caller-supplied.
		argv: () => ['-tlnp'],
		describe: () => ({})
	})
};

const DOKKU_COMMAND = /^[a-z][a-z0-9-]*(?::[a-z][a-z0-9-]*)?$/;
const DOCKER_SUBCOMMAND = /^(?:version|ps|inspect|stats|logs)$/;
const MAX_ARGV_ELEMENT = 20_000;

/** Final defence-in-depth check on a built argv array. Throws on anything unexpected. */
export function assertSafeArgv(
	argv: readonly string[],
	binary: OperationBinary = 'dokku'
): void {
	if (!Array.isArray(argv) || argv.length === 0) throw new Error('Empty argv');
	if (binary === 'dokku') {
		if (!DOKKU_COMMAND.test(argv[0])) throw new Error('Invalid command name');
	} else if (binary === 'docker') {
		if (!DOCKER_SUBCOMMAND.test(argv[0])) throw new Error('Invalid docker subcommand');
	} else if (binary === 'ss') {
		if (argv.length !== 1 || argv[0] !== '-tlnp') throw new Error('Invalid ss argv');
	} else {
		throw new Error('Unknown binary');
	}
	for (const element of argv) {
		if (typeof element !== 'string') throw new Error('argv elements must be strings');
		if (element.length === 0) throw new Error('Empty argv element');
		if (element.length > MAX_ARGV_ELEMENT) throw new Error('argv element too long');
		if (element.includes('\0')) throw new Error('NUL in argv element');
	}
}

export interface BuiltOperation<K extends OperationName> {
	spec: OperationSpec<K>;
	args: OperationArgs<K>;
	argv: string[];
	binary: OperationBinary;
}

/** Validate `rawArgs`, then build and sanity-check argv. The ONLY way to obtain argv for an op. */
export function buildOperation<K extends OperationName>(
	op: K,
	rawArgs: unknown
): BuiltOperation<K> {
	const args = validateOperationArgs(op, rawArgs);
	const spec = OPERATIONS[op] as OperationSpec<K>;
	const argv = spec.argv(args);
	const binary = spec.binary ?? 'dokku';
	assertSafeArgv(argv, binary);
	return { spec, args, argv, binary };
}

export function buildArgv<K extends OperationName>(op: K, rawArgs: unknown): string[] {
	return buildOperation(op, rawArgs).argv;
}
