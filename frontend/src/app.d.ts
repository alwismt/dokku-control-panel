import type { User, Session } from 'better-auth';

// See https://svelte.dev/docs/kit/types#app.d.ts
// for information about these interfaces
declare global {
	namespace App {
		interface Locals {
			/** Authenticated user (set by `hooks.server.ts`). `role` is server-assigned. */
			user?: User & { role?: string | null };
			session?: Session;
			/** Active Dokku server id (`local` or a managed remote server UUID). */
			activeServerId?: string;
		}

		// interface Error {}
		// interface PageData {}
		// interface PageState {}
		// interface Platform {}
	}
}

export {};
