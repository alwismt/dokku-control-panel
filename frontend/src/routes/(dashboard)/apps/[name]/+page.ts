import type { PageLoad } from './$types';
import { apiGet } from '$lib/api/client.ts';

export const load: PageLoad = async ({ params }) => {

	const name = params.name;
	return apiGet('/api/apps/' + encodeURIComponent(name) + '/overview');

};
