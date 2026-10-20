<script lang="ts">
	import { onMount, tick, untrack } from 'svelte';
	import { ServiceLogStream } from '#lib/api/service-logs.svelte.ts';
	import StatusBadge from '#lib/components/shared/StatusBadge.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import {
		PauseIcon,
		PlayIcon,
		RefreshCwIcon,
		UnplugIcon,
		EraserIcon,
		TerminalIcon
	} from '#lib/icons.ts';
	import { cn } from '#lib/utils.js';
	import type { PageProps } from './$types';
	import type { ResolvedRouteData } from '#lib/api/resource.svelte.ts';

	let { data }: { data: ResolvedRouteData<PageProps['data']> } = $props();
	const logs = new ServiceLogStream();
	let lineCount = $state(200);
	let autoscroll = $state(true);
	let viewport: HTMLDivElement | undefined = $state();
	let mounted = $state(false);
	const streamKey = $derived(`${data.activeServer.id}:${data.plugin}:${data.name}`);
	const statusLabel = $derived(
		logs.paused
			? `Paused · ${logs.pendingCount} new`
			: {
					idle: 'Disconnected',
					connecting: 'Connecting',
					live: 'Live',
					ended: 'Stream ended',
					error: 'Disconnected'
				}[logs.connection]
	);

	function connect() {
		logs.connect(
			`/api/services/${encodeURIComponent(data.plugin)}/${encodeURIComponent(data.name)}/logs/stream?lines=${lineCount}`
		);
	}
	function setLines(value: number) {
		lineCount = value;
		connect();
	}
	function onScroll() {
		if (viewport)
			autoscroll = viewport.scrollHeight - viewport.scrollTop - viewport.clientHeight < 48;
	}

	$effect(() => {
		// Svelte can reuse this page when either the service or the active server changes.
		if (!mounted || !streamKey) return;
		// Keep line selection outside this effect; its button explicitly restarts the stream.
		untrack(connect);
		return () => logs.disconnect();
	});
	$effect(() => {
		void logs.lines.length;
		if (autoscroll)
			void tick().then(() => {
				if (viewport) viewport.scrollTop = viewport.scrollHeight;
			});
	});
	onMount(() => {
		lineCount = data.initialLines;
		mounted = true;
		return () => {
			mounted = false;
			logs.disconnect();
		};
	});
</script>

<svelte:head><title>Logs · {data.name} · Dokku Control Panel</title></svelte:head>

<div class="overflow-hidden rounded-xl border bg-card">
	<div class="flex flex-col gap-3 border-b p-3 lg:flex-row lg:items-center lg:justify-between">
		<div class="space-y-1">
			<div class="flex items-center gap-2 text-sm font-semibold">
				<TerminalIcon class="size-4 text-muted-foreground" /> Logs <StatusBadge
					status={logs.paused ? 'pending' : logs.connection}
					label={statusLabel}
				/>
			</div>
			<p class="text-xs text-muted-foreground">
				Live {data.plugin} container logs · latest {lineCount} lines on connection
			</p>
		</div>
		<div class="flex flex-wrap items-center gap-2">
			<div role="group" aria-label="Initial lines" class="flex gap-0.5 rounded-lg border p-0.5">
				{#each [100, 200, 500, 1000] as option (option)}
					<button
						type="button"
						aria-pressed={lineCount === option}
						onclick={() => setLines(option)}
						class={cn(
							'rounded-md px-2 py-1 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground',
							lineCount === option && 'bg-primary/15 text-primary'
						)}>{option}</button
					>
				{/each}
			</div>
			<div class="flex items-center gap-1.5 px-1">
				<Switch size="sm" id="service-log-autoscroll" bind:checked={autoscroll} /><Label
					for="service-log-autoscroll"
					class="text-xs text-muted-foreground">Autoscroll</Label
				>
			</div>
			<Button
				variant={logs.paused ? 'default' : 'outline'}
				onclick={() => logs.togglePause()}
				disabled={logs.connection !== 'live'}
				aria-pressed={logs.paused}
				>{#if logs.paused}<PlayIcon /> Resume{:else}<PauseIcon /> Pause{/if}</Button
			>
			<Button
				variant="outline"
				onclick={() => logs.clear()}
				disabled={!logs.lines.length && !logs.pendingCount}><EraserIcon /> Clear</Button
			>
			<Button
				variant="outline"
				onclick={() => logs.disconnect()}
				disabled={logs.connection !== 'live' && logs.connection !== 'connecting'}
				><UnplugIcon /> Disconnect</Button
			>
			<Button
				variant="outline"
				onclick={connect}
				disabled={logs.connection === 'connecting'}
				aria-label="Reconnect"
				><RefreshCwIcon class={logs.connection === 'connecting' ? 'animate-spin' : ''} /> Reconnect</Button
			>
		</div>
	</div>
	{#if logs.error}<p role="alert" class="border-b px-3 py-2 text-xs text-destructive">
			{logs.error}
		</p>{/if}
	{#if logs.connection === 'ended'}<p
			role="status"
			class="border-b px-3 py-2 text-xs text-muted-foreground"
		>
			{logs.endReason === 'timeout'
				? 'The 15-minute stream limit was reached.'
				: 'The log stream ended.'} Reconnect to continue.
		</p>{/if}
	<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
	<div
		bind:this={viewport}
		onscroll={onScroll}
		role="log"
		aria-live="off"
		aria-label="Service logs"
		tabindex="0"
		class="h-[60vh] min-h-72 overflow-auto bg-black/40 p-3 font-mono text-xs leading-5 outline-none focus-visible:ring-2 focus-visible:ring-ring/40 dark:bg-black/30"
	>
		{#if !logs.lines.length}
			<p class="py-10 text-center text-muted-foreground">
				{logs.connection === 'connecting'
					? 'Connecting to the log stream…'
					: logs.connection === 'live'
						? 'Waiting for log output…'
						: 'No log output.'}
			</p>
		{:else}
			{#each logs.lines as line (line.id)}<div
					class={cn('break-all whitespace-pre-wrap', line.stream === 'stderr' && 'text-amber-400')}
					data-stream={line.stream}
				>
					{line.text || '\u00a0'}
				</div>{/each}
		{/if}
	</div>
	<div class="border-t px-3 py-2 text-xs text-muted-foreground">
		{logs.lines.length.toLocaleString()} / 5,000 lines{logs.paused
			? ` · ${logs.pendingCount.toLocaleString()} buffered`
			: ''}
	</div>
</div>
