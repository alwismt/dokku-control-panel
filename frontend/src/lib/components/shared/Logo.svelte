<script lang="ts">
	import { LayersIcon } from '#lib/icons.ts';
	import { cn } from '#lib/utils.js';

	interface Props {
		/** Show only the mark. */
		compact?: boolean;
		class?: string;
	}

	let { compact = false, class: className }: Props = $props();
</script>

<span class={cn('inline-flex items-center gap-2.5', className)}>
	<span
		class="flex size-8 shrink-0 items-center justify-center rounded-lg bg-gradient-to-br from-violet-500 to-indigo-600 text-white shadow-sm shadow-violet-900/40"
	>
		<LayersIcon class="size-4" />
	</span>
	{#if !compact}
		<span class="text-lg font-semibold tracking-tight">Dokku Control Panel</span>
	{/if}
</span>
