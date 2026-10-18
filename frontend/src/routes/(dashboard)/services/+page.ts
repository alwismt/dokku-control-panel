import type { PageLoad } from './$types';
import { apiGet } from '#lib/api/client.ts';
import { RemoteResource } from '#lib/api/resource.svelte.ts';
import type { ServiceListItem, OperationJobSnapshot } from '#lib/api/types.ts';
export const load: PageLoad = async ({ url, fetch, parent }) => {
	const { activeServer } = await parent();
	return {
		q: url.searchParams.get('q') ?? '',
		jobId: url.searchParams.get('job'),
		listResource: new RemoteResource(activeServer.id + ':services', (signal) =>
			apiGet<{ services: ServiceListItem[]; jobs: OperationJobSnapshot[] }>(
				'/api/services',
				fetch,
				signal
			)
		)
	};
};
