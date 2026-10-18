<script lang="ts">
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { submitAction } from '#lib/helpers/actions.ts';
	import { APP_NAME_MAX, validateAppName } from '#lib/helpers/validation.ts';
	import { PlusIcon } from '#lib/icons.ts';

	interface Props {
		open: boolean;
		plugins: string[];
		/** Plugins already installed on the server; missing ones are installed during provision. */
		installedPlugins?: string[];
		/** Called with the new job id after provision starts. */
		onStarted?: (jobId: string) => void;
	}

	let { open = $bindable(false), plugins, installedPlugins = [], onStarted }: Props = $props();

	let plugin = $state('');
	let name = $state('');
	let touched = $state(false);
	let submitting = $state(false);
	let serverError = $state<string | null>(null);

	const nameError = $derived(validateAppName(name));
	const error = $derived(serverError ?? (touched ? nameError : null));
	const needsPluginInstall = $derived(!!plugin && !installedPlugins.includes(plugin));

	$effect(() => {
		if (open) {
			if (!plugin || !plugins.includes(plugin)) plugin = plugins[0] ?? '';
		} else {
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
		if (!plugin || nameError) return;

		submitting = true;
		const result = await submitAction<{ jobId?: string }>(
			'/services?/startProvision',
			{ plugin, name: name.trim() },
			{ toast: false, refresh: false }
		);
		submitting = false;

		if (!result.ok) {
			serverError = result.message || 'Could not start provisioning.';
			return;
		}

		const jobId = result.data?.jobId;
		if (typeof jobId === 'string' && jobId) {
			open = false;
			onStarted?.(jobId);
			return;
		}
		serverError = 'Provisioning started but no job id was returned.';
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-md">
		<form class="grid gap-4" onsubmit={onSubmit}>
			<Dialog.Header>
				<Dialog.Title class="text-base font-semibold">Create service</Dialog.Title>
				<Dialog.Description class="text-xs/relaxed text-muted-foreground">
					Provisions a new datastore container. Progress and install logs stay visible if you
					reload.
				</Dialog.Description>
			</Dialog.Header>

			<div class="grid gap-1.5">
				<Label for="service-plugin">Type</Label>
				<Select.Root type="single" bind:value={plugin}>
					<Select.Trigger id="service-plugin" class="h-9 w-full" disabled={submitting}>
						{plugin || 'Choose a type'}
					</Select.Trigger>
					<Select.Content>
						{#each plugins as option (option)}
							<Select.Item value={option}>{option}</Select.Item>
						{/each}
					</Select.Content>
				</Select.Root>
				{#if needsPluginInstall}
					<p class="text-[0.6875rem] text-muted-foreground">
						The {plugin} plugin is not installed yet. Creating this service will install it first and
						show live logs.
					</p>
				{/if}
			</div>

			<div class="grid gap-1.5">
				<Label for="service-name">Name</Label>
				<Input
					id="service-name"
					bind:value={name}
					oninput={() => {
						touched = true;
						serverError = null;
					}}
					placeholder="main-db"
					autocomplete="off"
					autocapitalize="off"
					spellcheck={false}
					maxlength={APP_NAME_MAX}
					required
					disabled={submitting}
					aria-invalid={error ? true : undefined}
					class="h-9 font-mono"
				/>
				<p
					class={error
						? 'text-[0.6875rem] text-destructive'
						: 'text-[0.6875rem] text-muted-foreground'}
				>
					{error ?? 'Lowercase letters, numbers and hyphens.'}
				</p>
			</div>

			<Dialog.Footer class="gap-2 sm:justify-end">
				<Button type="button" variant="ghost" disabled={submitting} onclick={() => (open = false)}>
					Cancel
				</Button>
				<Button type="submit" disabled={!plugin || !!nameError || submitting}>
					<PlusIcon />
					{submitting ? 'Starting…' : 'Create service'}
				</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
