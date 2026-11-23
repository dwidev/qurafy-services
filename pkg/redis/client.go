package redis

import (
	"context"
	"fmt"
	"time"

	redisv9 "github.com/redis/go-redis/v9"
)

type Pinger interface {
	Ping(context.Context) error
}

type Store interface {
	Pinger
	Get(context.Context, string) (string, bool, error)
	Set(context.Context, string, any, time.Duration) error
	Exists(context.Context, string) (bool, error)
	Incr(context.Context, string, time.Duration) (int64, error)
	Del(context.Context, ...string) error
	DelPattern(context.Context, string) error
}

// MGetter is the optional batched read a store may offer on top of Store. A
// fan-out that would otherwise issue one Get per reader type-asserts to it, so a
// store without the capability still works, just with a Get loop.
type MGetter interface {
	MGet(context.Context, ...string) ([]string, error)
}

type Client struct {
	client *redisv9.Client
}

func NewClient(redisURL string) (*Client, error) {
	options, err := optionsFromURL(redisURL)
	if err != nil {
		return nil, err
	}
	return &Client{client: redisv9.NewClient(options)}, nil
}

// Batas waktu eksplisit, bukan default go-redis (dial 5 s, read/write 3 s, retry
// 3x). Default itu membuat satu Redis tersendat menahan satu request sampai
// belasan detik: 4 percobaan x 3 s. Cache di service ini selalu fail-open -
// pemanggil jatuh ke database saat Redis error - jadi menyerah cepat selalu
// lebih baik daripada menunggu lama.
const (
	defaultDialTimeout  = 2 * time.Second
	defaultReadTimeout  = 1 * time.Second
	defaultWriteTimeout = 1 * time.Second
	defaultPoolTimeout  = 2 * time.Second
	defaultMaxRetries   = 1
)

// optionsFromURL applies the values above only where the connection string does
// not already specify one, so an operator can still override them per environment
// via query params (dial_timeout, read_timeout, write_timeout, pool_timeout,
// max_retries). MaxRetries 0 is not expressible: zero means "unset" to go-redis,
// so an explicit "no retries" reads as one retry.
func optionsFromURL(redisURL string) (*redisv9.Options, error) {
	options, err := redisv9.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse redis config: %w", err)
	}

	if options.DialTimeout == 0 {
		options.DialTimeout = defaultDialTimeout
	}

	if options.ReadTimeout == 0 {
		options.ReadTimeout = defaultReadTimeout
	}

	if options.WriteTimeout == 0 {
		options.WriteTimeout = defaultWriteTimeout
	}

	if options.PoolTimeout == 0 {
		options.PoolTimeout = defaultPoolTimeout
	}

	if options.MaxRetries == 0 {
		options.MaxRetries = defaultMaxRetries
	}

	return options, nil
}

func (client *Client) Ping(ctx context.Context) error {
	if err := client.client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("ping redis: %w", err)
	}
	return nil
}

func (client *Client) Get(ctx context.Context, key string) (string, bool, error) {
	value, err := client.client.Get(ctx, key).Result()
	if err == redisv9.Nil {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

func (client *Client) Set(ctx context.Context, key string, value any, expiration time.Duration) error {
	return client.client.Set(ctx, key, value, expiration).Err()
}

// MGet reads many keys in one round-trip. A missing key yields an empty string
// at its index, matching Get's "not found" as an empty value rather than an
// error, so a caller pairs values back to its own key slice by position.
func (client *Client) MGet(ctx context.Context, keys ...string) ([]string, error) {
	values, err := client.client.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, err
	}

	result := make([]string, len(values))
	for index, value := range values {
		if value == nil {
			result[index] = ""
			continue
		}

		result[index] = value.(string)
	}

	return result, nil
}

func (client *Client) Exists(ctx context.Context, key string) (bool, error) {
	count, err := client.client.Exists(ctx, key).Result()
	return count > 0, err
}

func (client *Client) Incr(ctx context.Context, key string, expiration time.Duration) (int64, error) {
	pipe := client.client.Pipeline()
	incrCmd := pipe.Incr(ctx, key)
	pipe.ExpireNX(ctx, key, expiration)
	_, err := pipe.Exec(ctx)
	if err != nil && err != redisv9.Nil {
		return 0, err
	}
	return incrCmd.Val(), nil
}

func (client *Client) Del(ctx context.Context, keys ...string) error {
	return client.client.Del(ctx, keys...).Err()
}

func (client *Client) DelPattern(ctx context.Context, pattern string) error {
	var cursor uint64
	for {
		keys, nextCursor, err := client.client.Scan(ctx, cursor, pattern, 50).Result()
		if err != nil {
			return err
		}
		if len(keys) > 0 {
			if err := client.client.Del(ctx, keys...).Err(); err != nil {
				return err
			}
		}
		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}
	return nil
}

func (client *Client) Close() error {
	return client.client.Close()
}
