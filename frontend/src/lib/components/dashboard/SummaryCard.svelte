<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { IconComponent } from '$lib/icons.ts';
	import { ArrowRightIcon } from '$lib/icons.ts';
	import { Skeleton } from '$lib/components/ui/skeleton/index.js';
	import { cn } from '$lib/utils.js';

	type Tone = 'violet' | 'green' | 'amber' | 'sky' | 'red';

	interface Props {
		label: string;
		/** Main figure. Ignored while `loading`. */
		value?: string | number;
		hint?: string;
		icon: IconComponent;
		tone?: Tone;
		href?: string;
		linkLabel?: string;
		loading?: boolean;
		/** Extra content below the figure (meters, sub-stats). */
		children?: Snippet;
		class?: string;
	}

	let {
		label,
		value,
		hint,
		icon: Icon,
		tone = 'violet',
		href,
		linkLabel,
		loading = false,
		children,
		class: className
	}: Props = $props();

	const TONES: Record<Tone, string> = {
		violet: 'bg-primary/15 text-primary',
		green: 'bg-success/15 text-success',
		amber: 'bg-warning/15 text-warning',
		sky: 'bg-sky-500/15 text-sky-400',
		red: 'bg-destructive/15 text-destructive'
	};
</script>

<div
	class={cn(
		'group/summary flex flex-col gap-4 rounded-xl border bg-card p-4 transition-colors hover:border-foreground/15',
		className
	)}
>
	<div class="flex items-center gap-3.5">
		<div class={cn('flex size-11 shrink-0 items-center justify-center rounded-lg', TONES[tone])}>
			<Icon class="size-5" />
		</div>
		<div class="min-w-0 flex-1">
			<p class="truncate text-xs text-muted-foreground">{label}</p>
			{#if loading}
				<Skeleton class="mt-1.5 h-6 w-16" />
			{:else}
				<p class="truncate text-2xl leading-tight font-semibold tracking-tight tabular-nums">
					{value ?? '—'}
				</p>
			{/if}
		</div>
	</div>

	{#if loading}
		<Skeleton class="h-3 w-28" />
	{:else}
		{#if children}
			<div class="space-y-3">{@render children()}</div>
		{:else if hint}
			<p class="truncate text-xs text-muted-foreground">{hint}</p>
		{/if}
	{/if}

	{#if href}
		<a
			{href}
			class="mt-auto inline-flex items-center gap-1 text-xs font-medium text-primary hover:underline"
		>
			{linkLabel ?? 'View all'}
			<ArrowRightIcon class="size-3 transition-transform group-hover/summary:translate-x-0.5" />
		</a>
	{/if}
</div>
