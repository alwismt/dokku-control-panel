import type { RequestMeta } from '$lib/server/executor/types.ts';
import { runOp } from './client.ts';
import { parseBool, parseLetsEncryptList, parseReport, parseWords } from './parse.ts';
import { getCapabilities } from './server.ts';
import { DokkuError, type LetsEncryptEntry, type SslInfo } from './types.ts';
import { appNameSchema, parseOrThrow } from './validation.ts';

function toSsl(block: Record<string, string>): SslInfo {
	return {
		enabled: parseBool(block['ssl enabled']),
		hostnames: parseWords(block['ssl hostnames']),
		expiresAt: block['ssl expires at'] || null,
		startsAt: block['ssl starts at'] || null,
		issuer: block['ssl issuer'] || null,
		subject: block['ssl subject'] || null,
		verified: block['ssl verified'] || null
	};
}

/** `dokku certs:report <app>` (core plugin; no private key material is exposed). */
export async function getSslInfo(app: string, meta?: RequestMeta): Promise<SslInfo> {
	const name = parseOrThrow(appNameSchema, app);
	const stdout = await runOp('certs.report', { app: name }, meta);
	return toSsl([...parseReport(stdout).values()][0] ?? {});
}

export async function getAllSslInfo(meta?: RequestMeta): Promise<Map<string, SslInfo>> {
	const stdout = await runOp('certs.report', {}, meta);
	const out = new Map<string, SslInfo>();
	for (const [name, block] of parseReport(stdout)) out.set(name, toSsl(block));
	return out;
}

async function requireLetsEncrypt(meta?: RequestMeta): Promise<void> {
	const capabilities = await getCapabilities(meta);
	if (!capabilities.letsencrypt) {
		throw new DokkuError(
			'PLUGIN_MISSING',
			'The letsencrypt plugin is not installed on this server'
		);
	}
}

export async function listLetsEncrypt(meta?: RequestMeta): Promise<LetsEncryptEntry[]> {
	await requireLetsEncrypt(meta);
	return parseLetsEncryptList(await runOp('letsencrypt.list', {}, meta));
}

/** Requires the letsencrypt plugin, a global/app email, and a domain pointing at this server. */
export async function enableLetsEncrypt(app: string, meta?: RequestMeta): Promise<void> {
	const name = parseOrThrow(appNameSchema, app);
	await requireLetsEncrypt(meta);
	await runOp('letsencrypt.enable', { app: name }, meta);
}

export async function disableLetsEncrypt(app: string, meta?: RequestMeta): Promise<void> {
	const name = parseOrThrow(appNameSchema, app);
	await requireLetsEncrypt(meta);
	await runOp('letsencrypt.disable', { app: name }, meta);
}
