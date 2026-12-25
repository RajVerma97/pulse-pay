package wallets

import (
	"errors"
	"net/http"

	"github.com/RajVerma97/pulse-pay/internal/httpx"
	"github.com/RajVerma97/pulse-pay/internal/idempotency"
	"github.com/RajVerma97/pulse-pay/internal/metrics"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) CreateTransfer(c *gin.Context) {
	outcome := metrics.TransferOutcomeError
	defer func() {
		metrics.TransfersTotal.WithLabelValues(outcome).Inc()
	}()

	key := c.GetHeader("Idempotency-Key")
	if key == "" {
		outcome = metrics.TransferOutcomeBadRequest
		httpx.WriteError(c, http.StatusBadRequest, "BAD_REQUEST", "Idempotency-Key header is required")
		return
	}

	var req transferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		outcome = metrics.TransferOutcomeBadRequest
		httpx.WriteError(c, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	id, err := h.service.Transfer(c.Request.Context(), key, req.From, req.To, req.Amount)
	if err != nil {
		outcome = transferOutcome(err)
		if errors.Is(err, idempotency.ErrConflict) {
			httpx.WriteError(c, http.StatusConflict, "IDEMPOTENCY_CONFLICT", err.Error())
			return
		}
		httpx.FailureResponse(c, err)
		return
	}

	outcome = metrics.TransferOutcomeSuccess
	httpx.SuccessResponse(c, http.StatusCreated, transferResponse{ID: id})
}

func transferOutcome(err error) string {
	switch {
	case errors.Is(err, idempotency.ErrConflict):
		return metrics.TransferOutcomeConflict
	case errors.Is(err, ErrInsufficient):
		return metrics.TransferOutcomeInsufficient
	case errors.Is(err, ErrNotFound):
		return metrics.TransferOutcomeNotFound
	default:
		return metrics.TransferOutcomeError
	}
}

func (h *Handler) TotalBalance(c *gin.Context) {
	total, err := h.service.TotalBalance(c.Request.Context())
	if err != nil {
		httpx.FailureResponse(c, err)
		return
	}
	httpx.SuccessResponse(c, http.StatusOK, gin.H{"total_balance_cents": total})
}
