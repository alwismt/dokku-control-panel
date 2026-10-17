import { appendFileSync, chmodSync, closeSync, mkdirSync, openSync } from 'node:fs';
import { dirname } from 'node:path';

/**
 * Append-only JSON-lines audit log of every executor request.
 *
 * Contains: timestamp, request id, operation, audit-safe params (names only - never env VALUES),
 * outcome, exit code, duration and the (unauthenticated, informational) actor string supplied by
 * the web app. Contains NO stdout/stderr and no secrets.
 */
export interface AuditEntry {
	requestId: string;
	op: string;
	/** From `OperationDef.describe` - safe by construction. Absent for rejected requests. */
	params?: Record<string, unknown>;
	result: 'ok' | 'failed' | 'timeout' | 'rejected' | 'error' | 'stream-end';
	exitCode?: number | null;
	durationMs?: number;
	reason?: string;
	/** Claimed by the caller; informational only. */
	actor?: string;
	mutating?: boolean;
}

export interface AuditLog {
	write(entry: AuditEntry): void;
}

const SAFE_TOKEN = /[^A-Za-z0-9@._:+\- ]/g;

/** Keep free-form caller-provided strings short and free of control characters. */
export function cleanLabel(value: unknown, max = 100): string | undefined {
	if (typeof value !== 'string') return undefined;
	const cleaned = value.replace(SAFE_TOKEN, '?').slice(0, max);
	return cleaned || undefined;
}

export function createAuditLog(path: string | null): AuditLog {
	if (path) {
		mkdirSync(dirname(path), { recursive: true, mode: 0o750 });
		// Create with restrictive permissions up-front.
		closeSync(openSync(path, 'a', 0o640));
		chmodSync(path, 0o640);
	}
	return {
		write(entry) {
			const line = JSON.stringify({
				ts: new Date().toISOString(),
				...entry,
				op: cleanLabel(entry.op, 64) ?? 'unknown',
				actor: cleanLabel(entry.actor),
				reason: cleanLabel(entry.reason, 200)
			});
			// Always mirror to stdout (journald); also persist to the file when configured.
			process.stdout.write(line + '\n');
			if (path) {
				try {
					appendFileSync(path, line + '\n', { mode: 0o640 });
				} catch (error) {
					process.stderr.write(`audit write failed: ${(error as Error).message}\n`);
				}
			}
		}
	};
}
