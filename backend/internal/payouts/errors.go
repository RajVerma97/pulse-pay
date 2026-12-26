package payouts

import (
	"net/http"

	"github.com/RajVerma97/pulse-pay/internal/httpx"
	"github.com/RajVerma97/pulse-pay/internal/tenancy"
)

var (
	ErrTenantNotFound = tenancy.ErrNotFound
	ErrInvalidUpload  = httpx.NewError(http.StatusBadRequest, "INVALID_UPLOAD", "could not read the file")
	ErrFileTooLarge   = httpx.NewError(http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "upload exceeds the 100 MB limit")
)
