import type { RequestMeta } from '$lib/server/executor/types.ts';
import { runOp } from './client.ts';
import { parseBool, parseReport, parseWords } from './parse.ts';
import type { Domain, DomainsReport } from './types.ts';
import { appNameSchema, domainListSchema, parseOrThrow } from './validation.ts';

function toDomain(name: string): Domain {
	return { name, wildcard: name.startsWith('*.') };
}

function toReport(block: Record<string, string>): DomainsReport {
	return {
		appEnabled: parseBool(block['domains app enabled']),
		domains: parseWords(block['domains app vhosts']).map(toDomain),
		globalEnabled: parseBool(block['domains global enabled']),
		globalDomains: parseWords(block['domains global vhosts'])
	};
}

/** `dokku domains:report` for all apps at once. */
export async function getAllDomainReports(meta?: RequestMeta): Promise<Map<string, DomainsReport>> {
	const stdout = await runOp('domains.report', {}, meta);
	const reports = new Map<string, DomainsReport>();
	for (const [name, block] of parseReport(stdout)) reports.set(name, toReport(block));
	return reports;
}

export async function getDomains(app: string, meta?: RequestMeta): Promise<DomainsReport> {
	const name = parseOrThrow(appNameSchema, app);
	const stdout = await runOp('domains.report', { app: name }, meta);
	return toReport([...parseReport(stdout).values()][0] ?? {});
}

export async function addDomains(
	app: string,
	domains: string[],
	meta?: RequestMeta
): Promise<string[]> {
	const name = parseOrThrow(appNameSchema, app);
	const validated = parseOrThrow(domainListSchema, domains);
	await runOp('domains.add', { app: name, domains: validated }, meta);
	return validated;
}

export async function removeDomains(
	app: string,
	domains: string[],
	meta?: RequestMeta
): Promise<string[]> {
	const name = parseOrThrow(appNameSchema, app);
	const validated = parseOrThrow(domainListSchema, domains);
	await runOp('domains.remove', { app: name, domains: validated }, meta);
	return validated;
}

/** `dokku domains:set <app> <domain>...` replaces ALL domains of the app. */
export async function setDomains(
	app: string,
	domains: string[],
	meta?: RequestMeta
): Promise<string[]> {
	const name = parseOrThrow(appNameSchema, app);
	const validated = parseOrThrow(domainListSchema, domains);
	await runOp('domains.set', { app: name, domains: validated }, meta);
	return validated;
}
