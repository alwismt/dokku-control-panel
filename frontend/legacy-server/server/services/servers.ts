import { asc, eq } from 'drizzle-orm';
import { db } from '$lib/server/db/index.ts';
import { servers } from '$lib/server/db/schema.ts';
import { DokkuError } from '$lib/server/dokku/types.ts';
import { ValidationError } from '$lib/server/dokku/validation.ts';
import { createSshRunner, type SshTarget } from '$lib/server/executor/ssh-runner.ts';
import { decryptSecret, encryptSecret } from '$lib/server/security/crypto.ts';
import { LOCAL_SERVER_ID } from '$lib/server/servers/constants.ts';
import { type Actor, withActivity } from './activity.ts';

export type ServerAuthType = 'password' | 'privateKey';

/** Public shape returned to the UI — never includes credential material. */
export interface ManagedServer {
	id: string;
	name: string;
	host: string;
	port: number;
	username: string;
	authType: ServerAuthType;
	dokkuBin: string;
	createdAt: Date;
	updatedAt: Date;
}

export interface CreateServerInput {
	name: string;
	host: string;
	port?: number;
	username: string;
	authType: ServerAuthType;
	/** Password or private key PEM, depending on authType. */
	secret: string;
	dokkuBin?: string;
}

export interface UpdateServerInput {
	name?: string;
	host?: string;
	port?: number;
	username?: string;
	authType?: ServerAuthType;
	/** When omitted, existing credentials are kept. */
	secret?: string;
	dokkuBin?: string;
}

type ServerRow = typeof servers.$inferSelect;

function toPublic(row: ServerRow): ManagedServer {
	return {
		id: row.id,
		name: row.name,
		host: row.host,
		port: row.port,
		username: row.username,
		authType: row.authType,
		dokkuBin: row.dokkuBin,
		createdAt: row.createdAt,
		updatedAt: row.updatedAt
	};
}

const HOST_RE = /^(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*|\d{1,3}(?:\.\d{1,3}){3}|\[[0-9a-fA-F:.]+\])$/;
const NAME_RE = /^[\w ._-]{1,64}$/;
const USER_RE = /^[A-Za-z0-9._-]{1,64}$/;
const BIN_RE = /^\/[A-Za-z0-9._/-]+$/;

function validateCreate(input: CreateServerInput): {
	name: string;
	host: string;
	port: number;
	username: string;
	authType: ServerAuthType;
	secret: string;
	dokkuBin: string;
} {
	const name = input.name.trim();
	const host = input.host.trim().toLowerCase();
	const username = input.username.trim();
	const secret = input.secret;
	const port = input.port ?? 22;
	const dokkuBin = (input.dokkuBin?.trim() || '/usr/bin/dokku').replace(/\/+$/, '') || '/usr/bin/dokku';
	const authType = input.authType;

	if (!NAME_RE.test(name)) throw new ValidationError(['Server name must be 1–64 safe characters']);
	if (!HOST_RE.test(host) || host.length > 253) throw new ValidationError(['Invalid hostname or IP']);
	if (!Number.isInteger(port) || port < 1 || port > 65535) {
		throw new ValidationError(['Port must be 1–65535']);
	}
	if (!USER_RE.test(username)) throw new ValidationError(['Invalid SSH username']);
	if (authType !== 'password' && authType !== 'privateKey') {
		throw new ValidationError(['Auth type must be password or privateKey']);
	}
	if (!secret || secret.length > 64 * 1024) {
		throw new ValidationError([
			authType === 'password' ? 'Password is required' : 'Private key is required'
		]);
	}
	if (authType === 'privateKey' && !/BEGIN [\w ]*PRIVATE KEY/.test(secret)) {
		throw new ValidationError(['Private key does not look like a PEM key']);
	}
	if (!BIN_RE.test(dokkuBin)) throw new ValidationError(['Dokku binary path must be absolute']);

	return { name, host, port, username, authType, secret, dokkuBin };
}

export async function listManagedServers(): Promise<ManagedServer[]> {
	const rows = await db.select().from(servers).orderBy(asc(servers.name));
	return rows.map(toPublic);
}

export async function getManagedServer(id: string): Promise<ManagedServer | null> {
	if (id === LOCAL_SERVER_ID) return null;
	const [row] = await db.select().from(servers).where(eq(servers.id, id)).limit(1);
	return row ? toPublic(row) : null;
}

export async function getServerRow(id: string): Promise<ServerRow | null> {
	if (id === LOCAL_SERVER_ID) return null;
	const [row] = await db.select().from(servers).where(eq(servers.id, id)).limit(1);
	return row ?? null;
}

/** Build an SSH target from a stored row (decrypts credentials). */
export function sshTargetFromRow(row: ServerRow): SshTarget {
	const secret = decryptSecret(row.secretCipher);
	return {
		host: row.host,
		port: row.port,
		username: row.username,
		dokkuBin: row.dokkuBin,
		...(row.authType === 'privateKey' ? { privateKey: secret } : { password: secret })
	};
}

/** Probe connectivity by running `dokku version` over SSH. */
export async function testSshConnection(target: SshTarget): Promise<{ versionLine: string }> {
	const runner = createSshRunner(target);
	const result = await runner.run({
		argv: ['version'],
		timeoutMs: 20_000,
		maxBuffer: 64 * 1024
	});
	if (!result.ok) {
		const detail = (result.stderr || result.stdout || 'connection failed').slice(0, 300);
		throw new DokkuError('EXECUTOR_UNAVAILABLE', `SSH Dokku probe failed: ${detail}`);
	}
	return { versionLine: result.stdout.trim().slice(0, 200) };
}

export async function createManagedServer(
	input: CreateServerInput,
	actor: Actor,
	options: { skipProbe?: boolean } = {}
): Promise<ManagedServer> {
	const validated = validateCreate(input);
	const target: SshTarget = {
		host: validated.host,
		port: validated.port,
		username: validated.username,
		dokkuBin: validated.dokkuBin,
		...(validated.authType === 'privateKey'
			? { privateKey: validated.secret }
			: { password: validated.secret })
	};

	if (!options.skipProbe) {
		await testSshConnection(target);
	}

	const id = crypto.randomUUID();
	return withActivity(
		{
			action: 'server.create',
			resourceType: 'server',
			resourceName: validated.name,
			actor,
			metadata: {
				host: validated.host,
				port: validated.port,
				username: validated.username,
				authType: validated.authType
			}
		},
		async () => {
			await db.insert(servers).values({
				id,
				name: validated.name,
				host: validated.host,
				port: validated.port,
				username: validated.username,
				authType: validated.authType,
				secretCipher: encryptSecret(validated.secret),
				dokkuBin: validated.dokkuBin,
				createdBy: actor.id
			});
			const created = await getManagedServer(id);
			if (!created) throw new DokkuError('FAILED', 'Server was not persisted');
			return created;
		}
	);
}

export async function updateManagedServer(
	id: string,
	input: UpdateServerInput,
	actor: Actor
): Promise<ManagedServer> {
	const existing = await getServerRow(id);
	if (!existing) throw new DokkuError('NOT_FOUND', 'Server not found');

	const merged: CreateServerInput = {
		name: input.name ?? existing.name,
		host: input.host ?? existing.host,
		port: input.port ?? existing.port,
		username: input.username ?? existing.username,
		authType: input.authType ?? existing.authType,
		secret: input.secret ?? decryptSecret(existing.secretCipher),
		dokkuBin: input.dokkuBin ?? existing.dokkuBin
	};
	const validated = validateCreate(merged);

	const target: SshTarget = {
		host: validated.host,
		port: validated.port,
		username: validated.username,
		dokkuBin: validated.dokkuBin,
		...(validated.authType === 'privateKey'
			? { privateKey: validated.secret }
			: { password: validated.secret })
	};
	await testSshConnection(target);

	return withActivity(
		{
			action: 'server.update',
			resourceType: 'server',
			resourceName: validated.name,
			actor,
			metadata: {
				id,
				host: validated.host,
				authType: validated.authType,
				credentialsRotated: Boolean(input.secret)
			}
		},
		async () => {
			await db
				.update(servers)
				.set({
					name: validated.name,
					host: validated.host,
					port: validated.port,
					username: validated.username,
					authType: validated.authType,
					secretCipher: encryptSecret(validated.secret),
					dokkuBin: validated.dokkuBin
				})
				.where(eq(servers.id, id));
			const updated = await getManagedServer(id);
			if (!updated) throw new DokkuError('FAILED', 'Server update failed');
			return updated;
		}
	);
}

export async function deleteManagedServer(id: string, actor: Actor): Promise<void> {
	const existing = await getManagedServer(id);
	if (!existing) throw new DokkuError('NOT_FOUND', 'Server not found');

	await withActivity(
		{
			action: 'server.delete',
			resourceType: 'server',
			resourceName: existing.name,
			actor,
			metadata: { id, host: existing.host }
		},
		async () => {
			await db.delete(servers).where(eq(servers.id, id));
		}
	);
}

/** Resolve whether a cookie/query server id is valid (local or a known remote). */
export async function resolveServerId(candidate: string | undefined | null): Promise<string> {
	if (!candidate || candidate === LOCAL_SERVER_ID) return LOCAL_SERVER_ID;
	const row = await getManagedServer(candidate);
	return row ? row.id : LOCAL_SERVER_ID;
}
