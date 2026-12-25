package settle

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/RajVerma97/pulse-pay/internal/metrics"
	"github.com/RajVerma97/pulse-pay/internal/payouts"
	"github.com/RajVerma97/pulse-pay/internal/wallets"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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
		if !errors.Is(err, pgx.ErrNoRows) {
			log.Printf("settle: %v", err)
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
		return err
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
		return err
	}

	balances, err := s.wallets.LockAccounts(ctx, tx, tenant, recipient, escrowAccount)
	if err != nil {
		return err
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
			return err
		}
		if err := s.wallets.AddBalance(ctx, tx, recipient, amount-fee); err != nil {
			return err
		}
		if err := s.wallets.AddBalance(ctx, tx, escrowAccount, fee); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(ctx, `UPDATE payouts SET status = $1 WHERE id = $2`, status, id); err != nil {
		return err
	}
	event := map[string]any{"payout_id": id, "external_ref": ref, "status": status, "reason": reason}
	if _, err := tx.Exec(ctx, `INSERT INTO webhook_events (tenant_id, payout_id, payload)
		VALUES ($1, $2, $3)`, tenant, id, event); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if status == payouts.PayoutSettled {
		metrics.PayoutsSettledTotal.Inc()
	} else {
		metrics.PayoutsFailedTotal.WithLabelValues(string(reason)).Inc()
	}
	return nil
}
