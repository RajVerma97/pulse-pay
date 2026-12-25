package httpx

import (
	"errors"
	"net/http"

	"github.com/RajVerma97/pulse-pay/internal/logger"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

// FailureResponse writes the response for any error. Expected domain errors
// are returned to the caller; unexpected errors are logged with request
// context and hidden behind a generic 500.
func FailureResponse(c *gin.Context, err error) {
	var e *Error
	if errors.As(err, &e) {
		if e.Status >= http.StatusInternalServerError {
			logRequestError(c, err)
		}
		WriteError(c, e.Status, e.Code, e.Message)
		return
	}
	logRequestError(c, err)
	WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
}

func logRequestError(c *gin.Context, err error) {
	logger.Error("request failed", err,
		zap.String("method", c.Request.Method),
		zap.String("path", c.Request.URL.Path),
		zap.String("route", c.FullPath()),
	)
}
