import type { PageLoad } from './$types';
import { apiGetProgress } from '#lib/api/client.ts';
import { cachedResource } from '#lib/api/resource.svelte.ts';
import type { ServiceListItem, OperationJobSnapshot } from '#lib/api/types.ts';
export const load: PageLoad = async ({ url, fetch, parent }) => {
	const { activeServer } = await parent();
	return {
		q: url.searchParams.get('q') ?? '',
		jobId: url.searchParams.get('job'),
		listResource: cachedResource<{ services: ServiceListItem[]; jobs: OperationJobSnapshot[] }>(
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
		)
	};
};
