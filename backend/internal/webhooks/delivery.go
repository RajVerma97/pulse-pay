package webhooks

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/RajVerma97/pulse-pay/internal/metrics"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Sender struct {
	db     *pgxpool.Pool
	repo   Repo
	client *http.Client
	busy   sync.Map // tenants currently being sent to
}

func NewSender(db *pgxpool.Pool) *Sender {
	return &Sender{db: db, client: &http.Client{Timeout: sendTimeout}}
}

// Run assumes a single worker process.
func (s *Sender) Run(ctx context.Context) {
	var wg sync.WaitGroup
	defer wg.Wait()
	lastPending := time.Time{}
	for {
		if time.Since(lastPending) >= 30*time.Second {
			if count, err := s.repo.CountPending(ctx, s.db); err == nil {
				metrics.WebhookPendingEvents.Set(float64(count))
			}
			lastPending = time.Now()
		}
		endpoints, err := s.repo.DueEndpoints(ctx, s.db)
		if err != nil && ctx.Err() == nil {
			log.Printf("webhooks: %v", err)
		}
		for _, ep := range endpoints {
			if _, running := s.busy.LoadOrStore(ep.Tenant, true); running {
				continue
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer s.busy.Delete(ep.Tenant)
				s.sendBatch(ctx, ep)
			}()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

// sendBatch sends up to perTenant events at once for one tenant.
func (s *Sender) sendBatch(ctx context.Context, ep Endpoint) {
	events, err := s.repo.DueEvents(ctx, s.db, ep.Tenant, perTenant)
	if err != nil {
		log.Printf("webhooks: %v", err)
		return
	}
	var wg sync.WaitGroup
	for _, e := range events {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.deliver(ctx, ep, e)
		}()
	}
	wg.Wait()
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
		log.Printf("webhooks: save event %d: %v", e.ID, err)
	}
}

func (s *Sender) post(ctx context.Context, ep Endpoint, e Event) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep.URL, bytes.NewReader(e.Payload))
	if err != nil {
		return err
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
		return err
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("endpoint returned %d", res.StatusCode)
	}
	return nil
}
