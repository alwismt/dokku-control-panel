import { describe, expect, it, vi } from 'vitest';
import { load as loadDocker } from '../../routes/(dashboard)/docker/+page.ts';
import { load as loadServers } from '../../routes/(dashboard)/servers/+page.ts';
import { load as loadApps } from '../../routes/(dashboard)/apps/+page.ts';

describe('backend data reaching the SPA', () => {
	it('maps real Docker CLI labels into separate Compose groups', async () => {
		const fetcher = vi.fn().mockResolvedValue(
			new Response(
				JSON.stringify({
					snapshot: {
						serverId: 'remote',
						dockerAvailable: true,
						containers: [
							{
								ID: 'first',
								Names: 'web',
								State: 'running',
								Labels: 'com.docker.compose.project=site,com.docker.compose.service=web'
							},
							{
								ID: 'second',
								Names: 'db',
								State: 'running',
								Labels: 'com.docker.compose.project=data,com.docker.compose.service=db'
							}
						]
					}
				})
			)
		);
		const result = await loadDocker({
			fetch: fetcher,
			parent: async () => ({ activeServer: { id: 'remote' } })
		} as never);
		const docker = await result?.dockerResource.promise;
		if (!docker?.ok) throw new Error('Docker load failed');
		expect(docker.data.composeProjects.map((group: { project: string }) => group.project)).toEqual([
			'site',
			'data'
		]);
		expect(docker.data.snapshot.containers[0].composeService).toBe('web');
	});
	it('preserves unavailable remote metrics instead of manufacturing local data', async () => {
		const metrics = {
			ok: false,
			data: null,
			error: 'SSH offline',
			code: 'EXECUTOR_UNAVAILABLE',
			disconnected: true
		};
		const registry = {
			managedServers: [],
			activeServerId: 'remote',
			executorMode: 'ssh',
			isRemote: true
		};
		const depends = vi.fn();
		const result = await loadServers({
			fetch: vi
				.fn()
				.mockImplementation(
					async (path: string) =>
						new Response(JSON.stringify(path === '/api/servers' ? registry : metrics))
				),
			depends
		} as never);
		expect(await result?.metricsResource.promise).toEqual(metrics);
		expect(depends).toHaveBeenCalledWith('app:servers');
		result?.metricsResource.dispose();
	});
	it('keeps a fast completed job visible after navigation', async () => {
		const result = await loadApps({
			url: new URL('http://panel.test/apps?job=completed'),
			parent: async () => ({ activeServer: { id: 'remote' } }),
			fetch: vi.fn().mockResolvedValue(
				new Response('event: result\ndata: {"apps":[],"jobs":[]}\n\n', {
					headers: { 'content-type': 'text/event-stream' }
				})
			)
		} as never);
		expect(result?.jobId).toBe('completed');
		expect(result).toBeDefined();
		expect((await result!.listResource.promise).jobs).toEqual([]);
		result?.listResource.dispose();
	});
});
