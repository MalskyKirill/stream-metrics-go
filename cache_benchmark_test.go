package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

type benchmarkInput struct {
	History  []Metric
	Current  Metric
	Instance string
}

func calculateBenchmarkResult(
	input benchmarkInput,
) ([]byte, error) {
	window := NewSlidingWindow()

	for _, metric := range input.History {
		window.Add(metric)
	}

	avgCPU := window.AverageCPU()
	avgRPS := window.AverageRPS()

	stdCPU, stdRPS := window.StdDev()

	result := AnalyticsResult{
		Metric: input.Current,
		AvgCPU: avgCPU,
		AvgRPS: avgRPS,
		StdCPU: stdCPU,
		StdRPS: stdRPS,
		CPUScore: calculateZScore(
			input.Current.CPU, avgCPU, stdCPU,
		),
		RPSScore: calculateZScore(
			input.Current.RPS, avgRPS, stdRPS,
		),
		WindowSize: window.Len(),
		Instance:   input.Instance,
	}

	return json.Marshal(result)
}

func BenchmarkAnalyticsCache(b *testing.B) {
	client, err := NewRedisClient()
	if err != nil {
		b.Fatal(err)
	}
	defer client.Close()

	ctx := context.Background()

	now := time.Now().UTC()

	input := benchmarkInput{
		History: make([]Metric, WindowSize),
		Current: Metric{
			Timestamp: now,
			CPU:       90,
			RPS:       1500,
		},
		Instance: "benchmark",
	}

	for i := range input.History {
		input.History[i] = Metric{
			Timestamp: now.Add(
				time.Duration(i-WindowSize) * time.Second,
			),
			CPU: float64(40 + (i%2)*20),
			RPS: float64(400 + (i%2)*200),
		}
	}

	rawData, err := json.Marshal(input)
	if err != nil {
		b.Fatal(err)
	}

	cachedData, err := calculateBenchmarkResult(input)
	if err != nil {
		b.Fatal(err)
	}

	prefix := fmt.Sprintf(
		"benchmark:analytics:%d", now.UnixNano(),
	)

	rawKey := prefix + ":raw"
	cacheKey := prefix + ":cached"

	defer client.Del(ctx, rawKey, cacheKey)

	if err := client.Set(
		ctx, rawKey, rawData, CacheTTL,
	).Err(); err != nil {
		b.Fatal(err)
	}

	if err := client.Set(
		ctx, cacheKey, cachedData, CacheTTL,
	).Err(); err != nil {
		b.Fatal(err)
	}

	read := func(key string) ([]byte, error) {
		readCtx, cancel := context.WithTimeout(
			ctx, 200*time.Millisecond,
		)
		defer cancel()

		return client.Get(readCtx, key).Bytes()
	}

	withoutCache := func() ([]byte, error) {
		data, err := read(rawKey)
		if err != nil {
			return nil, err
		}

		var input benchmarkInput

		if err := json.Unmarshal(
			data, &input,
		); err != nil {
			return nil, err
		}

		return calculateBenchmarkResult(input)
	}

	withCache := func() ([]byte, error) {
		return read(cacheKey)
	}

	first, err := withoutCache()
	if err != nil {
		b.Fatal(err)
	}

	second, err := withCache()
	if err != nil {
		b.Fatal(err)
	}

	if !bytes.Equal(first, second) {
		b.Fatal("Analytics results do not match")
	}

	b.Run("WithoutCache", func(b *testing.B) {
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			if _, err := withoutCache(); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("WithCache", func(b *testing.B) {
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			if _, err := withCache(); err != nil {
				b.Fatal(err)
			}
		}
	})
}
