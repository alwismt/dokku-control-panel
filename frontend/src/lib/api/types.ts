import type { Settled } from './client.ts';

export interface Application {
	name: string;
	report?: {
		restoreOnBoot: boolean;
		restartPolicy: string | null;
		processCount: number | null;
	} | null;
	domainsReport?: { appEnabled: boolean; globalEnabled: boolean; globalDomains: string[] } | null;
	ssl?: SslInfo | null;
	status: string;
	deployed: boolean;
	running: boolean;
	domains: string[];
	processes: Array<{ type: string; quantity: number }>;
	sslEnabled: boolean | null;
	metadata: {
		displayName: string | null;
		description: string | null;
		notes: string | null;
		tags: string[];
	} | null;
}
export interface ServiceInfo {
	details?: Record<string, string>;
	plugin: string;
	name: string;
	status: string | null;
	version: string | null;
	links: string[];
}
export interface ServiceListItem extends ServiceInfo {
	kind?: 'dokku' | 'host';
	cluster?: string;
	hostId?: string;
	port?: number | null;
}
export interface ActivityEntry {
	id: string;
	action: string;
	resourceType: string;
	resourceName: string | null;
	userId: string | null;
	userEmail: string | null;
	result: string;
	message: string | null;
	metadata: unknown;
	createdAt: string;
}
export interface ServerOption {
	id: string;
	name: string;
	host: string | null;
	kind: 'local' | 'ssh';
}
export interface ManagedServer {
	id: string;
	name: string;
	host: string;
	port: number;
	username: string;
	authType: 'password' | 'privateKey';
	dokkuBin: string;
	createdAt: string;
	updatedAt: string;
}
export type ExecutorMode = 'fixtures' | 'socket' | 'local' | 'ssh';
export interface SystemMetrics {
	hostname: string;
	platform: string;
	release: string;
	collectedAt: string;
	uptimeSeconds: number;
	cpu: { cores: number; usagePercent: number; model: string };
	memory: { usedPercent: number; usedBytes: number; totalBytes: number; availableBytes: number };
	disks: Array<{
		mount: string;
		usedPercent: number;
		usedBytes: number;
		totalBytes: number;
		filesystem: string;
	}>;
	loadAverage: number[];
}
export interface LayoutResponse {
	user: { id: string; name: string; email: string; role: string };

	activeServer: ServerOption;
	servers: ServerOption[];
}
export interface ServersResponse {
	managedServers: ManagedServer[];
	activeServerId: string;
	executorMode: ExecutorMode;
	isRemote: boolean;
}
export interface OperationJobSnapshot {
	id: string;
	serverId: string;
	kind: 'app.create' | 'app.destroy' | 'service.provision' | 'service.destroy' | 'plugin.install';
	plugin: string | null;
	resourceName: string;
	status: 'queued' | 'running' | 'success' | 'error';
	phase: string;
	logs: string;
	error: string | null;
	redirectTo: string;
	createdAt: string;
	updatedAt: string;
	finishedAt: string | null;
	successMessage: string;
	live: boolean;
}

/** Legacy host-service view retained by the existing UI; Go currently returns host: null. */
export interface HostServiceView {
	id: string;
	name: string;
	plugin: string;
	version: string;
	cluster: string;
	port: number | null;
	status: 'running' | 'stopped' | 'unknown';
	rawStatus: string | null;
	dataDirectory: string | null;
	serviceName: string;
	owner: string | null;
	logFile: string | null;
	canManage: boolean;
	memoryBytes: number | null;
	cpuUsageNSec: number | null;
	uptimeSeconds: number | null;
	clientVersion: string | null;
}
export interface ServiceDetailResponse {
	plugin: string;
	name: string;
	isHost: boolean;
	service: ServiceInfo | null;
	host: HostServiceView | null;
	loadError: string | null;
	pluginMissing: boolean;
}

export interface ServerStatus {
	connected: boolean | null;
	sshCommandMode: 'shell' | 'dokku' | null;
	sshResponseMs: number | null;
	sshCheckedAt: string | null;
	sshSessions: { limit: number; active: number; waiting: number; lastQueueWaitMs: number } | null;
	fixtures: boolean;
	dokkuVersion: string | null;
	error: string | null;
	capabilities: Record<string, boolean>;
	plugins: Array<{ name: string; version: string; enabled: boolean; description: string }>;
}

export interface EnvVar {
	name: string;
	masked: true;
	maskedValue: string;
}
export interface SslInfo {
	enabled: boolean | null;
	hostnames: string[];
	expiresAt: string | null;
	startsAt: string | null;
	issuer: string | null;
	subject: string | null;
	verified: string | null;
}
export interface AppOverviewResponse {
	deployments: Settled<
		Array<{
			id: string;
			status: string;
			commitMessage: string | null;
			commitSha: string | null;
			startedAt: string;
			triggeredBy: string | null;
		}>
	>;
	activity: Settled<ActivityEntry[]>;
	linked: Settled<ServiceInfo[]>;
	infrastructure: Settled<import('#lib/infrastructure/types.ts').AppInfrastructure>;
}
