import type { PageLoad } from './$types';
import { apiGet } from '#lib/api/client.ts';
import { RemoteResource } from '#lib/api/resource.svelte.ts';
import { settleCall } from '#lib/api/settle.ts';
import type { Application, ServiceInfo, ActivityEntry, SystemMetrics } from '#lib/api/types.ts';
import type { Settled } from '#lib/api/client.ts';
export const load: PageLoad = async ({ fetch, parent }) => {
	const { activeServer } = await parent();
	return {
		appsResource: new RemoteResource(activeServer.id + ':apps', (signal) =>
			settleCall(
				async () => (await apiGet<{ apps: Application[] }>('/api/apps', fetch, signal)).apps
			)
		),
		servicesResource: new RemoteResource(activeServer.id + ':services', (signal) =>
			settleCall(
				async () =>
					(await apiGet<{ services: ServiceInfo[] }>('/api/services', fetch, signal)).services
			)
		),
		activityResource: new RemoteResource(activeServer.id + ':activity', (signal) =>
			settleCall(
				async () =>
					(await apiGet<{ activity: ActivityEntry[] }>('/api/activity?limit=10', fetch, signal))
						.activity
			)
		),
		metricsResource: new RemoteResource(activeServer.id + ':metrics', (signal) =>
			apiGet<Settled<SystemMetrics>>('/api/system/metrics', fetch, signal)
		)
	};
};
