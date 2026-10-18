<script lang="ts">
	import { withConnection } from '#lib/api/resource.svelte.ts';
	import ResourceLifecycle from '#lib/components/shared/ResourceLifecycle.svelte';

	import { page } from '$app/state';
	import StatusBadge from '#lib/components/shared/StatusBadge.svelte';
	import AppActionsMenu from '#lib/components/applications/AppActionsMenu.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { submitAction } from '#lib/helpers/actions.ts';
	import {
		ActivityIcon,
		BoxesIcon,
		ExternalLinkIcon,
		GlobeIcon,
		LockIcon,
		PlayIcon,
		RotateCwIcon,
		SettingsIcon,
		SquareIcon,
		TerminalIcon,
		VariableIcon,
		WrenchIcon,
		type IconComponent
	} from '#lib/icons.ts';
	import { cn } from '#lib/utils.js';
	import type { LayoutProps } from './$types';

	let { data: routeData, children }: LayoutProps = $props();
	const resource = $derived(routeData.appResource);
	const data = $derived({
		...withConnection(routeData),
		...resource.value,
		app: resource.value?.app ?? null,
		loadError: resource.error,
		loadDisconnected: !!resource.error
	});

	interface Tab {
		label: string;
		segment: string;
		icon: IconComponent;
	}

	const TABS: Tab[] = [
		{ label: 'Overview', segment: '', icon: BoxesIcon },
		{ label: 'Activity', segment: 'activity', icon: ActivityIcon },
		{ label: 'Logs', segment: 'logs', icon: TerminalIcon },
		{ label: 'Environment', segment: 'environment', icon: VariableIcon },
		{ label: 'Domains', segment: 'domains', icon: GlobeIcon },
		{ label: 'TLS', segment: 'tls', icon: LockIcon },
		{ label: 'Processes', segment: 'processes', icon: WrenchIcon },
		{ label: 'Settings', segment: 'settings', icon: SettingsIcon }
	];

	const base = $derived(`/apps/${encodeURIComponent(data.name)}`);
	const app = $derived(data.app);
	const title = $derived(app?.metadata?.displayName || data.name);
	const primaryDomain = $derived(app?.domains[0] ?? null);
	const openUrl = $derived(
		primaryDomain ? `${app?.sslEnabled ? 'https' : 'http'}://${primaryDomain}` : null
	);
	const running = $derived(app?.status === 'running');
	const subtitle = $derived(
		app?.processes.length
			? app.processes.map((p) => `${p.type}×${p.quantity}`).join(' · ')
			: app?.deployed
				? 'Deployed'
				: 'Not deployed yet'
	);

	function isActive(tab: Tab): boolean {
		const path = page.url.pathname.replace(/\/$/, '');
		const href = tab.segment ? `${base}/${tab.segment}` : base;
		return tab.segment ? path === href || path.startsWith(`${href}/`) : path === href;
	}

	let busy = $state<string | null>(null);
	async function run(action: 'restart' | 'start' | 'stop') {
		busy = action;
		await submitAction(`/apps?/${action}`, { name: data.name });
		busy = null;
	}
</script>

<ResourceLifecycle resources={[resource]} />

<svelte:head><title>{data.name} · Dokku Control Panel</title></svelte:head>

<div class="space-y-6">
	<!-- Header -->
	<div class="rounded-xl border bg-card">
		<div class="flex flex-col gap-4 p-5 sm:flex-row sm:items-start sm:justify-between">
			<div class="flex min-w-0 items-start gap-4">
				<div
					class="flex size-12 shrink-0 items-center justify-center rounded-xl bg-primary/15 text-primary"
				>
					<BoxesIcon class="size-6" />
				</div>
				<div class="min-w-0 space-y-1.5">
					<div class="flex flex-wrap items-center gap-2.5">
						<h1 class="truncate text-2xl font-semibold tracking-tight">{title}</h1>
						{#if app}<StatusBadge status={app.status} />{/if}
					</div>
					<div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
						{#if title !== data.name}
							<span class="font-mono">{data.name}</span>
						{/if}
						{#if app}
							<span class="font-mono">{subtitle}</span>
							{#if primaryDomain}
								<a
									href={openUrl}
									target="_blank"
									rel="noopener noreferrer"
									class="inline-flex items-center gap-1 text-primary hover:underline"
								>
									<GlobeIcon class="size-3" />{primaryDomain}
									{#if app.domains.length > 1}
										<span class="text-muted-foreground">+{app.domains.length - 1}</span>
									{/if}
								</a>
							{:else}
								<span class="inline-flex items-center gap-1"
									><GlobeIcon class="size-3" /> No domain</span
								>
							{/if}
							{#if app.sslEnabled}
								<span class="inline-flex items-center gap-1 text-success"
									><LockIcon class="size-3" /> TLS</span
								>
							{/if}
						{/if}
					</div>
				</div>
			</div>

			{#if app}
				<div class="flex shrink-0 flex-wrap items-center gap-2">
					<Button
						variant="outline"
						size="lg"
						href={openUrl ?? undefined}
						disabled={!openUrl}
						target="_blank"
						rel="noopener noreferrer"
					>
						<ExternalLinkIcon /> Open app
					</Button>
					<Button
						variant="outline"
						size="lg"
						onclick={() => run('restart')}
						disabled={busy !== null || !running}
					>
						<RotateCwIcon class={busy === 'restart' ? 'animate-spin' : ''} /> Restart
					</Button>
					{#if running}
						<Button
							variant="outline"
							size="lg"
							onclick={() => run('stop')}
							disabled={busy !== null}
						>
							<SquareIcon /> Stop
						</Button>
					{:else}
						<Button
							size="lg"
							onclick={() => run('start')}
							disabled={busy !== null || app.status === 'not-deployed'}
						>
							<PlayIcon /> Start
						</Button>
					{/if}
					<AppActionsMenu {app} afterDelete="/apps" />
				</div>
			{/if}
		</div>

		<!-- Tab navigation -->
		<nav aria-label="Application sections" class="overflow-x-auto border-t px-3">
			<ul class="flex min-w-max gap-1">
				{#each TABS as tab (tab.segment)}
					{@const active = isActive(tab)}
					{@const Icon = tab.icon}
					<li>
						<a
							href={tab.segment ? `${base}/${tab.segment}` : base}
							aria-current={active ? 'page' : undefined}
							class={cn(
								'relative flex items-center gap-2 px-3 py-3 text-[0.8125rem] font-medium text-muted-foreground transition-colors hover:text-foreground',
								active && 'text-foreground'
							)}
						>
							<Icon class={cn('size-3.5', active && 'text-primary')} />
							{tab.label}
							{#if active}
								<span class="absolute inset-x-2 bottom-0 h-0.5 rounded-full bg-primary"></span>
							{/if}
						</a>
					</li>
				{/each}
			</ul>
		</nav>
	</div>

	{@render children()}
</div>
