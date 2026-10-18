<script lang="ts">
	import { goto } from '$app/navigation';
	import AuthShell from '#lib/components/shared/AuthShell.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { CircleAlertIcon, KeyRoundIcon } from '#lib/icons.ts';
	import { apiPost, ApiError } from '#lib/api/client.ts';

	let submitting = $state(false);
	let name = $state('');
	let email = $state('');
	let password = $state('');
	let confirm = $state('');
	let token = $state('');
	let message = $state('');

	const mismatch = $derived(confirm.length > 0 && password !== confirm);
	const tooShort = $derived(password.length > 0 && password.length < 12);
</script>

<svelte:head><title>First-run setup · Dokku Control Panel</title></svelte:head>

<AuthShell
	title="Set up Dokku Control Panel"
	description="Create the first administrator account. This page closes permanently afterwards."
>
	<form
		method="POST"
		class="space-y-4"
		onsubmit={async (e) => {
			e.preventDefault();
			if (mismatch || tooShort) return;
			submitting = true;
			message = '';
			try {
				await apiPost('/api/auth/setup', {
					token: token.trim(),
					name: name.trim(),
					email: email.trim(),
					password
				});
				await goto('/login', { invalidateAll: true });
			} catch (err) {
				message = err instanceof ApiError ? err.message : 'Setup failed';
				password = '';
				confirm = '';
				submitting = false;
			}
		}}
	>
		{#if message}
			<div
				role="alert"
				class="flex items-start gap-2 rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive"
			>
				<CircleAlertIcon class="mt-px size-3.5 shrink-0" />
				<span>{message}</span>
			</div>
		{/if}

		<div class="grid gap-1.5">
			<Label for="token" class="flex items-center gap-1.5"
				><KeyRoundIcon class="size-3" /> Setup token</Label
			>
			<Input
				id="token"
				name="token"
				type="password"
				autocomplete="off"
				placeholder="Paste the one-time token"
				bind:value={token}
				required
				class="h-9 font-mono"
			/>
			<p class="text-[0.6875rem] leading-relaxed text-muted-foreground">
				Read it on the server from
				<code class="font-mono text-foreground">SETUP_TOKEN_FILE</code>
				(default <code class="font-mono text-foreground">./data/setup.token</code>).
			</p>
		</div>

		<div class="grid gap-1.5">
			<Label for="name">Name</Label>
			<Input
				id="name"
				name="name"
				autocomplete="name"
				placeholder="Ada Lovelace"
				bind:value={name}
				required
				class="h-9"
			/>
		</div>

		<div class="grid gap-1.5">
			<Label for="email">Email</Label>
			<Input
				id="email"
				name="email"
				type="email"
				autocomplete="username"
				placeholder="you@example.com"
				bind:value={email}
				required
				class="h-9"
			/>
		</div>

		<div class="grid gap-1.5">
			<Label for="password">Password</Label>
			<Input
				id="password"
				name="password"
				type="password"
				autocomplete="new-password"
				placeholder="At least 12 characters"
				bind:value={password}
				required
				minlength={12}
				class="h-9"
			/>
			{#if tooShort}
				<p class="text-xs text-destructive">Password must be at least 12 characters.</p>
			{/if}
		</div>

		<div class="grid gap-1.5">
			<Label for="confirm">Confirm password</Label>
			<Input
				id="confirm"
				name="confirm"
				type="password"
				autocomplete="new-password"
				bind:value={confirm}
				required
				class="h-9"
			/>
			{#if mismatch}
				<p class="text-xs text-destructive">Passwords do not match.</p>
			{/if}
		</div>

		<Button
			type="submit"
			size="lg"
			class="h-9 w-full text-sm"
			disabled={submitting || mismatch || tooShort}
		>
			{submitting ? 'Creating account…' : 'Create administrator'}
		</Button>
	</form>
</AuthShell>
