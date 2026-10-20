<script lang="ts">
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Textarea } from '#lib/components/ui/textarea/index.js';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import { toastEnhance } from '#lib/helpers/actions.ts';
	import { parseEnvText } from '#lib/helpers/validation.ts';
	import { TriangleAlertIcon } from '#lib/icons.ts';

	interface Props {
		open: boolean;
		existing?: string[];
	}

	let { open = $bindable(false), existing = [] }: Props = $props();

	let text = $state('');
	let restart = $state(true);
	let submitting = $state(false);

	const parsed = $derived(parseEnvText(text));
	const count = $derived(Object.keys(parsed.vars).length);
	const overwrites = $derived(Object.keys(parsed.vars).filter((k) => existing.includes(k)));

	$effect(() => {
		if (!open) {
			text = '';
			restart = true;
			submitting = false;
		}
	});
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-xl">
		<form
			method="POST"
			action="?/bulk"
			class="grid gap-4"
			use:toastEnhance={{
				onStart: () => (submitting = true),
				onSuccess: () => (open = false),
				onDone: () => (submitting = false)
			}}
		>
			<Dialog.Header>
				<Dialog.Title class="text-base font-semibold">Bulk add variables</Dialog.Title>
				<Dialog.Description class="text-xs/relaxed text-muted-foreground">
					Paste <code class="font-mono">KEY=value</code> lines, e.g. the contents of a
					<code class="font-mono">.env</code>
					file. Comments (<code class="font-mono">#</code>) and blank lines are ignored.
				</Dialog.Description>
			</Dialog.Header>

			<div class="grid gap-1.5">
				<Label for="env-bulk">Variables</Label>
				<Textarea
					id="env-bulk"
					name="text"
					bind:value={text}
					rows={9}
					autocomplete="off"
					spellcheck={false}
					placeholder="NODE_ENV=production&#10;PORT=5000&#10;API_TOKEN=…"
					class="font-mono"
				/>
				<div class="min-h-4 text-[0.6875rem]">
					{#if parsed.errors.length}
						<ul class="space-y-0.5 text-destructive">
							{#each parsed.errors.slice(0, 4) as error (error)}<li>{error}</li>{/each}
							{#if parsed.errors.length > 4}<li>…and {parsed.errors.length - 4} more</li>{/if}
						</ul>
					{:else if count > 0}
						<span class="text-muted-foreground">
							{count} variable{count === 1 ? '' : 's'} detected.
							{#if overwrites.length}
								<span class="text-warning">Will overwrite: {overwrites.join(', ')}.</span>
							{/if}
						</span>
					{/if}
				</div>
			</div>

			<div class="flex items-start gap-2.5 rounded-lg border border-warning/30 bg-warning/10 p-3">
				<TriangleAlertIcon class="mt-0.5 size-3.5 shrink-0 text-warning" />
				<div class="space-y-2 text-xs/relaxed">
					<p class="text-muted-foreground">
						This <strong class="text-foreground">restarts the app</strong> once so every new value takes
						effect.
					</p>
					<div class="flex items-center gap-2">
						<input type="hidden" name="restart" value="off" />
						<Checkbox id="bulk-restart" name="restart" value="on" bind:checked={restart} />
						<Label for="bulk-restart" class="text-xs">Restart the app after saving</Label>
					</div>
				</div>
			</div>

			<Dialog.Footer class="gap-2 sm:justify-end">
				<Button type="button" variant="ghost" onclick={() => (open = false)}>Cancel</Button>
				<Button type="submit" disabled={submitting || count === 0 || parsed.errors.length > 0}>
					{submitting ? 'Saving…' : `Save ${count || ''} variable${count === 1 ? '' : 's'}`}
				</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
