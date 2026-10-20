<script lang="ts">
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Textarea } from '#lib/components/ui/textarea/index.js';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import { toastEnhance } from '#lib/helpers/actions.ts';
	import { validateEnvKey } from '#lib/helpers/validation.ts';
	import { TriangleAlertIcon } from '#lib/icons.ts';

	interface Props {
		open: boolean;
		/** Present when editing an existing variable (its name is fixed, value is never prefilled). */
		editing?: string | null;
		existing?: string[];
	}

	let { open = $bindable(false), editing = null, existing = [] }: Props = $props();

	let key = $state('');
	let value = $state('');
	let restart = $state(true);
	let touched = $state(false);
	let submitting = $state(false);

	const keyError = $derived(editing ? null : validateEnvKey(key));
	const overwriting = $derived(!editing && existing.includes(key));

	$effect(() => {
		if (open) {
			key = editing ?? '';
		} else {
			key = '';
			value = '';
			touched = false;
			restart = true;
			submitting = false;
		}
	});
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-lg">
		<form
			method="POST"
			action="?/set"
			class="grid gap-4"
			use:toastEnhance={{
				onStart: () => (submitting = true),
				onSuccess: () => (open = false),
				onDone: () => (submitting = false)
			}}
		>
			<Dialog.Header>
				<Dialog.Title class="text-base font-semibold">
					{editing ? `Edit ${editing}` : 'Add environment variable'}
				</Dialog.Title>
				<Dialog.Description class="text-xs/relaxed text-muted-foreground">
					{editing
						? 'Enter a new value. The current value is never shown here.'
						: 'Values are stored in the Dokku app config and passed to your processes at runtime.'}
				</Dialog.Description>
			</Dialog.Header>

			<div class="grid gap-1.5">
				<Label for="env-key">Name</Label>
				{#if editing}
					<input type="hidden" name="key" value={editing} />
					<Input id="env-key" value={editing} disabled class="h-9 font-mono" />
				{:else}
					<Input
						id="env-key"
						name="key"
						bind:value={key}
						oninput={() => (touched = true)}
						placeholder="DATABASE_URL"
						autocomplete="off"
						autocapitalize="off"
						spellcheck={false}
						required
						aria-invalid={touched && keyError ? true : undefined}
						class="h-9 font-mono"
					/>
					{#if touched && keyError}
						<p class="text-[0.6875rem] text-destructive">{keyError}</p>
					{:else if overwriting}
						<p class="text-[0.6875rem] text-warning">
							This variable exists and will be overwritten.
						</p>
					{/if}
				{/if}
			</div>

			<div class="grid gap-1.5">
				<Label for="env-value">Value</Label>
				<Textarea
					id="env-value"
					name="value"
					bind:value
					rows={3}
					autocomplete="off"
					spellcheck={false}
					placeholder="secret value"
					class="font-mono"
				/>
			</div>

			<div class="flex items-start gap-2.5 rounded-lg border border-warning/30 bg-warning/10 p-3">
				<TriangleAlertIcon class="mt-0.5 size-3.5 shrink-0 text-warning" />
				<div class="space-y-2 text-xs/relaxed">
					<p class="text-muted-foreground">
						Applying a change normally <strong class="text-foreground">restarts the app</strong> so that
						it picks up the new value.
					</p>
					<div class="flex items-center gap-2">
						<input type="hidden" name="restart" value="off" />
						<Checkbox id="env-restart" name="restart" value="on" bind:checked={restart} />
						<Label for="env-restart" class="text-xs">Restart the app after saving</Label>
					</div>
				</div>
			</div>

			<Dialog.Footer class="gap-2 sm:justify-end">
				<Button type="button" variant="ghost" onclick={() => (open = false)}>Cancel</Button>
				<Button type="submit" disabled={submitting || (!editing && (!key || !!keyError))}>
					{submitting ? 'Saving…' : 'Save variable'}
				</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
