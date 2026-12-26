package settle

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/RajVerma97/pulse-pay/internal/logger"
	"github.com/RajVerma97/pulse-pay/internal/metrics"
	"github.com/RajVerma97/pulse-pay/internal/payouts"
	"github.com/RajVerma97/pulse-pay/internal/wallets"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

type Settler struct {
	db      *pgxpool.Pool
	wallets wallets.Repo
}

func NewSettler(db *pgxpool.Pool) *Settler { return &Settler{db: db} }

func (s *Settler) Run(ctx context.Context) {
	for ctx.Err() == nil {
		err := s.settleNext(ctx)
		if err == nil {
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
			logger.Error("settle iteration failed", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(pollInterval):
		}
	}
}

// settleNext pays or fails one payout in a single transaction.
func (s *Settler) settleNext(ctx context.Context) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin settle transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	var id, amount int64
	var tenant, ref, recipient string
	err = tx.QueryRow(ctx, `SELECT p.id, p.tenant_id, p.external_ref,
			p.recipient_account_id, p.amount_cents
		FROM payouts p JOIN payout_batches b ON b.id = p.batch_id
		WHERE p.status = 'CREATED' AND b.status = 'COMPLETED'
		ORDER BY p.id LIMIT 1
		FOR UPDATE OF p SKIP LOCKED`).Scan(&id, &tenant, &ref, &recipient, &amount)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		return fmt.Errorf("find next payout: %w", err)
	}

	balances, err := s.wallets.LockAccounts(ctx, tx, tenant, recipient, escrowAccount)
	if err != nil {
		return fmt.Errorf("lock settlement accounts: %w", err)
	}

	status, reason := payouts.PayoutSettled, ReasonNone
	_, found := balances[recipient]
	switch {
	case !found || recipient == tenant || recipient == escrowAccount:
		status, reason = payouts.PayoutFailed, ReasonInvalidRecipient
	case balances[tenant] < amount:
		status, reason = payouts.PayoutFailed, ReasonInsufficientBalance
	}
	if status == payouts.PayoutSettled {
		fee := amount / feeDivisor
		if err := s.wallets.AddBalance(ctx, tx, tenant, -amount); err != nil {
			return fmt.Errorf("debit tenant account: %w", err)
		}
		if err := s.wallets.AddBalance(ctx, tx, recipient, amount-fee); err != nil {
			return fmt.Errorf("credit recipient account: %w", err)
		}
		if err := s.wallets.AddBalance(ctx, tx, escrowAccount, fee); err != nil {
			return fmt.Errorf("credit fee escrow: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `UPDATE payouts SET status = $1, settled_at = now(), reason = $2 WHERE id = $3`,
		status, string(reason), id); err != nil {
		return fmt.Errorf("update payout %d status: %w", id, err)
	}
	event := map[string]any{
		"payout_id":    id,
		"external_ref": ref,
		"status":       status,
		"reason":       reason,
		"occurred_at":  time.Now().UTC(),
	}
	if _, err := tx.Exec(ctx, `INSERT INTO webhook_events (tenant_id, payout_id, payload)
		VALUES ($1, $2, $3)`, tenant, id, event); err != nil {
		return fmt.Errorf("insert payout %d webhook event: %w", id, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit settle transaction: %w", err)
	}
	if status == payouts.PayoutSettled {
		metrics.PayoutsSettledTotal.Inc()
	} else {
		metrics.PayoutsFailedTotal.WithLabelValues(string(reason)).Inc()
	}
	logger.Debug("payout settled",
		zap.Int64("payout_id", id),
		zap.String("tenant", tenant),
		zap.String("status", string(status)),
	)
	return nil
}
