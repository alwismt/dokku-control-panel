<script lang="ts">
	import { afterNavigate } from '$app/navigation';
	import * as Sheet from '$lib/components/ui/sheet/index.js';
	import Sidebar from './Sidebar.svelte';

	interface ServerOption {
		id: string;
		name: string;
		host: string | null;
		kind: 'local' | 'ssh';
	}

	interface Props {
		open: boolean;
		server: { connected: boolean; fixtures: boolean; dokkuVersion: string | null };
		activeServer: ServerOption;
		servers: ServerOption[];
		user: { name: string; email: string };
	}

	let { open = $bindable(false), server, activeServer, servers, user }: Props = $props();

	afterNavigate(() => {
		open = false;
	});
</script>

<Sheet.Root bind:open>
	<Sheet.Content side="left" class="w-72 max-w-[85vw] gap-0 p-0 sm:max-w-72" showCloseButton={false}>
		<Sheet.Header class="sr-only">
			<Sheet.Title>Navigation</Sheet.Title>
			<Sheet.Description>Main navigation</Sheet.Description>
		</Sheet.Header>
		<Sidebar
			mobile
			{server}
			{activeServer}
			{servers}
			{user}
			onnavigate={() => (open = false)}
		/>
	</Sheet.Content>
</Sheet.Root>
