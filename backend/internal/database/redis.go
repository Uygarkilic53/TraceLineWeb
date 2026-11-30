package database

import (
	"context"
	"fmt"
	"strings"

	"github.com/redis/go-redis/v9"
)

// NewRedisClient parses the Redis connection URL, initializes a client, and verifies connectivity with Ping.
func NewRedisClient(ctx context.Context, redisURL string) (*redis.Client, error) {
	trimmedURL := strings.TrimSpace(redisURL)
	if trimmedURL == "" {
		return nil, fmt.Errorf("redis URL is required")
	}

	opts, err := redis.ParseURL(trimmedURL)
	if err != nil {
		return nil, fmt.Errorf("parse redis url: %w", err)
	}

	client := redis.NewClient(opts)
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}

	return client, nil
}
