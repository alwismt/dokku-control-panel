import type { PageLoad } from './$types';
import { apiGet } from '#lib/api/client.ts';
import { RemoteResource } from '#lib/api/resource.svelte.ts';
import { settleCall } from '#lib/api/settle.ts';
import type { ActivityEntry } from '#lib/api/types.ts';
export const load: PageLoad = async ({ params, url, fetch, parent }) => {
	const { activeServer } = await parent();
	const page = Math.max(1, Number(url.searchParams.get('page')) || 1);
	return {
		page,
		pageSize: 50,
		viewResource: new RemoteResource(
			activeServer.id + ':activity:' + url.pathname + url.search,
			async (signal) => ({
				entries: await settleCall(
					async () =>
						(
							await apiGet<{ activity: ActivityEntry[] }>(
								'/api/services/' +
									encodeURIComponent(params.type) +
									'/' +
									encodeURIComponent(params.name) +
									'/activity',
								fetch,
								signal
							)
						).activity
				)
			})
		)
	};
};
