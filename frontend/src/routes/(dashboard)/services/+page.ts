import type { PageLoad } from './$types';
import { apiGet, ApiError } from '$lib/api/client.ts';
import { failSettled, okSettled } from '$lib/api/settle.ts';

export const load: PageLoad = async () => {
	try {
		const res = await apiGet<{ services?: unknown[]; jobs?: unknown[]; plugins?: string[] }>(
			'/api/services'
		);
		return {
			plugins: okSettled(res.plugins ?? []),
			services: okSettled(res.services ?? []),
			hostServices: okSettled([]),
			activeJobs: okSettled(res.jobs ?? [])
		};
	} catch (err) {
		return {
			plugins: okSettled([]),
			services: failSettled(err),
			hostServices: okSettled([]),
			activeJobs: err instanceof ApiError ? okSettled([]) : failSettled(err)
		};
	}
};
