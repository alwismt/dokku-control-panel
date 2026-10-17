/** Confidence that a discovered relationship is real. */
export type RelationshipConfidence = 'confirmed' | 'likely' | 'unknown';

export type RelationshipType =
	| 'proxy-upstream'
	| 'docker-publish'
	| 'compose-project'
	| 'dokku-container'
	| 'host-port';

export interface PublishedPort {
	/** Host IP the port is bound on (`0.0.0.0`, `127.0.0.1`, …). Empty = all interfaces. */
	hostIp: string;
	hostPort: number;
	containerPort: number;
	protocol: 'tcp' | 'udp' | string;
}

export interface DockerContainerSummary {
	id: string;
	/** Short ID (12 chars). */
	shortId: string;
	name: string;
	image: string;
	status: string;
	state: 'running' | 'exited' | 'created' | 'paused' | 'restarting' | 'dead' | 'unknown';
	publishedPorts: PublishedPort[];
	labels: Record<string, string>;
	composeProject: string | null;
	composeService: string | null;
	networks: string[];
	ips: string[];
	/** True when labels indicate a Dokku-managed container. */
	dokkuManaged: boolean;
	dokkuApp: string | null;
}

export interface ListeningSocket {
	address: string;
	port: number;
	process: string | null;
	pid: number | null;
}

export interface NginxUpstream {
	/** Host from proxy_pass / upstream (e.g. `127.0.0.1`, `172.17.0.2`). */
	host: string;
	port: number;
	/** Raw upstream URL fragment for evidence. */
	raw: string;
}

export interface NginxServerBlock {
	serverNames: string[];
	listen: string[];
	upstreams: NginxUpstream[];
	proxyPasses: NginxUpstream[];
}

export interface RoutingHop {
	kind:
		| 'domain'
		| 'nginx'
		| 'upstream'
		| 'host-port'
		| 'docker-publish'
		| 'container'
		| 'compose';
	label: string;
	detail?: string;
}

export interface RelationshipEvidence {
	/** Short human-readable fact. */
	summary: string;
	/** Optional raw snippet (sanitized). */
	detail?: string;
}

export interface InfrastructureRelationship {
	id: string;
	sourceApp: string;
	targetContainerId: string;
	targetContainerName: string;
	targetComposeProject: string | null;
	targetComposeService: string | null;
	relationshipType: RelationshipType;
	confidence: RelationshipConfidence;
	evidence: RelationshipEvidence[];
	routing: RoutingHop[];
	publishedPorts: PublishedPort[];
	containerStatus: string;
	containerState: DockerContainerSummary['state'];
	discoveredAt: string;
}

export interface AppInfrastructure {
	app: string;
	discoveredAt: string;
	/** Independent of Dokku deployment status. */
	externalStatus: 'running' | 'stopped' | 'partial' | 'none' | 'unknown';
	relationships: InfrastructureRelationship[];
	/** Ambiguous candidates that were NOT claimed as relationships. */
	ambiguous: Array<{
		reason: string;
		containerNames: string[];
		port: number;
	}>;
	warnings: string[];
	dockerAvailable: boolean;
	nginxAvailable: boolean;
}

export interface HostInfrastructureSnapshot {
	serverId: string;
	discoveredAt: string;
	dockerAvailable: boolean;
	dockerVersion: string | null;
	dockerError: string | null;
	ssAvailable: boolean;
	ssError: string | null;
	containers: DockerContainerSummary[];
	listening: ListeningSocket[];
}
