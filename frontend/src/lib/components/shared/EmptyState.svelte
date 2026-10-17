<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { IconComponent } from '$lib/icons.ts';
	import { InfoIcon } from '$lib/icons.ts';
	import { cn } from '$lib/utils.js';

	interface Props {
		title: string;
		description?: string;
		icon?: IconComponent;
		tone?: 'default' | 'danger' | 'warning';
		/** Render without the dashed border (when nested in a card). */
		bare?: boolean;
		class?: string;
		children?: Snippet;
	}

	let {
		title,
		description,
		icon: Icon = InfoIcon,
		tone = 'default',
		bare = false,
		class: className,
		children
	}: Props = $props();

	const TONES = {
		default: 'bg-primary/12 text-primary',
		danger: 'bg-destructive/12 text-destructive',
		warning: 'bg-warning/12 text-warning'
	} as const;
</script>

<div
	class={cn(
		'flex flex-col items-center justify-center gap-3 px-6 py-12 text-center',
		!bare && 'rounded-xl border border-dashed bg-card/40',
		className
	)}
>
	<div class={cn('flex size-11 items-center justify-center rounded-xl', TONES[tone])}>
		<Icon class="size-5" />
	</div>
	<div class="space-y-1">
		<h3 class="text-sm font-semibold">{title}</h3>
		{#if description}
			<p class="mx-auto max-w-md text-xs/relaxed text-muted-foreground">{description}</p>
		{/if}
	</div>
	{#if children}
		<div class="mt-1 flex flex-wrap items-center justify-center gap-2">{@render children()}</div>
	{/if}
</div>
