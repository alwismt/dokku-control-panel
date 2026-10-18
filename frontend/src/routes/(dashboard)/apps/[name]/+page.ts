import type { PageLoad } from './$types';
import { apiGet } from '#lib/api/client.ts';
import { RemoteResource } from '#lib/api/resource.svelte.ts';
import type { AppOverviewResponse } from '#lib/api/types.ts';
export const load: PageLoad = async ({ params, fetch, parent }) => {
	const { activeServer } = await parent();
	return {
		viewResource: new RemoteResource(activeServer.id + ':overview:' + params.name, (signal) =>
			apiGet<AppOverviewResponse>(
				'/api/apps/' + encodeURIComponent(params.name) + '/overview',
				fetch,
				signal
			)
		)
	};
};
