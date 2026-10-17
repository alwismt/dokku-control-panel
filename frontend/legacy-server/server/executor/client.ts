import { randomUUID } from 'node:crypto';
import { createConnection, type Socket } from 'node:net';
import { resolve as resolvePath } from 'node:path';
import { DOKKU_BIN, EXECUTOR_SOCKET, USE_FIXTURES } from '$app/env/private';
import {
	createFixtureExecutor,
	isFixtureModeAllowed,
	type FixtureExecutor
} from '$lib/server/dokku/fixtures.ts';
import { DokkuError } from '$lib/server/dokku/types.ts';
import { ValidationError } from '$lib/server/dokku/validation.ts';
import { getActiveServerId, isLocalServerId } from '$lib/server/servers/context.ts';
import { getServerRow, sshTargetFromRow } from '$lib/server/services/servers.ts';
import type { OperationBinary } from './binaries.ts';
import { buildOperation } from './operations.ts';
import { createRunner, type Runner } from './runner.ts';
import { createSshRunner } from './ssh-runner.ts';
import type { ExecResult, RequestMeta, StreamHandle, StreamHandlers } from './types.ts';
import { type OperationInput, type OperationName, UnknownOperationError } from './validation.ts';

/**
 * Single entry point the rest of the server uses to run Dokku operations.
 *
 * Routing:
 *   - Remote `serverId` → SSH to that host (credentials from DB)
 *   - Local server (default), in order:
 *       1. `fixtures` - USE_FIXTURES=true AND NODE_ENV != production (DEVELOPMENT ONLY)
 *       2. `socket`   - EXECUTOR_SOCKET set: privileged executor over a Unix socket
 *       3. `local`    - allowlisted commands from this process
 *
 * In every mode the operation name and arguments are validated and turned into argv HERE first,
 * so invalid input is rejected before anything is spawned or sent. The executor re-validates
 * independently.
 */
export type ExecutorMode = 'fixtures' | 'socket' | 'local' | 'ssh';

const fixturesAllowed = isFixtureModeAllowed({
	useFixtures: USE_FIXTURES,
	nodeEnv: process.env.NODE_ENV
});

if (USE_FIXTURES === true && !fixturesAllowed) {
	console.warn(
		'[dokku] USE_FIXTURES=true is IGNORED because NODE_ENV=production. Real Dokku will be used.'
	);
}
if (fixturesAllowed) {
	console.warn('[dokku] *** USE_FIXTURES enabled: serving FAKE Dokku data. Development only. ***');
}

const socketPath = EXECUTOR_SOCKET ? resolvePath(EXECUTOR_SOCKET) : undefined;

/** Local-host backend only (ignores remote SSH selection). */
export function getLocalExecutorMode(): Exclude<ExecutorMode, 'ssh'> {
	if (fixturesAllowed) return 'fixtures';
	return socketPath ? 'socket' : 'local';
}

export function getExecutorMode(meta?: RequestMeta): ExecutorMode {
	const serverId = meta?.serverId ?? getActiveServerId();
	if (!isLocalServerId(serverId)) return 'ssh';
	return getLocalExecutorMode();
}

export function isFixtureMode(meta?: RequestMeta): boolean {
	return getExecutorMode(meta) === 'fixtures';
}

function resolveServerId(meta?: RequestMeta): string {
	return meta?.serverId ?? getActiveServerId();
}

let fixtureExecutor: FixtureExecutor | undefined;
function fixtures(): FixtureExecutor {
	fixtureExecutor ??= createFixtureExecutor({
		useFixtures: USE_FIXTURES,
		nodeEnv: process.env.NODE_ENV
	});
	return fixtureExecutor;
}

let localRunner: Runner | undefined;
function runner(): Runner {
	localRunner ??= createRunner({ dokkuBin: DOKKU_BIN ?? '/usr/bin/dokku' });
	return localRunner;
}

async function sshRunnerFor(serverId: string): Promise<Runner> {
	const row = await getServerRow(serverId);
	if (!row) {
		throw new DokkuError('NOT_FOUND', `Unknown server "${serverId}"`);
	}
	try {
		return createSshRunner(sshTargetFromRow(row));
	} catch (error) {
		throw new DokkuError(
			'EXECUTOR_UNAVAILABLE',
			`Could not load SSH credentials: ${(error as Error).message}`
		);
	}
}

function toDokkuError(error: unknown): DokkuError {
	if (error instanceof DokkuError) return error;
	if (error instanceof ValidationError) return new DokkuError('VALIDATION', error.message);
	if (error instanceof UnknownOperationError) {
		return new DokkuError('OPERATION_NOT_ALLOWED', error.message);
	}
	return new DokkuError('FAILED', 'Unexpected executor error', { cause: error });
}

function newRequestId(meta?: RequestMeta): string {
	return meta?.requestId ?? randomUUID();
}

/**
 * Run a unary operation and return the raw result (non-zero exit codes are NOT thrown; callers
 * such as `apps.exists` inspect them). Throws `DokkuError` for validation errors, an unavailable
 * executor, or timeouts.
 */
export async function execute<K extends OperationName>(
	op: K,
	input: OperationInput<K>,
	meta?: RequestMeta
): Promise<ExecResult> {
	try {
		const { spec, args, argv, binary } = buildOperation(op, input);
		if (spec.mode !== 'unary') {
			throw new DokkuError('OPERATION_NOT_ALLOWED', `${op} is a streaming operation`);
		}
		const mode = getExecutorMode(meta);
		let result: ExecResult;
		switch (mode) {
			case 'fixtures':
				result = fixtures().run(op, args as Record<string, unknown>);
				break;
			case 'socket':
				result = await socketCall(op, args, spec.timeoutMs + 5000, spec.maxBuffer, meta);
				break;
			case 'ssh': {
				const ssh = await sshRunnerFor(resolveServerId(meta));
				result = await ssh.run({
					argv,
					timeoutMs: spec.timeoutMs,
					maxBuffer: spec.maxBuffer,
					binary
				});
				break;
			}
			default:
				result = await runner().run({
					argv,
					timeoutMs: spec.timeoutMs,
					maxBuffer: spec.maxBuffer,
					binary
				});
		}
		if (result.timedOut) throw new DokkuError('TIMEOUT', `Operation ${op} timed out`);
		return result;
	} catch (error) {
		throw toDokkuError(error);
	}
}

/** Start a streaming operation (currently `logs.follow`). The caller MUST call `close()`. */
export function openStream<K extends OperationName>(
	op: K,
	input: OperationInput<K>,
	handlers: StreamHandlers,
	meta?: RequestMeta
): StreamHandle {
	let built;
	try {
		built = buildOperation(op, input);
		if (built.spec.mode !== 'stream') {
			throw new DokkuError('OPERATION_NOT_ALLOWED', `${op} is not a streaming operation`);
		}
	} catch (error) {
		throw toDokkuError(error);
	}
	const { spec, args, argv, binary } = built;
	const mode = getExecutorMode(meta);
	switch (mode) {
		case 'fixtures':
			return fixtures().stream(op, args as Record<string, unknown>, handlers);
		case 'socket':
			return socketStream(op, args, spec.timeoutMs, handlers, meta);
		case 'ssh': {
			// openStream is sync; kick off async credential load then proxy the handle.
			return openSshStream(resolveServerId(meta), argv, spec.timeoutMs, handlers, binary);
		}
		default:
			return runner().stream({ argv, timeoutMs: spec.timeoutMs, binary }, handlers);
	}
}

function openSshStream(
	serverId: string,
	argv: readonly string[],
	timeoutMs: number,
	handlers: StreamHandlers,
	binary: OperationBinary = 'dokku'
): StreamHandle {
	let closed = false;
	let inner: StreamHandle | undefined;
	const pending = sshRunnerFor(serverId)
		.then((ssh) => {
			if (closed) return;
			inner = ssh.stream({ argv, timeoutMs, binary }, handlers);
		})
		.catch((error) => {
			if (closed) return;
			handlers.onEnd({
				exitCode: null,
				reason: 'error',
				error: error instanceof Error ? error.message : 'SSH unavailable'
			});
		});
	return {
		close() {
			closed = true;
			inner?.close();
			void pending;
		}
	};
}

// --- Unix socket transport -------------------------------------------------------------------

function unavailable(error: NodeJS.ErrnoException): DokkuError {
	const detail =
		error.code === 'ENOENT' || error.code === 'ECONNREFUSED'
			? 'the executor is not running'
			: (error.code ?? 'connection error');
	return new DokkuError('EXECUTOR_UNAVAILABLE', `Cannot reach the Dokku executor (${detail})`);
}

type Frame =
	| { type: 'result'; result: ExecResult }
	| { type: 'error'; code: string; message: string }
	| { type: 'data'; stream: 'stdout' | 'stderr'; data: string }
	| {
			type: 'end';
			exitCode: number | null;
			reason: 'exit' | 'closed' | 'timeout' | 'error';
			error?: string;
	  };

/** Newline-delimited JSON frame reader with a hard size cap. */
function readFrames(
	socket: Socket,
	maxBytes: number,
	onFrame: (frame: Frame) => void,
	onFatal: (e: Error) => void
) {
	let buffer = '';
	socket.setEncoding('utf8');
	socket.on('data', (chunk: string) => {
		buffer += chunk;
		if (buffer.length > maxBytes) {
			onFatal(new Error('Executor response too large'));
			socket.destroy();
			return;
		}
		let index: number;
		while ((index = buffer.indexOf('\n')) !== -1) {
			const line = buffer.slice(0, index);
			buffer = buffer.slice(index + 1);
			if (!line) continue;
			try {
				onFrame(JSON.parse(line) as Frame);
			} catch {
				onFatal(new Error('Malformed executor response'));
				socket.destroy();
				return;
			}
		}
	});
}

function socketCall(
	op: OperationName,
	args: unknown,
	timeoutMs: number,
	maxBuffer: number,
	meta?: RequestMeta
): Promise<ExecResult> {
	const requestId = newRequestId(meta);
	return new Promise((resolve, reject) => {
		const socket = createConnection({ path: socketPath! });
		let settled = false;
		const settle = (fn: () => void) => {
			if (settled) return;
			settled = true;
			clearTimeout(timer);
			socket.destroy();
			fn();
		};
		const timer = setTimeout(
			() => settle(() => reject(new DokkuError('TIMEOUT', `Executor did not answer for ${op}`))),
			timeoutMs
		);
		socket.on('error', (error) => settle(() => reject(unavailable(error))));
		socket.on('connect', () => {
			socket.write(JSON.stringify({ requestId, op, args, actor: meta?.actor }) + '\n');
		});
		socket.on('close', () =>
			settle(() => reject(new DokkuError('EXECUTOR_UNAVAILABLE', 'Executor closed the connection')))
		);
		readFrames(
			socket,
			maxBuffer * 2 + 64 * 1024,
			(frame) => {
				if (frame.type === 'result') settle(() => resolve(frame.result));
				else if (frame.type === 'error') {
					settle(() =>
						reject(
							new DokkuError(
								frame.code === 'VALIDATION'
									? 'VALIDATION'
									: frame.code === 'NOT_ALLOWED'
										? 'OPERATION_NOT_ALLOWED'
										: 'FAILED',
								frame.message
							)
						)
					);
				}
			},
			(error) => settle(() => reject(new DokkuError('FAILED', error.message)))
		);
	});
}

function socketStream(
	op: OperationName,
	args: unknown,
	timeoutMs: number,
	handlers: StreamHandlers,
	meta?: RequestMeta
): StreamHandle {
	const requestId = newRequestId(meta);
	const socket = createConnection({ path: socketPath! });
	let ended = false;
	const finish: StreamHandlers['onEnd'] = (info) => {
		if (ended) return;
		ended = true;
		clearTimeout(timer);
		socket.destroy();
		handlers.onEnd(info);
	};
	const timer = setTimeout(() => finish({ exitCode: null, reason: 'timeout' }), timeoutMs + 5000);
	timer.unref?.();
	socket.on('error', (error) =>
		finish({ exitCode: null, reason: 'error', error: unavailable(error).message })
	);
	socket.on('close', () => finish({ exitCode: null, reason: 'closed' }));
	socket.on('connect', () => {
		socket.write(JSON.stringify({ requestId, op, args, actor: meta?.actor }) + '\n');
	});
	readFrames(
		socket,
		1024 * 1024,
		(frame) => {
			if (frame.type === 'data') handlers.onData({ stream: frame.stream, data: frame.data });
			else if (frame.type === 'end')
				finish({ exitCode: frame.exitCode, reason: frame.reason, error: frame.error });
			else if (frame.type === 'error')
				finish({ exitCode: null, reason: 'error', error: frame.message });
		},
		(error) => finish({ exitCode: null, reason: 'error', error: error.message })
	);
	return { close: () => finish({ exitCode: null, reason: 'closed' }) };
}
