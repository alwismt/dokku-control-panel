import { sql } from 'drizzle-orm';
import { index, integer, sqliteTable, text } from 'drizzle-orm/sqlite-core';

const nowMs = sql`(cast(unixepoch('subsecond') * 1000 as integer))`;

/**
 * Append-only audit trail of administrative actions.
 * `metadata` is a JSON string and must NEVER contain secrets (env var values,
 * passwords, tokens). Always write through `services/activity.ts`, which scrubs it.
 */
export const activityLogs = sqliteTable(
	'activity_logs',
	{
		id: text('id')
			.primaryKey()
			.$defaultFn(() => crypto.randomUUID()),
		action: text('action').notNull(),
		resourceType: text('resource_type').notNull(),
		resourceName: text('resource_name'),
		// Deliberately not a FK: history must survive user deletion.
		userId: text('user_id'),
		userEmail: text('user_email'),
		result: text('result', { enum: ['success', 'error'] }).notNull(),
		message: text('message'),
		metadata: text('metadata'),
		createdAt: integer('created_at', { mode: 'timestamp_ms' }).default(nowMs).notNull()
	},
	(table) => [
		index('activity_logs_created_at_idx').on(table.createdAt),
		index('activity_logs_resource_idx').on(table.resourceType, table.resourceName),
		index('activity_logs_user_idx').on(table.userId)
	]
);

/** Deployment records, surfaced in the UI per application. */
export const deploymentHistory = sqliteTable(
	'deployment_history',
	{
		id: text('id')
			.primaryKey()
			.$defaultFn(() => crypto.randomUUID()),
		appName: text('app_name').notNull(),
		status: text('status', { enum: ['running', 'success', 'failed'] }).notNull(),
		source: text('source', { enum: ['git', 'image', 'manual', 'unknown'] })
			.notNull()
			.default('unknown'),
		commitSha: text('commit_sha'),
		commitMessage: text('commit_message'),
		triggeredBy: text('triggered_by'),
		startedAt: integer('started_at', { mode: 'timestamp_ms' }).default(nowMs).notNull(),
		finishedAt: integer('finished_at', { mode: 'timestamp_ms' }),
		// JSON string, never secrets.
		metadata: text('metadata')
	},
	(table) => [index('deployment_history_app_idx').on(table.appName, table.startedAt)]
);

/** UI-only data attached to a Dokku app (Dokku itself knows nothing about this). */
export const applicationMetadata = sqliteTable('application_metadata', {
	appName: text('app_name').primaryKey(),
	displayName: text('display_name'),
	description: text('description'),
	notes: text('notes'),
	// JSON array of strings.
	tags: text('tags'),
	createdBy: text('created_by'),
	createdAt: integer('created_at', { mode: 'timestamp_ms' }).default(nowMs).notNull(),
	updatedAt: integer('updated_at', { mode: 'timestamp_ms' })
		.default(nowMs)
		.$onUpdate(() => new Date())
		.notNull()
});

/**
 * Generic key/value settings. Also stores first-run state under `setup.complete`.
 * Never store secrets here.
 */
export const settings = sqliteTable('settings', {
	key: text('key').primaryKey(),
	value: text('value').notNull(),
	updatedBy: text('updated_by'),
	updatedAt: integer('updated_at', { mode: 'timestamp_ms' })
		.default(nowMs)
		.$onUpdate(() => new Date())
		.notNull()
});

export const SETTING_SETUP_COMPLETE = 'setup.complete';

/**
 * Remote Dokku hosts managed over SSH. Credential material (`secretCipher`) is AES-GCM
 * encrypted at rest — never log or return it to the client.
 */
export const servers = sqliteTable(
	'servers',
	{
		id: text('id')
			.primaryKey()
			.$defaultFn(() => crypto.randomUUID()),
		name: text('name').notNull(),
		host: text('host').notNull(),
		port: integer('port').notNull().default(22),
		username: text('username').notNull(),
		authType: text('auth_type', { enum: ['password', 'privateKey'] }).notNull(),
		/** AES-GCM ciphertext (base64). Password or private key material. */
		secretCipher: text('secret_cipher').notNull(),
		/** Absolute path to dokku on the remote host. */
		dokkuBin: text('dokku_bin').notNull().default('/usr/bin/dokku'),
		createdBy: text('created_by'),
		createdAt: integer('created_at', { mode: 'timestamp_ms' }).default(nowMs).notNull(),
		updatedAt: integer('updated_at', { mode: 'timestamp_ms' })
			.default(nowMs)
			.$onUpdate(() => new Date())
			.notNull()
	},
	(table) => [index('servers_host_idx').on(table.host)]
);

/**
 * Background Dokku operation jobs (provision/destroy services, create/destroy apps).
 * Logs are scrubbed and size-capped. Never store credentials here.
 * Does not touch auth/user tables.
 */
export const operationJobs = sqliteTable(
	'operation_jobs',
	{
		id: text('id')
			.primaryKey()
			.$defaultFn(() => crypto.randomUUID()),
		serverId: text('server_id').notNull(),
		kind: text('kind', {
			enum: ['service.provision', 'service.destroy', 'app.create', 'app.destroy']
		}).notNull(),
		/** Datastore plugin when kind is service.*; null for apps. */
		plugin: text('plugin'),
		resourceName: text('resource_name').notNull(),
		status: text('status', { enum: ['queued', 'running', 'success', 'error'] })
			.notNull()
			.default('queued'),
		phase: text('phase').notNull().default('queued'),
		logs: text('logs').notNull().default(''),
		error: text('error'),
		redirectTo: text('redirect_to').notNull(),
		createdBy: text('created_by'),
		createdAt: integer('created_at', { mode: 'timestamp_ms' }).default(nowMs).notNull(),
		updatedAt: integer('updated_at', { mode: 'timestamp_ms' })
			.default(nowMs)
			.$onUpdate(() => new Date())
			.notNull(),
		finishedAt: integer('finished_at', { mode: 'timestamp_ms' })
	},
	(table) => [
		index('operation_jobs_server_status_idx').on(table.serverId, table.status),
		index('operation_jobs_lookup_idx').on(
			table.serverId,
			table.kind,
			table.plugin,
			table.resourceName,
			table.status
		)
	]
);

export * from './auth.schema';
