package main

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics holds all Prometheus metrics
type Metrics struct {
	RequestsTotal     *prometheus.CounterVec
	RequestDuration   *prometheus.HistogramVec
	ActiveConnections *prometheus.GaugeVec
	CircuitBreakerState *prometheus.GaugeVec
	RateLimitHits     *prometheus.CounterVec
	BackendHealth     *prometheus.GaugeVec
}

// NewMetrics creates and registers Prometheus metrics
func NewMetrics() *Metrics {
	metrics := &Metrics{
		RequestsTotal: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Name: "gateway_requests_total",
				Help: "Total number of requests processed by the gateway",
			},
			[]string{"method", "path", "status_code", "service"},
		),
		RequestDuration: prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Name:    "gateway_request_duration_seconds",
				Help:    "Request duration in seconds",
				Buckets: prometheus.DefBuckets,
			},
			[]string{"method", "path", "service"},
		),
		ActiveConnections: prometheus.NewGaugeVec(
			prometheus.GaugeOpts{
				Name: "gateway_active_connections",
				Help: "Number of active connections to backends",
			},
			[]string{"backend"},
		),
		CircuitBreakerState: prometheus.NewGaugeVec(
			prometheus.GaugeOpts{
				Name: "gateway_circuit_breaker_state",
				Help: "Circuit breaker state (0=closed, 1=open, 2=half-open)",
			},
			[]string{"service"},
		),
		RateLimitHits: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Name: "gateway_rate_limit_hits_total",
				Help: "Total number of rate limit hits",
			},
			[]string{"key_type"},
		),
		BackendHealth: prometheus.NewGaugeVec(
			prometheus.GaugeOpts{
				Name: "gateway_backend_health",
				Help: "Backend health status (1=healthy, 0=unhealthy)",
			},
			[]string{"backend", "service"},
		),
	}

	// Register metrics
	prometheus.MustRegister(
		metrics.RequestsTotal,
		metrics.RequestDuration,
		metrics.ActiveConnections,
		metrics.CircuitBreakerState,
		metrics.RateLimitHits,
		metrics.BackendHealth,
	)

	return metrics
}

// MetricsMiddleware creates a middleware that records metrics
func (m *Metrics) MetricsMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			// Create a response writer that captures the status code
			rw := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}

			// Process request
			next.ServeHTTP(rw, r)

			// Record metrics
			duration := time.Since(start).Seconds()
			statusCode := strconv.Itoa(rw.statusCode)

			// Extract service name from context if available
			serviceName := "unknown"
			if claims, ok := GetClaimsFromContext(r); ok {
				serviceName = claims.Username // or any other identifier
	}

			m.RequestsTotal.WithLabelValues(
				r.Method,
				r.URL.Path,
				statusCode,
				serviceName,
			).Inc()

			m.RequestDuration.WithLabelValues(
				r.Method,
				r.URL.Path,
				serviceName,
			).Observe(duration)
		})
	}
}

// responseWriter wraps http.ResponseWriter to capture status code
type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

// UpdateBackendHealth updates backend health metrics
func (m *Metrics) UpdateBackendHealth(backend, service string, healthy bool) {
	value := 0.0
	if healthy {
		value = 1.0
	}
	m.BackendHealth.WithLabelValues(backend, service).Set(value)
}

// UpdateCircuitBreakerState updates circuit breaker state metrics
func (m *Metrics) UpdateCircuitBreakerState(service string, state CircuitState) {
	m.CircuitBreakerState.WithLabelValues(service).Set(float64(state))
}

// RecordRateLimitHit records a rate limit hit
func (m *Metrics) RecordRateLimitHit(keyType string) {
	m.RateLimitHits.WithLabelValues(keyType).Inc()
}

// UpdateActiveConnections updates active connection count
func (m *Metrics) UpdateActiveConnections(backend string, count int) {
	m.ActiveConnections.WithLabelValues(backend).Set(float64(count))
}

// MetricsHandler returns the Prometheus metrics handler
func MetricsHandler() http.Handler {
	return promhttp.Handler()
}