import type { PageLoad } from './$types';
import { apiGet } from '#lib/api/client.ts';
import { RemoteResource } from '#lib/api/resource.svelte.ts';
import type { ServersResponse, SystemMetrics } from '#lib/api/types.ts';
import type { Settled } from '#lib/api/client.ts';
export const load: PageLoad = async ({ fetch, depends }) => {
	depends('app:servers');
	const registry = await apiGet<ServersResponse>('/api/servers', fetch);
	return {
		...registry,
		metricsResource: new RemoteResource(registry.activeServerId + ':metrics', (signal) =>
			apiGet<Settled<SystemMetrics>>('/api/system/metrics', fetch, signal)
		)
	};
};
