/**
 * Concurrency limits for live log streams. Each stream holds a `dokku logs -t` process (and, via
 * the executor, a socket), so they are capped globally and per user.
 */
export const MAX_STREAMS_TOTAL = 10;
export const MAX_STREAMS_PER_USER = 3;

export class StreamLimiter {
	readonly #perUser = new Map<string, number>();
	#total = 0;
	readonly #maxTotal: number;
	readonly #maxPerUser: number;

	constructor(maxTotal = MAX_STREAMS_TOTAL, maxPerUser = MAX_STREAMS_PER_USER) {
		this.#maxTotal = maxTotal;
		this.#maxPerUser = maxPerUser;
	}

	/** Returns a release function, or `null` when a limit would be exceeded. Release is idempotent. */
	acquire(userKey: string): (() => void) | null {
		const current = this.#perUser.get(userKey) ?? 0;
		if (this.#total >= this.#maxTotal || current >= this.#maxPerUser) return null;
		this.#total += 1;
		this.#perUser.set(userKey, current + 1);
		let released = false;
		return () => {
			if (released) return;
			released = true;
			this.#total -= 1;
			const left = (this.#perUser.get(userKey) ?? 1) - 1;
			if (left <= 0) this.#perUser.delete(userKey);
			else this.#perUser.set(userKey, left);
		};
	}

	get active(): number {
		return this.#total;
	}
}

export const logStreamLimiter = new StreamLimiter();
