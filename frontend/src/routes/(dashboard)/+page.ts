import type { PageLoad } from './$types';
import { apiGet, apiGetProgress } from '#lib/api/client.ts';
import { cachedResource } from '#lib/api/resource.svelte.ts';
import { settleCall } from '#lib/api/settle.ts';
import type {
	Application,
	ServiceListItem,
	OperationJobSnapshot,
	ActivityEntry,
	SystemMetrics
} from '#lib/api/types.ts';
import type { Settled } from '#lib/api/client.ts';
export const load: PageLoad = async ({ fetch, parent }) => {
	const { activeServer } = await parent();
	return {
		appsResource: cachedResource<{ apps: Application[]; jobs: OperationJobSnapshot[] }>(
			activeServer.id + ':apps',
			(signal, onProgress, onPartial) =>
				apiGetProgress<{ apps: Application[]; jobs: OperationJobSnapshot[] }>(
					'/api/apps/progress',
					fetch,
					signal,
					onProgress,
					onPartial
				),
			['apps:list']
		),
		servicesResource: cachedResource<{ services: ServiceListItem[]; jobs: OperationJobSnapshot[] }>(
			activeServer.id + ':services',
			(signal, onProgress, onPartial) =>
				apiGetProgress<{ services: ServiceListItem[]; jobs: OperationJobSnapshot[] }>(
					'/api/services/progress',
					fetch,
					signal,
					onProgress,
					onPartial
				),
			['services:list']
		),
		activityResource: cachedResource(activeServer.id + ':activity', (signal) =>
			settleCall(
				async () =>
					(await apiGet<{ activity: ActivityEntry[] }>('/api/activity?limit=10', fetch, signal))
						.activity
			)
		),
		metricsResource: cachedResource(activeServer.id + ':metrics', (signal) =>
			apiGet<Settled<SystemMetrics>>('/api/system/metrics', fetch, signal)
		)
	};
};
