<script lang="ts">
	import { goto } from '$app/navigation';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import ConfirmDialog from '#lib/components/shared/ConfirmDialog.svelte';
	import { submitAction } from '#lib/helpers/actions.ts';
	import {
		EllipsisIcon,
		ExternalLinkIcon,
		HammerIcon,
		PlayIcon,
		RotateCwIcon,
		SquareIcon,
		Trash2Icon
	} from '#lib/icons.ts';

	interface Props {
		app: {
			name: string;
			status: string;
			domains: string[];
			sslEnabled: boolean | null;
		};
		/** Where to go after a successful delete. Default: stay (list refreshes). */
		afterDelete?: string;
		align?: 'start' | 'end';
	}

	let { app, afterDelete, align = 'end' }: Props = $props();

	let busy = $state<string | null>(null);
	let confirmDelete = $state(false);
	let confirmRebuild = $state(false);

	const openUrl = $derived(
		app.domains[0] ? `${app.sslEnabled ? 'https' : 'http'}://${app.domains[0]}` : null
	);
	const running = $derived(app.status === 'running');
	const deployed = $derived(app.status !== 'not-deployed');

	async function run(action: 'restart' | 'start' | 'stop' | 'rebuild') {
		busy = action;
		await submitAction('/apps?/' + action, { name: app.name });
		busy = null;
	}

	async function destroy() {
		const outcome = await submitAction<{ jobId?: string }>(
			'/apps?/startDestroy',
			{ name: app.name, confirmName: app.name },
			{ toast: false, refresh: false }
		);
		if (outcome.ok && outcome.data?.jobId) {
			// Always land on the apps list so the live destroy log panel can show.
			await goto(`${afterDelete ?? '/apps'}?job=${encodeURIComponent(outcome.data.jobId)}`, {
				invalidateAll: true
			});
		}
	}
</script>

<DropdownMenu.Root>
	<DropdownMenu.Trigger>
		{#snippet child({ props })}
			<Button
				{...props}
				variant="ghost"
				size="icon"
				aria-label="Actions for {app.name}"
				disabled={busy !== null}
			>
				<EllipsisIcon />
			</Button>
		{/snippet}
	</DropdownMenu.Trigger>
	<DropdownMenu.Content {align} class="w-52">
		{#if openUrl}
			<DropdownMenu.Item>
				{#snippet child({ props })}
					<a {...props} href={openUrl} target="_blank" rel="noopener noreferrer">
						<ExternalLinkIcon /> Open app
					</a>
				{/snippet}
			</DropdownMenu.Item>
		{:else}
			<DropdownMenu.Item disabled><ExternalLinkIcon /> Open (no domain)</DropdownMenu.Item>
		{/if}
		<DropdownMenu.Separator />
		<DropdownMenu.Item disabled={!deployed || !running} onSelect={() => run('restart')}>
			<RotateCwIcon /> Restart
		</DropdownMenu.Item>
		{#if running}
			<DropdownMenu.Item onSelect={() => run('stop')}><SquareIcon /> Stop</DropdownMenu.Item>
		{:else}
			<DropdownMenu.Item disabled={!deployed} onSelect={() => run('start')}>
				<PlayIcon /> Start
			</DropdownMenu.Item>
		{/if}
		<DropdownMenu.Item
			disabled={!deployed}
			title="Rebuild from the last deployed source and redeploy"
			onSelect={() => (confirmRebuild = true)}
		>
			<HammerIcon /> Rebuild…
		</DropdownMenu.Item>
		<DropdownMenu.Separator />
		<DropdownMenu.Item variant="destructive" onSelect={() => (confirmDelete = true)}>
			<Trash2Icon /> Delete…
		</DropdownMenu.Item>
	</DropdownMenu.Content>
</DropdownMenu.Root>

<ConfirmDialog
	bind:open={confirmRebuild}
	title="Rebuild {app.name}?"
	description="Rebuilds the app from its last deployed source and redeploys it (dokku ps:rebuild). This can take several minutes and the app may restart."
	confirmLabel="Rebuild"
	onconfirm={() => run('rebuild')}
/>

<ConfirmDialog
	bind:open={confirmDelete}
	destructive
	title="Delete {app.name}?"
	description="This destroys the app, its containers, configuration and domains. Linked datastores are kept, but this cannot be undone."
	confirmLabel="Delete application"
	confirmText={app.name}
	onconfirm={destroy}
/>
