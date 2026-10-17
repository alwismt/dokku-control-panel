/**
 * Fixed absolute paths for allowlisted non-Dokku binaries.
 * Paths are NEVER derived from request data.
 */

export type OperationBinary = 'dokku' | 'docker' | 'ss';

export const FIXED_BINARY_PATHS = {
	docker: '/usr/bin/docker',
	ss: '/usr/bin/ss'
} as const satisfies Record<Exclude<OperationBinary, 'dokku'>, string>;

export function resolveBinaryPath(binary: OperationBinary, dokkuBin: string): string {
	if (binary === 'dokku') {
		if (!dokkuBin.startsWith('/')) throw new Error('dokkuBin must be an absolute path');
		return dokkuBin;
	}
	return FIXED_BINARY_PATHS[binary];
}
