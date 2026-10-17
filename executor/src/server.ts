/**
 * Dokku Control Panel restricted executor.
 *
 * A tiny Unix-domain-socket server. Protocol: newline-delimited JSON, ONE request per connection.
 *
 *   -> {"requestId": "...", "op": "apps.exists", "args": {"app": "my-app"}, "actor": "admin@example.com"}
 *   <- {"requestId": "...", "type": "result", "result": {ok, exitCode, stdout, stderr, timedOut, truncated, durationMs}}
 *   <- {"requestId": "...", "type": "error", "code": "VALIDATION|NOT_ALLOWED|BUSY|INTERNAL", "message": "..."}
 *
 * Streaming operations (`logs.follow`) answer with a sequence of
 *   {"type":"data","stream":"stdout|stderr","data":"..."}  and a final  {"type":"end",...}
 * and the child process is killed when the client disconnects.
 *
 * Security properties:
 *   - only operations in ./operations are executable; arguments are re-validated here
 *   - `execFile`/`spawn` with argv arrays, `shell: false`, fixed DOKKU_BIN, minimal env
 *   - access is restricted by socket file permissions (see ./peer.ts for the SO_PEERCRED note)
 *   - every request is audited (names only, never secret values)
 */
import { randomUUID } from 'node:crypto';
import {
	chmodSync,
	chownSync,
	existsSync,
	lstatSync,
	mkdirSync,
	statSync,
	unlinkSync
} from 'node:fs';
import { createConnection, createServer } from 'node:net';
import type { Server, Socket } from 'node:net';
import { dirname, resolve } from 'node:path';
import { createAuditLog, cleanLabel } from './audit/index.ts';
import type { AuditLog } from './audit/index.ts';
import { prepareOperation } from './operations/index.ts';
import { getPeerCredentials } from './peer.ts';
import { createRunner } from './runner.ts';
import type { Runner, StreamHandle } from './runner.ts';
import { ValidationError } from './validators/index.ts';

export interface ExecutorConfig {
	socketPath: string;
	dokkuBin: string;
	/** `null` disables the file (stdout mirror stays on). */
	auditLogPath: string | null;
	/** Octal permission bits for the socket file; must not grant "other" access. */
	socketMode: number;
	socketGid?: number;
	maxInFlight: number;
}

const MAX_REQUEST_BYTES = 2 * 1024 * 1024;
const REQUEST_IDLE_MS = 10_000;

export function loadConfig(env: NodeJS.ProcessEnv = process.env): ExecutorConfig {
	const dokkuBin = env.DOKKU_BIN?.trim() || '/usr/bin/dokku';
	if (!/^\/[A-Za-z0-9._/-]+$/.test(dokkuBin)) throw new Error('DOKKU_BIN must be an absolute path');

	const mode = env.EXECUTOR_SOCKET_MODE ? Number.parseInt(env.EXECUTOR_SOCKET_MODE, 8) : 0o660;
	if (!Number.isInteger(mode) || (mode & 0o007) !== 0 || (mode & 0o600) !== 0o600) {
		throw new Error(
			'EXECUTOR_SOCKET_MODE must be octal, owner rw, and grant no access to "other" (e.g. 660)'
		);
	}
	const gid = env.EXECUTOR_SOCKET_GID ? Number(env.EXECUTOR_SOCKET_GID) : undefined;
	if (gid !== undefined && !Number.isInteger(gid))
		throw new Error('EXECUTOR_SOCKET_GID must be a numeric gid');

	const audit = env.EXECUTOR_AUDIT_LOG?.trim();
	return {
		socketPath: resolve(env.EXECUTOR_SOCKET?.trim() || './data/executor.sock'),
		dokkuBin,
		auditLogPath: audit === '-' ? null : resolve(audit || './data/executor-audit.log'),
		socketMode: mode,
		socketGid: gid,
		maxInFlight: 16
	};
}

function send(socket: Socket, frame: Record<string, unknown>): void {
	if (socket.writable) socket.write(JSON.stringify(frame) + '\n');
}

function safeRequestId(value: unknown): string {
	return typeof value === 'string' && /^[A-Za-z0-9._-]{1,64}$/.test(value) ? value : randomUUID();
}

export interface ExecutorHandle {
	server: Server;
	close(): Promise<void>;
}

export interface ExecutorDeps {
	runner?: Runner;
	audit?: AuditLog;
}

/** Remove a leftover socket file, but refuse if another executor is alive or the path is not a socket. */
async function prepareSocketPath(path: string): Promise<void> {
	mkdirSync(dirname(path), { recursive: true, mode: 0o750 });
	if (!existsSync(path)) return;
	if (!lstatSync(path).isSocket())
		throw new Error(`${path} exists and is not a socket; refusing to remove it`);
	const alive = await new Promise<boolean>((done) => {
		const probe = createConnection({ path });
		probe.once('connect', () => (probe.destroy(), done(true)));
		probe.once('error', () => done(false));
	});
	if (alive) throw new Error(`Another executor is already listening on ${path}`);
	unlinkSync(path);
}

export async function startServer(
	config: ExecutorConfig,
	deps: ExecutorDeps = {}
): Promise<ExecutorHandle> {
	const runner = deps.runner ?? createRunner(config.dokkuBin);
	const audit = deps.audit ?? createAuditLog(config.auditLogPath);
	let inFlight = 0;
	const streams = new Set<StreamHandle>();
	const sockets = new Set<Socket>();

	function handleConnection(socket: Socket): void {
		sockets.add(socket);
		socket.once('close', () => sockets.delete(socket));
		socket.setEncoding('utf8');
		let buffer = '';
		let received = false;
		let stream: StreamHandle | undefined;
		const idle = setTimeout(() => socket.destroy(), REQUEST_IDLE_MS);

		socket.on('error', () => {});
		socket.on('close', () => {
			clearTimeout(idle);
			stream?.close();
		});
		socket.on('data', (chunk: string) => {
			if (received) return; // exactly one request per connection
			buffer += chunk;
			if (buffer.length > MAX_REQUEST_BYTES) {
				send(socket, { type: 'error', code: 'VALIDATION', message: 'request too large' });
				socket.destroy();
				return;
			}
			const newline = buffer.indexOf('\n');
			if (newline === -1) return;
			received = true;
			clearTimeout(idle);
			void processRequest(buffer.slice(0, newline));
		});

		async function processRequest(line: string): Promise<void> {
			const peer = getPeerCredentials(socket);
			let message: Record<string, unknown>;
			try {
				const parsed: unknown = JSON.parse(line);
				if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed))
					throw new Error('not an object');
				message = parsed as Record<string, unknown>;
			} catch {
				send(socket, { type: 'error', code: 'VALIDATION', message: 'malformed request' });
				audit.write({
					requestId: randomUUID(),
					op: 'unknown',
					result: 'rejected',
					reason: 'malformed JSON'
				});
				socket.end();
				return;
			}

			const requestId = safeRequestId(message.requestId);
			const actor = cleanLabel(message.actor);
			const opName = typeof message.op === 'string' ? message.op : 'unknown';
			const reject = (code: string, text: string) => {
				send(socket, { requestId, type: 'error', code, message: text });
				audit.write({ requestId, op: opName, result: 'rejected', reason: text, actor });
				socket.end();
			};

			if (inFlight >= config.maxInFlight) return reject('BUSY', 'executor is busy');

			let prepared;
			try {
				prepared = prepareOperation(message.op, message.args);
			} catch (error) {
				if (error instanceof ValidationError) return reject('VALIDATION', error.message);
				return reject('NOT_ALLOWED', 'operation not allowed');
			}
			const { def, params, argv, binary } = prepared;
			const base = {
				requestId,
				op: opName,
				params: def.describe(params),
				actor,
				mutating: def.mutating,
				binary,
				peer: peer ? 'verified' : 'unverified'
			};

			inFlight += 1;
			const release = () => void (inFlight -= 1);

			if (def.mode === 'stream') {
				const started = Date.now();
				let released = false;
				const done = () => {
					if (!released) {
						released = true;
						release();
					}
				};
				stream = runner.stream(
					argv,
					def.timeoutMs,
					(which, data) => send(socket, { requestId, type: 'data', stream: which, data }),
					(info) => {
						streams.delete(handle);
						done();
						send(socket, { requestId, type: 'end', ...info });
						audit.write({
							...base,
							result: 'stream-end',
							exitCode: info.exitCode,
							durationMs: Date.now() - started,
							reason: info.reason
						});
						socket.end();
					},
					binary
				);
				const handle = stream;
				streams.add(handle);
				audit.write({ ...base, result: 'ok', reason: 'stream-start' });
				return;
			}

			try {
				const result = await runner.run(argv, def.timeoutMs, def.maxBuffer, binary);
				send(socket, { requestId, type: 'result', result });
				audit.write({
					...base,
					result: result.timedOut ? 'timeout' : result.ok ? 'ok' : 'failed',
					exitCode: result.exitCode,
					durationMs: result.durationMs
				});
			} catch {
				send(socket, { requestId, type: 'error', code: 'INTERNAL', message: 'execution failed' });
				audit.write({ ...base, result: 'error' });
			} finally {
				release();
				socket.end();
			}
		}
	}

	await prepareSocketPath(config.socketPath);
	const server = createServer({ allowHalfOpen: false }, handleConnection);
	server.maxConnections = config.maxInFlight * 2;

	const previousUmask = process.umask(~config.socketMode & 0o777);
	try {
		await new Promise<void>((done, fail) => {
			server.once('error', fail);
			server.listen(config.socketPath, () => done());
		});
	} finally {
		process.umask(previousUmask);
	}
	chmodSync(config.socketPath, config.socketMode);
	if (config.socketGid !== undefined)
		chownSync(config.socketPath, process.getuid?.() ?? -1, config.socketGid);
	if ((statSync(config.socketPath).mode & 0o007) !== 0) {
		server.close();
		throw new Error('Socket is accessible to "other"; refusing to start');
	}

	return {
		server,
		close() {
			for (const handle of streams) handle.close();
			return new Promise<void>((done) => {
				server.close(() => {
					try {
						unlinkSync(config.socketPath);
					} catch {
						// already gone
					}
					done();
				});
				for (const socket of sockets) socket.destroy();
			});
		}
	};
}

async function main(): Promise<void> {
	const config = loadConfig();
	if (!existsSync(config.dokkuBin)) {
		console.warn(
			`warning: ${config.dokkuBin} does not exist; operations will fail until Dokku is installed`
		);
	}
	if (process.getuid?.() === 0) {
		console.warn(
			'note: running as root. Prefer a dedicated user/group with sudo access to dokku only (see docs/SECURITY_MODEL.md).'
		);
	}
	const handle = await startServer(config);
	console.log(`dokku-panel executor listening on ${config.socketPath} (dokku: ${config.dokkuBin})`);

	const shutdown = () => {
		void handle.close().then(() => process.exit(0));
		setTimeout(() => process.exit(1), 5000).unref();
	};
	process.on('SIGINT', shutdown);
	process.on('SIGTERM', shutdown);
}

if (import.meta.main) {
	main().catch((error: Error) => {
		console.error(`executor failed to start: ${error.message}`);
		process.exit(1);
	});
}
