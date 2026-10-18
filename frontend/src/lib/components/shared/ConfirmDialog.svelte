<script lang="ts">
	import type { Snippet } from 'svelte';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { TriangleAlertIcon } from '#lib/icons.ts';

	interface Props {
		open: boolean;
		title: string;
		description?: string;
		confirmLabel?: string;
		cancelLabel?: string;
		destructive?: boolean;
		/** When set the user must type this exact text before confirming. */
		confirmText?: string;
		/** Called on confirm; the dialog stays open (with a spinner) until it settles. */
		onconfirm: () => void | Promise<void>;
		children?: Snippet;
	}

	let {
		open = $bindable(false),
		title,
		description,
		confirmLabel = 'Confirm',
		cancelLabel = 'Cancel',
		destructive = false,
		confirmText,
		onconfirm,
		children
	}: Props = $props();

	let typed = $state('');
	let pending = $state(false);

	const canConfirm = $derived(!pending && (!confirmText || typed === confirmText));

	$effect(() => {
		if (!open) {
			typed = '';
			pending = false;
		}
	});

	async function confirm(event?: Event) {
		event?.preventDefault();
		if (!canConfirm) return;
		pending = true;
		try {
			await onconfirm();
			open = false;
		} finally {
			pending = false;
		}
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-md">
		<form class="grid gap-4" onsubmit={confirm}>
			<Dialog.Header>
				<div class="flex items-start gap-3">
					{#if destructive}
						<span
							class="flex size-9 shrink-0 items-center justify-center rounded-lg bg-destructive/12 text-destructive"
						>
							<TriangleAlertIcon class="size-4" />
						</span>
					{/if}
					<div class="space-y-1">
						<Dialog.Title class="text-sm font-semibold">{title}</Dialog.Title>
						{#if description}
							<Dialog.Description class="text-xs/relaxed text-muted-foreground">
								{description}
							</Dialog.Description>
						{/if}
					</div>
				</div>
			</Dialog.Header>

			{@render children?.()}

			{#if confirmText}
				<div class="grid gap-1.5">
					<Label for="confirm-text" class="text-xs text-muted-foreground">
						Type <code class="rounded bg-muted px-1 py-0.5 font-mono text-foreground"
							>{confirmText}</code
						>
						to confirm
					</Label>
					<Input
						id="confirm-text"
						bind:value={typed}
						autocomplete="off"
						autocapitalize="off"
						spellcheck={false}
						placeholder={confirmText}
					/>
				</div>
			{/if}

			<Dialog.Footer class="gap-2 sm:justify-end">
				<Button type="button" variant="ghost" onclick={() => (open = false)} disabled={pending}>
					{cancelLabel}
				</Button>
				<Button
					type="submit"
					variant={destructive ? 'destructive' : 'default'}
					disabled={!canConfirm}
					class={destructive
						? 'bg-destructive text-white hover:bg-destructive/90 dark:bg-destructive/80'
						: ''}
				>
					{pending ? 'Working…' : confirmLabel}
				</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
