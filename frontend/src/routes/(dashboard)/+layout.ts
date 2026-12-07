import { redirect } from '@sveltejs/kit';
import type { LayoutLoad } from './$types';
import { apiGet, ApiError } from '#lib/api/client.ts';
import { cachedResource, retainResourceServer } from '#lib/api/resource.svelte.ts';
import type { LayoutResponse, ServerStatus } from '#lib/api/types.ts';

export const load: LayoutLoad = async ({ url, fetch, depends }) => {
	depends('app:server');
	try {
		const setup = await apiGet<{ required: boolean }>('/api/setup/status', fetch);
		if (setup.required) redirect(303, '/setup');
	} catch {
		/* ignore — backend may be starting */
	}

	try {
		const data = await apiGet<LayoutResponse>('/api/layout', fetch);
		retainResourceServer(data.activeServer.id);
		return {
			...data,
			connection: cachedResource(
				data.activeServer.id + ':status',
				(signal) => apiGet<ServerStatus>('/api/server/status', fetch, signal),
				['app:server']
			)
		};
	} catch (err) {
		if (err instanceof ApiError && (err.status === 401 || err.code === 'unauthenticated')) {
			const target =
				url.pathname === '/' ? '' : `?redirectTo=${encodeURIComponent(url.pathname + url.search)}`;
			redirect(303, `/login${target}`);
		}
		if (err instanceof ApiError && err.code === 'setup_required') {
			redirect(303, '/setup');
		}
		throw err;
	}
};
