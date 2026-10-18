<script lang="ts">
	import ActivityList from '#lib/components/shared/ActivityList.svelte';
	import EmptyState from '#lib/components/shared/EmptyState.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import { ActivityIcon, ChevronLeftIcon, ChevronRightIcon } from '#lib/icons.ts';
	import type { PageProps } from './$types';
	import type { ResolvedRouteData } from '#lib/api/resource.svelte.ts';

	let { data }: { data: ResolvedRouteData<PageProps['data']> } = $props();

	const base = $derived(`/apps/${encodeURIComponent(data.name)}/activity`);
</script>

<svelte:head><title>Activity · {data.name} · Dokku Control Panel</title></svelte:head>

<Card.Root class="gap-0 py-0">
	<Card.Header class="border-b py-4">
		<Card.Title class="text-sm font-semibold">Activity</Card.Title>
		<Card.Description class="text-xs"
			>Who did what to {data.name}. Secret values are never recorded.</Card.Description
		>
	</Card.Header>
	<Card.Content class="px-4 py-0">
		{#await data.entries}
			<div class="space-y-5 py-5">
				{#each { length: 5 }}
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
				<ActivityList {entries} scoped emptyDescription="Nothing has been done to this app yet." />
				{#if data.page > 1 || hasNext}
					<div class="flex items-center justify-between border-t py-3">
						<Button variant="outline" href="{base}?page={data.page - 1}" disabled={data.page <= 1}>
							<ChevronLeftIcon /> Newer
						</Button>
						<span class="text-xs text-muted-foreground">Page {data.page}</span>
						<Button variant="outline" href="{base}?page={data.page + 1}" disabled={!hasNext}>
							Older <ChevronRightIcon />
						</Button>
					</div>
				{/if}
			{/if}
		{/await}
	</Card.Content>
</Card.Root>
