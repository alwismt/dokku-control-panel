<script lang="ts">
	import type { Snippet } from 'svelte';
	import Logo from './Logo.svelte';
	import ThemeToggle from '#lib/components/layout/ThemeToggle.svelte';

	interface Props {
		title: string;
		description?: string;
		children: Snippet;
		footer?: Snippet;
	}

	let { title, description, children, footer }: Props = $props();
</script>

<div
	class="relative flex min-h-dvh flex-col items-center justify-center overflow-hidden px-4 py-10"
>
	<!-- ambient glow -->
	<div aria-hidden="true" class="pointer-events-none absolute inset-0">
		<div
			class="absolute -top-40 left-1/2 size-[42rem] -translate-x-1/2 rounded-full bg-primary/15 blur-3xl"
		></div>
		<div class="absolute -right-32 bottom-0 size-96 rounded-full bg-indigo-500/10 blur-3xl"></div>
	</div>

	<div class="absolute top-4 right-4"><ThemeToggle /></div>

	<div class="relative w-full max-w-sm space-y-6">
		<div class="flex justify-center"><Logo /></div>

		<div class="rounded-2xl border bg-card/90 p-6 shadow-xl shadow-black/20 backdrop-blur sm:p-7">
			<div class="mb-6 space-y-1.5 text-center">
				<h1 class="text-xl font-semibold tracking-tight">{title}</h1>
				{#if description}
					<p class="text-sm text-muted-foreground">{description}</p>
				{/if}
			</div>
			{@render children()}
		</div>

		{#if footer}
			<div class="text-center text-xs text-muted-foreground">{@render footer()}</div>
		{/if}
	</div>
</div>
