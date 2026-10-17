import { redirect } from '@sveltejs/kit';
import type { PageLoad } from './$types';
import { apiGet } from '$lib/api/client.ts';

export const load: PageLoad = async () => {
	try {
		const setup = await apiGet<{ required: boolean }>('/api/setup/status');
		if (!setup.required) redirect(303, '/login');
	} catch {
		/* show setup form anyway */
	}
	return {};
};
