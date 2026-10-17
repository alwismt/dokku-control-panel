import { DokkuError } from '$lib/server/dokku/types.ts';
import { sshExec, type SshConnection } from '$lib/server/executor/ssh-runner.ts';
import {
	cpuUsagePercent,
	parseDf,
	parseMeminfo,
	type SystemMetrics
} from '$lib/server/services/monitoring.ts';
import { getServerRow, sshTargetFromRow } from '$lib/server/services/servers.ts';

/**
 * Collect host metrics from a remote Linux Dokku host over SSH.
 *
 * The probe command is a FIXED constant — never built from request data.
 */

/** Markers delimit sections in the probe stdout. */
export const MARK = {
	os: '@@OS@@',
	host: '@@HOST@@',
	release: '@@RELEASE@@',
	load: '@@LOAD@@',
	uptime: '@@UPTIME@@',
	mem: '@@MEM@@',
	cpuinfo: '@@CPUINFO@@',
	nproc: '@@NPROC@@',
	stat1: '@@STAT1@@',
	stat2: '@@STAT2@@',
	dfRoot: '@@DF_ROOT@@',
	dfDokku: '@@DF_DOKKU@@'
} as const;

const MARKERS = new Set<string>(Object.values(MARK));

/**
 * Single allowlisted remote script. Uses `/bin/sh -c` so `sleep` works on typical Dokku hosts.
 * Must remain a constant — never interpolate request data.
 */
const REMOTE_METRICS_SCRIPT = [
	`echo ${MARK.os}`,
	'uname -s',
	`echo ${MARK.host}`,
	'(hostname -f 2>/dev/null || hostname)',
	`echo ${MARK.release}`,
	'uname -r',
	`echo ${MARK.load}`,
	'cat /proc/loadavg',
	`echo ${MARK.uptime}`,
	'cat /proc/uptime',
	`echo ${MARK.mem}`,
	'cat /proc/meminfo',
	`echo ${MARK.cpuinfo}`,
	"(grep -m1 '^model name' /proc/cpuinfo || grep -m1 '^Hardware' /proc/cpuinfo || grep -m1 '^Model' /proc/cpuinfo || echo 'model name: unknown')",
	`echo ${MARK.nproc}`,
	"(nproc 2>/dev/null || grep -c '^processor' /proc/cpuinfo || echo 1)",
	`echo ${MARK.stat1}`,
	'head -n1 /proc/stat',
	'sleep 0.25',
	`echo ${MARK.stat2}`,
	'head -n1 /proc/stat',
	`echo ${MARK.dfRoot}`,
	'df -kP /',
	`echo ${MARK.dfDokku}`,
	'df -kP /var/lib/dokku 2>/dev/null || true'
].join('; ');

/** Script passed via JSON.stringify so nested single quotes in grep patterns stay intact. */
export const REMOTE_METRICS_COMMAND = `/bin/sh -c ${JSON.stringify(REMOTE_METRICS_SCRIPT)}`;

const round1 = (n: number) => Math.round(n * 10) / 10;

/** Parse one `cpu  ...` line from `/proc/stat` into idle/total tick counters. */
export function parseProcStatLine(line: string): { idle: number; total: number } | null {
	const parts = line.trim().split(/\s+/);
	if (parts[0] !== 'cpu' || parts.length < 5) return null;
	const nums = parts.slice(1).map(Number);
	if (!nums.every(Number.isFinite)) return null;
	const idle = (nums[3] ?? 0) + (nums[4] ?? 0); // idle + iowait
	const total = nums.reduce((a, b) => a + b, 0);
	return { idle, total };
}

export function parseCpuModel(cpuinfoSnippet: string): string {
	const line = cpuinfoSnippet.trim().split('\n')[0] ?? '';
	const match = /^[^:]+:\s*(.+)$/.exec(line);
	return ((match?.[1] ?? line) || 'unknown').trim() || 'unknown';
}

export function parseLoadAverage(text: string): [number, number, number] {
	const parts = text.trim().split(/\s+/).map(Number);
	return [round1(parts[0] || 0), round1(parts[1] || 0), round1(parts[2] || 0)];
}

export function parseUptimeSeconds(text: string): number {
	const first = Number(text.trim().split(/\s+/)[0]);
	return Number.isFinite(first) ? Math.floor(first) : 0;
}

/** Split probe stdout into marker → body map. */
export function splitProbeSections(stdout: string): Map<string, string> {
	const map = new Map<string, string>();
	let current: string | null = null;
	const buf: string[] = [];
	const flush = () => {
		if (current) map.set(current, buf.join('\n').trim());
		buf.length = 0;
	};
	for (const line of stdout.split('\n')) {
		if (MARKERS.has(line.trim())) {
			flush();
			current = line.trim();
		} else if (current) {
			buf.push(line);
		}
	}
	flush();
	return map;
}

/** Parse the full probe stdout into SystemMetrics. Throws DokkuError on bad/unsupported output. */
export function parseRemoteMetricsProbe(stdout: string): SystemMetrics {
	const sections = splitProbeSections(stdout);
	const osName = (sections.get(MARK.os) ?? '').trim();
	if (!osName) {
		throw new DokkuError('FAILED', 'Remote metrics probe returned empty output');
	}
	if (osName.toLowerCase() !== 'linux') {
		throw new DokkuError(
			'FAILED',
			`Remote metrics require Linux (remote reported ${osName || 'unknown'})`
		);
	}

	const mem = parseMeminfo(sections.get(MARK.mem) ?? '');
	if (!mem) {
		throw new DokkuError('FAILED', 'Could not parse remote /proc/meminfo');
	}

	const before = parseProcStatLine(sections.get(MARK.stat1) ?? '');
	const after = parseProcStatLine(sections.get(MARK.stat2) ?? '');
	const usagePercent = before && after ? cpuUsagePercent(before, after) : 0;

	const cores = Math.max(1, Number.parseInt((sections.get(MARK.nproc) ?? '1').trim(), 10) || 1);
	const usedBytes = Math.max(0, mem.totalBytes - mem.availableBytes);

	const disks = [];
	const root = parseDf(sections.get(MARK.dfRoot) ?? '', '/');
	if (root) disks.push(root);
	const dokku = parseDf(sections.get(MARK.dfDokku) ?? '', '/var/lib/dokku');
	if (dokku) {
		const same =
			root && dokku.filesystem === root.filesystem && dokku.totalBytes === root.totalBytes;
		if (!same) disks.push(dokku);
	}

	return {
		hostname: (sections.get(MARK.host) ?? 'unknown').trim() || 'unknown',
		platform: 'linux',
		release: (sections.get(MARK.release) ?? '').trim() || 'unknown',
		uptimeSeconds: parseUptimeSeconds(sections.get(MARK.uptime) ?? '0'),
		loadAverage: parseLoadAverage(sections.get(MARK.load) ?? '0 0 0'),
		cpu: {
			cores,
			model: parseCpuModel(sections.get(MARK.cpuinfo) ?? ''),
			usagePercent
		},
		memory: {
			totalBytes: mem.totalBytes,
			usedBytes,
			availableBytes: mem.availableBytes,
			usedPercent: mem.totalBytes > 0 ? round1((usedBytes / mem.totalBytes) * 100) : 0
		},
		disks,
		collectedAt: new Date().toISOString()
	};
}

export async function getRemoteSystemMetrics(serverId: string): Promise<SystemMetrics> {
	const row = await getServerRow(serverId);
	if (!row) {
		throw new DokkuError('NOT_FOUND', `Unknown server "${serverId}"`);
	}
	const target: SshConnection = sshTargetFromRow(row);
	const result = await sshExec(target, REMOTE_METRICS_COMMAND, {
		timeoutMs: 25_000,
		maxBuffer: 512 * 1024
	});
	if (!result.stdout.trim()) {
		const detail = (result.stderr || 'SSH metrics probe failed').slice(0, 300);
		throw new DokkuError(
			result.timedOut || /SSH connection failed/i.test(detail)
				? 'EXECUTOR_UNAVAILABLE'
				: 'FAILED',
			detail
		);
	}
	return parseRemoteMetricsProbe(result.stdout);
}
