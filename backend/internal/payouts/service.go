package payouts

import (
	"context"
	"encoding/json"

	"github.com/RajVerma97/pulse-pay/internal/idempotency"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// batchScope namespaces idempotency keys for batch uploads.
const batchScope = "payout_batch:"

type Service struct {
	db   *pgxpool.Pool
	repo Repo
	keys *idempotency.Service
}

func NewService(db *pgxpool.Pool) *Service {
	return &Service{db: db, keys: idempotency.NewService()}
}

// CreateBatch returns isNew = false for a retry, so the caller can discard the file.
func (s *Service) CreateBatch(ctx context.Context, tenantID, key, fileHash, path string) (res BatchResponse, isNew bool, err error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return res, false, err
	}
	defer tx.Rollback(ctx)

	scope := batchScope + tenantID
	saved, isNew, err := s.keys.Claim(ctx, tx, scope, key, fileHash)
	if err != nil {
		return res, false, err
	}
	if !isNew {
		err = json.Unmarshal(saved, &res)
		return res, false, err
	}

	if res.ID, err = s.repo.CreateBatch(ctx, tx, tenantID, path); err != nil {
		return res, false, err
	}
	if err := s.keys.Save(ctx, tx, scope, key, res); err != nil {
		return res, false, err
	}
	return res, true, tx.Commit(ctx)
}

func (s *Service) GetBatch(ctx context.Context, tenant string, id int64) (BatchProgress, error) {
	return s.repo.GetBatch(ctx, s.db, tenant, id)
}

func (s *Service) BatchErrors(ctx context.Context, id int64) (pgx.Rows, error) {
	return s.repo.BatchErrors(ctx, s.db, id)
}


func (s *Service) ListPayouts(ctx context.Context, tenant string, after int64, limit int) ([]PayoutItem, error) {
	return s.repo.ListPayouts(ctx, s.db, tenant, after, limit)
}