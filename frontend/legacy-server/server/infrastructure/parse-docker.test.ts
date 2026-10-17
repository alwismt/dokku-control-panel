import { describe, expect, it } from 'vitest';
import {
	enrichFromInspect,
	parseDockerPsLine,
	parseDockerPsOutput,
	parseDockerVersion,
	parsePublishedPorts,
	sanitizeLabels
} from './parse-docker.ts';

describe('parsePublishedPorts', () => {
	it('parses host IP and port mappings', () => {
		expect(parsePublishedPorts('127.0.0.1:5000->80/tcp')).toEqual([
			{ hostIp: '127.0.0.1', hostPort: 5000, containerPort: 80, protocol: 'tcp' }
		]);
	});

	it('parses 0.0.0.0 and dual-stack publishes', () => {
		const ports = parsePublishedPorts('0.0.0.0:8080->8080/tcp, [::]:8080->8080/tcp');
		expect(ports).toHaveLength(2);
		expect(ports[0]).toMatchObject({ hostIp: '0.0.0.0', hostPort: 8080, containerPort: 8080 });
	});

	it('ignores exposed-only ports without host binding', () => {
		expect(parsePublishedPorts('80/tcp')).toEqual([]);
	});
});

describe('parseDockerPs', () => {
	it('extracts compose labels and published ports', () => {
		const line = JSON.stringify({
			ID: 'abc123def4567890',
			Names: '/nginx-mailcow',
			Image: 'mailcow/nginx:latest',
			Status: 'Up 2 days',
			State: 'running',
			Ports: '127.0.0.1:5000->80/tcp',
			Labels:
				'com.docker.compose.project=mailcowdockerized,com.docker.compose.service=nginx-mailcow',
			Networks: 'mailcow_network'
		});
		const c = parseDockerPsLine(line);
		expect(c).toMatchObject({
			name: 'nginx-mailcow',
			composeProject: 'mailcowdockerized',
			composeService: 'nginx-mailcow',
			state: 'running',
			dokkuManaged: false
		});
		expect(c?.publishedPorts[0]?.hostPort).toBe(5000);
	});

	it('identifies Dokku-managed containers', () => {
		const line = JSON.stringify({
			ID: 'dokkucontainer01',
			Names: 'web-frontend.web.1',
			Image: 'dokku/web-frontend:latest',
			Status: 'Up',
			State: 'running',
			Ports: '0.0.0.0:32768->5000/tcp',
			Labels: 'com.dokku.app-name=web-frontend,dokku=true',
			Networks: 'bridge'
		});
		const c = parseDockerPsLine(line);
		expect(c?.dokkuManaged).toBe(true);
		expect(c?.dokkuApp).toBe('web-frontend');
	});

	it('parses multi-line docker ps output', () => {
		const out = [
			JSON.stringify({
				ID: 'a'.repeat(32),
				Names: 'one',
				Image: 'x',
				Status: 'Up',
				State: 'running',
				Ports: '',
				Labels: '',
				Networks: ''
			}),
			'not-json',
			JSON.stringify({
				ID: 'b'.repeat(32),
				Names: 'two',
				Image: 'y',
				Status: 'Exited',
				State: 'exited',
				Ports: '',
				Labels: '',
				Networks: ''
			})
		].join('\n');
		expect(parseDockerPsOutput(out)).toHaveLength(2);
	});
});

describe('sanitizeLabels', () => {
	it('drops secret-like keys and keeps compose/dokku labels', () => {
		const labels = sanitizeLabels({
			'com.docker.compose.project': 'demo',
			'db.password': 'hunter2',
			'com.dokku.app-name': 'demo'
		});
		expect(labels['com.docker.compose.project']).toBe('demo');
		expect(labels['com.dokku.app-name']).toBe('demo');
		expect(labels['db.password']).toBeUndefined();
	});
});

describe('enrichFromInspect', () => {
	it('adds IPs and does not expose Env secrets', () => {
		const base = parseDockerPsLine(
			JSON.stringify({
				ID: 'a1b2c3d4e5f6',
				Names: 'nginx-mailcow',
				Image: 'x',
				Status: 'Up',
				State: 'running',
				Ports: '127.0.0.1:5000->80/tcp',
				Labels: 'com.docker.compose.project=mailcowdockerized',
				Networks: 'net'
			})
		)!;
		const enriched = enrichFromInspect(
			base,
			JSON.stringify([
				{
					Name: '/nginx-mailcow',
					State: { Status: 'running', Running: true },
					Config: {
						Labels: { 'com.docker.compose.service': 'nginx-mailcow' },
						Env: ['SECRET=nope']
					},
					NetworkSettings: {
						Networks: { net: { IPAddress: '172.22.1.10' } },
						Ports: { '80/tcp': [{ HostIp: '127.0.0.1', HostPort: '5000' }] }
					}
				}
			])
		);
		expect(enriched.ips).toContain('172.22.1.10');
		expect(JSON.stringify(enriched)).not.toContain('nope');
		expect(enriched.composeService).toBe('nginx-mailcow');
	});
});

describe('parseDockerVersion', () => {
	it('reads Server.Version from JSON', () => {
		expect(parseDockerVersion(JSON.stringify({ Server: { Version: '27.1.0' } }))).toBe('27.1.0');
	});
});
