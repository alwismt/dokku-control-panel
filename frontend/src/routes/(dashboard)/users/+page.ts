import type { PageLoad } from './$types';
import { apiGet } from '#lib/api/client.ts';
import { failSettled, okSettled } from '#lib/api/settle.ts';

export const load: PageLoad = async () => {
	try {
		const res = await apiGet<{
			users?: Array<{ id: string; name: string; email: string; role: string; createdAt: string }>;
		}>('/api/users');
		return { users: okSettled(res.users ?? []) };
	} catch (err) {
		return { users: failSettled(err) };
	}
};
