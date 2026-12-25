package idempotency

import (
	"context"

	"github.com/jackc/pgx/v5"
)

type Repo struct{}

// Insert returns false if the key already exists.
func (Repo) Insert(ctx context.Context, tx pgx.Tx, scope, key, hash string) (bool, error) {
	tag, err := tx.Exec(ctx, `INSERT INTO idempotency_keys (scope, key, request_hash)
		VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, scope, key, hash)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (Repo) Get(ctx context.Context, tx pgx.Tx, scope, key string) (hash string, response []byte, err error) {
	err = tx.QueryRow(ctx, `SELECT request_hash, response_body FROM idempotency_keys
		WHERE scope = $1 AND key = $2`, scope, key).Scan(&hash, &response)
	return
}

func (Repo) SetResponse(ctx context.Context, tx pgx.Tx, scope, key string, response []byte) error {
	_, err := tx.Exec(ctx, `UPDATE idempotency_keys SET response_body = $1
		WHERE scope = $2 AND key = $3`, response, scope, key)
	return err
}
