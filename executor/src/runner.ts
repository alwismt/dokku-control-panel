import { execFile, spawn } from 'node:child_process';
import type { ChildProcess } from 'node:child_process';
import { type OperationBinary, resolveBinaryPath } from './binaries.ts';

/**
 * Spawns a fixed allowlisted binary. `shell: false` + argv arrays only; minimal environment;
 * timeouts and output limits on every run.
 */
export interface ExecResult {
	ok: boolean;
	exitCode: number | null;
	stdout: string;
	stderr: string;
	timedOut: boolean;
	truncated: boolean;
	durationMs: number;
}

export interface StreamEnd {
	exitCode: number | null;
	reason: 'exit' | 'closed' | 'timeout' | 'error';
	error?: string;
}

export interface StreamHandle {
	close(): void;
}

export interface Runner {
	run(
		argv: readonly string[],
		timeoutMs: number,
		maxBuffer: number,
		binary?: OperationBinary
	): Promise<ExecResult>;
	stream(
		argv: readonly string[],
		timeoutMs: number,
		onData: (stream: 'stdout' | 'stderr', data: string) => void,
		onEnd: (info: StreamEnd) => void,
		binary?: OperationBinary
	): StreamHandle;
}

export function createRunner(dokkuBin: string): Runner {
	if (!dokkuBin.startsWith('/')) throw new Error('DOKKU_BIN must be an absolute path');
	const env = {
		PATH: process.env.PATH || '/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin',
		HOME: process.env.HOME ?? '/',
		LANG: 'C.UTF-8',
		LC_ALL: 'C.UTF-8',
		TERM: 'dumb',
		NO_COLOR: '1'
	};

	function binPath(binary: OperationBinary = 'dokku'): string {
		return resolveBinaryPath(binary, dokkuBin);
	}

	return {
		run(argv, timeoutMs, maxBuffer, binary = 'dokku') {
			const started = Date.now();
			const path = binPath(binary);
			return new Promise((resolve) => {
				execFile(
					path,
					[...argv],
					{
						shell: false,
						env,
						timeout: timeoutMs,
						killSignal: 'SIGKILL',
						maxBuffer,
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
							stdout?: string;
							stderr?: string;
						};
						const truncated = err.code === 'ERR_CHILD_PROCESS_STDIO_MAXBUFFER';
						const spawnFailed = typeof err.code === 'string' && !truncated;
						resolve({
							ok: false,
							exitCode: typeof err.code === 'number' ? err.code : null,
							stdout: String(err.stdout ?? stdout ?? ''),
							stderr: spawnFailed
								? `Failed to run ${binary} (${err.code})`
								: String(err.stderr ?? stderr ?? ''),
							timedOut: err.killed === true && !truncated,
							truncated,
							durationMs
						});
					}
				);
			});
		},

		stream(argv, timeoutMs, onData, onEnd, binary = 'dokku') {
			let ended = false;
			let child: ChildProcess | undefined;
			let killTimer: ReturnType<typeof setTimeout> | undefined;
			// Declared up-front (not const) because `finish` may run before it is assigned.
			// eslint-disable-next-line prefer-const
			let lifetime: ReturnType<typeof setTimeout> | undefined;
			const path = binPath(binary);

			const finish = (info: StreamEnd) => {
				if (ended) return;
				ended = true;
				clearTimeout(lifetime);
				clearTimeout(killTimer);
				onEnd(info);
			};
			const kill = () => {
				const pid = child?.pid;
				if (!child || !pid || child.exitCode !== null || child.signalCode !== null) return;
				try {
					process.kill(-pid, 'SIGTERM'); // whole process group (docker logs -f grandchildren)
				} catch {
					child.kill('SIGTERM');
				}
				killTimer = setTimeout(() => {
					try {
						process.kill(-pid, 'SIGKILL');
					} catch {
						child?.kill('SIGKILL');
					}
				}, 2000);
				killTimer.unref();
			};

			try {
				child = spawn(path, [...argv], {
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
			lifetime = setTimeout(() => {
				kill();
				finish({ exitCode: null, reason: 'timeout' });
			}, timeoutMs);
			lifetime.unref();

			child.stdout?.setEncoding('utf8');
			child.stderr?.setEncoding('utf8');
			child.stdout?.on('data', (d: string) => !ended && onData('stdout', d));
			child.stderr?.on('data', (d: string) => !ended && onData('stderr', d));
			child.on('error', (e) =>
				finish({
					exitCode: null,
					reason: 'error',
					error: (e as NodeJS.ErrnoException).code ?? 'spawn error'
				})
			);
			child.on('close', (code) => finish({ exitCode: code, reason: 'exit' }));

			return {
				close() {
					if (ended) return;
					kill();
					finish({ exitCode: null, reason: 'closed' });
				}
			};
		}
	};
}
