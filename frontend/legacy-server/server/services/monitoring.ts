import { execFile } from 'node:child_process';
import { existsSync, readFileSync } from 'node:fs';
import os from 'node:os';
import { setTimeout as sleep } from 'node:timers/promises';

/**
 * Host metrics for the dashboard, collected from the OS - never through Dokku.
 *
 * - CPU: delta of `os.cpus()` tick counters over a short sample window
 * - Memory: `/proc/meminfo` (MemAvailable) on Linux, `os` module elsewhere
 * - Disk: `/bin/df -kP <mount>` via `execFile` (shell: false) for a FIXED allowlist of mount
 *   points. No request data ever reaches this command.
 */

export interface CpuMetrics {
	cores: number;
	model: string;
	/** 0-100, averaged over the sample window. */
	usagePercent: number;
}

export interface MemoryMetrics {
	totalBytes: number;
	usedBytes: number;
	availableBytes: number;
	usedPercent: number;
}

export interface DiskMetrics {
	mount: string;
	filesystem: string;
	totalBytes: number;
	usedBytes: number;
	availableBytes: number;
	usedPercent: number;
}

export interface SystemMetrics {
	hostname: string;
	platform: string;
	release: string;
	uptimeSeconds: number;
	loadAverage: [number, number, number];
	cpu: CpuMetrics;
	memory: MemoryMetrics;
	disks: DiskMetrics[];
	collectedAt: string;
}

const DF_BIN = '/bin/df';
/** The ONLY paths ever passed to `df`. Constants; `/var/lib/dokku` is included when it exists. */
const DISK_MOUNT_ALLOWLIST = ['/', '/var/lib/dokku'] as const;

// --- CPU --------------------------------------------------------------------------------------

function cpuTicks(): { idle: number; total: number } {
	let idle = 0;
	let total = 0;
	for (const cpu of os.cpus()) {
		const t = cpu.times;
		idle += t.idle;
		total += t.user + t.nice + t.sys + t.idle + t.irq;
	}
	return { idle, total };
}

export function cpuUsagePercent(
	before: { idle: number; total: number },
	after: { idle: number; total: number }
): number {
	const totalDelta = after.total - before.total;
	if (totalDelta <= 0) return 0;
	const idleDelta = after.idle - before.idle;
	return round1(Math.min(100, Math.max(0, (1 - idleDelta / totalDelta) * 100)));
}

let cpuCache: { at: number; value: CpuMetrics } | undefined;

async function getCpu(): Promise<CpuMetrics> {
	if (cpuCache && Date.now() - cpuCache.at < 2000) return cpuCache.value;
	const before = cpuTicks();
	await sleep(250);
	const after = cpuTicks();
	const cpus = os.cpus();
	const value: CpuMetrics = {
		cores: cpus.length,
		model: cpus[0]?.model?.trim() ?? 'unknown',
		usagePercent: cpuUsagePercent(before, after)
	};
	cpuCache = { at: Date.now(), value };
	return value;
}

// --- Memory -----------------------------------------------------------------------------------

export function parseMeminfo(text: string): { totalBytes: number; availableBytes: number } | null {
	const kb = (key: string) => {
		const match = new RegExp(`^${key}:\\s+(\\d+)\\s+kB`, 'm').exec(text);
		return match ? Number(match[1]) * 1024 : null;
	};
	const total = kb('MemTotal');
	const available = kb('MemAvailable') ?? kb('MemFree');
	if (total === null || available === null) return null;
	return { totalBytes: total, availableBytes: available };
}

function getMemory(): MemoryMetrics {
	let totalBytes = os.totalmem();
	let availableBytes = os.freemem();
	if (process.platform === 'linux') {
		try {
			const parsed = parseMeminfo(readFileSync('/proc/meminfo', 'utf8'));
			if (parsed) ({ totalBytes, availableBytes } = parsed);
		} catch {
			// fall back to os module values
		}
	}
	const usedBytes = Math.max(0, totalBytes - availableBytes);
	return {
		totalBytes,
		usedBytes,
		availableBytes,
		usedPercent: totalBytes > 0 ? round1((usedBytes / totalBytes) * 100) : 0
	};
}

// --- Disk -------------------------------------------------------------------------------------

/** Parse `df -kP <path>` output (POSIX format: 1024-byte blocks). Parsed from the right so that
 * filesystem names containing spaces do not break the columns. */
export function parseDf(output: string, mount: string): DiskMetrics | null {
	const rows = output.trim().split('\n');
	if (rows.length < 2) return null;
	const tokens = rows[rows.length - 1].trim().split(/\s+/);
	if (tokens.length < 6) return null;
	const [blocks, used, available] = tokens.slice(-5, -2).map(Number);
	if (![blocks, used, available].every(Number.isFinite)) return null;
	const totalBytes = blocks * 1024;
	const usedBytes = used * 1024;
	return {
		mount,
		filesystem: tokens.slice(0, -5).join(' '),
		totalBytes,
		usedBytes,
		availableBytes: available * 1024,
		usedPercent: totalBytes > 0 ? round1((usedBytes / totalBytes) * 100) : 0
	};
}

function df(mount: (typeof DISK_MOUNT_ALLOWLIST)[number]): Promise<DiskMetrics | null> {
	return new Promise((resolve) => {
		execFile(
			DF_BIN,
			['-kP', mount],
			{
				shell: false,
				timeout: 5000,
				maxBuffer: 64 * 1024,
				env: { PATH: '/usr/bin:/bin', LC_ALL: 'C' },
				encoding: 'utf8',
				windowsHide: true
			},
			(error, stdout) => resolve(error ? null : parseDf(stdout, mount))
		);
	});
}

async function getDisks(): Promise<DiskMetrics[]> {
	if (!existsSync(DF_BIN)) return [];
	const mounts = DISK_MOUNT_ALLOWLIST.filter((mount) => mount === '/' || existsSync(mount));
	const results = await Promise.all(mounts.map(df));
	const seen = new Set<string>();
	// `/var/lib/dokku` is often on the root filesystem: de-duplicate identical device+size rows.
	return results.filter((d): d is DiskMetrics => {
		if (!d) return false;
		const id = `${d.filesystem}:${d.totalBytes}`;
		if (seen.has(id)) return false;
		seen.add(id);
		return true;
	});
}

// --- Public API -------------------------------------------------------------------------------

const round1 = (n: number) => Math.round(n * 10) / 10;

/** Metrics for the machine running this panel process. */
export async function getLocalSystemMetrics(): Promise<SystemMetrics> {
	const [cpu, disks] = await Promise.all([getCpu(), getDisks()]);
	const [one, five, fifteen] = os.loadavg();
	return {
		hostname: os.hostname(),
		platform: os.platform(),
		release: os.release(),
		uptimeSeconds: Math.floor(os.uptime()),
		loadAverage: [round1(one), round1(five), round1(fifteen)],
		cpu,
		memory: getMemory(),
		disks,
		collectedAt: new Date().toISOString()
	};
}

/**
 * Host metrics for the active Dokku server: local OS collectors, or an SSH Linux probe
 * when a remote server is selected.
 */
export async function getSystemMetrics(): Promise<SystemMetrics> {
	const { getActiveServerId, isLocalServerId } = await import('$lib/server/servers/context.ts');
	const serverId = getActiveServerId();
	if (!isLocalServerId(serverId)) {
		const { getRemoteSystemMetrics } = await import('$lib/server/services/remote-monitoring.ts');
		return getRemoteSystemMetrics(serverId);
	}
	return getLocalSystemMetrics();
}
