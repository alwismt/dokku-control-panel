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
	| { ok: true; data: T }
	| { ok: false; error: string; code: string; disconnected: boolean };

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
	init: RequestInit = {}
): Promise<T> {
	const headers = new Headers(init.headers);
	if (init.body && !(init.body instanceof FormData) && !headers.has('content-type')) {
		headers.set('content-type', 'application/json');
	}
	headers.set('accept', 'application/json');

	const res = await fetch(path, {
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
		const expectedOffline =
			res.status === 503 || code === 'EXECUTOR_UNAVAILABLE' || code === 'DOKKU_UNAVAILABLE';
		if (res.status >= 500 && !expectedOffline) {
			void import('$lib/client-errors.ts').then(({ reportClientError }) => {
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

export function apiGet<T>(path: string): Promise<T> {
	return api<T>(path);
}

export function apiPost<T>(path: string, body?: unknown): Promise<T> {
	return api<T>(path, {
		method: 'POST',
		body: body === undefined ? undefined : JSON.stringify(body)
	});
}

export function apiPut<T>(path: string, body?: unknown): Promise<T> {
	return api<T>(path, {
		method: 'PUT',
		body: body === undefined ? undefined : JSON.stringify(body)
	});
}

export function apiDelete<T>(path: string, body?: unknown): Promise<T> {
	return api<T>(path, {
		method: 'DELETE',
		body: body === undefined ? undefined : JSON.stringify(body)
	});
}

/** Mutating action helper used by UI components (replaces SvelteKit form actions). */
export async function apiAction(
	path: string,
	body: Record<string, unknown> = {},
	method: 'POST' | 'PUT' | 'DELETE' = 'POST'
): Promise<{ success: boolean; message: string; [k: string]: unknown }> {
	const res = await api<Record<string, unknown>>(path, {
		method,
		body: JSON.stringify(body)
	});
	return {
		success: res.success !== false,
		message: typeof res.message === 'string' ? res.message : 'Done',
		...res
	};
}
