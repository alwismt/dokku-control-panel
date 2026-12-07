<script lang="ts">
	import EmptyState from '#lib/components/shared/EmptyState.svelte';
	import ConfirmDialog from '#lib/components/shared/ConfirmDialog.svelte';
	import StatusBadge from '#lib/components/shared/StatusBadge.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import { submitAction, toastEnhance } from '#lib/helpers/actions.ts';
	import { validateDomain } from '#lib/helpers/validation.ts';
	import {
		ExternalLinkIcon,
		GlobeIcon,
		InfoIcon,
		LockIcon,
		PlusIcon,
		Trash2Icon
	} from '#lib/icons.ts';
	import type { PageProps } from './$types';
	import type { ResolvedRouteData } from '#lib/api/resource.svelte.ts';

	let { data }: { data: ResolvedRouteData<PageProps['data']> } = $props();

	const app = $derived(data.app);
	const report = $derived(app?.domainsReport);

	let input = $state('');
	let touched = $state(false);
	let submitting = $state(false);
	let removeTarget = $state<string | null>(null);
	let removeOpen = $state(false);

	const tokens = $derived(input.split(/[\s,]+/).filter(Boolean));
	const problem = $derived.by(() => {
		for (const token of tokens) {
			const issue = validateDomain(token);
			if (issue) return `${token}: ${issue}`;
		}
		return tokens.length === 0 ? 'Enter at least one domain.' : null;
	});
	const duplicate = $derived.by(() => {
		const seen: string[] = [];
		for (const token of tokens) {
			const normalized = token.toLowerCase();
			if (app?.domains.includes(normalized) || seen.includes(normalized)) return token;
			seen.push(normalized);
		}
		return undefined;
	});

	async function remove() {
		if (removeTarget) await submitAction('?/remove', { domain: removeTarget });
	}
</script>

<svelte:head><title>Domains · {data.name} · Dokku Control Panel</title></svelte:head>

{#if app && report}
	<div class="grid gap-6 xl:grid-cols-3">
		<Card.Root class="gap-0 py-0 xl:col-span-2">
			<Card.Header class="border-b py-4">
				<Card.Title class="flex items-center gap-2 text-sm font-semibold">
					<GlobeIcon class="size-4 text-muted-foreground" /> Domains
				</Card.Title>
				<Card.Description class="text-xs"
					>Hostnames routed to this app by Dokku's proxy.</Card.Description
				>
			</Card.Header>

			<Card.Content class="border-b py-4">
				<form
					method="POST"
					action="?/add"
					class="space-y-2"
					use:toastEnhance={{
						reset: true,
						onStart: () => (submitting = true),
						onSuccess: () => {
							input = '';
							touched = false;
						},
						onDone: () => (submitting = false)
					}}
				>
					<Label for="domain-input">Add domain</Label>
					<div class="flex flex-col gap-2 sm:flex-row">
						<Input
							id="domain-input"
							name="domains"
							bind:value={input}
							oninput={() => (touched = true)}
							placeholder="app.example.com"
							autocomplete="off"
							autocapitalize="off"
							spellcheck={false}
							aria-invalid={touched && problem ? true : undefined}
							class="h-9 flex-1 font-mono"
						/>
						<Button
							type="submit"
							size="lg"
							class="h-9"
							disabled={submitting || !!problem || !!duplicate}
						>
							<PlusIcon />
							{submitting ? 'Adding…' : 'Add domain'}
						</Button>
					</div>
					<p
						class={touched && (problem || duplicate)
							? 'text-[0.6875rem] text-destructive'
							: 'text-[0.6875rem] text-muted-foreground'}
					>
						{#if touched && problem}
							{problem}
						{:else if duplicate}
							{duplicate} is already attached to this app or repeated in the list.
						{:else}
							Separate several domains with spaces or commas. Wildcards like *.example.com are
							allowed.
						{/if}
					</p>
				</form>
			</Card.Content>

			{#if app.domains.length === 0}
				<EmptyState
					bare
					icon={GlobeIcon}
					title="No domains yet"
					description="Without a domain the app is only reachable through its container port. Add a hostname above."
				/>
			{:else}
				<ul class="divide-y">
					{#each app.domains as domain (domain)}
						<li class="flex items-center gap-3 px-4 py-3">
							<span
								class="flex size-8 shrink-0 items-center justify-center rounded-md bg-muted text-muted-foreground"
							>
								<GlobeIcon class="size-3.5" />
							</span>
							<a
								href="{app.sslEnabled ? 'https' : 'http'}://{domain}"
								target="_blank"
								rel="noopener noreferrer"
								class="group flex min-w-0 flex-1 items-center gap-1.5 truncate text-[0.8125rem] font-medium hover:text-primary"
							>
								<span class="truncate">{domain}</span>
								<ExternalLinkIcon
									class="size-3 shrink-0 opacity-0 transition-opacity group-hover:opacity-100"
								/>
							</a>
							{#if app.sslEnabled}
								<StatusBadge status="success" label="TLS" />
							{:else}
								<span class="inline-flex items-center gap-1 text-xs text-muted-foreground">
									<LockIcon class="size-3" /> No TLS
								</span>
							{/if}
							<Button
								variant="ghost"
								size="icon"
								class="text-destructive hover:text-destructive"
								aria-label="Remove {domain}"
								onclick={() => {
									removeTarget = domain;
									removeOpen = true;
								}}
							>
								<Trash2Icon />
							</Button>
						</li>
					{/each}
				</ul>
			{/if}
		</Card.Root>

		<div class="space-y-6">
			<Card.Root class="gap-0 py-0">
				<Card.Header class="border-b py-4">
					<Card.Title class="flex items-center gap-2 text-sm font-semibold">
						<InfoIcon class="size-4 text-muted-foreground" /> DNS setup
					</Card.Title>
				</Card.Header>
				<Card.Content class="space-y-3 py-4 text-xs/relaxed text-muted-foreground">
					<p>
						Create an <code class="font-mono text-foreground">A</code> (or
						<code class="font-mono text-foreground">CNAME</code>) record for each domain that points
						at this server before enabling TLS.
					</p>
					<dl class="space-y-2 rounded-lg border bg-background/50 p-3">
						<div class="flex justify-between gap-2">
							<dt>Domains enabled for this app</dt>
							<dd class={report.appEnabled ? 'text-success' : 'text-warning'}>
								{report.appEnabled ? 'Yes' : 'No'}
							</dd>
						</div>
						<div class="flex justify-between gap-2">
							<dt>Global domains</dt>
							<dd class={report.globalEnabled ? 'text-foreground' : ''}>
								{report.globalEnabled ? 'Enabled' : 'Disabled'}
							</dd>
						</div>
					</dl>
					{#if report.globalDomains.length}
						<div>
							<p class="mb-1.5 text-foreground">Global domains</p>
							<ul class="flex flex-wrap gap-1.5">
								{#each report.globalDomains as domain (domain)}
									<li class="rounded border bg-muted px-1.5 py-0.5 font-mono text-[0.6875rem]">
										{domain}
									</li>
								{/each}
							</ul>
						</div>
					{/if}
				</Card.Content>
			</Card.Root>
		</div>
	</div>
{:else}<EmptyState
		title="Domain report unavailable"
		description="The server did not return this information. Refresh to try again."
	/>
{/if}

<ConfirmDialog
	bind:open={removeOpen}
	destructive
	title="Remove {removeTarget}?"
	description="The hostname stops routing to this app. If TLS is enabled you may need to re-issue the certificate."
	confirmLabel="Remove domain"
	onconfirm={remove}
/>
