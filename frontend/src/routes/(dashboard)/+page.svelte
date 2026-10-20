<script lang="ts">
	import { withConnection } from '#lib/api/resource.svelte.ts';
	import ResourceLifecycle from '#lib/components/shared/ResourceLifecycle.svelte';
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { invalidateAll } from '#lib/api/resource.svelte.ts';
	import PageHeader from '#lib/components/shared/PageHeader.svelte';
	import StatusBadge from '#lib/components/shared/StatusBadge.svelte';
	import EmptyState from '#lib/components/shared/EmptyState.svelte';
	import ResourceMeter from '#lib/components/shared/ResourceMeter.svelte';
	import ActivityList from '#lib/components/shared/ActivityList.svelte';
	import SummaryCard from '#lib/components/dashboard/SummaryCard.svelte';
	import CreateAppDialog from '#lib/components/applications/CreateAppDialog.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import { plural } from '#lib/helpers/format.ts';
	import { preferences } from '#lib/stores/preferences.svelte.ts';
	import {
		ActivityIcon,
		BoxesIcon,
		CpuIcon,
		DatabaseIcon,
		GlobeIcon,
		PlusIcon,
		RefreshCwIcon,
		SearchIcon,
		ServerIcon
	} from '#lib/icons.ts';
	import type { PageProps } from './$types';

	let { data: routeData }: PageProps = $props();
	const data = $derived({
		...withConnection(routeData),
		apps: routeData.appsResource.promise,
		services: routeData.servicesResource.promise,
		activity: routeData.activityResource.promise,
		metrics: routeData.metricsResource.promise
	});

	let query = $state('');
	let createOpen = $state(false);
	let refreshing = $state(false);

	const q = $derived(query.trim().toLowerCase());

	async function onAppCreateStarted(jobId: string) {
		await goto(`/apps?job=${encodeURIComponent(jobId)}`, { invalidateAll: true });
	}

	async function refresh() {
		if (refreshing) return;
		refreshing = true;
		try {
			await invalidateAll();
		} finally {
			refreshing = false;
		}
	}

	onMount(() => {
		const timer = setInterval(() => {
			if (preferences.dashboardAutoRefresh && document.visibilityState === 'visible')
				void refresh();
		}, 15_000);
		return () => clearInterval(timer);
	});
</script>

<ResourceLifecycle
	resources={[
		routeData.appsResource,
		routeData.servicesResource,
		routeData.activityResource,
		routeData.metricsResource
	]}
/>

<svelte:head><title>Dashboard · Dokku Control Panel</title></svelte:head>

<PageHeader title="Dashboard" description="Overview of your applications and services">
	{#snippet actions()}
		<div class="relative">
			<SearchIcon
				class="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground"
			/>
			<Input
				bind:value={query}
				type="search"
				placeholder="Filter apps & services…"
				aria-label="Filter apps and services"
				class="h-8 w-52 pl-8"
			/>
		</div>
		<Button
			variant="outline"
			size="lg"
			onclick={refresh}
			disabled={refreshing}
			aria-label="Refresh"
		>
			<RefreshCwIcon class={refreshing ? 'animate-spin' : ''} />
			<span class="hidden sm:inline">Refresh</span>
		</Button>
		<Button size="lg" onclick={() => (createOpen = true)}>
			<PlusIcon /> Create application
		</Button>
	{/snippet}
</PageHeader>

<!-- Summary cards -->
<section aria-label="Summary" class="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
	{#await data.apps}
		<SummaryCard label="Applications" icon={BoxesIcon} loading />
	{:then res}
		{#if res.ok}
			{@const apps = res.data ?? []}
			{@const running = apps.filter((a) => a.status === 'running').length}
			<SummaryCard
				label="Applications"
				icon={BoxesIcon}
				value={apps.length}
				hint="{running} running · {apps.length - running} not running"
				href="/apps"
				linkLabel="View applications"
			/>
		{:else}
			<SummaryCard
				label="Applications"
				icon={BoxesIcon}
				tone="red"
				value="—"
				hint="Unavailable"
				href="/apps"
			/>
		{/if}
	{/await}

	{#await data.services}
		<SummaryCard label="Services" icon={DatabaseIcon} tone="green" loading />
	{:then res}
		{#if res.ok}
			{@const services = res.data ?? []}
			{@const counts = services.reduce<Record<string, number>>((acc, s) => {
				acc[s.plugin] = (acc[s.plugin] ?? 0) + 1;
				return acc;
			}, {})}
			{@const byPlugin = Object.entries(counts)}
			<SummaryCard
				label="Services"
				icon={DatabaseIcon}
				tone="green"
				value={services.length}
				hint={byPlugin.length
					? byPlugin.map(([plugin, count]) => `${count} ${plugin}`).join(' · ')
					: 'No datastores yet'}
				href="/services"
				linkLabel="View services"
			/>
		{:else}
			<SummaryCard
				label="Services"
				icon={DatabaseIcon}
				tone="red"
				value="—"
				hint="Unavailable"
				href="/services"
			/>
		{/if}
	{/await}

	<SummaryCard
		label="Server"
		icon={ServerIcon}
		tone="amber"
		value={data.server.connected === null
			? 'Checking…'
			: data.server.connected
				? 'Online'
				: 'Offline'}
		hint={data.server.connected === null
			? 'Connecting to server…'
			: data.server.connected
				? `Dokku ${data.server.dokkuVersion} · ${plural((data.server.plugins ?? []).filter((p) => p.enabled).length, 'plugin')}`
				: (data.server.error ?? 'Cannot reach Dokku')}
		href="/servers"
		linkLabel="Server details"
	/>

	{#await data.metrics}
		<SummaryCard label="System resources" icon={CpuIcon} tone="sky" loading />
	{:then res}
		{#if res.ok && res.data}
			{@const disk = (res.data.disks ?? [])[0]}
			<SummaryCard
				label="System resources"
				icon={CpuIcon}
				tone="sky"
				value="{res.data.cpu?.cores ?? 0} cores"
				href="/servers"
				linkLabel="Resource details"
			>
				<ResourceMeter size="sm" label="CPU" percent={res.data.cpu?.usagePercent ?? 0} />
				<ResourceMeter size="sm" label="Memory" percent={res.data.memory?.usedPercent ?? 0} />
				{#if disk}
					<ResourceMeter size="sm" label="Disk ({disk.mount})" percent={disk.usedPercent} />
				{/if}
			</SummaryCard>
		{:else}
			<SummaryCard
				label="System resources"
				icon={CpuIcon}
				tone={!res.ok && res.code === 'SSH_SHELL_REQUIRED' ? 'sky' : 'red'}
				value="—"
				hint={!res.ok && res.code === 'SSH_SHELL_REQUIRED' ? res.error : 'Metrics unavailable'}
			/>
		{/if}
	{/await}
</section>

<div class="grid gap-6 xl:grid-cols-3">
	<div class="space-y-6 xl:col-span-2">
		<!-- Applications -->
		<Card.Root class="gap-0 py-0">
			<Card.Header class="flex flex-row items-center justify-between border-b py-4">
				<Card.Title class="text-sm font-semibold">Applications</Card.Title>
				<a href="/apps" class="text-xs font-medium text-primary hover:underline"
					>View all applications →</a
				>
			</Card.Header>
			{#await data.apps}
				<div class="divide-y">
					{#each { length: 4 }}
						<div class="flex items-center gap-3 px-4 py-3.5">
							<Skeleton class="size-9 rounded-lg" />
							<div class="flex-1 space-y-2">
								<Skeleton class="h-3.5 w-40" /><Skeleton class="h-3 w-56" />
							</div>
							<Skeleton class="h-5 w-16" />
						</div>
					{/each}
				</div>
			{:then res}
				{@const apps = res.ok ? (res.data ?? []) : []}
				{#if !res.ok}
					<EmptyState
						bare
						tone="danger"
						icon={BoxesIcon}
						title="Couldn't load applications"
						description={res.error}
					>
						<Button variant="outline" onclick={refresh}><RefreshCwIcon /> Try again</Button>
					</EmptyState>
				{:else if apps.length === 0}
					<EmptyState
						bare
						icon={BoxesIcon}
						title="No applications yet"
						description="Create your first application, then deploy to it with git push."
					>
						<Button onclick={() => (createOpen = true)}><PlusIcon /> Create application</Button>
					</EmptyState>
				{:else}
					{@const rows = apps
						.filter((a) => !q || a.name.includes(q) || (a.domains ?? []).some((d) => d.includes(q)))
						.slice(0, 6)}
					{#if rows.length === 0}
						<p class="px-4 py-8 text-center text-xs text-muted-foreground">
							No applications match “{query}”.
						</p>
					{:else}
						<ul class="divide-y">
							{#each rows as app (app.name)}
								{@const domains = app.domains ?? []}
								<li>
									<a
										href="/apps/{encodeURIComponent(app.name)}"
										class="flex items-center gap-3 px-4 py-3 transition-colors hover:bg-muted/40"
									>
										<span
											class="flex size-9 shrink-0 items-center justify-center rounded-lg bg-primary/12 text-primary"
										>
											<BoxesIcon class="size-4" />
										</span>
										<span class="min-w-0 flex-1">
											<span class="block truncate text-[0.8125rem] font-medium">{app.name}</span>
											<span
												class="flex items-center gap-1.5 truncate text-xs text-muted-foreground"
											>
												<GlobeIcon class="size-3 shrink-0" />
												{domains[0] ?? 'No domain'}
											</span>
										</span>
										<span class="hidden text-xs text-muted-foreground sm:block">
											{plural(domains.length, 'domain')}
										</span>
										<StatusBadge status={app.status} />
									</a>
								</li>
							{/each}
						</ul>
					{/if}
				{/if}
			{/await}
		</Card.Root>

		<!-- Services -->
		<Card.Root class="gap-0 py-0">
			<Card.Header class="flex flex-row items-center justify-between border-b py-4">
				<Card.Title class="text-sm font-semibold">Services</Card.Title>
				<a href="/services" class="text-xs font-medium text-primary hover:underline"
					>View all services →</a
				>
			</Card.Header>
			{#await data.services}
				<div class="divide-y">
					{#each { length: 2 }}
						<div class="flex items-center gap-3 px-4 py-3.5">
							<Skeleton class="size-9 rounded-lg" />
							<div class="flex-1 space-y-2">
								<Skeleton class="h-3.5 w-32" /><Skeleton class="h-3 w-20" />
							</div>
						</div>
					{/each}
				</div>
			{:then res}
				{@const services = res.ok ? (res.data ?? []) : []}
				{#if !res.ok}
					<EmptyState
						bare
						tone="warning"
						icon={DatabaseIcon}
						title="Services unavailable"
						description={res.error}
					/>
				{:else if services.length === 0}
					<EmptyState
						bare
						icon={DatabaseIcon}
						title="No datastores"
						description="Postgres, Redis, MySQL and MariaDB services appear here once their Dokku plugins are installed and a service is created."
					>
						<Button variant="outline" href="/services">Manage services</Button>
					</EmptyState>
				{:else}
					{@const rows = services.filter((s) => !q || s.name.includes(q) || s.plugin.includes(q))}
					{#if rows.length === 0}
						<p class="px-4 py-8 text-center text-xs text-muted-foreground">
							No services match “{query}”.
						</p>
					{:else}
						<ul class="divide-y">
							{#each rows as service (service.plugin + service.name)}
								<li>
									<a
										href="/services/{service.plugin}/{encodeURIComponent(service.name)}"
										class="flex items-center gap-3 px-4 py-3 transition-colors hover:bg-muted/40"
									>
										<span
											class="flex size-9 shrink-0 items-center justify-center rounded-lg bg-success/12 text-success"
										>
											<DatabaseIcon class="size-4" />
										</span>
										<span class="min-w-0 flex-1 truncate text-[0.8125rem] font-medium"
											>{service.name}</span
										>
										<StatusBadge status="unknown" label={service.plugin} plain />
									</a>
								</li>
							{/each}
						</ul>
					{/if}
				{/if}
			{/await}
		</Card.Root>
	</div>

	<!-- Recent activity -->
	<Card.Root class="gap-0 py-0 xl:self-start">
		<Card.Header class="flex flex-row items-center justify-between border-b py-4">
			<Card.Title class="text-sm font-semibold">Recent activity</Card.Title>
			<a href="/activity" class="text-xs font-medium text-primary hover:underline">View all →</a>
		</Card.Header>
		<Card.Content class="px-4 py-0">
			{#await data.activity}
				<div class="space-y-4 py-4">
					{#each { length: 4 }}
						<div class="flex gap-3">
							<Skeleton class="size-7 rounded-md" />
							<div class="flex-1 space-y-2">
								<Skeleton class="h-3.5 w-3/4" /><Skeleton class="h-3 w-1/2" />
							</div>
						</div>
					{/each}
				</div>
			{:then res}
				{#if res.ok}
					<ActivityList entries={res.data} compact />
				{:else}
					<EmptyState
						bare
						tone="danger"
						icon={ActivityIcon}
						title="Couldn't load activity"
						description={res.error}
					/>
				{/if}
			{/await}
		</Card.Content>
	</Card.Root>
</div>

<CreateAppDialog bind:open={createOpen} onStarted={onAppCreateStarted} />
