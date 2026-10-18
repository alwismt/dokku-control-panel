<script lang="ts">
	import { SvelteURLSearchParams } from 'svelte/reactivity';

	import { onMount, tick } from 'svelte';
	import { toast } from 'svelte-sonner';
	import StatusBadge from '#lib/components/shared/StatusBadge.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import { preferences } from '#lib/stores/preferences.svelte.ts';
	import {
		ArrowDownIcon,
		DownloadIcon,
		EraserIcon,
		PauseIcon,
		PlayIcon,
		RefreshCwIcon,
		SearchIcon,
		UnplugIcon
	} from '#lib/icons.ts';
	import { cn } from '#lib/utils.js';
	import type { PageProps } from './$types';
	import type { ResolvedRouteData } from '#lib/api/resource.svelte.ts';

	let { data }: { data: ResolvedRouteData<PageProps['data']> } = $props();

	interface Line {
		id: number;
		stream: 'stdout' | 'stderr';
		text: string;
	}

	type ConnectionState = 'idle' | 'connecting' | 'live' | 'ended' | 'error';

	const MAX_LINES = 5000;
	const LINE_OPTIONS = ['100', '200', '500', '1000'];

	let lines = $state.raw<Line[]>([]);
	let connection = $state<ConnectionState>('idle');
	let errorMessage = $state<string | null>(null);
	let paused = $state(false);
	let pendingCount = $state(0);
	let autoscroll = $state(true);
	let query = $state('');
	let onlyMatches = $state(false);
	let processType = $state('all');
	let lineCount = $state('200');
	let atBottom = $state(true);

	let viewport: HTMLDivElement | undefined = $state();
	let source: EventSource | null = null;
	let nextId = 0;
	let incoming: Line[] = [];
	let held: Line[] = [];
	let frame = 0;

	const processTypes = $derived(data.app?.processes.map((p) => p.type) ?? []);
	const q = $derived(query.trim());
	const visible = $derived.by(() => {
		if (!q || !onlyMatches) return lines;
		const needle = q.toLowerCase();
		return lines.filter((l) => l.text.toLowerCase().includes(needle));
	});
	const matchCount = $derived.by(() => {
		if (!q) return 0;
		const needle = q.toLowerCase();
		let n = 0;
		for (const l of lines) if (l.text.toLowerCase().includes(needle)) n++;
		return n;
	});
	const statusForBadge = $derived(paused && connection === 'live' ? 'pending' : connection);
	const statusLabel = $derived(
		paused && connection === 'live'
			? `Paused · ${pendingCount} new`
			: (
					{
						idle: 'Idle',
						connecting: 'Connecting',
						live: 'Live',
						ended: 'Stream ended',
						error: 'Disconnected'
					} as const
				)[connection]
	);

	function append(batch: Line[]) {
		if (batch.length === 0) return;
		const merged =
			lines.length + batch.length > MAX_LINES
				? [...lines, ...batch].slice(-MAX_LINES)
				: [...lines, ...batch];
		lines = merged;
	}

	function flush() {
		frame = 0;
		if (incoming.length === 0) return;
		const batch = incoming;
		incoming = [];
		if (paused) {
			held = [...held, ...batch].slice(-MAX_LINES);
			pendingCount = held.length;
		} else {
			append(batch);
		}
	}

	function enqueue(line: Line) {
		incoming.push(line);
		if (!frame) frame = requestAnimationFrame(flush);
	}

	function disconnect() {
		source?.close();
		source = null;
	}

	function connect() {
		disconnect();
		errorMessage = null;
		connection = 'connecting';

		const params = new SvelteURLSearchParams({ lines: lineCount });
		if (processType !== 'all') params.set('process', processType);
		const es = new EventSource(`/api/apps/${encodeURIComponent(data.name)}/logs?${params}`);
		source = es;

		es.addEventListener('ready', () => {
			connection = 'live';
		});
		es.addEventListener('log', (event) => {
			try {
				const payload = JSON.parse((event as MessageEvent<string>).data) as {
					stream?: 'stdout' | 'stderr';
					text?: string;
				};
				enqueue({ id: nextId++, stream: payload.stream ?? 'stdout', text: payload.text ?? '' });
			} catch {
				// ignore malformed frames
			}
		});
		es.addEventListener('end', () => {
			connection = 'ended';
			es.close();
			if (source === es) source = null;
		});
		// Application-level `error` events carry a message; transport errors do not.
		es.addEventListener('error', (event) => {
			const message = (event as MessageEvent<string>).data;
			if (typeof message === 'string' && message) {
				try {
					errorMessage =
						(JSON.parse(message) as { message?: string }).message ?? 'Log stream failed';
				} catch {
					errorMessage = 'Log stream failed';
				}
			} else {
				errorMessage = 'Connection to the log stream was lost.';
			}
			connection = 'error';
			// Do not let EventSource auto-reconnect: that would replay the backlog as duplicates.
			es.close();
			if (source === es) source = null;
		});
	}

	function resume() {
		paused = false;
		if (held.length) {
			append(held);
			held = [];
			pendingCount = 0;
		}
	}

	function togglePause() {
		if (paused) resume();
		else paused = true;
	}

	function clear() {
		lines = [];
		held = [];
		pendingCount = 0;
	}

	function download() {
		const text = lines.map((l) => l.text).join('\n') + '\n';
		const blob = new Blob([text], { type: 'text/plain;charset=utf-8' });
		const url = URL.createObjectURL(blob);
		const a = document.createElement('a');
		a.href = url;
		a.download = `${data.name}-${new Date().toISOString().replace(/[:.]/g, '-')}.log`;
		document.body.append(a);
		a.click();
		a.remove();
		URL.revokeObjectURL(url);
		toast.success(`Downloaded ${lines.length} lines`);
	}

	function scrollToBottom() {
		if (!viewport) return;
		viewport.scrollTop = viewport.scrollHeight;
	}

	function onScroll() {
		if (!viewport) return;
		const distance = viewport.scrollHeight - viewport.scrollTop - viewport.clientHeight;
		atBottom = distance < 48;
		// Scrolling up manually pauses auto-follow; scrolling back down re-enables it.
		if (!atBottom && autoscroll) autoscroll = false;
		else if (atBottom && !autoscroll && preferences.logAutoscroll) autoscroll = true;
	}

	function escapeRegExp(value: string) {
		return value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
	}

	/** Split a line into [text, isMatch] chunks for highlighting. */
	function segments(text: string, needle: string): [string, boolean][] {
		if (!needle) return [[text, false]];
		const parts = text.split(new RegExp(`(${escapeRegExp(needle)})`, 'gi'));
		return parts
			.filter((p) => p !== '')
			.map((p) => [p, p.toLowerCase() === needle.toLowerCase()] as [string, boolean]);
	}

	$effect(() => {
		// Follow the tail whenever new lines arrive.
		void visible.length;
		if (autoscroll) void tick().then(scrollToBottom);
	});

	onMount(() => {
		lineCount = String(preferences.logLines);
		if (!LINE_OPTIONS.includes(lineCount)) lineCount = '200';
		autoscroll = preferences.logAutoscroll;
		if (data.app?.deployed) connect();
		return () => {
			disconnect();
			if (frame) cancelAnimationFrame(frame);
		};
	});
</script>

<svelte:head><title>Logs · {data.name} · Dokku Control Panel</title></svelte:head>

<div class="overflow-hidden rounded-xl border bg-card">
	<!-- Toolbar -->
	<div class="flex flex-col gap-3 border-b p-3 lg:flex-row lg:items-center lg:justify-between">
		<div class="flex flex-wrap items-center gap-2">
			<StatusBadge status={statusForBadge} label={statusLabel} />

			<div class="relative">
				<SearchIcon
					class="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground"
				/>
				<Input
					bind:value={query}
					type="search"
					placeholder="Search logs…"
					aria-label="Search logs"
					class="h-8 w-48 pl-8 font-mono"
				/>
			</div>
			{#if q}
				<span class="text-xs text-muted-foreground tabular-nums">{matchCount} matches</span>
				<div class="flex items-center gap-1.5">
					<Switch size="sm" id="only-matches" bind:checked={onlyMatches} />
					<Label for="only-matches" class="text-xs text-muted-foreground">Only matches</Label>
				</div>
			{/if}
		</div>

		<div class="flex flex-wrap items-center gap-2">
			<Select.Root
				type="single"
				bind:value={processType}
				onValueChange={() => connect()}
				disabled={processTypes.length === 0}
			>
				<Select.Trigger size="sm" class="w-32" aria-label="Process">
					{processType === 'all' ? 'All processes' : processType}
				</Select.Trigger>
				<Select.Content>
					<Select.Item value="all">All processes</Select.Item>
					{#each processTypes as type (type)}
						<Select.Item value={type}>{type}</Select.Item>
					{/each}
				</Select.Content>
			</Select.Root>

			<Select.Root
				type="single"
				bind:value={lineCount}
				onValueChange={(value) => {
					preferences.logLines = Number(value);
					preferences.save();
					connect();
				}}
			>
				<Select.Trigger size="sm" class="w-28" aria-label="Initial lines">
					{lineCount} lines
				</Select.Trigger>
				<Select.Content>
					{#each LINE_OPTIONS as option (option)}
						<Select.Item value={option}>{option} lines</Select.Item>
					{/each}
				</Select.Content>
			</Select.Root>

			<div class="flex items-center gap-1.5 px-1">
				<Switch
					size="sm"
					id="autoscroll"
					bind:checked={autoscroll}
					onCheckedChange={(checked) => {
						preferences.logAutoscroll = checked;
						preferences.save();
						if (checked) void tick().then(scrollToBottom);
					}}
				/>
				<Label for="autoscroll" class="text-xs text-muted-foreground">Autoscroll</Label>
			</div>

			<Button
				variant={paused ? 'default' : 'outline'}
				onclick={togglePause}
				disabled={connection !== 'live'}
				aria-pressed={paused}
			>
				{#if paused}<PlayIcon /> Resume{:else}<PauseIcon /> Pause{/if}
			</Button>
			<Button variant="outline" onclick={clear} disabled={lines.length === 0}>
				<EraserIcon /> Clear
			</Button>
			<Button variant="outline" onclick={download} disabled={lines.length === 0}>
				<DownloadIcon /> Download
			</Button>
			<Button
				variant="outline"
				onclick={connect}
				disabled={connection === 'connecting'}
				aria-label="Reconnect"
			>
				<RefreshCwIcon class={connection === 'connecting' ? 'animate-spin' : ''} />
				{connection === 'live' ? 'Restart stream' : 'Reconnect'}
			</Button>
		</div>
	</div>

	<!-- Viewport -->
	<div class="relative">
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<div
			bind:this={viewport}
			onscroll={onScroll}
			role="log"
			aria-live="off"
			aria-label="Application logs"
			tabindex="0"
			class="h-[60vh] min-h-72 overflow-auto bg-black/40 p-3 font-mono text-[0.75rem] leading-5 outline-none focus-visible:ring-2 focus-visible:ring-ring/40 dark:bg-black/30"
		>
			{#if !data.app?.deployed}
				<p class="py-10 text-center text-muted-foreground">
					This app has not been deployed yet, so there are no logs to stream.
				</p>
			{:else if visible.length === 0}
				<div
					class="flex h-full flex-col items-center justify-center gap-2 text-center text-muted-foreground"
				>
					{#if connection === 'error'}
						<UnplugIcon class="size-5 text-destructive" />
						<p class="text-destructive">{errorMessage}</p>
					{:else if connection === 'connecting'}
						<RefreshCwIcon class="size-5 animate-spin" />
						<p>Connecting to the log stream…</p>
					{:else if q && onlyMatches && lines.length > 0}
						<p>No lines match “{q}”.</p>
					{:else}
						<p>Waiting for log output…</p>
					{/if}
				</div>
			{:else}
				{#each visible as line (line.id)}
					<div
						class={cn(
							'break-words whitespace-pre-wrap',
							line.stream === 'stderr' ? 'text-red-300' : 'text-foreground/90'
						)}
					>
						{#each segments(line.text, q) as [text, hit], i (i)}{#if hit}<mark
									class="rounded-sm bg-primary/40 px-px text-foreground">{text}</mark
								>{:else}{text}{/if}{/each}
					</div>
				{/each}
			{/if}
		</div>

		{#if !atBottom && visible.length > 0}
			<Button
				size="sm"
				class="absolute right-4 bottom-4 shadow-lg"
				onclick={() => {
					autoscroll = true;
					scrollToBottom();
				}}
			>
				<ArrowDownIcon /> Jump to latest
			</Button>
		{/if}
	</div>

	<!-- Footer -->
	<div
		class="flex flex-wrap items-center justify-between gap-2 border-t px-3 py-2 text-[0.6875rem] text-muted-foreground"
	>
		<span class="tabular-nums">
			{lines.length} line{lines.length === 1 ? '' : 's'} buffered (max {MAX_LINES})
			{#if errorMessage && connection === 'error'}
				· <span class="text-destructive">{errorMessage}</span>
			{/if}
		</span>
		<span>Streams <code class="font-mono">dokku logs -t</code> over Server-Sent Events</span>
	</div>
</div>
