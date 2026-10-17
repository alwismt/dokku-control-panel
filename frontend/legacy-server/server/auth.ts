import { ORIGIN, BETTER_AUTH_SECRET } from '$app/env/private';
import { betterAuth } from 'better-auth/minimal';
import { drizzleAdapter } from 'better-auth/adapters/drizzle';
import { sveltekitCookies } from 'better-auth/svelte-kit';
import { getRequestEvent } from '$app/server';
import { db } from '$lib/server/db/index.ts';

const secureCookies = ORIGIN.startsWith('https://');

export const auth = betterAuth({
	baseURL: ORIGIN,
	secret: BETTER_AUTH_SECRET,
	trustedOrigins: [ORIGIN],
	database: drizzleAdapter(db, { provider: 'sqlite' }),
	emailAndPassword: {
		enabled: true,
		// Public registration is disabled. The first admin is created exclusively through the
		// one-time setup flow (`auth/setup.ts`), which writes through the internal adapter.
		disableSignUp: true,
		minPasswordLength: 12,
		maxPasswordLength: 128,
		revokeSessionsOnPasswordReset: true
	},
	user: {
		additionalFields: {
			// Server-assigned only (`input: false`): clients can never set or change it.
			role: { type: 'string', required: false, defaultValue: 'admin', input: false }
		}
	},
	session: {
		expiresIn: 60 * 60 * 12, // 12h absolute lifetime
		updateAge: 60 * 60, // sliding refresh at most hourly
		freshAge: 60 * 15, // "fresh" session required for sensitive actions
		// No cookie cache: revoking a session takes effect immediately.
		cookieCache: { enabled: false }
	},
	advanced: {
		cookiePrefix: 'dokku-ui',
		useSecureCookies: secureCookies,
		defaultCookieAttributes: {
			httpOnly: true,
			secure: secureCookies,
			sameSite: 'lax',
			path: '/'
		}
	},
	rateLimit: {
		enabled: true,
		window: 60,
		max: 60,
		customRules: {
			'/sign-in/email': { window: 60, max: 5 },
			'/change-password': { window: 300, max: 5 }
		}
	},
	plugins: [
		sveltekitCookies(getRequestEvent) // make sure this is the last plugin in the array
	]
});
