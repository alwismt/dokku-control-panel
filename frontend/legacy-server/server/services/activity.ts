import { and, desc, eq, type SQL } from 'drizzle-orm';
import { db } from '$lib/server/db/index.ts';
import { activityLogs } from '$lib/server/db/schema.ts';
import { safeErrorMessage, serializeMetadata } from '$lib/server/security/redact.ts';

export interface Actor {
	id: string | null;
	email: string | null;
}

export const SYSTEM_ACTOR: Actor = { id: null, email: 'system' };

export interface ActivityInput {
	/** Dotted verb, e.g. `app.create`, `config.set`, `auth.login`. */
	action: string;
	resourceType: string;
	resourceName?: string | null;
	actor?: Actor | null;
	result: 'success' | 'error';
	message?: string | null;
	/** Scrubbed automatically, but callers must still never pass secret values. */
	metadata?: unknown;
}

export interface ActivityEntry {
	id: string;
	action: string;
	resourceType: string;
	resourceName: string | null;
	userId: string | null;
	userEmail: string | null;
	result: 'success' | 'error';
	message: string | null;
	metadata: unknown;
	createdAt: Date;
}

/**
 * Persist an activity record. Never throws: failing to write an audit row must not take down the
 * operation being audited (the failure is reported to stderr instead).
 */
export async function logActivity(input: ActivityInput): Promise<void> {
	try {
		await db.insert(activityLogs).values({
			action: input.action,
			resourceType: input.resourceType,
			resourceName: input.resourceName ?? null,
			userId: input.actor?.id ?? null,
			userEmail: input.actor?.email ?? null,
			result: input.result,
			message: input.message ? safeErrorMessage(input.message, '') || null : null,
			metadata: serializeMetadata(input.metadata)
		});
	} catch (error) {
		console.error('[activity] failed to persist activity log:', safeErrorMessage(error));
	}
}

/**
 * Run `fn`, then record success/failure. The original error is re-thrown unchanged.
 * `metadata` must not include secret values.
 */
export async function withActivity<T>(
	input: Omit<ActivityInput, 'result' | 'message'>,
	fn: () => Promise<T>
): Promise<T> {
	try {
		const value = await fn();
		await logActivity({ ...input, result: 'success' });
		return value;
	} catch (error) {
		await logActivity({ ...input, result: 'error', message: safeErrorMessage(error) });
		throw error;
	}
}

export interface ListActivityOptions {
	limit?: number;
	offset?: number;
	resourceType?: string;
	resourceName?: string;
	userId?: string;
}

export async function listActivity(options: ListActivityOptions = {}): Promise<ActivityEntry[]> {
	const limit = Math.min(Math.max(options.limit ?? 50, 1), 200);
	const offset = Math.max(options.offset ?? 0, 0);
	const conditions: SQL[] = [];
	if (options.resourceType) conditions.push(eq(activityLogs.resourceType, options.resourceType));
	if (options.resourceName) conditions.push(eq(activityLogs.resourceName, options.resourceName));
	if (options.userId) conditions.push(eq(activityLogs.userId, options.userId));

	const rows = await db
		.select()
		.from(activityLogs)
		.where(conditions.length ? and(...conditions) : undefined)
		.orderBy(desc(activityLogs.createdAt))
		.limit(limit)
		.offset(offset);

	return rows.map((row) => ({
		id: row.id,
		action: row.action,
		resourceType: row.resourceType,
		resourceName: row.resourceName,
		userId: row.userId,
		userEmail: row.userEmail,
		result: row.result,
		message: row.message,
		metadata: parseJson(row.metadata),
		createdAt: row.createdAt
	}));
}

function parseJson(value: string | null): unknown {
	if (!value) return null;
	try {
		return JSON.parse(value);
	} catch {
		return null;
	}
}
