<script lang="ts">
	import type { IconComponent } from '#lib/icons.ts';
	import { cn } from '#lib/utils.js';

	interface Props {
		label: string;
		/** 0-100 */
		percent: number;
		detail?: string;
		icon?: IconComponent;
		/** Warn / critical thresholds in percent. */
		warnAt?: number;
		criticalAt?: number;
		size?: 'sm' | 'md';
		class?: string;
	}

	let {
		label,
		percent,
		detail,
		icon: Icon,
		warnAt = 70,
		criticalAt = 90,
		size = 'md',
		class: className
	}: Props = $props();

	const value = $derived(Math.min(100, Math.max(0, Number.isFinite(percent) ? percent : 0)));
	const level = $derived(value >= criticalAt ? 'critical' : value >= warnAt ? 'warn' : 'ok');
	const BAR = { ok: 'bg-success', warn: 'bg-warning', critical: 'bg-destructive' } as const;
	const TEXT = {
		ok: 'text-foreground',
		warn: 'text-warning',
		critical: 'text-destructive'
	} as const;
</script>

<div class={cn('space-y-2', className)}>
	<div class="flex items-center justify-between gap-3">
		<div class="flex min-w-0 items-center gap-2 text-xs text-muted-foreground">
			{#if Icon}<Icon class="size-3.5 shrink-0" />{/if}
			<span class="truncate">{label}</span>
		</div>
		<span class={cn('font-mono text-xs font-medium tabular-nums', TEXT[level])}>
			{value.toFixed(1)}%
		</span>
	</div>
	<div
		class={cn('w-full overflow-hidden rounded-full bg-muted', size === 'sm' ? 'h-1' : 'h-1.5')}
		role="progressbar"
		aria-label={label}
		aria-valuemin={0}
		aria-valuemax={100}
		aria-valuenow={Math.round(value)}
	>
		<div
			class={cn('h-full rounded-full transition-[width] duration-500', BAR[level])}
			style="width: {value}%"
		></div>
	</div>
	{#if detail}
		<p class="text-[0.6875rem] text-muted-foreground tabular-nums">{detail}</p>
	{/if}
</div>
