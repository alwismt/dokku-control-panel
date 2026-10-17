/**
 * ============================================================================================
 *  DEVELOPMENT-ONLY FIXTURES.  PRODUCTION MUST NEVER USE THIS MODULE'S DATA.
 * ============================================================================================
 *
 * A stateful, in-memory fake of the Dokku CLI that emits output in the same text formats the real
 * `dokku` produces, so that the real parsers in `dokku/*.ts` are exercised during development
 * and in tests without a Dokku host.
 *
 * Gating: fixtures are available ONLY when BOTH are true:
 *   1. `USE_FIXTURES` is exactly `true`
 *   2. `NODE_ENV` is not `production`
 * `createFixtureExecutor()` throws `FixturesDisabledError` otherwise, so a misconfigured
 * production deployment fails closed (real Dokku, or an error) and can never silently serve
 * fake data. This module has no access to the environment itself: the caller supplies both
 * inputs, which keeps the gate unit-testable.
 */
import type { ExecResult, StreamHandle, StreamHandlers } from '$lib/server/executor/types.ts';
import type { OperationName } from '$lib/server/executor/validation.ts';

export interface FixtureGateInput {
	/** Parsed value of the USE_FIXTURES env var. Only the boolean `true` enables fixtures. */
	useFixtures: unknown;
	nodeEnv: string | undefined;
}

/** The one and only gate. `true` strictly requires `USE_FIXTURES === true` and a non-production env. */
export function isFixtureModeAllowed(input: FixtureGateInput): boolean {
	return input.useFixtures === true && input.nodeEnv !== 'production';
}

export class FixturesDisabledError extends Error {
	constructor() {
		super('Fixtures are disabled (require USE_FIXTURES=true and NODE_ENV != production)');
		this.name = 'FixturesDisabledError';
	}
}

export interface FixtureExecutor {
	run(op: OperationName, args: Record<string, unknown>): ExecResult;
	stream(op: OperationName, args: Record<string, unknown>, handlers: StreamHandlers): StreamHandle;
	/** Restore the initial dataset (tests). */
	reset(): void;
}

interface FixtureApp {
	created: string;
	deployed: boolean;
	running: boolean;
	scale: Record<string, number>;
	domains: string[];
	config: Record<string, string>;
	ssl: { enabled: boolean; expiresAt: string | null };
}

interface FixtureState {
	apps: Map<string, FixtureApp>;
	// plugin -> service name -> linked apps
	services: Record<string, Map<string, Set<string>>>;
	/** Datastore plugins present in `plugin:list` (mutable via plugin.install). */
	datastorePlugins: Set<string>;
}

const FIXTURE_CORE_PLUGINS = [
	['00_dokku-standard', '0.38.31', 'dokku core standard plugin'],
	['20_events', '0.38.31', 'dokku core events logging plugin'],
	['letsencrypt', '0.9.4', "Automated installation of let's encrypt TLS certificates"]
] as const;

const DATASTORE_PLUGIN_META: Record<string, [string, string]> = {
	postgres: ['1.41.0', 'dokku postgres service plugin'],
	redis: ['1.40.0', 'dokku redis service plugin'],
	mysql: ['1.40.0', 'dokku mysql service plugin'],
	mariadb: ['1.40.0', 'dokku mariadb service plugin']
};

function initialState(): FixtureState {
	const apps = new Map<string, FixtureApp>();
	apps.set('web-frontend', {
		created: '2026-01-12T09:30:00Z',
		deployed: true,
		running: true,
		scale: { web: 2 },
		domains: ['app.example.com', 'www.example.com'],
		config: {
			NODE_ENV: 'production',
			PORT: '5000',
			DATABASE_URL: 'postgres://u:fixture-pass@db:5432/web'
		},
		ssl: { enabled: true, expiresAt: '2027-01-02 10:00:00' }
	});
	apps.set('api-service', {
		created: '2026-02-03T14:00:00Z',
		deployed: true,
		running: true,
		scale: { web: 1, worker: 2 },
		domains: ['api.example.com'],
		config: { API_TOKEN: 'fixture-token', LOG_LEVEL: 'info' },
		ssl: { enabled: false, expiresAt: null }
	});
	apps.set('staging-site', {
		created: '2026-03-20T08:15:00Z',
		deployed: true,
		running: false,
		scale: { web: 0 },
		domains: ['staging.example.com'],
		config: { NODE_ENV: 'staging' },
		ssl: { enabled: false, expiresAt: null }
	});
	apps.set('fresh-app', {
		created: '2026-10-15T20:00:00Z',
		deployed: false,
		running: false,
		scale: {},
		domains: [],
		config: {},
		ssl: { enabled: false, expiresAt: null }
	});
	// Dokku app created for domains/proxy only — never deployed via Dokku.
	apps.set('mailcow', {
		created: '2026-09-01T12:00:00Z',
		deployed: false,
		running: false,
		scale: {},
		domains: ['mail.example.com'],
		config: {},
		ssl: { enabled: false, expiresAt: null }
	});
	return {
		apps,
		services: {
			postgres: new Map([['main-db', new Set(['web-frontend'])]]),
			redis: new Map([['cache', new Set(['web-frontend', 'api-service'])]])
		},
		datastorePlugins: new Set(['postgres', 'redis'])
	};
}

const ok = (stdout = '', stderr = ''): ExecResult => ({
	ok: true,
	exitCode: 0,
	stdout,
	stderr,
	timedOut: false,
	truncated: false,
	durationMs: 1
});
const fail = (stderr: string, exitCode = 1): ExecResult => ({
	ok: false,
	exitCode,
	stdout: '',
	stderr,
	timedOut: false,
	truncated: false,
	durationMs: 1
});
const notFound = (app: string) => fail(` !     App ${app} does not exist`);

const row = (key: string, value: string) => `       ${`${key}:`.padEnd(30)} ${value}`;

export function createFixtureExecutor(gate: FixtureGateInput): FixtureExecutor {
	if (!isFixtureModeAllowed(gate)) throw new FixturesDisabledError();

	let state = initialState();

	const getApp = (name: unknown) => state.apps.get(String(name));

	function psReportBlock(name: string, app: FixtureApp): string {
		const total = Object.values(app.scale).reduce((a, b) => a + b, 0);
		return [
			`=====> ${name} ps information`,
			row('Deployed', String(app.deployed)),
			row('Processes', String(app.running ? total : 0)),
			row('Ps can scale', 'true'),
			row('Ps computed procfile path', 'Procfile'),
			row('Ps restart policy', 'on-failure:10'),
			row('Restore', 'true'),
			row('Running', String(app.running))
		].join('\n');
	}

	function domainsBlock(name: string, app: FixtureApp): string {
		return [
			`=====> ${name} domains information`,
			row('Domains app enabled', 'true'),
			row('Domains app vhosts', app.domains.join(' ')),
			row('Domains global enabled', 'true'),
			row('Domains global vhosts', 'example.com')
		].join('\n');
	}

	function sslBlock(name: string, app: FixtureApp): string {
		return [
			`=====> ${name} ssl information`,
			row('Ssl dir', `/home/dokku/${name}/tls`),
			row('Ssl enabled', String(app.ssl.enabled)),
			row('Ssl hostnames', app.ssl.enabled ? app.domains.join(' ') : ''),
			row('Ssl expires at', app.ssl.expiresAt ?? ''),
			row('Ssl issuer', app.ssl.enabled ? "Let's Encrypt" : ''),
			row('Ssl starts at', app.ssl.enabled ? '2026-10-04 10:00:00' : ''),
			row('Ssl subject', app.ssl.enabled ? `CN=${app.domains[0] ?? name}` : ''),
			row('Ssl verified', app.ssl.enabled ? 'true' : '')
		].join('\n');
	}

	function reportFor(
		args: Record<string, unknown>,
		block: (name: string, app: FixtureApp) => string
	): ExecResult {
		if (args.app) {
			const app = getApp(args.app);
			return app ? ok(block(String(args.app), app) + '\n') : notFound(String(args.app));
		}
		return ok([...state.apps].map(([name, app]) => block(name, app)).join('\n') + '\n');
	}

	function pluginMap(plugin: unknown): Map<string, Set<string>> | undefined {
		return state.services[String(plugin)];
	}

	function run(op: OperationName, args: Record<string, unknown>): ExecResult {
		switch (op) {
			case 'version':
				return ok('dokku version 0.38.31\n');
			case 'report':
				return ok([...state.apps].map(([name, app]) => psReportBlock(name, app)).join('\n') + '\n');
			case 'plugin.list': {
				const datastoreRows = [...state.datastorePlugins]
					.sort()
					.flatMap((name) => {
						const meta = DATASTORE_PLUGIN_META[name];
						return meta
							? [`  ${name.padEnd(20)} ${meta[0].padEnd(8)} enabled    ${meta[1]}`]
							: [];
					});
				return ok(
					[
						...FIXTURE_CORE_PLUGINS.map(
							([n, v, d]) => `  ${n.padEnd(20)} ${v.padEnd(8)} enabled    ${d}`
						),
						...datastoreRows
					].join('\n') + '\n'
				);
			}
			case 'plugin.install':
				return fail('plugin.install is a stream operation');

			case 'apps.list':
				return ok(`=====> My Apps\n${[...state.apps.keys()].join('\n')}\n`);
			case 'apps.exists':
				return getApp(args.app) ? ok() : notFound(String(args.app));
			case 'apps.create':
				return fail('apps.create is a stream operation');
			case 'apps.destroy':
				return fail('apps.destroy is a stream operation');

			case 'ps.report':
				return reportFor(args, psReportBlock);
			case 'ps.scale.show': {
				const app = getApp(args.app);
				if (!app) return notFound(String(args.app));
				const lines = [
					`-----> Scaling for ${String(args.app)}`,
					'-----> proctype           qty',
					'-----> --------           ---',
					...Object.entries(app.scale).map(([t, q]) => `-----> ${t.padEnd(18)} ${q}`)
				];
				return ok(lines.join('\n') + '\n');
			}
			case 'ps.scale.set': {
				const app = getApp(args.app);
				if (!app) return notFound(String(args.app));
				Object.assign(app.scale, args.scale as Record<string, number>);
				app.deployed = true;
				app.running = Object.values(app.scale).some((q) => q > 0);
				return ok('', `-----> Scaling ${String(args.app)} processes\n`);
			}
			case 'ps.rebuild': {
				const app = getApp(args.app);
				if (!app) return notFound(String(args.app));
				if (!app.deployed) return fail(` !     App ${String(args.app)} has not been deployed`);
				if (Object.keys(app.scale).length === 0) app.scale = { web: 1 };
				app.running = Object.values(app.scale).some((q) => q > 0);
				return ok(
					'',
					`-----> Cloning ${String(args.app)} from the last deployed source\n-----> Building ${String(args.app)} from herokuish\n-----> Releasing ${String(args.app)}\n=====> Application deployed\n`
				);
			}
			case 'ps.restart':
			case 'ps.start': {
				const app = getApp(args.app);
				if (!app) return notFound(String(args.app));
				if (!app.deployed) return fail(` !     App ${String(args.app)} has not been deployed`);
				if (Object.keys(app.scale).length === 0) app.scale = { web: 1 };
				else if (Object.values(app.scale).every((q) => q === 0))
					app.scale = { ...app.scale, web: 1 };
				app.running = true;
				return ok('', `-----> Restarting ${String(args.app)}\n`);
			}
			case 'ps.stop': {
				const app = getApp(args.app);
				if (!app) return notFound(String(args.app));
				app.running = false;
				return ok('', `-----> Stopping ${String(args.app)}\n`);
			}

			case 'config.show': {
				const app = getApp(args.app);
				if (!app) return notFound(String(args.app));
				const body = Object.entries(app.config)
					.map(([k, v]) => `${`${k}:`.padEnd(24)} ${v}`)
					.join('\n');
				return ok(`=====> ${String(args.app)} env vars\n${body}${body ? '\n' : ''}`);
			}
			case 'config.get': {
				const app = getApp(args.app);
				if (!app) return notFound(String(args.app));
				const value = app.config[String(args.key)];
				return value === undefined ? fail('', 1) : ok(value + '\n');
			}
			case 'config.set': {
				const app = getApp(args.app);
				if (!app) return notFound(String(args.app));
				Object.assign(app.config, args.vars as Record<string, string>);
				return ok('', '-----> Setting config vars\n');
			}
			case 'config.unset': {
				const app = getApp(args.app);
				if (!app) return notFound(String(args.app));
				for (const key of args.keys as string[]) delete app.config[key];
				return ok('', '-----> Unsetting config vars\n');
			}

			case 'domains.report':
				return reportFor(args, domainsBlock);
			case 'domains.add': {
				const app = getApp(args.app);
				if (!app) return notFound(String(args.app));
				for (const d of args.domains as string[]) if (!app.domains.includes(d)) app.domains.push(d);
				return ok('', '-----> Added domains\n');
			}
			case 'domains.remove': {
				const app = getApp(args.app);
				if (!app) return notFound(String(args.app));
				const remove = new Set(args.domains as string[]);
				app.domains = app.domains.filter((d) => !remove.has(d));
				return ok('', '-----> Removed domains\n');
			}
			case 'domains.set': {
				const app = getApp(args.app);
				if (!app) return notFound(String(args.app));
				app.domains = [...new Set(args.domains as string[])];
				return ok('', '-----> Set domains\n');
			}

			case 'logs.tail': {
				const app = getApp(args.app);
				if (!app) return notFound(String(args.app));
				const n = Math.min(Number(args.lines) || 100, 50);
				const lines = Array.from({ length: n }, (_, i) => fixtureLogLine(String(args.app), i - n));
				return ok(lines.join('\n') + '\n');
			}
			case 'logs.follow':
				return fail('logs.follow is a stream operation');

			case 'service.list': {
				const map = pluginMap(args.plugin);
				if (!map) return fail(` !     Command ${String(args.plugin)}:list not found`);
				const title = String(args.plugin).replace(/^./, (c) => c.toUpperCase());
				if (map.size === 0) return ok('', ` !     There are no ${title} services\n`);
				return ok(`=====> ${title} services\n${[...map.keys()].join('\n')}\n`);
			}
			case 'service.create': {
				const map = pluginMap(args.plugin);
				if (!map) return fail(` !     Command ${String(args.plugin)}:create not found`);
				const name = String(args.name);
				if (map.has(name))
					return fail(` !     ${String(args.plugin)} service ${name} already exists`);
				map.set(name, new Set());
				return ok('', `-----> Starting container\n       Waiting for container to be ready\n`);
			}
			case 'service.destroy':
				return fail('service.destroy is a stream operation');
			case 'service.info': {
				const map = pluginMap(args.plugin);
				const links = map?.get(String(args.name));
				if (!map || !links) return fail(` !     service ${String(args.name)} does not exist`);
				const plugin = String(args.plugin);
				return ok(
					[
						row('Config dir', `/var/lib/dokku/services/${plugin}/${String(args.name)}/config`),
						row('Data dir', `/var/lib/dokku/services/${plugin}/${String(args.name)}/data`),
						row(
							'Dsn',
							`${plugin}://user:fixture-pass@dokku-${plugin}-${String(args.name)}:5432/${String(args.name)}`
						),
						row('Exposed ports', '-'),
						row('Id', 'f00dfeed'),
						row('Internal ip', '172.17.0.5'),
						row('Links', [...links].join(' ') || '-'),
						row('Status', 'running'),
						row('Version', `${plugin}:latest`)
					].join('\n') + '\n'
				);
			}
			case 'service.logs': {
				const map = pluginMap(args.plugin);
				if (!map?.has(String(args.name)))
					return fail(` !     service ${String(args.name)} does not exist`);
				const plugin = String(args.plugin);
				const n = Math.min(Number(args.lines) || 100, 50);
				const lines = Array.from({ length: n }, (_, i) => {
					const ts = new Date(Date.now() + (i - n) * 5000).toISOString();
					return `${ts} [${plugin}] fixture log line ${i + 1}: connection received from 172.17.0.${(i % 9) + 2}`;
				});
				return ok(lines.join('\n') + '\n');
			}
			case 'service.link':
			case 'service.unlink': {
				const map = pluginMap(args.plugin);
				const links = map?.get(String(args.name));
				if (!links) return fail(` !     service ${String(args.name)} does not exist`);
				if (!getApp(args.app)) return notFound(String(args.app));
				if (op === 'service.link') links.add(String(args.app));
				else links.delete(String(args.app));
				return ok();
			}

			case 'certs.report':
				return reportFor(args, sslBlock);
			case 'letsencrypt.list': {
				const header =
					'-----> App name           Certificate Expiry        Time before expiry        Time before renewal';
				const rows = [...state.apps]
					.filter(([, a]) => a.ssl.enabled)
					.map(
						([n, a]) =>
							`${n.padEnd(25)} ${(a.ssl.expiresAt ?? '').padEnd(25)} 79d, 1h                   49d`
					);
				return ok([header, ...rows].join('\n') + '\n');
			}
			case 'letsencrypt.enable': {
				const app = getApp(args.app);
				if (!app) return notFound(String(args.app));
				if (app.domains.length === 0) return fail(' !     No domains set for app');
				app.ssl = { enabled: true, expiresAt: '2027-01-14 10:00:00' };
				return ok('', '-----> Enabling letsencrypt...\n');
			}
			case 'letsencrypt.disable': {
				const app = getApp(args.app);
				if (!app) return notFound(String(args.app));
				app.ssl = { enabled: false, expiresAt: null };
				return ok();
			}

			case 'nginx.show-config': {
				const app = getApp(args.app);
				if (!app) return notFound(String(args.app));
				if (String(args.app) === 'mailcow') {
					return ok(FIXTURE_MAILCOW_NGINX);
				}
				if (!app.deployed && app.domains.length === 0) {
					return fail(` !     No nginx config for ${String(args.app)}`);
				}
				const serverNames = app.domains.length ? app.domains.join(' ') : `${args.app}.example.com`;
				const upstream = app.deployed ? '127.0.0.1:5000' : '127.0.0.1:5000';
				return ok(`server {
  listen      80;
  server_name ${serverNames};
  location / {
    proxy_pass http://${upstream};
  }
}
`);
			}

			case 'docker.version':
				return ok(JSON.stringify({ Server: { Version: '27.0.0' } }) + '\n');
			case 'docker.ps':
				return ok(FIXTURE_DOCKER_PS);
			case 'docker.inspect': {
				const id = String(args.container);
				const row = FIXTURE_CONTAINERS.find(
					(c) => c.id === id || c.id.startsWith(id) || c.name === id
				);
				if (!row) return fail(`Error: No such object: ${id}`);
				return ok(JSON.stringify([row.inspect]) + '\n');
			}
			case 'docker.stats':
				return ok(
					JSON.stringify({
						Name: String(args.container ?? 'nginx-mailcow'),
						CPUPerc: '0.10%',
						MemUsage: '32MiB / 2GiB'
					}) + '\n'
				);
			case 'docker.logs.tail': {
				const n = Math.min(Number(args.lines) || 100, 50);
				const name = String(args.container);
				const lines = Array.from(
					{ length: n },
					(_, i) =>
						`${new Date(Date.now() + (i - n) * 1000).toISOString()} [${name}] fixture container log ${i + 1}`
				);
				return ok(lines.join('\n') + '\n');
			}
			case 'docker.logs.follow':
				return fail('docker.logs.follow is a stream operation');
			case 'host.ss':
				return ok(FIXTURE_SS);

			default: {
				const exhaustive: never = op;
				return fail(`Unsupported operation ${String(exhaustive)}`);
			}
		}
	}

	function stream(
		op: OperationName,
		args: Record<string, unknown>,
		handlers: StreamHandlers
	): StreamHandle {
		let closed = false;
		// eslint-disable-next-line prefer-const
		let timer: ReturnType<typeof setInterval> | undefined;
		const finish: StreamHandlers['onEnd'] = (info) => {
			if (closed) return;
			closed = true;
			clearInterval(timer);
			handlers.onEnd(info);
		};
		if (op === 'plugin.install') {
			const plugin = String(args.plugin);
			queueMicrotask(() => {
				if (closed) return;
				handlers.onData({
					stream: 'stderr',
					data: `-----> Installing ${plugin} plugin...\n`
				});
				if (!DATASTORE_PLUGIN_META[plugin]) {
					handlers.onData({
						stream: 'stderr',
						data: ` !     Unsupported plugin ${plugin}\n`
					});
					finish({ exitCode: 1, reason: 'exit' });
					return;
				}
				state.datastorePlugins.add(plugin);
				if (!state.services[plugin]) state.services[plugin] = new Map();
				handlers.onData({
					stream: 'stderr',
					data: `-----> Cloning ${plugin} from https://github.com/dokku/dokku-${plugin}.git\n-----> Plugin ${plugin} enabled\n`
				});
				finish({ exitCode: 0, reason: 'exit' });
			});
			return {
				close() {
					finish({ exitCode: null, reason: 'closed' });
				}
			};
		}

		if (op === 'apps.create') {
			const name = String(args.app);
			queueMicrotask(() => {
				if (closed) return;
				if (state.apps.has(name)) {
					handlers.onData({ stream: 'stderr', data: ' !     Name is already taken\n' });
					finish({ exitCode: 1, reason: 'exit' });
					return;
				}
				state.apps.set(name, {
					created: new Date().toISOString(),
					deployed: false,
					running: false,
					scale: {},
					domains: [],
					config: {},
					ssl: { enabled: false, expiresAt: null }
				});
				handlers.onData({
					stream: 'stderr',
					data: `-----> Creating ${name}...\n-----> Creating new app virtual host file for ${name}\n`
				});
				finish({ exitCode: 0, reason: 'exit' });
			});
			return {
				close() {
					finish({ exitCode: null, reason: 'closed' });
				}
			};
		}

		if (op === 'apps.destroy') {
			const name = String(args.app);
			queueMicrotask(() => {
				if (closed) return;
				if (!state.apps.delete(name)) {
					handlers.onData({
						stream: 'stderr',
						data: ` !     App ${name} does not exist\n`
					});
					finish({ exitCode: 1, reason: 'exit' });
					return;
				}
				for (const map of Object.values(state.services))
					for (const links of map.values()) links.delete(name);
				handlers.onData({
					stream: 'stderr',
					data: `-----> Destroying ${name} (including all add-ons)\n`
				});
				finish({ exitCode: 0, reason: 'exit' });
			});
			return {
				close() {
					finish({ exitCode: null, reason: 'closed' });
				}
			};
		}

		if (op === 'service.destroy') {
			const plugin = String(args.plugin);
			const name = String(args.name);
			queueMicrotask(() => {
				if (closed) return;
				const map = pluginMap(plugin);
				if (!map?.delete(name)) {
					handlers.onData({
						stream: 'stderr',
						data: ` !     service ${name} does not exist\n`
					});
					finish({ exitCode: 1, reason: 'exit' });
					return;
				}
				handlers.onData({
					stream: 'stderr',
					data: `-----> Destroying ${plugin} service ${name}\n-----> ${plugin} container deleted\n`
				});
				finish({ exitCode: 0, reason: 'exit' });
			});
			return {
				close() {
					finish({ exitCode: null, reason: 'closed' });
				}
			};
		}

		if (op === 'docker.logs.follow') {
			const name = String(args.container);
			let i = 0;
			queueMicrotask(() => {
				for (; i < Math.min(Number(args.lines) || 10, 10); i++) {
					if (closed) return;
					handlers.onData({
						stream: 'stdout',
						data: `${new Date().toISOString()} [${name}] fixture container log ${i + 1}\n`
					});
				}
			});
			timer = setInterval(() => {
				handlers.onData({
					stream: 'stdout',
					data: `${new Date().toISOString()} [${name}] fixture container log ${++i}\n`
				});
			}, 1000);
			timer.unref?.();
			return { close: () => finish({ exitCode: null, reason: 'closed' }) };
		}

		if (op !== 'logs.follow' || !getApp(args.app)) {
			queueMicrotask(() => finish({ exitCode: 1, reason: 'exit' }));
			return { close() {} };
		}
		const app = String(args.app);
		let i = 0;
		queueMicrotask(() => {
			for (; i < Math.min(Number(args.lines) || 10, 10); i++) {
				if (closed) return;
				handlers.onData({ stream: 'stdout', data: fixtureLogLine(app, i - 10) + '\n' });
			}
		});
		timer = setInterval(() => {
			handlers.onData({ stream: 'stdout', data: fixtureLogLine(app, i++) + '\n' });
		}, 1000);
		timer.unref?.();
		return { close: () => finish({ exitCode: null, reason: 'closed' }) };
	}

	return {
		run,
		stream,
		reset() {
			state = initialState();
		}
	};
}

function fixtureLogLine(app: string, offsetSeconds: number): string {
	const ts = new Date(Date.now() + offsetSeconds * 1000).toISOString();
	const paths = ['/', '/health', '/api/items', '/login', '/static/app.js'];
	const path = paths[Math.abs(offsetSeconds) % paths.length];
	return `${ts} ${app}[web.1]: GET ${path} 200 ${5 + (Math.abs(offsetSeconds) % 40)}ms`;
}

const FIXTURE_MAILCOW_NGINX = `server {
  listen      [::]:80;
  listen      80;
  server_name mail.example.com;
  location / {
    proxy_pass  http://127.0.0.1:5000;
    proxy_http_version 1.1;
  }
}
`;

const FIXTURE_SS = `State  Recv-Q Send-Q Local Address:Port  Peer Address:Port Process
LISTEN 0      511          0.0.0.0:80         0.0.0.0:*    users:(("nginx",pid=100,fd=8))
LISTEN 0      511        127.0.0.1:5000       0.0.0.0:*    users:(("docker-proxy",pid=200,fd=4))
LISTEN 0      128          0.0.0.0:22         0.0.0.0:*    users:(("sshd",pid=50,fd=3))
`;

const FIXTURE_CONTAINERS = [
	{
		id: 'a1b2c3d4e5f6789012345678abcdef01',
		name: 'nginx-mailcow',
		inspect: {
			Id: 'a1b2c3d4e5f6789012345678abcdef01',
			Name: '/nginx-mailcow',
			State: { Status: 'running', Running: true },
			Config: {
				Image: 'mailcow/nginx:latest',
				Labels: {
					'com.docker.compose.project': 'mailcowdockerized',
					'com.docker.compose.service': 'nginx-mailcow'
				},
				Env: ['SECRET=should-never-leak']
			},
			NetworkSettings: {
				Networks: {
					mailcowdockerized_mailcow_network: { IPAddress: '172.22.1.10' }
				},
				Ports: {
					'80/tcp': [{ HostIp: '127.0.0.1', HostPort: '5000' }]
				}
			}
		}
	},
	{
		id: 'b2c3d4e5f6789012345678abcdef0123',
		name: 'web-frontend.web.1',
		inspect: {
			Id: 'b2c3d4e5f6789012345678abcdef0123',
			Name: '/web-frontend.web.1',
			State: { Status: 'running', Running: true },
			Config: {
				Image: 'dokku/web-frontend:latest',
				Labels: {
					'com.dokku.app-name': 'web-frontend',
					'com.dokku.process-type': 'web',
					dokku: 'true'
				},
				Env: []
			},
			NetworkSettings: {
				Networks: { bridge: { IPAddress: '172.17.0.2' } },
				Ports: { '5000/tcp': [{ HostIp: '0.0.0.0', HostPort: '32768' }] }
			}
		}
	}
] as const;

const FIXTURE_DOCKER_PS = [
	JSON.stringify({
		ID: FIXTURE_CONTAINERS[0].id,
		Names: FIXTURE_CONTAINERS[0].name,
		Image: 'mailcow/nginx:latest',
		Status: 'Up 2 days',
		State: 'running',
		Ports: '127.0.0.1:5000->80/tcp',
		Labels:
			'com.docker.compose.project=mailcowdockerized,com.docker.compose.service=nginx-mailcow',
		Networks: 'mailcowdockerized_mailcow_network'
	}),
	JSON.stringify({
		ID: FIXTURE_CONTAINERS[1].id,
		Names: FIXTURE_CONTAINERS[1].name,
		Image: 'dokku/web-frontend:latest',
		Status: 'Up 5 hours',
		State: 'running',
		Ports: '0.0.0.0:32768->5000/tcp',
		Labels: 'com.dokku.app-name=web-frontend,com.dokku.process-type=web,dokku=true',
		Networks: 'bridge'
	})
].join('\n');
