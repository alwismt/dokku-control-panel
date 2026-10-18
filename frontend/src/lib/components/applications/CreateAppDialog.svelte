<script lang="ts">
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { submitAction } from '#lib/helpers/actions.ts';
	import { APP_NAME_MAX, validateAppName } from '#lib/helpers/validation.ts';
	import { PlusIcon } from '#lib/icons.ts';

	interface Props {
		open: boolean;
		/** Names that already exist, for instant feedback. */
		existing?: string[];
		onStarted?: (jobId: string) => void;
	}

	let { open = $bindable(false), existing = [], onStarted }: Props = $props();

	let name = $state('');
	let touched = $state(false);
	let submitting = $state(false);
	let serverError = $state<string | null>(null);

	const clientError = $derived(validateAppName(name));
	const duplicate = $derived(existing.includes(name));
	const error = $derived(
		serverError ??
			(touched
				? (clientError ?? (duplicate ? 'An app with this name already exists.' : null))
				: null)
	);
	const valid = $derived(!clientError && !duplicate);

	$effect(() => {
		if (!open) {
			name = '';
			touched = false;
			serverError = null;
			submitting = false;
		}
	});

	async function onSubmit(event: Event) {
		event.preventDefault();
		touched = true;
		serverError = null;
		if (!valid) return;

		submitting = true;
		const result = await submitAction<{ jobId?: string }>(
			'/apps?/startCreate',
			{ name: name.trim() },
			{ toast: false, refresh: false }
		);
		submitting = false;

		if (!result.ok) {
			serverError = result.message || 'Could not create the app.';
			return;
		}

		const jobId = result.data?.jobId;
		if (typeof jobId === 'string' && jobId) {
			open = false;
			onStarted?.(jobId);
			return;
		}
		serverError = 'Creation started but no job id was returned.';
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-md">
		<form class="grid gap-4" onsubmit={onSubmit}>
			<Dialog.Header>
				<Dialog.Title class="text-base font-semibold">Create application</Dialog.Title>
				<Dialog.Description class="text-xs/relaxed text-muted-foreground">
					Creates an empty Dokku app. Progress stays visible if you reload. Deploy afterwards with
					<code class="font-mono">git push</code>.
				</Dialog.Description>
			</Dialog.Header>

			<div class="grid gap-1.5">
				<Label for="create-app-name">Application name</Label>
				<Input
					id="create-app-name"
					bind:value={name}
					oninput={() => {
						touched = true;
						serverError = null;
					}}
					placeholder="my-awesome-app"
					autocomplete="off"
					autocapitalize="off"
					spellcheck={false}
					maxlength={APP_NAME_MAX}
					required
					disabled={submitting}
					aria-invalid={error ? true : undefined}
					aria-describedby="create-app-name-help"
					class="h-9 font-mono"
				/>
				<p
					id="create-app-name-help"
					class={error
						? 'text-[0.6875rem] text-destructive'
						: 'text-[0.6875rem] text-muted-foreground'}
				>
					{error ?? 'Lowercase letters, numbers and hyphens. This becomes the default hostname.'}
				</p>
			</div>

			<Dialog.Footer class="gap-2 sm:justify-end">
				<Button type="button" variant="ghost" disabled={submitting} onclick={() => (open = false)}>
					Cancel
				</Button>
				<Button type="submit" disabled={!valid || submitting}>
					<PlusIcon />
					{submitting ? 'Starting…' : 'Create application'}
				</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
