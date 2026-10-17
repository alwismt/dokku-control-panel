import type { PageLoad } from './$types';
import { apiGet, ApiError } from '$lib/api/client.ts';
import { failSettled, okSettled } from '$lib/api/settle.ts';

export const load: PageLoad = async ({ url }) => {
	const q = url.searchParams.get('q') ?? '';
	try {
		const res = await apiGet<{ apps?: unknown[]; jobs?: unknown[] }>('/api/apps');
		return {
			q,
			apps: okSettled(res.apps ?? []),
			activeJobs: okSettled(res.jobs ?? [])
		};
	} catch (err) {
		return {
			q,
			apps: failSettled(err),
			activeJobs: err instanceof ApiError ? okSettled([]) : failSettled(err)
		};
	}
};
