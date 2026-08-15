// Package metrics provides Prometheus collectors for the Management Harness.
package metrics

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// MetricsCollector records request, token, cost, and threat metrics.
type MetricsCollector struct {
	requestsTotal   *prometheus.CounterVec
	requestDuration *prometheus.HistogramVec
	tokensTotal     *prometheus.CounterVec
	costTotal       *prometheus.CounterVec
	threatsDetected *prometheus.CounterVec
	cacheHits       *prometheus.CounterVec
}

// NewMetricsCollector constructs a MetricsCollector and registers its metrics.
func NewMetricsCollector() *MetricsCollector {
	return &MetricsCollector{
		requestsTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Namespace: "harness",
			Subsystem: "proxy",
			Name:      "requests_total",
			Help:      "Total number of proxied requests.",
		}, []string{"provider", "model", "status"}),

		requestDuration: promauto.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "harness",
			Subsystem: "proxy",
			Name:      "request_duration_seconds",
			Help:      "Latency of proxied requests.",
			Buckets:   prometheus.DefBuckets,
		}, []string{"provider", "model", "status"}),

		tokensTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Namespace: "harness",
			Subsystem: "proxy",
			Name:      "tokens_total",
			Help:      "Total tokens processed.",
		}, []string{"provider", "model", "token_type"}),

		costTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Namespace: "harness",
			Subsystem: "budget",
			Name:      "cost_total_usd",
			Help:      "Total estimated cost in USD.",
		}, []string{"user_id", "team_id", "provider"}),

		threatsDetected: promauto.NewCounterVec(prometheus.CounterOpts{
			Namespace: "harness",
			Subsystem: "guardian",
			Name:      "threats_detected_total",
			Help:      "Total threats detected by the guardian.",
		}, []string{"threat_type", "severity"}),

		cacheHits: promauto.NewCounterVec(prometheus.CounterOpts{
			Namespace: "harness",
			Subsystem: "cache",
			Name:      "cache_hits_total",
			Help:      "Total cache hits/misses.",
		}, []string{"result"}),
	}
}

// RecordRequest records request count and latency.
func (m *MetricsCollector) RecordRequest(provider, model, status string, duration time.Duration) {
	m.requestsTotal.WithLabelValues(provider, model, status).Inc()
	m.requestDuration.WithLabelValues(provider, model, status).Observe(duration.Seconds())
}

// RecordTokens records token usage.
func (m *MetricsCollector) RecordTokens(provider, model, tokenType string, count int) {
	m.tokensTotal.WithLabelValues(provider, model, tokenType).Add(float64(count))
}

// RecordCost records cost in USD.
func (m *MetricsCollector) RecordCost(userID, teamID, provider string, cost float64) {
	m.costTotal.WithLabelValues(userID, teamID, provider).Add(cost)
}

// RecordThreat records a detected threat.
func (m *MetricsCollector) RecordThreat(threatType string, severity string) {
	m.threatsDetected.WithLabelValues(threatType, severity).Inc()
}

// RecordCache records a cache hit/miss.
func (m *MetricsCollector) RecordCache(result string) {
	m.cacheHits.WithLabelValues(result).Inc()
}

// Handler returns the Prometheus metrics HTTP handler.
func (m *MetricsCollector) Handler() http.Handler {
	return promhttp.Handler()
}
