package middleware

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
	redispkg "qurafy-services/pkg/redis"
)

const defaultMaxBuckets = 10000

// memoryBucket tracks the local-fallback counter for a single rate-limit key.
type memoryBucket struct {
	count   int64
	resetAt time.Time
}

// memoryLimiter is a thread-safe in-memory rate limiter used as a fallback when
// the Redis store returns an error. It is intentionally scoped to one process,
// so it does not share state across server instances; the goal is to keep the
// limiter fail-closed on Redis failure, not to replicate Redis.
//
// The bucket map is bounded so a Redis outage cannot let spoofed keys grow it
// without limit and OOM the API.
type memoryLimiter struct {
	mu         sync.Mutex
	buckets    map[string]*memoryBucket
	maxBuckets int
}

func newMemoryLimiter() *memoryLimiter {
	return newMemoryLimiterWithMaxBuckets(defaultMaxBuckets)
}

func newMemoryLimiterWithMaxBuckets(maxBuckets int) *memoryLimiter {
	if maxBuckets <= 0 {
		maxBuckets = defaultMaxBuckets
	}
	return &memoryLimiter{buckets: make(map[string]*memoryBucket), maxBuckets: maxBuckets}
}

// Incr increments the counter for key and resets it after window. It is
// deterministic and lock-safe; returns the post-increment count.
func (m *memoryLimiter) Incr(_ context.Context, key string, window time.Duration) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now().UTC()
	bucket, exists := m.buckets[key]
	if !exists && len(m.buckets) >= m.maxBuckets {
		m.evictLocked(now)
	}
	if !exists || now.After(bucket.resetAt) {
		bucket = &memoryBucket{count: 0, resetAt: now.Add(window)}
		m.buckets[key] = bucket
	}

	bucket.count++
	return bucket.count, nil
}

// evictLocked first drops expired buckets and, if the map is still full, drops
// the bucket closest to expiry so a burst of new keys cannot grow the map past
// maxBuckets.
func (m *memoryLimiter) evictLocked(now time.Time) {
	for key, bucket := range m.buckets {
		if !now.Before(bucket.resetAt) {
			delete(m.buckets, key)
		}
	}
	if len(m.buckets) < m.maxBuckets {
		return
	}

	var oldestKey string
	var oldestReset time.Time
	for key, bucket := range m.buckets {
		if oldestKey == "" || bucket.resetAt.Before(oldestReset) {
			oldestKey = key
			oldestReset = bucket.resetAt
		}
	}
	if oldestKey != "" {
		delete(m.buckets, oldestKey)
	}
}

// RateLimit returns middleware that limits requests per identifier within window.
// It uses Redis as the primary store; if Redis errors, it falls back to an
// in-memory limiter so rate limiting remains fail-closed. Trusted proxy headers
// are ignored by default; use RateLimitWithTrustedProxies behind a proxy.
func RateLimit(store redispkg.Store, limit int, window time.Duration) func(http.Handler) http.Handler {
	return RateLimitWithTrustedProxies(store, limit, window, nil)
}

// RateLimitWithTrustedProxies is RateLimit with an allow-list of proxy CIDRs.
// Forwarding headers (CF-Connecting-IP, X-Real-IP, X-Forwarded-For) are honoured
// only when the direct peer is inside the trusted list; a public client cannot
// spoof its bucket by sending those headers.
func RateLimitWithTrustedProxies(store redispkg.Store, limit int, window time.Duration, trustedProxies []string) func(http.Handler) http.Handler {
	fallback := newMemoryLimiter()
	trusted := parseTrustedProxyNets(trustedProxies)
	windowSeconds := int64(window / time.Second)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if store == nil {
				next.ServeHTTP(w, r)
				return
			}

			identifier := UserID(r.Context())
			if identifier == "" {
				identifier = clientIP(r, trusted)
			}

			key := fmt.Sprintf("ratelimit:%d:%d:%s:%s", limit, windowSeconds, r.URL.Path, identifier)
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

func parseTrustedProxyNets(cidrs []string) []*net.IPNet {
	nets := make([]*net.IPNet, 0, len(cidrs))
	for _, cidr := range cidrs {
		trimmed := strings.TrimSpace(cidr)
		if trimmed == "" {
			continue
		}
		_, network, err := net.ParseCIDR(trimmed)
		if err == nil && network != nil {
			nets = append(nets, network)
		}
	}
	return nets
}

func clientIP(r *http.Request, trusted []*net.IPNet) string {
	host := r.RemoteAddr
	if parsedHost, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr)); err == nil {
		host = parsedHost
	}
	host = strings.TrimSpace(host)
	ip := parseIP(host)
	if ip == nil {
		return host
	}
	if !ipInNets(ip, trusted) {
		return ip.String()
	}

	for _, header := range []string{"CF-Connecting-IP", "X-Real-IP"} {
		if candidate := parseIP(r.Header.Get(header)); candidate != nil {
			return candidate.String()
		}
	}
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		for _, part := range strings.Split(forwarded, ",") {
			if candidate := parseIP(part); candidate != nil {
				return candidate.String()
			}
		}
	}
	return ip.String()
}

func ipInNets(ip net.IP, nets []*net.IPNet) bool {
	for _, network := range nets {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

func parseIP(value string) net.IP {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	if host, _, err := net.SplitHostPort(trimmed); err == nil {
		trimmed = host
	}
	// Remove an IPv6 zone if present; it does not change the address identity.
	if idx := strings.IndexByte(trimmed, '%'); idx >= 0 {
		trimmed = trimmed[:idx]
	}
	return net.ParseIP(trimmed)
}
