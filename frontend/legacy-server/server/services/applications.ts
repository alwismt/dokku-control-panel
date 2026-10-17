import { desc, eq } from 'drizzle-orm';
import { db } from '$lib/server/db/index.ts';
import { applicationMetadata, deploymentHistory } from '$lib/server/db/schema.ts';
import { appExists, createApp, destroyApp, listApps } from '$lib/server/dokku/apps.ts';
import { listEnv, revealEnvVar, setEnv, unsetEnv } from '$lib/server/dokku/config.ts';
import {
	addDomains,
	getAllDomainReports,
	getDomains,
	removeDomains,
	setDomains
} from '$lib/server/dokku/domains.ts';
import {
	getAllProcessReports,
	getProcessReport,
	rebuildApp,
	restartApp,
	setScale,
	startApp,
	statusFromReport,
	stopApp
} from '$lib/server/dokku/processes.ts';
import {
	disableLetsEncrypt,
	enableLetsEncrypt,
	getAllSslInfo,
	getSslInfo
} from '$lib/server/dokku/ssl.ts';
import {
	DokkuError,
	type Application,
	type ApplicationMetadataRecord,
	type DomainsReport,
	type EnvVar,
	type ProcessReport,
	type RevealedEnvVar,
	type SslInfo
} from '$lib/server/dokku/types.ts';
import { appNameSchema, parseOrThrow, type ScaleMap } from '$lib/server/dokku/validation.ts';
import type { RequestMeta } from '$lib/server/executor/types.ts';
import { getActiveServerId } from '$lib/server/servers/context.ts';
import { safeErrorMessage } from '$lib/server/security/redact.ts';
import { type Actor, logActivity, withActivity } from './activity.ts';

/**
 * Application use-cases: orchestrate the Dokku modules, attach UI metadata from our database and
 * record who did what. Route handlers / form actions should call these, never `dokku/*` directly,
 * so that every mutating action is audited.
 *
 * Authorization is NOT done here - callers must have passed `requireAdmin()` and supply the actor.
 */

const metaFor = (actor: Actor): RequestMeta => ({
	actor: actor.email ?? undefined,
	serverId: getActiveServerId()
});

// --- UI metadata ----------------------------------------------------------------------------

type MetadataRow = typeof applicationMetadata.$inferSelect;

function toMetadata(row: MetadataRow | undefined): ApplicationMetadataRecord | null {
	if (!row) return null;
	let tags: string[] = [];
	try {
		const parsed: unknown = row.tags ? JSON.parse(row.tags) : [];
		if (Array.isArray(parsed)) tags = parsed.filter((t): t is string => typeof t === 'string');
	} catch {
		tags = [];
	}
	return { displayName: row.displayName, description: row.description, notes: row.notes, tags };
}

export interface ApplicationMetadataInput {
	displayName?: string | null;
	description?: string | null;
	notes?: string | null;
	tags?: string[];
}

export async function updateApplicationMetadata(
	app: string,
	input: ApplicationMetadataInput,
	actor: Actor
): Promise<ApplicationMetadataRecord> {
	const name = parseOrThrow(appNameSchema, app);
	const clean = (value: string | null | undefined, max: number) =>
		value == null ? null : value.trim().slice(0, max) || null;
	const values = {
		displayName: clean(input.displayName, 100),
		description: clean(input.description, 1000),
		notes: clean(input.notes, 10_000),
		tags: JSON.stringify(
			(input.tags ?? [])
				.map((t) => t.trim().slice(0, 32))
				.filter(Boolean)
				.slice(0, 20)
		)
	};
	await db
		.insert(applicationMetadata)
		.values({ appName: name, createdBy: actor.id, ...values })
		.onConflictDoUpdate({ target: applicationMetadata.appName, set: values });
	await logActivity({
		action: 'app.metadata.update',
		resourceType: 'app',
		resourceName: name,
		actor,
		result: 'success'
	});
	return toMetadata({
		...values,
		appName: name,
		createdBy: actor.id,
		createdAt: new Date(),
		updatedAt: new Date()
	})!;
}

async function loadMetadata(): Promise<Map<string, ApplicationMetadataRecord>> {
	const rows = await db.select().from(applicationMetadata);
	return new Map(rows.map((row) => [row.appName, toMetadata(row)!]));
}

// --- Queries ----------------------------------------------------------------------------------

/** Settle a secondary lookup; a failure degrades that field instead of failing the whole list. */
async function optional<T>(label: string, promise: Promise<T>): Promise<T | undefined> {
	try {
		return await promise;
	} catch (error) {
		console.warn(`[applications] optional lookup "${label}" failed:`, safeErrorMessage(error));
		return undefined;
	}
}

/** All apps with status, domains and SSL flag. Uses 3 bulk Dokku calls regardless of app count. */
export async function listApplications(actor?: Actor): Promise<Application[]> {
	const meta = actor ? metaFor(actor) : undefined;
	const names = await listApps(meta);
	const [reports, domains, ssl, metadata] = await Promise.all([
		optional('ps:report', getAllProcessReports(meta)),
		optional('domains:report', getAllDomainReports(meta)),
		optional('certs:report', getAllSslInfo(meta)),
		loadMetadata()
	]);
	return names.map((name) => {
		const report = reports?.get(name);
		return {
			name,
			status: statusFromReport(report),
			deployed: report?.deployed ?? false,
			running: report?.running ?? false,
			domains: domains?.get(name)?.domains.map((d) => d.name) ?? [],
			processes: [],
			sslEnabled: ssl ? (ssl.get(name)?.enabled ?? false) : null,
			metadata: metadata.get(name) ?? null
		};
	});
}

export interface ApplicationDetail extends Application {
	report: ProcessReport;
	domainsReport: DomainsReport;
	ssl: SslInfo;
	env: EnvVar[];
}

export async function getApplication(app: string, actor?: Actor): Promise<ApplicationDetail> {
	const name = parseOrThrow(appNameSchema, app);
	const meta = actor ? metaFor(actor) : undefined;
	if (!(await appExists(name, meta)))
		throw new DokkuError('NOT_FOUND', `App ${name} does not exist`);
	const [report, domainsReport, ssl, env, metadata] = await Promise.all([
		getProcessReport(name, meta),
		getDomains(name, meta),
		getSslInfo(name, meta),
		listEnv(name, meta),
		db.select().from(applicationMetadata).where(eq(applicationMetadata.appName, name)).get()
	]);
	return {
		name,
		status: statusFromReport(report),
		deployed: report.deployed,
		running: report.running,
		domains: domainsReport.domains.map((d) => d.name),
		processes: report.processes,
		sslEnabled: ssl.enabled,
		metadata: toMetadata(metadata),
		report,
		domainsReport,
		ssl,
		env
	};
}

// --- Mutations (all audited) -----------------------------------------------------------------

export async function createApplication(
	name: string,
	actor: Actor,
	onChunk?: (chunk: string) => void
): Promise<void> {
	const app = parseOrThrow(appNameSchema, name);
	await withActivity({ action: 'app.create', resourceType: 'app', resourceName: app, actor }, () =>
		createApp(app, metaFor(actor), onChunk)
	);
}

/** `confirmName` must equal `name` (typed confirmation) - guards against accidental destruction. */
export async function destroyApplication(
	name: string,
	confirmName: string,
	actor: Actor,
	onChunk?: (chunk: string) => void
): Promise<void> {
	const app = parseOrThrow(appNameSchema, name);
	if (confirmName !== app) {
		throw new DokkuError('VALIDATION', 'Confirmation does not match the app name');
	}
	await withActivity(
		{ action: 'app.destroy', resourceType: 'app', resourceName: app, actor },
		async () => {
			await destroyApp(app, metaFor(actor), onChunk);
			await db.delete(applicationMetadata).where(eq(applicationMetadata.appName, app));
		}
	);
}

export function restartApplication(
	name: string,
	actor: Actor,
	processType?: string
): Promise<void> {
	const app = parseOrThrow(appNameSchema, name);
	return withActivity(
		{
			action: 'app.restart',
			resourceType: 'app',
			resourceName: app,
			actor,
			metadata: { process: processType }
		},
		() => restartApp(app, processType, metaFor(actor))
	);
}

/** Rebuild from the last deployed source and redeploy (`ps:rebuild`). Can take minutes. */
export function rebuildApplication(name: string, actor: Actor): Promise<void> {
	const app = parseOrThrow(appNameSchema, name);
	return withActivity(
		{ action: 'app.rebuild', resourceType: 'app', resourceName: app, actor },
		() => rebuildApp(app, metaFor(actor))
	);
}

export function stopApplication(name: string, actor: Actor): Promise<void> {
	const app = parseOrThrow(appNameSchema, name);
	return withActivity({ action: 'app.stop', resourceType: 'app', resourceName: app, actor }, () =>
		stopApp(app, metaFor(actor))
	);
}

export function startApplication(name: string, actor: Actor): Promise<void> {
	const app = parseOrThrow(appNameSchema, name);
	return withActivity({ action: 'app.start', resourceType: 'app', resourceName: app, actor }, () =>
		startApp(app, metaFor(actor))
	);
}

export function scaleApplication(name: string, scale: ScaleMap, actor: Actor): Promise<void> {
	const app = parseOrThrow(appNameSchema, name);
	return withActivity(
		{ action: 'app.scale', resourceType: 'app', resourceName: app, actor, metadata: { scale } },
		() => setScale(app, scale, metaFor(actor))
	);
}

// Config / environment ------------------------------------------------------------------------

export function listApplicationEnv(name: string, actor: Actor): Promise<EnvVar[]> {
	return listEnv(parseOrThrow(appNameSchema, name), metaFor(actor));
}

/** Explicit reveal of ONE secret value. Audited by key name only. */
export async function revealApplicationEnv(
	name: string,
	key: string,
	actor: Actor
): Promise<RevealedEnvVar> {
	const app = parseOrThrow(appNameSchema, name);
	return withActivity(
		{
			action: 'config.reveal',
			resourceType: 'app',
			resourceName: app,
			actor,
			metadata: { keys: [key] }
		},
		() => revealEnvVar(app, key, metaFor(actor))
	);
}

export function setApplicationEnv(
	name: string,
	vars: Record<string, string>,
	actor: Actor,
	options: { restart?: boolean } = {}
): Promise<string[]> {
	const app = parseOrThrow(appNameSchema, name);
	// Only key NAMES are ever recorded.
	return withActivity(
		{
			action: 'config.set',
			resourceType: 'app',
			resourceName: app,
			actor,
			metadata: { keys: Object.keys(vars) }
		},
		() => setEnv(app, vars, options, metaFor(actor))
	);
}

export function unsetApplicationEnv(
	name: string,
	keys: string[],
	actor: Actor,
	options: { restart?: boolean } = {}
): Promise<string[]> {
	const app = parseOrThrow(appNameSchema, name);
	return withActivity(
		{ action: 'config.unset', resourceType: 'app', resourceName: app, actor, metadata: { keys } },
		() => unsetEnv(app, keys, options, metaFor(actor))
	);
}

// Domains ------------------------------------------------------------------------------------

export function addApplicationDomains(
	name: string,
	domains: string[],
	actor: Actor
): Promise<string[]> {
	const app = parseOrThrow(appNameSchema, name);
	return withActivity(
		{ action: 'domains.add', resourceType: 'app', resourceName: app, actor, metadata: { domains } },
		() => addDomains(app, domains, metaFor(actor))
	);
}

export function removeApplicationDomains(
	name: string,
	domains: string[],
	actor: Actor
): Promise<string[]> {
	const app = parseOrThrow(appNameSchema, name);
	return withActivity(
		{
			action: 'domains.remove',
			resourceType: 'app',
			resourceName: app,
			actor,
			metadata: { domains }
		},
		() => removeDomains(app, domains, metaFor(actor))
	);
}

export function setApplicationDomains(
	name: string,
	domains: string[],
	actor: Actor
): Promise<string[]> {
	const app = parseOrThrow(appNameSchema, name);
	return withActivity(
		{ action: 'domains.set', resourceType: 'app', resourceName: app, actor, metadata: { domains } },
		() => setDomains(app, domains, metaFor(actor))
	);
}

// SSL ----------------------------------------------------------------------------------------

export function enableApplicationSsl(name: string, actor: Actor): Promise<void> {
	const app = parseOrThrow(appNameSchema, name);
	return withActivity({ action: 'ssl.enable', resourceType: 'app', resourceName: app, actor }, () =>
		enableLetsEncrypt(app, metaFor(actor))
	);
}

export function disableApplicationSsl(name: string, actor: Actor): Promise<void> {
	const app = parseOrThrow(appNameSchema, name);
	return withActivity(
		{ action: 'ssl.disable', resourceType: 'app', resourceName: app, actor },
		() => disableLetsEncrypt(app, metaFor(actor))
	);
}

// Deployment history -------------------------------------------------------------------------

export async function listDeployments(app: string, limit = 20) {
	const name = parseOrThrow(appNameSchema, app);
	return db
		.select()
		.from(deploymentHistory)
		.where(eq(deploymentHistory.appName, name))
		.orderBy(desc(deploymentHistory.startedAt))
		.limit(Math.min(Math.max(limit, 1), 100));
}
