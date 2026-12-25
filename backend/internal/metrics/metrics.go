// Package metrics exposes the Prometheus collectors for the API and worker.
package metrics

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Registry is process-local. The API serves it on /metrics; the worker serves
// its own copy on WORKER_METRICS_PORT.
var Registry = prometheus.NewRegistry()

// Fixed, low-cardinality label values used across the metrics.
const (
	TransferOutcomeSuccess      = "success"
	TransferOutcomeBadRequest   = "bad_request"
	TransferOutcomeConflict     = "conflict"
	TransferOutcomeInsufficient = "insufficient"
	TransferOutcomeNotFound     = "not_found"
	TransferOutcomeError        = "error"

	WebhookOutcomeDelivered = "delivered"
	WebhookOutcomeRetry     = "retry"
	WebhookOutcomeFailed    = "failed"

	RouteUnmatched = "unmatched"
)

var (
	HTTPRequestsTotal = promauto.With(Registry).NewCounterVec(prometheus.CounterOpts{
		Namespace: "pulsepay",
		Name:      "http_requests_total",
		Help:      "HTTP requests handled, by method, route and status.",
	}, []string{"method", "route", "status"})

	HTTPRequestDuration = promauto.With(Registry).NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "pulsepay",
		Name:      "http_request_duration_seconds",
		Help:      "HTTP request latency in seconds.",
		Buckets:   prometheus.DefBuckets,
	}, []string{"method", "route"})

	TransfersTotal = promauto.With(Registry).NewCounterVec(prometheus.CounterOpts{
		Namespace: "pulsepay",
		Name:      "transfers_total",
		Help:      "Wallet transfer attempts, by outcome.",
	}, []string{"outcome"})

	PayoutBatchesCreatedTotal = promauto.With(Registry).NewCounter(prometheus.CounterOpts{
		Namespace: "pulsepay",
		Name:      "payout_batches_created_total",
		Help:      "Payout batches accepted for ingestion.",
	})

	PayoutBatchesCompletedTotal = promauto.With(Registry).NewCounter(prometheus.CounterOpts{
		Namespace: "pulsepay",
		Name:      "payout_batches_completed_total",
		Help:      "Payout batches completely ingested.",
	})

	PayoutBatchesFailedTotal = promauto.With(Registry).NewCounter(prometheus.CounterOpts{
		Namespace: "pulsepay",
		Name:      "payout_batches_failed_total",
		Help:      "Payout batches that could not be opened or ingested.",
	})

	PayoutRowsProcessedTotal = promauto.With(Registry).NewCounter(prometheus.CounterOpts{
		Namespace: "pulsepay",
		Name:      "payout_rows_processed_total",
		Help:      "CSV rows committed from payout batches.",
	})

	PayoutRowErrorsTotal = promauto.With(Registry).NewCounter(prometheus.CounterOpts{
		Namespace: "pulsepay",
		Name:      "payout_row_errors_total",
		Help:      "CSV rows rejected as invalid.",
	})

	PayoutsSettledTotal = promauto.With(Registry).NewCounter(prometheus.CounterOpts{
		Namespace: "pulsepay",
		Name:      "payouts_settled_total",
		Help:      "Payouts settled successfully.",
	})

	PayoutsFailedTotal = promauto.With(Registry).NewCounterVec(prometheus.CounterOpts{
		Namespace: "pulsepay",
		Name:      "payouts_failed_total",
		Help:      "Payouts that failed settlement, by reason.",
	}, []string{"reason"})

	WebhookAttemptsTotal = promauto.With(Registry).NewCounterVec(prometheus.CounterOpts{
		Namespace: "pulsepay",
		Name:      "webhook_delivery_attempts_total",
		Help:      "Webhook delivery attempts, by outcome (delivered, retry, failed).",
	}, []string{"outcome"})

	WebhookDeliveryDuration = promauto.With(Registry).NewHistogram(prometheus.HistogramOpts{
		Namespace: "pulsepay",
		Name:      "webhook_delivery_duration_seconds",
		Help:      "Webhook HTTP delivery latency in seconds.",
		Buckets:   []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
	})

	WebhookPendingEvents = promauto.With(Registry).NewGauge(prometheus.GaugeOpts{
		Namespace: "pulsepay",
		Name:      "webhook_events_pending",
		Help:      "Webhook events waiting to be delivered.",
	})
)

// Handler returns the Prometheus HTTP handler for Registry.
func Handler() http.Handler {
	return promhttp.HandlerFor(Registry, promhttp.HandlerOpts{
		Timeout: 5 * time.Second,
	})
}
