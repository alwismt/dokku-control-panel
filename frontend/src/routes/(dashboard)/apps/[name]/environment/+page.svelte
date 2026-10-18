<script lang="ts">
	import AsyncRoute from '#lib/components/shared/AsyncRoute.svelte';
	import Content from './Content.svelte';
	import type { PageProps } from './$types';
	let { data }: PageProps = $props();
</script>

<AsyncRoute {data} title="Environment" resources={[data.viewResource]}>
	{#snippet children(resolved)}<Content data={resolved} />{/snippet}
</AsyncRoute>
