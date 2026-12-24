package wallets

import (
	"net/http"

	"github.com/RajVerma97/pulse-pay/internal/httpx"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) CreateTransfer(c *gin.Context) {
	var req transferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "BAD_REQUEST", err.Error())
		return
	}

	id, err := h.service.Transfer(c.Request.Context(), req.From, req.To, req.Amount)
	if err != nil {
		httpx.FailureResponse(c, err)
		return
	}

	httpx.SuccessResponse(c, http.StatusCreated, transferResponse{ID: id})
}