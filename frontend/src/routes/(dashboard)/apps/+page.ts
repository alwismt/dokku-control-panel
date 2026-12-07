import type { PageLoad } from './$types';
import { apiGetProgress } from '#lib/api/client.ts';
import { cachedResource } from '#lib/api/resource.svelte.ts';
import type { Application, OperationJobSnapshot } from '#lib/api/types.ts';
export const load: PageLoad = async ({ url, fetch, parent }) => {
	const { activeServer } = await parent();
	return {
		q: url.searchParams.get('q') ?? '',
		jobId: url.searchParams.get('job'),
		listResource: cachedResource<{ apps: Application[]; jobs: OperationJobSnapshot[] }>(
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
		)
	};
};
