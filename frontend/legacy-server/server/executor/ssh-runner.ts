import { Client, type ConnectConfig } from 'ssh2';
import { type OperationBinary, resolveBinaryPath } from './binaries.ts';
import type { ExecResult, StreamHandle, StreamHandlers } from './types.ts';
import type { RunSpec, Runner, StreamSpec } from './runner.ts';

/**
 * Runs allowlisted argv over SSH on a remote host (dokku / docker / ss).
 *
 * The argv array is still built and validated by the local executor; we only transport it.
 * Arguments are single-quote-escaped so values (including env var contents) never hit a shell
 * in an unquoted form.
 */

/** Connection fields shared by Dokku SSH runs and host-metric probes. */
export interface SshConnection {
	host: string;
	port: number;
	username: string;
	password?: string;
	privateKey?: string;
}

export interface SshTarget extends SshConnection {
	/** Absolute path to dokku on the remote host. */
	dokkuBin: string;
}

/** POSIX single-quote escape: `'foo'\''bar'` */
export function shellEscape(arg: string): string {
	if (arg.length === 0) return "''";
	if (/^[A-Za-z0-9_./:=@%+,-]+$/.test(arg)) return arg;
	return `'${arg.replace(/'/g, `'\\''`)}'`;
}

export function buildRemoteCommand(binPath: string, argv: readonly string[]): string {
	return [binPath, ...argv].map(shellEscape).join(' ');
}

function connectConfig(target: SshConnection): ConnectConfig {
	const base: ConnectConfig = {
		host: target.host,
		port: target.port,
		username: target.username,
		readyTimeout: 15_000,
		// Host key verification would require a known_hosts store; operators should restrict
		// network access to this panel. We still reject weak algorithms via ssh2 defaults.
		hostVerifier: () => true
	};
	if (target.privateKey) return { ...base, privateKey: target.privateKey };
	if (target.password !== undefined) return { ...base, password: target.password };
	throw new Error('SSH target has no credentials');
}

function withClient<T>(
	target: SshConnection,
	run: (client: Client) => Promise<T>,
	timeoutMs: number
): Promise<T> {
	return new Promise((resolve, reject) => {
		const client = new Client();
		let settled = false;
		const settle = (fn: () => void) => {
			if (settled) return;
			settled = true;
			clearTimeout(timer);
			try {
				client.end();
			} catch {
				/* ignore */
			}
			fn();
		};
		const timer = setTimeout(() => {
			settle(() => reject(new Error(`SSH connection timed out after ${timeoutMs}ms`)));
		}, timeoutMs + 5_000);

		client.on('ready', () => {
			run(client)
				.then((value) => settle(() => resolve(value)))
				.catch((error) => settle(() => reject(error)));
		});
		client.on('error', (error) => settle(() => reject(error)));
		try {
			client.connect(connectConfig(target));
		} catch (error) {
			settle(() => reject(error));
		}
	});
}

/**
 * Run a fixed remote command string over SSH (not the dokku binary).
 * Callers MUST pass a constant / allowlisted command — never request-derived input.
 */
export async function sshExec(
	target: SshConnection,
	command: string,
	options: { timeoutMs?: number; maxBuffer?: number } = {}
): Promise<ExecResult> {
	const timeoutMs = options.timeoutMs ?? 20_000;
	const maxBuffer = options.maxBuffer ?? 256 * 1024;
	const started = Date.now();
	try {
		return await withClient(
			target,
			(client) =>
				new Promise<ExecResult>((resolve) => {
					client.exec(command, (error, stream) => {
						if (error) {
							resolve({
								ok: false,
								exitCode: null,
								stdout: '',
								stderr: `SSH exec failed: ${error.message}`,
								timedOut: false,
								truncated: false,
								durationMs: Date.now() - started
							});
							return;
						}
						let stdout = '';
						let stderr = '';
						let truncated = false;
						const onChunk = (side: 'stdout' | 'stderr', chunk: Buffer | string) => {
							const text = typeof chunk === 'string' ? chunk : chunk.toString('utf8');
							if (side === 'stdout') {
								stdout += text;
								if (stdout.length > maxBuffer) {
									stdout = stdout.slice(0, maxBuffer);
									truncated = true;
								}
							} else {
								stderr += text;
								if (stderr.length > maxBuffer) {
									stderr = stderr.slice(0, maxBuffer);
									truncated = true;
								}
							}
						};
						stream.on('data', (c: Buffer) => onChunk('stdout', c));
						stream.stderr?.on('data', (c: Buffer) => onChunk('stderr', c));
						const killTimer = setTimeout(() => {
							try {
								stream.close();
							} catch {
								/* ignore */
							}
						}, timeoutMs);
						stream.on('close', (code: number | null, signal: string | null) => {
							clearTimeout(killTimer);
							const timedOut = signal === 'SIGTERM' || signal === 'SIGKILL';
							resolve({
								ok: code === 0 && !timedOut && !truncated,
								exitCode: code,
								stdout,
								stderr: truncated ? `${stderr}\n(output truncated)`.trim() : stderr,
								timedOut,
								truncated,
								durationMs: Date.now() - started
							});
						});
					});
				}),
			timeoutMs
		);
	} catch (error) {
		const message = error instanceof Error ? error.message : 'connection failed';
		return {
			ok: false,
			exitCode: null,
			stdout: '',
			stderr: `SSH connection failed: ${message}`,
			timedOut: /timed out/i.test(message),
			truncated: false,
			durationMs: Date.now() - started
		};
	}
}

export function createSshRunner(target: SshTarget): Runner {
	const { dokkuBin } = target;
	if (!dokkuBin.startsWith('/')) {
		throw new Error('dokkuBin must be an absolute path');
	}

	function remoteBin(binary: OperationBinary = 'dokku'): string {
		return resolveBinaryPath(binary, dokkuBin);
	}

	async function run(spec: RunSpec): Promise<ExecResult> {
		const started = Date.now();
		const command = buildRemoteCommand(remoteBin(spec.binary), spec.argv);
		try {
			return await withClient(
				target,
				(client) =>
					new Promise<ExecResult>((resolve) => {
						client.exec(command, (error, stream) => {
							if (error) {
								resolve({
									ok: false,
									exitCode: null,
									stdout: '',
									stderr: `SSH exec failed: ${error.message}`,
									timedOut: false,
									truncated: false,
									durationMs: Date.now() - started
								});
								return;
							}
							let stdout = '';
							let stderr = '';
							let truncated = false;
							const onChunk = (side: 'stdout' | 'stderr', chunk: Buffer | string) => {
								const text = typeof chunk === 'string' ? chunk : chunk.toString('utf8');
								if (side === 'stdout') {
									stdout += text;
									if (stdout.length > spec.maxBuffer) {
										stdout = stdout.slice(0, spec.maxBuffer);
										truncated = true;
									}
								} else {
									stderr += text;
									if (stderr.length > spec.maxBuffer) {
										stderr = stderr.slice(0, spec.maxBuffer);
										truncated = true;
									}
								}
							};
							stream.on('data', (c: Buffer) => onChunk('stdout', c));
							stream.stderr?.on('data', (c: Buffer) => onChunk('stderr', c));

							const killTimer = setTimeout(() => {
								try {
									stream.close();
								} catch {
									/* ignore */
								}
							}, spec.timeoutMs);

							stream.on('close', (code: number | null, signal: string | null) => {
								clearTimeout(killTimer);
								const timedOut = signal === 'SIGTERM' || signal === 'SIGKILL';
								resolve({
									ok: code === 0 && !timedOut && !truncated,
									exitCode: code,
									stdout,
									stderr: truncated ? `${stderr}\n(output truncated)`.trim() : stderr,
									timedOut,
									truncated,
									durationMs: Date.now() - started
								});
							});
						});
					}),
				spec.timeoutMs
			);
		} catch (error) {
			const message = error instanceof Error ? error.message : 'connection failed';
			return {
				ok: false,
				exitCode: null,
				stdout: '',
				stderr: `SSH connection failed: ${message}`,
				timedOut: /timed out/i.test(message),
				truncated: false,
				durationMs: Date.now() - started
			};
		}
	}

	function stream(spec: StreamSpec, handlers: StreamHandlers): StreamHandle {
		const client = new Client();
		let ended = false;
		let streamHandle: { close: () => void } | undefined;
		const finish: StreamHandlers['onEnd'] = (info) => {
			if (ended) return;
			ended = true;
			clearTimeout(lifetimeTimer);
			try {
				streamHandle?.close();
			} catch {
				/* ignore */
			}
			try {
				client.end();
			} catch {
				/* ignore */
			}
			handlers.onEnd(info);
		};

		const lifetimeTimer = setTimeout(() => {
			finish({ exitCode: null, reason: 'timeout' });
		}, spec.timeoutMs);
		lifetimeTimer.unref?.();

		client.on('ready', () => {
			const command = buildRemoteCommand(remoteBin(spec.binary), spec.argv);
			client.exec(command, (error, channel) => {
				if (error) {
					finish({ exitCode: null, reason: 'error', error: error.message });
					return;
				}
				streamHandle = {
					close() {
						try {
							channel.close();
						} catch {
							/* ignore */
						}
					}
				};
				channel.setEncoding('utf8');
				channel.stderr?.setEncoding('utf8');
				channel.on('data', (data: string) => {
					if (!ended) handlers.onData({ stream: 'stdout', data });
				});
				channel.stderr?.on('data', (data: string) => {
					if (!ended) handlers.onData({ stream: 'stderr', data });
				});
				channel.on('close', (code: number | null) => {
					finish({ exitCode: code, reason: 'exit' });
				});
				channel.on('error', (err: Error) => {
					finish({ exitCode: null, reason: 'error', error: err.message });
				});
			});
		});
		client.on('error', (error) => {
			finish({ exitCode: null, reason: 'error', error: error.message });
		});
		try {
			client.connect(connectConfig(target));
		} catch (error) {
			queueMicrotask(() =>
				finish({ exitCode: null, reason: 'error', error: (error as Error).message })
			);
		}

		return {
			close() {
				finish({ exitCode: null, reason: 'closed' });
			}
		};
	}

	return { dokkuBin, run, stream };
}
