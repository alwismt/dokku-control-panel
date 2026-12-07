import type { PageLoad } from './$types';
import { apiGet } from '#lib/api/client.ts';
import { cachedResource } from '#lib/api/resource.svelte.ts';
import type { EnvVar } from '#lib/api/types.ts';
export const load: PageLoad = async ({ params, fetch, parent }) => {
	const { activeServer } = await parent();
	return {
		viewResource: cachedResource(activeServer.id + ':env:' + params.name, (signal) =>
			apiGet<{ env: EnvVar[] }>(
				'/api/apps/' + encodeURIComponent(params.name) + '/env',
				fetch,
				signal
			)
		)
	};
};
