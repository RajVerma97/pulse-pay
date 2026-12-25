package bootstrap

import (
	"fmt"
	"net/http"
	"runtime/debug"

	"github.com/RajVerma97/pulse-pay/internal/httpx"
	"github.com/RajVerma97/pulse-pay/internal/logger"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// recovery converts panics into structured logs and a JSON 500 response.
func recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				logger.Error("panic recovered", fmt.Errorf("%v", rec),
					zap.String("method", c.Request.Method),
					zap.String("path", c.Request.URL.Path),
					zap.ByteString("stack", debug.Stack()),
				)
				httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
				c.Abort()
			}
		}()
		c.Next()
	}
}

// corsMiddleware permits configured browser origins and answers preflight
// requests. The bundled frontend is same-origin through nginx, so this is only
// needed when the API is called directly from another origin.
func corsMiddleware(allowedOrigins []string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	allowAll := false
	for _, origin := range allowedOrigins {
		if origin == "*" {
			allowAll = true
			continue
		}
		allowed[origin] = struct{}{}
	}

	originAllowed := func(origin string) bool {
		if allowAll {
			return true
		}
		_, ok := allowed[origin]
		return ok
	}

	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" && originAllowed(origin) {
			if allowAll {
				c.Header("Access-Control-Allow-Origin", "*")
			} else {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Vary", "Origin")
			}
		}

		if c.Request.Method == http.MethodOptions && c.GetHeader("Access-Control-Request-Method") != "" {
			if origin != "" && originAllowed(origin) {
				c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				c.Header("Access-Control-Allow-Headers", "Content-Type, Idempotency-Key, X-Request-ID, Authorization")
				c.Header("Access-Control-Max-Age", "600")
			}
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}
