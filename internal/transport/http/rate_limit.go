package httpserver

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const (
	defaultLoginRatePerMinute = 5
	defaultRateLimitEntries   = 10000
	rateLimitIdleTTL          = 10 * time.Minute
)

type rateLimiterEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// rateLimiter is a small in-memory token bucket per key. It is deliberately
// local to the process: it raises the cost of online guessing and request
// floods, but it is not a replacement for a shared limiter when the API runs
// with more than one replica.
type rateLimiter struct {
	mu      sync.Mutex
	limit   rate.Limit
	burst   int
	entries map[string]*rateLimiterEntry
	now     func() time.Time
}

func newRateLimiter(limit rate.Limit, burst int) *rateLimiter {
	if limit <= 0 {
		limit = rate.Every(time.Minute / defaultLoginRatePerMinute)
	}
	if burst < 1 {
		burst = defaultLoginRatePerMinute
	}
	return &rateLimiter{
		limit:   limit,
		burst:   burst,
		entries: make(map[string]*rateLimiterEntry),
		now:     time.Now,
	}
}

func (l *rateLimiter) Allow(key string) bool {
	if l == nil {
		return true
	}

	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()

	l.cleanupLocked(now)

	entry, ok := l.entries[key]
	if !ok {
		// Keep the map bounded even during a distributed flood. Evicting one
		// entry only weakens rate limiting for that key, never authentication.
		if len(l.entries) >= defaultRateLimitEntries {
			for evictKey := range l.entries {
				delete(l.entries, evictKey)
				break
			}
		}
		entry = &rateLimiterEntry{limiter: rate.NewLimiter(l.limit, l.burst)}
		l.entries[key] = entry
	}
	entry.lastSeen = now
	return entry.limiter.Allow()
}

func (l *rateLimiter) cleanupLocked(now time.Time) {
	if len(l.entries) < defaultRateLimitEntries {
		return
	}

	cutoff := now.Add(-rateLimitIdleTTL)
	for key, entry := range l.entries {
		if entry.lastSeen.Before(cutoff) {
			delete(l.entries, key)
		}
	}
}
