<script lang="ts">
	import { page } from '$app/state';
	import * as Breadcrumb from '#lib/components/ui/breadcrumb/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { ActivityIcon, MenuIcon, SearchIcon } from '#lib/icons.ts';
	import StatusBadge from '#lib/components/shared/StatusBadge.svelte';
	import ThemeToggle from './ThemeToggle.svelte';
	import UserMenu from './UserMenu.svelte';
	import { SEGMENT_LABELS } from './nav.ts';

	interface Props {
		user: { name: string; email: string };
		connected: boolean | null;
		onmenu: () => void;
	}

	let { user, connected, onmenu }: Props = $props();

	let searchInput: HTMLInputElement | null = $state(null);

	interface Crumb {
		label: string;
		href: string | null;
	}

	const crumbs = $derived.by<Crumb[]>(() => {
		const segments = page.url.pathname.split('/').filter(Boolean).map(decodeURIComponent);
		if (segments.length === 0) return [{ label: 'Dashboard', href: null }];
		const out: Crumb[] = [];
		let path = '';
		segments.forEach((segment, index) => {
			path += `/${encodeURIComponent(segment)}`;
			const isLast = index === segments.length - 1;
			// `/services/<type>` has no page of its own.
			const linkable = !isLast && !(segments[0] === 'services' && index === 1);
			out.push({
				label: SEGMENT_LABELS[segment] ?? segment,
				href: linkable ? path : null
			});
		});
		return out;
	});

	function onKeydown(event: KeyboardEvent) {
		if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
			event.preventDefault();
			searchInput?.focus();
			searchInput?.select();
		}
	}
</script>

<svelte:window onkeydown={onKeydown} />

<header
	class="sticky top-0 z-30 flex h-16 shrink-0 items-center gap-3 border-b bg-background/80 px-4 backdrop-blur supports-[backdrop-filter]:bg-background/60 sm:px-6"
>
	<Button
		variant="ghost"
		size="icon"
		class="lg:hidden"
		aria-label="Open navigation"
		onclick={onmenu}
	>
		<MenuIcon />
	</Button>

	<Breadcrumb.Root class="hidden min-w-0 sm:block">
		<Breadcrumb.List class="flex-nowrap">
			{#each crumbs as crumb, index (index)}
				{#if index > 0}<Breadcrumb.Separator />{/if}
				<Breadcrumb.Item class="min-w-0">
					{#if crumb.href}
						<Breadcrumb.Link href={crumb.href} class="truncate">{crumb.label}</Breadcrumb.Link>
					{:else}
						<Breadcrumb.Page class="truncate">{crumb.label}</Breadcrumb.Page>
					{/if}
				</Breadcrumb.Item>
			{/each}
		</Breadcrumb.List>
	</Breadcrumb.Root>

	<div class="ml-auto flex items-center gap-2">
		<form method="GET" action="/apps" role="search" class="relative hidden w-56 md:block lg:w-72">
			<SearchIcon
				class="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground"
			/>
			<Input
				bind:ref={searchInput}
				name="q"
				type="search"
				placeholder="Search applications…"
				aria-label="Search applications"
				autocomplete="off"
				class="h-8 pr-12 pl-8"
			/>
			<kbd
				class="pointer-events-none absolute top-1/2 right-2 -translate-y-1/2 rounded border bg-muted px-1.5 font-mono text-[0.625rem] text-muted-foreground"
			>
				⌘K
			</kbd>
		</form>

		<div class="hidden sm:block">
			<StatusBadge
				status={connected === null ? 'pending' : connected ? 'connected' : 'disconnected'}
				label={connected === null ? 'Checking…' : undefined}
			/>
		</div>

		<Button variant="ghost" size="icon" href="/activity" aria-label="Activity">
			<ActivityIcon />
		</Button>
		<ThemeToggle />
		<UserMenu {user} />
	</div>
</header>
