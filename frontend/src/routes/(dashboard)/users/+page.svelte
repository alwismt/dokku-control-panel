<script lang="ts">
		import PageHeader from '$lib/components/shared/PageHeader.svelte';
	import EmptyState from '$lib/components/shared/EmptyState.svelte';
	import { Button } from '$lib/components/ui/button/index.js';
	import { Input } from '$lib/components/ui/input/index.js';
	import { Label } from '$lib/components/ui/label/index.js';
	import { Skeleton } from '$lib/components/ui/skeleton/index.js';
	import * as Avatar from '$lib/components/ui/avatar/index.js';
	import * as Card from '$lib/components/ui/card/index.js';
	import { toastEnhance } from '$lib/helpers/actions.ts';
	import { formatDateTime, initials } from '$lib/helpers/format.ts';
	import { InfoIcon, KeyRoundIcon, ShieldCheckIcon, UsersIcon } from '$lib/icons.ts';
	import type { PageProps } from './$types';

	let { data, form }: PageProps = $props();

	let current = $state('');
	let next = $state('');
	let confirm = $state('');
	let submitting = $state(false);

	const tooShort = $derived(next.length > 0 && next.length < 12);
	const mismatch = $derived(confirm.length > 0 && next !== confirm);
	const canSubmit = $derived(
		!submitting && current.length > 0 && next.length >= 12 && next === confirm
	);

	function clear() {
		current = '';
		next = '';
		confirm = '';
	}
</script>

<svelte:head><title>Users · Dokku Control Panel</title></svelte:head>

<PageHeader title="Users" description="Administrators with access to this panel" />

<div class="grid gap-6 xl:grid-cols-5">
	<Card.Root class="gap-0 py-0 xl:col-span-3">
		<Card.Header class="border-b py-4">
			<Card.Title class="flex items-center gap-2 text-sm font-semibold">
				<UsersIcon class="size-4 text-muted-foreground" /> Administrators
			</Card.Title>
		</Card.Header>

		{#await data.users}
			<div class="divide-y">
				{#each { length: 2 } as _, i (i)}
					<div class="flex items-center gap-3 px-4 py-4">
						<Skeleton class="size-9 rounded-full" />
						<div class="flex-1 space-y-2"><Skeleton class="h-3.5 w-40" /><Skeleton class="h-3 w-56" /></div>
					</div>
				{/each}
			</div>
		{:then res}
			{#if !res.ok}
				<EmptyState bare tone="danger" icon={UsersIcon} title="Couldn't load users" description={res.error} />
			{:else if res.data.length === 0}
				<EmptyState bare icon={UsersIcon} title="No administrators" />
			{:else}
				<ul class="divide-y">
					{#each res.data as person (person.id)}
						<li class="flex items-center gap-3 px-4 py-3.5">
							<Avatar.Root class="size-9">
								<Avatar.Fallback class="bg-primary/20 text-xs font-semibold text-primary">
									{initials(person.name || person.email)}
								</Avatar.Fallback>
							</Avatar.Root>
							<div class="min-w-0 flex-1">
								<p class="flex items-center gap-2 truncate text-[0.8125rem] font-medium">
									{person.name}
									{#if person.id === data.user.id}
										<span class="rounded bg-primary/15 px-1.5 py-0.5 text-[0.625rem] font-medium text-primary">You</span>
									{/if}
								</p>
								<p class="truncate text-xs text-muted-foreground">{person.email}</p>
							</div>
							<div class="hidden text-right sm:block">
								<p class="inline-flex items-center gap-1 text-xs capitalize">
									<ShieldCheckIcon class="size-3 text-success" />{person.role}
								</p>
								<p class="text-[0.6875rem] text-muted-foreground">Since {formatDateTime(person.createdAt)}</p>
							</div>
						</li>
					{/each}
				</ul>
			{/if}
		{/await}

		<div class="flex items-start gap-2.5 border-t bg-muted/20 px-4 py-3 text-xs/relaxed text-muted-foreground">
			<InfoIcon class="mt-0.5 size-3.5 shrink-0" />
			<p>
				Public sign-up is disabled. The first administrator is created during setup; managing additional accounts from the UI
				isn't available yet.
			</p>
		</div>
	</Card.Root>

	<Card.Root class="gap-0 self-start py-0 xl:col-span-2">
		<Card.Header class="border-b py-4">
			<Card.Title class="flex items-center gap-2 text-sm font-semibold">
				<KeyRoundIcon class="size-4 text-muted-foreground" /> Change password
			</Card.Title>
			<Card.Description class="text-xs">
				Signed in as <span class="text-foreground">{data.user.email}</span>. Other sessions are signed out.
			</Card.Description>
		</Card.Header>
		<form
			method="POST"
			action="?/changePassword"
			use:toastEnhance={{
				onStart: () => (submitting = true),
				onSuccess: clear,
				onFailure: () => {
					current = '';
				},
				onDone: () => (submitting = false)
			}}
		>
			<Card.Content class="space-y-4 py-5">
				{#if form && form.success === false}
					<p
						role="alert"
						class="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive"
					>
						{form.message}
					</p>
				{/if}
				<div class="grid gap-1.5">
					<Label for="current">Current password</Label>
					<Input
						id="current"
						name="currentPassword"
						type="password"
						autocomplete="current-password"
						bind:value={current}
						required
						class="h-9"
					/>
				</div>
				<div class="grid gap-1.5">
					<Label for="new">New password</Label>
					<Input
						id="new"
						name="newPassword"
						type="password"
						autocomplete="new-password"
						bind:value={next}
						required
						minlength={12}
						maxlength={128}
						aria-invalid={tooShort ? true : undefined}
						class="h-9"
					/>
					<p class={tooShort ? 'text-[0.6875rem] text-destructive' : 'text-[0.6875rem] text-muted-foreground'}>
						At least 12 characters.
					</p>
				</div>
				<div class="grid gap-1.5">
					<Label for="confirm">Confirm new password</Label>
					<Input
						id="confirm"
						name="confirm"
						type="password"
						autocomplete="new-password"
						bind:value={confirm}
						required
						aria-invalid={mismatch ? true : undefined}
						class="h-9"
					/>
					{#if mismatch}<p class="text-[0.6875rem] text-destructive">Passwords do not match.</p>{/if}
				</div>
			</Card.Content>
			<Card.Footer class="justify-end border-t py-4">
				<Button type="submit" disabled={!canSubmit}>{submitting ? 'Updating…' : 'Update password'}</Button>
			</Card.Footer>
		</form>
	</Card.Root>
</div>
