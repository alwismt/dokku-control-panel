<script lang="ts">
	import { goto } from '$app/navigation';
	import { invalidate } from '#lib/api/resource.svelte.ts';
	import EmptyState from '#lib/components/shared/EmptyState.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { RefreshCwIcon, TerminalIcon } from '#lib/icons.ts';
	import { cn } from '#lib/utils.js';
	import type { PageProps } from './$types';
	import type { ResolvedRouteData } from '#lib/api/resource.svelte.ts';

	let { data }: { data: ResolvedRouteData<PageProps['data']> } = $props();

	let refreshing = $state(false);

	async function refresh() {
		refreshing = true;
		try {
			await invalidate('app:service-logs');
		} finally {
			refreshing = false;
		}
	}

	function setLines(lines: number) {
		void goto(`?lines=${lines}`, { replace: true, reset: false });
	}
</script>

<svelte:head><title>Logs · {data.name} · Dokku Control Panel</title></svelte:head>

<Card.Root class="gap-0 py-0">
	<Card.Header class="flex flex-row items-center justify-between gap-3 border-b py-4">
		<div class="space-y-1">
			<Card.Title class="flex items-center gap-2 text-sm font-semibold">
				<TerminalIcon class="size-4 text-muted-foreground" /> Logs
			</Card.Title>
			<Card.Description class="text-xs">
				{#if data.isHost}
					Last {data.lines} lines from journalctl for this PostgreSQL unit (snapshot, not live).
				{:else}
					Last {data.lines} lines of the {data.plugin} container (snapshot, not live).
				{/if}
			</Card.Description>
		</div>
		<div class="flex items-center gap-2">
			<div role="group" aria-label="Number of lines" class="flex gap-0.5 rounded-lg border p-0.5">
				{#each data.lineOptions as option (option)}
					<button
						type="button"
						aria-pressed={data.lines === option}
						onclick={() => setLines(option)}
						class={cn(
							'rounded-md px-2 py-1 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground',
							data.lines === option && 'bg-primary/15 text-primary'
						)}
					>
						{option}
					</button>
				{/each}
			</div>
			<Button
				variant="outline"
				size="icon"
				onclick={refresh}
				disabled={refreshing}
				aria-label="Refresh logs"
			>
				<RefreshCwIcon class={refreshing ? 'animate-spin' : ''} />
			</Button>
		</div>
	</Card.Header>
	<Card.Content class="p-0">
		{#await data.logs}
			<div class="space-y-2 p-4">
				{#each { length: 8 }}<Skeleton class="h-3.5 w-full" />{/each}
			</div>
		{:then res}
			{#if !res.ok}
				<EmptyState
					bare
					tone="danger"
					icon={TerminalIcon}
					title="Couldn't load logs"
					description={res.error}
				/>
			{:else if res.data.length === 0}
				<EmptyState
					bare
					icon={TerminalIcon}
					title="No log output"
					description={data.isHost
						? 'journalctl returned no lines for this unit yet.'
						: "The service container hasn't written any logs yet."}
				/>
			{:else}
				<pre
					class="max-h-[32rem] overflow-auto bg-muted/30 p-4 font-mono text-[0.6875rem] leading-relaxed break-all whitespace-pre-wrap"
					aria-label="{data.plugin} service logs">{res.data.map((l) => l.text).join('\n')}</pre>
			{/if}
		{/await}
	</Card.Content>
</Card.Root>
