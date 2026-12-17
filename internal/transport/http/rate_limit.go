package httpserver

import (
	"log/slog"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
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

// rateLimitMiddleware membatasi request terautentikasi per user atau API key.
func rateLimitMiddleware(limiter *rateLimiter, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		if limiter == nil {
			c.Next()
			return
		}
		principal, ok := principalFrom(c)
		if !ok {
			AbortUnauthorized(c)
			return
		}
		key := "user:" + principal.Organization.ID.String() + ":" + principal.User.ID.String()
		if principal.APIKey != nil {
			key = "api_key:" + principal.APIKey.ID.String()
		}
		if !limiter.Allow(key) {
			if logger != nil {
				logger.Warn("api rate limit exceeded", "request_id", RequestID(c), "path", c.FullPath())
			}
			AbortRateLimited(c)
			return
		}
		c.Next()
	}
}
