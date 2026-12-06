// Package cacheversion owns the read-model content version shared by the API and
// the quran sync worker. Bumping it after a rebuild makes every cache key that
// embeds it miss once, which invalidates the old content without scanning Redis.
package cacheversion

import (
	"context"
	"time"
)

// Key is the Redis key holding the counter. Both the API and the sync binary
// read and write this one key.
const Key = "quran:content_version"

// ttl is effectively forever; it only exists so an abandoned key eventually
// disappears instead of living in Redis for good.
const ttl = 10 * 365 * 24 * time.Hour

// Store is the small slice of Redis this package needs.
type Store interface {
	Get(ctx context.Context, key string) (string, bool, error)
	Incr(ctx context.Context, key string, expiration time.Duration) (int64, error)
}

// Current returns the version used in cache keys. A missing key or a Redis error
// means "0": serving content under the old key is safer than failing a read.
func Current(ctx context.Context, store Store) string {
	if store == nil {
		return "0"
	}

	value, found, err := store.Get(ctx, Key)
	if err != nil || !found || value == "" {
		return "0"
	}

	return value
}

// Bump increments the version after a read-model rebuild.
func Bump(ctx context.Context, store Store) error {
	if store == nil {
		return nil
	}

	_, err := store.Incr(ctx, Key, ttl)
	return err
}
