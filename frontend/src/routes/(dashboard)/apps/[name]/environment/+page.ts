import type { PageLoad } from './$types';
import { apiGet } from '$lib/api/client.ts';

export const load: PageLoad = async ({ params }) => {

	return apiGet('/api/apps/' + encodeURIComponent(params.name) + '/env');

};
