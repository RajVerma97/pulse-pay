package wallets

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	db   *pgxpool.Pool
	repo Repo
}

func NewService(db *pgxpool.Pool) *Service {
	return &Service{db: db}
}

func (s *Service) Transfer(ctx context.Context, from, to string, amount int64) (int64, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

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
	return id, tx.Commit(ctx)
}
