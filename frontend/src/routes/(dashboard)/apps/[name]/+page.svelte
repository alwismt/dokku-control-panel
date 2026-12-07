<script lang="ts">
	import AsyncRoute from '#lib/components/shared/AsyncRoute.svelte';
	import Content from './Content.svelte';
	import type { PageProps } from './$types';
	let { data }: PageProps = $props();
</script>

<AsyncRoute {data} title="Overview" resources={[data.viewResource]} progressive>
	{#snippet children(resolved)}
		<Content data={resolved} overviewResource={data.viewResource} />
	{/snippet}
</AsyncRoute>
