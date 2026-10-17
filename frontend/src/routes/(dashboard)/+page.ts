import type { PageLoad } from './$types';
import { apiGet } from '$lib/api/client.ts';

export const load: PageLoad = async () => {
	return apiGet('/api/dashboard');
};
