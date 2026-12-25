package wallets

import (
	"context"
	"encoding/json"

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
		return 0, err
	}
	defer tx.Rollback(ctx)

	// The key, the money movement and the saved response commit together.
	scope := transferScope + from
	saved, isNew, err := s.keys.Claim(ctx, tx, scope, key, []any{from, to, amount})
	if err != nil {
		return 0, err
	}
	if !isNew { // retry: return the first result, move no money
		var res transferResponse
		if err := json.Unmarshal(saved, &res); err != nil {
			return 0, err
		}
		return res.ID, nil
	}

	balances, err := s.repo.LockBalances(ctx, tx, from, to)
	if err != nil {
		return 0, err
	}
	if len(balances) != 2 {
		return 0, ErrNotFound
	}
	if balances[from] < amount {
		return 0, ErrInsufficient
	}
	if err := s.repo.AddBalance(ctx, tx, from, -amount); err != nil {
		return 0, err
	}
	if err := s.repo.AddBalance(ctx, tx, to, amount); err != nil {
		return 0, err
	}
	id, err := s.repo.InsertTransfer(ctx, tx, from, to, amount)
	if err != nil {
		return 0, err
	}

	if err := s.keys.Save(ctx, tx, scope, key, transferResponse{ID: id}); err != nil {
		return 0, err
	}
	return id, tx.Commit(ctx)
}

func (s *Service) TotalBalance(ctx context.Context) (int64, error) {
	return s.repo.TotalBalance(ctx, s.db)
}
