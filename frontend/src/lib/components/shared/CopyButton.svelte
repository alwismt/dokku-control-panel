<script lang="ts">
	import { toast } from 'svelte-sonner';
	import { Button } from '$lib/components/ui/button/index.js';
	import { CheckIcon, CopyIcon } from '$lib/icons.ts';

	interface Props {
		value: string;
		label?: string;
		class?: string;
	}

	let { value, label = 'Copy', class: className }: Props = $props();

	let copied = $state(false);

	async function copy() {
		try {
			await navigator.clipboard.writeText(value);
			copied = true;
			setTimeout(() => (copied = false), 1500);
		} catch {
			toast.error('Could not copy to the clipboard');
		}
	}
</script>

<Button variant="ghost" size="icon-sm" class={className} aria-label={label} onclick={copy}>
	{#if copied}<CheckIcon class="text-success" />{:else}<CopyIcon />{/if}
</Button>
