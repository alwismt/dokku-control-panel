import type { ActivityEntry } from '#lib/api/types.ts';
import type { PageLoad } from './$types';
import { apiGet } from '#lib/api/client.ts';
import { failSettled, okSettled } from '#lib/api/settle.ts';

const PAGE_SIZE = 30;
const TYPES = new Set(['app', 'service', 'security', 'user']);

export const load: PageLoad = async ({ url }) => {
	const pageRaw = Number(url.searchParams.get('page') || '1');
	const page = Number.isFinite(pageRaw) && pageRaw > 0 ? Math.floor(pageRaw) : 1;
	const typeParam = url.searchParams.get('type');
	const type = typeParam && TYPES.has(typeParam) ? typeParam : null;

	const params = new URLSearchParams();
	params.set('page', String(page));
	params.set('limit', String(PAGE_SIZE + 1));
	if (type) params.set('type', type);

	try {
		const res = await apiGet<{ activity?: ActivityEntry[]; page?: number }>(
			`/api/activity?${params.toString()}`
		);
		return {
			entries: okSettled(res.activity ?? []),
			page: res.page ?? page,
			pageSize: PAGE_SIZE,
			type
		};
	} catch (err) {
		return {
			entries: failSettled<ActivityEntry[]>(err),
			page,
			pageSize: PAGE_SIZE,
			type
		};
	}
};
