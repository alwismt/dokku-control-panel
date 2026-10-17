import type { LayoutLoad } from './$types';
import { apiGet } from '$lib/api/client.ts';

export const load: LayoutLoad = async ({ params }) => {

	const plugin = params.type;
	const name = params.name;
	try {
		const data = await apiGet('/api/services/' + encodeURIComponent(plugin) + '/' + encodeURIComponent(name));
		return data;
	} catch (e) {
		const err = e as { message?: string; code?: string };
		return { plugin, name, isHost: false, service: null, host: null, loadError: err.message ?? 'Failed', pluginMissing: err.code === 'PLUGIN_MISSING' };
	}

};
