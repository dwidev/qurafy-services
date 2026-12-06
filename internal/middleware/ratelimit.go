package middleware

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
	redispkg "qurafy-services/pkg/redis"
)

// memoryBucket tracks the local-fallback counter for a single rate-limit key.
type memoryBucket struct {
	count   int64
	resetAt time.Time
}

// memoryLimiter is a thread-safe in-memory rate limiter used as a fallback when
// the Redis store returns an error. It is intentionally scoped to one process,
// so it does not share state across server instances; the goal is to keep the
// limiter fail-closed on Redis failure, not to replicate Redis.
type memoryLimiter struct {
	mu      sync.Mutex
	buckets map[string]*memoryBucket
}

func newMemoryLimiter() *memoryLimiter {
	return &memoryLimiter{buckets: make(map[string]*memoryBucket)}
}

// Incr increments the counter for key and resets it after window. It is
// deterministic and lock-safe; returns the post-increment count.
func (m *memoryLimiter) Incr(ctx context.Context, key string, window time.Duration) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now().UTC()
	bucket, exists := m.buckets[key]
	if !exists || now.After(bucket.resetAt) {
		bucket = &memoryBucket{count: 0, resetAt: now.Add(window)}
		m.buckets[key] = bucket
	}

	bucket.count++
	return bucket.count, nil
}

// RateLimit returns middleware that limits requests per identifier within window.
// It uses Redis as the primary store; if Redis errors, it falls back to an
// in-memory limiter so rate limiting remains fail-closed.
func RateLimit(store redispkg.Store, limit int, window time.Duration) func(http.Handler) http.Handler {
	fallback := newMemoryLimiter()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if store == nil {
				next.ServeHTTP(w, r)
				return
			}

			identifier := UserID(r.Context())
			if identifier == "" {
				identifier = r.RemoteAddr
			}

			key := fmt.Sprintf("ratelimit:%s:%s", r.URL.Path, identifier)
			count, err := store.Incr(r.Context(), key, window)
			if err != nil {
				count, err = fallback.Incr(r.Context(), key, window)
				if err != nil {
					// Memory fallback should never fail; if it does, fail safely by
					// rejecting the request rather than opening the limiter.
					httpresponse.AppError(w, apperror.New("TOO_MANY_REQUESTS", "rate limit unavailable, please try again later", http.StatusTooManyRequests), r.Context())
					return
				}
			}

			if count > int64(limit) {
				httpresponse.AppError(w, apperror.New("TOO_MANY_REQUESTS", "rate limit exceeded, please try again later", http.StatusTooManyRequests), r.Context())
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
