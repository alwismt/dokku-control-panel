import type { Cookies } from '@sveltejs/kit';
import { ORIGIN } from '$app/env/private';
import { ACTIVE_SERVER_COOKIE } from './constants.ts';

const SECURE = ORIGIN.startsWith('https://');

export function setActiveServerCookie(cookies: Cookies, serverId: string): void {
	cookies.set(ACTIVE_SERVER_COOKIE, serverId, {
		path: '/',
		httpOnly: true,
		sameSite: 'lax',
		secure: SECURE,
		maxAge: 60 * 60 * 24 * 365
	});
}
