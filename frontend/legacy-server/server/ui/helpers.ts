import { fail, isHttpError, isRedirect, redirect, type RequestEvent } from '@sveltejs/kit';
import { requireAdmin, type AdminContext } from '$lib/server/auth/permissions.ts';
import { DokkuError, httpStatusForDokkuError } from '$lib/server/dokku/types.ts';
import { ValidationError } from '$lib/server/dokku/validation.ts';
import { safeErrorMessage } from '$lib/server/security/redact.ts';
import { SetupError } from '$lib/server/auth/setup.ts';

/**
 * Glue between SvelteKit load functions / form actions and the application services.
 * Nothing here ever touches secret values.
 */

/** Error codes that mean "we could not talk to Dokku at all" (as opposed to "Dokku said no"). */
const CONNECTION_CODES = new Set(['EXECUTOR_UNAVAILABLE', 'TIMEOUT']);
const CONNECTION_HINT = /spawn|ENOENT|EACCES|executor|socket|ECONN|docker daemon|SSH |timed out/i;

export type Settled<T> =
	| { ok: true; data: T }
	| { ok: false; error: string; code: string; disconnected: boolean };

export function isDisconnected(error: unknown): boolean {
	if (!(error instanceof DokkuError)) return false;
	if (CONNECTION_CODES.has(error.code)) return true;
	return error.code === 'FAILED' && CONNECTION_HINT.test(error.message);
}

/** User-presentable message for any error thrown by a service. Never contains secrets. */
export function errorMessage(error: unknown, fallback = 'Something went wrong'): string {
	if (error instanceof DokkuError || error instanceof ValidationError) return error.message;
	if (error instanceof SetupError) return error.message;
	return safeErrorMessage(error, fallback);
}

export function errorStatus(error: unknown): 400 | 403 | 404 | 409 | 429 | 500 | 502 | 503 | 504 {
	if (error instanceof ValidationError) return 400;
	if (error instanceof DokkuError) return httpStatusForDokkuError(error) as 400;
	return 500;
}

/**
 * Settle a promise into a plain, serialisable result. Used so that load functions can stream
 * several independent sections (each rendering its own skeleton / error state) and so a failing
 * Dokku call never takes the whole page down.
 */
export async function settle<T>(promise: Promise<T> | (() => Promise<T>)): Promise<Settled<T>> {
	try {
		const data = await (typeof promise === 'function' ? promise() : promise);
		return { ok: true, data };
	} catch (error) {
		const code = error instanceof DokkuError ? error.code : 'ERROR';
		return {
			ok: false,
			error: errorMessage(error, 'Could not load data'),
			code,
			disconnected: isDisconnected(error)
		};
	}
}

export function admin(event: Pick<RequestEvent, 'locals' | 'url' | 'getClientAddress'>): AdminContext {
	return requireAdmin(event);
}

export interface ActionSuccess {
	success: true;
	message: string;
}

/**
 * Wrap a mutating form action: authorise, run, and turn errors into `fail()` responses that carry
 * a `message` for the toast. The callback returns the success message.
 */
export async function perform(
	event: RequestEvent,
	run: (ctx: AdminContext & { form: FormData }) => Promise<string | void> | string | void,
	fallbackMessage = 'Done'
) {
	const ctx = admin(event);
	const form = await event.request.formData();
	try {
		const message = await run({ ...ctx, form });
		return { success: true as const, message: message || fallbackMessage };
	} catch (error) {
		// Re-throw SvelteKit control-flow (redirect/error) thrown by `run`.
		if (isRedirect(error) || isHttpError(error)) throw error;
		return fail(errorStatus(error), {
			success: false as const,
			message: errorMessage(error, 'The action failed')
		});
	}
}

/** Redirect with a one-shot toast shown by the dashboard layout (`?toast=...`). */
export function flashRedirect(
	location: string,
	message: string,
	type: 'success' | 'error' | 'info' = 'success'
): never {
	const url = new URL(location, 'http://localhost');
	url.searchParams.set('toast', message);
	if (type !== 'success') url.searchParams.set('toastType', type);
	redirect(303, `${url.pathname}${url.search}${url.hash}`);
}

/** `String(form.get(key))` that never returns `null`. */
export function field(form: FormData, key: string): string {
	const value = form.get(key);
	return typeof value === 'string' ? value : '';
}

export function fields(form: FormData, key: string): string[] {
	return form.getAll(key).filter((v): v is string => typeof v === 'string');
}
