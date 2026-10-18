import type { PageLoad } from './$types';
import { apiGet } from '#lib/api/client.ts';
import { RemoteResource } from '#lib/api/resource.svelte.ts';
import { settleCall } from '#lib/api/settle.ts';
import type { Application } from '#lib/api/types.ts';
export const load: PageLoad = async ({ fetch, parent }) => {
	const { activeServer } = await parent();
	return {
		viewResource: new RemoteResource(activeServer.id + ':linkable-apps', async (signal) => ({
			apps: await settleCall(async () =>
				(await apiGet<{ apps: Application[] }>('/api/apps', fetch, signal)).apps.map((a) => a.name)
			)
		}))
	};
};
