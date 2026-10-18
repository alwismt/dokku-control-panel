import type { OperationJobSnapshot } from './types.ts';

/** Poll one request at a time; disposing aborts work and suppresses late results. */
export function watchOperation(
	jobId: string,
	handlers: {
		onSnapshot: (job: OperationJobSnapshot) => void;
		onComplete: (job: OperationJobSnapshot) => void | Promise<void>;
		onError: (message: string) => void;
	},
	fetcher: typeof fetch = fetch
): () => void {
	const controller = new AbortController();
	let timer: ReturnType<typeof setTimeout> | undefined;
	async function poll() {
		let terminal = false;
		try {
			const res = await fetcher(`/api/operations/jobs/${encodeURIComponent(jobId)}`, {
				headers: { accept: 'application/json' },
				signal: AbortSignal.any([controller.signal, AbortSignal.timeout(15_000)])
			});
			if (controller.signal.aborted) return;
			if (!res.ok) {
				terminal = res.status === 404 || res.status === 401;
				throw new Error(
					res.status === 404
						? 'Job not found'
						: res.status === 401
							? 'Sign in to view progress'
							: 'Could not refresh progress'
				);
			}
			const job = (await res.json()) as OperationJobSnapshot;
			if (controller.signal.aborted) return;
			handlers.onSnapshot(job);
			terminal = job.status === 'success' || job.status === 'error';
			if (terminal) await handlers.onComplete(job);
		} catch (err) {
			if (!controller.signal.aborted)
				handlers.onError(err instanceof Error ? err.message : 'Could not refresh progress');
		} finally {
			if (!terminal && !controller.signal.aborted) timer = setTimeout(() => void poll(), 1000);
		}
	}
	void poll();
	return () => {
		controller.abort();
		clearTimeout(timer);
	};
}
