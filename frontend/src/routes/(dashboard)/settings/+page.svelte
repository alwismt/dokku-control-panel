<script lang="ts">
	import { withConnection } from '#lib/api/resource.svelte.ts';
	import { mode, setMode, userPrefersMode } from 'mode-watcher';
	import { toast } from 'svelte-sonner';
	import PageHeader from '#lib/components/shared/PageHeader.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import { preferences } from '#lib/stores/preferences.svelte.ts';
	import { LockIcon, MonitorIcon, MoonIcon, SunIcon, type IconComponent } from '#lib/icons.ts';
	import { cn } from '#lib/utils.js';
	import type { PageProps } from './$types';

	let { data: routeData }: PageProps = $props();
	const data = $derived(withConnection(routeData));

	const THEMES: { id: 'light' | 'dark' | 'system'; label: string; icon: IconComponent }[] = [
		{ id: 'light', label: 'Light', icon: SunIcon },
		{ id: 'dark', label: 'Dark', icon: MoonIcon },
		{ id: 'system', label: 'System', icon: MonitorIcon }
	];
	const LOG_LINES = ['100', '200', '500', '1000'];

	function save() {
		preferences.save();
	}

	function reset() {
		preferences.reset();
		setMode('dark');
		toast.success('Preferences reset to defaults');
	}
</script>

<svelte:head><title>Settings · Dokku Control Panel</title></svelte:head>

<PageHeader
	title="Settings"
	description="Preferences for this browser. They are stored locally and never sent to the server."
>
	{#snippet actions()}
		<Button variant="outline" size="lg" onclick={reset}>Reset to defaults</Button>
	{/snippet}
</PageHeader>

<div class="grid gap-6 xl:grid-cols-2">
	<Card.Root class="gap-0 py-0">
		<Card.Header class="border-b py-4">
			<Card.Title class="text-sm font-semibold">Appearance</Card.Title>
			<Card.Description class="text-xs"
				>Dark is the default. Choose what suits your environment.</Card.Description
			>
		</Card.Header>
		<Card.Content class="py-5">
			<div role="radiogroup" aria-label="Theme" class="grid grid-cols-3 gap-3">
				{#each THEMES as theme (theme.id)}
					{@const Icon = theme.icon}
					{@const selected = userPrefersMode.current === theme.id}
					<button
						type="button"
						role="radio"
						aria-checked={selected}
						onclick={() => setMode(theme.id)}
						class={cn(
							'flex flex-col items-center gap-2 rounded-xl border p-4 text-xs font-medium transition-colors hover:border-primary/50',
							selected ? 'border-primary bg-primary/10 text-primary' : 'text-muted-foreground'
						)}
					>
						<Icon class="size-5" />
						{theme.label}
					</button>
				{/each}
			</div>
			<p class="mt-3 text-[0.6875rem] text-muted-foreground">
				Currently displaying the {mode.current ?? 'dark'} theme.
			</p>
		</Card.Content>
	</Card.Root>

	<Card.Root class="gap-0 py-0">
		<Card.Header class="border-b py-4">
			<Card.Title class="text-sm font-semibold">Interface</Card.Title>
		</Card.Header>
		<Card.Content class="divide-y py-0">
			<div class="flex items-center justify-between gap-4 py-4">
				<div>
					<Label for="pref-sidebar" class="text-[0.8125rem]">Collapse sidebar</Label>
					<p class="text-xs text-muted-foreground">Show icons only in the navigation sidebar.</p>
				</div>
				<Switch
					id="pref-sidebar"
					bind:checked={preferences.sidebarCollapsed}
					onCheckedChange={save}
				/>
			</div>
			<div class="flex items-center justify-between gap-4 py-4">
				<div>
					<Label for="pref-compact" class="text-[0.8125rem]">Compact tables</Label>
					<p class="text-xs text-muted-foreground">Tighter row spacing in table views.</p>
				</div>
				<Switch id="pref-compact" bind:checked={preferences.compactTables} onCheckedChange={save} />
			</div>
			<div class="flex items-center justify-between gap-4 py-4">
				<div>
					<Label class="text-[0.8125rem]">Default applications view</Label>
					<p class="text-xs text-muted-foreground">How the applications list is displayed.</p>
				</div>
				<Select.Root
					type="single"
					value={preferences.appsView}
					onValueChange={(value) => {
						preferences.appsView = value === 'table' ? 'table' : 'cards';
						save();
					}}
				>
					<Select.Trigger size="sm" class="w-28" aria-label="Default applications view">
						{preferences.appsView === 'table' ? 'Table' : 'Cards'}
					</Select.Trigger>
					<Select.Content>
						<Select.Item value="cards">Cards</Select.Item>
						<Select.Item value="table">Table</Select.Item>
					</Select.Content>
				</Select.Root>
			</div>
			<div class="flex items-center justify-between gap-4 py-4">
				<div>
					<Label for="pref-refresh" class="text-[0.8125rem]">Auto-refresh dashboard</Label>
					<p class="text-xs text-muted-foreground">
						Reload dashboard data every 15 seconds while visible.
					</p>
				</div>
				<Switch
					id="pref-refresh"
					bind:checked={preferences.dashboardAutoRefresh}
					onCheckedChange={save}
				/>
			</div>
		</Card.Content>
	</Card.Root>

	<Card.Root class="gap-0 py-0">
		<Card.Header class="border-b py-4">
			<Card.Title class="text-sm font-semibold">Logs</Card.Title>
		</Card.Header>
		<Card.Content class="divide-y py-0">
			<div class="flex items-center justify-between gap-4 py-4">
				<div>
					<Label class="text-[0.8125rem]">Initial lines</Label>
					<p class="text-xs text-muted-foreground">
						Backlog fetched when opening an app's log stream.
					</p>
				</div>
				<Select.Root
					type="single"
					value={String(preferences.logLines)}
					onValueChange={(value) => {
						preferences.logLines = Number(value);
						save();
					}}
				>
					<Select.Trigger size="sm" class="w-28" aria-label="Initial log lines">
						{preferences.logLines} lines
					</Select.Trigger>
					<Select.Content>
						{#each LOG_LINES as option (option)}
							<Select.Item value={option}>{option} lines</Select.Item>
						{/each}
					</Select.Content>
				</Select.Root>
			</div>
			<div class="flex items-center justify-between gap-4 py-4">
				<div>
					<Label for="pref-autoscroll" class="text-[0.8125rem]">Autoscroll logs</Label>
					<p class="text-xs text-muted-foreground">Follow the newest line as logs stream in.</p>
				</div>
				<Switch
					id="pref-autoscroll"
					bind:checked={preferences.logAutoscroll}
					onCheckedChange={save}
				/>
			</div>
		</Card.Content>
	</Card.Root>

	<Card.Root class="gap-0 py-0">
		<Card.Header class="border-b py-4">
			<Card.Title class="flex items-center gap-2 text-sm font-semibold">
				<LockIcon class="size-4 text-muted-foreground" /> About &amp; security
			</Card.Title>
		</Card.Header>
		<Card.Content class="px-4 py-0">
			<dl class="divide-y text-xs">
				<div class="flex items-center justify-between py-3">
					<dt class="text-muted-foreground">Dokku</dt>
					<dd class="font-mono">
						{data.server.connected === null
							? 'Checking…'
							: (data.server.dokkuVersion ?? 'unreachable')}
					</dd>
				</div>
				<div class="flex items-center justify-between py-3">
					<dt class="text-muted-foreground">Signed in as</dt>
					<dd>{data.user.email}</dd>
				</div>
				<div class="flex items-center justify-between py-3">
					<dt class="text-muted-foreground">Session lifetime</dt>
					<dd>12 hours</dd>
				</div>
				<div class="flex items-center justify-between py-3">
					<dt class="text-muted-foreground">Sign-in rate limiting</dt>
					<dd>Enabled</dd>
				</div>
				<div class="flex items-center justify-between py-3">
					<dt class="text-muted-foreground">Secrets in logs &amp; activity</dt>
					<dd>Always redacted</dd>
				</div>
			</dl>
		</Card.Content>
	</Card.Root>
</div>
