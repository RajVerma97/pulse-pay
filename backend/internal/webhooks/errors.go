package webhooks

import (
	"net/http"

	"github.com/RajVerma97/pulse-pay/internal/httpx"
)

var (
	ErrEventNotFound = &httpx.Error{Status: http.StatusNotFound, Code: "EVENT_NOT_FOUND", Message: "failed event not found"}
	ErrInvalidMode   = &httpx.Error{Status: http.StatusBadRequest, Code: "INVALID_MODE", Message: "mode must be ok, error or delay"}
)