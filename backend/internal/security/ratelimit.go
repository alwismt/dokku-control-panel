package security

import (
	"sync"
	"time"
)

type RateLimiter struct {
	mu            sync.Mutex
	max           int
	window, block time.Duration
	maxKeys       int
	now           func() time.Time
	entries       map[string]rateEntry
}
type rateEntry struct {
	count                     int
	windowStart, blockedUntil time.Time
}
type RateLimitStatus struct {
	Allowed           bool
	Remaining         int
	RetryAfterSeconds int
}

func NewRateLimiter(max int, window, block time.Duration) *RateLimiter {
	if block == 0 {
		block = window
	}
	return &RateLimiter{max: max, window: window, block: block, maxKeys: 10000, now: time.Now, entries: map[string]rateEntry{}}
}
func (r *RateLimiter) Check(key string) RateLimitStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.checkLocked(key, r.now())
}
func (r *RateLimiter) RecordFailure(key string) RateLimitStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	e, ok := r.entries[key]
	if !ok || (!e.blockedUntil.After(now) && now.Sub(e.windowStart) >= r.window) {
		if len(r.entries) >= r.maxKeys {
			for k := range r.entries {
				delete(r.entries, k)
				break
			}
		}
		e = rateEntry{windowStart: now}
	}
	e.count++
	if e.count >= r.max {
		e.blockedUntil = now.Add(r.block)
	}
	r.entries[key] = e
	return r.checkLocked(key, now)
}
func (r *RateLimiter) Reset(key string) { r.mu.Lock(); delete(r.entries, key); r.mu.Unlock() }
func (r *RateLimiter) checkLocked(key string, now time.Time) RateLimitStatus {
	e, ok := r.entries[key]
	if !ok {
		return RateLimitStatus{Allowed: true, Remaining: r.max}
	}
	if e.blockedUntil.After(now) {
		return RateLimitStatus{Allowed: false, RetryAfterSeconds: int(time.Until(e.blockedUntil).Seconds() + 0.999)}
	}
	if now.Sub(e.windowStart) >= r.window {
		delete(r.entries, key)
		return RateLimitStatus{Allowed: true, Remaining: r.max}
	}
	rem := r.max - e.count
	if rem < 0 {
		rem = 0
	}
	return RateLimitStatus{Allowed: true, Remaining: rem}
}

var LoginIPLimiter = NewRateLimiter(5, 15*time.Minute, 0)
var LoginAccountLimiter = NewRateLimiter(10, 15*time.Minute, 0)
var SetupLimiter = NewRateLimiter(5, 15*time.Minute, 30*time.Minute)
var ClientErrorLimiter = NewRateLimiter(30, time.Minute, time.Minute)
