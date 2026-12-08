package main

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	redisClient, err := NewRedisClient()

	if err != nil {
		log.Fatalf("Redis connection failed: %v", err)
	}

	defer redisClient.Close()

	log.Println("Redis connected successfully")

	metricQueue := make(chan Metric, 1000)

	registerMetrics(metricQueue)

	go processMetrics(metricQueue, redisClient)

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

	log.Println("Server started on port 8080")

	log.Fatal(server.ListenAndServe())
}

func healthHandler(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.WriteHeader(http.StatusOK)
	fmt.Fprintln(w, "OK")
}
