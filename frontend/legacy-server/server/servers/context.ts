import { AsyncLocalStorage } from 'node:async_hooks';
import { LOCAL_SERVER_ID } from './constants.ts';

/**
 * Request-scoped active server. Set once per request in `hooks.server.ts` from the
 * selection cookie so `execute()` can route without every call site threading `serverId`.
 */
const store = new AsyncLocalStorage<{ serverId: string }>();

export function runWithServerContext<T>(serverId: string, fn: () => T): T {
	return store.run({ serverId }, fn);
}

export function getActiveServerId(): string {
	return store.getStore()?.serverId ?? LOCAL_SERVER_ID;
}

export function isLocalServerId(serverId: string | undefined | null): boolean {
	return !serverId || serverId === LOCAL_SERVER_ID;
}
