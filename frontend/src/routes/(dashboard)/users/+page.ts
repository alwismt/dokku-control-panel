import type { PageLoad } from './$types';
import { apiGet } from '$lib/api/client.ts';
import { failSettled, okSettled } from '$lib/api/settle.ts';

export const load: PageLoad = async () => {
	try {
		const res = await apiGet<{ users?: unknown[] }>('/api/users');
		return { users: okSettled(res.users ?? []) };
	} catch (err) {
		return { users: failSettled(err) };
	}
};
