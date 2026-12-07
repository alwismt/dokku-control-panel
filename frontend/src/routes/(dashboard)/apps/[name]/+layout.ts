import type { LayoutLoad } from './$types';
import { apiGet } from '#lib/api/client.ts';
import { cachedResource, peekResource } from '#lib/api/resource.svelte.ts';
import type { Application } from '#lib/api/types.ts';
export const load: LayoutLoad = async ({ params, fetch, parent }) => {
	const { activeServer } = await parent();
	const name = params.name;
	const appsResource = peekResource<{ apps: Application[] }>(activeServer.id + ':apps');
	const listedApp = appsResource?.value?.apps?.find(
		(app) => app.name === name && app.status !== 'unknown'
	);
	return {
		name,
		appResource: cachedResource<{ app: Application }>(
			activeServer.id + ':app:' + name,
			async (signal) => {
				if (appsResource && !listedApp) {
					try {
						const list = await appsResource.finalPromise;
						const app = list.apps.find((item) => item.name === name && item.status !== 'unknown');
						if (app) return { app };
					} catch {
						// If the list failed, load only this app's header as a fallback.
					}
				}
				return apiGet<{ app: Application }>('/api/apps/' + encodeURIComponent(name), fetch, signal);
			},
			['app:application', 'apps:details'],
			listedApp ? { app: listedApp } : undefined
		)
	};
};
