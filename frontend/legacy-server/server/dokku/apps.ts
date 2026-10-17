import type { RequestMeta } from '$lib/server/executor/types.ts';
import { runOp, runOpRaw, runStreamOp, failureToError, type StreamChunkHandler } from './client.ts';
import { parseNameList } from './parse.ts';
import { appNameSchema, parseOrThrow } from './validation.ts';

/** `dokku apps:list` -> app names. */
export async function listApps(meta?: RequestMeta): Promise<string[]> {
	const stdout = await runOp('apps.list', {}, meta);
	return parseNameList(stdout).sort();
}

/** `dokku apps:exists <app>`: exit 0 = exists, exit 1 = does not exist. */
export async function appExists(app: string, meta?: RequestMeta): Promise<boolean> {
	const name = parseOrThrow(appNameSchema, app);
	const result = await runOpRaw('apps.exists', { app: name }, meta);
	if (result.ok) return true;
	if (result.exitCode === 1) return false;
	throw failureToError('apps.exists', result);
}

export function createApp(
	app: string,
	meta?: RequestMeta,
	onChunk?: StreamChunkHandler
): Promise<void> {
	const name = parseOrThrow(appNameSchema, app);
	return runStreamOp('apps.create', { app: name }, meta, onChunk);
}

/** `dokku apps:destroy <app> --force`. Irreversible; callers must confirm with the user first. */
export function destroyApp(
	app: string,
	meta?: RequestMeta,
	onChunk?: StreamChunkHandler
): Promise<void> {
	const name = parseOrThrow(appNameSchema, app);
	return runStreamOp('apps.destroy', { app: name }, meta, onChunk);
}
