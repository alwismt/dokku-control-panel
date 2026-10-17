import { createHash, randomBytes, timingSafeEqual } from 'node:crypto';
import { chmod, mkdir, readFile, rm, writeFile } from 'node:fs/promises';
import { dirname, resolve } from 'node:path';
import { count } from 'drizzle-orm';
import { z } from 'zod';
import { SETUP_TOKEN_FILE } from '$app/env/private';
import { auth } from '$lib/server/auth.ts';
import { db } from '$lib/server/db/index.ts';
import { SETTING_SETUP_COMPLETE, settings, user } from '$lib/server/db/schema.ts';
import { emailSchema, passwordSchema } from '$lib/server/dokku/validation.ts';
import { auditSecurity } from '$lib/server/security/audit.ts';
import { setupLimiter } from '$lib/server/security/rate-limit.ts';
import { safeErrorMessage } from '$lib/server/security/redact.ts';

/**
 * One-time first-run setup.
 *
 *  - While NO user exists, a random token is kept in `SETUP_TOKEN_FILE` (mode 0600). Whoever can
 *    read that file (i.e. the server operator) can create the first admin from `/setup`.
 *  - Once a user exists, setup is permanently closed: the token file is deleted, tokens are
 *    rejected, and `/setup` redirects to `/login` (see hooks). There is no way to create further
 *    users through this path.
 *  - Public sign-up is disabled in Better Auth, so this is the only way an account appears.
 */

const TOKEN_FILE = resolve(SETUP_TOKEN_FILE ?? './data/setup.token');
const TOKEN_BYTES = 32;

export type SetupErrorCode =
	'SETUP_COMPLETE' | 'INVALID_TOKEN' | 'RATE_LIMITED' | 'INVALID_INPUT' | 'FAILED';

export class SetupError extends Error {
	readonly code: SetupErrorCode;
	readonly retryAfterSeconds?: number;
	constructor(code: SetupErrorCode, message: string, retryAfterSeconds?: number) {
		super(message);
		this.name = 'SetupError';
		this.code = code;
		this.retryAfterSeconds = retryAfterSeconds;
	}
}

export function getSetupTokenPath(): string {
	return TOKEN_FILE;
}

// --- state -----------------------------------------------------------------------------------

let usersExistCache = false; // only ever cached as `true`: once setup is done it stays done

export async function hasUsers(): Promise<boolean> {
	if (usersExistCache) return true;
	const [row] = await db.select({ n: count() }).from(user);
	const exists = (row?.n ?? 0) > 0;
	if (exists) usersExistCache = true;
	return exists;
}

export async function isSetupRequired(): Promise<boolean> {
	return !(await hasUsers());
}

// --- token -----------------------------------------------------------------------------------

/** Constant-time comparison (hashes both sides so lengths never leak). */
export function tokensMatch(expected: string, candidate: string): boolean {
	const a = createHash('sha256').update(expected).digest();
	const b = createHash('sha256').update(candidate).digest();
	return timingSafeEqual(a, b);
}

async function readToken(): Promise<string | null> {
	try {
		const value = (await readFile(TOKEN_FILE, 'utf8')).trim();
		return value.length >= 32 ? value : null;
	} catch {
		return null;
	}
}

async function removeToken(): Promise<void> {
	await rm(TOKEN_FILE, { force: true });
}

/**
 * Make sure a setup token file exists when (and only when) setup is still required.
 * Returns the file path when a token is available, `null` when setup is already complete.
 * Called at server start and lazily on `/setup`. The token VALUE is never logged.
 */
export async function ensureSetupToken(): Promise<string | null> {
	if (await hasUsers()) {
		await removeToken(); // stale token from before setup finished
		return null;
	}
	if (await readToken()) {
		await chmod(TOKEN_FILE, 0o600).catch(() => {});
		return TOKEN_FILE;
	}
	await mkdir(dirname(TOKEN_FILE), { recursive: true, mode: 0o700 });
	await rm(TOKEN_FILE, { force: true });
	const token = randomBytes(TOKEN_BYTES).toString('base64url');
	try {
		await writeFile(TOKEN_FILE, `${token}\n`, { mode: 0o600, flag: 'wx' });
	} catch (error) {
		// Lost a race with a concurrent caller that created the file first: that token is valid.
		if ((error as NodeJS.ErrnoException).code === 'EEXIST') return TOKEN_FILE;
		throw error;
	}
	console.info(`[setup] First-run setup required. Read the one-time token from: ${TOKEN_FILE}`);
	await auditSecurity({ event: 'setup.token.created', result: 'success' });
	return TOKEN_FILE;
}

export async function verifySetupToken(candidate: string): Promise<boolean> {
	if (await hasUsers()) return false;
	const expected = await readToken();
	if (!expected) return false;
	return tokensMatch(expected, candidate.trim());
}

// --- first admin -----------------------------------------------------------------------------

export const firstAdminSchema = z.object({
	token: z.string().min(1).max(256),
	name: z.string().trim().min(1, 'Name is required').max(100),
	email: emailSchema,
	password: passwordSchema
});

export type FirstAdminInput = z.input<typeof firstAdminSchema>;

let queue: Promise<unknown> = Promise.resolve();
/** Serialise setup attempts so two concurrent requests can never both create an admin. */
function exclusive<T>(fn: () => Promise<T>): Promise<T> {
	const run = queue.then(fn, fn);
	queue = run.catch(() => {});
	return run;
}

/**
 * Create the first administrator. Fails unless the token matches AND no user exists yet.
 * `ip` is used for brute-force limiting of the token.
 */
export async function createFirstAdmin(
	input: FirstAdminInput,
	ip: string
): Promise<{ userId: string }> {
	const limit = setupLimiter.check(ip);
	if (!limit.allowed) {
		await auditSecurity({ event: 'setup.blocked', ip, result: 'error', message: 'Rate limited' });
		throw new SetupError(
			'RATE_LIMITED',
			'Too many attempts. Try again later.',
			limit.retryAfterSeconds
		);
	}

	const parsed = firstAdminSchema.safeParse(input);
	if (!parsed.success) {
		throw new SetupError('INVALID_INPUT', parsed.error.issues.map((i) => i.message).join('; '));
	}
	const { token, name, email, password } = parsed.data;

	return exclusive(async () => {
		if (await hasUsers()) {
			await auditSecurity({
				event: 'setup.blocked',
				ip,
				result: 'error',
				message: 'Setup already complete'
			});
			throw new SetupError('SETUP_COMPLETE', 'Setup has already been completed');
		}
		if (!(await verifySetupToken(token))) {
			const status = setupLimiter.recordFailure(ip);
			await auditSecurity({ event: 'setup.token.invalid', ip, result: 'error' });
			throw new SetupError(
				status.allowed ? 'INVALID_TOKEN' : 'RATE_LIMITED',
				status.allowed ? 'Invalid setup token' : 'Too many attempts. Try again later.',
				status.retryAfterSeconds || undefined
			);
		}

		// `disableSignUp` blocks the public endpoint (even for server-side calls), so the account is
		// created through Better Auth's internal adapter, with the same password hashing it uses.
		const ctx = await auth.$context;
		let userId: string | undefined;
		try {
			const created = await ctx.internalAdapter.createUser(
				{ email, name, emailVerified: true, role: 'admin' },
				{ method: 'email-password' }
			);
			userId = created.id;
			const hash = await ctx.password.hash(password);
			await ctx.internalAdapter.linkAccount({
				userId,
				providerId: 'credential',
				accountId: userId,
				password: hash
			});
			await db
				.insert(settings)
				.values({ key: SETTING_SETUP_COMPLETE, value: 'true', updatedBy: userId })
				.onConflictDoNothing();
		} catch (error) {
			// Don't leave a half-created, password-less user behind (it would lock setup forever).
			if (userId) await ctx.internalAdapter.deleteUser(userId).catch(() => {});
			console.error('[setup] failed to create first admin:', safeErrorMessage(error));
			throw new SetupError('FAILED', 'Could not create the administrator account');
		}

		usersExistCache = true;
		setupLimiter.reset(ip);
		await removeToken();
		await auditSecurity({
			event: 'setup.completed',
			actor: { id: userId, email },
			ip,
			result: 'success'
		});
		return { userId };
	});
}
