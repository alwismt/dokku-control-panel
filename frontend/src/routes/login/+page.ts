import { redirect } from '@sveltejs/kit';
import type { PageLoad } from './$types';
import { apiGet } from '#lib/api/client.ts';

function safeRedirectPath(value: string | null): string {
	if (!value || !value.startsWith('/') || value.startsWith('//') || value.includes('\\'))
		return '/';
	return value;
}

export const load: PageLoad = async ({ url }) => {
	try {
		const setup = await apiGet<{ required: boolean }>('/api/setup/status');
		if (setup.required) redirect(303, '/setup');
	} catch {
		/* continue to login */
	}
	try {
		const session = await apiGet<{ user: { id: string } | null }>('/api/auth/session');
		if (session.user) redirect(303, safeRedirectPath(url.searchParams.get('redirectTo')));
	} catch {
		/* not signed in */
	}
	return { redirectTo: safeRedirectPath(url.searchParams.get('redirectTo')) };
};
