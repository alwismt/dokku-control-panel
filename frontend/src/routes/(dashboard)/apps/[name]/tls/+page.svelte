<script lang="ts">
	import AsyncRoute from '#lib/components/shared/AsyncRoute.svelte';
	import Content from './Content.svelte';
	import PageLoading from '#lib/components/shared/PageLoading.svelte';
	import type { PageProps } from './$types';
	let { data }: PageProps = $props();
</script>

{#if data.connection.value || data.connection.error}
	<AsyncRoute {data} title="Tls" resources={[]}>
		{#snippet children(resolved)}<Content data={resolved} />{/snippet}
	</AsyncRoute>
{:else}<h2 class="text-xl font-semibold">TLS</h2>
	<PageLoading title="TLS capabilities" />{/if}
