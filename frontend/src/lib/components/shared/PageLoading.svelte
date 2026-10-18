<script lang="ts">
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	let { title = 'Loading' }: { title?: string } = $props();
</script>

<section aria-label={`Loading ${title}`} aria-busy="true" role="status" class="space-y-4">
	<span class="sr-only">Loading {title}…</span>
	<div class="grid gap-4 sm:grid-cols-2">
		{#each [1, 2, 3, 4] as row (row)}
			<div class="space-y-4 rounded-xl border bg-card p-5">
				<Skeleton class="h-5 w-1/3" /><Skeleton class="h-4 w-3/4" /><Skeleton class="h-4 w-1/2" />
			</div>
		{/each}
	</div>
</section>
