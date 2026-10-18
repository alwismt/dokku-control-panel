import { describe, expect, it, vi } from 'vitest';
import { RemoteResource, registerResources, refreshResources } from './resource.svelte.ts';

describe('non-blocking remote resources', () => {
	it('returns immediately, shares pending refreshes, and publishes data later', async () => {
		let resolve!: (value: string) => void;
		const load = vi.fn(
			() =>
				new Promise<string>((r) => {
					resolve = r;
				})
		);
		const resource = new RemoteResource('remote:apps', load);
		expect(resource.value).toBeUndefined();
		expect(resource.loading).toBe(true);
		const first = resource.refresh(),
			second = resource.refresh();
		expect(first).toBe(second);
		await Promise.resolve();
		expect(load).toHaveBeenCalledTimes(1);
		resolve('apps');
		await first;
		expect(resource.value).toBe('apps');
		expect(resource.loading).toBe(false);
		resource.dispose();
	});
	it('retains displayed data while refreshing and awaits actual completion', async () => {
		let resolve!: (value: string) => void;
		const load = vi
			.fn()
			.mockResolvedValueOnce('old')
			.mockImplementationOnce(
				() =>
					new Promise<string>((r) => {
						resolve = r;
					})
			);
		const resource = new RemoteResource<string>('remote:apps', load);
		await resource.refresh();
		const cleanup = registerResources([resource]);
		let complete = false;
		const refresh = refreshResources().then(() => {
			complete = true;
		});
		await Promise.resolve();
		expect(resource.value).toBe('old');
		expect(complete).toBe(false);
		resolve('new');
		await refresh;
		expect(resource.value).toBe('new');
		expect(complete).toBe(true);
		cleanup();
	});
	it('aborts abandoned requests and ignores responses from the previous server', async () => {
		let resolve!: (value: string) => void;
		let signal!: AbortSignal;
		const resource = new RemoteResource('old-server:apps', (s) => {
			signal = s;
			return new Promise<string>((r) => {
				resolve = r;
			});
		});
		await Promise.resolve();
		resource.dispose();
		resolve('old data');
		await resource.refresh();
		await Promise.resolve();
		expect(signal.aborted).toBe(true);
		expect(resource.value).toBeUndefined();
	});
	it('exposes failures and retries without unhandled rejections', async () => {
		const resource = new RemoteResource<string>(
			'remote:apps',
			vi.fn().mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce('recovered')
		);
		await resource.refresh();
		expect(resource.error).toBe('offline');
		await resource.refresh();
		expect(resource.value).toBe('recovered');
		expect(resource.error).toBeNull();
		resource.dispose();
	});
});

it('a completed mutation replaces an older pending snapshot', async () => {
	let first!: (value: string) => void;
	let second!: (value: string) => void;
	const resource = new RemoteResource(
		'remote:apps',
		vi
			.fn()
			.mockImplementationOnce(
				() =>
					new Promise<string>((r) => {
						first = r;
					})
			)
			.mockImplementationOnce(
				() =>
					new Promise<string>((r) => {
						second = r;
					})
			)
	);
	await Promise.resolve();
	const refresh = resource.refresh(true);
	await Promise.resolve();
	second('after mutation');
	await refresh;
	first('before mutation');
	await Promise.resolve();
	await Promise.resolve();
	expect(resource.value).toBe('after mutation');
	resource.dispose();
});
