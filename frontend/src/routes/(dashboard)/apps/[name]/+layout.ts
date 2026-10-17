import type { LayoutLoad } from './$types';
import { apiGet } from '$lib/api/client.ts';

export const load: LayoutLoad = async ({ params }) => {

	const name = params.name;
	try {
		const data = await apiGet<{ app: unknown }>('/api/apps/' + encodeURIComponent(name));
		return { name, app: data.app, loadError: null, loadDisconnected: false };
	} catch (e) {
		const err = e as { message?: string; code?: string };
		return { name, app: null, loadError: err.message ?? 'Failed to load app', loadDisconnected: err.code === 'EXECUTOR_UNAVAILABLE' };
	}

};
