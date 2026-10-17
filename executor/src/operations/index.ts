/**
 * The executor's ALLOWLIST. Only operations defined here can ever run; there is no code path that
 * executes an arbitrary command or a caller-supplied binary. Each entry validates its own
 * arguments (see ../validators) and builds the argv array handed to `execFile`/`spawn`
 * (`shell: false`) with a fixed binary path (`dokku` / `docker` / `ss`).
 *
 * Dokku 0.38.31 syntax + read-only Docker/host probes.
 * See docs/SECURITY_MODEL.md for what is deliberately NOT here.
 */
import type { OperationBinary } from '../binaries.ts';
import * as v from '../validators/index.ts';

export interface OperationDef {
	mode: 'unary' | 'stream';
	mutating: boolean;
	timeoutMs: number;
	maxBuffer: number;
	/** Which fixed binary to invoke. Defaults to `dokku`. */
	binary?: OperationBinary;
	/** Validate raw args; returns the normalised params (throws ValidationError). */
	parse(args: unknown): Record<string, unknown>;
	/** argv for the selected binary, built from PARSED params only. */
	argv(params: Record<string, unknown>): string[];
	/** Audit-safe summary. MUST NOT contain secret values (env var values). */
	describe(params: Record<string, unknown>): Record<string, unknown>;
}

const S = 1000;
const M = 60 * S;
const MIB = 1024 * 1024;

/** Official Dokku datastore plugin repos — never accept a caller-supplied URL. */
const DATASTORE_PLUGIN_REPOS: Record<v.ServicePlugin, string> = {
	postgres: 'https://github.com/dokku/dokku-postgres.git',
	redis: 'https://github.com/dokku/dokku-redis.git',
	mysql: 'https://github.com/dokku/dokku-mysql.git',
	mariadb: 'https://github.com/dokku/dokku-mariadb.git'
};

// Small typed helpers so each op below stays readable.
const s = (p: Record<string, unknown>, k: string) => p[k] as string;
const sl = (p: Record<string, unknown>, k: string) => p[k] as string[];
const opt = (p: Record<string, unknown>, k: string) => (p[k] === undefined ? [] : [p[k] as string]);

const noArgs = (args: unknown) => v.exact(args, []);
const appOnly = (args: unknown) => ({ app: v.appName(v.exact(args, ['app']).app) });
const optionalApp = (args: unknown) => {
	const o = v.exact(args, [], ['app']);
	return o.app === undefined ? {} : { app: v.appName(o.app) };
};
const pluginName = (args: unknown) => {
	const o = v.exact(args, ['plugin', 'name'], ['app']);
	const p: Record<string, unknown> = {
		plugin: v.servicePlugin(o.plugin),
		name: v.serviceName(o.name)
	};
	if (o.app !== undefined) p.app = v.appName(o.app);
	return p;
};

function op(def: OperationDef): OperationDef {
	return def;
}

export const OPERATIONS: Readonly<Record<string, OperationDef>> = Object.freeze({
	version: op({
		mode: 'unary',
		mutating: false,
		timeoutMs: 10 * S,
		maxBuffer: MIB,
		parse: noArgs,
		argv: () => ['version'],
		describe: () => ({})
	}),
	report: op({
		mode: 'unary',
		mutating: false,
		timeoutMs: 60 * S,
		maxBuffer: 4 * MIB,
		parse: noArgs,
		argv: () => ['report'],
		describe: () => ({})
	}),
	'plugin.list': op({
		mode: 'unary',
		mutating: false,
		timeoutMs: 20 * S,
		maxBuffer: MIB,
		parse: noArgs,
		argv: () => ['plugin:list'],
		describe: () => ({})
	}),
	// Official datastore plugins only. URL is hardcoded here so callers cannot inject a repo.
	// Stream mode so install output can be shown live during long installs.
	'plugin.install': op({
		mode: 'stream',
		mutating: true,
		timeoutMs: 15 * M,
		maxBuffer: 0,
		parse: (args) => ({ plugin: v.servicePlugin(v.exact(args, ['plugin']).plugin) }),
		argv: (p) => {
			const plugin = s(p, 'plugin') as v.ServicePlugin;
			const url = DATASTORE_PLUGIN_REPOS[plugin];
			return ['plugin:install', url, plugin];
		},
		describe: (p) => ({ plugin: p.plugin })
	}),

	'apps.list': op({
		mode: 'unary',
		mutating: false,
		timeoutMs: 20 * S,
		maxBuffer: MIB,
		parse: noArgs,
		argv: () => ['apps:list'],
		describe: () => ({})
	}),
	'apps.exists': op({
		mode: 'unary',
		mutating: false,
		timeoutMs: 20 * S,
		maxBuffer: MIB,
		parse: appOnly,
		argv: (p) => ['apps:exists', s(p, 'app')],
		describe: (p) => ({ app: p.app })
	}),
	'apps.create': op({
		mode: 'stream',
		mutating: true,
		timeoutMs: 2 * M,
		maxBuffer: 0,
		parse: appOnly,
		argv: (p) => ['apps:create', s(p, 'app')],
		describe: (p) => ({ app: p.app })
	}),
	'apps.destroy': op({
		mode: 'stream',
		mutating: true,
		timeoutMs: 10 * M,
		maxBuffer: 0,
		parse: appOnly,
		argv: (p) => ['apps:destroy', s(p, 'app'), '--force'],
		describe: (p) => ({ app: p.app })
	}),

	'ps.report': op({
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * S,
		maxBuffer: 2 * MIB,
		parse: optionalApp,
		argv: (p) => ['ps:report', ...opt(p, 'app')],
		describe: (p) => ({ app: p.app ?? null })
	}),
	'ps.scale.show': op({
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * S,
		maxBuffer: MIB,
		parse: appOnly,
		argv: (p) => ['ps:scale', s(p, 'app')],
		describe: (p) => ({ app: p.app })
	}),
	'ps.scale.set': op({
		mode: 'unary',
		mutating: true,
		timeoutMs: 10 * M,
		maxBuffer: 2 * MIB,
		parse: (args) => {
			const o = v.exact(args, ['app', 'scale']);
			return { app: v.appName(o.app), scale: v.scaleMap(o.scale) };
		},
		argv: (p) => [
			'ps:scale',
			s(p, 'app'),
			...Object.entries(p.scale as Record<string, number>).map(([t, n]) => `${t}=${n}`)
		],
		describe: (p) => ({ app: p.app, scale: p.scale })
	}),
	'ps.restart': op({
		mode: 'unary',
		mutating: true,
		timeoutMs: 10 * M,
		maxBuffer: 2 * MIB,
		parse: (args) => {
			const o = v.exact(args, ['app'], ['process']);
			const p: Record<string, unknown> = { app: v.appName(o.app) };
			if (o.process !== undefined) p.process = v.processType(o.process);
			return p;
		},
		argv: (p) => ['ps:restart', s(p, 'app'), ...opt(p, 'process')],
		describe: (p) => ({ app: p.app, process: p.process ?? null })
	}),
	'ps.stop': op({
		mode: 'unary',
		mutating: true,
		timeoutMs: 5 * M,
		maxBuffer: MIB,
		parse: appOnly,
		argv: (p) => ['ps:stop', s(p, 'app')],
		describe: (p) => ({ app: p.app })
	}),
	'ps.start': op({
		mode: 'unary',
		mutating: true,
		timeoutMs: 10 * M,
		maxBuffer: 2 * MIB,
		parse: appOnly,
		argv: (p) => ['ps:start', s(p, 'app')],
		describe: (p) => ({ app: p.app })
	}),

	'ps.rebuild': op({
		mode: 'unary',
		mutating: true,
		timeoutMs: 15 * M,
		maxBuffer: 4 * MIB,
		parse: appOnly,
		argv: (p) => ['ps:rebuild', s(p, 'app')],
		describe: (p) => ({ app: p.app })
	}),

	'config.show': op({
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * S,
		maxBuffer: 2 * MIB,
		parse: appOnly,
		argv: (p) => ['config:show', s(p, 'app')],
		describe: (p) => ({ app: p.app })
	}),
	'config.get': op({
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * S,
		maxBuffer: MIB,
		parse: (args) => {
			const o = v.exact(args, ['app', 'key']);
			return { app: v.appName(o.app), key: v.envKey(o.key) };
		},
		argv: (p) => ['config:get', s(p, 'app'), s(p, 'key')],
		describe: (p) => ({ app: p.app, key: p.key })
	}),
	'config.set': op({
		mode: 'unary',
		mutating: true,
		timeoutMs: 10 * M,
		maxBuffer: 2 * MIB,
		parse: (args) => {
			const o = v.exact(args, ['app', 'vars'], ['restart']);
			return {
				app: v.appName(o.app),
				vars: v.envVars(o.vars),
				restart: v.bool(o.restart, 'restart', true)
			};
		},
		argv: (p) => [
			'config:set',
			...(p.restart ? [] : ['--no-restart']),
			s(p, 'app'),
			...Object.entries(p.vars as Record<string, string>).map(([k, val]) => `${k}=${val}`)
		],
		// KEYS ONLY - values are secrets and must never reach the audit log.
		describe: (p) => ({ app: p.app, keys: Object.keys(p.vars as object), restart: p.restart })
	}),
	'config.unset': op({
		mode: 'unary',
		mutating: true,
		timeoutMs: 10 * M,
		maxBuffer: 2 * MIB,
		parse: (args) => {
			const o = v.exact(args, ['app', 'keys'], ['restart']);
			return {
				app: v.appName(o.app),
				keys: v.envKeyList(o.keys),
				restart: v.bool(o.restart, 'restart', true)
			};
		},
		argv: (p) => [
			'config:unset',
			...(p.restart ? [] : ['--no-restart']),
			s(p, 'app'),
			...sl(p, 'keys')
		],
		describe: (p) => ({ app: p.app, keys: p.keys, restart: p.restart })
	}),

	'domains.report': op({
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * S,
		maxBuffer: 2 * MIB,
		parse: optionalApp,
		argv: (p) => ['domains:report', ...opt(p, 'app')],
		describe: (p) => ({ app: p.app ?? null })
	}),
	...Object.fromEntries(
		(['add', 'remove', 'set'] as const).map((verb) => [
			`domains.${verb}`,
			op({
				mode: 'unary',
				mutating: true,
				timeoutMs: 2 * M,
				maxBuffer: MIB,
				parse: (args) => {
					const o = v.exact(args, ['app', 'domains']);
					return { app: v.appName(o.app), domains: v.domainList(o.domains) };
				},
				argv: (p) => [`domains:${verb}`, s(p, 'app'), ...sl(p, 'domains')],
				describe: (p) => ({ app: p.app, domains: p.domains })
			})
		])
	),

	'logs.tail': op({
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * S,
		maxBuffer: 8 * MIB,
		parse: (args) => {
			const o = v.exact(args, ['app'], ['lines', 'process']);
			const p: Record<string, unknown> = { app: v.appName(o.app), lines: v.lines(o.lines) };
			if (o.process !== undefined) p.process = v.processType(o.process);
			return p;
		},
		argv: (p) => [
			'logs',
			s(p, 'app'),
			'-n',
			String(p.lines),
			...(p.process ? ['-p', s(p, 'process')] : [])
		],
		describe: (p) => ({ app: p.app, lines: p.lines, process: p.process ?? null })
	}),
	'logs.follow': op({
		mode: 'stream',
		mutating: false,
		timeoutMs: 15 * M,
		maxBuffer: 0,
		parse: (args) => {
			const o = v.exact(args, ['app'], ['lines', 'process']);
			const p: Record<string, unknown> = { app: v.appName(o.app), lines: v.lines(o.lines) };
			if (o.process !== undefined) p.process = v.processType(o.process);
			return p;
		},
		argv: (p) => [
			'logs',
			s(p, 'app'),
			'-t',
			'-n',
			String(p.lines),
			...(p.process ? ['-p', s(p, 'process')] : [])
		],
		describe: (p) => ({ app: p.app, lines: p.lines, process: p.process ?? null })
	}),

	'service.list': op({
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * S,
		maxBuffer: MIB,
		parse: (args) => ({ plugin: v.servicePlugin(v.exact(args, ['plugin']).plugin) }),
		argv: (p) => [`${s(p, 'plugin')}:list`],
		describe: (p) => ({ plugin: p.plugin })
	}),
	'service.create': op({
		mode: 'unary',
		mutating: true,
		timeoutMs: 10 * M,
		maxBuffer: 2 * MIB,
		parse: (args) => {
			v.exact(args, ['plugin', 'name']);
			return pluginName(args);
		},
		argv: (p) => [`${s(p, 'plugin')}:create`, s(p, 'name')],
		describe: (p) => ({ plugin: p.plugin, name: p.name })
	}),
	'service.destroy': op({
		mode: 'stream',
		mutating: true,
		timeoutMs: 5 * M,
		maxBuffer: 0,
		parse: (args) => {
			v.exact(args, ['plugin', 'name']);
			return pluginName(args);
		},
		argv: (p) => [`${s(p, 'plugin')}:destroy`, s(p, 'name'), '--force'],
		describe: (p) => ({ plugin: p.plugin, name: p.name })
	}),
	'service.info': op({
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * S,
		maxBuffer: MIB,
		parse: (args) => {
			v.exact(args, ['plugin', 'name']);
			return pluginName(args);
		},
		argv: (p) => [`${s(p, 'plugin')}:info`, s(p, 'name')],
		describe: (p) => ({ plugin: p.plugin, name: p.name })
	}),
	'service.logs': op({
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * S,
		maxBuffer: 8 * MIB,
		parse: (args) => {
			const o = v.exact(args, ['plugin', 'name'], ['lines']);
			return {
				plugin: v.servicePlugin(o.plugin),
				name: v.serviceName(o.name),
				lines: v.lines(o.lines)
			};
		},
		// No `--tail`: a bounded snapshot only.
		argv: (p) => [`${s(p, 'plugin')}:logs`, s(p, 'name'), '-n', String(p.lines)],
		describe: (p) => ({ plugin: p.plugin, name: p.name, lines: p.lines })
	}),
	'service.link': op({
		mode: 'unary',
		mutating: true,
		timeoutMs: 10 * M,
		maxBuffer: 2 * MIB,
		parse: (args) => {
			v.exact(args, ['plugin', 'name', 'app']);
			return pluginName(args);
		},
		argv: (p) => [`${s(p, 'plugin')}:link`, s(p, 'name'), s(p, 'app')],
		describe: (p) => ({ plugin: p.plugin, name: p.name, app: p.app })
	}),
	'service.unlink': op({
		mode: 'unary',
		mutating: true,
		timeoutMs: 10 * M,
		maxBuffer: 2 * MIB,
		parse: (args) => {
			v.exact(args, ['plugin', 'name', 'app']);
			return pluginName(args);
		},
		argv: (p) => [`${s(p, 'plugin')}:unlink`, s(p, 'name'), s(p, 'app')],
		describe: (p) => ({ plugin: p.plugin, name: p.name, app: p.app })
	}),

	'certs.report': op({
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * S,
		maxBuffer: 2 * MIB,
		parse: optionalApp,
		argv: (p) => ['certs:report', ...opt(p, 'app')],
		describe: (p) => ({ app: p.app ?? null })
	}),
	'letsencrypt.list': op({
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * S,
		maxBuffer: MIB,
		parse: noArgs,
		argv: () => ['letsencrypt:list'],
		describe: () => ({})
	}),
	'letsencrypt.enable': op({
		mode: 'unary',
		mutating: true,
		timeoutMs: 5 * M,
		maxBuffer: 2 * MIB,
		parse: appOnly,
		argv: (p) => ['letsencrypt:enable', s(p, 'app')],
		describe: (p) => ({ app: p.app })
	}),
	'letsencrypt.disable': op({
		mode: 'unary',
		mutating: true,
		timeoutMs: 2 * M,
		maxBuffer: MIB,
		parse: appOnly,
		argv: (p) => ['letsencrypt:disable', s(p, 'app')],
		describe: (p) => ({ app: p.app })
	}),

	'nginx.show-config': op({
		mode: 'unary',
		mutating: false,
		timeoutMs: 30 * S,
		maxBuffer: 4 * MIB,
		parse: appOnly,
		argv: (p) => ['nginx:show-config', s(p, 'app')],
		describe: (p) => ({ app: p.app })
	}),

	'docker.version': op({
		mode: 'unary',
		mutating: false,
		binary: 'docker',
		timeoutMs: 15 * S,
		maxBuffer: MIB,
		parse: noArgs,
		argv: () => ['version', '--format', '{{json .}}'],
		describe: () => ({})
	}),
	'docker.ps': op({
		mode: 'unary',
		mutating: false,
		binary: 'docker',
		timeoutMs: 30 * S,
		maxBuffer: 8 * MIB,
		parse: noArgs,
		argv: () => ['ps', '-a', '--no-trunc', '--format', '{{json .}}'],
		describe: () => ({})
	}),
	'docker.inspect': op({
		mode: 'unary',
		mutating: false,
		binary: 'docker',
		timeoutMs: 30 * S,
		maxBuffer: 8 * MIB,
		parse: (args) => ({ container: v.containerRef(v.exact(args, ['container']).container) }),
		argv: (p) => ['inspect', s(p, 'container')],
		describe: (p) => ({ container: p.container })
	}),
	'docker.stats': op({
		mode: 'unary',
		mutating: false,
		binary: 'docker',
		timeoutMs: 30 * S,
		maxBuffer: 4 * MIB,
		parse: (args) => {
			const o = v.exact(args, [], ['container']);
			return o.container === undefined
				? {}
				: { container: v.containerRef(o.container) };
		},
		argv: (p) =>
			p.container
				? ['stats', '--no-stream', '--format', '{{json .}}', s(p, 'container')]
				: ['stats', '--no-stream', '--format', '{{json .}}'],
		describe: (p) => ({ container: p.container ?? null })
	}),
	'docker.logs.tail': op({
		mode: 'unary',
		mutating: false,
		binary: 'docker',
		timeoutMs: 30 * S,
		maxBuffer: 8 * MIB,
		parse: (args) => {
			const o = v.exact(args, ['container'], ['lines']);
			return { container: v.containerRef(o.container), lines: v.lines(o.lines) };
		},
		argv: (p) => ['logs', '--tail', String(p.lines), s(p, 'container')],
		describe: (p) => ({ container: p.container, lines: p.lines })
	}),
	'docker.logs.follow': op({
		mode: 'stream',
		mutating: false,
		binary: 'docker',
		timeoutMs: 15 * M,
		maxBuffer: 0,
		parse: (args) => {
			const o = v.exact(args, ['container'], ['lines']);
			return { container: v.containerRef(o.container), lines: v.lines(o.lines) };
		},
		argv: (p) => ['logs', '-f', '--tail', String(p.lines), s(p, 'container')],
		describe: (p) => ({ container: p.container, lines: p.lines })
	}),

	'host.ss': op({
		mode: 'unary',
		mutating: false,
		binary: 'ss',
		timeoutMs: 15 * S,
		maxBuffer: 4 * MIB,
		parse: noArgs,
		argv: () => ['-tlnp'],
		describe: () => ({})
	})
});

export function isAllowedOperation(name: unknown): name is string {
	return typeof name === 'string' && Object.hasOwn(OPERATIONS, name);
}

const DOKKU_COMMAND = /^[a-z][a-z0-9-]*(?::[a-z][a-z0-9-]*)?$/;
const DOCKER_SUBCOMMAND = /^(?:version|ps|inspect|stats|logs)$/;

/** Final sanity check on argv before it is handed to the OS. */
export function assertSafeArgv(
	argv: readonly string[],
	binary: OperationBinary = 'dokku'
): void {
	if (argv.length === 0) throw new Error('invalid command');
	if (binary === 'dokku') {
		if (!DOKKU_COMMAND.test(argv[0])) throw new Error('invalid command');
	} else if (binary === 'docker') {
		if (!DOCKER_SUBCOMMAND.test(argv[0])) throw new Error('invalid docker subcommand');
	} else if (binary === 'ss') {
		if (argv.length !== 1 || argv[0] !== '-tlnp') throw new Error('invalid ss argv');
	} else {
		throw new Error('unknown binary');
	}
	for (const el of argv) {
		if (typeof el !== 'string' || el.length === 0 || el.length > 20_000 || el.includes('\0')) {
			throw new Error('invalid argv element');
		}
	}
}

export interface PreparedOperation {
	def: OperationDef;
	params: Record<string, unknown>;
	argv: string[];
	binary: OperationBinary;
}

/** Look up, validate and build. Throws ValidationError / Error('operation not allowed'). */
export function prepareOperation(name: unknown, args: unknown): PreparedOperation {
	if (!isAllowedOperation(name)) throw new Error('operation not allowed');
	const def = OPERATIONS[name];
	const params = def.parse(args);
	const argv = def.argv(params);
	const binary = def.binary ?? 'dokku';
	assertSafeArgv(argv, binary);
	return { def, params, argv, binary };
}
