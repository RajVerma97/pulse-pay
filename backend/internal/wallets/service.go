package wallets

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/RajVerma97/pulse-pay/internal/idempotency"
	"github.com/jackc/pgx/v5/pgxpool"
)

// transferScope namespaces idempotency keys for transfers.
const transferScope = "transfer:"

type Service struct {
	db   *pgxpool.Pool
	repo Repo
	keys *idempotency.Service
}

func NewService(db *pgxpool.Pool) *Service {
	return &Service{db: db, keys: idempotency.NewService()}
}

func (s *Service) Transfer(ctx context.Context, key, from, to string, amount int64) (int64, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin transfer transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	// The key, the money movement and the saved response commit together.
	scope := transferScope + from
	saved, isNew, err := s.keys.Claim(ctx, tx, scope, key, []any{from, to, amount})
	if err != nil {
		return 0, fmt.Errorf("claim transfer idempotency key: %w", err)
	}
	if !isNew { // retry: return the first result, move no money
		var res transferResponse
		if err := json.Unmarshal(saved, &res); err != nil {
			return 0, fmt.Errorf("decode saved transfer response: %w", err)
		}
		return res.ID, nil
	}

	balances, err := s.repo.LockBalances(ctx, tx, from, to)
	if err != nil {
		return 0, fmt.Errorf("lock transfer accounts: %w", err)
	}
	if len(balances) != 2 {
		return 0, ErrNotFound
	}
	if balances[from] < amount {
		return 0, ErrInsufficient
	}
	if err := s.repo.AddBalance(ctx, tx, from, -amount); err != nil {
		return 0, fmt.Errorf("debit sender account: %w", err)
	}
	if err := s.repo.AddBalance(ctx, tx, to, amount); err != nil {
		return 0, fmt.Errorf("credit recipient account: %w", err)
	}
	id, err := s.repo.InsertTransfer(ctx, tx, from, to, amount)
	if err != nil {
		return 0, fmt.Errorf("insert transfer: %w", err)
	}

	if err := s.keys.Save(ctx, tx, scope, key, transferResponse{ID: id}); err != nil {
		return 0, fmt.Errorf("save transfer idempotency response: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit transfer transaction: %w", err)
	}
	return id, nil
}

func (s *Service) TotalBalance(ctx context.Context) (int64, error) {
	total, err := s.repo.TotalBalance(ctx, s.db)
	if err != nil {
		return 0, fmt.Errorf("query total balance: %w", err)
	}
	return total, nil
}
