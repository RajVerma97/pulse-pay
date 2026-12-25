package webhooks

import (
	"net/http"

	"github.com/RajVerma97/pulse-pay/internal/httpx"
)

var (
	ErrEventNotFound = httpx.NewError(http.StatusNotFound, "EVENT_NOT_FOUND", "failed event not found")
	ErrInvalidMode   = httpx.NewError(http.StatusBadRequest, "INVALID_MODE", "mode must be ok, error or delay")
	ErrInvalidStatus = httpx.NewError(http.StatusBadRequest, "INVALID_STATUS", "status must be PENDING, DELIVERED or FAILED")
)
