package webhooks

import (
	"net/http"
	"strconv"

	"github.com/RajVerma97/pulse-pay/internal/httpx"
	"github.com/RajVerma97/pulse-pay/internal/tenancy"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	db   *pgxpool.Pool
	repo Repo
}

func NewHandler(db *pgxpool.Pool) *Handler { return &Handler{db: db} }

func (h *Handler) requireTenant(c *gin.Context) bool {
	exists, err := tenancy.Exists(c.Request.Context(), h.db, c.Param("id"))
	if err != nil {
		httpx.FailureResponse(c, err)
		return false
	}
	if !exists {
		httpx.FailureResponse(c, ErrTenantNotFound)
		return false
	}
	return true
}

func (h *Handler) List(c *gin.Context) {
	if !h.requireTenant(c) {
		return
	}
	after, err := strconv.ParseInt(c.DefaultQuery("after", "0"), 10, 64)
	if err != nil || after < 0 {
		httpx.WriteError(c, http.StatusBadRequest, "BAD_REQUEST", "invalid after")
		return
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "100"))
	if err != nil || limit < 1 || limit > 200 {
		httpx.WriteError(c, http.StatusBadRequest, "BAD_REQUEST", "limit must be 1-200")
		return
	}
	status := c.Query("status")
	if !validStatus(status) {
		httpx.FailureResponse(c, ErrInvalidStatus)
		return
	}

	events, err := h.repo.List(c.Request.Context(), h.db, c.Param("id"), status, after, limit)
	if err != nil {
		httpx.FailureResponse(c, err)
		return
	}
	httpx.SuccessResponse(c, http.StatusOK, events)
}

func validStatus(status string) bool {
	switch Status(status) {
	case "", StatusPending, StatusDelivered, StatusFailed:
		return true
	default:
		return false
	}
}

func (h *Handler) Replay(c *gin.Context) {
	if !h.requireTenant(c) {
		return
	}
	id, err := strconv.ParseInt(c.Param("eventId"), 10, 64)
	if err != nil {
		httpx.FailureResponse(c, ErrEventNotFound)
		return
	}
	if err := h.repo.Replay(c.Request.Context(), h.db, c.Param("id"), id); err != nil {
		httpx.FailureResponse(c, err)
		return
	}
	httpx.SuccessResponse(c, http.StatusAccepted, gin.H{"id": id})
}
