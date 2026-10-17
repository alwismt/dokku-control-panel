import { describe, expect, it } from 'vitest';
import {
	MARK,
	REMOTE_METRICS_COMMAND,
	parseCpuModel,
	parseLoadAverage,
	parseProcStatLine,
	parseRemoteMetricsProbe,
	parseUptimeSeconds,
	splitProbeSections
} from './remote-monitoring.ts';

const FIXTURE = [
	MARK.os,
	'Linux',
	MARK.host,
	'dokku.example.com',
	MARK.release,
	'6.8.0-31-generic',
	MARK.load,
	'0.42 0.35 0.28 1/234 5678',
	MARK.uptime,
	'12345.67 88888.00',
	MARK.mem,
	'MemTotal:       2048000 kB',
	'MemFree:         512000 kB',
	'MemAvailable:   1024000 kB',
	MARK.cpuinfo,
	'model name\t: Intel(R) Xeon(R) CPU E5-2680 v4 @ 2.40GHz',
	MARK.nproc,
	'4',
	MARK.stat1,
	'cpu  100 0 100 800 0 0 0 0 0 0',
	MARK.stat2,
	'cpu  150 0 150 850 0 0 0 0 0 0',
	MARK.dfRoot,
	'Filesystem     1024-blocks    Used Available Capacity Mounted on',
	'/dev/sda1         10485760 4194304   6291456      40% /',
	MARK.dfDokku,
	'Filesystem     1024-blocks    Used Available Capacity Mounted on',
	'/dev/sda1         10485760 4194304   6291456      40% /var/lib/dokku'
].join('\n');

describe('REMOTE_METRICS_COMMAND', () => {
	it('escapes the script with JSON.stringify (no raw outer single quotes)', () => {
		expect(REMOTE_METRICS_COMMAND.startsWith('/bin/sh -c "')).toBe(true);
		expect(REMOTE_METRICS_COMMAND).not.toMatch(/^\/bin\/sh -c '/);
		expect(REMOTE_METRICS_COMMAND).toContain("^model name");
		expect(REMOTE_METRICS_COMMAND).toContain('/proc/cpuinfo');
	});
});

describe('parseProcStatLine', () => {
	it('sums ticks and idle+iowait', () => {
		expect(parseProcStatLine('cpu  100 0 100 800 50 0 0 0 0 0')).toEqual({
			idle: 850,
			total: 1050
		});
	});

	it('rejects garbage', () => {
		expect(parseProcStatLine('cpu0 1 2 3')).toBeNull();
		expect(parseProcStatLine('')).toBeNull();
	});
});

describe('parseCpuModel / load / uptime', () => {
	it('extracts model name', () => {
		expect(parseCpuModel('model name\t: Fancy CPU')).toBe('Fancy CPU');
		expect(parseCpuModel('unknown')).toBe('unknown');
	});

	it('parses load and uptime', () => {
		expect(parseLoadAverage('1.5 2 3.25')).toEqual([1.5, 2, 3.3]);
		expect(parseUptimeSeconds('99.9 200')).toBe(99);
	});
});

describe('splitProbeSections / parseRemoteMetricsProbe', () => {
	it('splits on markers', () => {
		const sections = splitProbeSections(FIXTURE);
		expect(sections.get(MARK.os)).toBe('Linux');
		expect(sections.get(MARK.host)).toBe('dokku.example.com');
		expect(sections.get(MARK.nproc)).toBe('4');
	});

	it('builds SystemMetrics from a Linux probe', () => {
		const metrics = parseRemoteMetricsProbe(FIXTURE);
		expect(metrics.hostname).toBe('dokku.example.com');
		expect(metrics.platform).toBe('linux');
		expect(metrics.release).toBe('6.8.0-31-generic');
		expect(metrics.uptimeSeconds).toBe(12345);
		expect(metrics.loadAverage).toEqual([0.4, 0.4, 0.3]);
		expect(metrics.cpu.cores).toBe(4);
		expect(metrics.cpu.model).toContain('Xeon');
		// total delta 150, idle delta 50 → usage 66.7%
		expect(metrics.cpu.usagePercent).toBe(66.7);
		expect(metrics.memory.totalBytes).toBe(2048000 * 1024);
		expect(metrics.memory.availableBytes).toBe(1024000 * 1024);
		expect(metrics.disks).toHaveLength(1); // dokku mount de-duped against root
		expect(metrics.disks[0].mount).toBe('/');
	});

	it('rejects non-Linux', () => {
		expect(() =>
			parseRemoteMetricsProbe([MARK.os, 'Darwin', MARK.mem, 'MemTotal: 1 kB\nMemAvailable: 1 kB'].join('\n'))
		).toThrow(/Linux/);
	});
});
