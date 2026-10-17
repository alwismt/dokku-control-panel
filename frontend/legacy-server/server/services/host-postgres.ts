import { execFile } from 'node:child_process';
import { DokkuError } from '$lib/server/dokku/types.ts';
import type { LogLine } from '$lib/server/dokku/types.ts';
import { logLinesSchema } from '$lib/server/dokku/validation.ts';
import type { ExecResult } from '$lib/server/executor/types.ts';
import { shellEscape, sshExec, type SshConnection } from '$lib/server/executor/ssh-runner.ts';
import { getActiveServerId, isLocalServerId } from '$lib/server/servers/context.ts';
import { redactSecretsInText } from '$lib/server/security/redact.ts';
import { type Actor, withActivity } from './activity.ts';
import { getServerRow, sshTargetFromRow } from './servers.ts';

/**
 * Detect and manage host-installed PostgreSQL (Debian/Ubuntu packages via pg_lsclusters /
 * systemd). No database credentials, SQL, or configuration changes.
 *
 * Remote hosts: fixed probe script over SSH (`sshExec`).
 * Local server: same script via `/bin/sh -c` (`execFile`, shell: false).
 */

export const HOST_POSTGRES_PLUGIN = 'host-postgres' as const;

/** Strict identifiers used in systemd unit names: `postgresql@<version>-<cluster>.service`. */
const VERSION_RE = /^\d+(?:\.\d+)?$/;
const CLUSTER_RE = /^[a-zA-Z0-9][a-zA-Z0-9_-]{0,31}$/;

export type HostPostgresStatus = 'running' | 'stopped' | 'unknown';

export interface HostPostgresCluster {
	/** URL-safe id: `{versionWithDotsAsUnderscores}-{cluster}` e.g. `16-main`. */
	id: string;
	version: string;
	cluster: string;
	port: number | null;
	status: HostPostgresStatus;
	/** Raw status from pg_lsclusters when available (online, down, …). */
	rawStatus: string | null;
	dataDirectory: string | null;
	serviceName: string;
	owner: string | null;
	logFile: string | null;
	canManage: boolean;
	memoryBytes: number | null;
	cpuUsageNSec: number | null;
	activeEnterTimestamp: string | null;
	uptimeSeconds: number | null;
	installationType: 'host';
	/** Client hint from `psql --version` (not the running server version). */
	clientVersion: string | null;
}

export const MARK = {
	canManage: '@@CAN_MANAGE@@',
	pgLsclustersBin: '@@PG_LSCLUSTERS_BIN@@',
	pgLsclusters: '@@PG_LSCLUSTERS@@',
	units: '@@UNITS@@',
	psqlBin: '@@PSQL_BIN@@',
	psqlVersion: '@@PSQL_VERSION@@',
	clusterDetails: '@@CLUSTER_DETAILS@@'
} as const;

const MARKERS = new Set<string>(Object.values(MARK));

/**
 * Fixed allowlisted discovery script. Never interpolate request data.
 * Uses `;` separators so a missing binary does not abort the rest of the probe.
 */
/**
 * Fixed allowlisted discovery script body (passed to `/bin/sh -c`).
 * Cluster detail loop is newline-separated so `while read` works correctly.
 */
export const DISCOVERY_SCRIPT = [
	`echo ${MARK.canManage}`,
	'sudo -n systemctl --version >/dev/null 2>&1 && echo yes || echo no',
	`echo ${MARK.pgLsclustersBin}`,
	'command -v pg_lsclusters 2>/dev/null || true',
	`echo ${MARK.pgLsclusters}`,
	'pg_lsclusters --no-header 2>/dev/null || true',
	`echo ${MARK.units}`,
	"systemctl list-units --all --type=service --no-pager --no-legend 'postgresql*' 2>/dev/null || true",
	`echo ${MARK.psqlBin}`,
	'command -v psql 2>/dev/null || true',
	`echo ${MARK.psqlVersion}`,
	'psql --version 2>/dev/null || true',
	`echo ${MARK.clusterDetails}`,
	[
		'if command -v pg_lsclusters >/dev/null 2>&1; then',
		'pg_lsclusters --no-header 2>/dev/null | while IFS= read -r line; do',
		'[ -z "$line" ] && continue',
		'set -- $line',
		'ver=$1; cluster=$2; port=$3; st=$4; owner=$5; datadir=$6; logfile=$7',
		'[ -z "$ver" ] || [ -z "$cluster" ] && continue',
		'unit="postgresql@${ver}-${cluster}.service"',
		'show=$(systemctl show "$unit" -p ActiveState,SubState,ActiveEnterTimestamp,MemoryCurrent,CPUUsageNSec,MainPID --no-pager 2>/dev/null | tr "\\n" ";" || true)',
		'printf "ROW\\t%s\\t%s\\t%s\\t%s\\t%s\\t%s\\t%s\\t%s\\t%s\\n" "$ver" "$cluster" "$port" "$st" "$owner" "$datadir" "$logfile" "$unit" "$show"',
		'done',
		'fi'
	].join('\n')
].join('\n');

/** Full remote command for SSH (`sshExec`). */
export const DISCOVERY_COMMAND = `/bin/sh -c ${JSON.stringify(DISCOVERY_SCRIPT)}`;

const MAX_LOG_LINE = 8192;

export function encodeClusterId(version: string, cluster: string): string {
	return `${version.replace(/\./g, '_')}-${cluster}`;
}

export function parseClusterId(id: string): { version: string; cluster: string } | null {
	const match = /^(\d+(?:_\d+)?)-(.+)$/.exec(id);
	if (!match) return null;
	const version = match[1]!.replace(/_/g, '.');
	const cluster = match[2]!;
	if (!VERSION_RE.test(version) || !CLUSTER_RE.test(cluster)) return null;
	return { version, cluster };
}

export function assertClusterIds(version: string, cluster: string): void {
	if (!VERSION_RE.test(version) || !CLUSTER_RE.test(cluster)) {
		throw new DokkuError('VALIDATION', 'Invalid PostgreSQL cluster identifier');
	}
}

export function serviceUnitName(version: string, cluster: string): string {
	assertClusterIds(version, cluster);
	return `postgresql@${version}-${cluster}.service`;
}

/** Split probe stdout into marker → body map (same pattern as remote-monitoring). */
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

function parseSystemctlShow(raw: string): {
	activeState: string | null;
	memoryBytes: number | null;
	cpuUsageNSec: number | null;
	activeEnterTimestamp: string | null;
} {
	const fields: Record<string, string> = {};
	for (const part of raw.split(';')) {
		const eq = part.indexOf('=');
		if (eq === -1) continue;
		fields[part.slice(0, eq).trim()] = part.slice(eq + 1).trim();
	}
	const memRaw = fields.MemoryCurrent;
	const mem =
		memRaw && memRaw !== '[not set]' && /^\d+$/.test(memRaw) ? Number.parseInt(memRaw, 10) : null;
	const cpuRaw = fields.CPUUsageNSec;
	const cpu =
		cpuRaw && cpuRaw !== '[not set]' && /^\d+$/.test(cpuRaw) ? Number.parseInt(cpuRaw, 10) : null;
	const ts = fields.ActiveEnterTimestamp;
	const activeEnterTimestamp =
		ts && ts !== 'n/a' && !/^n\/a$/i.test(ts) && ts.trim() !== '' ? ts : null;

	return {
		activeState: fields.ActiveState ?? null,
		memoryBytes: Number.isFinite(mem) ? mem : null,
		cpuUsageNSec: Number.isFinite(cpu) ? cpu : null,
		activeEnterTimestamp
	};
}

function mapStatus(raw: string | null, activeState: string | null): HostPostgresStatus {
	const r = (raw ?? '').toLowerCase();
	if (r === 'online' || activeState === 'active') return 'running';
	if (r === 'down' || activeState === 'inactive' || activeState === 'failed') return 'stopped';
	if (activeState === 'activating' || activeState === 'deactivating') return 'unknown';
	if (r) return r.includes('online') ? 'running' : 'stopped';
	if (activeState) return activeState === 'active' ? 'running' : 'stopped';
	return 'unknown';
}

function uptimeFromTimestamp(ts: string | null, now = Date.now()): number | null {
	if (!ts) return null;
	// systemd: "Wed 2024-01-15 12:34:56 UTC" or similar
	const parsed = Date.parse(ts.replace(/^[A-Za-z]{3}\s+/, ''));
	if (!Number.isFinite(parsed)) return null;
	const seconds = Math.floor((now - parsed) / 1000);
	return seconds >= 0 ? seconds : null;
}

function parseClientVersion(text: string): string | null {
	const m = /(?:PostgreSQL\)?\s+|psql\s+\(PostgreSQL\)\s+)(\d+(?:\.\d+)*)/i.exec(text.trim());
	return m?.[1] ?? (text.trim() || null);
}

/** Parse a `postgresql@16-main.service` (or `postgresql.service`) unit line into version/cluster. */
function parseUnitName(unit: string): { version: string; cluster: string } | null {
	const templated = /^postgresql@(\d+(?:\.\d+)?)-([a-zA-Z0-9][a-zA-Z0-9_-]{0,31})\.service$/.exec(
		unit
	);
	if (templated) return { version: templated[1]!, cluster: templated[2]! };
	return null;
}

/**
 * Parse discovery probe stdout into clusters. Tolerates missing sections / partial failures.
 */
export function parseDiscoveryProbe(stdout: string, now = Date.now()): HostPostgresCluster[] {
	const sections = splitProbeSections(stdout);
	const canManage = (sections.get(MARK.canManage) ?? '').trim().toLowerCase() === 'yes';
	const clientVersion = parseClientVersion(sections.get(MARK.psqlVersion) ?? '');
	const byId = new Map<string, HostPostgresCluster>();

	const details = sections.get(MARK.clusterDetails) ?? '';
	for (const line of details.split('\n')) {
		if (!line.startsWith('ROW\t')) continue;
		const parts = line.split('\t');
		// ROW ver cluster port status owner datadir logfile unit show…
		if (parts.length < 9) continue;
		const version = parts[1]!;
		const cluster = parts[2]!;
		if (!VERSION_RE.test(version) || !CLUSTER_RE.test(cluster)) continue;
		const portRaw = parts[3]!;
		const port = /^\d+$/.test(portRaw) ? Number.parseInt(portRaw, 10) : null;
		const rawStatus = parts[4] || null;
		const owner = parts[5] || null;
		const dataDirectory = parts[6] || null;
		const logFile = parts[7] || null;
		const serviceName = parts[8] || serviceUnitName(version, cluster);
		const show = parseSystemctlShow(parts.slice(9).join('\t'));
		const status = mapStatus(rawStatus, show.activeState);
		const id = encodeClusterId(version, cluster);
		byId.set(id, {
			id,
			version,
			cluster,
			port,
			status,
			rawStatus,
			dataDirectory,
			serviceName,
			owner,
			logFile,
			canManage,
			memoryBytes: show.memoryBytes,
			cpuUsageNSec: show.cpuUsageNSec,
			activeEnterTimestamp: show.activeEnterTimestamp,
			uptimeSeconds: status === 'running' ? uptimeFromTimestamp(show.activeEnterTimestamp, now) : null,
			installationType: 'host',
			clientVersion
		});
	}

	// Fallback: synthesize from systemctl unit list when pg_lsclusters produced nothing
	if (byId.size === 0) {
		const units = sections.get(MARK.units) ?? '';
		for (const line of units.split('\n')) {
			const token = line.trim().split(/\s+/)[0] ?? '';
			const unitMatch =
				/^(postgresql@\d+(?:\.\d+)?-[a-zA-Z0-9][a-zA-Z0-9_-]{0,31}\.service)/.exec(token);
			const unit = unitMatch?.[1];
			if (!unit) continue;
			const ids = parseUnitName(unit);
			if (!ids) continue;
			const id = encodeClusterId(ids.version, ids.cluster);
			if (byId.has(id)) continue;
			// list-units columns: UNIT LOAD ACTIVE SUB DESCRIPTION
			const cols = line.trim().split(/\s+/);
			const activeCol = cols[2] ?? '';
			const status: HostPostgresStatus =
				activeCol === 'active'
					? 'running'
					: activeCol === 'inactive' || activeCol === 'failed'
						? 'stopped'
						: 'unknown';
			byId.set(id, {
				id,
				version: ids.version,
				cluster: ids.cluster,
				port: null,
				status,
				rawStatus: activeCol || null,
				dataDirectory: null,
				serviceName: unit,
				owner: null,
				logFile: null,
				canManage,
				memoryBytes: null,
				cpuUsageNSec: null,
				activeEnterTimestamp: null,
				uptimeSeconds: null,
				installationType: 'host',
				clientVersion
			});
		}
	}

	return [...byId.values()].sort((a, b) => a.id.localeCompare(b.id));
}

async function localExec(command: string, timeoutMs: number, maxBuffer: number): Promise<ExecResult> {
	const started = Date.now();
	return new Promise((resolve) => {
		execFile(
			'/bin/sh',
			['-c', command],
			{
				shell: false,
				timeout: timeoutMs,
				maxBuffer,
				encoding: 'utf8',
				windowsHide: true,
				env: {
					PATH: '/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin',
					LANG: 'C.UTF-8',
					LC_ALL: 'C.UTF-8',
					HOME: process.env.HOME ?? '/'
				}
			},
			(error, stdout, stderr) => {
				const timedOut = Boolean(error && (error as NodeJS.ErrnoException).code === 'ETIMEDOUT');
				const code =
					error && 'code' in error && typeof (error as { code?: unknown }).code === 'number'
						? ((error as { code: number }).code ?? 1)
						: error
							? 1
							: 0;
				resolve({
					ok: !error && !timedOut,
					exitCode: timedOut ? null : code,
					stdout: typeof stdout === 'string' ? stdout : '',
					stderr: typeof stderr === 'string' ? stderr : error ? String(error.message) : '',
					timedOut,
					truncated: false,
					durationMs: Date.now() - started
				});
			}
		);
	});
}

async function resolveConnection(): Promise<{ kind: 'local' } | { kind: 'ssh'; target: SshConnection }> {
	const serverId = getActiveServerId();
	if (isLocalServerId(serverId)) return { kind: 'local' };
	const row = await getServerRow(serverId);
	if (!row) throw new DokkuError('NOT_FOUND', `Unknown server "${serverId}"`);
	return { kind: 'ssh', target: sshTargetFromRow(row) };
}

/**
 * Run a shell command on the active host.
 * - Local: `execFile('/bin/sh', ['-c', script], { shell: false })`
 * - Remote: `sshExec` with `/bin/sh -c <json-escaped script>` (or a pre-wrapped command)
 */
async function runHostCommand(
	scriptOrCommand: string,
	options: { timeoutMs?: number; maxBuffer?: number; prewrapped?: boolean } = {}
): Promise<ExecResult> {
	const timeoutMs = options.timeoutMs ?? 25_000;
	const maxBuffer = options.maxBuffer ?? 512 * 1024;
	const conn = await resolveConnection();
	if (conn.kind === 'local') {
		// If caller passed a full `/bin/sh -c "…"` command, unwrap to the script body.
		const script = options.prewrapped
			? unwrapShC(scriptOrCommand)
			: scriptOrCommand;
		return localExec(script, timeoutMs, maxBuffer);
	}
	const remote = options.prewrapped
		? scriptOrCommand
		: `/bin/sh -c ${JSON.stringify(scriptOrCommand)}`;
	return sshExec(conn.target, remote, { timeoutMs, maxBuffer });
}

/** Extract script from `/bin/sh -c ${JSON.stringify(script)}`. */
function unwrapShC(command: string): string {
	const prefix = '/bin/sh -c ';
	if (!command.startsWith(prefix)) return command;
	const rest = command.slice(prefix.length);
	try {
		return JSON.parse(rest) as string;
	} catch {
		return command;
	}
}

function throwIfUnavailable(result: ExecResult, label: string): void {
	if (result.timedOut) {
		throw new DokkuError('TIMEOUT', `${label} timed out`);
	}
	if (/SSH connection failed/i.test(result.stderr)) {
		throw new DokkuError('EXECUTOR_UNAVAILABLE', result.stderr.slice(0, 300));
	}
}

/** Discover host PostgreSQL clusters on the active server. Returns [] when none found. */
export async function listHostPostgres(_actor?: Actor): Promise<HostPostgresCluster[]> {
	const result = await runHostCommand(DISCOVERY_COMMAND, {
		timeoutMs: 25_000,
		maxBuffer: 512 * 1024,
		prewrapped: true
	});
	throwIfUnavailable(result, 'PostgreSQL discovery');
	// Empty stdout with connection failure already handled; empty probe → no install
	if (!result.stdout.trim()) {
		if (!result.ok && result.stderr.trim()) {
			throw new DokkuError('FAILED', (result.stderr || 'Host PostgreSQL probe failed').slice(0, 300));
		}
		return [];
	}
	return parseDiscoveryProbe(result.stdout);
}

export async function getHostPostgres(id: string, actor?: Actor): Promise<HostPostgresCluster> {
	if (!parseClusterId(id)) {
		throw new DokkuError('VALIDATION', 'Invalid host PostgreSQL service id');
	}
	const clusters = await listHostPostgres(actor);
	const found = clusters.find((c) => c.id === id);
	if (!found) throw new DokkuError('NOT_FOUND', `Host PostgreSQL “${id}” was not found`);
	return found;
}

type ManageAction = 'start' | 'stop' | 'restart';

function buildManageCommand(action: ManageAction, version: string, cluster: string): string {
	assertClusterIds(version, cluster);
	const unit = serviceUnitName(version, cluster);
	// sudo -n: never prompt; fail if passwordless sudo is unavailable
	return `sudo -n systemctl ${action} ${shellEscape(unit)}`;
}

async function manageCluster(action: ManageAction, id: string, actor: Actor): Promise<void> {
	const parsed = parseClusterId(id);
	if (!parsed) throw new DokkuError('VALIDATION', 'Invalid host PostgreSQL service id');
	const { version, cluster } = parsed;

	return withActivity(
		{
			action: `host-postgres.${action}`,
			resourceType: 'service',
			resourceName: id,
			actor,
			metadata: { version, cluster, unit: serviceUnitName(version, cluster) }
		},
		async () => {
			const result = await runHostCommand(buildManageCommand(action, version, cluster), {
				timeoutMs: 60_000,
				maxBuffer: 64 * 1024
			});
			throwIfUnavailable(result, `systemctl ${action}`);
			if (!result.ok) {
				const detail = (result.stderr || result.stdout || `systemctl ${action} failed`).slice(0, 300);
				if (/password is required|a password is required|sudo:.*not allowed/i.test(detail)) {
					throw new DokkuError(
						'OPERATION_NOT_ALLOWED',
						'Service management requires passwordless sudo for systemctl'
					);
				}
				throw new DokkuError('FAILED', detail);
			}
		}
	);
}

export const startHostPostgres = (id: string, actor: Actor) => manageCluster('start', id, actor);
export const stopHostPostgres = (id: string, actor: Actor) => manageCluster('stop', id, actor);
export const restartHostPostgres = (id: string, actor: Actor) => manageCluster('restart', id, actor);

function buildLogsCommand(version: string, cluster: string, lines: number): string {
	assertClusterIds(version, cluster);
	const unit = shellEscape(serviceUnitName(version, cluster));
	const n = String(lines);
	// Prefer unprivileged journalctl; fall back to sudo -n
	return (
		`journalctl -u ${unit} -n ${n} --no-pager -o short-iso 2>/dev/null` +
		` || sudo -n journalctl -u ${unit} -n ${n} --no-pager -o short-iso`
	);
}

/** Bounded journalctl snapshot for a host PostgreSQL unit. */
export async function getHostPostgresLogs(
	id: string,
	lines: number,
	_actor?: Actor
): Promise<LogLine[]> {
	const parsed = parseClusterId(id);
	if (!parsed) throw new DokkuError('VALIDATION', 'Invalid host PostgreSQL service id');
	const count = logLinesSchema.parse(lines);
	const result = await runHostCommand(buildLogsCommand(parsed.version, parsed.cluster, count), {
		timeoutMs: 20_000,
		maxBuffer: 1024 * 1024
	});
	throwIfUnavailable(result, 'journalctl');
	if (!result.ok && !result.stdout.trim()) {
		const detail = (result.stderr || 'Could not read PostgreSQL logs').slice(0, 300);
		if (/password is required|permission denied|No journal/i.test(detail)) {
			throw new DokkuError(
				'OPERATION_NOT_ALLOWED',
				'Log access requires journalctl permissions for this service'
			);
		}
		throw new DokkuError('FAILED', detail);
	}
	return `${result.stdout}\n${result.stderr}`
		.split('\n')
		.filter((line) => line.trim().length > 0)
		.map((line) => ({
			stream: 'stdout' as const,
			text: redactSecretsInText(line.slice(0, MAX_LOG_LINE))
		}));
}
