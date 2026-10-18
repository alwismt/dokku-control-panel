<script lang="ts">
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Textarea } from '#lib/components/ui/textarea/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import { toastEnhance } from '#lib/helpers/actions.ts';
	import { CircleCheckIcon, FolderOpenIcon, KeyRoundIcon, PlusIcon, XIcon } from '#lib/icons.ts';

	interface Props {
		open: boolean;
	}

	let { open = $bindable(false) }: Props = $props();

	const MAX_KEY_BYTES = 64 * 1024;
	const PEM_RE = /BEGIN [\w ]*PRIVATE KEY/;

	let name = $state('');
	let host = $state('');
	let port = $state('22');
	let username = $state('dokku');
	let authType = $state<'password' | 'privateKey'>('password');
	let secret = $state('');
	let dokkuBin = $state('/usr/bin/dokku');
	let submitting = $state(false);
	let serverError = $state<string | null>(null);
	let keyFileName = $state<string | null>(null);
	let keyError = $state<string | null>(null);
	let showPaste = $state(false);
	let fileInput: HTMLInputElement | undefined = $state();

	const authLabel = $derived(authType === 'password' ? 'Password' : 'Private key');
	const valid = $derived(
		name.trim().length > 0 &&
			host.trim().length > 0 &&
			username.trim().length > 0 &&
			secret.trim().length > 0 &&
			Number(port) >= 1 &&
			Number(port) <= 65535
	);

	function clearKey() {
		secret = '';
		keyFileName = null;
		keyError = null;
		showPaste = false;
		if (fileInput) fileInput.value = '';
	}

	function applyKeyText(text: string, fileName: string | null) {
		const trimmed = text.trim();
		if (!trimmed) {
			keyError = 'The file is empty.';
			return;
		}
		if (trimmed.length > MAX_KEY_BYTES) {
			keyError = 'Private key file is too large (max 64 KiB).';
			return;
		}
		if (!PEM_RE.test(trimmed)) {
			keyError = 'File does not look like a PEM private key.';
			return;
		}
		secret = trimmed;
		keyFileName = fileName;
		keyError = null;
		showPaste = false;
	}

	function onKeyFileChange(event: Event) {
		const input = event.currentTarget as HTMLInputElement;
		const file = input.files?.[0];
		if (!file) return;
		if (file.size > MAX_KEY_BYTES) {
			keyError = 'Private key file is too large (max 64 KiB).';
			input.value = '';
			return;
		}
		const reader = new FileReader();
		reader.onload = () => {
			const text = typeof reader.result === 'string' ? reader.result : '';
			applyKeyText(text, file.name);
		};
		reader.onerror = () => {
			keyError = 'Could not read the key file.';
			input.value = '';
		};
		reader.readAsText(file);
	}

	$effect(() => {
		if (!open) {
			name = '';
			host = '';
			port = '22';
			username = 'dokku';
			authType = 'password';
			secret = '';
			dokkuBin = '/usr/bin/dokku';
			submitting = false;
			serverError = null;
			keyFileName = null;
			keyError = null;
			showPaste = false;
			if (fileInput) fileInput.value = '';
		}
	});
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-lg">
		<form
			method="POST"
			action="/servers?/create"
			class="grid gap-4"
			use:toastEnhance={{
				onStart: () => {
					submitting = true;
					serverError = null;
				},
				onFailure: (data) => {
					serverError =
						typeof data?.message === 'string' ? data.message : 'Could not add the server.';
				},
				onSuccess: () => (open = false),
				onDone: () => (submitting = false)
			}}
		>
			<Dialog.Header>
				<Dialog.Title class="flex items-center gap-2 text-base font-semibold">
					<KeyRoundIcon class="size-4" /> Add SSH server
				</Dialog.Title>
				<Dialog.Description class="text-xs/relaxed text-muted-foreground">
					Connect to a remote Dokku host over SSH. Credentials are encrypted at rest and never shown
					again. The connection is probed with <code class="font-mono">dokku version</code> before saving.
				</Dialog.Description>
			</Dialog.Header>

			{#if serverError}
				<p
					class="rounded-md border border-destructive/40 bg-destructive/10 px-3 py-2 text-xs text-destructive"
				>
					{serverError}
				</p>
			{/if}

			<div class="grid gap-1.5">
				<Label for="server-name">Display name</Label>
				<Input
					id="server-name"
					name="name"
					bind:value={name}
					placeholder="Production"
					required
					class="h-9"
				/>
			</div>

			<div class="grid grid-cols-[1fr_5.5rem] gap-3">
				<div class="grid gap-1.5">
					<Label for="server-host">Host</Label>
					<Input
						id="server-host"
						name="host"
						bind:value={host}
						placeholder="dokku.example.com"
						autocomplete="off"
						spellcheck={false}
						required
						class="h-9 font-mono"
					/>
				</div>
				<div class="grid gap-1.5">
					<Label for="server-port">Port</Label>
					<Input
						id="server-port"
						name="port"
						type="number"
						min="1"
						max="65535"
						bind:value={port}
						required
						class="h-9 font-mono"
					/>
				</div>
			</div>

			<div class="grid gap-1.5">
				<Label for="server-username">SSH username</Label>
				<Input
					id="server-username"
					name="username"
					bind:value={username}
					placeholder="dokku"
					autocomplete="off"
					spellcheck={false}
					required
					class="h-9 font-mono"
				/>
				<p class="text-[0.6875rem] text-muted-foreground">
					Usually <code class="font-mono">dokku</code> or a user that can run the dokku binary.
				</p>
			</div>

			<div class="grid gap-1.5">
				<Label>Authentication</Label>
				<input type="hidden" name="authType" value={authType} />
				<Select.Root
					type="single"
					bind:value={authType}
					onValueChange={() => {
						secret = '';
						keyFileName = null;
						keyError = null;
						showPaste = false;
						if (fileInput) fileInput.value = '';
					}}
				>
					<Select.Trigger class="h-9 w-full" aria-label="Authentication method">
						{authType === 'password' ? 'Password' : 'Private key (PEM)'}
					</Select.Trigger>
					<Select.Content>
						<Select.Item value="password">Password</Select.Item>
						<Select.Item value="privateKey">Private key (PEM)</Select.Item>
					</Select.Content>
				</Select.Root>
			</div>

			<div class="grid gap-1.5">
				<Label for={authType === 'password' ? 'server-secret' : 'server-key-file'}
					>{authLabel}</Label
				>
				{#if authType === 'password'}
					<Input
						id="server-secret"
						name="secret"
						type="password"
						bind:value={secret}
						autocomplete="new-password"
						required
						class="h-9 font-mono"
					/>
				{:else}
					<input type="hidden" name="secret" value={secret} />
					<input
						bind:this={fileInput}
						id="server-key-file"
						type="file"
						accept=".pem,.key,text/plain,application/x-pem-file,*"
						class="sr-only"
						onchange={onKeyFileChange}
					/>

					{#if secret && !showPaste}
						<div
							class="flex items-center gap-3 rounded-md border border-success/30 bg-success/10 px-3 py-2.5"
						>
							<CircleCheckIcon class="size-4 shrink-0 text-success" />
							<div class="min-w-0 flex-1">
								<p class="truncate text-xs font-medium">
									{keyFileName ?? 'Pasted key'}
								</p>
								<p class="text-[0.6875rem] text-muted-foreground">
									Key loaded — contents are not shown
								</p>
							</div>
							<Button
								type="button"
								variant="ghost"
								size="icon"
								class="size-8 shrink-0"
								aria-label="Clear private key"
								onclick={clearKey}
							>
								<XIcon class="size-3.5" />
							</Button>
						</div>
					{:else}
						<div class="flex flex-col gap-2">
							{#if !showPaste}
								<Button
									type="button"
									variant="outline"
									class="h-9 justify-start gap-2"
									onclick={() => fileInput?.click()}
								>
									<FolderOpenIcon class="size-4" />
									Choose private key file
								</Button>
								<p class="text-[0.6875rem] text-muted-foreground">
									Accepts <code class="font-mono">.pem</code> /
									<code class="font-mono">.key</code> files (max 64 KiB).
								</p>
								<button
									type="button"
									class="w-fit text-[0.6875rem] text-muted-foreground underline-offset-2 hover:text-foreground hover:underline"
									onclick={() => (showPaste = true)}
								>
									Paste key instead
								</button>
							{:else}
								<Textarea
									id="server-secret-paste"
									bind:value={secret}
									rows={4}
									placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
									class="[field-sizing:fixed] max-h-28 min-h-20 resize-none overflow-auto font-mono text-xs break-all"
									oninput={() => {
										keyFileName = null;
										if (!secret.trim()) {
											keyError = null;
											return;
										}
										if (PEM_RE.test(secret)) {
											keyError = null;
											showPaste = false;
										} else {
											keyError = 'Paste does not look like a PEM private key.';
										}
									}}
								/>
								<button
									type="button"
									class="w-fit text-[0.6875rem] text-muted-foreground underline-offset-2 hover:text-foreground hover:underline"
									onclick={() => {
										showPaste = false;
										secret = '';
										keyError = null;
									}}
								>
									Use file upload instead
								</button>
							{/if}
						</div>
					{/if}

					{#if keyError}
						<p class="text-[0.6875rem] text-destructive">{keyError}</p>
					{/if}
				{/if}
			</div>

			<div class="grid gap-1.5">
				<Label for="server-dokku-bin">Remote dokku binary</Label>
				<Input
					id="server-dokku-bin"
					name="dokkuBin"
					bind:value={dokkuBin}
					spellcheck={false}
					class="h-9 font-mono"
				/>
			</div>

			<Dialog.Footer class="gap-2 sm:justify-end">
				<Button type="button" variant="ghost" onclick={() => (open = false)}>Cancel</Button>
				<Button type="submit" disabled={!valid || submitting}>
					<PlusIcon />
					{submitting ? 'Connecting…' : 'Add server'}
				</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
