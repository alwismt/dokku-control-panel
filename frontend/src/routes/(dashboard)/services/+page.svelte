<script lang="ts">
	import { withConnection } from '#lib/api/resource.svelte.ts';
	import ResourceLifecycle from '#lib/components/shared/ResourceLifecycle.svelte';
	import { okSettled, failSettled } from '#lib/api/settle.ts';

	import { refreshResources } from '#lib/api/resource.svelte.ts';
	import PageHeader from '#lib/components/shared/PageHeader.svelte';
	import EmptyState from '#lib/components/shared/EmptyState.svelte';
	import StatusBadge from '#lib/components/shared/StatusBadge.svelte';
	import CreateServiceDialog from '#lib/components/services/CreateServiceDialog.svelte';
	import OperationProgress from '#lib/components/shared/OperationProgress.svelte';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { plural } from '#lib/helpers/format.ts';
	import { DatabaseIcon, PlusIcon, RefreshCwIcon, SearchIcon, ServerIcon } from '#lib/icons.ts';
	import type { PageProps } from './$types';
	import type { ServiceListItem, OperationJobSnapshot, HostServiceView } from '#lib/api/types.ts';

	let { data: routeData }: PageProps = $props();
	const data = $derived({
		...withConnection(routeData),
		services: routeData.listResource.promise.then(
			(r) => okSettled(r.services),
			(e) => failSettled<ServiceListItem[]>(e)
		),
		activeJobs: routeData.listResource.promise.then(
			(r) => okSettled(r.jobs),
			(e) => failSettled<OperationJobSnapshot[]>(e)
		),
		plugins: okSettled<string[]>([]),
		hostServices: okSettled<HostServiceView[]>([])
	});

	/** All creatable datastore types — missing plugins are installed on create. */
	const ALL_PLUGINS = ['postgres', 'redis', 'mysql', 'mariadb'] as const;

	let query = $state('');
	let createOpen = $state(false);
	let refreshing = $state(false);
	/** Extra job ids started this session (before load refresh). */
	let sessionJobIds = $state<string[]>([]);
	let dismissedJobIds = $state<string[]>([]);

	const q = $derived(query.trim().toLowerCase());

	async function refresh() {
		refreshing = true;
		try {
			await refreshResources('services:list', true);
		} finally {
			refreshing = false;
		}
	}

	function matches(
		service: Pick<ServiceListItem, 'name' | 'plugin' | 'cluster' | 'version'>
	): boolean {
		if (!q) return true;
		return (
			service.name.includes(q) ||
			service.plugin.includes(q) ||
			(service.cluster?.includes(q) ?? false) ||
			(service.version?.includes(q) ?? false)
		);
	}

	function onProvisionStarted(jobId: string) {
		dismissedJobIds = dismissedJobIds.filter((id) => id !== jobId);
		sessionJobIds = [...new Set([jobId, ...sessionJobIds])];
	}

	function dismissJob(jobId: string) {
		dismissedJobIds = [...dismissedJobIds, jobId];
		sessionJobIds = sessionJobIds.filter((id) => id !== jobId);
	}
</script>

<ResourceLifecycle resources={[routeData.listResource]} />

<svelte:head><title>Services · Dokku Control Panel</title></svelte:head>

<PageHeader
	title="Services"
	description="Dokku-managed datastores and host-installed services (PostgreSQL)"
>
	{#snippet actions()}
		<Button
			variant="outline"
			size="lg"
			onclick={refresh}
			disabled={refreshing}
			aria-label="Refresh"
		>
			<RefreshCwIcon class={refreshing ? 'animate-spin' : ''} />
		</Button>
		<Button size="lg" onclick={() => (createOpen = true)}>
			<PlusIcon /> Create service
		</Button>
	{/snippet}
</PageHeader>

{#if routeData.listResource.error && routeData.listResource.value}
	<p
		role="status"
		class="rounded-lg border border-warning/30 bg-warning/5 px-4 py-2 text-sm text-muted-foreground"
	>
		Could not refresh services. Showing the last loaded results.
	</p>
{/if}

<div class="relative sm:w-72">
	<SearchIcon
		class="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground"
	/>
	<Input
		bind:value={query}
		type="search"
		placeholder="Search services…"
		aria-label="Search services"
		class="h-8 pl-8"
	/>
</div>

{#await data.activeJobs then activeJobs}
	{@const serverJobs = activeJobs.ok ? activeJobs.data : []}
	{@const jobIds = [
		...new Set([
			...sessionJobIds,
			...(data.jobId ? [data.jobId] : []),
			...serverJobs.map((j) => j.id)
		])
	].filter((id) => !dismissedJobIds.includes(id))}
	{#if jobIds.length > 0}
		<div class="space-y-3">
			{#each jobIds as jobId (jobId)}
				<OperationProgress
					{jobId}
					initial={serverJobs.find((j) => j.id === jobId) ?? null}
					onDismiss={() => dismissJob(jobId)}
				/>
			{/each}
		</div>
	{/if}
{/await}

{#await Promise.all([data.plugins, data.services, data.hostServices])}
	<div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
		{#each { length: 3 }}
			<div class="space-y-4 rounded-xl border bg-card p-4">
				<div class="flex gap-3">
					<Skeleton class="size-10 rounded-lg" />
					<div class="flex-1 space-y-2">
						<Skeleton class="h-4 w-28" /><Skeleton class="h-5 w-16" />
					</div>
				</div>
				<Skeleton class="h-3 w-40" />
			</div>
		{/each}
	</div>
{:then [plugins, services, hostServices]}
	{@const dokkuDisconnected = !services.ok && services.disconnected}
	{@const hostDisconnected = !hostServices.ok && hostServices.disconnected}
	{@const bothFailed = !services.ok && !hostServices.ok}

	{#if bothFailed && (dokkuDisconnected || hostDisconnected)}
		<EmptyState
			tone="danger"
			icon={DatabaseIcon}
			title="Dokku is unreachable"
			description={services.error || hostServices.error}
		>
			<Button variant="outline" onclick={refresh}><RefreshCwIcon /> Try again</Button>
		</EmptyState>
	{:else}
		<section class="space-y-3">
			<div class="flex items-center gap-2">
				<h2 class="text-sm font-semibold tracking-tight">Dokku managed</h2>
				{#if services.ok}
					<span class="text-xs text-muted-foreground">{services.data.length}</span>
				{/if}
			</div>

			{#if !services.ok}
				<EmptyState
					tone="danger"
					icon={DatabaseIcon}
					title={services.disconnected ? 'Dokku is unreachable' : "Couldn't load Dokku services"}
					description={services.error}
				>
					<Button variant="outline" onclick={refresh}><RefreshCwIcon /> Try again</Button>
				</EmptyState>
			{:else if services.data.length === 0}
				<EmptyState
					icon={DatabaseIcon}
					title="No services yet"
					description="Create a datastore to get started. If the plugin is not installed yet, it will be installed when you create the service."
				>
					<Button onclick={() => (createOpen = true)}><PlusIcon /> Create service</Button>
				</EmptyState>
			{:else}
				{@const rows = services.data.filter(matches)}
				{#if rows.length === 0}
					<EmptyState
						icon={SearchIcon}
						title="No matching Dokku services"
						description="Try a different search term."
					/>
				{:else}
					<div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
						{#each rows as service (service.plugin + service.name)}
							<article
								class="group relative flex flex-col gap-4 rounded-xl border bg-card p-4 transition-colors hover:border-primary/40"
							>
								<div class="flex items-start gap-3">
									<div
										class="flex size-10 shrink-0 items-center justify-center rounded-lg bg-success/12 text-success"
									>
										<DatabaseIcon class="size-[1.125rem]" />
									</div>
									<div class="min-w-0 flex-1">
										<a
											href="/services/{service.plugin}/{encodeURIComponent(service.name)}"
											class="block truncate text-sm font-semibold after:absolute after:inset-0 after:content-['']"
										>
											{service.name}
										</a>
										<p class="font-mono text-[0.6875rem] text-muted-foreground">
											{service.plugin}{service.version ? ` · ${service.version}` : ''}
										</p>
									</div>
									<div class="relative z-10 flex flex-col items-end gap-1">
										<Badge variant="outline">Dokku Managed</Badge>
										{#if service.status}
											<StatusBadge
												status={service.status === 'running' ? 'running' : 'stopped'}
												label={service.status}
											/>
										{/if}
									</div>
								</div>
								<p class="text-xs text-muted-foreground">
									{service.links.length
										? `Linked to ${plural(service.links.length, 'app')}: ${service.links.join(', ')}`
										: 'Not linked to any app'}
								</p>
							</article>
						{/each}
					</div>
				{/if}
			{/if}
		</section>

		<section class="space-y-3">
			<div class="flex items-center gap-2">
				<h2 class="text-sm font-semibold tracking-tight">Host installed</h2>
				{#if hostServices.ok}
					<span class="text-xs text-muted-foreground">{hostServices.data.length}</span>
				{/if}
			</div>

			{#if !hostServices.ok}
				<EmptyState
					tone="danger"
					icon={ServerIcon}
					title={hostServices.disconnected ? 'Host is unreachable' : "Couldn't load host services"}
					description={hostServices.error}
				>
					<Button variant="outline" onclick={refresh}><RefreshCwIcon /> Try again</Button>
				</EmptyState>
			{:else if hostServices.data.length === 0}
				<EmptyState
					icon={ServerIcon}
					title="No host PostgreSQL detected"
					description="Native PostgreSQL clusters installed on the Ubuntu/Debian host will appear here when discovered via SSH."
				/>
			{:else}
				{@const rows = hostServices.data.filter(matches)}
				{#if rows.length === 0}
					<EmptyState
						icon={SearchIcon}
						title="No matching host services"
						description="Try a different search term."
					/>
				{:else}
					<div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
						{#each rows as service (service.plugin + service.name)}
							<article
								class="group relative flex flex-col gap-4 rounded-xl border bg-card p-4 transition-colors hover:border-primary/40"
							>
								<div class="flex items-start gap-3">
									<div
										class="flex size-10 shrink-0 items-center justify-center rounded-lg bg-sky-500/12 text-sky-400"
									>
										<ServerIcon class="size-[1.125rem]" />
									</div>
									<div class="min-w-0 flex-1">
										<a
											href="/services/{service.plugin}/{encodeURIComponent(service.name)}"
											class="block truncate text-sm font-semibold after:absolute after:inset-0 after:content-['']"
										>
											PostgreSQL {service.version ?? service.name}
										</a>
										<p class="font-mono text-[0.6875rem] text-muted-foreground">
											{#if service.cluster}Cluster: {service.cluster}{/if}
											{#if service.port != null}
												{service.cluster ? ' · ' : ''}Port: {service.port}
											{/if}
										</p>
									</div>
									<div class="relative z-10 flex flex-col items-end gap-1">
										<Badge variant="secondary">Host Installed</Badge>
										{#if service.status}
											<StatusBadge
												status={service.status === 'running'
													? 'running'
													: service.status === 'stopped'
														? 'stopped'
														: 'unknown'}
												label={service.status}
											/>
										{/if}
									</div>
								</div>
								<p class="text-xs text-muted-foreground">
									System service · {service.name}
								</p>
							</article>
						{/each}
					</div>
				{/if}
			{/if}
		</section>
	{/if}

	<CreateServiceDialog
		bind:open={createOpen}
		plugins={[...ALL_PLUGINS]}
		installedPlugins={plugins.ok ? plugins.data : []}
		onStarted={onProvisionStarted}
	/>
{/await}
