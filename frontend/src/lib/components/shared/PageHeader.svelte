<script lang="ts">
	import type { Snippet } from 'svelte';
	import { cn } from '#lib/utils.js';

	interface Props {
		title: string;
		description?: string;
		class?: string;
		/** Content rendered right after the title (badges, ...). */
		meta?: Snippet;
		/** Right-aligned action buttons. */
		actions?: Snippet;
	}

	let { title, description, class: className, meta, actions }: Props = $props();
</script>

<header class={cn('flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between', className)}>
	<div class="min-w-0 space-y-1">
		<div class="flex flex-wrap items-center gap-2.5">
			<h1 class="truncate text-2xl font-semibold tracking-tight">{title}</h1>
			{@render meta?.()}
		</div>
		{#if description}
			<p class="text-sm text-muted-foreground">{description}</p>
		{/if}
	</div>
	{#if actions}
		<div class="flex shrink-0 flex-wrap items-center gap-2">{@render actions()}</div>
	{/if}
</header>
