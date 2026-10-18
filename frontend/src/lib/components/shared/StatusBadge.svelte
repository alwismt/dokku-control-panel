<script lang="ts">
	import { cn } from '#lib/utils.js';

	type Tone = 'success' | 'danger' | 'warning' | 'neutral' | 'info' | 'primary';

	interface Props {
		/** Domain status ('running', 'stopped', ...) or a result ('success', 'error', ...). */
		status: string;
		label?: string;
		/** Hide the coloured dot. */
		plain?: boolean;
		pulse?: boolean;
		class?: string;
	}

	let { status, label, plain = false, pulse, class: className }: Props = $props();

	const MAP: Record<string, { tone: Tone; label: string; pulse?: boolean }> = {
		running: { tone: 'success', label: 'Running' },
		success: { tone: 'success', label: 'Success' },
		connected: { tone: 'success', label: 'Connected' },
		enabled: { tone: 'success', label: 'Enabled' },
		healthy: { tone: 'success', label: 'Healthy' },
		finished: { tone: 'success', label: 'Finished' },
		stopped: { tone: 'neutral', label: 'Stopped' },
		exited: { tone: 'neutral', label: 'Exited' },
		disabled: { tone: 'neutral', label: 'Disabled' },
		unknown: { tone: 'neutral', label: 'Unknown' },
		'not-deployed': { tone: 'warning', label: 'Not deployed' },
		warning: { tone: 'warning', label: 'Warning' },
		degraded: { tone: 'warning', label: 'Degraded' },
		pending: { tone: 'info', label: 'Pending', pulse: true },
		starting: { tone: 'info', label: 'Starting', pulse: true },
		deploying: { tone: 'info', label: 'Deploying', pulse: true },
		connecting: { tone: 'info', label: 'Connecting', pulse: true },
		live: { tone: 'success', label: 'Live', pulse: true },
		error: { tone: 'danger', label: 'Error' },
		failed: { tone: 'danger', label: 'Failed' },
		disconnected: { tone: 'danger', label: 'Disconnected' },
		fixtures: { tone: 'primary', label: 'Fixtures' }
	};

	const entry = $derived(MAP[status] ?? { tone: 'neutral' as Tone, label: status });
	const text = $derived(label ?? entry.label);
	const shouldPulse = $derived(pulse ?? entry.pulse ?? false);

	const TONE_CLASS: Record<Tone, { badge: string; dot: string }> = {
		success: { badge: 'bg-success/12 text-success border-success/25', dot: 'bg-success' },
		danger: {
			badge: 'bg-destructive/12 text-destructive border-destructive/25',
			dot: 'bg-destructive'
		},
		warning: { badge: 'bg-warning/12 text-warning border-warning/25', dot: 'bg-warning' },
		info: { badge: 'bg-sky-500/12 text-sky-400 border-sky-500/25', dot: 'bg-sky-400' },
		primary: { badge: 'bg-primary/15 text-primary border-primary/30', dot: 'bg-primary' },
		neutral: {
			badge: 'bg-muted text-muted-foreground border-border',
			dot: 'bg-muted-foreground/70'
		}
	};
	const tone = $derived(TONE_CLASS[entry.tone]);
</script>

<span
	data-status={status}
	class={cn(
		'inline-flex h-5 shrink-0 items-center gap-1.5 rounded-md border px-1.5 text-[0.6875rem] font-medium whitespace-nowrap',
		tone.badge,
		className
	)}
>
	{#if !plain}
		<span class="relative flex size-1.5">
			{#if shouldPulse}
				<span
					class={cn(
						'absolute inline-flex size-full animate-ping rounded-full opacity-60',
						tone.dot
					)}
				></span>
			{/if}
			<span class={cn('relative inline-flex size-1.5 rounded-full', tone.dot)}></span>
		</span>
	{/if}
	{text}
</span>
