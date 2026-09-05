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
	Set(context.Context, string, any, time.Duration) error
	Exists(context.Context, string) (bool, error)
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

func (client *Client) Set(ctx context.Context, key string, value any, expiration time.Duration) error {
	return client.client.Set(ctx, key, value, expiration).Err()
}

func (client *Client) Exists(ctx context.Context, key string) (bool, error) {
	count, err := client.client.Exists(ctx, key).Result()
	return count > 0, err
}

func (client *Client) Close() error {
	return client.client.Close()
}
