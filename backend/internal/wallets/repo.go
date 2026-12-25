package wallets

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repo struct{}

// LockBalances locks both accounts in ID order to avoid deadlocks
// LockBalances reads and locks the sender's and receiver's accounts.
//
// Why it's needed:
// The service checks the balance before debiting it. Nothing must change
// that balance between the check and the debit.
//
// Problems it solves:
//  1. Double spend: two requests read the same balance (100), both pass the
//     check for 80, and both try to spend it. With the lock, the second one
//     waits and then sees 20.
//  2. Deadlock: A->B locks A and B->A locks B, then each waits for the other.
//     Locking in ID order makes both lock A first.
//
// The locks are held until tx is committed or rolled back.
func (Repo) LockBalances(ctx context.Context, tx pgx.Tx, a, b string) (map[string]int64, error) {
	// Step 1: select both accounts.
	// ORDER BY id  = same lock order for every transfer (prevents deadlock).
	// FOR UPDATE   = lock the rows (prevents double spend).
	rows, err := tx.Query(ctx, `SELECT id, balance_cents FROM accounts
		WHERE id IN ($1, $2) ORDER BY id FOR UPDATE`, a, b)
	if err != nil {
		return nil, err
	}

	// Step 2: temporary variables, overwritten on every row.
	var id string
	var balance int64

	// Step 3: the map keeps every row, so the caller can look up by account ID.
	balances := map[string]int64{}

	// Step 4: for each row, copy the columns into id and balance, then save them.
	// ForEachRow also closes rows, freeing the connection for the next query.
	_, err = pgx.ForEachRow(rows, []any{&id, &balance}, func() error {
		balances[id] = balance
		return nil
	})

	// Step 5: return the balances. The caller must check err first, and
	// check that both accounts were found (len == 2).
	return balances, err
}

// LockAccounts locks accounts in ID order, the same order transfers use.
// NO KEY UPDATE doesn't block the foreign key checks made during ingestion.
func (Repo) LockAccounts(ctx context.Context, tx pgx.Tx, ids ...string) (map[string]int64, error) {
	rows, err := tx.Query(ctx, `SELECT id, balance_cents FROM accounts
		WHERE id = ANY($1) ORDER BY id FOR NO KEY UPDATE`, ids)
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

func (Repo) TotalBalance(ctx context.Context, db *pgxpool.Pool) (total int64, err error) {
	err = db.QueryRow(ctx, `SELECT COALESCE(SUM(balance_cents), 0)::bigint FROM accounts`).Scan(&total)
	return total, err
}
