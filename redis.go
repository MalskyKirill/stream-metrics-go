package main

import (
	"context"
	"encoding/json"
	"os"
	"time"

	"github.com/redis/go-redis/v9"
)

const AnalyticsKey = "analytics:latest"
const CacheTTL = 5 * time.Minute

func NewRedisClient() (*redis.Client, error) {
	addr := os.Getenv("REDIS_ADDR")

	if addr == "" {
		addr = "localhost:6379"
	}

	client := redis.NewClient(&redis.Options{
		Addr:                  addr,
		DB:                    0,
		DialTimeout:           2 * time.Second,
		ReadTimeout:           200 * time.Millisecond,
		WriteTimeout:          200 * time.Millisecond,
		ContextTimeoutEnabled: true,
		MaxRetries:            -1,
	})

	ctx, cancel := context.WithTimeout(
		context.Background(),
		3*time.Second,
	)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		client.Close()
		return nil, err
	}

	return client, nil
}

func SaveAnalytics(
	client *redis.Client,
	result AnalyticsResult,
) error {
	ctx, cancel := context.WithTimeout(
		context.Background(),
		200*time.Millisecond,
	)
	defer cancel()

	data, err := json.Marshal(result)

	if err != nil {
		return err
	}

	return client.Set(
		ctx,
		AnalyticsKey,
		data,
		CacheTTL,
	).Err()
}

func GetLatestAnalytics(
	ctx context.Context,
	client *redis.Client,
) ([]byte, error) {
	ctx, cancel := context.WithTimeout(
		ctx,
		200*time.Millisecond,
	)
	defer cancel()

	return client.Get(ctx, AnalyticsKey).Bytes()
}
