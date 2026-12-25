package wallets

import (
	"errors"
	"net/http"

	"github.com/RajVerma97/pulse-pay/internal/httpx"
	"github.com/RajVerma97/pulse-pay/internal/idempotency"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) CreateTransfer(c *gin.Context) {
	key := c.GetHeader("Idempotency-Key")
	if key == "" {
		httpx.WriteError(c, http.StatusBadRequest, "BAD_REQUEST", "Idempotency-Key header is required")
		return
	}

	var req transferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	id, err := h.service.Transfer(c.Request.Context(), key, req.From, req.To, req.Amount)
	if errors.Is(err, idempotency.ErrConflict) {
		httpx.WriteError(c, http.StatusConflict, "IDEMPOTENCY_CONFLICT", err.Error())
		return
	}
	if err != nil {
		httpx.FailureResponse(c, err)
		return
	}

	httpx.SuccessResponse(c, http.StatusCreated, transferResponse{ID: id})
}

func (h *Handler) TotalBalance(c *gin.Context) {
	total, err := h.service.TotalBalance(c.Request.Context())
	if err != nil {
		httpx.FailureResponse(c, err)
		return
	}
	httpx.SuccessResponse(c, http.StatusOK, gin.H{"total_balance_cents": total})
}