/**
 * Report SPA / client errors to the Go backend so they appear in the serve terminal.
 * Never sends cookies, tokens, or request bodies.
 */

const recent = new Set<string>();

function fingerprint(message: string, path: string): string {
	return `${path}|${message}`.slice(0, 300);
}

export function reportClientError(input: {
	message: string;
	stack?: string;
	path?: string;
	status?: number;
}): void {
	if (typeof fetch !== 'function') return;
	const message = (input.message || 'unknown error').slice(0, 500);
	const path = (input.path || (typeof location !== 'undefined' ? location.pathname : '')).slice(
		0,
		200
	);
	const key = fingerprint(message, path);
	if (recent.has(key)) return;
	recent.add(key);
	setTimeout(() => recent.delete(key), 15_000);

	const body: Record<string, unknown> = { message, path };
	if (input.stack) body.stack = input.stack.slice(0, 2000);
	if (typeof input.status === 'number') body.status = input.status;

	void fetch('/api/client-errors', {
		method: 'POST',
		credentials: 'same-origin',
		headers: { 'content-type': 'application/json', accept: 'application/json' },
		body: JSON.stringify(body)
	}).catch(() => {
		/* ignore reporter failures */
	});
}

let installed = false;

export function installClientErrorReporting(): void {
	if (installed || typeof window === 'undefined') return;
	installed = true;

	window.addEventListener('error', (event) => {
		const err = event.error;
		reportClientError({
			message: err instanceof Error ? err.message : event.message || 'window.error',
			stack: err instanceof Error ? err.stack : undefined,
			path: typeof location !== 'undefined' ? location.pathname : undefined
		});
	});

	window.addEventListener('unhandledrejection', (event) => {
		const reason = event.reason;
		reportClientError({
			message: reason instanceof Error ? reason.message : String(reason ?? 'unhandledrejection'),
			stack: reason instanceof Error ? reason.stack : undefined,
			path: typeof location !== 'undefined' ? location.pathname : undefined
		});
	});
}
