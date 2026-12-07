import type { LayoutLoad } from './$types';
import { apiGet } from '#lib/api/client.ts';
import { cachedResource, peekResource } from '#lib/api/resource.svelte.ts';
import type { ServiceDetailResponse, ServiceListItem } from '#lib/api/types.ts';
export const load: LayoutLoad = async ({ params, fetch, parent }) => {
	const { activeServer } = await parent();
	const name = params.name,
		plugin = params.type;
	const listedService = peekResource<{ services: ServiceListItem[] }>(
		activeServer.id + ':services'
	)?.value?.services?.find((service) => service.plugin === plugin && service.name === name);
	const summary = listedService
		? {
				plugin,
				name,
				isHost: false,
				service: listedService,
				host: null,
				loadError: null,
				pluginMissing: false
			}
		: undefined;
	return {
		name,
		plugin,
		serviceResource: cachedResource<ServiceDetailResponse>(
			activeServer.id + ':service:' + plugin + ':' + name,
			(signal) =>
				apiGet<ServiceDetailResponse>(
					'/api/services/' + encodeURIComponent(plugin) + '/' + encodeURIComponent(name),
					fetch,
					signal
				),
			['app:service', 'services:details'],
			summary,
			!!summary && listedService?.details === undefined
		)
	};
};
