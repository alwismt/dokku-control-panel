<script lang="ts" generics="T extends { connection: RemoteResource<ServerStatus> }">
	import type { Snippet } from 'svelte';
	import type { ServerStatus } from '#lib/api/types.ts';
	import {
		withConnection,
		type RemoteResource,
		type ResolvedRouteData
	} from '#lib/api/resource.svelte.ts';
	import PageLoading from './PageLoading.svelte';
	import ResourceLifecycle from './ResourceLifecycle.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	let {
		data,
		resources = [],
		title,
		progressive = false,
		children
	}: {
		data: T;
		resources?: RemoteResource<unknown>[];
		title: string;
		progressive?: boolean;
		children: Snippet<[ResolvedRouteData<T>]>;
	} = $props();
	const required = $derived(
		['appResource', 'serviceResource', 'viewResource'].flatMap((key) => {
			const value = (data as Record<string, unknown>)[key];
			return value ? [value as RemoteResource<unknown>] : [];
		})
	);
	const primaryResource = $derived(
		((data as Record<string, unknown>).appResource ??
			(data as Record<string, unknown>).serviceResource) as RemoteResource<unknown> | undefined
	);
	const error = $derived(
		(progressive ? primaryResource?.error : required.find((r) => r.error)?.error) ?? null
	);
	const pending = $derived(
		progressive ? primaryResource?.value === undefined : required.some((r) => r.value === undefined)
	);
	const lifecycleResources = $derived([...new Set([...required, ...resources])]);
	const resolved = $derived(
		Object.assign({}, withConnection(data), ...required.map((r) => r.value)) as ResolvedRouteData<T>
	);
</script>

<ResourceLifecycle resources={lifecycleResources} />
{#if error}
	<section role="alert" class="space-y-3 rounded-xl border p-5">
		<h2 class="font-semibold">Could not load {title}</h2>
		<p class="text-sm text-destructive">{error}</p>
		<Button onclick={() => void Promise.all(required.map((r) => r.refresh()))}>Retry</Button>
	</section>
{:else if pending}
	<h2 class="text-xl font-semibold">{title}</h2>
	<PageLoading {title} />
{:else}
	{@render children(resolved)}
{/if}
