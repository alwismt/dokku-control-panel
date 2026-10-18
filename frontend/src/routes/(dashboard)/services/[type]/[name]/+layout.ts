import type { LayoutLoad } from './$types';
import { apiGet } from '#lib/api/client.ts';
import { RemoteResource } from '#lib/api/resource.svelte.ts';
import type { ServiceDetailResponse } from '#lib/api/types.ts';
export const load: LayoutLoad = async ({ params, fetch, parent }) => {
	const { activeServer } = await parent();
	const name = params.name,
		plugin = params.type;
	return {
		name,
		plugin,
		serviceResource: new RemoteResource(
			activeServer.id + ':service:' + plugin + ':' + name,
			(signal) =>
				apiGet<ServiceDetailResponse>(
					'/api/services/' + encodeURIComponent(plugin) + '/' + encodeURIComponent(name),
					fetch,
					signal
				),
			['app:service']
		)
	};
};
