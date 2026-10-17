import { redirect } from '@sveltejs/kit';
import type { LayoutLoad } from './$types';
import { apiGet, ApiError } from '$lib/api/client.ts';

export const load: LayoutLoad = async ({ url, fetch, depends }) => {
	depends('app:server');
	try {
		const setup = await apiGet<{ required: boolean }>('/api/setup/status');
		if (setup.required) redirect(303, '/setup');
	} catch {
		/* ignore — backend may be starting */
	}

	try {
		const data = await apiGet<{
			user: { id: string; name: string; email: string; role: string };
			server: Record<string, unknown>;
			activeServer: Record<string, unknown>;
			servers: Record<string, unknown>[];
		}>('/api/layout');
		return data;
	} catch (err) {
		if (err instanceof ApiError && (err.status === 401 || err.code === 'unauthenticated')) {
			const target =
				url.pathname === '/' ? '' : `?redirectTo=${encodeURIComponent(url.pathname + url.search)}`;
			redirect(303, `/login${target}`);
		}
		if (err instanceof ApiError && err.code === 'setup_required') {
			redirect(303, '/setup');
		}
		throw err;
	}
};

// silence unused fetch — api client uses global fetch; keep for future cookie forwarding
void fetch;
