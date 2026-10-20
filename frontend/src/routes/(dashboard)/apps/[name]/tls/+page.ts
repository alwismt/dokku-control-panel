import type { PageLoad } from './$types';
export const load: PageLoad = async ({ url }) => ({
	jobId: url.searchParams.get('job'),
	jobServerId: url.searchParams.get('jobServer')
});
