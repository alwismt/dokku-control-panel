<script lang="ts">
	import { goto } from '$app/navigation';
	import AuthShell from '$lib/components/shared/AuthShell.svelte';
	import { Button } from '$lib/components/ui/button/index.js';
	import { Input } from '$lib/components/ui/input/index.js';
	import { Label } from '$lib/components/ui/label/index.js';
	import { CircleAlertIcon, EyeIcon, EyeOffIcon } from '$lib/icons.ts';
	import { apiPost, ApiError } from '$lib/api/client.ts';
	import type { PageProps } from './$types';

	let { data }: PageProps = $props();

	let submitting = $state(false);
	let showPassword = $state(false);
	let email = $state('');
	let password = $state('');
	let message = $state('');
</script>

<svelte:head><title>Sign in · Dokku Control Panel</title></svelte:head>

<AuthShell title="Welcome back" description="Sign in to manage your Dokku server.">
	<form
		method="POST"
		class="space-y-4"
		onsubmit={async (e) => {
			e.preventDefault();
			submitting = true;
			message = '';
			try {
				await apiPost('/api/auth/login', { email: email.trim(), password });
				await goto(data.redirectTo || '/', { invalidateAll: true });
			} catch (err) {
				message =
					err instanceof ApiError ? err.message : 'Invalid email or password.';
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
			<Label for="email">Email</Label>
			<Input
				id="email"
				name="email"
				type="email"
				autocomplete="username"
				placeholder="you@example.com"
				bind:value={email}
				required
				autofocus
				class="h-9"
			/>
		</div>

		<div class="grid gap-1.5">
			<Label for="password">Password</Label>
			<div class="relative">
				<Input
					id="password"
					name="password"
					type={showPassword ? 'text' : 'password'}
					autocomplete="current-password"
					placeholder="••••••••••••"
					bind:value={password}
					required
					class="h-9 pr-9"
				/>
				<button
					type="button"
					class="absolute top-1/2 right-2 -translate-y-1/2 rounded p-1 text-muted-foreground hover:text-foreground"
					aria-label={showPassword ? 'Hide password' : 'Show password'}
					onclick={() => (showPassword = !showPassword)}
				>
					{#if showPassword}<EyeOffIcon class="size-3.5" />{:else}<EyeIcon class="size-3.5" />{/if}
				</button>
			</div>
		</div>

		<Button type="submit" size="lg" class="h-9 w-full text-sm" disabled={submitting}>
			{submitting ? 'Signing in…' : 'Sign in'}
		</Button>
	</form>
</AuthShell>
