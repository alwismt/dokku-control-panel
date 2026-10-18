<script lang="ts">
	import { SvelteURLSearchParams } from 'svelte/reactivity';

	import { invalidateAll } from '#lib/api/resource.svelte.ts';
	import PageHeader from '#lib/components/shared/PageHeader.svelte';
	import ActivityList from '#lib/components/shared/ActivityList.svelte';
	import EmptyState from '#lib/components/shared/EmptyState.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import { ActivityIcon, ChevronLeftIcon, ChevronRightIcon, RefreshCwIcon } from '#lib/icons.ts';
	import { cn } from '#lib/utils.js';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();

	const TYPES = [
		{ id: null, label: 'All' },
		{ id: 'app', label: 'Applications' },
		{ id: 'service', label: 'Services' },
		{ id: 'security', label: 'Security' }
	] as const;

	let refreshing = $state(false);

	function href(page: number, type: string | null): string {
		const params = new SvelteURLSearchParams();
		if (type) params.set('type', type);
		if (page > 1) params.set('page', String(page));
		const query = params.toString();
		return query ? `/activity?${query}` : '/activity';
	}

	async function refresh() {
		refreshing = true;
		try {
			await invalidateAll();
		} finally {
			refreshing = false;
		}
	}
</script>

<svelte:head><title>Activity · Dokku Control Panel</title></svelte:head>

<PageHeader
	title="Activity"
	description="Audit trail of everything done through Dokku Control Panel"
>
	{#snippet actions()}
		<Button variant="outline" size="lg" onclick={refresh} disabled={refreshing}>
			<RefreshCwIcon class={refreshing ? 'animate-spin' : ''} /> Refresh
		</Button>
	{/snippet}
</PageHeader>

<div
	role="group"
	aria-label="Filter by resource"
	class="flex w-fit flex-wrap gap-1 rounded-lg border bg-card p-0.5"
>
	{#each TYPES as type (type.label)}
		<a
			href={href(1, type.id)}
			aria-current={data.type === type.id ? 'true' : undefined}
			class={cn(
				'rounded-md px-3 py-1 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground',
				data.type === type.id && 'bg-primary/15 text-primary'
			)}
		>
			{type.label}
		</a>
	{/each}
</div>

<Card.Root class="gap-0 py-0">
	<Card.Content class="px-4 py-0">
		{#await data.entries}
			<div class="space-y-5 py-5">
				{#each { length: 6 }}
					<div class="flex gap-3">
						<Skeleton class="size-7 rounded-md" />
						<div class="flex-1 space-y-2">
							<Skeleton class="h-3.5 w-1/2" /><Skeleton class="h-3 w-1/3" />
						</div>
					</div>
				{/each}
			</div>
		{:then res}
			{#if !res.ok}
				<EmptyState
					bare
					tone="danger"
					icon={ActivityIcon}
					title="Couldn't load activity"
					description={res.error}
				/>
			{:else}
				{@const entries = res.data.slice(0, data.pageSize)}
				{@const hasNext = res.data.length > data.pageSize}
				<ActivityList {entries} />
				{#if data.page > 1 || hasNext}
					<div class="flex items-center justify-between border-t py-3">
						<Button
							variant="outline"
							href={href(data.page - 1, data.type)}
							disabled={data.page <= 1}
						>
							<ChevronLeftIcon /> Newer
						</Button>
						<span class="text-xs text-muted-foreground">Page {data.page}</span>
						<Button variant="outline" href={href(data.page + 1, data.type)} disabled={!hasNext}>
							Older <ChevronRightIcon />
						</Button>
					</div>
				{/if}
			{/if}
		{/await}
	</Card.Content>
</Card.Root>
