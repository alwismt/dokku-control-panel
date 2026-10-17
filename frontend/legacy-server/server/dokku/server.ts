import { isFixtureMode } from '$lib/server/executor/client.ts';
import type { RequestMeta } from '$lib/server/executor/types.ts';
import { getActiveServerId } from '$lib/server/servers/context.ts';
import { isSensitiveKey, MASK, redactSecretsInText } from '$lib/server/security/redact.ts';
import { runOp } from './client.ts';
import { parsePluginList, parseReport, parseVersion } from './parse.ts';
import type { Capabilities, PluginInfo, ServerInfo } from './types.ts';

const PLUGIN_CACHE_MS = 30_000;
const pluginCache = new Map<string, { at: number; plugins: PluginInfo[] }>();

function cacheKey(meta?: RequestMeta): string {
	return meta?.serverId ?? getActiveServerId();
}

export function invalidatePluginCache(serverId?: string): void {
	if (serverId) pluginCache.delete(serverId);
	else pluginCache.clear();
}

/** `dokku version` -> `0.38.31`. */
export async function getDokkuVersion(meta?: RequestMeta): Promise<string> {
	const stdout = await runOp('version', {}, meta);
	return parseVersion(stdout) ?? 'unknown';
}

/** `dokku plugin:list`, cached briefly (service operations consult it on every call). */
export async function getPlugins(
	meta?: RequestMeta,
	options: { fresh?: boolean } = {}
): Promise<PluginInfo[]> {
	const key = cacheKey(meta);
	const hit = pluginCache.get(key);
	if (!options.fresh && hit && Date.now() - hit.at < PLUGIN_CACHE_MS) {
		return hit.plugins;
	}
	const plugins = parsePluginList(await runOp('plugin.list', {}, meta));
	pluginCache.set(key, { at: Date.now(), plugins });
	return plugins;
}

export function capabilitiesFromPlugins(
	plugins: Pick<PluginInfo, 'name' | 'enabled'>[]
): Capabilities {
	const has = (name: string) => plugins.some((p) => p.name === name && p.enabled);
	return {
		letsencrypt: has('letsencrypt'),
		postgres: has('postgres'),
		redis: has('redis'),
		mysql: has('mysql'),
		mariadb: has('mariadb')
	};
}

export async function getCapabilities(meta?: RequestMeta): Promise<Capabilities> {
	return capabilitiesFromPlugins(await getPlugins(meta));
}

export async function getServerInfo(meta?: RequestMeta): Promise<ServerInfo> {
	const [dokkuVersion, plugins] = await Promise.all([getDokkuVersion(meta), getPlugins(meta)]);
	return {
		dokkuVersion,
		plugins,
		capabilities: capabilitiesFromPlugins(plugins),
		fixtures: isFixtureMode(meta)
	};
}

/**
 * `dokku report`: per-app report sections with sensitive-looking values masked. Reports can
 * contain docker options or URLs with credentials, so they are scrubbed before leaving here.
 */
export async function getServerReport(
	meta?: RequestMeta
): Promise<Record<string, Record<string, string>>> {
	const parsed = parseReport(await runOp('report', {}, meta));
	const out: Record<string, Record<string, string>> = {};
	for (const [section, block] of parsed) {
		out[section] = Object.fromEntries(
			Object.entries(block).map(([key, value]) => [
				key,
				isSensitiveKey(key) ? MASK : redactSecretsInText(value)
			])
		);
	}
	return out;
}
