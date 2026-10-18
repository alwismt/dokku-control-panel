<script lang="ts">
	import type { Snippet } from 'svelte';
	import { InfoIcon } from '#lib/icons.ts';
	import CopyButton from './CopyButton.svelte';
	import { cn } from '#lib/utils.js';

	interface Props {
		title?: string;
		description?: string;
		/** Equivalent CLI command(s) users can run on the server. */
		commands?: string[];
		class?: string;
		children?: Snippet;
	}

	let {
		title = 'Not available yet',
		description = "Dokku Control Panel can't manage this through its restricted executor yet.",
		commands = [],
		class: className,
		children
	}: Props = $props();
</script>

<div class={cn('rounded-lg border border-dashed bg-muted/20 p-4', className)}>
	<div class="flex items-start gap-3">
		<span
			class="mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-md bg-muted text-muted-foreground"
		>
			<InfoIcon class="size-3.5" />
		</span>
		<div class="min-w-0 flex-1 space-y-2">
			<div>
				<p class="text-[0.8125rem] font-medium">{title}</p>
				<p class="text-xs/relaxed text-muted-foreground">{description}</p>
			</div>
			{#each commands as command (command)}
				<div class="flex items-center gap-2 rounded-lg border bg-background/60 py-0.5 pr-0.5 pl-3">
					<code class="min-w-0 flex-1 overflow-x-auto font-mono text-[0.6875rem] whitespace-nowrap"
						>{command}</code
					>
					<CopyButton value={command} label="Copy command" />
				</div>
			{/each}
			{@render children?.()}
		</div>
	</div>
</div>
