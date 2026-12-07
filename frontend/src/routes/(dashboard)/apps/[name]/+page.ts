import type { PageLoad } from './$types';
import { apiGetProgress } from '#lib/api/client.ts';
import { cachedResource } from '#lib/api/resource.svelte.ts';
import type { AppOverviewResponse } from '#lib/api/types.ts';
export const load: PageLoad = async ({ params, fetch, parent }) => {
	const { activeServer } = await parent();
	return {
		viewResource: cachedResource<AppOverviewResponse>(
			activeServer.id + ':overview:' + params.name,
			(signal, onProgress, onPartial) =>
				apiGetProgress<AppOverviewResponse>(
					'/api/apps/' + encodeURIComponent(params.name) + '/overview/progress',
					fetch,
					signal,
					onProgress,
					onPartial
				),
			['apps:details']
		)
	};
};
