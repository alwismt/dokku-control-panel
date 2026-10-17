/**
 * Minimal in-memory fixed-window rate limiter with temporary lockout.
 *
 * Intended for login / setup brute-force protection on a single-process deployment.
 * State is per process and lost on restart; for multi-instance deployments use a shared store.
 */

export interface RateLimiterOptions {
	/** Number of failures allowed within `windowMs` before the key is blocked. */
	max: number;
	windowMs: number;
	/** How long a key stays blocked after exceeding `max`. Defaults to `windowMs`. */
	blockMs?: number;
	/** Upper bound on tracked keys (memory safety). Oldest entries are evicted first. */
	maxKeys?: number;
	now?: () => number;
}

export interface RateLimitStatus {
	allowed: boolean;
	remaining: number;
	/** Seconds until the caller may retry; 0 when allowed. */
	retryAfterSeconds: number;
}

interface Entry {
	count: number;
	windowStart: number;
	blockedUntil: number;
}

export class RateLimiter {
	readonly #max: number;
	readonly #windowMs: number;
	readonly #blockMs: number;
	readonly #maxKeys: number;
	readonly #now: () => number;
	readonly #entries = new Map<string, Entry>();
	#sweeper: ReturnType<typeof setInterval> | undefined;

	constructor(options: RateLimiterOptions) {
		this.#max = options.max;
		this.#windowMs = options.windowMs;
		this.#blockMs = options.blockMs ?? options.windowMs;
		this.#maxKeys = options.maxKeys ?? 10_000;
		this.#now = options.now ?? Date.now;
	}

	/** Read-only check: is this key currently allowed to attempt? */
	check(key: string): RateLimitStatus {
		const now = this.#now();
		const entry = this.#entries.get(key);
		if (!entry) return { allowed: true, remaining: this.#max, retryAfterSeconds: 0 };
		if (entry.blockedUntil > now) {
			return {
				allowed: false,
				remaining: 0,
				retryAfterSeconds: Math.ceil((entry.blockedUntil - now) / 1000)
			};
		}
		if (now - entry.windowStart >= this.#windowMs) {
			this.#entries.delete(key);
			return { allowed: true, remaining: this.#max, retryAfterSeconds: 0 };
		}
		return { allowed: true, remaining: Math.max(0, this.#max - entry.count), retryAfterSeconds: 0 };
	}

	/** Record a failed attempt; blocks the key once `max` failures accumulate in the window. */
	recordFailure(key: string): RateLimitStatus {
		const now = this.#now();
		let entry = this.#entries.get(key);
		if (!entry || (entry.blockedUntil <= now && now - entry.windowStart >= this.#windowMs)) {
			this.#evictIfNeeded();
			entry = { count: 0, windowStart: now, blockedUntil: 0 };
			this.#entries.set(key, entry);
		}
		entry.count += 1;
		if (entry.count >= this.#max) entry.blockedUntil = now + this.#blockMs;
		this.#ensureSweeper();
		return this.check(key);
	}

	/** Forget a key (e.g. after a successful login). */
	reset(key: string): void {
		this.#entries.delete(key);
	}

	get size(): number {
		return this.#entries.size;
	}

	/** Drop expired entries. Called periodically; exposed for tests. */
	sweep(): void {
		const now = this.#now();
		for (const [key, entry] of this.#entries) {
			if (entry.blockedUntil <= now && now - entry.windowStart >= this.#windowMs) {
				this.#entries.delete(key);
			}
		}
		if (this.#entries.size === 0 && this.#sweeper) {
			clearInterval(this.#sweeper);
			this.#sweeper = undefined;
		}
	}

	#evictIfNeeded(): void {
		if (this.#entries.size < this.#maxKeys) return;
		const oldest = this.#entries.keys().next();
		if (!oldest.done) this.#entries.delete(oldest.value);
	}

	#ensureSweeper(): void {
		if (this.#sweeper) return;
		this.#sweeper = setInterval(() => this.sweep(), Math.max(this.#windowMs, 60_000));
		this.#sweeper.unref?.();
	}
}

/** Failed-login limiter, keyed by client IP. 5 failures / 15 min -> 15 min lockout. */
export const loginIpLimiter = new RateLimiter({ max: 5, windowMs: 15 * 60_000 });
/** Failed-login limiter keyed by normalized email, so a distributed attack on one account is slowed. */
export const loginAccountLimiter = new RateLimiter({ max: 10, windowMs: 15 * 60_000 });
/** First-run setup token attempts, keyed by client IP. */
export const setupLimiter = new RateLimiter({
	max: 5,
	windowMs: 15 * 60_000,
	blockMs: 30 * 60_000
});
