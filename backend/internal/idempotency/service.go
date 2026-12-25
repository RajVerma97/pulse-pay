package idempotency

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

var ErrConflict = errors.New("idempotency key reused with a different payload")

type Service struct {
	repo Repo
}

func NewService() *Service {
	return &Service{}
}

// Claim reserves an idempotency key inside the caller's transaction, so the
// key commits or rolls back together with the work it protects.
//
// It returns isNew = true if the caller should do the work, or the saved
// response if this is a retry.
func (s *Service) Claim(ctx context.Context, tx pgx.Tx, scope, key string, payload any) (saved []byte, isNew bool, err error) {
	// Fingerprint the payload to detect a key reused for a different request.
	hash, err := hashPayload(payload)
	if err != nil {
		return nil, false, err
	}

	// The primary key lets only one request claim a key. A concurrent
	// duplicate blocks here until the first transaction finishes.
	isNew, err = s.repo.Insert(ctx, tx, scope, key, hash)
	if err != nil || isNew {
		return nil, isNew, err
	}

	// The key already exists, so this is a retry or a misuse of the key.
	oldHash, saved, err := s.repo.Get(ctx, tx, scope, key)
	if err != nil {
		return nil, false, err
	}
	if oldHash != hash {
		return nil, false, ErrConflict // same key, different payload
	}
	return saved, false, nil
}

func (s *Service) Save(ctx context.Context, tx pgx.Tx, scope, key string, response any) error {
	body, err := json.Marshal(response)
	if err != nil {
		return err
	}
	return s.repo.SetResponse(ctx, tx, scope, key, body)
}

func hashPayload(payload any) (string, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}
