<script lang="ts">
	import './layout.css';
	import { browser } from '$app/env';
	import { ModeWatcher } from 'mode-watcher';
	import { Toaster } from '#lib/components/ui/sonner/index.js';
	import { TooltipProvider } from '#lib/components/ui/tooltip/index.js';
	import { installClientErrorReporting } from '#lib/client-errors.ts';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	if (browser) installClientErrorReporting();
</script>

<svelte:head>
	<title>Dokku Control Panel</title>
</svelte:head>

<ModeWatcher defaultMode="dark" disableTransitions />
{#if browser}
	<Toaster position="bottom-right" richColors closeButton />
{/if}

<TooltipProvider delayDuration={150}>
	{@render children()}
</TooltipProvider>
