import { ApiError, type Settled } from '#lib/api/client.ts';

export function okSettled<T>(data: T): Settled<T> {
	return { ok: true, data };
}

export function isDisconnected(err: ApiError): boolean {
	return (
		err.status === 503 ||
		err.code === 'EXECUTOR_UNAVAILABLE' ||
		err.code === 'DOKKU_UNAVAILABLE' ||
		/executor\.sock|unreachable|ECONNREFUSED/i.test(err.message)
	);
}

export function failSettled<T = never>(err: unknown): Settled<T> {
	if (err instanceof ApiError) {
		return {
			ok: false,
			error: err.message,
			code: err.code,
			disconnected: isDisconnected(err)
		};
	}
	const message = err instanceof Error ? err.message : 'Something went wrong';
	return { ok: false, error: message, code: 'ERROR', disconnected: false };
}

/** Run an API call and wrap the result as Settled without throwing. */
export async function settleCall<T>(fn: () => Promise<T>): Promise<Settled<T>> {
	try {
		return okSettled(await fn());
	} catch (err) {
		return failSettled(err);
	}
}
