import type { HandleClientError } from '@sveltejs/kit';
import { reportClientError } from '$lib/client-errors.ts';

export const handleError: HandleClientError = ({ error, status, message, event }) => {
	const err = error instanceof Error ? error : undefined;
	reportClientError({
		message: err?.message || message || 'Client error',
		stack: err?.stack,
		path: event.url.pathname,
		status
	});
	return { message: status === 404 ? 'Not found' : message || 'Internal Error' };
};
