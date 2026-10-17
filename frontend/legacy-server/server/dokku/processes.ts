import type { RequestMeta } from '$lib/server/executor/types.ts';
import { runOp, runOpCombined } from './client.ts';
import { parseBool, parseInteger, parseReport, parseScale } from './parse.ts';
import type { AppStatus, ProcessInfo, ProcessReport } from './types.ts';
import {
	appNameSchema,
	parseOrThrow,
	processTypeSchema,
	scaleMapSchema,
	type ScaleMap
} from './validation.ts';

function toReport(block: Record<string, string>): ProcessReport {
	return {
		deployed: parseBool(block['deployed']),
		running: parseBool(block['running']),
		restoreOnBoot: parseBool(block['restore']),
		restartPolicy: block['ps restart policy'] || null,
		processCount: parseInteger(block['processes']),
		processes: []
	};
}

/** `dokku ps:report` for ALL apps in a single call (cheap way to build the app list). */
export async function getAllProcessReports(
	meta?: RequestMeta
): Promise<Map<string, ProcessReport>> {
	const stdout = await runOp('ps.report', {}, meta);
	const reports = new Map<string, ProcessReport>();
	for (const [name, block] of parseReport(stdout)) reports.set(name, toReport(block));
	return reports;
}

export async function getProcessReport(app: string, meta?: RequestMeta): Promise<ProcessReport> {
	const name = parseOrThrow(appNameSchema, app);
	const stdout = await runOp('ps.report', { app: name }, meta);
	const block = [...parseReport(stdout).values()][0] ?? {};
	const report = toReport(block);
	report.processes = await getScale(name, meta);
	return report;
}

/** `dokku ps:scale <app>` -> desired instance count per process type. */
export async function getScale(app: string, meta?: RequestMeta): Promise<ProcessInfo[]> {
	const name = parseOrThrow(appNameSchema, app);
	return parseScale(await runOpCombined('ps.scale.show', { app: name }, meta));
}

/** `dokku ps:scale <app> web=2 worker=1`. Dokku applies the scale and restarts as needed. */
export async function setScale(app: string, scale: ScaleMap, meta?: RequestMeta): Promise<void> {
	const name = parseOrThrow(appNameSchema, app);
	const validated = parseOrThrow(scaleMapSchema, scale);
	await runOp('ps.scale.set', { app: name, scale: validated }, meta);
}

export async function restartApp(
	app: string,
	processType?: string,
	meta?: RequestMeta
): Promise<void> {
	const name = parseOrThrow(appNameSchema, app);
	const proc = processType === undefined ? undefined : parseOrThrow(processTypeSchema, processType);
	await runOp('ps.restart', { app: name, process: proc }, meta);
}

/** `dokku ps:rebuild <app>`: rebuilds the image from the last deployed source and redeploys. */
export async function rebuildApp(app: string, meta?: RequestMeta): Promise<void> {
	await runOp('ps.rebuild', { app: parseOrThrow(appNameSchema, app) }, meta);
}

export async function stopApp(app: string, meta?: RequestMeta): Promise<void> {
	await runOp('ps.stop', { app: parseOrThrow(appNameSchema, app) }, meta);
}

export async function startApp(app: string, meta?: RequestMeta): Promise<void> {
	await runOp('ps.start', { app: parseOrThrow(appNameSchema, app) }, meta);
}

export function statusFromReport(
	report: Pick<ProcessReport, 'deployed' | 'running'> | undefined
): AppStatus {
	if (!report) return 'unknown';
	if (!report.deployed) return 'not-deployed';
	return report.running ? 'running' : 'stopped';
}
