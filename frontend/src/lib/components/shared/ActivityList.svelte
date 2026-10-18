<script lang="ts">
	import type { ActivityEntry } from '#lib/api/types.ts';
	import StatusBadge from './StatusBadge.svelte';
	import EmptyState from './EmptyState.svelte';
	import { describeAction, formatDateTime, timeAgo } from '#lib/helpers/format.ts';
	import {
		ActivityIcon,
		BoxesIcon,
		DatabaseIcon,
		ShieldCheckIcon,
		UserRoundIcon,
		type IconComponent
	} from '#lib/icons.ts';
	import { cn } from '#lib/utils.js';

	/** Dates arrive as `Date` (devalue) but accept strings for safety. */
	type Entry = Omit<ActivityEntry, 'createdAt'> & { createdAt: Date | string };

	interface Props {
		entries: Entry[];
		/** Hide the resource column / link (when already scoped to one resource). */
		scoped?: boolean;
		compact?: boolean;
		emptyTitle?: string;
		emptyDescription?: string;
		class?: string;
	}

	let {
		entries,
		scoped = false,
		compact = false,
		emptyTitle = 'No activity yet',
		emptyDescription = 'Actions performed in Dokku Control Panel will show up here.',
		class: className
	}: Props = $props();

	const ICONS: Record<string, IconComponent> = {
		app: BoxesIcon,
		service: DatabaseIcon,
		security: ShieldCheckIcon,
		user: UserRoundIcon
	};

	function href(entry: Entry): string | null {
		if (!entry.resourceName) return null;
		if (entry.resourceType === 'app') return `/apps/${encodeURIComponent(entry.resourceName)}`;
		return null;
	}

	function metaSummary(meta: unknown): string {
		if (!meta || typeof meta !== 'object') return '';
		const parts: string[] = [];
		for (const [key, value] of Object.entries(meta as Record<string, unknown>)) {
			if (Array.isArray(value)) parts.push(`${key}: ${value.join(', ')}`);
			else if (value !== null && value !== undefined && typeof value !== 'object')
				parts.push(`${key}: ${String(value)}`);
		}
		return parts.join(' · ');
	}
</script>

{#if entries.length === 0}
	<EmptyState bare icon={ActivityIcon} title={emptyTitle} description={emptyDescription} />
{:else}
	<ul class={cn('divide-y', className)}>
		{#each entries as entry (entry.id)}
			{@const Icon = ICONS[entry.resourceType] ?? ActivityIcon}
			{@const link = scoped ? null : href(entry)}
			{@const summary = metaSummary(entry.metadata)}
			<li class={cn('flex items-start gap-3', compact ? 'py-2.5' : 'py-3.5')}>
				<span
					class={cn(
						'mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-md',
						entry.result === 'error'
							? 'bg-destructive/12 text-destructive'
							: 'bg-muted text-muted-foreground'
					)}
				>
					<Icon class="size-3.5" />
				</span>
				<div class="min-w-0 flex-1 space-y-0.5">
					<div class="flex flex-wrap items-center gap-x-2 gap-y-1">
						<span class="text-xs font-medium"
							>{describeAction(entry.action, entry.resourceType)}</span
						>
						{#if entry.resourceName && !scoped}
							{#if link}
								<a href={link} class="font-mono text-xs text-primary hover:underline"
									>{entry.resourceName}</a
								>
							{:else}
								<span class="font-mono text-xs text-muted-foreground">{entry.resourceName}</span>
							{/if}
						{/if}
						{#if entry.result === 'error'}
							<StatusBadge status="error" label="Failed" plain />
						{/if}
					</div>
					{#if entry.message}
						<p class="line-clamp-2 text-xs text-destructive/90">{entry.message}</p>
					{/if}
					{#if summary && !compact}
						<p class="truncate text-[0.6875rem] text-muted-foreground">{summary}</p>
					{/if}
					<p class="text-[0.6875rem] text-muted-foreground">
						<span title={formatDateTime(entry.createdAt)}>{timeAgo(entry.createdAt)}</span>
						{#if entry.userEmail}
							· by {entry.userEmail}
						{/if}
					</p>
				</div>
			</li>
		{/each}
	</ul>
{/if}
