<script lang="ts">
	import { goto } from '$app/navigation';
	import { refreshResources } from '#lib/api/resource.svelte.ts';
	import { Button } from '#lib/components/ui/button/index.js';
	import { toast } from 'svelte-sonner';

	import { untrack } from 'svelte';
	import { watchOperation } from '#lib/api/operations.ts';
	import type { OperationJobSnapshot } from '#lib/api/types.ts';

	interface Props {
		jobId: string;
		initial?: OperationJobSnapshot | null;
		/** When true, skip goto on success (caller already on the target page). */
		skipRedirect?: boolean;
		onDismiss?: () => void;
		onSuccess?: (job: OperationJobSnapshot) => void;
		onSnapshot?: (job: OperationJobSnapshot) => void;
		onError?: (message: string) => void;
	}

	let {
		jobId,
		initial = null,
		skipRedirect = false,
		onDismiss,
		onSuccess,
		onSnapshot,
		onError
	}: Props = $props();

	let job = $state<OperationJobSnapshot | null>(null);
	let errorMessage = $state<string | null>(null);
	let logEl = $state<HTMLPreElement | null>(null);

	const title = $derived.by(() => {
		if (!job) return 'Working…';
		if (job.status === 'error') return 'Operation failed';
		if (job.status === 'success') {
			switch (job.kind) {
				case 'plugin.install':
					return "Let's Encrypt setup complete";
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
			case 'plugin.install':
				return "Setting up Let's Encrypt";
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
			case 'checking_plugin':
				return 'Checking plugin…';
			case 'enabling_plugin':
				return 'Enabling plugin…';
			case 'configuring_renewal':
				return 'Configuring automatic renewal…';
			case 'verifying_plugin':
				return 'Verifying setup…';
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
		if (job.kind === 'plugin.install') return job.plugin ?? job.resourceName;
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
		const id = jobId;
		if (!id) return;
		job = untrack(() => initial);
		errorMessage = null;
		return watchOperation(id, {
			onSnapshot(next) {
				job = next;
				onSnapshot?.(next);
				errorMessage = null;
				queueMicrotask(() => {
					if (logEl) logEl.scrollTop = logEl.scrollHeight;
				});
			},
			async onComplete(next) {
				if (next.status === 'success') {
					toast.success(next.successMessage || 'Done');
					onSuccess?.(next);
					if (!skipRedirect && next.redirectTo) {
						await goto(next.redirectTo, { invalidateAll: true });
						return;
					}
				}
				await refreshResources(undefined, true);
			},
			onError(message) {
				errorMessage = message;
				onError?.(message);
			}
		});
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
		{#if job?.status === 'error' || job?.status === 'success' || errorMessage === 'Job not found'}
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
		class="max-h-64 overflow-auto rounded-lg border bg-background/80 p-3 font-mono text-[0.6875rem] leading-relaxed whitespace-pre-wrap text-muted-foreground">{job?.logs ||
			'Waiting for output…'}</pre>
</section>
