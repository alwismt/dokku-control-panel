import type { NginxServerBlock, NginxUpstream } from '$lib/infrastructure/types.ts';

/**
 * Parse Dokku-generated nginx config from `dokku nginx:show-config <app>`.
 * Read-only — we never modify configs.
 *
 * Handles:
 *   - server_name directives
 *   - listen directives
 *   - proxy_pass http(s)://host:port
 *   - upstream { server host:port; }
 */

const PROXY_PASS_RE =
	/proxy_pass\s+https?:\/\/([^;\s]+)/gi;
const UPSTREAM_SERVER_RE = /server\s+([^;\s]+)/gi;
const SERVER_NAME_RE = /server_name\s+([^;]+);/gi;
const LISTEN_RE = /listen\s+([^;]+);/gi;

function parseHostPort(raw: string): NginxUpstream | null {
	let value = raw.trim();
	// Strip URI path: host:port/path
	const pathIdx = value.search(/[/?]/);
	if (pathIdx !== -1) value = value.slice(0, pathIdx);
	// Strip brackets for IPv6
	value = value.replace(/^\[/, '').replace(/\]$/, '');
	// upstream name without port is not an address — skip bare identifiers without digits/colon
	if (!value) return null;

	// host:port
	const ipv4 = /^([^:]+):(\d+)$/.exec(value);
	if (ipv4) {
		const port = Number(ipv4[2]);
		if (!Number.isFinite(port)) return null;
		return { host: ipv4[1].toLowerCase(), port, raw: raw.trim() };
	}

	// bare hostname / IP — nginx defaults to 80
	if (/^[a-zA-Z0-9._-]+$/.test(value) || /^[\d.]+$/.test(value)) {
		return { host: value.toLowerCase(), port: 80, raw: raw.trim() };
	}

	return null;
}

function extractProxyPasses(block: string): NginxUpstream[] {
	const out: NginxUpstream[] = [];
	const seen = new Set<string>();
	for (const match of block.matchAll(PROXY_PASS_RE)) {
		const upstream = parseHostPort(match[1]);
		if (!upstream) continue;
		const key = `${upstream.host}:${upstream.port}`;
		if (seen.has(key)) continue;
		seen.add(key);
		out.push(upstream);
	}
	return out;
}

function extractUpstreamBlocks(text: string): NginxUpstream[] {
	const out: NginxUpstream[] = [];
	const seen = new Set<string>();
	const upstreamRe = /upstream\s+[^{]+\{([^}]+)\}/gi;
	for (const block of text.matchAll(upstreamRe)) {
		const body = block[1];
		for (const match of body.matchAll(UPSTREAM_SERVER_RE)) {
			const upstream = parseHostPort(match[1]);
			if (!upstream) continue;
			const key = `${upstream.host}:${upstream.port}`;
			if (seen.has(key)) continue;
			seen.add(key);
			out.push(upstream);
		}
	}
	return out;
}

function extractServerNames(block: string): string[] {
	const names: string[] = [];
	for (const match of block.matchAll(SERVER_NAME_RE)) {
		for (const part of match[1].split(/\s+/)) {
			const n = part.trim().toLowerCase();
			if (n && n !== '_' && n !== 'default_server') names.push(n);
		}
	}
	return [...new Set(names)];
}

function extractListen(block: string): string[] {
	const listens: string[] = [];
	for (const match of block.matchAll(LISTEN_RE)) {
		listens.push(match[1].trim());
	}
	return listens;
}

/**
 * Split nginx config into server { ... } blocks (brace-depth aware, naive).
 */
export function splitServerBlocks(config: string): string[] {
	const blocks: string[] = [];
	const re = /server\s*\{/gi;
	let match: RegExpExecArray | null;
	while ((match = re.exec(config)) !== null) {
		let depth = 1;
		let i = match.index + match[0].length;
		while (i < config.length && depth > 0) {
			const ch = config[i];
			if (ch === '{') depth++;
			else if (ch === '}') depth--;
			i++;
		}
		blocks.push(config.slice(match.index, i));
	}
	return blocks;
}

export function parseNginxConfig(config: string): {
	serverBlocks: NginxServerBlock[];
	allUpstreams: NginxUpstream[];
} {
	const globalUpstreams = extractUpstreamBlocks(config);
	const serverBlocks: NginxServerBlock[] = [];
	const allSeen = new Set(globalUpstreams.map((u) => `${u.host}:${u.port}`));
	const allUpstreams = [...globalUpstreams];

	for (const block of splitServerBlocks(config)) {
		const proxyPasses = extractProxyPasses(block);
		const blockUpstreams = extractUpstreamBlocks(block);
		const upstreams = [...blockUpstreams];
		for (const p of proxyPasses) {
			if (!upstreams.some((u) => u.host === p.host && u.port === p.port)) {
				upstreams.push(p);
			}
		}
		serverBlocks.push({
			serverNames: extractServerNames(block),
			listen: extractListen(block),
			upstreams,
			proxyPasses
		});
		for (const u of upstreams) {
			const key = `${u.host}:${u.port}`;
			if (!allSeen.has(key)) {
				allSeen.add(key);
				allUpstreams.push(u);
			}
		}
	}

	// Configs without server blocks still may have proxy_pass at top level (rare).
	if (serverBlocks.length === 0) {
		const proxyPasses = extractProxyPasses(config);
		if (proxyPasses.length || globalUpstreams.length) {
			serverBlocks.push({
				serverNames: [],
				listen: [],
				upstreams: [...globalUpstreams, ...proxyPasses],
				proxyPasses
			});
			for (const u of proxyPasses) {
				const key = `${u.host}:${u.port}`;
				if (!allSeen.has(key)) {
					allSeen.add(key);
					allUpstreams.push(u);
				}
			}
		}
	}

	return { serverBlocks, allUpstreams };
}

/** Hosts that resolve to the machine itself from nginx's perspective. */
export function isLocalishHost(host: string): boolean {
	const h = host.toLowerCase();
	return (
		h === 'localhost' ||
		h === '127.0.0.1' ||
		h === '::1' ||
		h === '0.0.0.0' ||
		h === '*'
	);
}

/** Docker bridge / typical private network addresses. */
export function isDockerBridgeHost(host: string): boolean {
	return /^172\.(1[6-9]|2\d|3[01])\./.test(host) || /^10\./.test(host);
}
