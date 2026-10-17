import {
	createService,
	destroyService,
	getAvailableServicePlugins,
	getServiceInfo,
	getServiceLogs,
	linkService,
	listAllServices,
	unlinkService
} from '$lib/server/dokku/services.ts';
import { DokkuError } from '$lib/server/dokku/types.ts';
import type { RequestMeta } from '$lib/server/executor/types.ts';
import { getActiveServerId } from '$lib/server/servers/context.ts';
import { type Actor, withActivity } from './activity.ts';

/**
 * Datastore (postgres / redis / mysql / mariadb) use-cases with audit logging.
 * Long-running create/destroy goes through operation jobs (see operation-jobs.ts).
 * Callers must have passed `requireAdmin()`.
 */
const metaFor = (actor: Actor): RequestMeta => ({
	actor: actor.email ?? undefined,
	serverId: getActiveServerId()
});

export const listDatastorePlugins = (actor: Actor) => getAvailableServicePlugins(metaFor(actor));
export const listDatastores = (actor: Actor) => listAllServices(metaFor(actor));
export const getDatastore = (plugin: string, name: string, actor: Actor) =>
	getServiceInfo(plugin, name, metaFor(actor));

export function createDatastore(plugin: string, name: string, actor: Actor) {
	return withActivity(
		{
			action: 'service.create',
			resourceType: 'service',
			resourceName: name,
			actor,
			metadata: { plugin }
		},
		() => createService(plugin, name, metaFor(actor))
	);
}

/** `confirmName` must equal `name`. Destroys the datastore and its data. */
export function destroyDatastore(
	plugin: string,
	name: string,
	confirmName: string,
	actor: Actor,
	onChunk?: (chunk: string) => void
) {
	if (confirmName !== name) {
		throw new DokkuError('VALIDATION', 'Confirmation does not match the service name');
	}
	return withActivity(
		{
			action: 'service.destroy',
			resourceType: 'service',
			resourceName: name,
			actor,
			metadata: { plugin }
		},
		() => destroyService(plugin, name, metaFor(actor), onChunk)
	);
}

export function linkDatastore(plugin: string, name: string, app: string, actor: Actor) {
	return withActivity(
		{
			action: 'service.link',
			resourceType: 'service',
			resourceName: name,
			actor,
			metadata: { plugin, app }
		},
		() => linkService(plugin, name, app, metaFor(actor))
	);
}

export function unlinkDatastore(plugin: string, name: string, app: string, actor: Actor) {
	return withActivity(
		{
			action: 'service.unlink',
			resourceType: 'service',
			resourceName: name,
			actor,
			metadata: { plugin, app }
		},
		() => unlinkService(plugin, name, app, metaFor(actor))
	);
}

/** Read-only bounded log snapshot; not audited (same as application logs). */
export const getDatastoreLogs = (plugin: string, name: string, lines: number, actor: Actor) =>
	getServiceLogs(plugin, name, lines, metaFor(actor));
