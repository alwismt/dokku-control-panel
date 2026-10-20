<script lang="ts">
	import { withConnection } from '#lib/api/resource.svelte.ts';
	import ResourceLifecycle from '#lib/components/shared/ResourceLifecycle.svelte';
	import { toastEnhance } from '#lib/helpers/actions.ts';
	import ContainerLogsDialog from '#lib/components/applications/ContainerLogsDialog.svelte';
	import EmptyState from '#lib/components/shared/EmptyState.svelte';
	import PageHeader from '#lib/components/shared/PageHeader.svelte';
	import StatusBadge from '#lib/components/shared/StatusBadge.svelte';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import type { DockerContainerSummary } from '#lib/infrastructure/types.ts';
	import { plural } from '#lib/helpers/format.ts';
	import {
		BoxesIcon,
		PackageIcon,
		RefreshCwIcon,
		SearchIcon,
		TerminalIcon,
		TriangleAlertIcon
	} from '#lib/icons.ts';
	import type { PageProps } from './$types';

	let { data: routeData }: PageProps = $props();
	const data = $derived({ ...withConnection(routeData), docker: routeData.dockerResource.promise });

	let query = $state('');
	let refreshing = $state(false);
	let logsContainer = $state<{ id: string; name: string; appName?: string } | null>(null);

	const q = $derived(query.trim().toLowerCase());

	function matches(c: DockerContainerSummary): boolean {
		if (!q) return true;
		return (
			c.name.toLowerCase().includes(q) ||
			c.image.toLowerCase().includes(q) ||
			(c.composeProject?.toLowerCase().includes(q) ?? false) ||
			(c.composeService?.toLowerCase().includes(q) ?? false) ||
			(c.dokkuApp?.toLowerCase().includes(q) ?? false) ||
			c.shortId.toLowerCase().includes(q)
		);
	}

	function stateBadge(state: DockerContainerSummary['state']): string {
		if (state === 'running') return 'running';
		if (state === 'exited' || state === 'dead') return 'stopped';
		if (state === 'restarting' || state === 'paused' || state === 'created') return 'pending';
		return 'unknown';
	}

	function formatPorts(c: DockerContainerSummary): string {
		if (c.publishedPorts.length === 0) return '—';
		return c.publishedPorts
			.map((p) => `${p.hostIp || '*'}:${p.hostPort}→${p.containerPort}/${p.protocol}`)
			.join(', ');
	}
</script>

<ResourceLifecycle resources={[routeData.dockerResource]} />

<svelte:head><title>Docker · Dokku Control Panel</title></svelte:head>

<PageHeader
	title="Docker"
	description="Read-only view of containers and Compose projects on the active server. Discovery only — no start, stop, or restart."
>
	{#snippet actions()}
		<form
			method="POST"
			action="?/refresh"
			use:toastEnhance={{ onStart: () => (refreshing = true), onDone: () => (refreshing = false) }}
		>
			<Button type="submit" variant="outline" size="lg" disabled={refreshing} aria-label="Refresh">
				<RefreshCwIcon class={refreshing ? 'animate-spin' : ''} />
				Refresh
			</Button>
		</form>
	{/snippet}
</PageHeader>

<div class="relative sm:w-72">
	<SearchIcon
		class="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground"
	/>
	<Input
		bind:value={query}
		type="search"
		placeholder="Search containers…"
		aria-label="Search containers"
		class="h-8 pl-8"
	/>
</div>

{#await data.docker}
	<div class="space-y-4">
		<Skeleton class="h-10 w-1/3" />
		<Skeleton class="h-40 w-full" />
		<Skeleton class="h-40 w-full" />
	</div>
{:then res}
	{#if data.server.sshCommandMode === 'dokku'}
		<EmptyState
			icon={PackageIcon}
			title="Docker requires shell access"
			description="This connection supports Dokku commands only. Connect with an SSH account that provides shell access to view Docker containers. Dokku applications and services remain available."
		/>
	{:else if !res.ok}
		<EmptyState
			tone="danger"
			icon={PackageIcon}
			title="Couldn't load Docker discovery"
			description={res.error}
		/>
	{:else}
		{@const overview = res.data}
		{@const snap = overview.snapshot}

		<div class="flex flex-wrap items-center gap-3 text-xs text-muted-foreground">
			{#if snap.dockerAvailable}
				<span>
					Engine
					{#if snap.dockerVersion}
						<span class="font-mono text-foreground">{snap.dockerVersion}</span>
					{:else}
						available
					{/if}
				</span>
				<span>·</span>
				<span>{plural(snap.containers.length, 'container')}</span>
				<span>·</span>
				<span>{plural(overview.composeProjects.length, 'Compose project')}</span>
			{:else}
				<span class="inline-flex items-center gap-1.5 text-warning">
					<TriangleAlertIcon class="size-3.5" />
					Docker unavailable
				</span>
			{/if}
			<span class="text-muted-foreground/70">
				Discovered {new Date(snap.discoveredAt).toLocaleString()}
			</span>
		</div>

		{#if overview.warnings.length > 0}
			<ul class="rounded-lg border border-warning/30 bg-warning/5 px-4 py-3 text-xs text-warning">
				{#each overview.warnings as warning (warning)}
					<li>{warning}</li>
				{/each}
			</ul>
		{/if}

		{#if !snap.dockerAvailable}
			<EmptyState
				icon={PackageIcon}
				title="Docker is not available"
				description="Grant the executor read access to Docker on this server, or switch to a host where the daemon is reachable. Existing Dokku pages are unaffected."
			/>
		{:else if snap.containers.length === 0}
			<EmptyState
				icon={BoxesIcon}
				title="No containers found"
				description="No containers were reported by Docker on this server."
			/>
		{:else}
			{@const filteredProjects = overview.composeProjects
				.map((g) => ({
					...g,
					containers: g.containers.filter(matches)
				}))
				.filter((g) => g.containers.length > 0)}
			{@const filteredUngrouped = overview.ungrouped.filter(matches)}

			{#if q && filteredProjects.length === 0 && filteredUngrouped.length === 0}
				<EmptyState
					icon={SearchIcon}
					title="No matches"
					description="No containers match “{query.trim()}”."
				/>
			{:else}
				<div class="space-y-6">
					{#each filteredProjects as group (group.project)}
						<Card.Root class="gap-0 py-0">
							<Card.Header class="flex flex-row items-center justify-between gap-3 border-b py-4">
								<div class="min-w-0">
									<Card.Title class="flex items-center gap-2 text-sm font-semibold">
										<PackageIcon class="size-4 text-primary" />
										<span class="truncate font-mono">{group.project}</span>
									</Card.Title>
									<Card.Description class="text-xs">
										Docker Compose · {group.containers.filter((c) => c.state === 'running')
											.length}/{group.containers.length} running
									</Card.Description>
								</div>
							</Card.Header>
							<ul class="divide-y">
								{#each group.containers as c (c.id)}
									<li
										class="flex flex-col gap-2 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between"
									>
										<div class="min-w-0 space-y-1">
											<div class="flex flex-wrap items-center gap-2">
												<p class="truncate text-[0.8125rem] font-medium">{c.name}</p>
												<StatusBadge status={stateBadge(c.state)} label={c.state} />
												{#if c.composeService}
													<Badge variant="secondary" class="font-mono text-[0.625rem]">
														{c.composeService}
													</Badge>
												{/if}
												{#if c.dokkuManaged}
													{#if c.dokkuApp}
														<a href="/apps/{encodeURIComponent(c.dokkuApp)}">
															<Badge variant="outline" class="text-[0.625rem]">
																Dokku · {c.dokkuApp}
															</Badge>
														</a>
													{:else}
														<Badge variant="outline" class="text-[0.625rem]">Dokku</Badge>
													{/if}
												{/if}
											</div>
											<p class="truncate font-mono text-[0.6875rem] text-muted-foreground">
												{c.image}
											</p>
											<p class="font-mono text-[0.6875rem] text-muted-foreground">
												{formatPorts(c)}
												{#if c.networks.length}
													· {c.networks.join(', ')}
												{/if}
											</p>
										</div>
										<Button
											variant="outline"
											size="sm"
											class="shrink-0"
											onclick={() => {
												logsContainer = {
													id: c.id,
													name: c.name,
													appName: c.dokkuApp ?? undefined
												};
											}}
										>
											<TerminalIcon class="size-3.5" /> Logs
										</Button>
									</li>
								{/each}
							</ul>
						</Card.Root>
					{/each}

					{#if filteredUngrouped.length > 0}
						<Card.Root class="gap-0 py-0">
							<Card.Header class="border-b py-4">
								<Card.Title class="text-sm font-semibold">Other containers</Card.Title>
								<Card.Description class="text-xs">
									Not labeled with a Docker Compose project
								</Card.Description>
							</Card.Header>
							<ul class="divide-y">
								{#each filteredUngrouped as c (c.id)}
									<li
										class="flex flex-col gap-2 px-4 py-3.5 sm:flex-row sm:items-center sm:justify-between"
									>
										<div class="min-w-0 space-y-1">
											<div class="flex flex-wrap items-center gap-2">
												<p class="truncate text-[0.8125rem] font-medium">{c.name}</p>
												<StatusBadge status={stateBadge(c.state)} label={c.state} />
												{#if c.dokkuManaged}
													{#if c.dokkuApp}
														<a href="/apps/{encodeURIComponent(c.dokkuApp)}">
															<Badge variant="outline" class="text-[0.625rem]">
																Dokku · {c.dokkuApp}
															</Badge>
														</a>
													{:else}
														<Badge variant="outline" class="text-[0.625rem]">Dokku</Badge>
													{/if}
												{/if}
											</div>
											<p class="truncate font-mono text-[0.6875rem] text-muted-foreground">
												{c.image}
											</p>
											<p class="font-mono text-[0.6875rem] text-muted-foreground">
												{formatPorts(c)}
												{#if c.networks.length}
													· {c.networks.join(', ')}
												{/if}
											</p>
										</div>
										<Button
											variant="outline"
											size="sm"
											class="shrink-0"
											onclick={() => {
												logsContainer = {
													id: c.id,
													name: c.name,
													appName: c.dokkuApp ?? undefined
												};
											}}
										>
											<TerminalIcon class="size-3.5" /> Logs
										</Button>
									</li>
								{/each}
							</ul>
						</Card.Root>
					{/if}
				</div>
			{/if}
		{/if}
	{/if}
{/await}

{#if logsContainer}
	<ContainerLogsDialog
		appName={logsContainer.appName}
		containerId={logsContainer.id}
		containerName={logsContainer.name}
		onClose={() => {
			logsContainer = null;
		}}
	/>
{/if}
