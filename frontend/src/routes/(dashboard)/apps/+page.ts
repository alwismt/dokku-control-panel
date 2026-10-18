import type { PageLoad } from './$types';
import { apiGet } from '#lib/api/client.ts';
import { RemoteResource } from '#lib/api/resource.svelte.ts';
import type { Application, OperationJobSnapshot } from '#lib/api/types.ts';
export const load: PageLoad = async ({ url, fetch, parent }) => {
	const { activeServer } = await parent();
	return {
		q: url.searchParams.get('q') ?? '',
		jobId: url.searchParams.get('job'),
		listResource: new RemoteResource(activeServer.id + ':apps', (signal) =>
			apiGet<{ apps: Application[]; jobs: OperationJobSnapshot[] }>('/api/apps', fetch, signal)
		)
	};
};
