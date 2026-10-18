<script lang="ts">
	import { registerResources, type RemoteResource } from '#lib/api/resource.svelte.ts';
	let { resources }: { resources: RemoteResource<unknown>[] } = $props();
	$effect(() => registerResources(resources));
</script>

{#if resources.some((r) => r.loading && r.value !== undefined)}
	<p role="status" class="text-xs text-muted-foreground">Refreshing…</p>
{/if}
