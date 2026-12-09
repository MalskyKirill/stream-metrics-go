package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	signalCtx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	redisClient, err := NewRedisClient()

	if err != nil {
		return fmt.Errorf("Redis connection failed: %w", err)
	}

	defer func() {
		if err := redisClient.Close(); err != nil {
			log.Printf("Redis close error: %v", err)
		} else {
			log.Println("Redis connection closed")
		}
	}()

	log.Println("Redis connected successfully")

	stopPprof, err := startPprof()

	if err != nil {
		return fmt.Errorf("pprof startup failed: %w", err)
	}

	defer stopPprof()

	metricQueue := make(chan Metric, 1000)

	registerMetrics(metricQueue)

	workerDone := make(chan struct{})

	go func() {
		defer close(workerDone)

		processMetrics(metricQueue, redisClient)

		log.Println("Analytics worker stopped")
	}()

	mux := http.NewServeMux()

	mux.Handle(
		"GET /health",
		instrumentHandler("/health", healthHandler),
	)

	mux.Handle(
		"POST /analyze",
		instrumentHandler("/analyze", func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			analyzeHandler(w, r, metricQueue)
		}),
	)

	mux.Handle(
		"GET /latest",
		instrumentHandler("/latest", func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			latestHandler(w, r, redisClient)
		}),
	)

	mux.Handle(
		"GET /metrics",
		promhttp.Handler(),
	)

	server := &http.Server{
		Addr:              ":8080",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
	}

	serverErrors := make(chan error, 1)

	go func() {
		log.Println("Starting server on port 8080")

		serverErrors <- server.ListenAndServe()
	}()

	var serveErr error

	select {
	case <-signalCtx.Done():
		log.Println("Shutdown signal received")

	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			serveErr = err
		}
	}

	stop()

	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		server.Close()

		return fmt.Errorf("HTTP shutdown failed: %w", err)
	}

	log.Println("HTTP server stopped")

	log.Printf(
		"Draining metric queue: %d pending events",
		len(metricQueue),
	)

	close(metricQueue)

	drainCtx, drainCancel := context.WithTimeout(
		context.Background(),
		15*time.Second,
	)
	defer drainCancel()

	select {
	case <-workerDone:
		log.Println("All queued metrics processed")

	case <-drainCtx.Done():
		return fmt.Errorf("worker shutdown timeout")
	}

	if serveErr != nil {
		return serveErr
	}

	log.Println("Graceful shutdown completed")

	return nil
}

func healthHandler(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.WriteHeader(http.StatusOK)
	fmt.Fprintln(w, "OK")
}
