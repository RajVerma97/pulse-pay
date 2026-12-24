package wallets

import (
	"net/http"

	"github.com/RajVerma97/pulse-pay/internal/httpx"
)

var (
	ErrNotFound     = &httpx.Error{Status: http.StatusNotFound, Code: "ACCOUNT_NOT_FOUND", Message: "account not found"}
	ErrInsufficient = &httpx.Error{Status: http.StatusUnprocessableEntity, Code: "INSUFFICIENT_BALANCE", Message: "insufficient balance"}
)