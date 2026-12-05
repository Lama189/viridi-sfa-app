package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	HTTPRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total number of HTTP requests.",
		},
		[]string{"method", "path", "status"},
	)

	HTTPRequestDurationSeconds = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request duration in seconds.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "path"},
	)

	ServiceOperationsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "service_operations_total",
			Help: "Total number of service operations.",
		},
		[]string{"entity", "action", "status"},
	)

	ServiceOperationDurationSeconds = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "service_operation_duration_seconds",
			Help:    "Service operation duration in seconds.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"entity", "action"},
	)
)

func ObserveOperation(entity, action string, start time.Time, err error) {
	status := "success"
	if err != nil {
		status = "error"
	}
	ServiceOperationsTotal.WithLabelValues(entity, action, status).Inc()
	ServiceOperationDurationSeconds.WithLabelValues(entity, action).Observe(time.Since(start).Seconds())
}
