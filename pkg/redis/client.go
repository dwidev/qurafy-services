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
	options, err := redisv9.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse redis config: %w", err)
	}
	return &Client{client: redisv9.NewClient(options)}, nil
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
