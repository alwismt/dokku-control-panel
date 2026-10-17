import type { DockerContainerSummary, PublishedPort } from '$lib/infrastructure/types.ts';

/**
 * Parse `docker ps -a --no-trunc --format '{{json .}}'` (one JSON object per line).
 * Fields vary slightly by Docker version; we tolerate missing keys.
 */

interface DockerPsRow {
	ID?: string;
	Id?: string;
	Names?: string;
	Name?: string;
	Image?: string;
	Status?: string;
	State?: string;
	Ports?: string;
	Labels?: string;
	Label?: string;
	Networks?: string;
}

const SAFE_LABEL_KEYS = new Set([
	'com.docker.compose.project',
	'com.docker.compose.service',
	'com.docker.compose.container-number',
	'com.dokku.app-name',
	'com.dokku.process-type',
	'dokku',
	'org.opencontainers.image.title'
]);

/** Keep only non-secret labels we need for discovery. */
export function sanitizeLabels(raw: Record<string, string>): Record<string, string> {
	const out: Record<string, string> = {};
	for (const [key, value] of Object.entries(raw)) {
		const lower = key.toLowerCase();
		if (
			SAFE_LABEL_KEYS.has(key) ||
			lower.startsWith('com.docker.compose.') ||
			lower.startsWith('com.dokku.') ||
			lower === 'dokku'
		) {
			// Never keep values that look like secrets.
			if (/password|secret|token|key|credential/i.test(key)) continue;
			out[key] = String(value).slice(0, 256);
		}
	}
	return out;
}

export function parseLabelString(labels: string | undefined): Record<string, string> {
	if (!labels || labels === '<none>') return {};
	const out: Record<string, string> = {};
	// Docker `--format` Labels is comma-separated `key=value` (values may contain `=`).
	for (const part of labels.split(',')) {
		const eq = part.indexOf('=');
		if (eq <= 0) continue;
		const key = part.slice(0, eq).trim();
		const value = part.slice(eq + 1);
		if (key) out[key] = value;
	}
	return sanitizeLabels(out);
}

/**
 * Parse Docker Ports field, e.g.:
 *   `0.0.0.0:5000->80/tcp, :::5000->80/tcp`
 *   `127.0.0.1:8080->8080/tcp`
 *   `80/tcp` (exposed but not published)
 */
export function parsePublishedPorts(portsField: string | undefined): PublishedPort[] {
	if (!portsField || !portsField.trim()) return [];
	const results: PublishedPort[] = [];
	for (const chunk of portsField.split(',')) {
		const part = chunk.trim();
		if (!part) continue;
		const match =
			/^(?:(\[?[0-9a-fA-F:.]+\]?|\*):)?(\d+)->(\d+)\/([a-zA-Z0-9]+)$/.exec(part) ??
			/^(\d+)->(\d+)\/([a-zA-Z0-9]+)$/.exec(part);
		if (!match) continue;
		let hostIp = '';
		let hostPort: number;
		let containerPort: number;
		let protocol: string;
		if (match.length === 5) {
			hostIp = (match[1] ?? '').replace(/^\[|\]$/g, '');
			if (hostIp === '*') hostIp = '0.0.0.0';
			hostPort = Number(match[2]);
			containerPort = Number(match[3]);
			protocol = match[4];
		} else {
			hostPort = Number(match[1]);
			containerPort = Number(match[2]);
			protocol = match[3];
		}
		if (!Number.isFinite(hostPort) || !Number.isFinite(containerPort)) continue;
		results.push({ hostIp, hostPort, containerPort, protocol });
	}
	return results;
}

function normalizeState(raw: string | undefined, status: string): DockerContainerSummary['state'] {
	const s = (raw || status || '').toLowerCase();
	if (s.startsWith('running') || s === 'up') return 'running';
	if (s.startsWith('exited') || s.startsWith('dead')) return s.startsWith('dead') ? 'dead' : 'exited';
	if (s.startsWith('created')) return 'created';
	if (s.startsWith('paused')) return 'paused';
	if (s.startsWith('restarting')) return 'restarting';
	if (/\bup\b/i.test(status)) return 'running';
	return 'unknown';
}

function primaryName(names: string | undefined): string {
	if (!names) return '';
	// `docker ps` Names may be slash-prefixed and comma-separated.
	const first = names.split(',')[0]?.trim() ?? '';
	return first.replace(/^\//, '');
}

export function parseDockerPsLine(line: string): DockerContainerSummary | null {
	const trimmed = line.trim();
	if (!trimmed) return null;
	let row: DockerPsRow;
	try {
		row = JSON.parse(trimmed) as DockerPsRow;
	} catch {
		return null;
	}
	const id = (row.ID ?? row.Id ?? '').trim();
	if (!id) return null;
	const name = primaryName(row.Names ?? row.Name) || id.slice(0, 12);
	const labels = parseLabelString(row.Labels ?? row.Label);
	const composeProject =
		labels['com.docker.compose.project']?.trim() ||
		labels['com.docker.compose.project.name']?.trim() ||
		null;
	const composeService = labels['com.docker.compose.service']?.trim() || null;
	const dokkuApp =
		labels['com.dokku.app-name']?.trim() ||
		(labels['dokku'] === 'true' || labels['com.dokku.app-name']
			? (labels['com.dokku.app-name'] ?? null)
			: null);
	const dokkuManaged = Boolean(
		dokkuApp ||
			Object.keys(labels).some((k) => k.startsWith('com.dokku.')) ||
			labels['dokku'] === 'true'
	);

	const networks = (row.Networks ?? '')
		.split(',')
		.map((n) => n.trim())
		.filter((n) => n && n !== '<none>');

	const status = row.Status ?? '';
	return {
		id,
		shortId: id.slice(0, 12),
		name,
		image: row.Image ?? '',
		status,
		state: normalizeState(row.State, status),
		publishedPorts: parsePublishedPorts(row.Ports),
		labels,
		composeProject,
		composeService,
		networks,
		ips: [],
		dokkuManaged,
		dokkuApp
	};
}

export function parseDockerPsOutput(stdout: string): DockerContainerSummary[] {
	const containers: DockerContainerSummary[] = [];
	const seen = new Set<string>();
	for (const line of stdout.split('\n')) {
		const c = parseDockerPsLine(line);
		if (!c || seen.has(c.id)) continue;
		seen.add(c.id);
		containers.push(c);
	}
	return containers;
}

/**
 * Enrich a container from `docker inspect` JSON (array of one object).
 * Strips Env and other sensitive fields — only networking / labels are kept.
 */
export function enrichFromInspect(
	container: DockerContainerSummary,
	inspectStdout: string
): DockerContainerSummary {
	let parsed: unknown;
	try {
		parsed = JSON.parse(inspectStdout);
	} catch {
		return container;
	}
	const obj = Array.isArray(parsed) ? parsed[0] : parsed;
	if (!obj || typeof obj !== 'object') return container;

	const info = obj as {
		Name?: string;
		State?: { Status?: string; Running?: boolean };
		Config?: { Labels?: Record<string, string>; Image?: string };
		NetworkSettings?: {
			Networks?: Record<string, { IPAddress?: string; NetworkID?: string }>;
			Ports?: Record<string, Array<{ HostIp?: string; HostPort?: string }> | null>;
		};
	};

	const labels = sanitizeLabels({
		...container.labels,
		...(info.Config?.Labels ?? {})
	});
	const composeProject =
		labels['com.docker.compose.project']?.trim() || container.composeProject;
	const composeService =
		labels['com.docker.compose.service']?.trim() || container.composeService;
	const dokkuApp = labels['com.dokku.app-name']?.trim() || container.dokkuApp;
	const dokkuManaged =
		container.dokkuManaged ||
		Boolean(dokkuApp) ||
		Object.keys(labels).some((k) => k.startsWith('com.dokku.'));

	const ips: string[] = [];
	const networks: string[] = [...container.networks];
	const netMap = info.NetworkSettings?.Networks ?? {};
	for (const [netName, net] of Object.entries(netMap)) {
		if (netName && !networks.includes(netName)) networks.push(netName);
		const ip = net?.IPAddress?.trim();
		if (ip) ips.push(ip);
	}

	const publishedPorts: PublishedPort[] = [...container.publishedPorts];
	const portsMap = info.NetworkSettings?.Ports ?? {};
	for (const [key, bindings] of Object.entries(portsMap)) {
		const m = /^(\d+)\/([a-zA-Z0-9]+)$/.exec(key);
		if (!m || !bindings) continue;
		const containerPort = Number(m[1]);
		const protocol = m[2];
		for (const b of bindings) {
			const hostPort = Number(b.HostPort);
			if (!Number.isFinite(hostPort)) continue;
			const hostIp = b.HostIp ?? '';
			const exists = publishedPorts.some(
				(p) =>
					p.hostPort === hostPort &&
					p.containerPort === containerPort &&
					(p.hostIp || '') === (hostIp || '')
			);
			if (!exists) {
				publishedPorts.push({ hostIp, hostPort, containerPort, protocol });
			}
		}
	}

	const name = (info.Name ?? '').replace(/^\//, '') || container.name;
	const stateRaw = info.State?.Status;
	const status =
		info.State?.Running === true
			? container.status || 'Up'
			: stateRaw
				? stateRaw
				: container.status;

	return {
		...container,
		name,
		image: info.Config?.Image ?? container.image,
		status,
		state: normalizeState(stateRaw, status),
		labels,
		composeProject,
		composeService,
		dokkuManaged,
		dokkuApp,
		networks,
		ips,
		publishedPorts
	};
}

/** Extract Engine version from `docker version --format '{{json .}}'`. */
export function parseDockerVersion(stdout: string): string | null {
	try {
		const data = JSON.parse(stdout) as {
			Server?: { Version?: string };
			Version?: string;
		};
		return data.Server?.Version ?? data.Version ?? null;
	} catch {
		const m = /Version:\s*(\S+)/i.exec(stdout);
		return m?.[1] ?? null;
	}
}
