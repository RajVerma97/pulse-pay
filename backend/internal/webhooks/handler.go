package webhooks

import (
	"net/http"
	"strconv"

	"github.com/RajVerma97/pulse-pay/internal/httpx"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Handler struct {
	db   *pgxpool.Pool
	repo Repo
}

func NewHandler(db *pgxpool.Pool) *Handler { return &Handler{db: db} }

func (h *Handler) List(c *gin.Context) {
	events, err := h.repo.List(c.Request.Context(), h.db, c.Param("id"), c.Query("status"))
	if err != nil {
		httpx.FailureResponse(c, err)
		return
	}
	httpx.SuccessResponse(c, http.StatusOK, events)
}

func (h *Handler) Replay(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("eventId"), 10, 64)
	if err != nil {
		httpx.FailureResponse(c, ErrEventNotFound)
		return
	}
	found, err := h.repo.Replay(c.Request.Context(), h.db, c.Param("id"), id)
	if err == nil && !found {
		err = ErrEventNotFound
	}
	if err != nil {
		httpx.FailureResponse(c, err)
		return
	}
	httpx.SuccessResponse(c, http.StatusAccepted, gin.H{"id": id})
}