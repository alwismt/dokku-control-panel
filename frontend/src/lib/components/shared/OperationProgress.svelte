<script lang="ts">
	import { goto, invalidateAll } from '$app/navigation';
	import { Button } from '$lib/components/ui/button/index.js';
	import { toast } from 'svelte-sonner';

	export interface OperationJobSnapshot {
		id: string;
		kind: string;
		plugin: string | null;
		resourceName: string;
		status: 'queued' | 'running' | 'success' | 'error';
		phase: string;
		logs: string;
		error: string | null;
		redirectTo: string;
		createdAt: string;
		updatedAt?: string;
		successMessage?: string;
		live?: boolean;
	}

	interface Props {
		jobId: string;
		initial?: OperationJobSnapshot | null;
		/** When true, skip goto on success (caller already on the target page). */
		skipRedirect?: boolean;
		onDismiss?: () => void;
		onSuccess?: (job: OperationJobSnapshot) => void;
	}

	let { jobId, initial = null, skipRedirect = false, onDismiss, onSuccess }: Props = $props();

	let job = $state<OperationJobSnapshot | null>(initial);
	let errorMessage = $state<string | null>(null);
	let logEl = $state<HTMLPreElement | null>(null);
	let finished = $state(false);

	const title = $derived.by(() => {
		if (!job) return 'Working…';
		if (job.status === 'error') return 'Operation failed';
		if (job.status === 'success') {
			switch (job.kind) {
				case 'service.provision':
					return 'Service created';
				case 'service.destroy':
					return 'Service deleted';
				case 'app.create':
					return 'Application created';
				case 'app.destroy':
					return 'Application deleted';
				default:
					return 'Done';
			}
		}
		switch (job.kind) {
			case 'service.provision':
				return 'Provisioning service';
			case 'service.destroy':
				return 'Deleting service';
			case 'app.create':
				return 'Creating application';
			case 'app.destroy':
				return 'Deleting application';
			default:
				return 'Working…';
		}
	});

	const phaseLabel = $derived.by(() => {
		if (!job) return 'Starting…';
		switch (job.phase) {
			case 'installing_plugin':
				return `Installing ${job.plugin} plugin…`;
			case 'creating_service':
				return `Creating ${job.resourceName}…`;
			case 'destroying_service':
				return `Destroying ${job.resourceName}…`;
			case 'creating_app':
				return `Creating ${job.resourceName}…`;
			case 'destroying_app':
				return `Destroying ${job.resourceName}…`;
			case 'done':
				return job.status === 'success' ? 'Done' : 'Finished';
			case 'queued':
				return 'Queued…';
			default:
				return job.status === 'running' ? 'Working…' : job.status;
		}
	});

	const resourceLabel = $derived.by(() => {
		if (!job) return '';
		return job.plugin ? `${job.plugin}/${job.resourceName}` : job.resourceName;
	});

	const elapsed = $derived.by(() => {
		if (!job?.createdAt) return '';
		const start = new Date(job.createdAt).getTime();
		const end =
			job.status === 'success' || job.status === 'error'
				? new Date(job.updatedAt ?? job.createdAt).getTime()
				: Date.now();
		const seconds = Math.max(0, Math.floor((end - start) / 1000));
		if (seconds < 60) return `${seconds}s`;
		return `${Math.floor(seconds / 60)}m ${seconds % 60}s`;
	});

	$effect(() => {
		if (!jobId) return;
		let cancelled = false;
		let timer: ReturnType<typeof setInterval> | undefined;

		async function poll() {
			try {
				const res = await fetch(`/api/operations/jobs/${encodeURIComponent(jobId)}`, {
					headers: { accept: 'application/json' }
				});
				if (!res.ok) {
					if (res.status === 404) {
						errorMessage = 'Job not found';
						clearInterval(timer);
						return;
					}
					throw new Error(`HTTP ${res.status}`);
				}
				const next = (await res.json()) as OperationJobSnapshot;
				if (cancelled) return;
				job = next;
				errorMessage = null;

				queueMicrotask(() => {
					if (logEl) logEl.scrollTop = logEl.scrollHeight;
				});

				if (next.status === 'success' && !finished) {
					finished = true;
					clearInterval(timer);
					toast.success(next.successMessage ?? 'Done');
					onSuccess?.(next);
					if (skipRedirect) {
						await invalidateAll();
					} else if (next.redirectTo) {
						await goto(next.redirectTo, { invalidateAll: true });
					}
					return;
				}
				if (next.status === 'error') {
					clearInterval(timer);
				}
			} catch {
				if (!cancelled) errorMessage = 'Could not refresh progress';
			}
		}

		void poll();
		timer = setInterval(() => void poll(), 1000);
		return () => {
			cancelled = true;
			clearInterval(timer);
		};
	});
</script>

<section class="rounded-xl border bg-card p-4">
	<div class="mb-3 flex flex-wrap items-start justify-between gap-2">
		<div class="min-w-0">
			<h2 class="text-sm font-semibold tracking-tight">{title}</h2>
			<p class="text-xs text-muted-foreground">
				{phaseLabel}
				{#if elapsed}
					· {elapsed}
				{/if}
				{#if resourceLabel}
					· <span class="font-mono">{resourceLabel}</span>
				{/if}
			</p>
		</div>
		{#if job?.status === 'error' || job?.status === 'success'}
			<Button type="button" variant="ghost" size="sm" onclick={() => onDismiss?.()}>Dismiss</Button>
		{/if}
	</div>

	{#if job?.error}
		<p class="mb-2 text-xs text-destructive">{job.error}</p>
	{:else if errorMessage}
		<p class="mb-2 text-xs text-destructive">{errorMessage}</p>
	{/if}

	<pre
		bind:this={logEl}
		class="max-h-64 overflow-auto rounded-lg border bg-background/80 p-3 font-mono text-[0.6875rem] leading-relaxed whitespace-pre-wrap text-muted-foreground"
	>{job?.logs || 'Waiting for output…'}</pre>
</section>
