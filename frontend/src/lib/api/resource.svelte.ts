import { SvelteMap, SvelteSet } from 'svelte/reactivity';
import type { ServerStatus } from './types.ts';

const browser = typeof window !== 'undefined';

export class RemoteResource<T> {
	value = $state.raw<T | undefined>(undefined);
	error = $state<string | null>(null);
	loading = $state(true);
	refreshingExisting = $state(false);
	progressStage = $state<string | null>(null);
	startedAt = $state(Date.now());
	updatedAt = $state(Date.now());
	checkedAt = $state(Date.now());
	promise = $state.raw<Promise<T>>(Promise.resolve(undefined as T));
	finalPromise = $state.raw<Promise<T>>(Promise.resolve(undefined as T));
	private controller: AbortController | undefined;
	private pending: Promise<void> | undefined;
	private generation = 0;
	private disposed = false;
	constructor(
		readonly key: string,
		private load: (
			signal: AbortSignal,
			onProgress: (stage: string) => void,
			onPartial: (value: Partial<T>) => void
		) => Promise<T>,
		readonly tags: string[] = [],
		initialValue?: T,
		refreshOnCreate = true
	) {
		if (initialValue !== undefined) {
			this.value = initialValue;
			this.loading = false;
			this.updatedAt = Date.now();
			this.checkedAt = this.updatedAt;
			this.promise = Promise.resolve(initialValue);
			this.finalPromise = this.promise;
		}
		if (refreshOnCreate || initialValue === undefined) void this.refresh();
	}
	refresh(force = false): Promise<void> {
		if (this.disposed) return Promise.resolve();
		if (this.pending && !force) return this.pending;
		if (force) this.controller?.abort();
		const generation = ++this.generation;
		this.controller = new AbortController();
		this.loading = true;
		this.error = null;
		this.progressStage = null;
		this.startedAt = Date.now();
		const hadValue = this.value !== undefined;
		this.refreshingExisting = hadValue;
		const signal = this.controller.signal;
		const work = Promise.resolve()
			.then(() =>
				this.load(
					signal,
					(stage) => {
						if (!this.disposed && generation === this.generation) this.progressStage = stage;
					},
					(partial) => {
						if (!hadValue && !this.disposed && generation === this.generation) {
							this.value = { ...(this.value as object | undefined), ...partial } as T;
							this.promise = Promise.resolve(this.value);
						}
					}
				)
			)
			.then((value) => {
				if (!this.disposed && generation === this.generation) {
					this.value = value;
					this.updatedAt = Date.now();
					this.checkedAt = this.updatedAt;
					this.promise = Promise.resolve(value);
				}
				return value;
			})
			.catch((err) => {
				if (!this.disposed && generation === this.generation) {
					this.error = err instanceof Error ? err.message : 'Could not load data';
					this.checkedAt = Date.now();
					if (this.value !== undefined) this.promise = Promise.resolve(this.value);
				}
				throw err;
			});
		this.promise = hadValue ? Promise.resolve(this.value as T) : work;
		this.finalPromise = work;
		this.pending = work
			.then(
				() => {},
				() => {}
			)
			.finally(() => {
				if (generation === this.generation) {
					this.loading = false;
					this.refreshingExisting = false;
					this.pending = undefined;
				}
			});
		return this.pending;
	}
	dispose() {
		this.disposed = true;
		this.generation++;
		this.controller?.abort();
	}
}
const active = new SvelteSet<RemoteResource<unknown>>();
const cache = new SvelteMap<string, RemoteResource<unknown>>();

/** Reuse browser-side data across route navigation; server rendering stays request-local. */
export function cachedResource<T>(
	key: string,
	load: (
		signal: AbortSignal,
		onProgress: (stage: string) => void,
		onPartial: (value: Partial<T>) => void
	) => Promise<T>,
	tags: string[] = [],
	initialValue?: T,
	refreshInitial = false
): RemoteResource<T> {
	if (!browser) return new RemoteResource(key, load, tags, initialValue, refreshInitial);
	const existing = cache.get(key) as RemoteResource<T> | undefined;
	if (existing) return existing;
	const resource = new RemoteResource(key, load, tags, initialValue, refreshInitial);
	cache.set(key, resource as RemoteResource<unknown>);
	return resource;
}

export function peekResource<T>(key: string): RemoteResource<T> | undefined {
	return (browser ? cache.get(key) : undefined) as RemoteResource<T> | undefined;
}

export function retainResourceServer(serverId: string) {
	if (!browser) return;
	for (const [key, resource] of cache) {
		if (!key.startsWith(serverId + ':')) {
			resource.dispose();
			cache.delete(key);
			active.delete(resource);
		}
	}
}

export function clearResourceCache() {
	for (const resource of cache.values()) resource.dispose();
	cache.clear();
	active.clear();
}

if (browser) window.addEventListener('panel:auth-required', clearResourceCache);

export function registerResources(resources: RemoteResource<unknown>[]) {
	for (const resource of resources) active.add(resource);
	return () => {
		for (const resource of resources) active.delete(resource);
	};
}
export async function refreshResources(tag?: string, force = false) {
	const candidates = tag ? [...active, ...cache.values()] : [...active];
	await Promise.all(
		[...new SvelteSet(candidates)]
			.filter((r) => !tag || r.tags.includes(tag))
			.map((r) => r.refresh(force))
	);
}
export const invalidateAll = () => refreshResources();
export const invalidate = (tag: string) => refreshResources(tag);
export const checkingServer: ServerStatus = {
	connected: null,
	sshCommandMode: null,
	sshResponseMs: null,
	sshCheckedAt: null,
	sshSessions: null,
	fixtures: false,
	dokkuVersion: null,
	error: null,
	plugins: [],
	capabilities: {}
};
export function serverStatus(connection: RemoteResource<ServerStatus>): ServerStatus {
	if (connection.value) return connection.value;
	if (connection.error) return { ...checkingServer, connected: false, error: connection.error };
	return checkingServer;
}
export function withConnection<T extends { connection: RemoteResource<ServerStatus> }>(data: T) {
	return { ...data, server: serverStatus(data.connection) };
}
type Value<R> = [R] extends [never] ? unknown : R extends RemoteResource<infer T> ? T : unknown;
export type ResolvedRouteData<T> = Omit<T, 'appResource' | 'serviceResource' | 'viewResource'> &
	Value<T extends { appResource: infer R } ? R : never> &
	Value<T extends { serviceResource: infer R } ? R : never> &
	Value<T extends { viewResource: infer R } ? R : never> & { server: ServerStatus };
