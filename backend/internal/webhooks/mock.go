package webhooks

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/RajVerma97/pulse-pay/internal/httpx"
	"github.com/RajVerma97/pulse-pay/internal/tenancy"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	mockModeOK    = "ok"
	mockModeError = "error"
	mockModeDelay = "delay"
)

type Mock struct {
	db        *pgxpool.Pool
	modes     sync.Map // tenant -> mode
	mu        sync.Mutex
	lastEvent map[int64]int64 // payout_id -> highest delivered event id
}

func NewMock(db *pgxpool.Pool) *Mock { return &Mock{db: db} }

func (m *Mock) requireTenant(c *gin.Context) bool {
	if m.db == nil {
		return true
	}
	exists, err := tenancy.Exists(c.Request.Context(), m.db, c.Param("tenantId"))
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

func validMockMode(mode string) bool {
	return mode == mockModeOK || mode == mockModeError || mode == mockModeDelay
}

func (m *Mock) mode(tenant string) string {
	value, ok := m.modes.Load(tenant)
	if !ok {
		return mockModeOK
	}
	mode, ok := value.(string)
	if !ok || !validMockMode(mode) {
		return mockModeOK
	}
	return mode
}

func (m *Mock) Receive(c *gin.Context) {
	switch m.mode(c.Param("tenantId")) {
	case mockModeError:
		c.Status(http.StatusInternalServerError)
		return
	case mockModeDelay:
		select {
		case <-time.After(10 * time.Second):
		case <-c.Request.Context().Done():
			return
		}
	}

	eventID, _ := strconv.ParseInt(c.GetHeader("X-PulsePay-Event-ID"), 10, 64)
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
	if err == nil && len(body) > 0 && eventID > 0 {
		var payload struct {
			PayoutID int64 `json:"payout_id"`
		}
		if json.Unmarshal(body, &payload) == nil && payload.PayoutID != 0 {
			if stale := m.record(payload.PayoutID, eventID); stale {
				c.Status(http.StatusConflict)
				return
			}
		}
	}
	c.Status(http.StatusOK)
}

// record remembers the latest event ID accepted for a payout and reports
// whether this attempt is older than what was already delivered.
func (m *Mock) record(payoutID, eventID int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.lastEvent == nil {
		m.lastEvent = make(map[int64]int64)
	}
	if last, ok := m.lastEvent[payoutID]; ok && eventID < last {
		return true
	}
	m.lastEvent[payoutID] = eventID
	return false
}

func (m *Mock) GetMode(c *gin.Context) {
	if !m.requireTenant(c) {
		return
	}
	httpx.SuccessResponse(c, http.StatusOK, gin.H{"mode": m.mode(c.Param("tenantId"))})
}

func (m *Mock) SetMode(c *gin.Context) {
	if !m.requireTenant(c) {
		return
	}
	var req struct {
		Mode string `json:"mode"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || !validMockMode(req.Mode) {
		httpx.FailureResponse(c, ErrInvalidMode)
		return
	}
	m.modes.Store(c.Param("tenantId"), req.Mode)
	httpx.SuccessResponse(c, http.StatusOK, gin.H{"mode": req.Mode})
}
