/**
 * Fixed absolute paths for allowlisted non-Dokku binaries.
 * Paths are NEVER derived from request data — only from this table / DOKKU_BIN.
 */

export type OperationBinary = 'dokku' | 'docker' | 'ss';

export const FIXED_BINARY_PATHS = {
	docker: '/usr/bin/docker',
	ss: '/usr/bin/ss'
} as const satisfies Record<Exclude<OperationBinary, 'dokku'>, string>;

/** Resolve the absolute path for an operation binary. `dokkuBin` comes from config / server row. */
export function resolveBinaryPath(binary: OperationBinary, dokkuBin: string): string {
	if (binary === 'dokku') {
		if (!dokkuBin.startsWith('/')) throw new Error('dokkuBin must be an absolute path');
		return dokkuBin;
	}
	return FIXED_BINARY_PATHS[binary];
}

/** Docker container ID (hex) or name — must start alphanumeric so it cannot be a flag. */
export const CONTAINER_REF_REGEX = /^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$/;

export function isValidContainerRef(value: unknown): value is string {
	return typeof value === 'string' && CONTAINER_REF_REGEX.test(value);
}
