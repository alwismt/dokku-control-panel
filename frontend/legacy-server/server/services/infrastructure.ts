import {
	discoverAppInfrastructure,
	discoverHostInfrastructure,
	getContainerLogs,
	invalidateInfrastructureCache
} from '$lib/server/infrastructure/discover.ts';
import { createLineSplitter, type LogStreamHandlers } from '$lib/server/dokku/logs.ts';
import { streamOp } from '$lib/server/dokku/client.ts';
import { containerRefSchema, logLinesSchema, parseOrThrow } from '$lib/server/dokku/validation.ts';
import type { RequestMeta, StreamHandle } from '$lib/server/executor/types.ts';
import { getActiveServerId } from '$lib/server/servers/context.ts';
import type { Actor } from './activity.ts';
import type {
	AppInfrastructure,
	DockerContainerSummary,
	HostInfrastructureSnapshot
} from '$lib/infrastructure/types.ts';

const metaFor = (actor?: Actor): RequestMeta => ({
	actor: actor?.email ?? undefined,
	serverId: getActiveServerId()
});

export interface ComposeProjectGroup {
	project: string;
	containers: DockerContainerSummary[];
	running: number;
	total: number;
}

export interface DockerOverview {
	snapshot: HostInfrastructureSnapshot;
	composeProjects: ComposeProjectGroup[];
	ungrouped: DockerContainerSummary[];
	warnings: string[];
}

function groupContainers(containers: DockerContainerSummary[]): {
	composeProjects: ComposeProjectGroup[];
	ungrouped: DockerContainerSummary[];
} {
	const byProject = new Map<string, DockerContainerSummary[]>();
	const ungrouped: DockerContainerSummary[] = [];
	for (const c of containers) {
		const project = c.composeProject?.trim();
		if (project) {
			const list = byProject.get(project) ?? [];
			list.push(c);
			byProject.set(project, list);
		} else {
			ungrouped.push(c);
		}
	}
	const composeProjects = [...byProject.entries()]
		.map(([project, list]) => ({
			project,
			containers: list.sort((a, b) => a.name.localeCompare(b.name)),
			running: list.filter((c) => c.state === 'running').length,
			total: list.length
		}))
		.sort((a, b) => a.project.localeCompare(b.project));
	ungrouped.sort((a, b) => a.name.localeCompare(b.name));
	return { composeProjects, ungrouped };
}

/** Relationships for one app. Failures are soft — callers should use `settle()`. */
export async function getAppInfrastructure(
	app: string,
	actor?: Actor,
	options: { force?: boolean } = {}
): Promise<AppInfrastructure> {
	return discoverAppInfrastructure(app, metaFor(actor), options);
}

/** Host-wide Docker discovery for the Docker overview page. */
export async function getHostInfrastructure(
	actor?: Actor,
	options: { force?: boolean } = {}
): Promise<DockerOverview> {
	const snapshot = await discoverHostInfrastructure(metaFor(actor), options);
	const { composeProjects, ungrouped } = groupContainers(snapshot.containers);
	const warnings: string[] = [];
	if (snapshot.dockerError) warnings.push(snapshot.dockerError);
	if (snapshot.ssError) warnings.push(snapshot.ssError);
	return { snapshot, composeProjects, ungrouped, warnings };
}

export function refreshInfrastructureCache(serverId?: string): void {
	invalidateInfrastructureCache(serverId ?? getActiveServerId());
}

export async function readContainerLogs(
	container: string,
	lines: number,
	actor?: Actor
): Promise<string> {
	const ref = parseOrThrow(containerRefSchema, container);
	const n = parseOrThrow(logLinesSchema, lines);
	return getContainerLogs(ref, n, metaFor(actor));
}

/** Live `docker logs -f` stream. Caller MUST close the handle on disconnect. */
export function streamContainerLogs(
	container: string,
	options: { lines?: number },
	handlers: LogStreamHandlers,
	actor?: Actor
): StreamHandle {
	const ref = parseOrThrow(containerRefSchema, container);
	const lines = parseOrThrow(logLinesSchema, options.lines ?? 100);
	const splitter = createLineSplitter(handlers.onLine);
	return streamOp(
		'docker.logs.follow',
		{ container: ref, lines },
		{
			onData: ({ stream, data }) => splitter.push(stream, data),
			onEnd: (info) => {
				splitter.flush();
				handlers.onEnd(info);
			}
		},
		metaFor(actor)
	);
}
