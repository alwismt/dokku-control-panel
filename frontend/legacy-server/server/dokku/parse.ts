import { stripAnsi } from '$lib/server/security/redact.ts';

/**
 * Parsers for Dokku's human-readable CLI output (0.38.x).
 *
 * We deliberately parse the plain text formats (not `--format json`) because they are stable
 * across the plugin versions found in the wild. All parsers are pure and tolerant: unknown lines
 * are ignored rather than throwing.
 */

export function lines(text: string): string[] {
	return stripAnsi(text)
		.split('\n')
		.map((line) => line.replace(/\r$/, ''));
}

const HEADER = /^=====>\s*(.*)$/;
const INFO_ARROW = /^----->\s?/;

/** Normalise a report key: `Domains app vhosts` -> `domains app vhosts`. */
export function normalizeKey(key: string): string {
	return key.trim().replace(/\s+/g, ' ').toLowerCase();
}

export type ReportBlock = Record<string, string>;

/**
 * Parse `*:report` output. Handles both the multi-app form
 *
 *     =====> my-app ps information
 *            Deployed:       true
 *
 * and the single-app form. Returns a map keyed by app name (first token after `=====>`).
 */
export function parseReport(text: string): Map<string, ReportBlock> {
	const blocks = new Map<string, ReportBlock>();
	let current: ReportBlock | undefined;
	for (const raw of lines(text)) {
		const header = HEADER.exec(raw);
		if (header) {
			const name = header[1].trim().split(/\s+/)[0] ?? '';
			current = {};
			blocks.set(name, current);
			continue;
		}
		const kv = /^\s+([^:]+?):\s*(.*)$/.exec(raw);
		if (kv && current) current[normalizeKey(kv[1])] = kv[2].trim();
	}
	return blocks;
}

/** Parse indented `Key:   value` info output (e.g. `postgres:info`) into a flat map. */
export function parseKeyValues(text: string): Record<string, string> {
	const out: Record<string, string> = {};
	for (const raw of lines(text)) {
		if (HEADER.test(raw)) continue;
		const kv = /^\s*([A-Za-z][^:]*?):\s*(.*)$/.exec(raw);
		if (kv) out[normalizeKey(kv[1])] = kv[2].trim();
	}
	return out;
}

/** `apps:list` and `<service>:list`: names, after the `=====>` header. */
export function parseNameList(text: string): string[] {
	const names: string[] = [];
	for (const raw of lines(text)) {
		const line = raw.trim();
		if (!line || HEADER.test(line) || INFO_ARROW.test(line) || line.startsWith('!')) continue;
		if (/^there are no /i.test(line)) continue;
		// Newer service plugins may print extra columns; the name is always the first token.
		names.push(line.split(/\s+/)[0]);
	}
	return names;
}

export function parseBool(value: string | undefined): boolean {
	return value?.trim().toLowerCase() === 'true';
}

export function parseWords(value: string | undefined): string[] {
	if (!value) return [];
	return value
		.split(/\s+/)
		.map((word) => word.trim())
		.filter((word) => word && word !== '-');
}

export function parseInteger(value: string | undefined): number | null {
	if (value === undefined || !/^\d+$/.test(value.trim())) return null;
	return Number(value.trim());
}

/** `ps:scale <app>` table -> `[{type:'web', quantity:1}]`. */
export function parseScale(text: string): Array<{ type: string; quantity: number }> {
	const result: Array<{ type: string; quantity: number }> = [];
	for (const raw of lines(text)) {
		const match = /^(?:----->\s*)?([a-z0-9][a-z0-9_-]*)\s+(\d+)\s*$/.exec(raw.trim());
		if (!match) continue;
		if (match[1] === 'proctype') continue;
		result.push({ type: match[1], quantity: Number(match[2]) });
	}
	return result;
}

/**
 * `config:show` -> variable NAMES only. Values are intentionally dropped at the parser so they
 * can never leak into a list result by accident. Continuation lines of multi-line values that
 * do not look like `NAME:` are ignored.
 */
export function parseConfigKeys(text: string): string[] {
	const keys: string[] = [];
	for (const raw of lines(text)) {
		if (HEADER.test(raw)) continue;
		const match = /^([A-Za-z_][A-Za-z0-9_]*):(?:\s|$)/.exec(raw);
		if (match) keys.push(match[1]);
	}
	return [...new Set(keys)].sort();
}

/** `plugin:list` rows: `  letsencrypt   0.9.4  enabled   description`. */
export function parsePluginList(
	text: string
): Array<{ name: string; version: string; enabled: boolean; description: string }> {
	const plugins: Array<{ name: string; version: string; enabled: boolean; description: string }> =
		[];
	for (const raw of lines(text)) {
		const match = /^\s*(\S+)\s+(\S+)\s+(enabled|disabled)\s*(.*)$/.exec(raw);
		if (match) {
			plugins.push({
				name: match[1],
				version: match[2],
				enabled: match[3] === 'enabled',
				description: match[4].trim()
			});
		}
	}
	return plugins;
}

/** `letsencrypt:list` table; columns are separated by 2+ spaces. */
export function parseLetsEncryptList(text: string): Array<{
	app: string;
	expiresAt: string | null;
	timeBeforeExpiry: string | null;
	timeBeforeRenewal: string | null;
}> {
	const rows = [];
	for (const raw of lines(text)) {
		const line = raw.trim();
		if (!line || INFO_ARROW.test(line) || HEADER.test(line) || line.startsWith('!')) continue;
		const cols = line.split(/\s{2,}/);
		if (cols.length < 1 || !/^[a-z0-9][a-z0-9-]*$/.test(cols[0])) continue;
		rows.push({
			app: cols[0],
			expiresAt: cols[1] ?? null,
			timeBeforeExpiry: cols[2] ?? null,
			timeBeforeRenewal: cols[3] ?? null
		});
	}
	return rows;
}

export function parseVersion(text: string): string | null {
	const match = /(\d+\.\d+\.\d+(?:[-+.][0-9A-Za-z.-]+)?)/.exec(stripAnsi(text));
	return match ? match[1] : null;
}

/** Last meaningful line of Dokku's stderr, cleaned for display (`" !     App x does not exist"`). */
export function cleanErrorText(text: string): string {
	const cleaned = lines(text)
		.map((line) =>
			line
				.replace(/^\s*!\s*/, '')
				.replace(INFO_ARROW, '')
				.trim()
		)
		.filter(Boolean);
	return cleaned.slice(-3).join(' ');
}
