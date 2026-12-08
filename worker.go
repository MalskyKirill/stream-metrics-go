package main

import (
	"log"
	"os"

	"github.com/redis/go-redis/v9"
)

func processMetrics(
	queue <-chan Metric,
	client *redis.Client,
) {
	window := NewSlidingWindow()

	instance, err := os.Hostname()
	if err != nil {
		instance = "unknown"
	}

	log.Println("Analytics worker started")

	for metric := range queue {

		if window.IsFull() {
			metricsAnalyzed.Inc()

			avgCPU := window.AverageCPU()
			avgRPS := window.AverageRPS()

			stdCPU, stdRPS := window.StdDev()

			cpuScore := calculateZScore(
				metric.CPU,
				avgCPU,
				stdCPU,
			)

			rpsScore := calculateZScore(
				metric.RPS,
				avgRPS,
				stdRPS,
			)

			result := AnalyticsResult{
				Metric:     metric,
				AvgCPU:     avgCPU,
				AvgRPS:     avgRPS,
				StdCPU:     stdCPU,
				StdRPS:     stdRPS,
				CPUScore:   cpuScore,
				RPSScore:   rpsScore,
				WindowSize: window.Len(),
				Instance:   instance,
			}

			if err := SaveAnalytics(
				client, result,
			); err != nil {
				redisOperations.WithLabelValues(
					"set", "error",
				).Inc()

				log.Printf("Redis save error: %v", err)
			} else {
				redisOperations.WithLabelValues(
					"set", "success",
				).Inc()
			}

			if cpuScore.Anomaly || rpsScore.Anomaly {
				anomaliesTotal.Inc()

				log.Printf(
					"Anomaly detected: CPU=%.2f, RPS=%.2f, "+
						"CPUScore=%+v, RPSScore=%+v",
					metric.CPU,
					metric.RPS,
					cpuScore,
					rpsScore,
				)
			}

		} else {
			log.Printf(
				"Analytics warmup: %d/%d",
				window.Len()+1,
				WindowSize,
			)
		}

		window.Add(metric)

		rollingAverageCPU.Set(window.AverageCPU())
		rollingAverageRPS.Set(window.AverageRPS())

		metricsProcessed.Inc()
	}
}
