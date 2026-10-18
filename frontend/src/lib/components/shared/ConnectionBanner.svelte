<script lang="ts">
	import { invalidateAll } from '#lib/api/resource.svelte.ts';
	import { Button } from '#lib/components/ui/button/index.js';
	import { FlaskConicalIcon, RefreshCwIcon, UnplugIcon } from '#lib/icons.ts';
	import { cn } from '#lib/utils.js';

	interface Props {
		/** `disconnected`: Dokku can't be reached. `fixtures`: dev fixtures are active. */
		kind?: 'disconnected' | 'fixtures';
		message?: string;
		class?: string;
		retry?: boolean;
	}

	let { kind = 'disconnected', message, class: className, retry = true }: Props = $props();

	let retrying = $state(false);

	async function onRetry() {
		retrying = true;
		try {
			await invalidateAll();
		} finally {
			retrying = false;
		}
	}
</script>

{#if kind === 'fixtures'}
	<div
		role="status"
		class={cn(
			'flex items-center gap-3 rounded-lg border border-primary/30 bg-primary/10 px-3.5 py-2.5 text-xs/relaxed',
			className
		)}
	>
		<FlaskConicalIcon class="size-4 shrink-0 text-primary" />
		<p class="min-w-0 flex-1">
			<span class="font-medium text-foreground">Development fixtures are active.</span>
			<span class="text-muted-foreground">
				{message ?? 'The data shown comes from an in-memory fake Dokku, not a real server.'}
			</span>
		</p>
	</div>
{:else}
	<div
		role="alert"
		class={cn(
			'flex flex-col gap-3 rounded-lg border border-destructive/30 bg-destructive/10 px-3.5 py-3 text-xs/relaxed sm:flex-row sm:items-center',
			className
		)}
	>
		<UnplugIcon class="size-4 shrink-0 text-destructive" />
		<div class="min-w-0 flex-1">
			<p class="font-medium text-foreground">Can't reach Dokku</p>
			<p class="text-muted-foreground">
				{message ??
					'The Dokku executor is not responding. Check that it is running and that the web process can reach it.'}
			</p>
		</div>
		{#if retry}
			<Button variant="outline" size="sm" onclick={onRetry} disabled={retrying}>
				<RefreshCwIcon class={retrying ? 'animate-spin' : ''} />
				Retry
			</Button>
		{/if}
	</div>
{/if}
