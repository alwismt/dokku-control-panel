<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import UnsupportedNotice from '#lib/components/shared/UnsupportedNotice.svelte';
	import ConfirmDialog from '#lib/components/shared/ConfirmDialog.svelte';
	import StatusBadge from '#lib/components/shared/StatusBadge.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Textarea } from '#lib/components/ui/textarea/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import { submitAction, toastEnhance } from '#lib/helpers/actions.ts';
	import {
		GitBranchIcon,
		GaugeIcon,
		HammerIcon,
		HardDriveIcon,
		NetworkIcon,
		PlayIcon,
		RocketIcon,
		RotateCwIcon,
		SettingsIcon,
		SquareIcon,
		Trash2Icon,
		TriangleAlertIcon,
		WrenchIcon,
		type IconComponent
	} from '#lib/icons.ts';
	import { cn } from '#lib/utils.js';
	import type { PageProps } from './$types';
	import type { ResolvedRouteData } from '#lib/api/resource.svelte.ts';

	let { data }: { data: ResolvedRouteData<PageProps['data']> } = $props();

	interface Section {
		id: string;
		label: string;
		icon: IconComponent;
	}

	const SECTIONS: Section[] = [
		{ id: 'general', label: 'General', icon: SettingsIcon },
		{ id: 'deployment', label: 'Deployment', icon: RocketIcon },
		{ id: 'builder', label: 'Builder', icon: HammerIcon },
		{ id: 'network', label: 'Network', icon: NetworkIcon },
		{ id: 'storage', label: 'Storage', icon: HardDriveIcon },
		{ id: 'limits', label: 'Resource Limits', icon: GaugeIcon },
		{ id: 'maintenance', label: 'Maintenance', icon: WrenchIcon },
		{ id: 'danger', label: 'Danger Zone', icon: TriangleAlertIcon }
	];

	const app = $derived(data.app);
	const name = $derived(data.name);
	const active = $derived(
		SECTIONS.find((s) => s.id === page.url.searchParams.get('section'))?.id ?? 'general'
	);
	const running = $derived(app?.status === 'running');

	let saving = $state(false);
	let busy = $state<string | null>(null);
	let deleteOpen = $state(false);

	async function lifecycle(action: 'restart' | 'start' | 'stop') {
		busy = action;
		await submitAction(`/apps?/${action}`, { name });
		busy = null;
	}

	async function destroy() {
		const outcome = await submitAction<{ jobId?: string }>(
			'/apps?/startDestroy',
			{ name, confirmName: name },
			{ refresh: false }
		);
		if (outcome.ok && outcome.data?.jobId)
			await goto(`/apps?job=${encodeURIComponent(outcome.data.jobId)}`, { invalidateAll: true });
	}
</script>

<svelte:head><title>Settings · {name} · Dokku Control Panel</title></svelte:head>

{#if app}
	<div class="grid gap-6 lg:grid-cols-[14rem_minmax(0,1fr)]">
		<!-- Secondary navigation -->
		<nav aria-label="Settings sections" class="lg:sticky lg:top-24 lg:self-start">
			<ul class="flex gap-1 overflow-x-auto pb-1 lg:flex-col lg:overflow-visible lg:pb-0">
				{#each SECTIONS as section (section.id)}
					{@const Icon = section.icon}
					<li class="shrink-0">
						<a
							href="?section={section.id}"
							data-sveltekit-noscroll
							data-sveltekit-replacestate
							aria-current={active === section.id ? 'page' : undefined}
							class={cn(
								'flex items-center gap-2.5 rounded-lg px-3 py-2 text-[0.8125rem] font-medium whitespace-nowrap text-muted-foreground transition-colors hover:bg-muted hover:text-foreground',
								active === section.id &&
									'bg-primary/12 text-primary hover:bg-primary/12 hover:text-primary',
								section.id === 'danger' &&
									active !== section.id &&
									'text-destructive/80 hover:text-destructive'
							)}
						>
							<Icon class="size-4" />
							{section.label}
						</a>
					</li>
				{/each}
			</ul>
		</nav>

		<div class="min-w-0 space-y-6">
			{#if active === 'general'}
				<Card.Root class="gap-0 py-0">
					<Card.Header class="border-b py-4">
						<Card.Title class="text-sm font-semibold">General</Card.Title>
						<Card.Description class="text-xs">
							Labels and notes are stored by Dokku Control Panel only - they don't change anything
							in Dokku.
						</Card.Description>
					</Card.Header>
					<form
						method="POST"
						action="?/saveMetadata"
						use:toastEnhance={{
							onStart: () => (saving = true),
							onDone: () => (saving = false)
						}}
					>
						<Card.Content class="space-y-5 py-5">
							<div class="grid gap-1.5">
								<Label for="app-name">App name</Label>
								<Input id="app-name" value={name} disabled class="h-9 font-mono" />
								<p class="text-[0.6875rem] text-muted-foreground">
									The Dokku app name can't be changed after creation.
								</p>
							</div>
							<div class="grid gap-1.5">
								<Label for="displayName">Display name</Label>
								<Input
									id="displayName"
									name="displayName"
									value={app.metadata?.displayName ?? ''}
									maxlength={100}
									placeholder={name}
									class="h-9"
								/>
							</div>
							<div class="grid gap-1.5">
								<Label for="description">Description</Label>
								<Textarea
									id="description"
									name="description"
									rows={2}
									maxlength={1000}
									value={app.metadata?.description ?? ''}
									placeholder="What does this app do?"
								/>
							</div>
							<div class="grid gap-1.5">
								<Label for="tags">Tags</Label>
								<Input
									id="tags"
									name="tags"
									value={app.metadata?.tags.join(', ') ?? ''}
									placeholder="production, api"
									class="h-9"
								/>
								<p class="text-[0.6875rem] text-muted-foreground">Comma-separated, up to 20.</p>
							</div>
							<div class="grid gap-1.5">
								<Label for="notes">Notes</Label>
								<Textarea
									id="notes"
									name="notes"
									rows={4}
									maxlength={10000}
									value={app.metadata?.notes ?? ''}
									placeholder="Runbooks, links, reminders…"
								/>
							</div>
						</Card.Content>
						<Card.Footer class="justify-end border-t py-4">
							<Button type="submit" disabled={saving}>{saving ? 'Saving…' : 'Save changes'}</Button>
						</Card.Footer>
					</form>
				</Card.Root>
			{:else if active === 'deployment'}
				<Card.Root class="gap-0 py-0">
					<Card.Header class="border-b py-4">
						<Card.Title class="flex items-center gap-2 text-sm font-semibold">
							<GitBranchIcon class="size-4 text-muted-foreground" /> Deployment
						</Card.Title>
						<Card.Description class="text-xs"
							>Deploy branch, checks and zero-downtime behaviour.</Card.Description
						>
					</Card.Header>
					<Card.Content class="space-y-4 py-5">
						<UnsupportedNotice
							description="Deployment options (deploy branch, checks, wait-to-retire) can't be changed from Dokku Control Panel yet. Deploy by pushing to the app's git remote."
							commands={[`dokku git:set ${name} deploy-branch main`, `dokku checks:report ${name}`]}
						/>
					</Card.Content>
				</Card.Root>
			{:else if active === 'builder'}
				<Card.Root class="gap-0 py-0">
					<Card.Header class="border-b py-4">
						<Card.Title class="flex items-center gap-2 text-sm font-semibold">
							<HammerIcon class="size-4 text-muted-foreground" /> Builder
						</Card.Title>
						<Card.Description class="text-xs"
							>Buildpacks, Dockerfile path and build arguments.</Card.Description
						>
					</Card.Header>
					<Card.Content class="space-y-4 py-5">
						<UnsupportedNotice
							description="Choosing a builder (herokuish, Dockerfile, Cloud Native Buildpacks) isn't supported by the executor yet. Rebuilding from the UI is not available either."
							commands={[
								`dokku builder:set ${name} selected dockerfile`,
								`dokku ps:rebuild ${name}`
							]}
						/>
					</Card.Content>
				</Card.Root>
			{:else if active === 'network'}
				<Card.Root class="gap-0 py-0">
					<Card.Header class="border-b py-4">
						<Card.Title class="flex items-center gap-2 text-sm font-semibold">
							<NetworkIcon class="size-4 text-muted-foreground" /> Network
						</Card.Title>
						<Card.Description class="text-xs"
							>Port mappings, proxy and attached networks.</Card.Description
						>
					</Card.Header>
					<Card.Content class="space-y-4 py-5">
						<div class="rounded-lg border bg-background/50 p-3 text-xs">
							<p class="mb-1.5 text-muted-foreground">Domains</p>
							{#if app.domains.length}
								<ul class="flex flex-wrap gap-1.5">
									{#each app.domains as domain (domain)}
										<li class="rounded border bg-muted px-1.5 py-0.5 font-mono text-[0.6875rem]">
											{domain}
										</li>
									{/each}
								</ul>
							{:else}
								<p>No domains configured.</p>
							{/if}
							<p class="mt-2 text-[0.6875rem] text-muted-foreground">
								Manage hostnames in the <a
									class="text-primary hover:underline"
									href="/apps/{encodeURIComponent(name)}/domains">Domains</a
								> tab.
							</p>
						</div>
						<UnsupportedNotice
							description="Port mappings, proxy type and Docker networks can't be edited from Dokku Control Panel yet."
							commands={[`dokku ports:report ${name}`, `dokku ports:set ${name} http:80:5000`]}
						/>
					</Card.Content>
				</Card.Root>
			{:else if active === 'storage'}
				<Card.Root class="gap-0 py-0">
					<Card.Header class="border-b py-4">
						<Card.Title class="flex items-center gap-2 text-sm font-semibold">
							<HardDriveIcon class="size-4 text-muted-foreground" /> Storage
						</Card.Title>
						<Card.Description class="text-xs">Persistent volume mounts.</Card.Description>
					</Card.Header>
					<Card.Content class="space-y-4 py-5">
						<UnsupportedNotice
							description="Persistent storage mounts aren't exposed by the executor yet."
							commands={[
								`dokku storage:ensure-directory ${name}`,
								`dokku storage:mount ${name} /var/lib/dokku/data/storage/${name}:/app/storage`
							]}
						/>
					</Card.Content>
				</Card.Root>
			{:else if active === 'limits'}
				<Card.Root class="gap-0 py-0">
					<Card.Header class="border-b py-4">
						<Card.Title class="flex items-center gap-2 text-sm font-semibold">
							<GaugeIcon class="size-4 text-muted-foreground" /> Resource limits
						</Card.Title>
						<Card.Description class="text-xs"
							>CPU and memory constraints per process type.</Card.Description
						>
					</Card.Header>
					<Card.Content class="space-y-4 py-5">
						<UnsupportedNotice
							description="CPU and memory limits can't be changed from Dokku Control Panel yet."
							commands={[
								`dokku resource:limit ${name} --memory 512m --cpu 1`,
								`dokku resource:report ${name}`
							]}
						/>
					</Card.Content>
				</Card.Root>
			{:else if active === 'maintenance'}
				<Card.Root class="gap-0 py-0">
					<Card.Header class="border-b py-4">
						<Card.Title class="flex items-center gap-2 text-sm font-semibold">
							<WrenchIcon class="size-4 text-muted-foreground" /> Maintenance
						</Card.Title>
						<Card.Description class="text-xs">Control the app's lifecycle.</Card.Description>
					</Card.Header>
					<Card.Content class="divide-y py-0">
						<div class="flex flex-col gap-3 py-5 sm:flex-row sm:items-center sm:justify-between">
							<div>
								<p class="text-[0.8125rem] font-medium">Restart</p>
								<p class="text-xs text-muted-foreground">
									Restart every process with the current configuration.
								</p>
							</div>
							<Button
								variant="outline"
								onclick={() => lifecycle('restart')}
								disabled={busy !== null || !running}
							>
								<RotateCwIcon class={busy === 'restart' ? 'animate-spin' : ''} /> Restart app
							</Button>
						</div>
						<div class="flex flex-col gap-3 py-5 sm:flex-row sm:items-center sm:justify-between">
							<div>
								<p class="flex items-center gap-2 text-[0.8125rem] font-medium">
									{running ? 'Stop' : 'Start'}
									<StatusBadge status={app.status} />
								</p>
								<p class="text-xs text-muted-foreground">
									{running
										? 'Stops all containers. The app becomes unavailable.'
										: "Starts the app's containers."}
								</p>
							</div>
							{#if running}
								<Button
									variant="outline"
									onclick={() => lifecycle('stop')}
									disabled={busy !== null}
								>
									<SquareIcon /> Stop app
								</Button>
							{:else}
								<Button
									onclick={() => lifecycle('start')}
									disabled={busy !== null || app.status === 'not-deployed'}
								>
									<PlayIcon /> Start app
								</Button>
							{/if}
						</div>
						<div class="py-5">
							<UnsupportedNotice
								title="Maintenance mode isn't available"
								description="Serving a maintenance page requires the dokku-maintenance plugin, which Dokku Control Panel doesn't manage yet."
								commands={[`dokku maintenance:on ${name}`]}
							/>
						</div>
					</Card.Content>
				</Card.Root>
			{:else if active === 'danger'}
				<Card.Root class="gap-0 border-destructive/30 py-0">
					<Card.Header class="border-b border-destructive/20 py-4">
						<Card.Title class="flex items-center gap-2 text-sm font-semibold text-destructive">
							<TriangleAlertIcon class="size-4" /> Danger zone
						</Card.Title>
					</Card.Header>
					<Card.Content
						class="flex flex-col gap-4 py-5 sm:flex-row sm:items-center sm:justify-between"
					>
						<div>
							<p class="text-[0.8125rem] font-medium">Delete this application</p>
							<p class="max-w-lg text-xs/relaxed text-muted-foreground">
								Destroys <span class="font-mono text-foreground">{name}</span>, its containers,
								configuration, domains and certificates. Linked datastores are kept. This cannot be
								undone.
							</p>
						</div>
						<Button
							variant="destructive"
							class="bg-destructive text-white hover:bg-destructive/90 dark:bg-destructive/80"
							onclick={() => (deleteOpen = true)}
						>
							<Trash2Icon /> Delete application
						</Button>
					</Card.Content>
				</Card.Root>
			{/if}
		</div>
	</div>
{/if}

<ConfirmDialog
	bind:open={deleteOpen}
	destructive
	title="Delete {name}?"
	description="This permanently destroys the application and its configuration."
	confirmLabel="Delete application"
	confirmText={name}
	onconfirm={destroy}
/>
