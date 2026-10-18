<script lang="ts">
	import { mode, setMode, userPrefersMode } from 'mode-watcher';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { MonitorIcon, MoonIcon, SunIcon } from '#lib/icons.ts';
</script>

<DropdownMenu.Root>
	<DropdownMenu.Trigger>
		{#snippet child({ props })}
			<Button {...props} variant="ghost" size="icon" aria-label="Toggle theme">
				{#if mode.current === 'light'}
					<SunIcon />
				{:else}
					<MoonIcon />
				{/if}
			</Button>
		{/snippet}
	</DropdownMenu.Trigger>
	<DropdownMenu.Content align="end" class="w-36">
		<DropdownMenu.RadioGroup
			value={userPrefersMode.current}
			onValueChange={(value) => setMode(value as 'light' | 'dark' | 'system')}
		>
			<DropdownMenu.RadioItem value="light"><SunIcon /> Light</DropdownMenu.RadioItem>
			<DropdownMenu.RadioItem value="dark"><MoonIcon /> Dark</DropdownMenu.RadioItem>
			<DropdownMenu.RadioItem value="system"><MonitorIcon /> System</DropdownMenu.RadioItem>
		</DropdownMenu.RadioGroup>
	</DropdownMenu.Content>
</DropdownMenu.Root>
