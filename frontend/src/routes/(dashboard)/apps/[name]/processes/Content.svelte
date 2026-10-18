<script lang="ts">
	import EmptyState from '#lib/components/shared/EmptyState.svelte';
	import StatusBadge from '#lib/components/shared/StatusBadge.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import { submitAction, toastEnhance } from '#lib/helpers/actions.ts';
	import { MinusIcon, PlusIcon, RotateCwIcon, WrenchIcon } from '#lib/icons.ts';
	import type { PageProps } from './$types';
	import type { ResolvedRouteData } from '#lib/api/resource.svelte.ts';

	let { data }: { data: ResolvedRouteData<PageProps['data']> } = $props();

	const MAX = 100;

	const app = $derived(data.app);
	const processes = $derived(app?.processes ?? []);

	// Desired counts, keyed by process type; reset whenever fresh data arrives.
	let desired = $derived(Object.fromEntries(processes.map((p) => [p.type, p.quantity])));
	let applying = $state(false);
	let restarting = $state<string | null>(null);

	const dirty = $derived(
		processes.some((p) => desired[p.type] !== undefined && desired[p.type] !== p.quantity)
	);
	const stopping = $derived(
		processes.filter((p) => p.quantity > 0 && desired[p.type] === 0).map((p) => p.type)
	);

	function step(type: string, delta: number) {
		const next = Math.min(MAX, Math.max(0, (desired[type] ?? 0) + delta));
		desired = { ...desired, [type]: next };
	}

	function set(type: string, raw: string) {
		const n = Number.parseInt(raw, 10);
		desired = { ...desired, [type]: Number.isFinite(n) ? Math.min(MAX, Math.max(0, n)) : 0 };
	}

	async function restart(type?: string) {
		restarting = type ?? '*';
		await submitAction('?/restart', { process: type });
		restarting = null;
	}
</script>

<svelte:head><title>Processes · {data.name} · Dokku Control Panel</title></svelte:head>

{#if app}
	<div class="grid gap-6 xl:grid-cols-3">
		<Card.Root class="gap-0 py-0 xl:col-span-2">
			<Card.Header class="flex flex-row items-center justify-between gap-3 border-b py-4">
				<div>
					<Card.Title class="flex items-center gap-2 text-sm font-semibold">
						<WrenchIcon class="size-4 text-muted-foreground" /> Process scaling
					</Card.Title>
					<Card.Description class="text-xs">Instances per Procfile process type.</Card.Description>
				</div>
				<Button
					variant="outline"
					onclick={() => restart()}
					disabled={restarting !== null || !app.running}
				>
					<RotateCwIcon class={restarting === '*' ? 'animate-spin' : ''} /> Restart all
				</Button>
			</Card.Header>

			{#if processes.length === 0}
				<EmptyState
					bare
					icon={WrenchIcon}
					title="No processes yet"
					description={app.deployed
						? 'Dokku did not report any process types for this app.'
						: 'Process types come from your Procfile. Deploy the app first, then scale it here.'}
				/>
			{:else}
				<form
					method="POST"
					action="?/scale"
					use:toastEnhance={{
						onStart: () => (applying = true),
						onDone: () => (applying = false)
					}}
				>
					<ul class="divide-y">
						{#each processes as process (process.type)}
							{@const value = desired[process.type] ?? process.quantity}
							<li
								class="flex flex-col gap-3 px-4 py-4 sm:flex-row sm:items-center sm:justify-between"
							>
								<div class="flex items-center gap-3">
									<span
										class="flex size-9 items-center justify-center rounded-lg bg-primary/12 font-mono text-xs font-semibold text-primary"
									>
										{process.type.slice(0, 2)}
									</span>
									<div>
										<p class="font-mono text-[0.8125rem] font-semibold">{process.type}</p>
										<p class="text-xs text-muted-foreground">
											Currently {process.quantity}
											{process.quantity === 1 ? 'instance' : 'instances'}
										</p>
									</div>
									<StatusBadge
										status={process.quantity === 0
											? 'stopped'
											: app.running
												? 'running'
												: 'stopped'}
									/>
								</div>

								<div class="flex items-center gap-2">
									<div class="flex items-center">
										<Button
											type="button"
											variant="outline"
											size="icon"
											class="rounded-r-none"
											aria-label="Decrease {process.type}"
											onclick={() => step(process.type, -1)}
											disabled={value <= 0}
										>
											<MinusIcon />
										</Button>
										<Input
											name="scale_{process.type}"
											type="number"
											min={0}
											max={MAX}
											inputmode="numeric"
											{value}
											oninput={(e) => set(process.type, e.currentTarget.value)}
											aria-label="Instances of {process.type}"
											class="h-7 w-16 [appearance:textfield] rounded-none text-center font-mono [&::-webkit-inner-spin-button]:appearance-none"
										/>
										<Button
											type="button"
											variant="outline"
											size="icon"
											class="rounded-l-none"
											aria-label="Increase {process.type}"
											onclick={() => step(process.type, 1)}
											disabled={value >= MAX}
										>
											<PlusIcon />
										</Button>
									</div>
									<Button
										type="button"
										variant="ghost"
										size="icon"
										aria-label="Restart {process.type}"
										onclick={() => restart(process.type)}
										disabled={restarting !== null || !app.running || process.quantity === 0}
									>
										<RotateCwIcon class={restarting === process.type ? 'animate-spin' : ''} />
									</Button>
								</div>
							</li>
						{/each}
					</ul>

					<div
						class="flex flex-col gap-3 border-t px-4 py-4 sm:flex-row sm:items-center sm:justify-between"
					>
						<p class="text-xs text-muted-foreground">
							{#if stopping.length}
								<span class="text-warning"
									>Scaling {stopping.join(', ')} to 0 stops those processes.</span
								>
							{:else}
								Applying a new scale may restart the app.
							{/if}
						</p>
						<div class="flex gap-2">
							<Button
								type="button"
								variant="ghost"
								disabled={!dirty || applying}
								onclick={() =>
									(desired = Object.fromEntries(processes.map((p) => [p.type, p.quantity])))}
							>
								Reset
							</Button>
							<Button type="submit" disabled={!dirty || applying}>
								{applying ? 'Applying…' : 'Apply scale'}
							</Button>
						</div>
					</div>
				</form>
			{/if}
		</Card.Root>

		<Card.Root class="gap-0 self-start py-0">
			<Card.Header class="border-b py-4">
				<Card.Title class="text-sm font-semibold">Process report</Card.Title>
			</Card.Header>
			<Card.Content class="px-4 py-0">
				<dl class="divide-y text-xs">
					<div class="flex items-center justify-between py-3">
						<dt class="text-muted-foreground">Deployed</dt>
						<dd>{app.deployed ? 'Yes' : 'No'}</dd>
					</div>
					<div class="flex items-center justify-between py-3">
						<dt class="text-muted-foreground">Running</dt>
						<dd>{app.running ? 'Yes' : 'No'}</dd>
					</div>
					<div class="flex items-center justify-between py-3">
						<dt class="text-muted-foreground">Running processes</dt>
						<dd class="tabular-nums">{app.report?.processCount ?? '—'}</dd>
					</div>
					<div class="flex items-center justify-between py-3">
						<dt class="text-muted-foreground">Restart policy</dt>
						<dd class="font-mono">{app.report?.restartPolicy ?? '—'}</dd>
					</div>
					<div class="flex items-center justify-between py-3">
						<dt class="text-muted-foreground">Restore on boot</dt>
						<dd>{app.report ? (app.report.restoreOnBoot ? 'Yes' : 'No') : '—'}</dd>
					</div>
				</dl>
				<p class="border-t py-3 text-[0.6875rem] leading-relaxed text-muted-foreground">
					Per-process CPU and memory usage isn't exposed by Dokku's reports, so it isn't shown here.
				</p>
			</Card.Content>
		</Card.Root>
	</div>
{/if}
