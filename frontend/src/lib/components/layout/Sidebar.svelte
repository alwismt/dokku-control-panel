<script lang="ts">
	import { page, navigating } from '$app/state';
	import Logo from '#lib/components/shared/Logo.svelte';
	import * as Tooltip from '#lib/components/ui/tooltip/index.js';
	import * as Avatar from '#lib/components/ui/avatar/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { submitAction } from '#lib/helpers/actions.ts';
	import { initials } from '#lib/helpers/format.ts';
	import {
		ChevronDownIcon,
		LogOutIcon,
		PanelLeftCloseIcon,
		PanelLeftOpenIcon,
		PlusIcon,
		ServerIcon
	} from '#lib/icons.ts';
	import { cn } from '#lib/utils.js';
	import { NAV_ITEMS, isActive } from './nav.ts';

	interface ServerOption {
		id: string;
		name: string;
		host: string | null;
		kind: 'local' | 'ssh';
	}

	interface Props {
		collapsed?: boolean;
		/** Mobile drawer variant: never collapsed, no collapse toggle. */
		mobile?: boolean;
		server: {
			connected: boolean | null;
			fixtures: boolean;
			dokkuVersion: string | null;
		};
		activeServer: Omit<ServerOption, 'kind'>;
		servers: ServerOption[];
		user: { name: string; email: string };
		ontoggle?: () => void;
		onnavigate?: () => void;
	}

	let {
		collapsed = false,
		mobile = false,
		server,
		activeServer,
		servers,
		user,
		ontoggle,
		onnavigate
	}: Props = $props();

	const isCollapsed = $derived(collapsed && !mobile);
	const status = $derived(
		server.connected === null
			? 'checking'
			: server.connected
				? server.fixtures
					? 'fixtures'
					: 'connected'
				: 'disconnected'
	);

	async function switchServer(serverId: string) {
		if (serverId === activeServer.id) return;
		await submitAction('/servers?/select', { serverId });
		onnavigate?.();
	}
</script>

<nav
	aria-label="Main"
	class={cn(
		'flex h-full flex-col bg-sidebar text-sidebar-foreground',
		!mobile && 'border-r border-sidebar-border'
	)}
>
	<!-- Brand + collapse toggle -->
	<div
		class={cn(
			'flex h-16 shrink-0 items-center',
			isCollapsed ? 'justify-center px-2' : 'justify-between px-4'
		)}
	>
		<a href="/" aria-label="Dokku Control Panel home" onclick={onnavigate}>
			<Logo compact={isCollapsed} />
		</a>
		{#if !mobile && !isCollapsed}
			<Button variant="ghost" size="icon" aria-label="Collapse sidebar" onclick={ontoggle}>
				<PanelLeftCloseIcon />
			</Button>
		{/if}
	</div>

	<!-- Primary navigation -->
	<ul class="flex flex-1 flex-col gap-1 overflow-y-auto px-2.5 py-2">
		{#each NAV_ITEMS as item (item.href)}
			{@const active = isActive(navigating.to?.url.pathname ?? page.url.pathname, item)}
			{@const Icon = item.icon}
			<li>
				{#if isCollapsed}
					<Tooltip.Root>
						<Tooltip.Trigger>
							{#snippet child({ props })}
								<a
									{...props}
									href={item.href}
									data-sveltekit-preload-code="hover"
									onclick={onnavigate}
									aria-label={item.label}
									aria-current={active ? 'page' : undefined}
									class={cn(
										'flex size-10 items-center justify-center rounded-lg text-muted-foreground transition-colors hover:bg-sidebar-accent hover:text-sidebar-accent-foreground',
										active && 'bg-sidebar-accent text-sidebar-accent-foreground'
									)}
								>
									<Icon class="size-[1.125rem]" />
								</a>
							{/snippet}
						</Tooltip.Trigger>
						<Tooltip.Content side="right">{item.label}</Tooltip.Content>
					</Tooltip.Root>
				{:else}
					<a
						href={item.href}
						onclick={onnavigate}
						aria-current={active ? 'page' : undefined}
						class={cn(
							'group relative flex h-9 items-center gap-3 rounded-lg px-3 text-[0.8125rem] font-medium text-muted-foreground transition-colors hover:bg-sidebar-accent hover:text-sidebar-accent-foreground',
							active && 'bg-sidebar-accent text-sidebar-accent-foreground'
						)}
					>
						{#if active}
							<span class="absolute top-1.5 bottom-1.5 left-0 w-0.5 rounded-full bg-primary"></span>
						{/if}
						<Icon class={cn('size-4 shrink-0', active && 'text-primary')} />
						{item.label}
					</a>
				{/if}
			</li>
		{/each}
	</ul>

	<!-- Footer: connection + user -->
	<div class="shrink-0 space-y-2 border-t border-sidebar-border p-2.5">
		{#if isCollapsed}
			<Tooltip.Root>
				<Tooltip.Trigger>
					{#snippet child({ props })}
						<a
							{...props}
							href="/servers"
							aria-label="Server status: {status}"
							class="flex h-10 items-center justify-center rounded-lg hover:bg-sidebar-accent"
						>
							<span
								class={cn(
									'size-2.5 rounded-full',
									server.connected === null
										? 'animate-pulse bg-muted-foreground'
										: server.connected
											? 'bg-success shadow-[0_0_8px] shadow-success/60'
											: 'bg-destructive'
								)}
							></span>
						</a>
					{/snippet}
				</Tooltip.Trigger>
				<Tooltip.Content side="right">
					{server.connected === null
						? 'Checking connection…'
						: server.connected
							? `Connected · ${activeServer.name}`
							: 'Dokku unreachable'}
				</Tooltip.Content>
			</Tooltip.Root>

			<Button
				variant="ghost"
				size="icon"
				class="mx-auto flex size-10"
				aria-label="Expand sidebar"
				onclick={ontoggle}
			>
				<PanelLeftOpenIcon />
			</Button>
		{:else}
			<DropdownMenu.Root>
				<DropdownMenu.Trigger>
					{#snippet child({ props })}
						<button
							{...props}
							type="button"
							aria-label="Switch server"
							class="flex w-full items-center gap-3 rounded-lg border bg-background/40 px-3 py-2.5 text-left transition-colors hover:bg-sidebar-accent"
						>
							<span
								class={cn(
									'size-2 shrink-0 rounded-full',
									server.connected === null
										? 'animate-pulse bg-muted-foreground'
										: server.connected
											? 'bg-success shadow-[0_0_8px] shadow-success/60'
											: 'bg-destructive'
								)}
							></span>
							<span class="min-w-0 flex-1">
								<span class="block truncate text-xs font-medium">{activeServer.name}</span>
								<span class="block truncate text-[0.6875rem] text-muted-foreground">
									{#if server.connected}
										Dokku {server.dokkuVersion ?? ''}
										{#if activeServer.host}
											· {activeServer.host}
										{/if}
									{:else}
										{server.connected === null ? 'Checking…' : 'Disconnected'}
									{/if}
								</span>
							</span>
							<ChevronDownIcon class="size-3.5 shrink-0 text-muted-foreground" />
						</button>
					{/snippet}
				</DropdownMenu.Trigger>
				<DropdownMenu.Content class="w-64" align="start" side="top">
					<DropdownMenu.Label class="text-xs">Switch server</DropdownMenu.Label>
					<DropdownMenu.RadioGroup
						value={activeServer.id}
						onValueChange={(value) => {
							if (typeof value === 'string') void switchServer(value);
						}}
					>
						{#each servers as option (option.id)}
							<DropdownMenu.RadioItem value={option.id} class="gap-2" closeOnSelect>
								<ServerIcon class="size-3.5 text-muted-foreground" />
								<span class="min-w-0 flex-1 truncate">
									<span class="block truncate text-xs font-medium">{option.name}</span>
									{#if option.host}
										<span class="block truncate text-[0.6875rem] text-muted-foreground"
											>{option.host}</span
										>
									{/if}
								</span>
							</DropdownMenu.RadioItem>
						{/each}
					</DropdownMenu.RadioGroup>
					<DropdownMenu.Separator />
					<DropdownMenu.Item>
						{#snippet child({ props })}
							<a {...props} href="/servers" onclick={onnavigate} class="gap-2">
								<PlusIcon class="size-3.5" /> Manage servers
							</a>
						{/snippet}
					</DropdownMenu.Item>
				</DropdownMenu.Content>
			</DropdownMenu.Root>

			<div class="flex items-center gap-2.5 rounded-lg px-1.5 py-1">
				<Avatar.Root class="size-8">
					<Avatar.Fallback class="bg-primary/20 text-xs font-semibold text-primary">
						{initials(user.name || user.email)}
					</Avatar.Fallback>
				</Avatar.Root>
				<div class="min-w-0 flex-1">
					<p class="truncate text-xs font-medium">{user.name}</p>
					<p class="truncate text-[0.6875rem] text-muted-foreground">{user.email}</p>
				</div>
				<form method="POST" action="/logout">
					<Tooltip.Root>
						<Tooltip.Trigger>
							{#snippet child({ props })}
								<Button {...props} type="submit" variant="ghost" size="icon" aria-label="Sign out">
									<LogOutIcon />
								</Button>
							{/snippet}
						</Tooltip.Trigger>
						<Tooltip.Content>Sign out</Tooltip.Content>
					</Tooltip.Root>
				</form>
			</div>
		{/if}
	</div>
</nav>
