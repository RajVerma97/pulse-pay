package payouts

import (
	"net/http"

	"github.com/RajVerma97/pulse-pay/internal/httpx"
)

var (
	ErrTenantNotFound = httpx.NewError(http.StatusNotFound, "TENANT_NOT_FOUND", "tenant not found")
	ErrInvalidUpload  = httpx.NewError(http.StatusBadRequest, "INVALID_UPLOAD", "could not read the file")
	ErrFileTooLarge   = httpx.NewError(http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "upload exceeds the 100 MB limit")
)
