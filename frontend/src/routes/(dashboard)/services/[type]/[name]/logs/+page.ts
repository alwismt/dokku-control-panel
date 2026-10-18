import type { PageLoad } from './$types';
import { apiGet } from '#lib/api/client.ts';
import { RemoteResource } from '#lib/api/resource.svelte.ts';
import { settleCall } from '#lib/api/settle.ts';
export const load: PageLoad = async ({ params, url, fetch, parent }) => {
	const { activeServer } = await parent();
	const lines = Math.min(1000, Math.max(100, Number(url.searchParams.get('lines')) || 200));
	return {
		lines,
		lineOptions: [100, 200, 500, 1000],
		viewResource: new RemoteResource(
			activeServer.id + ':logs:' + url.pathname + ':' + lines,
			async (signal) => ({
				logs: await settleCall(async () =>
					(
						await apiGet<{ logs: string }>(
							'/api/services/' +
								encodeURIComponent(params.type) +
								'/' +
								encodeURIComponent(params.name) +
								'/logs?lines=' +
								lines,
							fetch,
							signal
						)
					).logs
						.split('\n')
						.filter(Boolean)
						.map((text) => ({ text, stream: 'stdout' as const }))
				)
			}),
			['app:service-logs']
		)
	};
};
