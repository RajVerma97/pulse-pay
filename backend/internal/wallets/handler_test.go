package wallets

import (
	"errors"
	"fmt"
	"testing"

	"github.com/RajVerma97/pulse-pay/internal/idempotency"
	"github.com/RajVerma97/pulse-pay/internal/metrics"
)

func TestTransferOutcome(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"conflict", idempotency.ErrConflict, metrics.TransferOutcomeConflict},
		{"wrapped conflict", fmt.Errorf("claim: %w", idempotency.ErrConflict), metrics.TransferOutcomeConflict},
		{"insufficient", ErrInsufficient, metrics.TransferOutcomeInsufficient},
		{"wrapped insufficient", fmt.Errorf("transfer: %w", ErrInsufficient), metrics.TransferOutcomeInsufficient},
		{"not found", ErrNotFound, metrics.TransferOutcomeNotFound},
		{"unexpected", errors.New("db down"), metrics.TransferOutcomeError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := transferOutcome(tc.err); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
