package analytics

import (
	"net/http"
	"strconv"

	"github.com/RajVerma97/pulse-pay/internal/httpx"
	"github.com/gin-gonic/gin"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func (h *Handler) Get(c *gin.Context) {
	refresh := false
	if raw := c.Query("refresh"); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			httpx.WriteError(c, http.StatusBadRequest, "BAD_REQUEST", "refresh must be true or false")
			return
		}
		refresh = parsed
	}

	sum, err := h.service.Get(c.Request.Context(), c.Param("id"), refresh)
	if err != nil {
		httpx.FailureResponse(c, err)
		return
	}
	httpx.SuccessResponse(c, http.StatusOK, sum)
}
