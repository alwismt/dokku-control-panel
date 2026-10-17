import type { RequestEvent } from '@sveltejs/kit';
import { APIError } from 'better-auth/api';
import { auth } from '$lib/server/auth.ts';
import { auditSecurity } from '$lib/server/security/audit.ts';
import { loginAccountLimiter, loginIpLimiter } from '$lib/server/security/rate-limit.ts';
import { clientIp } from './permissions.ts';

export type LoginResult =
	| { ok: true }
	| { ok: false; reason: 'invalid' }
	| { ok: false; reason: 'rate_limited'; retryAfterSeconds: number };

/**
 * Email/password login for form actions, with brute-force protection.
 * (Direct calls to `/api/auth/sign-in/email` are limited by the same limiters in `hooks.server.ts`.)
 *
 * The result never reveals whether the email exists. The session cookie is set by Better Auth's
 * `sveltekitCookies` plugin.
 */
export async function loginWithPassword(
	event: Pick<RequestEvent, 'request' | 'getClientAddress'>,
	email: string,
	password: string
): Promise<LoginResult> {
	const ip = clientIp(event);
	const normalized = email.trim().toLowerCase();
	const ipKey = `ip:${ip}`;
	const accountKey = `acct:${normalized}`;

	const ipStatus = loginIpLimiter.check(ipKey);
	const accountStatus = loginAccountLimiter.check(accountKey);
	if (!ipStatus.allowed || !accountStatus.allowed) {
		await auditSecurity({ event: 'auth.login.blocked', ip, result: 'error' });
		return {
			ok: false,
			reason: 'rate_limited',
			retryAfterSeconds: Math.max(ipStatus.retryAfterSeconds, accountStatus.retryAfterSeconds)
		};
	}

	try {
		await auth.api.signInEmail({
			body: { email: normalized, password },
			headers: event.request.headers
		});
	} catch (error) {
		if (!(error instanceof APIError)) throw error;
		loginIpLimiter.recordFailure(ipKey);
		loginAccountLimiter.recordFailure(accountKey);
		// Email is recorded for forensics; the password never is.
		await auditSecurity({
			event: 'auth.login.failure',
			actor: { id: null, email: normalized },
			ip,
			result: 'error'
		});
		return { ok: false, reason: 'invalid' };
	}

	loginIpLimiter.reset(ipKey);
	loginAccountLimiter.reset(accountKey);
	await auditSecurity({
		event: 'auth.login.success',
		actor: { id: null, email: normalized },
		ip,
		result: 'success'
	});
	return { ok: true };
}
