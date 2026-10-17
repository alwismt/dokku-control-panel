<script lang="ts">
	import type { Application } from '$lib/server/dokku/types.ts';
	import StatusBadge from '$lib/components/shared/StatusBadge.svelte';
	import AppActionsMenu from './AppActionsMenu.svelte';
	import { BoxesIcon, GlobeIcon, LockIcon } from '$lib/icons.ts';
	import { plural } from '$lib/helpers/format.ts';

	interface Props {
		app: Application;
	}

	let { app }: Props = $props();

	const title = $derived(app.metadata?.displayName || app.name);
	const processSummary = $derived(
		app.processes.length
			? app.processes.map((p) => `${p.type}×${p.quantity}`).join(' · ')
			: app.deployed
				? 'deployed'
				: 'awaiting first deploy'
	);
</script>

<article
	class="group relative flex flex-col gap-4 rounded-xl border bg-card p-4 transition-colors hover:border-primary/40"
>
	<div class="flex items-start gap-3">
		<div class="flex size-10 shrink-0 items-center justify-center rounded-lg bg-primary/12 text-primary">
			<BoxesIcon class="size-[1.125rem]" />
		</div>
		<div class="min-w-0 flex-1">
			<a
				href="/apps/{encodeURIComponent(app.name)}"
				class="block truncate text-sm font-semibold after:absolute after:inset-0 after:content-['']"
			>
				{title}
			</a>
			{#if title !== app.name}
				<p class="truncate font-mono text-[0.6875rem] text-muted-foreground">{app.name}</p>
			{/if}
			<div class="mt-1.5"><StatusBadge status={app.status} /></div>
		</div>
		<div class="relative z-10 -mt-1 -mr-1.5">
			<AppActionsMenu {app} />
		</div>
	</div>

	<dl class="grid gap-1.5 text-xs">
		<div class="flex items-center gap-2 text-muted-foreground">
			<GlobeIcon class="size-3.5 shrink-0" />
			{#if app.domains.length}
				<span class="truncate text-foreground">{app.domains[0]}</span>
				{#if app.domains.length > 1}
					<span class="shrink-0">+{app.domains.length - 1}</span>
				{/if}
			{:else}
				<span>No domains</span>
			{/if}
		</div>
		<div class="flex items-center justify-between gap-2 text-muted-foreground">
			<span class="truncate font-mono text-[0.6875rem]">{processSummary}</span>
			{#if app.sslEnabled}
				<span class="inline-flex shrink-0 items-center gap-1 text-success">
					<LockIcon class="size-3" /> TLS
				</span>
			{:else if app.domains.length}
				<span class="shrink-0">{plural(app.domains.length, 'domain')}</span>
			{/if}
		</div>
	</dl>
</article>
