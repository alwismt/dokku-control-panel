<script lang="ts">
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu/index.js';
	import * as Avatar from '$lib/components/ui/avatar/index.js';
	import { initials } from '$lib/helpers/format.ts';
	import { LogOutIcon, SettingsIcon, UserRoundIcon } from '$lib/icons.ts';

	interface Props {
		user: { name: string; email: string };
	}

	let { user }: Props = $props();

	let logoutForm: HTMLFormElement | undefined = $state();
</script>

<form method="POST" action="/logout" bind:this={logoutForm} class="hidden"></form>

<DropdownMenu.Root>
	<DropdownMenu.Trigger>
		{#snippet child({ props })}
			<button
				{...props}
				type="button"
				aria-label="User menu"
				class="rounded-full outline-none focus-visible:ring-2 focus-visible:ring-ring"
			>
				<Avatar.Root class="size-8">
					<Avatar.Fallback class="bg-primary/25 text-xs font-semibold text-primary">
						{initials(user.name || user.email)}
					</Avatar.Fallback>
				</Avatar.Root>
			</button>
		{/snippet}
	</DropdownMenu.Trigger>
	<DropdownMenu.Content align="end" class="w-60">
		<DropdownMenu.Label class="space-y-0.5 py-2">
			<span class="block truncate text-xs font-medium text-foreground">{user.name}</span>
			<span class="block truncate text-[0.6875rem]">{user.email}</span>
		</DropdownMenu.Label>
		<DropdownMenu.Separator />
		<DropdownMenu.Item>
			{#snippet child({ props })}
				<a {...props} href="/users"><UserRoundIcon /> Account &amp; users</a>
			{/snippet}
		</DropdownMenu.Item>
		<DropdownMenu.Item>
			{#snippet child({ props })}
				<a {...props} href="/settings"><SettingsIcon /> Settings</a>
			{/snippet}
		</DropdownMenu.Item>
		<DropdownMenu.Separator />
		<DropdownMenu.Item variant="destructive" onSelect={() => logoutForm?.requestSubmit()}>
			<LogOutIcon /> Sign out
		</DropdownMenu.Item>
	</DropdownMenu.Content>
</DropdownMenu.Root>
