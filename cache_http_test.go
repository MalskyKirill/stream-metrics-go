package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"testing"
	"time"
)

func TestHTTPCacheExperiment(t *testing.T) {
	if os.Getenv("HTTP_CACHE_EXPERIMENT") != "1" {
		t.Skip("HTTP cache experiment disabled")
	}

	client, err := NewRedisClient()
	if err != nil {
		t.Fatal(err)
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
		Instance: "http-experiment",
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
		t.Fatal(err)
	}

	cachedData, err := calculateBenchmarkResult(input)
	if err != nil {
		t.Fatal(err)
	}

	const rawKey = "experiment:analytics:raw"

	ttl := 30 * time.Minute

	if err := client.Set(
		ctx, rawKey, rawData, ttl,
	).Err(); err != nil {
		t.Fatal(err)
	}

	if err := client.Set(
		ctx, AnalyticsKey, cachedData, ttl,
	).Err(); err != nil {
		t.Fatal(err)
	}

	withoutCache := func(ctx context.Context) ([]byte, error) {
		ctx, cancel := context.WithTimeout(
			ctx, 200*time.Millisecond,
		)
		defer cancel()

		data, err := client.Get(ctx, rawKey).Bytes()
		if err != nil {
			return nil, err
		}

		var input benchmarkInput

		if err := json.Unmarshal(data, &input); err != nil {
			return nil, err
		}

		return calculateBenchmarkResult(input)
	}

	first, err := withoutCache(ctx)
	if err != nil {
		t.Fatal(err)
	}

	second, err := GetLatestAnalytics(ctx, client)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(first, second) {
		t.Fatal("Analytics results do not match")
	}

	t.Log("PASS: Both modes return identical analytics")

	mux := http.NewServeMux()

	mux.HandleFunc("GET /latest", func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		var data []byte
		var err error

		switch r.Header.Get("X-Cache-Mode") {
		case "without":
			data, err = withoutCache(r.Context())

		case "with":
			data, err = GetLatestAnalytics(
				r.Context(), client,
			)

		default:
			http.Error(w, "Invalid cache mode",
				http.StatusBadRequest)
			return
		}

		if err != nil {
			http.Error(w, "Analytics unavailable",
				http.StatusServiceUnavailable)
			return
		}

		w.Header().Set(
			"Content-Type", "application/json",
		)

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	})

	server := &http.Server{
		Addr:              ":8081",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
	}

	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		t.Fatal(err)
	}

	serverErrors := make(chan error, 1)

	go func() {
		serverErrors <- server.Serve(listener)
	}()

	t.Log("HTTP cache experiment server started on port 8081")

	signalCtx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
	)
	defer stop()

	select {
	case <-signalCtx.Done():
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			t.Fatal(err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		t.Fatal(err)
	}
}
