import { describe, expect, it } from 'vitest';
import { parseSsOutput } from './parse-ss.ts';

describe('parseSsOutput', () => {
	it('parses listening sockets with process info', () => {
		const out = `State  Recv-Q Send-Q Local Address:Port  Peer Address:Port Process
LISTEN 0      511          0.0.0.0:80         0.0.0.0:*    users:(("nginx",pid=100,fd=8))
LISTEN 0      511        127.0.0.1:5000       0.0.0.0:*    users:(("docker-proxy",pid=200,fd=4))
LISTEN 0      128               *:22               *:*    users:(("sshd",pid=50,fd=3))
`;
		const socks = parseSsOutput(out);
		expect(socks).toEqual(
			expect.arrayContaining([
				expect.objectContaining({ address: '0.0.0.0', port: 80, process: 'nginx', pid: 100 }),
				expect.objectContaining({
					address: '127.0.0.1',
					port: 5000,
					process: 'docker-proxy',
					pid: 200
				}),
				expect.objectContaining({ address: '0.0.0.0', port: 22, process: 'sshd' })
			])
		);
	});

	it('handles missing process column', () => {
		const out = `LISTEN 0 128 127.0.0.1:5432 0.0.0.0:*\n`;
		expect(parseSsOutput(out)[0]).toMatchObject({
			address: '127.0.0.1',
			port: 5432,
			process: null
		});
	});
});
