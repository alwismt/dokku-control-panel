<script lang="ts">
	import { invalidate } from '#lib/api/resource.svelte.ts';
	import EmptyState from '#lib/components/shared/EmptyState.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import { formatBytes, formatUptime } from '#lib/helpers/format.ts';
	import { serviceDetailRows } from '#lib/helpers/service-details.ts';
	import { BoxesIcon, InfoIcon, RefreshCwIcon, ServerIcon } from '#lib/icons.ts';
	import type { PageProps } from './$types';
	import type { ResolvedRouteData } from '#lib/api/resource.svelte.ts';

	let { data }: { data: ResolvedRouteData<PageProps['data']> } = $props();

	const service = $derived(data.service);
	const host = $derived(data.host);
	const isHost = $derived(data.isHost);
	const details = $derived(service ? serviceDetailRows(service) : []);

	let refreshing = $state(false);

	async function refresh() {
		refreshing = true;
		try {
			await invalidate('app:service');
		} finally {
			refreshing = false;
		}
	}

	function formatCpuNSec(n: number | null | undefined): string {
		if (n == null || !Number.isFinite(n)) return '—';
		const seconds = n / 1e9;
		if (seconds < 1) return `${(seconds * 1000).toFixed(0)} ms (total)`;
		if (seconds < 60) return `${seconds.toFixed(1)} s (total)`;
		return `${formatUptime(Math.floor(seconds))} CPU time`;
	}
</script>

{#if isHost && host}
	<div class="space-y-4">
		<div class="flex justify-end">
			<Button
				variant="outline"
				size="sm"
				onclick={refresh}
				disabled={refreshing}
				aria-label="Refresh status"
			>
				<RefreshCwIcon class={refreshing ? 'animate-spin' : ''} /> Refresh status
			</Button>
		</div>

		<div class="grid gap-6 xl:grid-cols-3">
			<Card.Root class="gap-0 py-0 xl:col-span-2">
				<Card.Header class="border-b py-4">
					<Card.Title class="flex items-center gap-2 text-sm font-semibold">
						<InfoIcon class="size-4 text-muted-foreground" /> Service details
					</Card.Title>
					<Card.Description class="text-xs">
						Host-installed PostgreSQL discovered via SSH (pg_lsclusters / systemd). No database
						credentials are used.
					</Card.Description>
				</Card.Header>
				<Card.Content class="px-4 py-0">
					<dl class="divide-y text-xs">
						<div class="grid gap-1 py-3 sm:grid-cols-3 sm:gap-4">
							<dt class="text-muted-foreground">Installation type</dt>
							<dd class="font-mono sm:col-span-2">Host Installed</dd>
						</div>
						<div class="grid gap-1 py-3 sm:grid-cols-3 sm:gap-4">
							<dt class="text-muted-foreground">Version</dt>
							<dd class="font-mono sm:col-span-2">{host.version}</dd>
						</div>
						<div class="grid gap-1 py-3 sm:grid-cols-3 sm:gap-4">
							<dt class="text-muted-foreground">Status</dt>
							<dd class="font-mono sm:col-span-2">
								{host.status}{host.rawStatus && host.rawStatus !== host.status
									? ` (${host.rawStatus})`
									: ''}
							</dd>
						</div>
						<div class="grid gap-1 py-3 sm:grid-cols-3 sm:gap-4">
							<dt class="text-muted-foreground">Port</dt>
							<dd class="font-mono sm:col-span-2">{host.port ?? '—'}</dd>
						</div>
						<div class="grid gap-1 py-3 sm:grid-cols-3 sm:gap-4">
							<dt class="text-muted-foreground">Cluster</dt>
							<dd class="font-mono sm:col-span-2">{host.cluster}</dd>
						</div>
						<div class="grid gap-1 py-3 sm:grid-cols-3 sm:gap-4">
							<dt class="text-muted-foreground">Data directory</dt>
							<dd class="font-mono break-all sm:col-span-2">{host.dataDirectory ?? '—'}</dd>
						</div>
						<div class="grid gap-1 py-3 sm:grid-cols-3 sm:gap-4">
							<dt class="text-muted-foreground">Service name</dt>
							<dd class="font-mono break-all sm:col-span-2">{host.serviceName}</dd>
						</div>
						{#if host.owner}
							<div class="grid gap-1 py-3 sm:grid-cols-3 sm:gap-4">
								<dt class="text-muted-foreground">Owner</dt>
								<dd class="font-mono sm:col-span-2">{host.owner}</dd>
							</div>
						{/if}
						{#if host.logFile}
							<div class="grid gap-1 py-3 sm:grid-cols-3 sm:gap-4">
								<dt class="text-muted-foreground">Log file</dt>
								<dd class="font-mono break-all sm:col-span-2">{host.logFile}</dd>
							</div>
						{/if}
						{#if host.clientVersion}
							<div class="grid gap-1 py-3 sm:grid-cols-3 sm:gap-4">
								<dt class="text-muted-foreground">Client (psql)</dt>
								<dd class="font-mono sm:col-span-2">
									{host.clientVersion}
									<span class="text-muted-foreground"> — not necessarily the server version</span>
								</dd>
							</div>
						{/if}
					</dl>
				</Card.Content>
			</Card.Root>

			<Card.Root class="gap-0 self-start py-0">
				<Card.Header class="border-b py-4">
					<Card.Title class="flex items-center gap-2 text-sm font-semibold">
						<ServerIcon class="size-4 text-muted-foreground" /> Runtime
					</Card.Title>
					<Card.Description class="text-xs">From systemd when available.</Card.Description>
				</Card.Header>
				<Card.Content class="px-4 py-0">
					<dl class="divide-y text-xs">
						<div class="grid gap-1 py-3 sm:grid-cols-2 sm:gap-4">
							<dt class="text-muted-foreground">Memory</dt>
							<dd class="font-mono">{formatBytes(host.memoryBytes)}</dd>
						</div>
						<div class="grid gap-1 py-3 sm:grid-cols-2 sm:gap-4">
							<dt class="text-muted-foreground">CPU</dt>
							<dd class="font-mono">{formatCpuNSec(host.cpuUsageNSec)}</dd>
						</div>
						<div class="grid gap-1 py-3 sm:grid-cols-2 sm:gap-4">
							<dt class="text-muted-foreground">Uptime</dt>
							<dd class="font-mono">
								{host.uptimeSeconds != null ? formatUptime(host.uptimeSeconds) : '—'}
							</dd>
						</div>
						<div class="grid gap-1 py-3 sm:grid-cols-2 sm:gap-4">
							<dt class="text-muted-foreground">Can manage</dt>
							<dd class="font-mono">{host.canManage ? 'yes' : 'no'}</dd>
						</div>
					</dl>
				</Card.Content>
			</Card.Root>
		</div>
	</div>
{:else if service}
	<div class="grid gap-6 xl:grid-cols-3">
		<Card.Root class="gap-0 py-0 xl:col-span-2">
			<Card.Header class="flex flex-row items-start justify-between gap-3 border-b py-4">
				<div class="space-y-1">
					<Card.Title class="flex items-center gap-2 text-sm font-semibold">
						<InfoIcon class="size-4 text-muted-foreground" /> Service details
					</Card.Title>
					<Card.Description class="text-xs"
						>Service status, network information and storage locations.</Card.Description
					>
				</div>
				<Button
					variant="outline"
					size="sm"
					onclick={refresh}
					disabled={refreshing}
					aria-label="Refresh service details"
				>
					<RefreshCwIcon class={refreshing ? 'animate-spin' : ''} /> Refresh
				</Button>
			</Card.Header>
			<Card.Content class="px-4 py-0">
				<dl class="divide-y text-xs" aria-label="Service details">
					{#each details as { label, value } (label)}
						<div class="grid gap-1 py-3 sm:grid-cols-3 sm:gap-4">
							<dt class="text-muted-foreground">{label}</dt>
							<dd class="min-w-0 font-mono break-all sm:col-span-2">{value}</dd>
						</div>
					{/each}
				</dl>
			</Card.Content>
		</Card.Root>

		<Card.Root class="gap-0 self-start py-0">
			<Card.Header class="border-b py-4">
				<Card.Title class="flex items-center gap-2 text-sm font-semibold">
					<BoxesIcon class="size-4 text-muted-foreground" /> Linked applications
				</Card.Title>
			</Card.Header>
			{#if service.links.length === 0}
				<EmptyState
					bare
					icon={BoxesIcon}
					title="Not linked"
					description="Link this service to an app from the Settings tab to expose its connection URL."
				/>
			{:else}
				<ul class="divide-y px-4">
					{#each service.links as app (app)}
						<li>
							<a
								href="/apps/{encodeURIComponent(app)}"
								class="flex items-center gap-2 py-3 text-[0.8125rem] font-medium hover:text-primary"
							>
								<BoxesIcon class="size-3.5 text-muted-foreground" />
								{app}
							</a>
						</li>
					{/each}
				</ul>
			{/if}
		</Card.Root>
	</div>
{/if}
