import type { ServicePluginName } from './validation.ts';

export type { ServicePluginName };

export type AppStatus = 'running' | 'stopped' | 'not-deployed' | 'unknown';

/** One process type of an app (`web`, `worker`, ...). */
export interface ProcessInfo {
	type: string;
	/** Desired instance count (from `ps:scale`). */
	quantity: number;
}

export interface ProcessReport {
	deployed: boolean;
	running: boolean;
	restoreOnBoot: boolean;
	restartPolicy: string | null;
	/** Number of running processes reported by Dokku, if available. */
	processCount: number | null;
	processes: ProcessInfo[];
}

export interface Application {
	name: string;
	status: AppStatus;
	deployed: boolean;
	running: boolean;
	domains: string[];
	processes: ProcessInfo[];
	sslEnabled: boolean | null;
	/** UI-only metadata from our own database. */
	metadata: ApplicationMetadataRecord | null;
}

export interface ApplicationMetadataRecord {
	displayName: string | null;
	description: string | null;
	notes: string | null;
	tags: string[];
}

export interface Domain {
	name: string;
	wildcard: boolean;
}

export interface DomainsReport {
	appEnabled: boolean;
	domains: Domain[];
	globalEnabled: boolean;
	globalDomains: string[];
}

/**
 * An environment variable as returned to the UI. The real value is NEVER included in list
 * results; use the explicit reveal operation in `dokku/config.ts` (admin only, audited).
 */
export interface EnvVar {
	name: string;
	masked: true;
	/** Fixed-width mask, deliberately unrelated to the real value length. */
	maskedValue: string;
}

export interface RevealedEnvVar {
	name: string;
	value: string;
}

export interface PluginInfo {
	name: string;
	version: string;
	enabled: boolean;
	description: string;
}

export interface Capabilities {
	letsencrypt: boolean;
	postgres: boolean;
	redis: boolean;
	mysql: boolean;
	mariadb: boolean;
}

export interface ServerInfo {
	dokkuVersion: string;
	plugins: PluginInfo[];
	capabilities: Capabilities;
	/** True when running against in-memory fixtures (development only). */
	fixtures: boolean;
}

export interface Service {
	plugin: ServicePluginName;
	name: string;
}

export interface ServiceInfo extends Service {
	status: string | null;
	version: string | null;
	/** Apps this service is linked to. */
	links: string[];
	/** Remaining `info` fields with credentials masked. */
	details: Record<string, string>;
}

export interface SslInfo {
	enabled: boolean;
	hostnames: string[];
	expiresAt: string | null;
	startsAt: string | null;
	issuer: string | null;
	subject: string | null;
	verified: string | null;
}

export interface LetsEncryptEntry {
	app: string;
	expiresAt: string | null;
	timeBeforeExpiry: string | null;
	timeBeforeRenewal: string | null;
}

export interface LogLine {
	stream: 'stdout' | 'stderr';
	text: string;
}

export type DokkuErrorCode =
	| 'VALIDATION'
	| 'NOT_FOUND'
	| 'ALREADY_EXISTS'
	| 'FAILED'
	| 'TIMEOUT'
	| 'PLUGIN_MISSING'
	| 'OPERATION_NOT_ALLOWED'
	| 'EXECUTOR_UNAVAILABLE'
	| 'FIXTURES_DISABLED'
	| 'LIMIT_EXCEEDED';

/** Error with a code suitable for mapping to HTTP statuses. Messages never contain secrets. */
export class DokkuError extends Error {
	readonly code: DokkuErrorCode;
	constructor(code: DokkuErrorCode, message: string, options?: { cause?: unknown }) {
		super(message, options);
		this.name = 'DokkuError';
		this.code = code;
	}
}

export function httpStatusForDokkuError(error: DokkuError): number {
	switch (error.code) {
		case 'VALIDATION':
			return 400;
		case 'NOT_FOUND':
			return 404;
		case 'ALREADY_EXISTS':
			return 409;
		case 'PLUGIN_MISSING':
			return 409;
		case 'OPERATION_NOT_ALLOWED':
			return 403;
		case 'LIMIT_EXCEEDED':
			return 429;
		case 'TIMEOUT':
			return 504;
		case 'EXECUTOR_UNAVAILABLE':
			return 503;
		default:
			return 502;
	}
}
