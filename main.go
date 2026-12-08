package main

import (
	"fmt"
	"log"
	"net/http"
	"time"
)

func main() {
	redisClient, err := NewRedisClient()

	if err != nil {
		log.Fatalf("Redis connection failed: %v", err)
	}

	defer redisClient.Close()

	log.Println("Redis connected successfully")

	metricQueue := make(chan Metric, 1000)

	go processMetrics(metricQueue, redisClient)

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", healthHandler)

	mux.HandleFunc("POST /analyze", func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		analyzeHandler(w, r, metricQueue)
	})

	mux.HandleFunc("GET /latest", func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		latestHandler(w, r, redisClient)
	})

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
