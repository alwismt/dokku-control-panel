<script lang="ts">
	import { SvelteMap } from 'svelte/reactivity';

	import { onDestroy } from 'svelte';
	import { toast } from 'svelte-sonner';
	import EmptyState from '#lib/components/shared/EmptyState.svelte';
	import ConfirmDialog from '#lib/components/shared/ConfirmDialog.svelte';
	import EnvVarDialog from '#lib/components/applications/EnvVarDialog.svelte';
	import BulkEnvDialog from '#lib/components/applications/BulkEnvDialog.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import * as Table from '#lib/components/ui/table/index.js';
	import { submitAction } from '#lib/helpers/actions.ts';
	import {
		CopyIcon,
		EyeIcon,
		EyeOffIcon,
		PlusIcon,
		Trash2Icon,
		TriangleAlertIcon,
		VariableIcon,
		WrenchIcon
	} from '#lib/icons.ts';
	import type { PageProps } from './$types';
	import type { ResolvedRouteData } from '#lib/api/resource.svelte.ts';

	let { data }: { data: ResolvedRouteData<PageProps['data']> } = $props();

	/** How long a revealed value stays on screen. */
	const REVEAL_MS = 30_000;

	const vars = $derived(data.env ?? []);
	const names = $derived(vars.map((v) => v.name));

	let addOpen = $state(false);
	let bulkOpen = $state(false);
	let editing = $state<string | null>(null);
	let editOpen = $state(false);
	let revealTarget = $state<string | null>(null);
	let revealOpen = $state(false);
	let deleteTarget = $state<string | null>(null);
	let deleteOpen = $state(false);

	// Real values live only in this component's memory and are wiped on a timer / on leave.
	let revealed = $state<Record<string, string>>({});
	const timers = new SvelteMap<string, ReturnType<typeof setTimeout>>();

	function hide(name: string) {
		clearTimeout(timers.get(name));
		timers.delete(name);
		const rest = { ...revealed };
		delete rest[name];
		revealed = rest;
	}

	async function reveal() {
		const name = revealTarget;
		if (!name) return;
		const outcome = await submitAction<{ revealed?: { name: string; value: string } }>(
			'?/reveal',
			{ key: name },
			{ toast: true, refresh: false }
		);
		const value = outcome.data?.revealed?.value;
		if (outcome.ok && typeof value === 'string') {
			revealed = { ...revealed, [name]: value };
			clearTimeout(timers.get(name));
			timers.set(
				name,
				setTimeout(() => hide(name), REVEAL_MS)
			);
		}
	}

	async function copy(name: string) {
		const value = revealed[name];
		if (value === undefined) return;
		try {
			await navigator.clipboard.writeText(value);
			toast.success(`Copied ${name}`);
		} catch {
			toast.error('Could not copy to the clipboard');
		}
	}

	async function remove() {
		if (!deleteTarget) return;
		const name = deleteTarget;
		const outcome = await submitAction('?/unset', { key: name, restart: 'on' });
		if (outcome.ok) hide(name);
	}

	onDestroy(() => {
		for (const timer of timers.values()) clearTimeout(timer);
		timers.clear();
		revealed = {};
	});
</script>

<svelte:head><title>Environment · {data.name} · Dokku Control Panel</title></svelte:head>

<div class="space-y-4">
	<div
		class="flex items-start gap-3 rounded-lg border border-warning/30 bg-warning/10 px-3.5 py-3 text-xs/relaxed"
	>
		<TriangleAlertIcon class="mt-0.5 size-4 shrink-0 text-warning" />
		<p class="text-muted-foreground">
			<span class="font-medium text-foreground">Changes restart the app.</span>
			Saving or removing variables normally restarts all processes. Values are masked by default; revealing
			one asks for confirmation and is written to the activity log (the value itself is never logged).
		</p>
	</div>

	<Card.Root class="gap-0 py-0">
		<Card.Header class="flex flex-row items-center justify-between gap-3 border-b py-4">
			<div>
				<Card.Title class="flex items-center gap-2 text-sm font-semibold">
					<VariableIcon class="size-4 text-muted-foreground" /> Environment variables
				</Card.Title>
				<Card.Description class="text-xs">{vars.length} configured</Card.Description>
			</div>
			<div class="flex items-center gap-2">
				<Button variant="outline" onclick={() => (bulkOpen = true)}>
					<WrenchIcon /> Bulk add
				</Button>
				<Button onclick={() => (addOpen = true)}><PlusIcon /> Add variable</Button>
			</div>
		</Card.Header>

		{#if vars.length === 0}
			<EmptyState
				bare
				icon={VariableIcon}
				title="No environment variables"
				description="Add configuration such as DATABASE_URL or API keys. They're available to your app at runtime."
			>
				<Button onclick={() => (addOpen = true)}><PlusIcon /> Add variable</Button>
				<Button variant="outline" onclick={() => (bulkOpen = true)}>Bulk add</Button>
			</EmptyState>
		{:else}
			<Table.Root>
				<Table.Header>
					<Table.Row class="hover:bg-transparent">
						<Table.Head class="pl-4">Name</Table.Head>
						<Table.Head>Value</Table.Head>
						<Table.Head class="pr-4 text-right"><span class="sr-only">Actions</span></Table.Head>
					</Table.Row>
				</Table.Header>
				<Table.Body>
					{#each vars as variable (variable.name)}
						{@const value = revealed[variable.name]}
						<Table.Row>
							<Table.Cell class="py-3 pl-4 font-mono text-xs font-medium"
								>{variable.name}</Table.Cell
							>
							<Table.Cell class="max-w-[22rem] py-3">
								{#if value !== undefined}
									<code
										class="block max-h-24 overflow-auto rounded border border-primary/30 bg-primary/10 px-2 py-1 font-mono text-xs break-all whitespace-pre-wrap"
									>
										{value === '' ? '(empty)' : value}
									</code>
								{:else}
									<span
										class="font-mono text-xs tracking-widest text-muted-foreground select-none"
										aria-label="Masked value"
									>
										{variable.maskedValue}
									</span>
								{/if}
							</Table.Cell>
							<Table.Cell class="py-3 pr-4">
								<div class="flex items-center justify-end gap-0.5">
									{#if value !== undefined}
										<Button
											variant="ghost"
											size="icon"
											aria-label="Copy {variable.name}"
											onclick={() => copy(variable.name)}
										>
											<CopyIcon />
										</Button>
										<Button
											variant="ghost"
											size="icon"
											aria-label="Hide {variable.name}"
											onclick={() => hide(variable.name)}
										>
											<EyeOffIcon />
										</Button>
									{:else}
										<Button
											variant="ghost"
											size="icon"
											aria-label="Reveal {variable.name}"
											onclick={() => {
												revealTarget = variable.name;
												revealOpen = true;
											}}
										>
											<EyeIcon />
										</Button>
									{/if}
									<Button
										variant="ghost"
										size="sm"
										onclick={() => {
											editing = variable.name;
											editOpen = true;
										}}
									>
										Edit
									</Button>
									<Button
										variant="ghost"
										size="icon"
										class="text-destructive hover:text-destructive"
										aria-label="Delete {variable.name}"
										onclick={() => {
											deleteTarget = variable.name;
											deleteOpen = true;
										}}
									>
										<Trash2Icon />
									</Button>
								</div>
							</Table.Cell>
						</Table.Row>
					{/each}
				</Table.Body>
			</Table.Root>
		{/if}
	</Card.Root>
</div>

<EnvVarDialog bind:open={addOpen} existing={names} />
<EnvVarDialog bind:open={editOpen} {editing} existing={names} />
<BulkEnvDialog bind:open={bulkOpen} existing={names} />

<ConfirmDialog
	bind:open={revealOpen}
	title="Reveal {revealTarget}?"
	description="The value will be shown on screen for 30 seconds and this access will be recorded in the activity log."
	confirmLabel="Reveal value"
	onconfirm={reveal}
/>

<ConfirmDialog
	bind:open={deleteOpen}
	destructive
	title="Remove {deleteTarget}?"
	description="The variable is deleted from the app's configuration and the app restarts. Code that depends on it may stop working."
	confirmLabel="Remove variable"
	onconfirm={remove}
/>
