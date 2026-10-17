import type { Socket } from 'node:net';

/**
 * Peer credential check (SO_PEERCRED).
 *
 * Node's `net` API does NOT expose `getsockopt(SO_PEERCRED)`, so the kernel-verified uid/gid/pid of
 * the connecting process cannot be read from pure JavaScript. This function therefore always
 * returns `null` ("unverified"), and the executor's access control is enforced by the filesystem
 * instead:
 *
 *   - the socket is created with mode 0660 (never world-accessible; verified after `listen`)
 *   - its directory is created 0750
 *   - optionally chown'ed to a dedicated group (`EXECUTOR_SOCKET_GID`) containing ONLY the user the
 *     web app runs as
 *
 * That gives the same guarantee as an uid check (only the web user, plus root, can connect).
 * If stronger per-connection verification is required, replace this function with a native
 * helper / systemd socket activation (`SocketUser=`/`SocketGroup=`/`SocketMode=`) and fail closed
 * when it returns `null`. Every audit entry records that the peer was not verified.
 */
export interface PeerCredentials {
	uid: number;
	gid: number;
	pid: number;
}

// eslint-disable-next-line @typescript-eslint/no-unused-vars
export function getPeerCredentials(_socket: Socket): PeerCredentials | null {
	return null;
}
