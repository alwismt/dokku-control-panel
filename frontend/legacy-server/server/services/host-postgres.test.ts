import { describe, expect, it } from 'vitest';
import {
	DISCOVERY_COMMAND,
	MARK,
	encodeClusterId,
	parseClusterId,
	parseDiscoveryProbe,
	serviceUnitName,
	splitProbeSections
} from './host-postgres.ts';

const FIXTURE = [
	MARK.canManage,
	'yes',
	MARK.pgLsclustersBin,
	'/usr/bin/pg_lsclusters',
	MARK.pgLsclusters,
	'16  main    5432 online postgres /var/lib/postgresql/16/main /var/log/postgresql/postgresql-16-main.log',
	'14  main    5433 down   postgres /var/lib/postgresql/14/main /var/log/postgresql/postgresql-14-main.log',
	MARK.units,
	'postgresql@16-main.service loaded active   running PostgreSQL Cluster 16-main',
	'postgresql@14-main.service loaded inactive dead    PostgreSQL Cluster 14-main',
	MARK.psqlBin,
	'/usr/bin/psql',
	MARK.psqlVersion,
	'psql (PostgreSQL) 16.4 (Ubuntu 16.4-1.pgdg22.04+1)',
	MARK.clusterDetails,
	[
		'ROW',
		'16',
		'main',
		'5432',
		'online',
		'postgres',
		'/var/lib/postgresql/16/main',
		'/var/log/postgresql/postgresql-16-main.log',
		'postgresql@16-main.service',
		'ActiveState=active;SubState=running;ActiveEnterTimestamp=Wed 2024-06-01 12:00:00 UTC;MemoryCurrent=104857600;CPUUsageNSec=123456789;MainPID=1234'
	].join('\t'),
	[
		'ROW',
		'14',
		'main',
		'5433',
		'down',
		'postgres',
		'/var/lib/postgresql/14/main',
		'/var/log/postgresql/postgresql-14-main.log',
		'postgresql@14-main.service',
		'ActiveState=inactive;SubState=dead;ActiveEnterTimestamp=n/a;MemoryCurrent=[not set];CPUUsageNSec=[not set];MainPID=0'
	].join('\t')
].join('\n');

describe('DISCOVERY_COMMAND', () => {
	it('escapes the script with JSON.stringify', () => {
		expect(DISCOVERY_COMMAND.startsWith('/bin/sh -c "')).toBe(true);
		expect(DISCOVERY_COMMAND).toContain('pg_lsclusters');
		expect(DISCOVERY_COMMAND).toContain('systemctl');
		expect(DISCOVERY_COMMAND).toContain(MARK.canManage);
	});
});

describe('encodeClusterId / parseClusterId', () => {
	it('round-trips major versions', () => {
		expect(encodeClusterId('16', 'main')).toBe('16-main');
		expect(parseClusterId('16-main')).toEqual({ version: '16', cluster: 'main' });
	});

	it('encodes dotted versions with underscores', () => {
		expect(encodeClusterId('9.6', 'main')).toBe('9_6-main');
		expect(parseClusterId('9_6-main')).toEqual({ version: '9.6', cluster: 'main' });
	});

	it('rejects injection-like ids', () => {
		expect(parseClusterId('../etc')).toBeNull();
		expect(parseClusterId('16-main;rm')).toBeNull();
		expect(parseClusterId('')).toBeNull();
	});
});

describe('serviceUnitName', () => {
	it('builds the Debian/Ubuntu unit name', () => {
		expect(serviceUnitName('16', 'main')).toBe('postgresql@16-main.service');
	});

	it('rejects bad identifiers', () => {
		expect(() => serviceUnitName('16;rm', 'main')).toThrow();
	});
});

describe('parseDiscoveryProbe', () => {
	it('parses multiple clusters with status and metrics', () => {
		const now = Date.parse('2024-06-01T14:00:00Z');
		const clusters = parseDiscoveryProbe(FIXTURE, now);
		expect(clusters).toHaveLength(2);

		const pg16 = clusters.find((c) => c.id === '16-main')!;
		expect(pg16.status).toBe('running');
		expect(pg16.port).toBe(5432);
		expect(pg16.dataDirectory).toBe('/var/lib/postgresql/16/main');
		expect(pg16.serviceName).toBe('postgresql@16-main.service');
		expect(pg16.canManage).toBe(true);
		expect(pg16.memoryBytes).toBe(104857600);
		expect(pg16.cpuUsageNSec).toBe(123456789);
		expect(pg16.installationType).toBe('host');
		expect(pg16.clientVersion).toBe('16.4');
		expect(pg16.uptimeSeconds).toBeGreaterThan(0);

		const pg14 = clusters.find((c) => c.id === '14-main')!;
		expect(pg14.status).toBe('stopped');
		expect(pg14.port).toBe(5433);
		expect(pg14.memoryBytes).toBeNull();
		expect(pg14.uptimeSeconds).toBeNull();
	});

	it('returns empty when nothing is installed', () => {
		const empty = [
			MARK.canManage,
			'no',
			MARK.pgLsclustersBin,
			'',
			MARK.pgLsclusters,
			'',
			MARK.units,
			'',
			MARK.psqlBin,
			'',
			MARK.psqlVersion,
			'',
			MARK.clusterDetails,
			''
		].join('\n');
		expect(parseDiscoveryProbe(empty)).toEqual([]);
	});

	it('falls back to systemctl units when pg_lsclusters rows are missing', () => {
		const unitsOnly = [
			MARK.canManage,
			'no',
			MARK.pgLsclustersBin,
			'',
			MARK.pgLsclusters,
			'',
			MARK.units,
			'postgresql@16-main.service loaded active running PostgreSQL Cluster 16-main',
			MARK.psqlBin,
			'/usr/bin/psql',
			MARK.psqlVersion,
			'psql (PostgreSQL) 16.4',
			MARK.clusterDetails,
			''
		].join('\n');
		const clusters = parseDiscoveryProbe(unitsOnly);
		expect(clusters).toHaveLength(1);
		expect(clusters[0]).toMatchObject({
			id: '16-main',
			status: 'running',
			canManage: false,
			serviceName: 'postgresql@16-main.service'
		});
	});
});

describe('splitProbeSections', () => {
	it('maps markers to bodies', () => {
		const map = splitProbeSections(FIXTURE);
		expect(map.get(MARK.canManage)).toBe('yes');
		expect(map.get(MARK.pgLsclusters)).toContain('16  main');
	});
});
