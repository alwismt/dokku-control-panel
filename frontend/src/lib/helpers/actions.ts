import { goto, invalidateAll as reloadLayout } from '$app/navigation';
import { refreshResources } from '#lib/api/resource.svelte.ts';
import { toast } from 'svelte-sonner';
import { ApiError, api } from '#lib/api/client.ts';
import { resolveAction } from './action-routing.ts';

/** Reads the human-readable `message` that every server action returns. */
export function messageOf(data: unknown, fallback = ''): string {
	if (data && typeof data === 'object' && 'message' in data) {
		const message = (data as { message?: unknown }).message;
		if (typeof message === 'string' && message) return message;
	}
	return fallback;
}

export interface ActionOutcome<T = Record<string, unknown>> {
	ok: boolean;
	message: string;
	data?: T;
}

export async function submitAction<T = Record<string, unknown>>(
	url: string,
	fields: Record<string, string | undefined> = {},
	options: { toast?: boolean; refresh?: boolean; successMessage?: string } = {}
): Promise<ActionOutcome<T>> {
	const { toast: showToast = true, refresh = true } = options;
	const { path, method, body } = resolveAction(url, fields, window.location.pathname);

	try {
		const data = await api<Record<string, unknown>>(path, {
			method,
			body: JSON.stringify(body)
		});
		if (data.success === false)
			throw new ApiError(400, messageOf(data, 'Operation failed'), 'FAILED', data);
		if (typeof data.jobId !== 'string' && typeof data.redirectTo === 'string' && data.redirectTo) {
			await goto(data.redirectTo, { invalidateAll: true });
			return { ok: true, message: '' };
		}
		const message = messageOf(data, options.successMessage ?? '');
		if (showToast && message && typeof data.jobId !== 'string') toast.success(message);
		if (refresh) {
			if (path.startsWith('/api/servers')) await reloadLayout();
			else void refreshResources(undefined, true);
		}
		return { ok: true, message, data: data as T };
	} catch (err) {
		const message =
			err instanceof ApiError ? err.message : 'Network error - could not reach the server';
		if (showToast) toast.error(message);
		return {
			ok: false,
			message,
			data: err instanceof ApiError ? (err.body as T) : undefined
		};
	}
}

export interface ToastEnhanceOptions {
	reset?: boolean;
	onStart?: () => void;
	onSuccess?: (data: Record<string, unknown> | undefined) => void;
	onFailure?: (data: Record<string, unknown> | undefined) => void;
	onDone?: () => void;
	actionUrl?: string;
}

/** Svelte action: `use:toastEnhance={{ reset: true }}` */
export function toastEnhance(node: HTMLFormElement, options: ToastEnhanceOptions = {}) {
	let opts = options;

	async function onSubmit(event: SubmitEvent) {
		event.preventDefault();
		opts.onStart?.();
		const form = event.currentTarget as HTMLFormElement;
		const fd = new FormData(form);
		const fields: Record<string, string | undefined> = {};
		for (const [k, v] of fd.entries()) {
			if (typeof v === 'string') fields[k] = v;
		}
		const actionAttr = opts.actionUrl ?? form.getAttribute('action') ?? '';
		const pagePath = typeof window !== 'undefined' ? window.location.pathname : '/';
		const url = actionAttr.startsWith('?/') ? `${pagePath}${actionAttr}` : actionAttr || pagePath;

		const result = await submitAction(url, fields, { toast: true, refresh: true });
		if (result.ok) {
			opts.onSuccess?.(result.data);
			if (opts.reset) form.reset();
		} else {
			opts.onFailure?.(result.data);
		}
		opts.onDone?.();
	}

	node.addEventListener('submit', onSubmit);
	return {
		update(next: ToastEnhanceOptions) {
			opts = next ?? {};
		},
		destroy() {
			node.removeEventListener('submit', onSubmit);
		}
	};
}
