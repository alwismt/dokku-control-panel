import { afterEach, describe, expect, it, vi } from 'vitest';
import { watchOperation } from './operations.ts';
import type { OperationJobSnapshot } from './types.ts';

const snapshot = (status: OperationJobSnapshot['status']) =>
	({ id: 'job', status }) as OperationJobSnapshot;
const response = (status: OperationJobSnapshot['status']) =>
	new Response(JSON.stringify(snapshot(status)));
const handlers = () => ({ onSnapshot: vi.fn(), onComplete: vi.fn(), onError: vi.fn() });
afterEach(() => vi.useRealTimers());

describe('operation polling', () => {
	it('does not overlap slow requests and handles terminal success once', async () => {
		vi.useFakeTimers();
		let resolve!: (response: Response) => void;
		const fetcher = vi
			.fn()
			.mockImplementationOnce(
				() =>
					new Promise<Response>((r) => {
						resolve = r;
					})
			)
			.mockResolvedValue(response('success'));
		const h = handlers();
		const stop = watchOperation('job', h, fetcher);
		await vi.advanceTimersByTimeAsync(3000);
		expect(fetcher).toHaveBeenCalledTimes(1);
		resolve(response('running'));
		await vi.advanceTimersByTimeAsync(0);
		await vi.advanceTimersByTimeAsync(1000);
		expect(fetcher).toHaveBeenCalledTimes(2);
		expect(h.onComplete).toHaveBeenCalledExactlyOnceWith(snapshot('success'));
		await vi.advanceTimersByTimeAsync(5000);
		expect(fetcher).toHaveBeenCalledTimes(2);
		stop();
	});
	it('aborts on teardown and ignores late results', async () => {
		vi.useFakeTimers();
		let resolve!: (response: Response) => void;
		const fetcher = vi.fn().mockImplementation(
			() =>
				new Promise<Response>((r) => {
					resolve = r;
				})
		);
		const h = handlers();
		const stop = watchOperation('job', h, fetcher);
		const signal = fetcher.mock.calls[0][1].signal as AbortSignal;
		stop();
		resolve(response('success'));
		await vi.advanceTimersByTimeAsync(5000);
		expect(signal.aborted).toBe(true);
		expect(h.onSnapshot).not.toHaveBeenCalled();
		expect(h.onComplete).not.toHaveBeenCalled();
		expect(fetcher).toHaveBeenCalledTimes(1);
	});
	it('retries transient failures, then completes terminal errors', async () => {
		vi.useFakeTimers();
		const fetcher = vi
			.fn()
			.mockRejectedValueOnce(new Error('offline'))
			.mockResolvedValue(response('error'));
		const h = handlers();
		const stop = watchOperation('job', h, fetcher);
		await vi.advanceTimersByTimeAsync(1000);
		expect(h.onError).toHaveBeenCalledWith('offline');
		expect(h.onComplete).toHaveBeenCalledExactlyOnceWith(snapshot('error'));
		await vi.advanceTimersByTimeAsync(5000);
		expect(fetcher).toHaveBeenCalledTimes(2);
		stop();
	});
	it('stops polling missing jobs', async () => {
		vi.useFakeTimers();
		const fetcher = vi.fn().mockResolvedValue(new Response(null, { status: 404 }));
		const h = handlers();
		const stop = watchOperation('job', h, fetcher);
		await vi.advanceTimersByTimeAsync(5000);
		expect(fetcher).toHaveBeenCalledTimes(1);
		expect(h.onError).toHaveBeenCalledWith('Job not found');
		stop();
	});
});
