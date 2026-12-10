package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"math"
	"net/http"

	"github.com/redis/go-redis/v9"
)

const MaxRPS = 1_000_000_000

func analyzeHandler(w http.ResponseWriter,
	r *http.Request,
	queue chan<- Metric) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)

	var request MetricRequest

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	err := decoder.Decode(&request)

	if err != nil {
		var maxBytesErr *http.MaxBytesError

		if errors.As(err, &maxBytesErr) {
			http.Error(w, "Request too large",
				http.StatusRequestEntityTooLarge)
			return
		}

		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if decoder.Decode(new(any)) != io.EOF {
		http.Error(w, "Expected a single JSON object",
			http.StatusBadRequest)
		return
	}

	if request.CPU == nil || request.RPS == nil {
		http.Error(w, "CPU и RPS обязательны",
			http.StatusBadRequest)
		return
	}

	metric := Metric{
		Timestamp: request.Timestamp,
		CPU:       *request.CPU,
		RPS:       *request.RPS,
	}

	if metric.CPU < 0 || metric.CPU > 100 {
		http.Error(w, "CPU должен быть в диапазоне от 0 до 100",
			http.StatusBadRequest)
		return
	}

	if math.IsNaN(metric.RPS) ||
		math.IsInf(metric.RPS, 0) ||
		metric.RPS < 0 ||
		metric.RPS > MaxRPS {

		http.Error(
			w,
			"RPS должен быть в диапазоне от 0 до 1000000000",
			http.StatusBadRequest,
		)
		return
	}

	if metric.Timestamp.IsZero() {
		http.Error(w, "Timestamp не должен быть нулевым",
			http.StatusBadRequest)
		return
	}

	select {
	case queue <- metric:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)

		response := map[string]string{
			"status": "accepted",
		}

		if err := json.NewEncoder(w).Encode(response); err != nil {
			log.Printf("Failed to encode response: %v", err)
		}

	default:
		http.Error(
			w,
			"Metric queue is full",
			http.StatusServiceUnavailable,
		)
	}
}

func latestHandler(
	w http.ResponseWriter,
	r *http.Request,
	client *redis.Client,
) {
	data, err := GetLatestAnalytics(
		r.Context(),
		client,
	)

	if errors.Is(err, redis.Nil) {
		redisOperations.WithLabelValues(
			"get", "miss",
		).Inc()

		http.Error(
			w,
			"Analytics not available yet",
			http.StatusNotFound,
		)
		return
	}

	if err != nil {
		redisOperations.WithLabelValues(
			"get", "error",
		).Inc()

		log.Printf("Redis read error: %v", err)

		http.Error(
			w,
			"Cache unavailable",
			http.StatusServiceUnavailable,
		)
		return
	}

	redisOperations.WithLabelValues(
		"get", "hit",
	).Inc()

	w.Header().Set(
		"Content-Type",
		"application/json",
	)

	w.WriteHeader(http.StatusOK)

	if _, err := w.Write(data); err != nil {
		log.Printf("Response write error: %v", err)
	}
}
