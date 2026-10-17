import { logActivity, type Actor } from '$lib/server/services/activity.ts';
import { redactSecretsInText, sanitizeMetadata } from '$lib/server/security/redact.ts';

/**
 * Security-relevant events (logins, setup, authorization failures).
 *
 * Each event is written to the activity table (resourceType `security`) AND emitted as a single
 * structured JSON line on stdout so it can be shipped by the process supervisor / journald.
 * Details are scrubbed; never pass passwords or tokens.
 */
export type SecurityEvent =
	| 'auth.login.success'
	| 'auth.login.failure'
	| 'auth.login.blocked'
	| 'auth.logout'
	| 'auth.forbidden'
	| 'auth.unauthenticated'
	| 'setup.token.created'
	| 'setup.token.invalid'
	| 'setup.blocked'
	| 'setup.completed'
	| 'logs.stream.rejected';

export interface SecurityAuditInput {
	event: SecurityEvent;
	actor?: Actor | null;
	ip?: string | null;
	result: 'success' | 'error';
	message?: string;
	details?: Record<string, unknown>;
}

export async function auditSecurity(input: SecurityAuditInput): Promise<void> {
	const details = { ip: input.ip ?? undefined, ...input.details };
	console.info(
		JSON.stringify({
			ts: new Date().toISOString(),
			type: 'security',
			event: input.event,
			result: input.result,
			actor: input.actor?.email ?? undefined,
			message: input.message ? redactSecretsInText(input.message) : undefined,
			details: sanitizeMetadata(details)
		})
	);
	await logActivity({
		action: input.event,
		resourceType: 'security',
		actor: input.actor ?? null,
		result: input.result,
		message: input.message,
		metadata: details
	});
}
