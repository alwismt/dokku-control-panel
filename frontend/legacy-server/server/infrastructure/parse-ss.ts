import type { ListeningSocket } from '$lib/infrastructure/types.ts';

/**
 * Parse `ss -tlnp` output.
 *
 * Example:
 *   State  Recv-Q Send-Q Local Address:Port  Peer Address:Port Process
 *   LISTEN 0      511          0.0.0.0:80         0.0.0.0:*    users:(("nginx",pid=123,fd=8))
 *   LISTEN 0      128        127.0.0.1:5000       0.0.0.0:*    users:(("docker-proxy",pid=456,fd=4))
 */

const LISTEN_RE =
	/^LISTEN\s+\d+\s+\d+\s+(\S+):(\d+)\s+\S+(?:\s+(.+))?$/i;

const USERS_RE = /users:\(\("([^"]+)",pid=(\d+)/;

export function parseSsOutput(stdout: string): ListeningSocket[] {
	const results: ListeningSocket[] = [];
	const seen = new Set<string>();

	for (const raw of stdout.split('\n')) {
		const line = raw.trim();
		if (!line || /^State\b/i.test(line) || /^Netid\b/i.test(line)) continue;
		const match = LISTEN_RE.exec(line);
		if (!match) continue;

		let address = match[1];
		// Strip IPv6 brackets: [::1] or *
		if (address.startsWith('[') && address.endsWith(']')) {
			address = address.slice(1, -1);
		}
		if (address === '*') address = '0.0.0.0';

		const port = Number(match[2]);
		if (!Number.isFinite(port) || port < 1 || port > 65535) continue;

		const processField = match[3] ?? '';
		const users = USERS_RE.exec(processField);
		const process = users?.[1] ?? null;
		const pid = users?.[2] ? Number(users[2]) : null;

		const key = `${address}:${port}:${process ?? ''}`;
		if (seen.has(key)) continue;
		seen.add(key);

		results.push({
			address,
			port,
			process,
			pid: Number.isFinite(pid) ? pid : null
		});
	}

	return results;
}
