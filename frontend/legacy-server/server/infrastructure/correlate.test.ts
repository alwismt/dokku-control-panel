import { describe, expect, it } from 'vitest';
import { correlateAppInfrastructure } from './correlate.ts';
import type { DockerContainerSummary, ListeningSocket } from '$lib/infrastructure/types.ts';

const now = new Date('2026-10-16T12:00:00Z');

function container(
	partial: Partial<DockerContainerSummary> & Pick<DockerContainerSummary, 'id' | 'name'>
): DockerContainerSummary {
	return {
		shortId: partial.id.slice(0, 12),
		image: 'img',
		status: 'Up',
		state: 'running',
		publishedPorts: [],
		labels: {},
		composeProject: null,
		composeService: null,
		networks: [],
		ips: [],
		dokkuManaged: false,
		dokkuApp: null,
		...partial
	};
}

describe('correlateAppInfrastructure', () => {
	it('confirms nginx → localhost → docker published port → compose container', () => {
		const nginx = `
server {
  server_name mail.example.com;
  location / { proxy_pass http://127.0.0.1:5000; }
}
`;
		const containers = [
			container({
				id: 'a1b2c3d4e5f67890',
				name: 'nginx-mailcow',
				composeProject: 'mailcowdockerized',
				composeService: 'nginx-mailcow',
				publishedPorts: [
					{ hostIp: '127.0.0.1', hostPort: 5000, containerPort: 80, protocol: 'tcp' }
				]
			})
		];
		const listening: ListeningSocket[] = [
			{ address: '127.0.0.1', port: 5000, process: 'docker-proxy', pid: 99 }
		];

		const result = correlateAppInfrastructure({
			app: 'mailcow',
			domains: ['mail.example.com'],
			nginxConfig: nginx,
			containers,
			listening,
			dockerAvailable: true,
			nginxAvailable: true,
			warnings: [],
			now
		});

		expect(result.externalStatus).toBe('running');
		expect(result.relationships).toHaveLength(1);
		const rel = result.relationships[0];
		expect(rel.confidence).toBe('confirmed');
		expect(rel.targetComposeProject).toBe('mailcowdockerized');
		expect(rel.targetContainerName).toBe('nginx-mailcow');
		expect(rel.routing.map((h) => h.kind)).toEqual(
			expect.arrayContaining(['domain', 'nginx', 'upstream', 'docker-publish', 'container', 'compose'])
		);
	});

	it('does not confirm port-only matches without proxy evidence', () => {
		const containers = [
			container({
				id: 'bbbbbbbbbbbbbbbb',
				name: 'random',
				publishedPorts: [
					{ hostIp: '0.0.0.0', hostPort: 8080, containerPort: 80, protocol: 'tcp' }
				]
			})
		];
		const result = correlateAppInfrastructure({
			app: 'other',
			domains: ['other.example.com'],
			nginxConfig: 'server { server_name other.example.com; location / { return 200; } }',
			containers,
			listening: [{ address: '0.0.0.0', port: 8080, process: 'docker-proxy', pid: 1 }],
			dockerAvailable: true,
			nginxAvailable: true,
			warnings: [],
			now
		});
		expect(result.relationships.filter((r) => r.confidence === 'confirmed')).toHaveLength(0);
	});

	it('records ambiguity when multiple containers share a published port', () => {
		const nginx = `server { server_name x.example.com; location / { proxy_pass http://127.0.0.1:9000; } }`;
		const containers = [
			container({
				id: '1111111111111111',
				name: 'one',
				publishedPorts: [
					{ hostIp: '127.0.0.1', hostPort: 9000, containerPort: 80, protocol: 'tcp' }
				]
			}),
			container({
				id: '2222222222222222',
				name: 'two',
				publishedPorts: [
					{ hostIp: '127.0.0.1', hostPort: 9000, containerPort: 80, protocol: 'tcp' }
				]
			})
		];
		const result = correlateAppInfrastructure({
			app: 'x',
			domains: ['x.example.com'],
			nginxConfig: nginx,
			containers,
			listening: [],
			dockerAvailable: true,
			nginxAvailable: true,
			warnings: [],
			now
		});
		expect(result.relationships).toHaveLength(0);
		expect(result.ambiguous).toHaveLength(1);
		expect(result.ambiguous[0].containerNames).toEqual(['one', 'two']);
	});

	it('does not treat Dokku-owned containers as external for the same app', () => {
		const nginx = `server { server_name app.example.com; location / { proxy_pass http://127.0.0.1:32768; } }`;
		const containers = [
			container({
				id: 'dokkuowned000001',
				name: 'myapp.web.1',
				dokkuManaged: true,
				dokkuApp: 'myapp',
				publishedPorts: [
					{ hostIp: '0.0.0.0', hostPort: 32768, containerPort: 5000, protocol: 'tcp' }
				]
			})
		];
		const result = correlateAppInfrastructure({
			app: 'myapp',
			domains: ['app.example.com'],
			nginxConfig: nginx,
			containers,
			listening: [],
			dockerAvailable: true,
			nginxAvailable: true,
			warnings: [],
			now
		});
		expect(result.relationships).toHaveLength(0);
		expect(result.externalStatus).toBe('none');
	});

	it('confirms docker bridge IP upstreams', () => {
		const nginx = `server { server_name b.example.com; location / { proxy_pass http://172.17.0.5:8080; } }`;
		const containers = [
			container({
				id: 'bridgecontainer01',
				name: 'svc',
				ips: ['172.17.0.5'],
				publishedPorts: []
			})
		];
		const result = correlateAppInfrastructure({
			app: 'bridge-app',
			domains: ['b.example.com'],
			nginxConfig: nginx,
			containers,
			listening: [],
			dockerAvailable: true,
			nginxAvailable: true,
			warnings: [],
			now
		});
		expect(result.relationships).toHaveLength(1);
		expect(result.relationships[0].confidence).toBe('confirmed');
	});

	it('keeps undeployed Dokku status orthogonal — only reports external', () => {
		// Correlation does not know Dokku deploy status; callers display it separately.
		const result = correlateAppInfrastructure({
			app: 'mailcow',
			domains: ['mail.example.com'],
			nginxConfig: `server { server_name mail.example.com; location / { proxy_pass http://127.0.0.1:5000; } }`,
			containers: [
				container({
					id: 'ext0000000000001',
					name: 'nginx-mailcow',
					composeProject: 'mailcowdockerized',
					publishedPorts: [
						{ hostIp: '127.0.0.1', hostPort: 5000, containerPort: 80, protocol: 'tcp' }
					]
				})
			],
			listening: [{ address: '127.0.0.1', port: 5000, process: 'docker-proxy', pid: 1 }],
			dockerAvailable: true,
			nginxAvailable: true,
			warnings: [],
			now
		});
		expect(result.app).toBe('mailcow');
		expect(result.externalStatus).toBe('running');
		expect(result.relationships[0].confidence).toBe('confirmed');
	});

	it('returns empty relationships when docker is unavailable', () => {
		const result = correlateAppInfrastructure({
			app: 'x',
			domains: [],
			nginxConfig: null,
			containers: [],
			listening: [],
			dockerAvailable: false,
			nginxAvailable: false,
			warnings: ['Docker daemon is unavailable.'],
			now
		});
		expect(result.relationships).toHaveLength(0);
		expect(result.warnings[0]).toMatch(/Docker/);
	});
});
