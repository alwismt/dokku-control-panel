import type { RequestMeta, StreamHandle } from '$lib/server/executor/types.ts';
import { stripAnsi } from '$lib/server/security/redact.ts';
import { runOp, streamOp } from './client.ts';
import type { LogLine } from './types.ts';
import { appNameSchema, logLinesSchema, parseOrThrow, processTypeSchema } from './validation.ts';

export const MAX_LOG_LINE_LENGTH = 8192;

export interface LogOptions {
	lines?: number;
	process?: string;
}

function parseOptions(options: LogOptions) {
	return {
		lines: parseOrThrow(logLinesSchema, options.lines ?? 100),
		process:
			options.process === undefined ? undefined : parseOrThrow(processTypeSchema, options.process)
	};
}

/** `dokku logs <app> -n <lines> [-p <process>]` -> recent lines. */
export async function getRecentLogs(
	app: string,
	options: LogOptions = {},
	meta?: RequestMeta
): Promise<LogLine[]> {
	const name = parseOrThrow(appNameSchema, app);
	const stdout = await runOp('logs.tail', { app: name, ...parseOptions(options) }, meta);
	return stripAnsi(stdout)
		.split('\n')
		.filter((line) => line.length > 0)
		.map((line) => ({ stream: 'stdout' as const, text: line.slice(0, MAX_LOG_LINE_LENGTH) }));
}

/**
 * Splits an arbitrary chunked byte stream into complete lines, per stream. Partial trailing data
 * is held until a newline arrives (or `flush()`); over-long lines are split at `maxLength`.
 */
export function createLineSplitter(
	onLine: (line: LogLine) => void,
	maxLength = MAX_LOG_LINE_LENGTH
) {
	const pending: Record<'stdout' | 'stderr', string> = { stdout: '', stderr: '' };

	function emit(stream: 'stdout' | 'stderr', raw: string) {
		const text = stripAnsi(raw);
		for (let i = 0; i < Math.max(text.length, 1); i += maxLength) {
			onLine({ stream, text: text.slice(i, i + maxLength) });
		}
	}

	return {
		push(stream: 'stdout' | 'stderr', chunk: string) {
			pending[stream] += chunk;
			let index: number;
			while ((index = pending[stream].indexOf('\n')) !== -1) {
				const line = pending[stream].slice(0, index).replace(/\r$/, '');
				pending[stream] = pending[stream].slice(index + 1);
				emit(stream, line);
			}
			// Guard against unbounded growth when a producer never sends a newline.
			if (pending[stream].length > maxLength * 4) {
				emit(stream, pending[stream]);
				pending[stream] = '';
			}
		},
		flush() {
			for (const stream of ['stdout', 'stderr'] as const) {
				if (pending[stream]) emit(stream, pending[stream]);
				pending[stream] = '';
			}
		}
	};
}

export interface LogStreamHandlers {
	onLine: (line: LogLine) => void;
	onEnd: (info: {
		reason: 'exit' | 'closed' | 'timeout' | 'error';
		exitCode: number | null;
		error?: string;
	}) => void;
}

/**
 * `dokku logs <app> -t -n <lines>` as a live stream. The caller owns the returned handle and
 * MUST `close()` it on client disconnect - closing kills the underlying `dokku logs` process.
 */
export function streamLogs(
	app: string,
	options: LogOptions,
	handlers: LogStreamHandlers,
	meta?: RequestMeta
): StreamHandle {
	const name = parseOrThrow(appNameSchema, app);
	const splitter = createLineSplitter(handlers.onLine);
	return streamOp(
		'logs.follow',
		{ app: name, ...parseOptions(options) },
		{
			onData: ({ stream, data }) => splitter.push(stream, data),
			onEnd: (info) => {
				splitter.flush();
				handlers.onEnd(info);
			}
		},
		meta
	);
}
