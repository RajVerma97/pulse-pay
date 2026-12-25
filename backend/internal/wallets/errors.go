package wallets

import (
	"net/http"

	"github.com/RajVerma97/pulse-pay/internal/httpx"
)

var (
	ErrNotFound     = httpx.NewError(http.StatusNotFound, "ACCOUNT_NOT_FOUND", "account not found")
	ErrInsufficient = httpx.NewError(http.StatusUnprocessableEntity, "INSUFFICIENT_BALANCE", "insufficient balance")
)
