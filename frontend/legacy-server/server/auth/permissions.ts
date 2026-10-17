import { error, type RequestEvent } from '@sveltejs/kit';
import type { Actor } from '$lib/server/services/activity.ts';
import { auditSecurity } from '$lib/server/security/audit.ts';

/**
 * Authorization helpers for routes, form actions and `load` functions.
 *
 * The hook (`hooks.server.ts`) only guarantees "has a session" for protected paths. Anything that
 * performs a privileged action MUST additionally call `requireAdmin(event)` itself - do not rely
 * on path-based protection alone.
 */

export type AuthenticatedUser = NonNullable<App.Locals['user']>;

export interface AdminContext {
	user: AuthenticatedUser;
	actor: Actor;
}

type EventLike = Pick<RequestEvent, 'locals'> &
	Partial<Pick<RequestEvent, 'getClientAddress' | 'url'>>;

export function isAdmin(user: App.Locals['user'] | null | undefined): user is AuthenticatedUser {
	return !!user && user.role === 'admin';
}

export function actorOf(user: AuthenticatedUser): Actor {
	return { id: user.id, email: user.email };
}

/**
 * Only allow same-site relative redirect targets (`/apps/foo?x=1`). Rejects absolute URLs,
 * protocol-relative (`//evil.com`) and backslash tricks (open-redirect protection).
 */
export function safeRedirectPath(value: string | null | undefined, fallback = '/'): string {
	if (!value || !value.startsWith('/') || value.startsWith('//') || value.includes('\\'))
		return fallback;
	for (let i = 0; i < value.length; i++) if (value.charCodeAt(i) < 32) return fallback; // control chars
	return value;
}

export function clientIp(event: Partial<Pick<RequestEvent, 'getClientAddress'>>): string {
	try {
		return event.getClientAddress?.() ?? 'unknown';
	} catch {
		return 'unknown';
	}
}

/** Throws a 401 unless a session user is present. */
export function requireUser(event: EventLike): AuthenticatedUser {
	const user = event.locals.user;
	if (!user) error(401, 'Authentication required');
	return user;
}

/** Throws 401 (no session) or 403 (not an admin). Returns the user and an audit `Actor`. */
export function requireAdmin(event: EventLike): AdminContext {
	const user = requireUser(event);
	if (!isAdmin(user)) {
		void auditSecurity({
			event: 'auth.forbidden',
			actor: actorOf(user),
			ip: clientIp(event),
			result: 'error',
			details: { path: event.url?.pathname }
		});
		error(403, 'Administrator access required');
	}
	return { user, actor: actorOf(user) };
}
