<script lang="ts">
	import type { Application, OperationJobSnapshot } from '#lib/api/types.ts';
	import { withConnection } from '#lib/api/resource.svelte.ts';
	import ResourceLifecycle from '#lib/components/shared/ResourceLifecycle.svelte';
	import { okSettled, failSettled } from '#lib/api/settle.ts';

	import { invalidateAll } from '#lib/api/resource.svelte.ts';
	import PageHeader from '#lib/components/shared/PageHeader.svelte';
	import EmptyState from '#lib/components/shared/EmptyState.svelte';
	import StatusBadge from '#lib/components/shared/StatusBadge.svelte';
	import AppCard from '#lib/components/applications/AppCard.svelte';
	import AppActionsMenu from '#lib/components/applications/AppActionsMenu.svelte';
	import CreateAppDialog from '#lib/components/applications/CreateAppDialog.svelte';
	import OperationProgress from '#lib/components/shared/OperationProgress.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import * as Table from '#lib/components/ui/table/index.js';
	import { preferences } from '#lib/stores/preferences.svelte.ts';
	import {
		BoxesIcon,
		LayoutGridIcon,
		ListIcon,
		LockIcon,
		PlusIcon,
		RefreshCwIcon,
		SearchIcon
	} from '#lib/icons.ts';
	import { cn } from '#lib/utils.js';
	import type { PageProps } from './$types';

	let { data: routeData }: PageProps = $props();
	const data = $derived({
		...withConnection(routeData),
		apps: routeData.listResource.promise.then(
			(r) => okSettled(r.apps),
			(e) => failSettled<Application[]>(e)
		),
		activeJobs: routeData.listResource.promise.then(
			(r) => okSettled(r.jobs),
			(e) => failSettled<OperationJobSnapshot[]>(e)
		)
	});

	// svelte-ignore state_referenced_locally
	let query = $state(data.q);
	let statusFilter = $state<'all' | 'running' | 'stopped' | 'not-deployed'>('all');
	let createOpen = $state(false);
	let refreshing = $state(false);
	let sessionJobIds = $state<string[]>([]);
	let dismissedJobIds = $state<string[]>([]);

	const FILTERS = [
		{ id: 'all', label: 'All' },
		{ id: 'running', label: 'Running' },
		{ id: 'stopped', label: 'Stopped' },
		{ id: 'not-deployed', label: 'Not deployed' }
	] as const;

	const q = $derived(query.trim().toLowerCase());

	async function refresh() {
		refreshing = true;
		try {
			await invalidateAll();
		} finally {
			refreshing = false;
		}
	}

	function onOperationStarted(jobId: string) {
		dismissedJobIds = dismissedJobIds.filter((id) => id !== jobId);
		sessionJobIds = [...new Set([jobId, ...sessionJobIds])];
	}

	function dismissJob(jobId: string) {
		dismissedJobIds = [...dismissedJobIds, jobId];
		sessionJobIds = sessionJobIds.filter((id) => id !== jobId);
	}
</script>

<ResourceLifecycle resources={[routeData.listResource]} />

<svelte:head><title>Applications · Dokku Control Panel</title></svelte:head>

<PageHeader title="Applications" description="Every Dokku app on this server">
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
		<Button size="lg" onclick={() => (createOpen = true)}><PlusIcon /> Create application</Button>
	{/snippet}
</PageHeader>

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
		<div class="mb-4 space-y-3">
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

<div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
	<div class="flex flex-1 flex-col gap-3 sm:flex-row sm:items-center">
		<div class="relative sm:w-72">
			<SearchIcon
				class="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground"
			/>
			<Input
				bind:value={query}
				type="search"
				placeholder="Search by name or domain…"
				aria-label="Search applications"
				class="h-8 pl-8"
			/>
		</div>
		<div
			role="group"
			aria-label="Filter by status"
			class="flex flex-wrap gap-1 rounded-lg border bg-card p-0.5"
		>
			{#each FILTERS as filter (filter.id)}
				<button
					type="button"
					aria-pressed={statusFilter === filter.id}
					onclick={() => (statusFilter = filter.id)}
					class={cn(
						'rounded-md px-2.5 py-1 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground',
						statusFilter === filter.id && 'bg-primary/15 text-primary'
					)}
				>
					{filter.label}
				</button>
			{/each}
		</div>
	</div>

	<div
		role="group"
		aria-label="View"
		class="flex gap-0.5 self-start rounded-lg border bg-card p-0.5"
	>
		<Button
			variant={preferences.appsView === 'cards' ? 'secondary' : 'ghost'}
			size="icon"
			aria-label="Card view"
			aria-pressed={preferences.appsView === 'cards'}
			onclick={() => {
				preferences.appsView = 'cards';
				preferences.save();
			}}
		>
			<LayoutGridIcon />
		</Button>
		<Button
			variant={preferences.appsView === 'table' ? 'secondary' : 'ghost'}
			size="icon"
			aria-label="Table view"
			aria-pressed={preferences.appsView === 'table'}
			onclick={() => {
				preferences.appsView = 'table';
				preferences.save();
			}}
		>
			<ListIcon />
		</Button>
	</div>
</div>

{#await data.apps}
	{#if preferences.appsView === 'cards'}
		<div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
			{#each { length: 6 }}
				<div class="space-y-4 rounded-xl border bg-card p-4">
					<div class="flex gap-3">
						<Skeleton class="size-10 rounded-lg" />
						<div class="flex-1 space-y-2">
							<Skeleton class="h-4 w-32" /><Skeleton class="h-5 w-20" />
						</div>
					</div>
					<Skeleton class="h-3 w-48" />
				</div>
			{/each}
		</div>
	{:else}
		<div class="space-y-2 rounded-xl border bg-card p-4">
			{#each { length: 5 }}<Skeleton class="h-9 w-full" />{/each}
		</div>
	{/if}
{:then res}
	{@const appList = res.ok ? (res.data ?? []) : []}
	{#if !res.ok}
		<EmptyState
			tone="danger"
			icon={BoxesIcon}
			title={res.disconnected ? 'Dokku is unreachable' : "Couldn't load applications"}
			description={res.error}
		>
			<Button variant="outline" onclick={refresh}><RefreshCwIcon /> Try again</Button>
		</EmptyState>
	{:else if appList.length === 0}
		<EmptyState
			icon={BoxesIcon}
			title="No applications yet"
			description="Create an application, then push your code to it with git to deploy."
		>
			<Button onclick={() => (createOpen = true)}><PlusIcon /> Create application</Button>
		</EmptyState>
	{:else}
		{@const apps = appList.filter(
			(a) =>
				(statusFilter === 'all' || a.status === statusFilter) &&
				(!q ||
					a.name.includes(q) ||
					(a.metadata?.displayName ?? '').toLowerCase().includes(q) ||
					(a.domains ?? []).some((d) => d.includes(q)))
		)}
		{#if apps.length === 0}
			<EmptyState
				icon={SearchIcon}
				title="No matching applications"
				description="Try a different search term or status filter."
			>
				<Button
					variant="outline"
					onclick={() => {
						query = '';
						statusFilter = 'all';
					}}
				>
					Clear filters
				</Button>
			</EmptyState>
		{:else if preferences.appsView === 'cards'}
			<div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
				{#each apps as app (app.name)}
					<AppCard {app} />
				{/each}
			</div>
		{:else}
			<div class="overflow-hidden rounded-xl border bg-card">
				<Table.Root>
					<Table.Header>
						<Table.Row class="hover:bg-transparent">
							<Table.Head class="pl-4">Name</Table.Head>
							<Table.Head>Status</Table.Head>
							<Table.Head class="hidden md:table-cell">Domains</Table.Head>
							<Table.Head class="hidden lg:table-cell">Processes</Table.Head>
							<Table.Head class="hidden sm:table-cell">TLS</Table.Head>
							<Table.Head class="w-12 pr-4"><span class="sr-only">Actions</span></Table.Head>
						</Table.Row>
					</Table.Header>
					<Table.Body>
						{#each apps as app (app.name)}
							<Table.Row>
								<Table.Cell class={cn('pl-4', preferences.compactTables ? 'py-1.5' : 'py-3')}>
									<a
										href="/apps/{encodeURIComponent(app.name)}"
										class="text-[0.8125rem] font-medium hover:text-primary hover:underline"
									>
										{app.name}
									</a>
								</Table.Cell>
								<Table.Cell><StatusBadge status={app.status} /></Table.Cell>
								<Table.Cell class="hidden max-w-64 truncate md:table-cell">
									{#if app.domains.length}
										{app.domains[0]}
										{#if app.domains.length > 1}
											<span class="text-muted-foreground">+{app.domains.length - 1}</span>
										{/if}
									{:else}
										<span class="text-muted-foreground">—</span>
									{/if}
								</Table.Cell>
								<Table.Cell
									class="hidden font-mono text-[0.6875rem] text-muted-foreground lg:table-cell"
								>
									{app.processes.length
										? app.processes.map((p) => `${p.type}×${p.quantity}`).join(' · ')
										: '—'}
								</Table.Cell>
								<Table.Cell class="hidden sm:table-cell">
									{#if app.sslEnabled}
										<span class="inline-flex items-center gap-1 text-success"
											><LockIcon class="size-3" /> On</span
										>
									{:else}
										<span class="text-muted-foreground">Off</span>
									{/if}
								</Table.Cell>
								<Table.Cell class="pr-4 text-right"><AppActionsMenu {app} /></Table.Cell>
							</Table.Row>
						{/each}
					</Table.Body>
				</Table.Root>
			</div>
		{/if}
	{/if}
{/await}

<CreateAppDialog bind:open={createOpen} onStarted={onOperationStarted} />
