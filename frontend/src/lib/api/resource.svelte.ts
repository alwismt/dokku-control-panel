import { SvelteSet } from 'svelte/reactivity';
import type { ServerStatus } from './types.ts';

export class RemoteResource<T> {
	value = $state.raw<T | undefined>(undefined);
	error = $state<string | null>(null);
	loading = $state(true);
	promise = $state.raw<Promise<T>>(Promise.resolve(undefined as T));
	private controller: AbortController | undefined;
	private pending: Promise<void> | undefined;
	private generation = 0;
	private disposed = false;
	constructor(
		readonly key: string,
		private load: (signal: AbortSignal) => Promise<T>,
		readonly tags: string[] = []
	) {
		void this.refresh();
	}
	refresh(force = false): Promise<void> {
		if (this.disposed) return Promise.resolve();
		if (this.pending && !force) return this.pending;
		if (force) this.controller?.abort();
		const generation = ++this.generation;
		this.controller = new AbortController();
		this.loading = true;
		this.error = null;
		const signal = this.controller.signal;
		const work = Promise.resolve()
			.then(() => this.load(signal))
			.then((value) => {
				if (!this.disposed && generation === this.generation) {
					this.value = value;
					this.promise = Promise.resolve(value);
				}
				return value;
			})
			.catch((err) => {
				if (!this.disposed && generation === this.generation)
					this.error = err instanceof Error ? err.message : 'Could not load data';
				throw err;
			});
		if (this.value === undefined) this.promise = work;
		this.pending = work
			.then(
				() => {},
				() => {}
			)
			.finally(() => {
				if (generation === this.generation) {
					this.loading = false;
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
export function registerResources(resources: RemoteResource<unknown>[]) {
	for (const resource of resources) active.add(resource);
	return () => {
		for (const resource of resources) {
			active.delete(resource);
			resource.dispose();
		}
	};
}
export async function refreshResources(tag?: string, force = false) {
	await Promise.all(
		[...active].filter((r) => !tag || r.tags.includes(tag)).map((r) => r.refresh(force))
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
