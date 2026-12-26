// Package tenancy centralizes tenant/account validation so every endpoint
// treats unknown tenant IDs the same way.
package tenancy

import (
	"context"
	"fmt"
	"net/http"

	"github.com/RajVerma97/pulse-pay/internal/httpx"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound is returned when a tenant/account ID is not a known account.
var ErrNotFound = httpx.NewError(http.StatusNotFound, "TENANT_NOT_FOUND", "tenant not found")

// Exists reports whether tenant is a known account ID.
func Exists(ctx context.Context, db *pgxpool.Pool, tenant string) (bool, error) {
	var exists bool
	if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id = $1)`, tenant).Scan(&exists); err != nil {
		return false, fmt.Errorf("check tenant: %w", err)
	}
	return exists, nil
}
