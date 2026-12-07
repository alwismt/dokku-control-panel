<script lang="ts">
	import StatusBadge from '#lib/components/shared/StatusBadge.svelte';
	import EmptyState from '#lib/components/shared/EmptyState.svelte';
	import ActivityList from '#lib/components/shared/ActivityList.svelte';
	import CopyButton from '#lib/components/shared/CopyButton.svelte';
	import ConnectedInfrastructure from '#lib/components/applications/ConnectedInfrastructure.svelte';
	import * as Card from '#lib/components/ui/card/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { formatDateTime, plural, timeAgo } from '#lib/helpers/format.ts';
	import {
		CalendarIcon,
		DatabaseIcon,
		GitBranchIcon,
		GlobeIcon,
		LockIcon,
		RocketIcon,
		WrenchIcon
	} from '#lib/icons.ts';
	import type { PageProps } from './$types';
	import type { RemoteResource, ResolvedRouteData } from '#lib/api/resource.svelte.ts';
	import type { AppOverviewResponse } from '#lib/api/types.ts';

	let {
		data,
		overviewResource
	}: {
		data: ResolvedRouteData<PageProps['data']>;
		overviewResource: RemoteResource<AppOverviewResponse>;
	} = $props();

	const app = $derived(data.app);
	const overview = $derived(overviewResource.value);
	const base = $derived(`/apps/${encodeURIComponent(data.name)}`);
	const gitCommand = $derived(`git remote add dokku dokku@<your-server>:${data.name}`);
</script>

{#if app}
	<div class="grid gap-6 xl:grid-cols-5">
		<div class="space-y-6 xl:col-span-3">
			<!-- Deploy -->
			<Card.Root class="gap-0 py-0">
				<Card.Header class="border-b py-4">
					<Card.Title class="flex items-center gap-2 text-sm font-semibold">
						<RocketIcon class="size-4 text-primary" /> Deploy
					</Card.Title>
					<Card.Description class="text-xs">
						Dokku deploys when you push to its git remote. Dokku Control Panel shows the result
						here.
					</Card.Description>
				</Card.Header>
				<Card.Content class="space-y-3 py-4">
					<div class="flex items-center gap-2 rounded-lg border bg-background/60 px-3 py-2">
						<GitBranchIcon class="size-3.5 shrink-0 text-muted-foreground" />
						<code class="min-w-0 flex-1 truncate font-mono text-xs">{gitCommand}</code>
						<CopyButton value={gitCommand} label="Copy remote command" />
					</div>
					<div class="flex items-center gap-2 rounded-lg border bg-background/60 px-3 py-2">
						<GitBranchIcon class="size-3.5 shrink-0 text-muted-foreground" />
						<code class="min-w-0 flex-1 truncate font-mono text-xs">git push dokku main:master</code
						>
						<CopyButton value="git push dokku main:master" label="Copy push command" />
					</div>
					<p class="text-[0.6875rem] leading-relaxed text-muted-foreground">
						Replace <code class="font-mono">&lt;your-server&gt;</code> with this server's hostname. Triggering
						builds from the UI isn't available yet.
					</p>
				</Card.Content>
			</Card.Root>

			<!-- Connected external infrastructure (independent of Dokku deploy status) -->
			{#if overview?.infrastructure}
				<ConnectedInfrastructure
					data={Promise.resolve(overview.infrastructure)}
					dokkuDeployed={app.deployed}
					dokkuStatus={app.status}
					appName={data.name}
				/>
			{:else}
				<Card.Root class="gap-0 py-0">
					<Card.Header class="border-b py-4">
						<Card.Title class="text-sm font-semibold">Connected Infrastructure</Card.Title>
					</Card.Header>
					<Card.Content class="space-y-3 py-4">
						{#if overviewResource.error}
							<p class="text-xs text-destructive">{overviewResource.error}</p>
						{:else}
							<Skeleton class="h-4 w-2/3" />
							<Skeleton class="h-16 w-full" />
						{/if}
					</Card.Content>
				</Card.Root>
			{/if}

			<!-- Latest deployments -->
			<Card.Root class="gap-0 py-0">
				<Card.Header class="border-b py-4">
					<Card.Title class="text-sm font-semibold">Latest deployments</Card.Title>
				</Card.Header>
				{#if overview?.deployments}
					{@const res = overview.deployments}
					{#if !res.ok}
						<EmptyState
							bare
							tone="danger"
							icon={RocketIcon}
							title="Couldn't load deployments"
							description={res.error}
						/>
					{:else if res.data.length === 0}
						<EmptyState
							bare
							icon={RocketIcon}
							title="No deployments recorded"
							description="Deployments that Dokku Control Panel records for this app will be listed here."
						/>
					{:else}
						<ul class="divide-y">
							{#each res.data as deployment (deployment.id)}
								<li class="flex items-start gap-3 px-4 py-3.5">
									<span
										class="mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-md bg-muted text-muted-foreground"
										><GitBranchIcon class="size-3.5" /></span
									>
									<div class="min-w-0 flex-1">
										<p class="truncate text-[0.8125rem] font-medium">
											{deployment.commitMessage ?? 'Manual deployment'}
										</p>
										<p
											class="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-xs text-muted-foreground"
										>
											{#if deployment.commitSha}<code class="font-mono"
													>{deployment.commitSha.slice(0, 7)}</code
												>{/if}
											<span title={formatDateTime(deployment.startedAt)}
												><CalendarIcon class="mr-1 inline size-3" />{timeAgo(
													deployment.startedAt
												)}</span
											>
											{#if deployment.triggeredBy}<span>by {deployment.triggeredBy}</span>{/if}
										</p>
									</div>
									<StatusBadge
										status={deployment.status === 'success'
											? 'finished'
											: deployment.status === 'running'
												? 'deploying'
												: 'failed'}
									/>
								</li>
							{/each}
						</ul>
					{/if}
				{:else if overviewResource.error}
					<p class="px-4 py-4 text-xs text-destructive">{overviewResource.error}</p>
				{:else}
					<div class="divide-y">
						{#each { length: 3 }}
							<div class="flex items-center gap-3 px-4 py-3.5">
								<Skeleton class="size-8 rounded-md" />
								<div class="flex-1 space-y-2">
									<Skeleton class="h-3.5 w-2/3" /><Skeleton class="h-3 w-1/3" />
								</div>
							</div>
						{/each}
					</div>
				{/if}
			</Card.Root>

			<!-- Recent activity -->
			<Card.Root class="gap-0 py-0">
				<Card.Header class="flex flex-row items-center justify-between border-b py-4">
					<Card.Title class="text-sm font-semibold">Recent activity</Card.Title>
					<a href="{base}/activity" class="text-xs font-medium text-primary hover:underline"
						>View all →</a
					>
				</Card.Header>
				<Card.Content class="px-4 py-0">
					{#if overview?.activity}
						{@const res = overview.activity}
						{#if res.ok}
							<ActivityList
								entries={res.data}
								scoped
								compact
								emptyDescription="Nothing has been done to this app yet."
							/>
						{:else}
							<p class="py-6 text-center text-xs text-destructive">{res.error}</p>
						{/if}
					{:else if overviewResource.error}
						<p class="py-6 text-center text-xs text-destructive">{overviewResource.error}</p>
					{:else}
						<div class="space-y-3 py-4">
							<Skeleton class="h-4 w-3/4" /><Skeleton class="h-4 w-1/2" />
						</div>
					{/if}
				</Card.Content>
			</Card.Root>
		</div>

		<div class="space-y-6 xl:col-span-2">
			<!-- Processes -->
			<Card.Root class="gap-0 py-0">
				<Card.Header class="flex flex-row items-center justify-between border-b py-4">
					<Card.Title class="flex items-center gap-2 text-sm font-semibold">
						<WrenchIcon class="size-4 text-muted-foreground" /> Processes
					</Card.Title>
					<a href="{base}/processes" class="text-xs font-medium text-primary hover:underline"
						>Manage</a
					>
				</Card.Header>
				<Card.Content class="px-4 py-0">
					{#if app.processes.length === 0}
						<p class="py-6 text-center text-xs text-muted-foreground">
							{app.deployed ? 'No process types reported.' : 'Deploy the app to see its processes.'}
						</p>
					{:else}
						<ul class="divide-y">
							{#each app.processes as process (process.type)}
								<li class="flex items-center justify-between py-3">
									<div>
										<p class="font-mono text-[0.8125rem] font-medium">{process.type}</p>
										<p class="text-xs text-muted-foreground">
											{plural(process.quantity, 'instance')}
										</p>
									</div>
									<StatusBadge
										status={process.quantity === 0
											? 'stopped'
											: app.running
												? 'running'
												: 'stopped'}
									/>
								</li>
							{/each}
						</ul>
					{/if}
				</Card.Content>
			</Card.Root>

			<!-- Domains -->
			<Card.Root class="gap-0 py-0">
				<Card.Header class="flex flex-row items-center justify-between border-b py-4">
					<Card.Title class="flex items-center gap-2 text-sm font-semibold">
						<GlobeIcon class="size-4 text-muted-foreground" /> Domains
					</Card.Title>
					<a href="{base}/domains" class="text-xs font-medium text-primary hover:underline"
						>Manage</a
					>
				</Card.Header>
				<Card.Content class="px-4 py-0">
					{#if app.domains.length === 0}
						<p class="py-6 text-center text-xs text-muted-foreground">No domains configured.</p>
					{:else}
						<ul class="divide-y">
							{#each app.domains as domain (domain)}
								<li class="flex items-center justify-between gap-2 py-3">
									<a
										href="{app.sslEnabled ? 'https' : 'http'}://{domain}"
										target="_blank"
										rel="noopener noreferrer"
										class="truncate text-[0.8125rem] hover:text-primary hover:underline"
									>
										{domain}
									</a>
									{#if app.sslEnabled}
										<span class="inline-flex items-center gap-1 text-xs text-success">
											<LockIcon class="size-3" /> TLS
										</span>
									{/if}
								</li>
							{/each}
						</ul>
					{/if}
				</Card.Content>
			</Card.Root>

			<!-- Linked services -->
			<Card.Root class="gap-0 py-0">
				<Card.Header class="flex flex-row items-center justify-between border-b py-4">
					<Card.Title class="flex items-center gap-2 text-sm font-semibold">
						<DatabaseIcon class="size-4 text-muted-foreground" /> Linked services
					</Card.Title>
					<a href="/services" class="text-xs font-medium text-primary hover:underline"
						>All services</a
					>
				</Card.Header>
				<Card.Content class="px-4 py-0">
					{#if overview?.linked}
						{@const res = overview.linked}
						{#if !res.ok}
							<p class="py-6 text-center text-xs text-muted-foreground">{res.error}</p>
						{:else if res.data.length === 0}
							<p class="py-6 text-center text-xs text-muted-foreground">
								No datastores are linked to this app.
							</p>
						{:else}
							<ul class="divide-y">
								{#each res.data as service (service.plugin + service.name)}
									<li>
										<a
											href="/services/{service.plugin}/{encodeURIComponent(service.name)}"
											class="flex items-center justify-between gap-2 py-3 hover:text-primary"
										>
											<span class="min-w-0">
												<span class="block truncate text-[0.8125rem] font-medium"
													>{service.name}</span
												>
												<span class="block text-xs text-muted-foreground"
													>{service.plugin}{service.version ? ` · ${service.version}` : ''}</span
												>
											</span>
											{#if service.status}<StatusBadge
													status={service.status === 'running' ? 'running' : 'stopped'}
													label={service.status}
												/>{/if}
										</a>
									</li>
								{/each}
							</ul>
						{/if}
					{:else if overviewResource.error}
						<p class="py-6 text-center text-xs text-destructive">{overviewResource.error}</p>
					{:else}
						<div class="space-y-3 py-4">
							<Skeleton class="h-4 w-2/3" /><Skeleton class="h-4 w-1/2" />
						</div>
					{/if}
				</Card.Content>
			</Card.Root>

			<!-- Configuration summary -->
			<Card.Root class="gap-0 py-0">
				<Card.Header class="border-b py-4">
					<Card.Title class="text-sm font-semibold">Configuration</Card.Title>
				</Card.Header>
				<Card.Content class="px-4 py-0">
					<dl class="divide-y text-xs">
						<div class="flex items-center justify-between py-3">
							<dt class="text-muted-foreground">Environment variables</dt>
							<dd>
								<a href="{base}/environment" class="font-medium text-primary hover:underline">
									—
								</a>
							</dd>
						</div>
						<div class="flex items-center justify-between py-3">
							<dt class="text-muted-foreground">Restart policy</dt>
							<dd class="font-mono">{app.report?.restartPolicy ?? '—'}</dd>
						</div>
						<div class="flex items-center justify-between py-3">
							<dt class="text-muted-foreground">Restore on boot</dt>
							<dd>{app.report ? (app.report.restoreOnBoot ? 'Yes' : 'No') : '—'}</dd>
						</div>
						<div class="flex items-center justify-between py-3">
							<dt class="text-muted-foreground">Running processes</dt>
							<dd>{app.processes.reduce((sum, p) => sum + p.quantity, 0)}</dd>
						</div>
						<div class="flex items-center justify-between py-3">
							<dt class="text-muted-foreground">TLS</dt>
							<dd>
								<a href="{base}/tls" class="font-medium text-primary hover:underline">
									{app.sslEnabled === null ? 'Unknown' : app.sslEnabled ? 'Enabled' : 'Disabled'}
								</a>
							</dd>
						</div>
					</dl>
				</Card.Content>
			</Card.Root>
		</div>
	</div>
{/if}
