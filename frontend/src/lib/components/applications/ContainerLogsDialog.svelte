<script lang="ts">
	import { SvelteURLSearchParams } from 'svelte/reactivity';

	import { onMount, tick } from 'svelte';
	import { toast } from 'svelte-sonner';
	import StatusBadge from '#lib/components/shared/StatusBadge.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import {
		CopyIcon,
		DownloadIcon,
		EraserIcon,
		PauseIcon,
		PlayIcon,
		RefreshCwIcon,
		UnplugIcon
	} from '#lib/icons.ts';
	import { cn } from '#lib/utils.js';

	interface Props {
		/** Related Dokku app when known; omitted for standalone Docker overview. */
		appName?: string;
		containerId: string;
		containerName: string;
		onClose: () => void;
	}

	let { appName, containerId, containerName, onClose }: Props = $props();

	interface Line {
		id: number;
		stream: 'stdout' | 'stderr';
		text: string;
	}

	type ConnectionState = 'idle' | 'connecting' | 'live' | 'ended' | 'error';

	const MAX_LINES = 5000;
	const LINE_OPTIONS = ['100', '200', '500'];

	let open = $state(true);
	let lines = $state.raw<Line[]>([]);
	let connection = $state<ConnectionState>('idle');
	let errorMessage = $state<string | null>(null);
	let paused = $state(false);
	let pendingCount = $state(0);
	let autoscroll = $state(true);
	let lineCount = $state('200');
	let viewport: HTMLDivElement | undefined = $state();

	let source: EventSource | null = null;
	let nextId = 0;
	let incoming: Line[] = [];
	let held: Line[] = [];
	let frame = 0;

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
		lines =
			lines.length + batch.length > MAX_LINES
				? [...lines, ...batch].slice(-MAX_LINES)
				: [...lines, ...batch];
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
		if (appName) params.set('app', appName);
		const es = new EventSource(`/api/containers/logs/${encodeURIComponent(containerId)}?${params}`);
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
				enqueue({
					id: nextId++,
					stream: payload.stream ?? 'stdout',
					text: payload.text ?? ''
				});
			} catch {
				/* ignore */
			}
		});
		es.addEventListener('end', () => {
			connection = 'ended';
			es.close();
			if (source === es) source = null;
		});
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
				errorMessage = 'Connection to the container log stream was lost.';
			}
			connection = 'error';
			es.close();
			if (source === es) source = null;
		});
	}

	function togglePause() {
		if (paused) {
			paused = false;
			if (held.length) {
				append(held);
				held = [];
				pendingCount = 0;
			}
		} else {
			paused = true;
		}
	}

	function clear() {
		lines = [];
		held = [];
		pendingCount = 0;
	}

	async function copyLogs() {
		const text = lines.map((l) => l.text).join('\n');
		try {
			await navigator.clipboard.writeText(text);
			toast.success('Logs copied');
		} catch {
			toast.error('Could not copy logs');
		}
	}

	function download() {
		const text = lines.map((l) => l.text).join('\n') + '\n';
		const blob = new Blob([text], { type: 'text/plain;charset=utf-8' });
		const url = URL.createObjectURL(blob);
		const a = document.createElement('a');
		a.href = url;
		a.download = `${containerName}-${new Date().toISOString().replace(/[:.]/g, '-')}.log`;
		document.body.append(a);
		a.click();
		a.remove();
		URL.revokeObjectURL(url);
	}

	function scrollToBottom() {
		if (!viewport) return;
		viewport.scrollTop = viewport.scrollHeight;
	}

	$effect(() => {
		void lines.length;
		if (autoscroll) void tick().then(scrollToBottom);
	});

	$effect(() => {
		if (!open) {
			disconnect();
			onClose();
		}
	});

	onMount(() => {
		connect();
		return () => {
			disconnect();
			if (frame) cancelAnimationFrame(frame);
		};
	});
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="flex max-h-[85vh] w-[min(96vw,56rem)] flex-col gap-0 p-0 sm:max-w-4xl">
		<Dialog.Header class="border-b px-4 py-3">
			<Dialog.Title class="text-sm font-semibold">Container logs · {containerName}</Dialog.Title>
			<Dialog.Description class="text-xs">
				Source: <span class="font-medium text-foreground">External Docker</span>
				(not Dokku application logs)
				{#if appName}
					· linked from app <code class="font-mono">{appName}</code>
				{/if}
			</Dialog.Description>
		</Dialog.Header>

		<div class="flex flex-wrap items-center gap-2 border-b px-3 py-2">
			<StatusBadge
				status={paused && connection === 'live' ? 'pending' : connection}
				label={statusLabel}
			/>
			<Select.Root
				type="single"
				bind:value={lineCount}
				onValueChange={() => {
					clear();
					connect();
				}}
			>
				<Select.Trigger size="sm" class="w-28" aria-label="Tail lines">
					{lineCount} lines
				</Select.Trigger>
				<Select.Content>
					{#each LINE_OPTIONS as option (option)}
						<Select.Item value={option}>{option} lines</Select.Item>
					{/each}
				</Select.Content>
			</Select.Root>
			<Button
				variant={paused ? 'default' : 'outline'}
				size="sm"
				onclick={togglePause}
				disabled={connection !== 'live'}
			>
				{#if paused}<PlayIcon /> Resume{:else}<PauseIcon /> Pause{/if}
			</Button>
			<Button variant="outline" size="sm" onclick={clear} disabled={lines.length === 0}>
				<EraserIcon /> Clear
			</Button>
			<Button variant="outline" size="sm" onclick={copyLogs} disabled={lines.length === 0}>
				<CopyIcon /> Copy
			</Button>
			<Button variant="outline" size="sm" onclick={download} disabled={lines.length === 0}>
				<DownloadIcon /> Download
			</Button>
			<Button
				variant="outline"
				size="sm"
				onclick={() => {
					clear();
					connect();
				}}
				disabled={connection === 'connecting'}
			>
				<RefreshCwIcon class={connection === 'connecting' ? 'animate-spin' : ''} />
				Reconnect
			</Button>
		</div>

		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<div
			bind:this={viewport}
			role="log"
			aria-live="off"
			aria-label="Container logs"
			tabindex="0"
			class="min-h-64 flex-1 overflow-auto bg-black/40 p-3 font-mono text-[0.75rem] leading-5 dark:bg-black/30"
		>
			{#if lines.length === 0}
				<div class="flex h-48 flex-col items-center justify-center gap-2 text-muted-foreground">
					{#if connection === 'error'}
						<UnplugIcon class="size-5 text-destructive" />
						<p class="text-destructive">{errorMessage}</p>
					{:else if connection === 'connecting'}
						<RefreshCwIcon class="size-5 animate-spin" />
						<p>Connecting…</p>
					{:else}
						<p>Waiting for log output…</p>
					{/if}
				</div>
			{:else}
				{#each lines as line (line.id)}
					<div
						class={cn(
							'break-words whitespace-pre-wrap',
							line.stream === 'stderr' ? 'text-red-300' : 'text-foreground/90'
						)}
					>
						{line.text}
					</div>
				{/each}
			{/if}
		</div>

		<div class="border-t px-3 py-2 text-[0.6875rem] text-muted-foreground">
			Streams <code class="font-mono">docker logs -f</code> over SSE · separate from
			<code class="font-mono">dokku logs</code>
		</div>
	</Dialog.Content>
</Dialog.Root>
