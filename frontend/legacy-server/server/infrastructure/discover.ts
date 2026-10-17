import { runOp, runOpRaw } from '$lib/server/dokku/client.ts';
import { getDomains } from '$lib/server/dokku/domains.ts';
import { appNameSchema, parseOrThrow } from '$lib/server/dokku/validation.ts';
import type { RequestMeta } from '$lib/server/executor/types.ts';
import { getActiveServerId } from '$lib/server/servers/context.ts';
import { safeErrorMessage } from '$lib/server/security/redact.ts';
import { correlateAppInfrastructure } from './correlate.ts';
import {
	enrichFromInspect,
	parseDockerPsOutput,
	parseDockerVersion
} from './parse-docker.ts';
import { parseSsOutput } from './parse-ss.ts';
import type {
	AppInfrastructure,
	DockerContainerSummary,
	HostInfrastructureSnapshot
} from '$lib/infrastructure/types.ts';

const CACHE_TTL_MS = 15_000;

interface CacheEntry<T> {
	expires: number;
	serverId: string;
	value: T;
}

const hostCache = new Map<string, CacheEntry<HostInfrastructureSnapshot>>();
const appCache = new Map<string, CacheEntry<AppInfrastructure>>();

function cacheKey(serverId: string, suffix: string): string {
	return `${serverId}::${suffix}`;
}

function getCached<T>(map: Map<string, CacheEntry<T>>, key: string, serverId: string): T | null {
	const entry = map.get(key);
	if (!entry) return null;
	if (entry.serverId !== serverId || Date.now() > entry.expires) {
		map.delete(key);
		return null;
	}
	return entry.value;
}

function setCached<T>(
	map: Map<string, CacheEntry<T>>,
	key: string,
	serverId: string,
	value: T
): void {
	map.set(key, { serverId, value, expires: Date.now() + CACHE_TTL_MS });
}

/** Drop discovery caches (manual refresh / server switch). */
export function invalidateInfrastructureCache(serverId?: string): void {
	if (!serverId) {
		hostCache.clear();
		appCache.clear();
		return;
	}
	for (const [key, entry] of hostCache) {
		if (entry.serverId === serverId) hostCache.delete(key);
	}
	for (const [key, entry] of appCache) {
		if (entry.serverId === serverId) appCache.delete(key);
	}
}

function permissionHint(stderr: string, binary: string): string {
	const text = stderr.toLowerCase();
	if (
		/permission denied|cannot connect to the docker daemon|got permission denied/i.test(stderr)
	) {
		return `Missing permission to access ${binary}. Grant the executor user access without elevating automatically.`;
	}
	if (/no such file|not found|ENOENT/i.test(text)) {
		return `${binary} is not installed or not at the expected path.`;
	}
	if (/cannot connect|is the docker daemon running/i.test(text)) {
		return 'Docker daemon is unavailable.';
	}
	return safeErrorMessage(stderr) || `${binary} probe failed`;
}

/** Discover host-wide Docker + listening sockets (cached per server). */
export async function discoverHostInfrastructure(
	meta?: RequestMeta,
	options: { force?: boolean } = {}
): Promise<HostInfrastructureSnapshot> {
	const serverId = meta?.serverId ?? getActiveServerId();
	const key = cacheKey(serverId, 'host');
	if (!options.force) {
		const hit = getCached(hostCache, key, serverId);
		if (hit) return hit;
	}

	const discoveredAt = new Date().toISOString();
	let dockerAvailable = false;
	let dockerVersion: string | null = null;
	let dockerError: string | null = null;
	let containers: DockerContainerSummary[] = [];
	let ssAvailable = false;
	let ssError: string | null = null;
	let listening: HostInfrastructureSnapshot['listening'] = [];

	const versionResult = await runOpRaw('docker.version', {}, meta);
	if (versionResult.ok) {
		dockerAvailable = true;
		dockerVersion = parseDockerVersion(versionResult.stdout);
	} else {
		dockerError = permissionHint(versionResult.stderr || versionResult.stdout, 'Docker');
	}

	if (dockerAvailable) {
		const psResult = await runOpRaw('docker.ps', {}, meta);
		if (psResult.ok) {
			containers = parseDockerPsOutput(psResult.stdout);
		} else {
			dockerError = permissionHint(psResult.stderr || psResult.stdout, 'Docker');
			dockerAvailable = false;
		}
	}

	const ssResult = await runOpRaw('host.ss', {}, meta);
	if (ssResult.ok) {
		ssAvailable = true;
		listening = parseSsOutput(ssResult.stdout);
	} else {
		ssError = permissionHint(ssResult.stderr || ssResult.stdout, 'ss');
	}

	const snapshot: HostInfrastructureSnapshot = {
		serverId,
		discoveredAt,
		dockerAvailable,
		dockerVersion,
		dockerError,
		ssAvailable,
		ssError,
		containers,
		listening
	};
	setCached(hostCache, key, serverId, snapshot);
	return snapshot;
}

async function fetchNginxConfig(app: string, meta?: RequestMeta): Promise<{
	config: string | null;
	available: boolean;
	warning: string | null;
}> {
	const result = await runOpRaw('nginx.show-config', { app }, meta);
	if (result.ok) {
		return { config: result.stdout, available: true, warning: null };
	}
	const detail = (result.stderr || result.stdout || '').toLowerCase();
	if (/is not a dokku command|plugin.*not.*installed|nginx/i.test(detail)) {
		return {
			config: null,
			available: false,
			warning: 'Nginx proxy plugin is not available on this server.'
		};
	}
	if (/does not exist|no such|not found/i.test(detail)) {
		return { config: null, available: true, warning: 'No nginx config for this app yet.' };
	}
	return {
		config: null,
		available: false,
		warning: permissionHint(result.stderr || result.stdout, 'nginx')
	};
}

/**
 * Optionally enrich a small set of candidate containers with `docker inspect`
 * (IPs + accurate port bindings). Bounded to avoid scanning everything.
 */
async function enrichCandidates(
	containers: DockerContainerSummary[],
	meta?: RequestMeta,
	limit = 12
): Promise<DockerContainerSummary[]> {
	const targets = containers
		.filter((c) => c.publishedPorts.length > 0 || c.composeProject || c.dokkuManaged)
		.slice(0, limit);

	const enriched = new Map<string, DockerContainerSummary>();
	await Promise.all(
		targets.map(async (c) => {
			const result = await runOpRaw('docker.inspect', { container: c.id }, meta);
			if (!result.ok) return;
			enriched.set(c.id, enrichFromInspect(c, result.stdout));
		})
	);

	return containers.map((c) => enriched.get(c.id) ?? c);
}

/** Discover infrastructure relationships for one Dokku application. */
export async function discoverAppInfrastructure(
	appName: string,
	meta?: RequestMeta,
	options: { force?: boolean } = {}
): Promise<AppInfrastructure> {
	const app = parseOrThrow(appNameSchema, appName);
	const serverId = meta?.serverId ?? getActiveServerId();
	const key = cacheKey(serverId, `app:${app}`);
	if (!options.force) {
		const hit = getCached(appCache, key, serverId);
		if (hit) return hit;
	}

	const warnings: string[] = [];

	let domains: string[] = [];
	try {
		const report = await getDomains(app, meta);
		domains = (report.domains ?? []).map((d) => d.name);
	} catch (error) {
		warnings.push(`Could not load domains: ${safeErrorMessage(error)}`);
	}

	const [host, nginx] = await Promise.all([
		discoverHostInfrastructure(meta, options),
		fetchNginxConfig(app, meta)
	]);

	if (host.dockerError) warnings.push(host.dockerError);
	if (host.ssError) warnings.push(host.ssError);
	if (nginx.warning) warnings.push(nginx.warning);

	let containers = host.containers;
	if (host.dockerAvailable && containers.length > 0) {
		try {
			containers = await enrichCandidates(containers, meta);
		} catch (error) {
			warnings.push(`Container inspect partially failed: ${safeErrorMessage(error)}`);
		}
	}

	const result = correlateAppInfrastructure({
		app,
		domains,
		nginxConfig: nginx.config,
		containers,
		listening: host.listening,
		dockerAvailable: host.dockerAvailable,
		nginxAvailable: nginx.available,
		warnings
	});

	setCached(appCache, key, serverId, result);
	return result;
}

/** Tail container logs (read-only). Separated from Dokku app logs. */
export async function getContainerLogs(
	container: string,
	lines = 100,
	meta?: RequestMeta
): Promise<string> {
	return runOp('docker.logs.tail', { container, lines }, meta);
}
