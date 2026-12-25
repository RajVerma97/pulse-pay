package webhooks

import (
	"net/http"
	"sync"
	"time"

	"github.com/RajVerma97/pulse-pay/internal/httpx"
	"github.com/gin-gonic/gin"
)

type Mock struct {
	modes sync.Map // tenant -> mode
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
	c.Status(http.StatusOK)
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
