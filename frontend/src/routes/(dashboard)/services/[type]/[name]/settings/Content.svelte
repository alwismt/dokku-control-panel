<script lang="ts">
	import { goto } from '$app/navigation';
	import ConfirmDialog from '#lib/components/shared/ConfirmDialog.svelte';
	import EmptyState from '#lib/components/shared/EmptyState.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import { submitAction, toastEnhance } from '#lib/helpers/actions.ts';
	import {
		BoxesIcon,
		PlayIcon,
		PlusIcon,
		RotateCwIcon,
		SquareIcon,
		Trash2Icon,
		TriangleAlertIcon,
		UnplugIcon
	} from '#lib/icons.ts';
	import type { PageProps } from './$types';
	import type { ResolvedRouteData } from '#lib/api/resource.svelte.ts';

	let { data }: { data: ResolvedRouteData<PageProps['data']> } = $props();

	const service = $derived(data.service);
	const host = $derived(data.host);
	const isHost = $derived(data.isHost);
	const canManage = $derived(host?.canManage ?? false);

	let selected = $state('');
	let linking = $state(false);
	let unlinkTarget = $state<string | null>(null);
	let unlinkOpen = $state(false);
	let deleteOpen = $state(false);
	let stopOpen = $state(false);
	let managing = $state(false);

	async function unlink() {
		if (unlinkTarget) await submitAction('?/unlink', { app: unlinkTarget });
	}

	async function destroy() {
		const outcome = await submitAction<{ jobId?: string }>(
			'?/startDestroy',
			{ confirmName: data.name },
			{ toast: false, refresh: false }
		);
		if (outcome.ok && outcome.data?.jobId) {
			// Leave the doomed detail page; services list restores the live log panel.
			await goto(`/services?job=${encodeURIComponent(outcome.data.jobId)}`, {
				invalidateAll: true
			});
		}
	}

	async function manage(action: 'start' | 'stop' | 'restart') {
		managing = true;
		try {
			await submitAction(`?/${action}`, {});
		} finally {
			managing = false;
		}
	}
</script>

<svelte:head><title>Settings · {data.name} · Dokku Control Panel</title></svelte:head>

{#if isHost && host}
	<div class="space-y-6">
		<Card.Root class="gap-0 py-0">
			<Card.Header class="border-b py-4">
				<Card.Title class="text-sm font-semibold">Service management</Card.Title>
				<Card.Description class="text-xs">
					Start, stop, or restart the systemd unit
					<code class="font-mono">{host.serviceName}</code>. Does not modify PostgreSQL
					configuration or databases.
				</Card.Description>
			</Card.Header>
			<Card.Content class="flex flex-col gap-4 py-5">
				{#if !canManage}
					<p class="text-xs text-muted-foreground">
						Management actions are disabled because the SSH user cannot run
						<code class="font-mono">sudo -n systemctl</code>. Grant passwordless sudo for systemctl
						on this host to enable Start / Stop / Restart.
					</p>
				{/if}
				<div class="flex flex-wrap gap-2">
					<form
						method="POST"
						action="?/start"
						use:toastEnhance={{
							onStart: () => (managing = true),
							onDone: () => (managing = false)
						}}
					>
						<Button
							type="submit"
							size="lg"
							class="h-9"
							disabled={!canManage || managing || host.status === 'running'}
						>
							<PlayIcon /> Start
						</Button>
					</form>
					<Button
						variant="outline"
						size="lg"
						class="h-9"
						disabled={!canManage || managing || host.status === 'stopped'}
						onclick={() => (stopOpen = true)}
					>
						<SquareIcon /> Stop
					</Button>
					<form
						method="POST"
						action="?/restart"
						use:toastEnhance={{
							onStart: () => (managing = true),
							onDone: () => (managing = false)
						}}
					>
						<Button
							type="submit"
							variant="outline"
							size="lg"
							class="h-9"
							disabled={!canManage || managing}
						>
							<RotateCwIcon /> Restart
						</Button>
					</form>
				</div>
			</Card.Content>
		</Card.Root>
	</div>

	<ConfirmDialog
		bind:open={stopOpen}
		title="Stop PostgreSQL {host.version}?"
		description="Stops the systemd unit {host.serviceName}. Applications using this database will lose connectivity until it is started again."
		confirmLabel="Stop service"
		onconfirm={() => manage('stop')}
	/>
{:else if service}
	<div class="space-y-6">
		<Card.Root class="gap-0 py-0">
			<Card.Header class="border-b py-4">
				<Card.Title class="text-sm font-semibold">Linked applications</Card.Title>
				<Card.Description class="text-xs">
					Linking exposes the connection URL to the app as an environment variable and restarts it.
				</Card.Description>
			</Card.Header>

			<Card.Content class="border-b py-4">
				{#await data.apps}
					<p class="text-xs text-muted-foreground">Loading applications…</p>
				{:then res}
					{#if !res.ok}
						<p class="text-xs text-destructive">{'error' in res ? res.error : 'Failed'}</p>
					{:else}
						{@const available = res.data.filter((a) => !service.links.includes(a))}
						{#if available.length === 0}
							<p class="text-xs text-muted-foreground">
								{res.data.length === 0
									? 'There are no applications to link yet.'
									: 'Every application is already linked to this service.'}
							</p>
						{:else}
							<form
								method="POST"
								action="?/link"
								class="flex flex-col gap-2 sm:flex-row sm:items-center"
								use:toastEnhance={{
									onStart: () => (linking = true),
									onSuccess: () => (selected = ''),
									onDone: () => (linking = false)
								}}
							>
								<input type="hidden" name="app" value={selected} />
								<Select.Root type="single" bind:value={selected}>
									<Select.Trigger class="h-9 w-full sm:w-64" aria-label="Application to link">
										{selected || 'Choose an application'}
									</Select.Trigger>
									<Select.Content>
										{#each available as app (app)}
											<Select.Item value={app}>{app}</Select.Item>
										{/each}
									</Select.Content>
								</Select.Root>
								<Button type="submit" size="lg" class="h-9" disabled={!selected || linking}>
									<PlusIcon />
									{linking ? 'Linking…' : 'Link application'}
								</Button>
							</form>
						{/if}
					{/if}
				{/await}
			</Card.Content>

			{#if service.links.length === 0}
				<EmptyState bare icon={BoxesIcon} title="No linked applications" class="py-8" />
			{:else}
				<ul class="divide-y">
					{#each service.links as app (app)}
						<li class="flex items-center justify-between gap-3 px-4 py-3">
							<a
								href="/apps/{encodeURIComponent(app)}"
								class="flex items-center gap-2 text-[0.8125rem] font-medium hover:text-primary"
							>
								<BoxesIcon class="size-3.5 text-muted-foreground" />
								{app}
							</a>
							<Button
								variant="ghost"
								size="sm"
								onclick={() => {
									unlinkTarget = app;
									unlinkOpen = true;
								}}
							>
								<UnplugIcon /> Unlink
							</Button>
						</li>
					{/each}
				</ul>
			{/if}
		</Card.Root>

		<Card.Root class="gap-0 border-destructive/30 py-0">
			<Card.Header class="border-b border-destructive/20 py-4">
				<Card.Title class="flex items-center gap-2 text-sm font-semibold text-destructive">
					<TriangleAlertIcon class="size-4" /> Danger zone
				</Card.Title>
			</Card.Header>
			<Card.Content class="flex flex-col gap-4 py-5 sm:flex-row sm:items-center sm:justify-between">
				<div>
					<p class="text-[0.8125rem] font-medium">Delete this service</p>
					<p class="max-w-lg text-xs/relaxed text-muted-foreground">
						Destroys <span class="font-mono text-foreground">{data.name}</span> and
						<strong>all of its data</strong>. Linked apps lose their connection URL. This cannot be
						undone.
					</p>
				</div>
				<Button
					variant="destructive"
					class="bg-destructive text-white hover:bg-destructive/90 dark:bg-destructive/80"
					onclick={() => (deleteOpen = true)}
				>
					<Trash2Icon /> Delete service
				</Button>
			</Card.Content>
		</Card.Root>
	</div>

	<ConfirmDialog
		bind:open={unlinkOpen}
		title="Unlink {unlinkTarget}?"
		description="The connection URL is removed from the app's environment and the app restarts."
		confirmLabel="Unlink"
		onconfirm={unlink}
	/>

	<ConfirmDialog
		bind:open={deleteOpen}
		destructive
		title="Delete {data.name}?"
		description="This permanently destroys the datastore and all data stored in it."
		confirmLabel="Delete service and data"
		confirmText={data.name}
		onconfirm={destroy}
	/>
{/if}
