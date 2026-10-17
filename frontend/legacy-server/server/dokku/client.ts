import { execute, openStream } from '$lib/server/executor/client.ts';
import type {
	ExecResult,
	RequestMeta,
	StreamHandle,
	StreamHandlers
} from '$lib/server/executor/types.ts';
import type { OperationInput, OperationName } from '$lib/server/executor/validation.ts';
import { redactSecretsInText, stripAnsi } from '$lib/server/security/redact.ts';
import { cleanErrorText } from './parse.ts';
import { DokkuError } from './types.ts';

/**
 * High-level Dokku client. Every function in `dokku/*.ts` goes through here, and from here
 * through the restricted executor (`executor/client.ts`) - there is no other way to reach
 * the `dokku` binary from application code.
 */

/** Translate a failed result into a typed error with a safe, secret-free message. */
export function failureToError(op: OperationName, result: ExecResult): DokkuError {
	if (result.timedOut) return new DokkuError('TIMEOUT', `Operation ${op} timed out`);
	if (result.truncated) return new DokkuError('FAILED', `Output of ${op} exceeded the size limit`);
	const detail = redactSecretsInText(cleanErrorText(result.stderr || result.stdout));
	const message = detail ? detail.slice(0, 300) : `Operation ${op} failed`;
	if (/does not exist|not found|no such|unknown (app|service)/i.test(detail)) {
		if (/command .*not found/i.test(detail) || /is not a dokku command/i.test(detail)) {
			return new DokkuError('PLUGIN_MISSING', message);
		}
		return new DokkuError('NOT_FOUND', message);
	}
	if (/already (taken|exists|in use)/i.test(detail))
		return new DokkuError('ALREADY_EXISTS', message);
	if (/is not a dokku command/i.test(detail)) return new DokkuError('PLUGIN_MISSING', message);
	return new DokkuError('FAILED', message);
}

/** Run an operation; return combined stdout. Throws `DokkuError` on any failure. */
export async function runOp<K extends OperationName>(
	op: K,
	input: OperationInput<K>,
	meta?: RequestMeta
): Promise<string> {
	const result = await execute(op, input, meta);
	if (!result.ok) throw failureToError(op, result);
	return result.stdout;
}

/**
 * Like `runOp` but returns stdout + stderr. Some Dokku commands (notably `ps:scale`) print their
 * table on stderr.
 */
export async function runOpCombined<K extends OperationName>(
	op: K,
	input: OperationInput<K>,
	meta?: RequestMeta
): Promise<string> {
	const result = await execute(op, input, meta);
	if (!result.ok) throw failureToError(op, result);
	return `${result.stdout}\n${result.stderr}`;
}

/** Run an operation and hand back the raw result without throwing on a non-zero exit. */
export function runOpRaw<K extends OperationName>(
	op: K,
	input: OperationInput<K>,
	meta?: RequestMeta
): Promise<ExecResult> {
	return execute(op, input, meta);
}

export function streamOp<K extends OperationName>(
	op: K,
	input: OperationInput<K>,
	handlers: StreamHandlers,
	meta?: RequestMeta
): StreamHandle {
	return openStream(op, input, handlers, meta);
}

export type StreamChunkHandler = (chunk: string) => void;

/**
 * Run a streaming operation to completion. Optional `onChunk` receives ANSI-stripped output.
 * Throws `DokkuError` on non-zero exit / timeout / interrupt.
 */
export function runStreamOp<K extends OperationName>(
	op: K,
	input: OperationInput<K>,
	meta?: RequestMeta,
	onChunk?: StreamChunkHandler
): Promise<void> {
	return new Promise((resolve, reject) => {
		let stderr = '';
		let stdout = '';
		try {
			streamOp(
				op,
				input,
				{
					onData: ({ stream, data }) => {
						const cleaned = stripAnsi(data);
						if (stream === 'stderr') stderr += cleaned;
						else stdout += cleaned;
						onChunk?.(cleaned);
					},
					onEnd: (info) => {
						if (info.exitCode === 0 && info.reason === 'exit') {
							resolve();
							return;
						}
						if (info.reason === 'timeout') {
							reject(new DokkuError('TIMEOUT', `Operation ${op} timed out`));
							return;
						}
						if (info.reason === 'closed') {
							reject(new DokkuError('FAILED', `Operation ${op} was interrupted`));
							return;
						}
						reject(
							failureToError(op, {
								ok: false,
								exitCode: info.exitCode,
								stdout,
								stderr: info.error ? `${stderr}\n${info.error}` : stderr,
								timedOut: false,
								truncated: false,
								durationMs: 0
							})
						);
					}
				},
				meta
			);
		} catch (error) {
			reject(error);
		}
	});
}
