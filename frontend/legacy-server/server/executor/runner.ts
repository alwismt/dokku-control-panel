import { execFile, spawn, type ChildProcess } from 'node:child_process';
import { type OperationBinary, resolveBinaryPath } from './binaries.ts';
import type { ExecResult, StreamHandle, StreamHandlers } from './types.ts';

/**
 * The only place in the web codebase that spawns allowlisted host binaries (dokku / docker / ss).
 *
 * Hard rules (do not relax):
 *  - `execFile` / `spawn` with an ARGUMENT ARRAY and `shell: false`. No string commands.
 *  - Binary paths are fixed (from `DOKKU_BIN` or `FIXED_BINARY_PATHS`); never derived from
 *    request data.
 *  - Every run has a timeout and an output limit.
 *  - The child gets a minimal, explicit environment (no inherited secrets such as
 *    BETTER_AUTH_SECRET).
 */

export interface RunnerOptions {
	/** Absolute path to the dokku binary. */
	dokkuBin: string;
	/** Extra environment variables for the child (merged over the minimal base). */
	env?: Record<string, string>;
}

export interface RunSpec {
	argv: readonly string[];
	timeoutMs: number;
	maxBuffer: number;
	binary?: OperationBinary;
}

export interface StreamSpec {
	argv: readonly string[];
	timeoutMs: number;
	binary?: OperationBinary;
}

export interface Runner {
	readonly dokkuBin: string;
	run(spec: RunSpec): Promise<ExecResult>;
	stream(spec: StreamSpec, handlers: StreamHandlers): StreamHandle;
}

const DEFAULT_PATH = '/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin';

export function minimalEnv(extra: Record<string, string> = {}): NodeJS.ProcessEnv {
	return {
		PATH: process.env.PATH || DEFAULT_PATH,
		HOME: process.env.HOME ?? '/',
		LANG: 'C.UTF-8',
		LC_ALL: 'C.UTF-8',
		TERM: 'dumb',
		NO_COLOR: '1',
		...extra
	};
}

export function createRunner(options: RunnerOptions): Runner {
	const { dokkuBin } = options;
	if (!dokkuBin.startsWith('/')) {
		throw new Error('dokkuBin must be an absolute path');
	}
	const env = minimalEnv(options.env);

	function binPath(binary: OperationBinary = 'dokku'): string {
		return resolveBinaryPath(binary, dokkuBin);
	}

	function run(spec: RunSpec): Promise<ExecResult> {
		const started = Date.now();
		const binary = spec.binary ?? 'dokku';
		const path = binPath(binary);
		return new Promise((resolve) => {
			execFile(
				path,
				[...spec.argv],
				{
					shell: false,
					env,
					timeout: spec.timeoutMs,
					killSignal: 'SIGKILL',
					maxBuffer: spec.maxBuffer,
					encoding: 'utf8',
					windowsHide: true
				},
				(error, stdout, stderr) => {
					const durationMs = Date.now() - started;
					if (!error) {
						resolve({
							ok: true,
							exitCode: 0,
							stdout,
							stderr,
							timedOut: false,
							truncated: false,
							durationMs
						});
						return;
					}
					const err = error as NodeJS.ErrnoException & {
						killed?: boolean;
						code?: string | number;
						stdout?: string;
						stderr?: string;
					};
					const truncated = err.code === 'ERR_CHILD_PROCESS_STDIO_MAXBUFFER';
					const timedOut = err.killed === true && !truncated;
					const spawnFailed = typeof err.code === 'string' && !truncated;
					resolve({
						ok: false,
						exitCode: typeof err.code === 'number' ? err.code : null,
						stdout: String(err.stdout ?? stdout ?? ''),
						stderr: spawnFailed
							? `Failed to run ${binary} (${err.code})`
							: String(err.stderr ?? stderr ?? ''),
						timedOut,
						truncated,
						durationMs
					});
				}
			);
		});
	}

	function stream(spec: StreamSpec, handlers: StreamHandlers): StreamHandle {
		let child: ChildProcess;
		let ended = false;
		let killTimer: ReturnType<typeof setTimeout> | undefined;
		// Declared up-front (not const) because `finish` may run before it is assigned.
		// eslint-disable-next-line prefer-const
		let lifetimeTimer: ReturnType<typeof setTimeout> | undefined;
		const binary = spec.binary ?? 'dokku';
		const path = binPath(binary);

		const finish: StreamHandlers['onEnd'] = (info) => {
			if (ended) return;
			ended = true;
			clearTimeout(lifetimeTimer);
			clearTimeout(killTimer);
			handlers.onEnd(info);
		};

		const kill = () => {
			const pid = child?.pid;
			if (!pid || child.exitCode !== null || child.signalCode !== null) return;
			try {
				// Negative pid => whole process group, so `docker logs -f` grandchildren die too.
				process.kill(-pid, 'SIGTERM');
			} catch {
				child.kill('SIGTERM');
			}
			killTimer = setTimeout(() => {
				try {
					process.kill(-pid, 'SIGKILL');
				} catch {
					child.kill('SIGKILL');
				}
			}, 2000);
			killTimer.unref?.();
		};

		try {
			child = spawn(path, [...spec.argv], {
				shell: false,
				env,
				stdio: ['ignore', 'pipe', 'pipe'],
				detached: true,
				windowsHide: true
			});
		} catch (error) {
			queueMicrotask(() =>
				finish({ exitCode: null, reason: 'error', error: (error as Error).message })
			);
			return { close() {} };
		}

		lifetimeTimer = setTimeout(() => {
			kill();
			finish({ exitCode: null, reason: 'timeout' });
		}, spec.timeoutMs);
		lifetimeTimer.unref?.();

		child.stdout?.setEncoding('utf8');
		child.stderr?.setEncoding('utf8');
		child.stdout?.on(
			'data',
			(data: string) => !ended && handlers.onData({ stream: 'stdout', data })
		);
		child.stderr?.on(
			'data',
			(data: string) => !ended && handlers.onData({ stream: 'stderr', data })
		);
		child.on('error', (error) => {
			finish({
				exitCode: null,
				reason: 'error',
				error: (error as NodeJS.ErrnoException).code ?? 'spawn error'
			});
		});
		child.on('close', (code) => finish({ exitCode: code, reason: 'exit' }));

		return {
			close() {
				if (ended) return;
				kill();
				finish({ exitCode: null, reason: 'closed' });
			}
		};
	}

	return { dokkuBin, run, stream };
}
