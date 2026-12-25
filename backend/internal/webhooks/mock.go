package webhooks

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/RajVerma97/pulse-pay/internal/httpx"
	"github.com/gin-gonic/gin"
)

type Mock struct {
	modes     sync.Map // tenant -> mode
	mu        sync.Mutex
	lastEvent map[int64]int64 // payout_id -> highest delivered event id
}

func (m *Mock) Receive(c *gin.Context) {
	mode, _ := m.modes.Load(c.Param("tenantId"))
	switch mode {
	case "error":
		c.Status(http.StatusInternalServerError)
		return
	case "delay":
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

func (m *Mock) SetMode(c *gin.Context) {
	var req struct {
		Mode string `json:"mode"`
	}
	if err := c.ShouldBindJSON(&req); err != nil ||
		(req.Mode != "ok" && req.Mode != "error" && req.Mode != "delay") {
		httpx.FailureResponse(c, ErrInvalidMode)
		return
	}
	m.modes.Store(c.Param("tenantId"), req.Mode)
	httpx.SuccessResponse(c, http.StatusOK, gin.H{"mode": req.Mode})
}
