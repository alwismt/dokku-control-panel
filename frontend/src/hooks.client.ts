import type { HandleClientError } from '@sveltejs/kit/hooks';
import { reportClientError } from '#lib/client-errors.ts';

export const handleError: HandleClientError = ({ error, kind, event }) => {
	const err = error instanceof Error ? error : undefined;
	const status = kind === 'unknown' ? 500 : (error.status ?? 500);
	const message =
		kind === 'unknown' ? err?.message || 'Internal Error' : error.message || 'Internal Error';
	reportClientError({ message, stack: err?.stack, path: event.url.pathname, status });
	return {
		message: status === 404 ? 'Not found' : kind === 'unknown' ? 'Internal Error' : message
	};
};
