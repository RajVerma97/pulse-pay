package webhooks

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/RajVerma97/pulse-pay/internal/logger"
	"github.com/RajVerma97/pulse-pay/internal/metrics"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

type Sender struct {
	db     *pgxpool.Pool
	repo   Repo
	client *http.Client
	busy   sync.Map // tenants currently being sent to
}

func NewSender(db *pgxpool.Pool) *Sender {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = 200
	transport.MaxIdleConnsPerHost = 100
	return &Sender{
		db:     db,
		client: &http.Client{Timeout: sendTimeout, Transport: transport},
	}
}

// Run assumes a single worker process.
func (s *Sender) Run(ctx context.Context) {
	var wg sync.WaitGroup
	defer wg.Wait()
	lastPending := time.Time{}
	for {
		if time.Since(lastPending) >= pendingRefresh {
			if count, err := s.repo.CountPending(ctx, s.db); err == nil {
				metrics.WebhookPendingEvents.Set(float64(count))
			} else if ctx.Err() == nil {
				logger.Error("count pending webhook events", err)
			}
			lastPending = time.Now()
		}
		endpoints, err := s.repo.DueEndpoints(ctx, s.db)
		if err != nil && ctx.Err() == nil {
			logger.Error("list due webhook tenants", err)
		}
		for _, ep := range endpoints {
			if _, running := s.busy.LoadOrStore(ep.Tenant, true); running {
				continue
			}
			wg.Add(1)
			go func(ep Endpoint) {
				defer wg.Done()
				defer s.busy.Delete(ep.Tenant)
				s.sendBatch(ctx, ep)
			}(ep)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pollInterval):
		}
	}
}

// sendBatch keeps draining batches for one tenant until there is nothing due
// right now, so healthy tenants aren't limited to one small batch per poll tick.
func (s *Sender) sendBatch(ctx context.Context, ep Endpoint) {
	for ctx.Err() == nil {
		events, err := s.repo.DueEvents(ctx, s.db, ep.Tenant, perTenant)
		if err != nil {
			if ctx.Err() == nil {
				logger.Error("list due webhook events", err, zap.String("tenant", ep.Tenant))
			}
			return
		}
		if len(events) == 0 {
			return
		}

		var wg sync.WaitGroup
		for _, e := range events {
			wg.Add(1)
			go func(e Event) {
				defer wg.Done()
				s.deliver(ctx, ep, e)
			}(e)
		}
		wg.Wait()

		if len(events) < perTenant {
			return // drained the currently due backlog
		}
	}
}

func (s *Sender) deliver(ctx context.Context, ep Endpoint, e Event) {
	start := time.Now()
	err := s.post(ctx, ep, e)
	if ctx.Err() != nil {
		return // shutting down: leave it pending
	}

	status, lastError, delay := StatusDelivered, "", time.Duration(0)
	attempts := e.Attempts + 1
	if err != nil {
		status, lastError = StatusPending, err.Error()
		delay = time.Second << attempts // 2s, 4s, 8s, 16s
		if attempts >= maxAttempts {
			status = StatusFailed
		}
	}

	outcome := metrics.WebhookOutcomeDelivered
	if err != nil {
		if status == StatusFailed {
			outcome = metrics.WebhookOutcomeFailed
		} else {
			outcome = metrics.WebhookOutcomeRetry
		}
	}
	metrics.WebhookAttemptsTotal.WithLabelValues(outcome).Inc()
	metrics.WebhookDeliveryDuration.Observe(time.Since(start).Seconds())

	if err := s.repo.SaveResult(ctx, s.db, e.ID, status, attempts, delay,
		lastError, time.Since(start)); err != nil {
		logger.Error("save webhook event result", err,
			zap.String("tenant", ep.Tenant),
			zap.Int64("event_id", e.ID),
		)
	}
}

func (s *Sender) post(ctx context.Context, ep Endpoint, e Event) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep.URL, bytes.NewReader(e.Payload))
	if err != nil {
		return fmt.Errorf("create webhook request: %w", err)
	}
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(ep.Secret))
	mac.Write([]byte(ts + "."))
	mac.Write(e.Payload)

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-PulsePay-Event-ID", strconv.FormatInt(e.ID, 10))
	req.Header.Set("X-PulsePay-Timestamp", ts)
	req.Header.Set("X-PulsePay-Signature", hex.EncodeToString(mac.Sum(nil)))

	res, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("deliver webhook: %w", err)
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("endpoint returned %d", res.StatusCode)
	}
	return nil
}
