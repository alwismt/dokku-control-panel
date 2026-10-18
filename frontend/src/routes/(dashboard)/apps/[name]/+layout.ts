import type { LayoutLoad } from './$types';
import { apiGet } from '#lib/api/client.ts';
import { RemoteResource } from '#lib/api/resource.svelte.ts';
import type { Application } from '#lib/api/types.ts';
export const load: LayoutLoad = async ({ params, fetch, parent }) => {
	const { activeServer } = await parent();
	const name = params.name;
	return {
		name,
		appResource: new RemoteResource(
			activeServer.id + ':app:' + name,
			(signal) =>
				apiGet<{ app: Application }>('/api/apps/' + encodeURIComponent(name), fetch, signal),
			['app:application']
		)
	};
};
