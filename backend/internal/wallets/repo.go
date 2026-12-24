package wallets

import (
	"context"

	"github.com/jackc/pgx/v5"
)

type Repo struct{}

// LockBalances locks both accounts in ID order to avoid deadlocks
func (Repo) LockBalances(ctx context.Context, tx pgx.Tx, a, b string) (map[string]int64, error) {
	rows, err := tx.Query(ctx, `SELECT id, balance_cents FROM accounts
		WHERE id IN ($1, $2) ORDER BY id FOR UPDATE`, a, b)
	if err != nil {
		return nil, err
	}
	var id string
	var balance int64
	balances := map[string]int64{}
	_, err = pgx.ForEachRow(rows, []any{&id, &balance}, func() error {
		balances[id] = balance
		return nil
	})
	return balances, err
}

func (Repo) AddBalance(ctx context.Context, tx pgx.Tx, id string, delta int64) error {
	_, err := tx.Exec(ctx,
		`UPDATE accounts SET balance_cents = balance_cents + $1 WHERE id = $2`, delta, id)
	return err
}

func (Repo) InsertTransfer(ctx context.Context, tx pgx.Tx, from, to string, amount int64) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `INSERT INTO transfers (from_account, to_account, amount_cents)
		VALUES ($1, $2, $3) RETURNING id`, from, to, amount).Scan(&id)
	return id, err
}