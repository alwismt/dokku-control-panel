import { describe, expect, it } from 'vitest';
import { isLocalishHost, parseNginxConfig, splitServerBlocks } from './parse-nginx.ts';

const MAILCOW_CONFIG = `
server {
  listen      [::]:80;
  listen      80;
  server_name mail.example.com;
  location / {
    proxy_pass  http://127.0.0.1:5000;
  }
}
`;

describe('parseNginxConfig', () => {
	it('extracts server_name and proxy_pass upstream', () => {
		const { serverBlocks, allUpstreams } = parseNginxConfig(MAILCOW_CONFIG);
		expect(serverBlocks).toHaveLength(1);
		expect(serverBlocks[0].serverNames).toContain('mail.example.com');
		expect(allUpstreams).toEqual([
			expect.objectContaining({ host: '127.0.0.1', port: 5000 })
		]);
	});

	it('extracts upstream blocks', () => {
		const config = `
upstream myapp {
  server 172.17.0.2:5000;
}
server {
  server_name app.example.com;
  location / { proxy_pass http://myapp; }
}
`;
		const { allUpstreams } = parseNginxConfig(config);
		expect(allUpstreams.some((u) => u.host === '172.17.0.2' && u.port === 5000)).toBe(true);
	});

	it('splits multiple server blocks', () => {
		const config = `
server { server_name a.example.com; location / { proxy_pass http://127.0.0.1:1; } }
server { server_name b.example.com; location / { proxy_pass http://127.0.0.1:2; } }
`;
		expect(splitServerBlocks(config)).toHaveLength(2);
	});
});

describe('isLocalishHost', () => {
	it('recognises loopback aliases', () => {
		expect(isLocalishHost('localhost')).toBe(true);
		expect(isLocalishHost('127.0.0.1')).toBe(true);
		expect(isLocalishHost('::1')).toBe(true);
		expect(isLocalishHost('example.com')).toBe(false);
	});
});
