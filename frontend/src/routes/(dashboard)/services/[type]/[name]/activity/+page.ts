import type { PageLoad } from './$types';
import { apiGet } from '$lib/api/client.ts';

export const load: PageLoad = async ({ params }) => {

	return apiGet('/api/services/' + encodeURIComponent(params.type) + '/' + encodeURIComponent(params.name) + '/activity');

};
