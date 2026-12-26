package payouts

import (
	"context"
	"encoding/json"
	"fmt"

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

// TenantExists reports whether tenant is a known account ID.
func (s *Service) TenantExists(ctx context.Context, tenant string) (bool, error) {
	return s.repo.TenantExists(ctx, s.db, tenant)
}

// CreateBatch returns isNew = false for a retry, so the caller can discard the file.
func (s *Service) CreateBatch(ctx context.Context, tenantID, key, fileHash, path string) (res BatchResponse, isNew bool, err error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return res, false, fmt.Errorf("begin batch transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	exists, err := s.repo.TenantExistsTx(ctx, tx, tenantID)
	if err != nil {
		return res, false, err
	}
	if !exists {
		return res, false, ErrTenantNotFound
	}

	scope := batchScope + tenantID
	saved, isNew, err := s.keys.Claim(ctx, tx, scope, key, fileHash)
	if err != nil {
		return res, false, fmt.Errorf("claim batch idempotency key: %w", err)
	}
	if !isNew {
		if err := json.Unmarshal(saved, &res); err != nil {
			return res, false, fmt.Errorf("decode saved batch response: %w", err)
		}
		return res, false, nil
	}

	if res.ID, err = s.repo.CreateBatch(ctx, tx, tenantID, path); err != nil {
		return res, false, err
	}
	if err := s.keys.Save(ctx, tx, scope, key, res); err != nil {
		return res, false, fmt.Errorf("save batch idempotency response: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return res, false, fmt.Errorf("commit batch transaction: %w", err)
	}
	return res, true, nil
}

func (s *Service) GetBatch(ctx context.Context, tenant string, id int64) (BatchProgress, error) {
	return s.repo.GetBatch(ctx, s.db, tenant, id)
}

func (s *Service) BatchErrors(ctx context.Context, id int64) (pgx.Rows, error) {
	return s.repo.BatchErrors(ctx, s.db, id)
}

func (s *Service) ListPayouts(ctx context.Context, tenant string, after int64, limit int) ([]PayoutItem, error) {
	exists, err := s.repo.TenantExists(ctx, s.db, tenant)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrTenantNotFound
	}
	return s.repo.ListPayouts(ctx, s.db, tenant, after, limit)
}
