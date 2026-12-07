<script lang="ts">
	import { onMount } from 'svelte';
	import { page, navigating } from '$app/state';
	import { replaceState, goto } from '$app/navigation';
	import { toast } from 'svelte-sonner';
	import Sidebar from '#lib/components/layout/Sidebar.svelte';
	import Topbar from '#lib/components/layout/Topbar.svelte';
	import MobileNav from '#lib/components/layout/MobileNav.svelte';
	import ConnectionBanner from '#lib/components/shared/ConnectionBanner.svelte';
	import { preferences } from '#lib/stores/preferences.svelte.ts';
	import { cn } from '#lib/utils.js';
	import ResourceLifecycle from '#lib/components/shared/ResourceLifecycle.svelte';
	import { withConnection } from '#lib/api/resource.svelte.ts';
	import type { LayoutProps } from './$types';

	let { data: routeData, children }: LayoutProps = $props();

	const data = $derived(withConnection(routeData));
	let mobileOpen = $state(false);

	onMount(() => preferences.load());
	onMount(() => {
		const login = () => {
			void goto('/login?redirectTo=' + encodeURIComponent(page.url.pathname + page.url.search));
		};
		window.addEventListener('panel:auth-required', login);
		return () => window.removeEventListener('panel:auth-required', login);
	});

	function toggleSidebar() {
		preferences.sidebarCollapsed = !preferences.sidebarCollapsed;
		preferences.save();
	}

	// One-shot toasts passed through the URL by redirecting form actions (`?toast=Saved`).
	$effect(() => {
		const message = page.url.searchParams.get('toast');
		if (!message) return;
		const type = page.url.searchParams.get('toastType');
		if (type === 'error') toast.error(message);
		else if (type === 'info') toast.info(message);
		else toast.success(message);

		const cleaned = new URL(page.url.href);
		cleaned.searchParams.delete('toast');
		cleaned.searchParams.delete('toastType');
		replaceState(cleaned, page.state);
	});

	const sidebarServer = $derived({
		connected: data.server.connected,
		fixtures: data.server.fixtures,
		dokkuVersion: data.server.dokkuVersion
	});
	const activeServer = $derived(data.activeServer);
	const servers = $derived(data.servers);
</script>

<a
	href="#main"
	class="sr-only z-50 rounded-md bg-primary px-3 py-2 text-xs text-primary-foreground focus:not-sr-only focus:fixed focus:top-3 focus:left-3"
>
	Skip to content
</a>

<ResourceLifecycle resources={[routeData.connection]} showProgress={false} />
{#if navigating.to}<div
		role="progressbar"
		aria-label="Opening page"
		class="fixed inset-x-0 top-0 z-50 h-0.5 animate-pulse bg-primary"
	></div>{/if}
<div class="min-h-dvh">
	<!-- Desktop sidebar -->
	<aside
		class={cn(
			'fixed inset-y-0 left-0 z-40 hidden transition-[width] duration-200 lg:block',
			preferences.sidebarCollapsed ? 'w-[4.5rem]' : 'w-64'
		)}
	>
		<Sidebar
			collapsed={preferences.sidebarCollapsed}
			server={sidebarServer}
			{activeServer}
			{servers}
			user={data.user}
			ontoggle={toggleSidebar}
		/>
	</aside>

	<MobileNav
		bind:open={mobileOpen}
		server={sidebarServer}
		{activeServer}
		{servers}
		user={data.user}
	/>

	<div
		class={cn(
			'flex min-h-dvh flex-col transition-[padding] duration-200',
			preferences.sidebarCollapsed ? 'lg:pl-[4.5rem]' : 'lg:pl-64'
		)}
	>
		<Topbar user={data.user} connected={data.server.connected} onmenu={() => (mobileOpen = true)} />

		<main id="main" class="mx-auto w-full max-w-[90rem] flex-1 space-y-6 p-4 sm:p-6 lg:p-8">
			{#if data.server.connected === false}
				<ConnectionBanner kind="disconnected" message={data.server.error ?? undefined} />
			{:else if data.server.fixtures}
				<ConnectionBanner kind="fixtures" retry={false} />
			{/if}

			{@render children()}
		</main>
	</div>
</div>
