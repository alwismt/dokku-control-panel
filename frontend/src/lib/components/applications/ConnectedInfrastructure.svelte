<script lang="ts">
	import { toastEnhance } from '#lib/helpers/actions.ts';
	import StatusBadge from '#lib/components/shared/StatusBadge.svelte';
	import EmptyState from '#lib/components/shared/EmptyState.svelte';
	import ContainerLogsDialog from '#lib/components/applications/ContainerLogsDialog.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import {
		BoxesIcon,
		ChevronDownIcon,
		NetworkIcon,
		RefreshCwIcon,
		TerminalIcon
	} from '#lib/icons.ts';
	import { cn } from '#lib/utils.js';
	import type { AppInfrastructure, InfrastructureRelationship } from '#lib/infrastructure/types.ts';

	type SettledInfra =
		| { ok: true; data: AppInfrastructure }
		| { ok: false; error: string; code: string; disconnected: boolean };

	interface Props {
		data: Promise<SettledInfra>;
		/** Dokku deployment status — shown independently from external status. */
		dokkuDeployed: boolean;
		dokkuStatus: string;
		appName: string;
	}

	let { data, dokkuDeployed, dokkuStatus, appName }: Props = $props();

	let expanded = $state<Record<string, boolean>>({});
	let refreshing = $state(false);
	let logsContainer = $state<{ id: string; name: string } | null>(null);

	function confidenceStatus(c: InfrastructureRelationship['confidence']): string {
		if (c === 'confirmed') return 'healthy';
		if (c === 'likely') return 'warning';
		return 'unknown';
	}

	function confidenceLabel(c: InfrastructureRelationship['confidence']): string {
		if (c === 'confirmed') return 'Confirmed';
		if (c === 'likely') return 'Likely';
		return 'Unknown';
	}

	function externalStatusBadge(status: AppInfrastructure['externalStatus']): {
		status: string;
		label: string;
	} {
		switch (status) {
			case 'running':
				return { status: 'running', label: 'Running' };
			case 'stopped':
				return { status: 'stopped', label: 'Stopped' };
			case 'partial':
				return { status: 'degraded', label: 'Partial' };
			case 'none':
				return { status: 'unknown', label: 'None detected' };
			default:
				return { status: 'unknown', label: 'Unknown' };
		}
	}

	function containerBadge(state: InfrastructureRelationship['containerState']): string {
		if (state === 'running') return 'running';
		if (state === 'exited' || state === 'dead') return 'stopped';
		if (state === 'restarting' || state === 'paused') return 'pending';
		return 'unknown';
	}
</script>

<Card.Root class="gap-0 py-0">
	<Card.Header class="flex flex-row items-start justify-between gap-3 border-b py-4">
		<div class="min-w-0 space-y-1">
			<Card.Title class="flex items-center gap-2 text-sm font-semibold">
				<NetworkIcon class="size-4 text-primary" /> Connected Infrastructure
			</Card.Title>
			<Card.Description class="text-xs">
				External containers and Compose projects linked via reverse-proxy routing. Dokku deployment
				status is unchanged.
			</Card.Description>
		</div>
		<form
			method="POST"
			action="?/refreshInfrastructure"
			use:toastEnhance={{ onStart: () => (refreshing = true), onDone: () => (refreshing = false) }}
		>
			<Button type="submit" variant="outline" size="sm" disabled={refreshing}>
				<RefreshCwIcon class={cn('size-3.5', refreshing && 'animate-spin')} />
				Refresh
			</Button>
		</form>
	</Card.Header>

	{#await data}
		<div class="space-y-3 px-4 py-4">
			<Skeleton class="h-4 w-2/3" />
			<Skeleton class="h-16 w-full" />
			<Skeleton class="h-16 w-full" />
		</div>
	{:then res}
		{#if !res.ok}
			<EmptyState
				bare
				tone="danger"
				icon={NetworkIcon}
				title="Couldn't discover infrastructure"
				description={res.error}
			/>
		{:else}
			{@const infra = res.data}
			{@const ext = externalStatusBadge(infra.externalStatus)}
			<div class="border-b px-4 py-3">
				<dl class="flex flex-wrap gap-x-6 gap-y-2 text-xs">
					<div class="flex items-center gap-2">
						<dt class="text-muted-foreground">Dokku deployment</dt>
						<dd>
							<StatusBadge
								status={dokkuDeployed ? dokkuStatus : 'not-deployed'}
								label={dokkuDeployed ? undefined : 'Not deployed'}
							/>
						</dd>
					</div>
					<div class="flex items-center gap-2">
						<dt class="text-muted-foreground">External service</dt>
						<dd><StatusBadge status={ext.status} label={ext.label} /></dd>
					</div>
					{#if !infra.dockerAvailable}
						<div class="text-warning">Docker unavailable</div>
					{/if}
				</dl>
			</div>

			{#if infra.warnings.length > 0}
				<ul class="border-b bg-warning/5 px-4 py-2 text-[0.6875rem] text-warning">
					{#each infra.warnings as warning (warning)}
						<li>{warning}</li>
					{/each}
				</ul>
			{/if}

			{#if infra.relationships.length === 0}
				<EmptyState
					bare
					icon={BoxesIcon}
					title="No connected infrastructure"
					description="No confirmed or likely links from this app’s proxy configuration to external Docker containers."
				/>
			{:else}
				<ul class="divide-y">
					{#each infra.relationships as rel (rel.id)}
						<li class="px-4 py-3.5">
							<div class="flex flex-wrap items-start justify-between gap-3">
								<div class="min-w-0 space-y-1">
									<div class="flex flex-wrap items-center gap-2">
										<p class="truncate text-[0.8125rem] font-medium">{rel.targetContainerName}</p>
										<StatusBadge
											status={containerBadge(rel.containerState)}
											label={rel.containerState}
										/>
										<StatusBadge
											status={confidenceStatus(rel.confidence)}
											label={confidenceLabel(rel.confidence)}
										/>
									</div>
									{#if rel.targetComposeProject}
										<p class="text-xs text-muted-foreground">
											Docker Compose: <span class="font-mono">{rel.targetComposeProject}</span>
											{#if rel.targetComposeService}
												· {rel.targetComposeService}
											{/if}
										</p>
									{/if}
									{#if rel.publishedPorts.length > 0}
										<p class="font-mono text-[0.6875rem] text-muted-foreground">
											{rel.publishedPorts
												.map(
													(p) => `${p.hostIp || '*'}:${p.hostPort}→${p.containerPort}/${p.protocol}`
												)
												.join(', ')}
										</p>
									{/if}
								</div>
								<div class="flex shrink-0 items-center gap-1.5">
									<Button
										variant="outline"
										size="sm"
										onclick={() => {
											logsContainer = {
												id: rel.targetContainerId,
												name: rel.targetContainerName
											};
										}}
									>
										<TerminalIcon class="size-3.5" /> Logs
									</Button>
									<Button
										variant="ghost"
										size="sm"
										aria-expanded={expanded[rel.id] ?? false}
										onclick={() => {
											expanded[rel.id] = !expanded[rel.id];
										}}
									>
										<ChevronDownIcon
											class={cn('size-3.5 transition-transform', expanded[rel.id] && 'rotate-180')}
										/>
										Evidence
									</Button>
								</div>
							</div>

							{#if rel.routing.length > 0}
								<ol
									class="mt-2 flex flex-wrap items-center gap-1 text-[0.6875rem] text-muted-foreground"
								>
									{#each rel.routing as hop, i (i)}
										{#if i > 0}<span class="text-muted-foreground/60">→</span>{/if}
										<li
											class="rounded border bg-background/60 px-1.5 py-0.5 font-mono"
											title={hop.detail}
										>
											{hop.label}
										</li>
									{/each}
								</ol>
							{/if}

							{#if expanded[rel.id]}
								<ul class="mt-3 space-y-1.5 rounded-lg border bg-muted/30 p-3 text-xs">
									{#each rel.evidence as item, i (i)}
										<li>
											<p class="font-medium">{item.summary}</p>
											{#if item.detail}
												<p
													class="mt-0.5 font-mono text-[0.6875rem] break-all text-muted-foreground"
												>
													{item.detail}
												</p>
											{/if}
										</li>
									{/each}
									<li class="pt-1 text-[0.6875rem] text-muted-foreground">
										Discovered {new Date(rel.discoveredAt).toLocaleString()}
									</li>
								</ul>
							{/if}
						</li>
					{/each}
				</ul>
			{/if}

			{#if infra.ambiguous.length > 0}
				<div class="border-t px-4 py-3 text-xs text-muted-foreground">
					<p class="mb-1 font-medium text-warning">Ambiguous matches (not claimed)</p>
					<ul class="list-inside list-disc space-y-1">
						{#each infra.ambiguous as amb, i (i)}
							<li>
								{amb.reason}: {amb.containerNames.join(', ')}
							</li>
						{/each}
					</ul>
				</div>
			{/if}
		{/if}
	{/await}
</Card.Root>

{#if logsContainer}
	<ContainerLogsDialog
		{appName}
		containerId={logsContainer.id}
		containerName={logsContainer.name}
		onClose={() => {
			logsContainer = null;
		}}
	/>
{/if}
