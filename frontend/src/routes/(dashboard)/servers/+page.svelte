<script lang="ts">
	import { withConnection } from '#lib/api/resource.svelte.ts';
	import ResourceLifecycle from '#lib/components/shared/ResourceLifecycle.svelte';

	import { onMount } from 'svelte';
	import { refreshResources } from '#lib/api/resource.svelte.ts';
	import AddServerDialog from '#lib/components/servers/AddServerDialog.svelte';
	import PageHeader from '#lib/components/shared/PageHeader.svelte';
	import EmptyState from '#lib/components/shared/EmptyState.svelte';
	import StatusBadge from '#lib/components/shared/StatusBadge.svelte';
	import ResourceMeter from '#lib/components/shared/ResourceMeter.svelte';
	import ConfirmDialog from '#lib/components/shared/ConfirmDialog.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import { submitAction } from '#lib/helpers/actions.ts';
	import { formatBytes, formatUptime, timeAgo } from '#lib/helpers/format.ts';
	import {
		ClockIcon,
		CpuIcon,
		HardDriveIcon,
		KeyRoundIcon,
		MemoryStickIcon,
		PackageIcon,
		PlusIcon,
		RefreshCwIcon,
		ServerIcon,
		Trash2Icon
	} from '#lib/icons.ts';
	import { LOCAL_SERVER_ID } from '#lib/servers/constants.ts';
	import type { PageProps } from './$types';

	let { data: routeData }: PageProps = $props();
	const data = $derived({
		...withConnection(routeData),
		metrics: routeData.metricsResource.promise
	});

	let refreshing = $state(false);
	let auto = $state(true);
	let addOpen = $state(false);
	let deleteOpen = $state(false);
	let deleteId = $state<string | null>(null);
	let deleteName = $state('');

	async function refresh() {
		if (refreshing) return;
		refreshing = true;
		try {
			await refreshResources();
		} finally {
			refreshing = false;
		}
	}

	async function selectServer(serverId: string) {
		await submitAction('/servers?/select', { serverId });
	}

	async function confirmDelete() {
		if (!deleteId) return;
		await submitAction('/servers?/delete', { serverId: deleteId });
		deleteId = null;
	}

	onMount(() => {
		const timer = setInterval(() => {
			if (auto && document.visibilityState === 'visible') void refresh();
		}, 10_000);
		return () => clearInterval(timer);
	});

	const MODE_LABEL = {
		fixtures: 'Development fixtures',
		socket: 'Privileged executor (socket)',
		local: 'Local process',
		ssh: 'SSH remote'
	} as const;

	const activeManaged = $derived(
		data.managedServers.find((s) => s.id === data.activeServerId) ?? null
	);
</script>

<ResourceLifecycle resources={[routeData.metricsResource]} />

<svelte:head><title>Servers · Dokku Control Panel</title></svelte:head>

<PageHeader title="Servers" description="Dokku hosts this panel can manage">
	{#snippet actions()}
		<label class="flex items-center gap-2 text-xs text-muted-foreground">
			<input type="checkbox" bind:checked={auto} class="accent-[var(--primary)]" />
			Auto-refresh (10s)
		</label>
		<Button variant="outline" size="lg" onclick={refresh} disabled={refreshing}>
			<RefreshCwIcon class={refreshing ? 'animate-spin' : ''} /> Refresh
		</Button>
		<Button size="lg" onclick={() => (addOpen = true)}>
			<PlusIcon /> Add server
		</Button>
	{/snippet}
</PageHeader>

<AddServerDialog bind:open={addOpen} />

<ConfirmDialog
	bind:open={deleteOpen}
	title="Remove server?"
	description="Removes “{deleteName}” from this panel. The remote Dokku host itself is not changed."
	confirmLabel="Remove"
	destructive
	onconfirm={confirmDelete}
/>

<!-- Server list -->
<div class="grid gap-3">
	<!-- Local -->
	<Card.Root
		class="gap-0 py-0 {data.activeServerId === LOCAL_SERVER_ID ? 'ring-1 ring-primary/40' : ''}"
	>
		<Card.Header class="flex flex-row items-center gap-4 py-5">
			<div
				class="flex size-12 shrink-0 items-center justify-center rounded-xl bg-warning/15 text-warning"
			>
				<ServerIcon class="size-6" />
			</div>
			<div class="min-w-0 flex-1">
				<div class="flex flex-wrap items-center gap-2.5">
					<Card.Title class="text-base font-semibold">Local server</Card.Title>
					{#if data.activeServerId === LOCAL_SERVER_ID}
						<StatusBadge
							label={data.server.connected === null ? 'Checking…' : undefined}
							status={data.server.connected === null
								? 'pending'
								: data.server.connected
									? data.server.fixtures
										? 'fixtures'
										: 'connected'
									: 'disconnected'}
						/>
					{/if}
				</div>
				<Card.Description class="mt-1 text-xs">
					{#if data.activeServerId === LOCAL_SERVER_ID}
						{#await data.metrics}
							Reading host information…
						{:then res}
							{#if res.ok}
								{res.data.hostname} · {res.data.platform} {res.data.release}
							{:else}
								Host metrics unavailable
							{/if}
						{/await}
					{:else}
						Built-in host for this panel process
					{/if}
				</Card.Description>
			</div>
			{#if data.activeServerId === LOCAL_SERVER_ID}
				<span
					class="hidden rounded-md border bg-muted px-2 py-1 text-[0.6875rem] text-muted-foreground sm:block"
				>
					Active
				</span>
			{:else}
				<Button variant="outline" size="sm" onclick={() => selectServer(LOCAL_SERVER_ID)}>
					Switch to
				</Button>
			{/if}
		</Card.Header>
	</Card.Root>

	{#each data.managedServers as remote (remote.id)}
		{@const active = data.activeServerId === remote.id}
		<Card.Root class="gap-0 py-0 {active ? 'ring-1 ring-primary/40' : ''}">
			<Card.Header class="flex flex-row items-center gap-4 py-5">
				<div
					class="flex size-12 shrink-0 items-center justify-center rounded-xl bg-primary/15 text-primary"
				>
					<KeyRoundIcon class="size-6" />
				</div>
				<div class="min-w-0 flex-1">
					<div class="flex flex-wrap items-center gap-2.5">
						<Card.Title class="text-base font-semibold">{remote.name}</Card.Title>
						{#if active && data.server.sshCommandMode === 'dokku'}
							<span class="rounded-md border px-1.5 py-0.5 text-[0.625rem] text-muted-foreground">
								Dokku commands only
							</span>
						{:else if active && data.server.sshCommandMode === 'shell'}
							<span class="rounded-md border px-1.5 py-0.5 text-[0.625rem] text-muted-foreground">
								Shell and Dokku commands
							</span>
						{/if}
						{#if active}
							<StatusBadge
								status={data.server.connected === null
									? 'pending'
									: data.server.connected
										? 'connected'
										: 'disconnected'}
								label={data.server.connected === null ? 'Checking…' : undefined}
							/>
						{/if}
						<span
							class="rounded-md border px-1.5 py-0.5 font-mono text-[0.625rem] text-muted-foreground"
						>
							{remote.authType === 'privateKey' ? 'SSH key' : 'SSH password'}
						</span>
					</div>
					<Card.Description class="mt-1 truncate font-mono text-xs">
						{remote.username}@{remote.host}:{remote.port}
					</Card.Description>
					{#if active}
						<div class="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-[0.6875rem] text-muted-foreground">
							<span>
								SSH response:
								{data.server.sshResponseMs === null
									? 'not available'
									: `${data.server.sshResponseMs} ms`}
								{#if data.server.sshCheckedAt}
									· checked {timeAgo(data.server.sshCheckedAt)}
								{/if}
							</span>
							{#if data.server.sshSessions}
								<span>
									SSH sessions: {data.server.sshSessions.active}/{data.server.sshSessions.limit} active
									· {data.server.sshSessions.waiting} waiting · last queue {data.server.sshSessions
										.lastQueueWaitMs} ms
								</span>
							{/if}
						</div>
					{/if}
				</div>
				<div class="flex shrink-0 items-center gap-2">
					{#if active}
						<span
							class="hidden rounded-md border bg-muted px-2 py-1 text-[0.6875rem] text-muted-foreground sm:block"
						>
							Active
						</span>
					{:else}
						<Button variant="outline" size="sm" onclick={() => selectServer(remote.id)}>
							Switch to
						</Button>
					{/if}
					<Button
						variant="ghost"
						size="icon"
						aria-label="Remove {remote.name}"
						onclick={() => {
							deleteId = remote.id;
							deleteName = remote.name;
							deleteOpen = true;
						}}
					>
						<Trash2Icon class="size-4 text-muted-foreground" />
					</Button>
				</div>
			</Card.Header>
		</Card.Root>
	{/each}
</div>

<div class="grid gap-6 lg:grid-cols-2">
	<!-- CPU -->
	<Card.Root class="gap-0 py-0">
		<Card.Header class="border-b py-4">
			<Card.Title class="flex items-center gap-2 text-sm font-semibold">
				<CpuIcon class="size-4 text-muted-foreground" /> Processor
			</Card.Title>
		</Card.Header>
		<Card.Content class="space-y-4 py-5">
			{#await data.metrics}
				<Skeleton class="h-4 w-full" /><Skeleton class="h-3 w-2/3" />
			{:then res}
				{#if res.ok}
					<ResourceMeter label="CPU usage" percent={res.data.cpu.usagePercent} icon={CpuIcon} />
					<dl class="grid grid-cols-2 gap-3 text-xs">
						<div>
							<dt class="text-muted-foreground">Cores</dt>
							<dd class="mt-0.5 font-medium tabular-nums">{res.data.cpu.cores}</dd>
						</div>
						<div>
							<dt class="text-muted-foreground">Load average (1 / 5 / 15m)</dt>
							<dd class="mt-0.5 font-mono tabular-nums">{res.data.loadAverage.join(' / ')}</dd>
						</div>
						<div class="col-span-2">
							<dt class="text-muted-foreground">Model</dt>
							<dd class="mt-0.5 truncate">{res.data.cpu.model}</dd>
						</div>
					</dl>
				{:else}
					<EmptyState
						bare
						tone={res.code === 'SSH_SHELL_REQUIRED' ? 'default' : 'danger'}
						icon={CpuIcon}
						title={res.code === 'SSH_SHELL_REQUIRED'
							? 'Metrics require shell access'
							: 'Metrics unavailable'}
						description={res.error}
					/>
				{/if}
			{/await}
		</Card.Content>
	</Card.Root>

	<!-- Memory -->
	<Card.Root class="gap-0 py-0">
		<Card.Header class="border-b py-4">
			<Card.Title class="flex items-center gap-2 text-sm font-semibold">
				<MemoryStickIcon class="size-4 text-muted-foreground" /> Memory
			</Card.Title>
		</Card.Header>
		<Card.Content class="space-y-4 py-5">
			{#await data.metrics}
				<Skeleton class="h-4 w-full" /><Skeleton class="h-3 w-2/3" />
			{:then res}
				{#if res.ok}
					<ResourceMeter
						label="Memory used"
						percent={res.data.memory.usedPercent}
						icon={MemoryStickIcon}
						detail="{formatBytes(res.data.memory.usedBytes)} of {formatBytes(
							res.data.memory.totalBytes
						)}"
					/>
					<dl class="grid grid-cols-2 gap-3 text-xs">
						<div>
							<dt class="text-muted-foreground">Total</dt>
							<dd class="mt-0.5 font-medium tabular-nums">
								{formatBytes(res.data.memory.totalBytes)}
							</dd>
						</div>
						<div>
							<dt class="text-muted-foreground">Available</dt>
							<dd class="mt-0.5 font-medium tabular-nums">
								{formatBytes(res.data.memory.availableBytes)}
							</dd>
						</div>
					</dl>
				{:else}
					<EmptyState
						bare
						tone={res.code === 'SSH_SHELL_REQUIRED' ? 'default' : 'danger'}
						icon={MemoryStickIcon}
						title={res.code === 'SSH_SHELL_REQUIRED'
							? 'Metrics require shell access'
							: 'Metrics unavailable'}
						description={res.error}
					/>
				{/if}
			{/await}
		</Card.Content>
	</Card.Root>

	<!-- Disks -->
	<Card.Root class="gap-0 py-0">
		<Card.Header class="border-b py-4">
			<Card.Title class="flex items-center gap-2 text-sm font-semibold">
				<HardDriveIcon class="size-4 text-muted-foreground" /> Storage
			</Card.Title>
		</Card.Header>
		<Card.Content class="space-y-5 py-5">
			{#await data.metrics}
				<Skeleton class="h-4 w-full" /><Skeleton class="h-3 w-2/3" />
			{:then res}
				{#if res.ok}
					{#each res.data.disks as disk (disk.mount)}
						<div class="space-y-1">
							<ResourceMeter
								label={disk.mount}
								percent={disk.usedPercent}
								icon={HardDriveIcon}
								detail="{formatBytes(disk.usedBytes)} of {formatBytes(
									disk.totalBytes
								)} · {disk.filesystem}"
							/>
						</div>
					{:else}
						<p class="text-xs text-muted-foreground">
							No disk information is available on this platform.
						</p>
					{/each}
				{:else}
					<EmptyState
						bare
						tone={res.code === 'SSH_SHELL_REQUIRED' ? 'default' : 'danger'}
						icon={HardDriveIcon}
						title={res.code === 'SSH_SHELL_REQUIRED'
							? 'Metrics require shell access'
							: 'Metrics unavailable'}
						description={res.error}
					/>
				{/if}
			{/await}
		</Card.Content>
	</Card.Root>

	<!-- Host + Dokku -->
	<Card.Root class="gap-0 py-0">
		<Card.Header class="border-b py-4">
			<Card.Title class="flex items-center gap-2 text-sm font-semibold">
				<ClockIcon class="size-4 text-muted-foreground" /> Host &amp; Dokku
			</Card.Title>
		</Card.Header>
		<Card.Content class="px-4 py-0">
			<dl class="divide-y text-xs">
				<div class="flex items-center justify-between py-3">
					<dt class="text-muted-foreground">Active server</dt>
					<dd class="truncate font-medium">
						{activeManaged?.name ?? 'Local server'}
					</dd>
				</div>
				<div class="flex items-center justify-between py-3">
					<dt class="text-muted-foreground">Dokku version</dt>
					<dd class="font-mono">{data.server.dokkuVersion ?? '—'}</dd>
				</div>
				<div class="flex items-center justify-between py-3">
					<dt class="text-muted-foreground">Command backend</dt>
					<dd>{MODE_LABEL[data.executorMode]}</dd>
				</div>
				{#await data.metrics then res}
					{#if res.ok}
						<div class="flex items-center justify-between py-3">
							<dt class="text-muted-foreground">Uptime</dt>
							<dd class="tabular-nums">{formatUptime(res.data.uptimeSeconds)}</dd>
						</div>
						<div class="flex items-center justify-between py-3">
							<dt class="text-muted-foreground">Metrics collected</dt>
							<dd>{timeAgo(res.data.collectedAt)}</dd>
						</div>
					{/if}
				{/await}
			</dl>
		</Card.Content>
	</Card.Root>
</div>

<!-- Plugins -->
<Card.Root class="gap-0 py-0">
	<Card.Header class="border-b py-4">
		<Card.Title class="flex items-center gap-2 text-sm font-semibold">
			<PackageIcon class="size-4 text-muted-foreground" /> Dokku plugins
		</Card.Title>
		<Card.Description class="text-xs">
			Capabilities such as TLS and datastores depend on these plugins on the active server.
		</Card.Description>
	</Card.Header>
	{#if data.server.connected === null}
		<div aria-label="Loading plugins" class="space-y-3 p-4">
			<Skeleton class="h-4 w-1/2" /><Skeleton class="h-4 w-2/3" />
		</div>
	{:else if (data.server.plugins ?? []).length === 0}
		<EmptyState
			bare
			icon={PackageIcon}
			title={data.server.connected ? 'No plugins reported' : 'Dokku is unreachable'}
			description={data.server.error ?? 'Dokku did not return a plugin list.'}
		/>
	{:else}
		<ul class="grid divide-y sm:grid-cols-2 sm:divide-y-0">
			{#each data.server.plugins ?? [] as plugin (plugin.name)}
				<li class="flex items-center justify-between gap-3 border-b px-4 py-3 sm:odd:border-r">
					<div class="min-w-0">
						<p class="truncate font-mono text-[0.8125rem] font-medium">{plugin.name}</p>
						<p class="truncate text-xs text-muted-foreground">{plugin.description}</p>
					</div>
					<div class="flex shrink-0 items-center gap-2">
						<span class="font-mono text-[0.6875rem] text-muted-foreground">{plugin.version}</span>
						<StatusBadge status={plugin.enabled ? 'enabled' : 'disabled'} plain />
					</div>
				</li>
			{/each}
		</ul>
	{/if}
</Card.Root>
