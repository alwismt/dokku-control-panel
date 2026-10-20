import { describe, expect, it } from 'vitest';
import type { ServiceInfo } from '#lib/api/types.ts';
import { serviceDetailRows } from './service-details.ts';

const service: ServiceInfo = {
	plugin: 'redis',
	name: 'cache',
	status: 'running',
	version: 'redis:7.4',
	links: []
};
function values(details: Record<string, string>, version: string | null = service.version) {
	return Object.fromEntries(
		serviceDetailRows({ ...service, version, details }).map((row) => [row.label, row.value])
	);
}

describe('service overview rows', () => {
	it('orders the seven primary rows before known additional metadata', () => {
		const rows = serviceDetailRows({
			...service,
			details: {
				id: 'abc123',
				backend: 'docker',
				'internal ip': '172.18.0.2',
				'config dir': '/srv/config',
				'data dir': '/srv/data',
				'service root': '/srv',
				'exposed ports': '6379->16379',
				unknown: 'ignore'
			}
		});
		expect(rows.map((row) => row.label)).toEqual([
			'Status',
			'Docker image',
			'Internal IP',
			'Exposed ports',
			'Config directory',
			'Data directory',
			'Service directory',
			'Container ID',
			'Backend'
		]);
		expect(rows[1].value).toBe('redis:7.4');
		expect(rows[3].value).toBe('6379->16379');
	});
	it('distinguishes missing exposure data from explicitly unexposed ports', () => {
		expect(values({})['Exposed ports']).toBe('—');
		for (const value of ['', '-', 'Service not currently exposed'])
			expect(values({ 'exposed ports': value })['Exposed ports']).toBe(
				'Service not currently exposed'
			);
		const rows = serviceDetailRows({
			...service,
			status: null,
			version: null,
			details: { backend: '-', memory: '' }
		});
		expect(rows).toHaveLength(7);
		expect(rows.every((row) => row.value === '—')).toBe(true);
	});
	it('prefers runtime images and falls back to configured image fields without inventing a tag', () => {
		expect(
			values({ version: 'custom/redis:8', image: 'redis', 'image version': '7.4' })['Docker image']
		).toBe('custom/redis:8');
		expect(
			values({ image: 'registry.test:5000/custom/redis', 'image version': '7.4' }, null)[
				'Docker image'
			]
		).toBe('registry.test:5000/custom/redis:7.4');
		expect(values({ image: 'redis:7.4', 'image version': '7.4' }, null)['Docker image']).toBe(
			'redis:7.4'
		);
		expect(
			values({ image: 'redis@sha256:abc', 'image version': '7.4' }, null)['Docker image']
		).toBe('redis@sha256:abc');
		expect(values({ version: '-', image: 'redis' }, null)['Docker image']).toBe('redis');
		expect(values({}, null)['Docker image']).toBe('—');
	});
});
