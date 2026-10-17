/** Small, dependency-free formatting helpers shared by pages and components. */

type DateLike = Date | string | number | null | undefined;

function toDate(value: DateLike): Date | null {
	if (value === null || value === undefined || value === '') return null;
	const date = value instanceof Date ? value : new Date(value);
	return Number.isNaN(date.getTime()) ? null : date;
}

const RELATIVE_UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
	['year', 31_536_000],
	['month', 2_592_000],
	['week', 604_800],
	['day', 86_400],
	['hour', 3_600],
	['minute', 60],
	['second', 1]
];

const relativeFormat = new Intl.RelativeTimeFormat('en', { numeric: 'auto' });

/** "2 hours ago", "in 3 days", "just now". */
export function timeAgo(value: DateLike, now = Date.now()): string {
	const date = toDate(value);
	if (!date) return '—';
	const seconds = Math.round((date.getTime() - now) / 1000);
	if (Math.abs(seconds) < 10) return 'just now';
	for (const [unit, size] of RELATIVE_UNITS) {
		if (Math.abs(seconds) >= size || unit === 'second') {
			return relativeFormat.format(Math.trunc(seconds / size), unit);
		}
	}
	return '—';
}

export function formatDateTime(value: DateLike): string {
	const date = toDate(value);
	if (!date) return '—';
	return date.toLocaleString('en', {
		year: 'numeric',
		month: 'short',
		day: 'numeric',
		hour: '2-digit',
		minute: '2-digit'
	});
}

const BYTE_UNITS = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'];

export function formatBytes(bytes: number | null | undefined, digits = 1): string {
	if (bytes === null || bytes === undefined || !Number.isFinite(bytes)) return '—';
	let value = Math.max(0, bytes);
	let unit = 0;
	while (value >= 1024 && unit < BYTE_UNITS.length - 1) {
		value /= 1024;
		unit++;
	}
	return `${value.toFixed(unit === 0 ? 0 : digits)} ${BYTE_UNITS[unit]}`;
}

export function formatPercent(value: number | null | undefined, digits = 1): string {
	if (value === null || value === undefined || !Number.isFinite(value)) return '—';
	return `${value.toFixed(digits)}%`;
}

/** 93784 -> "1d 2h 3m". */
export function formatUptime(totalSeconds: number): string {
	let seconds = Math.max(0, Math.floor(totalSeconds));
	const days = Math.floor(seconds / 86_400);
	seconds -= days * 86_400;
	const hours = Math.floor(seconds / 3_600);
	seconds -= hours * 3_600;
	const minutes = Math.floor(seconds / 60);
	const parts: string[] = [];
	if (days) parts.push(`${days}d`);
	if (hours || days) parts.push(`${hours}h`);
	parts.push(`${minutes}m`);
	return parts.join(' ');
}

export function initials(nameOrEmail: string | null | undefined): string {
	const source = (nameOrEmail ?? '').trim();
	if (!source) return '?';
	const words = source.split(/[\s@._-]+/).filter(Boolean);
	return ((words[0]?.[0] ?? '') + (words[1]?.[0] ?? '')).toUpperCase() || source[0].toUpperCase();
}

export function plural(count: number, singular: string, pluralForm = `${singular}s`): string {
	return `${count} ${count === 1 ? singular : pluralForm}`;
}

/** Humanise an activity verb: `app.create` -> "Create app". */
export function describeAction(action: string, resourceType: string): string {
	const [, verb = action] = action.split('.');
	const rest = action.split('.').slice(2).join(' ');
	const label = [verb, rest].filter(Boolean).join(' ');
	return `${label.charAt(0).toUpperCase()}${label.slice(1)} ${resourceType}`.trim();
}
