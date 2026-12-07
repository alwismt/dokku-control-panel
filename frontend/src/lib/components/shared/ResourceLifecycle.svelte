<script lang="ts">
	import { onMount } from 'svelte';
	import { registerResources, type RemoteResource } from '#lib/api/resource.svelte.ts';
	let {
		resources,
		showProgress = true
	}: {
		resources: RemoteResource<unknown>[];
		showProgress?: boolean;
	} = $props();
	let now = $state(Date.now());
	$effect(() => registerResources(resources));
	onMount(() => {
		const timer = setInterval(() => (now = Date.now()), 250);
		return () => clearInterval(timer);
	});
	const isLoading = $derived(resources.some((resource) => resource.loading));
	const activeResource = $derived([...resources].reverse().find((resource) => resource.loading));
	const stage = $derived(
		activeResource?.progressStage ??
			(activeResource?.value !== undefined ? 'Refreshing data…' : 'Loading data…')
	);
	const elapsedSeconds = $derived(
		Math.max(
			0,
			...resources
				.filter((resource) => resource.loading)
				.map((resource) => Math.floor((now - resource.startedAt) / 1000))
		)
	);
</script>

{#if showProgress && isLoading}
	<div class="mb-4 rounded-lg border bg-card px-4 py-3" aria-busy="true">
		<div class="mb-2 flex items-center justify-between gap-3">
			<p class="text-sm font-medium" aria-live="polite">{stage}</p>
			<p class="shrink-0 text-xs text-muted-foreground">
				Elapsed {elapsedSeconds}
				{elapsedSeconds === 1 ? 'second' : 'seconds'}
			</p>
		</div>
		<div
			role="progressbar"
			aria-label="Loading page data"
			aria-valuetext={stage}
			class="resource-progress h-1.5 overflow-hidden rounded-full bg-muted"
		>
			<div class="resource-progress-indicator h-full w-2/5 rounded-full bg-primary"></div>
		</div>
	</div>
{/if}

<style>
	.resource-progress-indicator {
		animation: resource-progress 1.5s ease-in-out infinite;
	}
	@keyframes resource-progress {
		0% {
			transform: translateX(-100%);
		}
		50% {
			transform: translateX(150%);
		}
		100% {
			transform: translateX(350%);
		}
	}
</style>
