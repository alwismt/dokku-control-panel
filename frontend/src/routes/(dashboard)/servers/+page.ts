import type { PageLoad } from './$types';
import { apiGet } from '$lib/api/client.ts';
import { failSettled, okSettled } from '$lib/api/settle.ts';
import { LOCAL_SERVER_ID } from '$lib/servers/constants.ts';

type Metrics = {
	hostname?: string;
	platform?: string;
	release?: string;
	collectedAt?: string;
	uptimeSeconds?: number;
	cpu?: { cores?: number; usagePercent?: number; model?: string };
	memory?: { usedPercent?: number; usedBytes?: number; totalBytes?: number; availableBytes?: number };
	disks?: Array<{
		mount: string;
		usedPercent?: number;
		usedBytes?: number;
		totalBytes?: number;
		filesystem?: string;
	}>;
	loadAverage?: number[];
	load1?: number;
	load5?: number;
	load15?: number;
};

function normalizeMetrics(raw: Metrics | null | undefined) {
	const m = raw ?? {};
	const loadAverage =
		m.loadAverage ??
		([m.load1, m.load5, m.load15].every((n) => typeof n === 'number')
			? [m.load1!, m.load5!, m.load15!]
			: [0, 0, 0]);
	return {
		hostname: m.hostname ?? 'localhost',
		platform: m.platform ?? 'unknown',
		release: m.release ?? '',
		collectedAt: m.collectedAt ?? new Date().toISOString(),
		uptimeSeconds: m.uptimeSeconds ?? 0,
		cpu: {
			cores: m.cpu?.cores ?? 0,
			usagePercent: m.cpu?.usagePercent ?? 0,
			model: m.cpu?.model ?? 'CPU'
		},
		memory: {
			usedPercent: m.memory?.usedPercent ?? 0,
			usedBytes: m.memory?.usedBytes ?? 0,
			totalBytes: m.memory?.totalBytes ?? 0,
			availableBytes: m.memory?.availableBytes ?? 0
		},
		disks: (m.disks ?? []).map((d) => ({
			mount: d.mount,
			usedPercent: d.usedPercent ?? 0,
			usedBytes: d.usedBytes ?? 0,
			totalBytes: d.totalBytes ?? 0,
			filesystem: d.filesystem ?? ''
		})),
		loadAverage
	};
}

export const load: PageLoad = async ({ depends }) => {
	depends('app:servers');
	try {
		const res = await apiGet<{
			servers?: unknown[];
			managedServers?: unknown[];
			activeServerId?: string;
			metrics?: Metrics;
			executorMode?: string | { fixtures?: boolean; mode?: string };
		}>('/api/servers');

		const managedServers = res.managedServers ?? res.servers ?? [];
		const activeServerId = res.activeServerId ?? LOCAL_SERVER_ID;
		let executorMode = 'local';
		if (typeof res.executorMode === 'string') {
			executorMode = res.executorMode;
		} else if (res.executorMode && typeof res.executorMode === 'object') {
			if (res.executorMode.fixtures) executorMode = 'fixtures';
			else if (typeof res.executorMode.mode === 'string') executorMode = res.executorMode.mode;
		}

		return {
			managedServers,
			activeServerId,
			executorMode: executorMode as 'fixtures' | 'socket' | 'local' | 'ssh',
			isRemote: activeServerId !== LOCAL_SERVER_ID,
			metrics: okSettled(normalizeMetrics(res.metrics))
		};
	} catch (err) {
		return {
			managedServers: [],
			activeServerId: LOCAL_SERVER_ID,
			executorMode: 'local' as const,
			isRemote: false,
			metrics: failSettled(err)
		};
	}
};
