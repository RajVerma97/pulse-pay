package webhooks

import (
	"net/http"

	"github.com/RajVerma97/pulse-pay/internal/httpx"
	"github.com/RajVerma97/pulse-pay/internal/tenancy"
)

var (
	ErrTenantNotFound  = tenancy.ErrNotFound
	ErrEventNotFound   = httpx.NewError(http.StatusNotFound, "EVENT_NOT_FOUND", "failed event not found")
	ErrEventNotFailed  = httpx.NewError(http.StatusConflict, "EVENT_NOT_FAILED", "only failed events can be replayed")
	ErrEventSuperseded = httpx.NewError(http.StatusConflict, "EVENT_SUPERSEDED", "event superseded by a newer event for this payout; replay the latest event instead")
	ErrInvalidMode     = httpx.NewError(http.StatusBadRequest, "INVALID_MODE", "mode must be ok, error or delay")
	ErrInvalidStatus   = httpx.NewError(http.StatusBadRequest, "INVALID_STATUS", "status must be PENDING, DELIVERED or FAILED")
)
