import type { RequestMeta } from '$lib/server/executor/types.ts';
import { isSensitiveKey, MASK, redactSecretsInText, stripAnsi } from '$lib/server/security/redact.ts';
import {
	failureToError,
	runOp,
	runOpRaw,
	runStreamOp,
	type StreamChunkHandler
} from './client.ts';
import { parseKeyValues, parseNameList, parseWords } from './parse.ts';
import { getCapabilities, invalidatePluginCache } from './server.ts';
import {
	DokkuError,
	type LogLine,
	type Service,
	type ServiceInfo,
	type ServicePluginName
} from './types.ts';
import {
	appNameSchema,
	logLinesSchema,
	parseOrThrow,
	serviceNameSchema,
	servicePluginSchema
} from './validation.ts';

/**
 * Datastore plugins (postgres / redis / mysql / mariadb). Every function first checks that the
 * plugin is installed and enabled; otherwise a `PLUGIN_MISSING` error is thrown and nothing is run.
 */
export const SERVICE_PLUGINS = ['postgres', 'redis', 'mysql', 'mariadb'] as const;

async function requirePlugin(plugin: unknown, meta?: RequestMeta): Promise<ServicePluginName> {
	const name = parseOrThrow(servicePluginSchema, plugin);
	const capabilities = await getCapabilities(meta);
	if (!capabilities[name]) {
		throw new DokkuError('PLUGIN_MISSING', `The ${name} plugin is not installed on this server`);
	}
	return name;
}

/** Which datastore plugins are installed (no error when absent). */
export async function getAvailableServicePlugins(meta?: RequestMeta): Promise<ServicePluginName[]> {
	const capabilities = await getCapabilities(meta);
	return SERVICE_PLUGINS.filter((plugin) => capabilities[plugin]);
}

/**
 * Install an official Dokku datastore plugin (`postgres` / `redis` / `mysql` / `mariadb`).
 * Streams install output via `onChunk`. The git URL is hardcoded in the executor.
 */
export async function installServicePlugin(
	plugin: string,
	meta?: RequestMeta,
	onChunk?: StreamChunkHandler
): Promise<ServicePluginName> {
	const name = parseOrThrow(servicePluginSchema, plugin);
	await runStreamOp('plugin.install', { plugin: name }, meta, onChunk);
	invalidatePluginCache(meta?.serverId);
	return name;
}

export async function listServices(plugin: string, meta?: RequestMeta): Promise<Service[]> {
	const name = await requirePlugin(plugin, meta);
	const stdout = await runOp('service.list', { plugin: name }, meta);
	return parseNameList(stdout).map((serviceName) => ({ plugin: name, name: serviceName }));
}

/** All services across every installed datastore plugin. */
export async function listAllServices(meta?: RequestMeta): Promise<Service[]> {
	const plugins = await getAvailableServicePlugins(meta);
	const lists = await Promise.all(plugins.map((plugin) => listServices(plugin, meta)));
	return lists.flat();
}

export async function createService(
	plugin: string,
	name: string,
	meta?: RequestMeta
): Promise<Service> {
	const pluginName = await requirePlugin(plugin, meta);
	const serviceName = parseOrThrow(serviceNameSchema, name);
	await runOp('service.create', { plugin: pluginName, name: serviceName }, meta);
	return { plugin: pluginName, name: serviceName };
}

/** `<plugin>:destroy <name> --force`. Deletes the datastore AND its data. */
export async function destroyService(
	plugin: string,
	name: string,
	meta?: RequestMeta,
	onChunk?: StreamChunkHandler
): Promise<void> {
	const pluginName = await requirePlugin(plugin, meta);
	const serviceName = parseOrThrow(serviceNameSchema, name);
	await runStreamOp(
		'service.destroy',
		{ plugin: pluginName, name: serviceName },
		meta,
		onChunk
	);
}

export function parseServiceInfo(
	plugin: ServicePluginName,
	name: string,
	stdout: string
): ServiceInfo {
	const fields = parseKeyValues(stdout);
	const details: Record<string, string> = {};
	for (const [key, value] of Object.entries(fields)) {
		if (['status', 'version', 'links'].includes(key)) continue;
		// DSNs / passwords embed credentials; never hand them to the UI.
		details[key] = isSensitiveKey(key) ? MASK : redactSecretsInText(value);
	}
	return {
		plugin,
		name,
		status: fields['status'] || null,
		version: fields['version'] || null,
		links: parseWords(fields['links']),
		details
	};
}

export async function getServiceInfo(
	plugin: string,
	name: string,
	meta?: RequestMeta
): Promise<ServiceInfo> {
	const pluginName = await requirePlugin(plugin, meta);
	const serviceName = parseOrThrow(serviceNameSchema, name);
	const stdout = await runOp('service.info', { plugin: pluginName, name: serviceName }, meta);
	return parseServiceInfo(pluginName, serviceName, stdout);
}

/** `<plugin>:link <name> <app>`: exposes the connection URL to the app as an env var and restarts it. */
export async function linkService(
	plugin: string,
	name: string,
	app: string,
	meta?: RequestMeta
): Promise<void> {
	const pluginName = await requirePlugin(plugin, meta);
	const serviceName = parseOrThrow(serviceNameSchema, name);
	const appName = parseOrThrow(appNameSchema, app);
	await runOp('service.link', { plugin: pluginName, name: serviceName, app: appName }, meta);
}

export async function unlinkService(
	plugin: string,
	name: string,
	app: string,
	meta?: RequestMeta
): Promise<void> {
	const pluginName = await requirePlugin(plugin, meta);
	const serviceName = parseOrThrow(serviceNameSchema, name);
	const appName = parseOrThrow(appNameSchema, app);
	await runOp('service.unlink', { plugin: pluginName, name: serviceName, app: appName }, meta);
}

const MAX_SERVICE_LOG_LINE = 8192;

/**
 * `<plugin>:logs <name> -n <lines>`: a bounded snapshot of the datastore container's logs. Lines
 * are ANSI-stripped, truncated and scrubbed of embedded credentials (`scheme://user:pass@`, ...).
 */
export async function getServiceLogs(
	plugin: string,
	name: string,
	lines = 100,
	meta?: RequestMeta
): Promise<LogLine[]> {
	const pluginName = await requirePlugin(plugin, meta);
	const serviceName = parseOrThrow(serviceNameSchema, name);
	const count = parseOrThrow(logLinesSchema, lines);
	const result = await runOpRaw(
		'service.logs',
		{ plugin: pluginName, name: serviceName, lines: count },
		meta
	);
	if (!result.ok) throw failureToError('service.logs', result);
	// Docker writes container stderr to the process stderr; show both streams.
	return stripAnsi(`${result.stdout}\n${result.stderr}`)
		.split('\n')
		.filter((line) => line.trim().length > 0)
		.map((line) => ({
			stream: 'stdout' as const,
			text: redactSecretsInText(line.slice(0, MAX_SERVICE_LOG_LINE))
		}));
}
