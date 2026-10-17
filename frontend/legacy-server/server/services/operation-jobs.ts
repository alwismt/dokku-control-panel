import { and, desc, eq, inArray, isNull } from 'drizzle-orm';
import { db } from '$lib/server/db/index.ts';
import { applicationMetadata, operationJobs } from '$lib/server/db/schema.ts';
import { createApp, destroyApp } from '$lib/server/dokku/apps.ts';
import {
	createService,
	destroyService,
	getAvailableServicePlugins,
	installServicePlugin
} from '$lib/server/dokku/services.ts';
import { DokkuError } from '$lib/server/dokku/types.ts';
import {
	appNameSchema,
	parseOrThrow,
	serviceNameSchema,
	servicePluginSchema
} from '$lib/server/dokku/validation.ts';
import type { RequestMeta } from '$lib/server/executor/types.ts';
import { getActiveServerId } from '$lib/server/servers/context.ts';
import { redactSecretsInText, safeErrorMessage, stripAnsi } from '$lib/server/security/redact.ts';
import { type Actor, logActivity } from './activity.ts';

const MAX_LOG_CHARS = 200_000;
const ACTIVE_STATUSES = ['queued', 'running'] as const;

const activeRunners = new Set<string>();
const logWriteChains = new Map<string, Promise<void>>();

export type OperationKind =
	| 'service.provision'
	| 'service.destroy'
	| 'app.create'
	| 'app.destroy';

export type OperationJobStatus = 'queued' | 'running' | 'success' | 'error';

export interface OperationJob {
	id: string;
	serverId: string;
	kind: OperationKind;
	plugin: string | null;
	resourceName: string;
	status: OperationJobStatus;
	phase: string;
	logs: string;
	error: string | null;
	redirectTo: string;
	createdBy: string | null;
	createdAt: Date;
	updatedAt: Date;
	finishedAt: Date | null;
	live: boolean;
}

type JobRow = typeof operationJobs.$inferSelect;

function mapRow(row: JobRow): OperationJob {
	return {
		id: row.id,
		serverId: row.serverId,
		kind: row.kind,
		plugin: row.plugin,
		resourceName: row.resourceName,
		status: row.status,
		phase: row.phase,
		logs: row.logs,
		error: row.error,
		redirectTo: row.redirectTo,
		createdBy: row.createdBy,
		createdAt: row.createdAt,
		updatedAt: row.updatedAt,
		finishedAt: row.finishedAt,
		live: activeRunners.has(row.id)
	};
}

function scrubChunk(text: string): string {
	return redactSecretsInText(stripAnsi(text));
}

async function findById(jobId: string): Promise<JobRow | undefined> {
	const rows = await db.select().from(operationJobs).where(eq(operationJobs.id, jobId)).limit(1);
	return rows[0];
}

async function appendLogs(jobId: string, chunk: string): Promise<void> {
	const cleaned = scrubChunk(chunk);
	if (!cleaned) return;
	const prev = logWriteChains.get(jobId) ?? Promise.resolve();
	const next = prev
		.catch(() => {})
		.then(async () => {
			const row = await findById(jobId);
			if (!row) return;
			let logs = row.logs + cleaned;
			if (logs.length > MAX_LOG_CHARS) {
				logs = `…[truncated]\n${logs.slice(-MAX_LOG_CHARS + 20)}`;
			}
			await db
				.update(operationJobs)
				.set({ logs, updatedAt: new Date() })
				.where(eq(operationJobs.id, jobId));
		});
	logWriteChains.set(jobId, next);
	await next;
}

async function setPhase(jobId: string, phase: string): Promise<void> {
	await db
		.update(operationJobs)
		.set({ phase, status: 'running', updatedAt: new Date() })
		.where(eq(operationJobs.id, jobId));
}

async function finishSuccess(jobId: string): Promise<void> {
	await db
		.update(operationJobs)
		.set({
			status: 'success',
			phase: 'done',
			error: null,
			finishedAt: new Date(),
			updatedAt: new Date()
		})
		.where(eq(operationJobs.id, jobId));
}

async function finishError(jobId: string, message: string): Promise<void> {
	await db
		.update(operationJobs)
		.set({
			status: 'error',
			error: safeErrorMessage(message, 'Operation failed'),
			finishedAt: new Date(),
			updatedAt: new Date()
		})
		.where(eq(operationJobs.id, jobId));
}

export async function getOperationJob(id: string): Promise<OperationJob | null> {
	const row = await findById(id);
	if (!row) return null;
	const job = mapRow(row);
	if ((job.status === 'queued' || job.status === 'running') && !job.live) {
		await finishError(
			job.id,
			'Server process restarted during the operation. Check Dokku and retry if needed.'
		);
		const refreshed = await findById(id);
		return refreshed ? mapRow(refreshed) : null;
	}
	return job;
}

export async function listActiveOperationJobs(serverId: string): Promise<OperationJob[]> {
	const rows = await db
		.select()
		.from(operationJobs)
		.where(
			and(eq(operationJobs.serverId, serverId), inArray(operationJobs.status, [...ACTIVE_STATUSES]))
		)
		.orderBy(desc(operationJobs.createdAt))
		.limit(20);

	const jobs: OperationJob[] = [];
	for (const row of rows) {
		const job = mapRow(row);
		if (!job.live) {
			await finishError(
				job.id,
				'Server process restarted during the operation. Check Dokku and retry if needed.'
			);
			continue;
		}
		jobs.push(job);
	}
	return jobs;
}

export interface StartOperationInput {
	kind: OperationKind;
	resourceName: string;
	plugin?: string;
	confirmName?: string;
	actor: Actor;
	serverId?: string;
}

function redirectFor(kind: OperationKind, plugin: string | null, resourceName: string): string {
	switch (kind) {
		case 'service.provision':
			return `/services/${encodeURIComponent(plugin!)}/${encodeURIComponent(resourceName)}`;
		case 'service.destroy':
			return '/services';
		case 'app.create':
			return `/apps/${encodeURIComponent(resourceName)}`;
		case 'app.destroy':
			return '/apps';
	}
}

function successToast(kind: OperationKind, resourceName: string): string {
	switch (kind) {
		case 'service.provision':
			return `Service ${resourceName} created`;
		case 'service.destroy':
			return `Service ${resourceName} deleted`;
		case 'app.create':
			return `Application ${resourceName} created`;
		case 'app.destroy':
			return `Application ${resourceName} deleted`;
	}
}

export async function startOperationJob(input: StartOperationInput): Promise<OperationJob> {
	const serverId = input.serverId ?? getActiveServerId();
	let plugin: string | null = null;
	let resourceName: string;

	if (input.kind === 'service.provision' || input.kind === 'service.destroy') {
		plugin = parseOrThrow(servicePluginSchema, input.plugin);
		resourceName = parseOrThrow(serviceNameSchema, input.resourceName);
		if (input.kind === 'service.destroy') {
			if (input.confirmName !== resourceName) {
				throw new DokkuError('VALIDATION', 'Confirmation does not match the service name');
			}
		}
	} else {
		resourceName = parseOrThrow(appNameSchema, input.resourceName);
		if (input.kind === 'app.destroy') {
			if (input.confirmName !== resourceName) {
				throw new DokkuError('VALIDATION', 'Confirmation does not match the app name');
			}
		}
	}

	const existingWhere =
		plugin === null
			? and(
					eq(operationJobs.serverId, serverId),
					eq(operationJobs.kind, input.kind),
					isNull(operationJobs.plugin),
					eq(operationJobs.resourceName, resourceName),
					inArray(operationJobs.status, [...ACTIVE_STATUSES])
				)
			: and(
					eq(operationJobs.serverId, serverId),
					eq(operationJobs.kind, input.kind),
					eq(operationJobs.plugin, plugin),
					eq(operationJobs.resourceName, resourceName),
					inArray(operationJobs.status, [...ACTIVE_STATUSES])
				);

	const existingRows = await db
		.select()
		.from(operationJobs)
		.where(existingWhere)
		.orderBy(desc(operationJobs.createdAt))
		.limit(1);

	const existing = existingRows[0];
	if (existing) {
		const job = mapRow(existing);
		if (job.live) return job;
		await finishError(job.id, 'Previous attempt was interrupted. Starting a new job.');
	}

	const [inserted] = await db
		.insert(operationJobs)
		.values({
			serverId,
			kind: input.kind,
			plugin,
			resourceName,
			status: 'queued',
			phase: 'queued',
			logs: '',
			redirectTo: redirectFor(input.kind, plugin, resourceName),
			createdBy: input.actor.email ?? input.actor.id
		})
		.returning();

	activeRunners.add(inserted.id);
	const job = mapRow(inserted);
	void runOperationJob(job.id, input.actor);
	return job;
}

async function runOperationJob(jobId: string, actor: Actor): Promise<void> {
	const row = await findById(jobId);
	if (!row) {
		activeRunners.delete(jobId);
		return;
	}

	const meta: RequestMeta = {
		actor: actor.email ?? undefined,
		serverId: row.serverId
	};
	const onChunk = (chunk: string) => {
		void appendLogs(jobId, chunk);
	};

	try {
		await db
			.update(operationJobs)
			.set({ status: 'running', updatedAt: new Date() })
			.where(eq(operationJobs.id, jobId));

		switch (row.kind) {
			case 'service.provision': {
				const plugin = row.plugin!;
				const installed = await getAvailableServicePlugins(meta);
				if (!(installed as readonly string[]).includes(plugin)) {
					await setPhase(jobId, 'installing_plugin');
					await appendLogs(
						jobId,
						`-----> Installing Dokku plugin "${plugin}" (this can take several minutes)…\n`
					);
					await installServicePlugin(plugin, meta, onChunk);
					await appendLogs(jobId, `-----> Plugin "${plugin}" installed\n`);
				} else {
					await appendLogs(jobId, `-----> Plugin "${plugin}" already installed\n`);
				}
				await setPhase(jobId, 'creating_service');
				await appendLogs(
					jobId,
					`-----> Creating ${plugin} service "${row.resourceName}"…\n`
				);
				await createService(plugin, row.resourceName, meta);
				await appendLogs(jobId, `=====> Service ${row.resourceName} created\n`);
				break;
			}
			case 'service.destroy': {
				await setPhase(jobId, 'destroying_service');
				await appendLogs(
					jobId,
					`-----> Destroying ${row.plugin} service "${row.resourceName}"…\n`
				);
				await destroyService(row.plugin!, row.resourceName, meta, onChunk);
				await appendLogs(jobId, `=====> Service ${row.resourceName} deleted\n`);
				break;
			}
			case 'app.create': {
				await setPhase(jobId, 'creating_app');
				await appendLogs(jobId, `-----> Creating application "${row.resourceName}"…\n`);
				await createApp(row.resourceName, meta, onChunk);
				await appendLogs(jobId, `=====> Application ${row.resourceName} created\n`);
				break;
			}
			case 'app.destroy': {
				await setPhase(jobId, 'destroying_app');
				await appendLogs(jobId, `-----> Destroying application "${row.resourceName}"…\n`);
				await destroyApp(row.resourceName, meta, onChunk);
				await db
					.delete(applicationMetadata)
					.where(eq(applicationMetadata.appName, row.resourceName));
				await appendLogs(jobId, `=====> Application ${row.resourceName} deleted\n`);
				break;
			}
			default: {
				const _exhaustive: never = row.kind;
				throw new Error(`Unknown kind ${_exhaustive}`);
			}
		}

		await finishSuccess(jobId);
		await logActivity({
			action: row.kind,
			resourceType: row.kind.startsWith('app.') ? 'app' : 'service',
			resourceName: row.resourceName,
			actor,
			result: 'success',
			metadata: { plugin: row.plugin, jobId },
			message: successToast(row.kind, row.resourceName)
		});
	} catch (error) {
		const message =
			error instanceof DokkuError
				? error.message
				: safeErrorMessage(error, 'Operation failed');
		await appendLogs(jobId, ` !     ${message}\n`);
		await finishError(jobId, message);
		await logActivity({
			action: row.kind,
			resourceType: row.kind.startsWith('app.') ? 'app' : 'service',
			resourceName: row.resourceName,
			actor,
			result: 'error',
			message,
			metadata: { plugin: row.plugin, jobId }
		});
	} finally {
		activeRunners.delete(jobId);
	}
}

/** Serialize for JSON APIs / page data. */
export function serializeOperationJob(job: OperationJob) {
	return {
		id: job.id,
		serverId: job.serverId,
		kind: job.kind,
		plugin: job.plugin,
		resourceName: job.resourceName,
		status: job.status,
		phase: job.phase,
		logs: job.logs,
		error: job.error,
		redirectTo: job.redirectTo,
		createdBy: job.createdBy,
		createdAt: job.createdAt.toISOString(),
		updatedAt: job.updatedAt.toISOString(),
		finishedAt: job.finishedAt?.toISOString() ?? null,
		live: job.live,
		successMessage: successToast(job.kind, job.resourceName)
	};
}
