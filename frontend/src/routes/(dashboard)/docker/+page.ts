import { RemoteResource } from '#lib/api/resource.svelte.ts';
import { settleCall } from '#lib/api/settle.ts';
import type { PageLoad } from './$types';
import { apiGet } from '#lib/api/client.ts';
import type { DockerContainerSummary } from '#lib/infrastructure/types.ts';

type DockerOverview = {
	snapshot: {
		serverId: string;
		discoveredAt: string;
		dockerAvailable: boolean;
		dockerVersion: string | null;
		dockerError: string | null;
		ssAvailable: boolean;
		ssError: string | null;
		containers: DockerContainerSummary[];
		listening: unknown[];
	};
	composeProjects: Array<{ project: string; containers: DockerContainerSummary[] }>;
	ungrouped: DockerContainerSummary[];
	warnings: string[];
};

function asRecord(v: unknown): Record<string, unknown> {
	return v && typeof v === 'object' ? (v as Record<string, unknown>) : {};
}

function mapContainer(raw: unknown): DockerContainerSummary {
	const c = asRecord(raw);
	const id = String(c.ID ?? c.Id ?? c.id ?? '');
	const names = c.Names ?? c.names;
	let name = String(c.Name ?? c.name ?? '');
	if (!name && Array.isArray(names) && names.length) name = String(names[0]).replace(/^\//, '');
	if (!name && typeof names === 'string') name = names.replace(/^\//, '');
	const stateRaw = String(c.State ?? c.state ?? 'unknown').toLowerCase();
	const state = (
		['running', 'exited', 'created', 'paused', 'restarting', 'dead'].includes(stateRaw)
			? stateRaw
			: 'unknown'
	) as DockerContainerSummary['state'];
	const rawLabels = c.Labels ?? c.labels ?? {};
	const labels = (
		typeof rawLabels === 'string'
			? Object.fromEntries(
					rawLabels
						.split(',')
						.filter((part) => part.includes('='))
						.map((part) => {
							const at = part.indexOf('=');
							return [part.slice(0, at), part.slice(at + 1)];
						})
				)
			: rawLabels
	) as Record<string, string>;
	const ports = Array.isArray(c.Ports)
		? c.Ports
		: Array.isArray(c.publishedPorts)
			? c.publishedPorts
			: [];
	const publishedPorts = ports.map((p: unknown) => {
		const port = asRecord(p);
		return {
			hostIp: String(port.IP ?? port.hostIp ?? ''),
			hostPort: Number(port.PublicPort ?? port.hostPort ?? 0),
			containerPort: Number(port.PrivatePort ?? port.containerPort ?? 0),
			protocol: String(port.Type ?? port.protocol ?? 'tcp')
		};
	});
	return {
		id,
		shortId: id.slice(0, 12),
		name: name || id.slice(0, 12) || 'container',
		image: String(c.Image ?? c.image ?? ''),
		status: String(c.Status ?? c.status ?? state),
		state,
		publishedPorts,
		labels,
		composeProject: labels['com.docker.compose.project'] ?? null,
		composeService: labels['com.docker.compose.service'] ?? null,
		networks: Array.isArray(c.networks) ? (c.networks as string[]) : [],
		ips: Array.isArray(c.ips) ? (c.ips as string[]) : [],
		dokkuManaged: Boolean(labels['com.dokku.app-name'] || c.dokkuManaged),
		dokkuApp: labels['com.dokku.app-name'] ?? (typeof c.dokkuApp === 'string' ? c.dokkuApp : null)
	};
}

function toOverview(payload: Record<string, unknown>): DockerOverview {
	// Prefer Go DockerOverview shape; fall back to legacy infrastructure.containers.
	const direct = asRecord(payload.docker ?? payload.overview);
	const infra = asRecord(payload.infrastructure);
	const snapIn = asRecord(direct.snapshot ?? payload.snapshot);
	const rawContainers =
		(Array.isArray(snapIn.containers) && snapIn.containers) ||
		(Array.isArray(direct.containers) && direct.containers) ||
		(Array.isArray(infra.containers) && infra.containers) ||
		(Array.isArray(payload.containers) && payload.containers) ||
		[];

	const containers = rawContainers.map(mapContainer);
	const byProject = new Map<string, DockerContainerSummary[]>();
	const ungrouped: DockerContainerSummary[] = [];
	for (const c of containers) {
		if (c.composeProject) {
			const list = byProject.get(c.composeProject) ?? [];
			list.push(c);
			byProject.set(c.composeProject, list);
		} else {
			ungrouped.push(c);
		}
	}

	const warnings = Array.isArray(direct.warnings)
		? (direct.warnings as string[])
		: Array.isArray(payload.warnings)
			? (payload.warnings as string[])
			: [];

	const dockerAvailable =
		typeof snapIn.dockerAvailable === 'boolean'
			? snapIn.dockerAvailable
			: typeof payload.dockerAvailable === 'boolean'
				? payload.dockerAvailable
				: containers.length > 0 || warnings.length === 0;

	return {
		snapshot: {
			serverId: String(snapIn.serverId ?? 'local'),
			discoveredAt: String(snapIn.discoveredAt ?? new Date().toISOString()),
			dockerAvailable,
			dockerVersion: (snapIn.dockerVersion as string | null) ?? null,
			dockerError: (snapIn.dockerError as string | null) ?? null,
			ssAvailable: Boolean(snapIn.ssAvailable),
			ssError: (snapIn.ssError as string | null) ?? null,
			containers,
			listening: Array.isArray(snapIn.listening) ? snapIn.listening : []
		},
		composeProjects: [...byProject.entries()].map(([project, list]) => ({
			project,
			containers: list
		})),
		ungrouped: Array.isArray(direct.ungrouped)
			? (direct.ungrouped as unknown[]).map(mapContainer)
			: ungrouped,
		warnings
	};
}

export const load: PageLoad = async ({ fetch, parent }) => {
	const { activeServer } = await parent();
	return {
		dockerResource: new RemoteResource(activeServer.id + ':docker', (signal) =>
			settleCall(async () =>
				toOverview(await apiGet<Record<string, unknown>>('/api/docker', fetch, signal))
			)
		)
	};
};
