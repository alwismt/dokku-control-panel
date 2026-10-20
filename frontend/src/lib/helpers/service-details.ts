import type { ServiceInfo } from '#lib/api/types.ts';

export interface ServiceDetailRow {
	label: string;
	value: string;
}

function reported(value: string | null | undefined): string | undefined {
	return value?.trim() && value.trim() !== '-' ? value : undefined;
}

function dockerImage(service: ServiceInfo): string {
	const details = service.details ?? {};
	const runtime = reported(details.version) ?? reported(service.version);
	if (runtime) return runtime;
	const image = reported(details.image);
	const tag = reported(details['image version']);
	if (!image) return '—';
	// The registry's port is not an image tag. Preserve already tagged/digested references.
	if (!tag || image.includes('@') || image.split('/').at(-1)?.includes(':')) return image;
	return `${image}:${tag}`;
}

const additionalFields = [
	['id', 'Container ID'],
	['image version', 'Configured image version'],
	['backend', 'Backend'],
	['definition', 'Definition'],
	['memory', 'Memory limit'],
	['shm size', 'Shared-memory limit'],
	['restart policy', 'Restart policy'],
	['log driver', 'Log driver'],
	['initial network', 'Initial network'],
	['post create network', 'Post-create network'],
	['post start network', 'Post-start network']
] as const;

export function serviceDetailRows(service: ServiceInfo): ServiceDetailRow[] {
	const details = service.details ?? {};
	const rows: ServiceDetailRow[] = [
		{ label: 'Status', value: reported(details.status) ?? reported(service.status) ?? '—' },
		{ label: 'Docker image', value: dockerImage(service) },
		{ label: 'Internal IP', value: reported(details['internal ip']) ?? '—' },
		{
			label: 'Exposed ports',
			value: Object.hasOwn(details, 'exposed ports')
				? (reported(details['exposed ports']) ?? 'Service not currently exposed')
				: '—'
		},
		{ label: 'Config directory', value: reported(details['config dir']) ?? '—' },
		{ label: 'Data directory', value: reported(details['data dir']) ?? '—' },
		{ label: 'Service directory', value: reported(details['service root']) ?? '—' }
	];
	for (const [key, label] of additionalFields) {
		const value = reported(details[key]);
		if (value) rows.push({ label, value });
	}
	return rows;
}
