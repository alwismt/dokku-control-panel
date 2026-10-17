import type { PageLoad } from './$types';
import { apiGet } from '$lib/api/client.ts';

export const load: PageLoad = async ({ params, url }) => {

	return apiGet('/api/apps/' + encodeURIComponent(params.name) + '/activity' + (url.search || ''));

};
