import { goto, invalidateAll } from '$app/navigation';
import { toast } from 'svelte-sonner';
import { ApiError, api } from '$lib/api/client.ts';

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

/**
 * Map legacy SvelteKit action URLs (`/apps?/restart`) to Go REST endpoints.
 */
function resolveAction(
	url: string,
	fields: Record<string, string | undefined>
): { path: string; method: 'POST' | 'PUT' | 'DELETE'; body: Record<string, unknown> } {
	const body: Record<string, unknown> = {};
	for (const [k, v] of Object.entries(fields)) if (v !== undefined) body[k] = v;

	const [pathPart, actionPart] = url.split('?/');
	const action = actionPart ?? '';
	const path = pathPart.replace(/\?.*$/, '');

	if (path.startsWith('/api/')) {
		return { path, method: 'POST', body };
	}

	if (path === '/apps' || path === '/apps/') {
		const name = String(fields.name ?? '');
		switch (action) {
			case 'startCreate':
				return { path: '/api/apps', method: 'POST', body: { name } };
			case 'startDestroy':
				return {
					path: `/api/apps/${encodeURIComponent(name)}`,
					method: 'DELETE',
					body: { confirm: fields.confirm }
				};
			case 'restart':
			case 'rebuild':
			case 'start':
			case 'stop':
				return {
					path: `/api/apps/${encodeURIComponent(name)}/${action}`,
					method: 'POST',
					body: {}
				};
		}
	}

	if (path === '/services' || path === '/services/') {
		if (action === 'startProvision') {
			return {
				path: '/api/services',
				method: 'POST',
				body: { plugin: fields.plugin, name: fields.name }
			};
		}
	}

	if (path === '/servers' || path === '/servers/') {
		if (action === 'select') {
			return { path: '/api/servers/select', method: 'POST', body: { serverId: fields.serverId } };
		}
		if (action === 'delete') {
			return {
				path: `/api/servers/${encodeURIComponent(String(fields.serverId ?? ''))}`,
				method: 'DELETE',
				body: {}
			};
		}
		if (action === 'create') {
			return { path: '/api/servers', method: 'POST', body };
		}
	}

	if (action) {
		const base = path.startsWith('/') ? path : `/${path}`;
		const appMatch = base.match(/^\/apps\/([^/]+)/);
		if (appMatch) {
			const name = decodeURIComponent(appMatch[1]);
			const map: Record<string, string> = {
				refreshInfrastructure: `/api/apps/${encodeURIComponent(name)}/infrastructure/refresh`,
				add: `/api/apps/${encodeURIComponent(name)}/domains/add`,
				remove: `/api/apps/${encodeURIComponent(name)}/domains/remove`,
				set: `/api/apps/${encodeURIComponent(name)}/env/set`,
				bulk: `/api/apps/${encodeURIComponent(name)}/env/bulk`,
				unset: `/api/apps/${encodeURIComponent(name)}/env/unset`,
				reveal: `/api/apps/${encodeURIComponent(name)}/env/reveal`,
				scale: `/api/apps/${encodeURIComponent(name)}/processes/scale`,
				restart: `/api/apps/${encodeURIComponent(name)}/processes/restart`,
				enable: `/api/apps/${encodeURIComponent(name)}/tls/enable`,
				disable: `/api/apps/${encodeURIComponent(name)}/tls/disable`,
				saveMetadata: `/api/apps/${encodeURIComponent(name)}/metadata`
			};
			if (map[action]) {
				const method = action === 'saveMetadata' ? 'PUT' : 'POST';
				return { path: map[action], method, body };
			}
		}
		const svcMatch = base.match(/^\/services\/([^/]+)\/([^/]+)/);
		if (svcMatch) {
			const plugin = decodeURIComponent(svcMatch[1]);
			const name = decodeURIComponent(svcMatch[2]);
			const prefix = `/api/services/${encodeURIComponent(plugin)}/${encodeURIComponent(name)}`;
			const map: Record<string, { path: string; method: 'POST' | 'DELETE' }> = {
				link: { path: `${prefix}/link`, method: 'POST' },
				unlink: { path: `${prefix}/unlink`, method: 'POST' },
				startDestroy: { path: prefix, method: 'DELETE' },
				start: { path: `${prefix}/start`, method: 'POST' },
				stop: { path: `${prefix}/stop`, method: 'POST' },
				restart: { path: `${prefix}/restart`, method: 'POST' }
			};
			if (map[action]) return { path: map[action].path, method: map[action].method, body };
		}
		if (base === '/docker' && action === 'refresh') {
			return { path: '/api/docker/refresh', method: 'POST', body: {} };
		}
		if (base === '/users' && action === 'changePassword') {
			return { path: '/api/auth/change-password', method: 'POST', body };
		}
	}

	return { path: path.startsWith('/api/') ? path : `/api${path}`, method: 'POST', body };
}

export async function submitAction<T = Record<string, unknown>>(
	url: string,
	fields: Record<string, string | undefined> = {},
	options: { toast?: boolean; refresh?: boolean; successMessage?: string } = {}
): Promise<ActionOutcome<T>> {
	const { toast: showToast = true, refresh = true } = options;
	const { path, method, body } = resolveAction(url, fields);

	try {
		const data = await api<Record<string, unknown>>(path, {
			method,
			body: JSON.stringify(body)
		});
		if (typeof data.redirectTo === 'string' && data.redirectTo) {
			await goto(data.redirectTo, { invalidateAll: true });
			return { ok: true, message: '' };
		}
		const message = messageOf(data, options.successMessage ?? '');
		if (showToast && message) toast.success(message);
		if (refresh) await invalidateAll();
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
		const url = actionAttr.startsWith('?/')
			? `${pagePath}${actionAttr}`
			: actionAttr || pagePath;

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

export const apiEnhance = toastEnhance;
