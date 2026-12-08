package main

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var httpRequests = prometheus.NewCounterVec(
	prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "Total number of HTTP requests",
	},
	[]string{"route", "method", "code"},
)

var httpDuration = prometheus.NewHistogramVec(
	prometheus.HistogramOpts{
		Name: "http_request_duration_seconds",
		Help: "HTTP request duration in seconds",
		Buckets: []float64{
			0.001,
			0.005,
			0.01,
			0.025,
			0.05,
			0.1,
			0.25,
			0.5,
			1,
		},
	},
	[]string{"route"},
)

var metricsProcessed = prometheus.NewCounter(
	prometheus.CounterOpts{
		Name: "metrics_processed_total",
		Help: "Total number of processed metrics",
	},
)

var metricsAnalyzed = prometheus.NewCounter(
	prometheus.CounterOpts{
		Name: "metrics_analyzed_total",
		Help: "Total number of metrics analyzed for anomalies",
	},
)

var anomaliesTotal = prometheus.NewCounter(
	prometheus.CounterOpts{
		Name: "anomalies_total",
		Help: "Total number of anomalous events",
	},
)

var rollingAverageCPU = prometheus.NewGauge(
	prometheus.GaugeOpts{
		Name: "rolling_average_cpu",
		Help: "Rolling average CPU percentage",
	},
)

var rollingAverageRPS = prometheus.NewGauge(
	prometheus.GaugeOpts{
		Name: "rolling_average_rps",
		Help: "Rolling average of incoming RPS values",
	},
)

var redisOperations = prometheus.NewCounterVec(
	prometheus.CounterOpts{
		Name: "redis_operations_total",
		Help: "Total Redis operations by result",
	},
	[]string{"operation", "result"},
)

func registerMetrics(queue <-chan Metric) {
	prometheus.MustRegister(
		httpRequests,
		httpDuration,
		metricsProcessed,
		metricsAnalyzed,
		anomaliesTotal,
		rollingAverageCPU,
		rollingAverageRPS,
		redisOperations,
	)

	prometheus.MustRegister(
		prometheus.NewGaugeFunc(
			prometheus.GaugeOpts{
				Name: "metric_queue_size",
				Help: "Current number of metrics in queue",
			},
			func() float64 {
				return float64(len(queue))
			},
		),
	)
}

func instrumentHandler(
	route string,
	handler http.HandlerFunc,
) http.Handler {
	counter := httpRequests.MustCurryWith(
		prometheus.Labels{
			"route": route,
		},
	)

	duration := httpDuration.MustCurryWith(
		prometheus.Labels{
			"route": route,
		},
	)

	return promhttp.InstrumentHandlerDuration(
		duration,
		promhttp.InstrumentHandlerCounter(
			counter,
			handler,
		),
	)
}
