/** Result of running (or simulating) one allowlisted Dokku command. */
export interface ExecResult {
	/** True when the process exited with status 0 and was not killed. */
	ok: boolean;
	exitCode: number | null;
	stdout: string;
	stderr: string;
	timedOut: boolean;
	/** True if output exceeded the buffer limit and was cut off. */
	truncated: boolean;
	durationMs: number;
}

export interface StreamHandlers {
	onData: (chunk: { stream: 'stdout' | 'stderr'; data: string }) => void;
	/** Called exactly once when the stream finishes for any reason. */
	onEnd: (info: {
		exitCode: number | null;
		reason: 'exit' | 'closed' | 'timeout' | 'error';
		error?: string;
	}) => void;
}

export interface StreamHandle {
	/** Stop the underlying process / connection. Idempotent. */
	close(): void;
}

export interface RequestMeta {
	/** Correlation id forwarded to the executor audit log. */
	requestId?: string;
	/** Acting user email (audit only; the executor does not authenticate users). */
	actor?: string;
	/**
	 * Target Dokku host. `local` (or omitted) uses fixtures/socket/local process;
	 * any other id routes through the SSH runner for that stored server.
	 */
	serverId?: string;
}
