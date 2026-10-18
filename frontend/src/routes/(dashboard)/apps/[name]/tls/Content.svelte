<script lang="ts">
	import EmptyState from '#lib/components/shared/EmptyState.svelte';
	import StatusBadge from '#lib/components/shared/StatusBadge.svelte';
	import CopyButton from '#lib/components/shared/CopyButton.svelte';
	import ConfirmDialog from '#lib/components/shared/ConfirmDialog.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Card from '#lib/components/ui/card/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import { submitAction, toastEnhance } from '#lib/helpers/actions.ts';
	import { formatDateTime, timeAgo } from '#lib/helpers/format.ts';
	import { LockIcon, ShieldCheckIcon, TriangleAlertIcon } from '#lib/icons.ts';
	import type { PageProps } from './$types';
	import type { ResolvedRouteData } from '#lib/api/resource.svelte.ts';

	let { data }: { data: ResolvedRouteData<PageProps['data']> } = $props();

	const app = $derived(data.app);
	const ssl = $derived(app?.ssl);
	const hasPlugin = $derived(data.server.capabilities.letsencrypt);
	const noDomains = $derived((app?.domains.length ?? 0) === 0);

	const INSTALL =
		'sudo dokku plugin:install https://github.com/dokku/dokku-letsencrypt.git letsencrypt';
	const EMAIL = 'dokku letsencrypt:set --global email you@example.com';

	let enabling = $state(false);
	let disableOpen = $state(false);

	async function disable() {
		await submitAction('?/disable');
	}
</script>

<svelte:head><title>TLS · {data.name} · Dokku Control Panel</title></svelte:head>

{#if app && ssl}
	<div class="grid gap-6 xl:grid-cols-3">
		<div class="space-y-6 xl:col-span-2">
			{#if !data.server.connected}
				<Alert.Root>
					<TriangleAlertIcon />
					<Alert.Title>Can't check plugins</Alert.Title>
					<Alert.Description
						>Dokku is unreachable, so TLS actions are unavailable.</Alert.Description
					>
				</Alert.Root>
			{:else if !hasPlugin}
				<Alert.Root variant="destructive" class="border-warning/30 bg-warning/10 text-warning">
					<TriangleAlertIcon />
					<Alert.Title>Let's Encrypt plugin not installed</Alert.Title>
					<Alert.Description class="space-y-3 text-muted-foreground">
						<p>
							Automatic certificates need the <code class="font-mono text-foreground"
								>dokku-letsencrypt</code
							> plugin. Install it on the server, then reload this page:
						</p>
						<div class="flex items-center gap-2 rounded-lg border bg-background/60 py-1 pr-1 pl-3">
							<code
								class="min-w-0 flex-1 overflow-x-auto font-mono text-xs whitespace-nowrap text-foreground"
								>{INSTALL}</code
							>
							<CopyButton value={INSTALL} label="Copy install command" />
						</div>
					</Alert.Description>
				</Alert.Root>
			{/if}

			<Card.Root class="gap-0 py-0">
				<Card.Header class="flex flex-row items-center justify-between gap-3 border-b py-4">
					<div>
						<Card.Title class="flex items-center gap-2 text-sm font-semibold">
							<ShieldCheckIcon class="size-4 text-muted-foreground" /> TLS certificate
						</Card.Title>
						<Card.Description class="text-xs"
							>HTTPS for this app's domains via Let's Encrypt.</Card.Description
						>
					</div>
					<StatusBadge status={ssl.enabled ? 'enabled' : 'disabled'} />
				</Card.Header>

				<Card.Content class="space-y-5 py-5">
					{#if ssl.enabled}
						<dl class="grid gap-x-6 gap-y-4 text-xs sm:grid-cols-2">
							<div>
								<dt class="text-muted-foreground">Issuer</dt>
								<dd class="mt-0.5 font-medium">{ssl.issuer ?? '—'}</dd>
							</div>
							<div>
								<dt class="text-muted-foreground">Subject</dt>
								<dd class="mt-0.5 font-mono">{ssl.subject ?? '—'}</dd>
							</div>
							<div>
								<dt class="text-muted-foreground">Valid from</dt>
								<dd class="mt-0.5">{formatDateTime(ssl.startsAt)}</dd>
							</div>
							<div>
								<dt class="text-muted-foreground">Expires</dt>
								<dd class="mt-0.5">
									{formatDateTime(ssl.expiresAt)}
									{#if ssl.expiresAt}<span class="text-muted-foreground"
											>({timeAgo(ssl.expiresAt)})</span
										>{/if}
								</dd>
							</div>
							<div class="sm:col-span-2">
								<dt class="text-muted-foreground">Hostnames</dt>
								<dd class="mt-1.5 flex flex-wrap gap-1.5">
									{#each ssl.hostnames as host (host)}
										<span
											class="inline-flex items-center gap-1 rounded border bg-muted px-1.5 py-0.5 font-mono text-[0.6875rem]"
										>
											<LockIcon class="size-2.5 text-success" />{host}
										</span>
									{:else}
										<span class="text-muted-foreground">—</span>
									{/each}
								</dd>
							</div>
						</dl>
						<div class="flex justify-end border-t pt-4">
							<Button
								variant="destructive"
								disabled={!hasPlugin}
								onclick={() => (disableOpen = true)}
							>
								Disable TLS
							</Button>
						</div>
					{:else}
						<div class="space-y-3 text-xs/relaxed text-muted-foreground">
							<p>
								TLS is <strong class="text-foreground">not enabled</strong>. Dokku will request a
								certificate for every domain on this app and renew it automatically.
							</p>
							{#if noDomains}
								<p class="text-warning">Add at least one domain before enabling TLS.</p>
							{/if}
						</div>
						<form
							method="POST"
							action="?/enable"
							class="flex justify-end border-t pt-4"
							use:toastEnhance={{
								onStart: () => (enabling = true),
								onDone: () => (enabling = false)
							}}
						>
							<Button type="submit" disabled={!hasPlugin || noDomains || enabling}>
								<LockIcon />
								{enabling ? 'Requesting certificate…' : "Enable Let's Encrypt"}
							</Button>
						</form>
					{/if}
				</Card.Content>
			</Card.Root>
		</div>

		<Card.Root class="gap-0 self-start py-0">
			<Card.Header class="border-b py-4">
				<Card.Title class="text-sm font-semibold">Before you enable TLS</Card.Title>
			</Card.Header>
			<Card.Content class="space-y-3 py-4 text-xs/relaxed text-muted-foreground">
				<ul class="list-disc space-y-1.5 pl-4">
					<li>Each domain's DNS must already point at this server.</li>
					<li>Ports 80 and 443 must be reachable from the internet.</li>
					<li>Set a contact email for Let's Encrypt once per server:</li>
				</ul>
				<div class="flex items-center gap-2 rounded-lg border bg-background/60 py-1 pr-1 pl-3">
					<code
						class="min-w-0 flex-1 overflow-x-auto font-mono text-[0.6875rem] whitespace-nowrap text-foreground"
						>{EMAIL}</code
					>
					<CopyButton value={EMAIL} label="Copy command" />
				</div>
			</Card.Content>
		</Card.Root>
	</div>
{:else}<EmptyState
		title="TLS details unavailable"
		description="The server did not return this information. Refresh to try again."
	/>
{/if}

<ConfirmDialog
	bind:open={disableOpen}
	destructive
	title="Disable TLS?"
	description="The app will stop serving HTTPS on its domains until you enable TLS again."
	confirmLabel="Disable TLS"
	onconfirm={disable}
/>
