import { isDockerBridgeHost, isLocalishHost, parseNginxConfig } from './parse-nginx.ts';
import type {
	AppInfrastructure,
	DockerContainerSummary,
	InfrastructureRelationship,
	ListeningSocket,
	NginxUpstream,
	PublishedPort,
	RelationshipConfidence,
	RelationshipEvidence,
	RoutingHop
} from '$lib/infrastructure/types.ts';

export interface CorrelateInput {
	app: string;
	domains: string[];
	nginxConfig: string | null;
	containers: DockerContainerSummary[];
	listening: ListeningSocket[];
	/** When true, Docker Engine was reachable. */
	dockerAvailable: boolean;
	nginxAvailable: boolean;
	warnings: string[];
	now?: Date;
}

function portBindingMatches(
	published: PublishedPort,
	host: string,
	port: number
): { match: boolean; addressAligned: boolean } {
	if (published.hostPort !== port) return { match: false, addressAligned: false };
	const bind = (published.hostIp || '0.0.0.0').toLowerCase();
	const target = host.toLowerCase();

	if (bind === '0.0.0.0' || bind === '::' || bind === '') {
		// Bound on all interfaces — address is compatible with any upstream host.
		return { match: true, addressAligned: true };
	}
	if (isLocalishHost(target) && (bind === '127.0.0.1' || bind === '::1' || bind === 'localhost')) {
		return { match: true, addressAligned: true };
	}
	if (bind === target) return { match: true, addressAligned: true };
	if (isLocalishHost(target) && bind !== '127.0.0.1' && bind !== '::1') {
		// Upstream is localhost but publish is on a specific non-loopback IP — weaker.
		return { match: true, addressAligned: false };
	}
	return { match: false, addressAligned: false };
}

function containerMatchesUpstream(
	container: DockerContainerSummary,
	upstream: NginxUpstream
): {
	matched: boolean;
	via: 'publish' | 'container-ip' | null;
	published?: PublishedPort;
	addressAligned: boolean;
} {
	for (const pub of container.publishedPorts) {
		const { match, addressAligned } = portBindingMatches(pub, upstream.host, upstream.port);
		if (match) {
			return { matched: true, via: 'publish', published: pub, addressAligned };
		}
	}

	// Direct routing to container IP on a Docker network (no host publish).
	if (container.ips.includes(upstream.host) || container.ips.some((ip) => ip === upstream.host)) {
		// Without knowing container-internal listen port from nginx alone we only treat this as
		// a match when the upstream host equals a container IP (port may be container-local).
		return { matched: true, via: 'container-ip', addressAligned: true };
	}

	return { matched: false, via: null, addressAligned: false };
}

function classify(
	explicitProxy: boolean,
	uniqueMatch: boolean,
	addressAligned: boolean,
	via: 'publish' | 'container-ip' | null,
	listeningSupports: boolean
): RelationshipConfidence {
	if (!uniqueMatch) return 'unknown';
	if (explicitProxy && via === 'publish' && addressAligned && listeningSupports) {
		return 'confirmed';
	}
	if (explicitProxy && via === 'publish' && addressAligned) {
		return 'confirmed';
	}
	if (explicitProxy && via === 'container-ip' && addressAligned) {
		return 'confirmed';
	}
	if (explicitProxy && via === 'publish') {
		return 'likely';
	}
	if (via === 'publish' && uniqueMatch) {
		return 'likely';
	}
	return 'unknown';
}

function listeningSupportsUpstream(
	listening: ListeningSocket[],
	upstream: NginxUpstream
): boolean {
	const host = upstream.host.toLowerCase();
	return listening.some((sock) => {
		if (sock.port !== upstream.port) return false;
		const addr = sock.address.toLowerCase();
		if (addr === '0.0.0.0' || addr === '::' || addr === '*') return true;
		if (isLocalishHost(host) && (addr === '127.0.0.1' || addr === '::1')) return true;
		if (addr === host) return true;
		// docker-proxy / NAT: process name hint
		if (
			sock.process &&
			/docker/i.test(sock.process) &&
			(isLocalishHost(host) || addr === '0.0.0.0')
		) {
			return true;
		}
		return false;
	});
}

function buildRouting(
	app: string,
	domains: string[],
	upstream: NginxUpstream | null,
	container: DockerContainerSummary,
	published: PublishedPort | undefined,
	via: 'publish' | 'container-ip' | null
): RoutingHop[] {
	const hops: RoutingHop[] = [];
	const domain = domains[0];
	if (domain) {
		hops.push({ kind: 'domain', label: domain });
	}
	hops.push({ kind: 'nginx', label: 'Nginx', detail: `Dokku proxy for ${app}` });
	if (upstream) {
		hops.push({
			kind: 'upstream',
			label: `${upstream.host}:${upstream.port}`,
			detail: upstream.raw
		});
	}
	if (via === 'publish' && published) {
		hops.push({
			kind: 'docker-publish',
			label: `Docker published port`,
			detail: `${published.hostIp || '0.0.0.0'}:${published.hostPort} → ${published.containerPort}/${published.protocol}`
		});
	}
	if (via === 'container-ip') {
		hops.push({
			kind: 'host-port',
			label: 'Docker network',
			detail: `Container IP ${upstream?.host ?? ''}`
		});
	}
	hops.push({
		kind: 'container',
		label: container.name,
		detail: container.shortId
	});
	if (container.composeProject) {
		hops.push({
			kind: 'compose',
			label: container.composeProject,
			detail: container.composeService ?? undefined
		});
	}
	return hops;
}

function dokkuOwnedForApp(container: DockerContainerSummary, app: string): boolean {
	return container.dokkuManaged && container.dokkuApp === app;
}

/**
 * Correlate Dokku app networking with Docker containers.
 *
 * Rules:
 * - Port number alone is NEVER enough for `confirmed`.
 * - If multiple containers match the same upstream, do not pick one — record ambiguity.
 * - Dokku-managed containers for this app are noted but not treated as "external".
 */
export function correlateAppInfrastructure(input: CorrelateInput): AppInfrastructure {
	const now = (input.now ?? new Date()).toISOString();
	const warnings = [...input.warnings];
	const ambiguous: AppInfrastructure['ambiguous'] = [];
	const relationships: InfrastructureRelationship[] = [];

	const nginxParsed = input.nginxConfig ? parseNginxConfig(input.nginxConfig) : null;
	const upstreams: NginxUpstream[] = nginxParsed?.allUpstreams ?? [];

	// Map domain → upstreams from server blocks when possible.
	const domainUpstreams = new Map<string, NginxUpstream[]>();
	if (nginxParsed) {
		for (const block of nginxParsed.serverBlocks) {
			const ups = block.upstreams.length ? block.upstreams : block.proxyPasses;
			for (const name of block.serverNames) {
				domainUpstreams.set(name, ups);
			}
		}
	}

	const externalContainers = input.containers.filter((c) => !dokkuOwnedForApp(c, input.app));

	if (upstreams.length === 0 && input.nginxAvailable && input.nginxConfig === '') {
		warnings.push('Nginx config is empty for this app.');
	}

	const claimed = new Set<string>(); // container ids already related

	for (const upstream of upstreams) {
		const candidates: Array<{
			container: DockerContainerSummary;
			via: 'publish' | 'container-ip';
			published?: PublishedPort;
			addressAligned: boolean;
		}> = [];

		for (const container of externalContainers) {
			const result = containerMatchesUpstream(container, upstream);
			if (result.matched && result.via) {
				candidates.push({
					container,
					via: result.via,
					published: result.published,
					addressAligned: result.addressAligned
				});
			}
		}

		if (candidates.length === 0) {
			// Also check Dokku-owned containers — if the only match is dokku's own, skip external.
			continue;
		}

		if (candidates.length > 1) {
			ambiguous.push({
				reason: `Multiple containers publish or bind ${upstream.host}:${upstream.port}`,
				containerNames: candidates.map((c) => c.container.name),
				port: upstream.port
			});
			continue;
		}

		const only = candidates[0];
		if (claimed.has(only.container.id)) continue;
		claimed.add(only.container.id);

		const listenOk = listeningSupportsUpstream(input.listening, upstream);
		const confidence = classify(
			true,
			true,
			only.addressAligned,
			only.via,
			listenOk
		);

		const relatedDomains = input.domains.filter((d) => {
			const ups = domainUpstreams.get(d.toLowerCase());
			if (!ups || ups.length === 0) return input.domains.length === 1;
			return ups.some((u) => u.host === upstream.host && u.port === upstream.port);
		});

		const evidence: RelationshipEvidence[] = [
			{
				summary: `Nginx proxy_pass / upstream points to ${upstream.host}:${upstream.port}`,
				detail: upstream.raw
			}
		];
		if (only.via === 'publish' && only.published) {
			evidence.push({
				summary: `Container ${only.container.name} publishes host port ${only.published.hostPort}`,
				detail: `${only.published.hostIp || '0.0.0.0'}:${only.published.hostPort} → ${only.published.containerPort}`
			});
		}
		if (only.via === 'container-ip') {
			evidence.push({
				summary: `Upstream address matches container network IP`,
				detail: only.container.ips.join(', ')
			});
		}
		if (listenOk) {
			evidence.push({
				summary: `Host has a listening socket on port ${upstream.port}`
			});
		} else if (only.via === 'publish') {
			evidence.push({
				summary:
					'No matching host listening socket found (Docker may publish via NAT without a visible process)'
			});
		}
		if (only.container.composeProject) {
			evidence.push({
				summary: `Compose project label: ${only.container.composeProject}`,
				detail: only.container.composeService
					? `service ${only.container.composeService}`
					: undefined
			});
		}
		if (isDockerBridgeHost(upstream.host)) {
			evidence.push({ summary: 'Upstream uses a Docker bridge / private network address' });
		}
		if (isLocalishHost(upstream.host)) {
			evidence.push({ summary: 'Upstream targets localhost / loopback' });
		}

		relationships.push({
			id: `${input.app}:${only.container.shortId}:${upstream.port}`,
			sourceApp: input.app,
			targetContainerId: only.container.id,
			targetContainerName: only.container.name,
			targetComposeProject: only.container.composeProject,
			targetComposeService: only.container.composeService,
			relationshipType: only.container.composeProject ? 'compose-project' : 'proxy-upstream',
			confidence,
			evidence,
			routing: buildRouting(
				input.app,
				relatedDomains.length ? relatedDomains : input.domains,
				upstream,
				only.container,
				only.published,
				only.via
			),
			publishedPorts: only.container.publishedPorts,
			containerStatus: only.container.status,
			containerState: only.container.state,
			discoveredAt: now
		});
	}

	// Compose-project name match with app name (weak — likely only, never confirmed alone).
	const appSlug = input.app.toLowerCase().replace(/[^a-z0-9]/g, '');
	for (const container of externalContainers) {
		if (claimed.has(container.id)) continue;
		const project = container.composeProject?.toLowerCase().replace(/[^a-z0-9]/g, '') ?? '';
		if (!project || !appSlug) continue;
		if (project !== appSlug && !project.includes(appSlug) && !appSlug.includes(project)) {
			continue;
		}
		// Only emit if we also have some networking hint OR exact project==app.
		const exact = project === appSlug;
		if (!exact && upstreams.length === 0) continue;

		claimed.add(container.id);
		const evidence: RelationshipEvidence[] = [
			{
				summary: exact
					? `Compose project name matches Dokku app name "${input.app}"`
					: `Compose project "${container.composeProject}" is similar to app "${input.app}"`
			}
		];
		if (upstreams.length === 0) {
			evidence.push({
				summary: 'No nginx upstream evidence — name similarity only'
			});
		}

		relationships.push({
			id: `${input.app}:${container.shortId}:compose-name`,
			sourceApp: input.app,
			targetContainerId: container.id,
			targetContainerName: container.name,
			targetComposeProject: container.composeProject,
			targetComposeService: container.composeService,
			relationshipType: 'compose-project',
			confidence: 'likely',
			evidence,
			routing: buildRouting(input.app, input.domains, null, container, undefined, null),
			publishedPorts: container.publishedPorts,
			containerStatus: container.status,
			containerState: container.state,
			discoveredAt: now
		});
	}

	const externalStatus = deriveExternalStatus(relationships);

	return {
		app: input.app,
		discoveredAt: now,
		externalStatus,
		relationships: relationships.sort((a, b) => {
			const order = { confirmed: 0, likely: 1, unknown: 2 };
			return order[a.confidence] - order[b.confidence];
		}),
		ambiguous,
		warnings,
		dockerAvailable: input.dockerAvailable,
		nginxAvailable: input.nginxAvailable
	};
}

function deriveExternalStatus(
	relationships: InfrastructureRelationship[]
): AppInfrastructure['externalStatus'] {
	if (relationships.length === 0) return 'none';
	const states = relationships.map((r) => r.containerState);
	const running = states.filter((s) => s === 'running').length;
	const stopped = states.filter((s) => s === 'exited' || s === 'dead' || s === 'created').length;
	if (running === states.length) return 'running';
	if (stopped === states.length) return 'stopped';
	if (running > 0) return 'partial';
	return 'unknown';
}
