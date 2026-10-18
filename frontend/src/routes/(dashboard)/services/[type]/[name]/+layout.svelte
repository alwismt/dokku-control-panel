<script lang="ts">
	import { withConnection } from '#lib/api/resource.svelte.ts';
	import ResourceLifecycle from '#lib/components/shared/ResourceLifecycle.svelte';

	import { page } from '$app/state';
	import StatusBadge from '#lib/components/shared/StatusBadge.svelte';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import {
		ActivityIcon,
		DatabaseIcon,
		ServerIcon,
		SettingsIcon,
		TerminalIcon,
		BoxesIcon,
		type IconComponent
	} from '#lib/icons.ts';
	import { cn } from '#lib/utils.js';
	import type { LayoutProps } from './$types';

	let { data: routeData, children }: LayoutProps = $props();
	const resource = $derived(routeData.serviceResource);
	const data = $derived({
		...withConnection(routeData),
		...resource.value,
		service: resource.value?.service ?? null,
		host: resource.value?.host ?? null,
		isHost: resource.value?.isHost ?? false,
		loadError: resource.error,
		pluginMissing: false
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
		{ label: 'Settings', segment: 'settings', icon: SettingsIcon }
	];

	const base = $derived(`/services/${data.plugin}/${encodeURIComponent(data.name)}`);
	const service = $derived(data.service);
	const host = $derived(data.host);
	const isHost = $derived(data.isHost);
	const status = $derived(isHost ? host?.status : service?.status);
	const version = $derived(isHost ? host?.version : service?.version);
	const title = $derived(isHost ? `PostgreSQL ${host?.version ?? data.name}` : data.name);

	function isActive(tab: Tab): boolean {
		const path = page.url.pathname.replace(/\/$/, '');
		const href = tab.segment ? `${base}/${tab.segment}` : base;
		return tab.segment ? path === href || path.startsWith(`${href}/`) : path === href;
	}
</script>

<ResourceLifecycle resources={[resource]} />

<svelte:head><title>{title} · Services · Dokku Control Panel</title></svelte:head>

<div class="space-y-6">
	<div class="rounded-xl border bg-card">
		<div class="flex items-start gap-4 p-5">
			<div
				class={cn(
					'flex size-12 shrink-0 items-center justify-center rounded-xl',
					isHost ? 'bg-sky-500/15 text-sky-400' : 'bg-success/15 text-success'
				)}
			>
				{#if isHost}
					<ServerIcon class="size-6" />
				{:else}
					<DatabaseIcon class="size-6" />
				{/if}
			</div>
			<div class="min-w-0 space-y-1.5">
				<div class="flex flex-wrap items-center gap-2.5">
					<h1 class="truncate text-2xl font-semibold tracking-tight">{title}</h1>
					{#if isHost}
						<Badge variant="secondary">Host Installed</Badge>
					{:else}
						<Badge variant="outline">Dokku Managed</Badge>
					{/if}
					{#if status}
						<StatusBadge
							status={status === 'running'
								? 'running'
								: status === 'stopped'
									? 'stopped'
									: 'unknown'}
							label={status}
						/>
					{/if}
				</div>
				<p class="font-mono text-xs text-muted-foreground">
					{#if isHost}
						{host?.serviceName ?? data.name}{version ? ` · ${version}` : ''}
						{#if host?.cluster}
							· cluster {host.cluster}
						{/if}
					{:else}
						{data.plugin}{version ? ` · ${version}` : ''}
					{/if}
				</p>
			</div>
		</div>

		<nav aria-label="Service sections" class="overflow-x-auto border-t px-3">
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
