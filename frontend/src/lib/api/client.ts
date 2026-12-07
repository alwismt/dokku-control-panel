/**
 * Browser API client for the Go backend. All requests are same-origin
 * (`/api/*`); Vite proxies them to Go during development.
 */

export class ApiError extends Error {
	status: number;
	code: string;
	body: unknown;
	constructor(status: number, message: string, code = 'ERROR', body?: unknown) {
		super(message);
		this.name = 'ApiError';
		this.status = status;
		this.code = code;
		this.body = body;
	}
}

export type Settled<T> =
	{ ok: true; data: T } | { ok: false; error: string; code: string; disconnected: boolean };

async function parseBody(res: Response): Promise<unknown> {
	const text = await res.text();
	if (!text) return null;
	try {
		return JSON.parse(text);
	} catch {
		return text;
	}
}

export async function api<T = unknown>(
	path: string,
	init: RequestInit = {},
	fetcher: typeof fetch = fetch
): Promise<T> {
	const headers = new Headers(init.headers);
	if (init.body && !(init.body instanceof FormData) && !headers.has('content-type')) {
		headers.set('content-type', 'application/json');
	}
	headers.set('accept', 'application/json');

	const res = await fetcher(path, {
		credentials: 'same-origin',
		...init,
		headers
	});
	const body = await parseBody(res);
	if (!res.ok) {
		const obj = body && typeof body === 'object' ? (body as Record<string, unknown>) : {};
		const message =
			(typeof obj.message === 'string' && obj.message) ||
			(typeof obj.error === 'string' && obj.error) ||
			`Request failed (${res.status})`;
		const code =
			(typeof obj.code === 'string' && obj.code) ||
			(typeof obj.error === 'string' && obj.error) ||
			'ERROR';
		// Expected when Dokku/executor is offline locally — do not spam client-error reports.
		if (
			res.status === 401 &&
			typeof window !== 'undefined' &&
			!path.startsWith('/api/auth/') &&
			path !== '/api/layout'
		)
			window.dispatchEvent(new Event('panel:auth-required'));
		const expectedOffline =
			res.status === 503 || code === 'EXECUTOR_UNAVAILABLE' || code === 'DOKKU_UNAVAILABLE';
		if (res.status >= 500 && !expectedOffline) {
			void import('#lib/client-errors.ts').then(({ reportClientError }) => {
				reportClientError({
					message: `API ${res.status}: ${message}`,
					path: path.split('?')[0],
					status: res.status
				});
			});
		}
		throw new ApiError(res.status, message, code, body);
	}
	return body as T;
}

export function apiGet<T>(
	path: string,
	fetcher: typeof fetch = fetch,
	signal?: AbortSignal
): Promise<T> {
	return api<T>(path, { signal }, fetcher);
}

export async function apiGetProgress<T>(
	path: string,
	fetcher: typeof fetch,
	signal: AbortSignal,
	onProgress: (stage: string) => void,
	onPartial?: (value: Partial<T>) => void
): Promise<T> {
	const res = await fetcher(path, {
		credentials: 'same-origin',
		signal,
		headers: { accept: 'text/event-stream' }
	});
	if (!res.ok) {
		const body = await parseBody(res);
		const obj = body && typeof body === 'object' ? (body as Record<string, unknown>) : {};
		if (res.status === 401 && typeof window !== 'undefined') {
			window.dispatchEvent(new Event('panel:auth-required'));
		}
		const code =
			(typeof obj.code === 'string' && obj.code) ||
			(typeof obj.error === 'string' && obj.error) ||
			'ERROR';
		const message =
			(typeof obj.message === 'string' && obj.message) ||
			(typeof obj.error === 'string' && obj.error) ||
			`Request failed (${res.status})`;
		if (
			res.status >= 500 &&
			res.status !== 503 &&
			code !== 'EXECUTOR_UNAVAILABLE' &&
			code !== 'DOKKU_UNAVAILABLE'
		) {
			void import('#lib/client-errors.ts').then(({ reportClientError }) => {
				reportClientError({
					message: `API ${res.status}: ${message}`,
					path: path.split('?')[0],
					status: res.status
				});
			});
		}
		throw new ApiError(res.status, message, code, body);
	}
	if (!res.body) throw new ApiError(res.status, 'Progress stream unavailable');

	const reader = res.body.getReader();
	const decoder = new TextDecoder();
	let buffer = '';
	let eventName = 'message';
	let dataLines: string[] = [];
	const consumeFrame = (): T | undefined => {
		if (!dataLines.length) {
			eventName = 'message';
			return;
		}
		let payload: Record<string, unknown>;
		try {
			payload = JSON.parse(dataLines.join('\n')) as Record<string, unknown>;
		} catch {
			throw new ApiError(500, 'Invalid progress response');
		}
		dataLines = [];
		const currentEvent = eventName;
		eventName = 'message';
		if (currentEvent === 'stage' && typeof payload.message === 'string')
			onProgress(payload.message);
		if (currentEvent === 'partial') onPartial?.(payload as Partial<T>);
		if (currentEvent === 'error') {
			throw new ApiError(
				500,
				typeof payload.message === 'string' ? payload.message : 'Could not load applications',
				typeof payload.code === 'string' ? payload.code : 'ERROR'
			);
		}
		if (currentEvent === 'result') return payload as T;
		return;
	};
	try {
		while (true) {
			const { value, done } = await reader.read();
			buffer = (buffer + decoder.decode(value, { stream: !done })).replace(/\r\n/g, '\n');
			let boundary: number;
			while ((boundary = buffer.indexOf('\n\n')) >= 0) {
				const frame = buffer.slice(0, boundary).replace(/\r/g, '');
				buffer = buffer.slice(boundary + 2);
				for (const line of frame.split('\n')) {
					if (line.startsWith('event:')) eventName = line.slice(6).trim();
					else if (line.startsWith('data:')) dataLines.push(line.slice(5).trimStart());
				}
				const result = consumeFrame();
				if (result !== undefined) {
					void reader.cancel();
					return result;
				}
			}
			if (done) break;
		}
		throw new ApiError(500, 'Application progress stream ended before results arrived');
	} finally {
		void reader.cancel().catch(() => {});
	}
}

export function apiPost<T>(path: string, body?: unknown): Promise<T> {
	return api<T>(path, {
		method: 'POST',
		body: body === undefined ? undefined : JSON.stringify(body)
	});
}
