// Package middleware provides HTTP middleware for the management API.
package middleware

import (
	"net/http"
	"sync"
	"time"
)

// RateLimiter is a simple in-memory token-bucket rate limiter per key.
type RateLimiter struct {
	mu       sync.Mutex
	buckets  map[string]*bucket
	rate     int
	interval time.Duration
}

type bucket struct {
	tokens int
	last   time.Time
}

// NewRateLimiter creates a rate limiter allowing `rate` requests per interval.
func NewRateLimiter(rate int, interval time.Duration) *RateLimiter {
	return &RateLimiter{
		buckets:  map[string]*bucket{},
		rate:     rate,
		interval: interval,
	}
}

// Middleware enforces the rate limit keyed by a request attribute (IP by default).
func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.RemoteAddr
		if apiKey := r.Header.Get("X-API-Key"); apiKey != "" {
			key = apiKey
		}
		if !rl.allow(key) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate_limited"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (rl *RateLimiter) allow(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	b, ok := rl.buckets[key]
	if !ok {
		b = &bucket{tokens: rl.rate - 1, last: now}
		rl.buckets[key] = b
		return true
	}
	elapsed := now.Sub(b.last)
	added := int(elapsed / rl.interval)
	if added > 0 {
		b.tokens += added * rl.rate
		if b.tokens > rl.rate {
			b.tokens = rl.rate
		}
		b.last = b.last.Add(time.Duration(added) * rl.interval)
	}
	if b.tokens <= 0 {
		return false
	}
	b.tokens--
	return true
}
