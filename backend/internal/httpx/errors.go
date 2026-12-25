package httpx

import (
	"errors"
	"net/http"

	"github.com/RajVerma97/pulse-pay/internal/logger"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type Error struct {
	status  int
	code    string
	message string
}

// NewError builds a client-facing API error. Keep construction here so status,
// code, and message are always set consistently.
func NewError(status int, code, message string) *Error {
	return &Error{status: status, code: code, message: message}
}

func (e *Error) Error() string { return e.message }

// FailureResponse writes the response for any error. Expected domain errors
// are returned to the caller; unexpected errors are logged with request
// context and hidden behind a generic 500.
func FailureResponse(c *gin.Context, err error) {
	var e *Error
	if errors.As(err, &e) {
		if e.status >= http.StatusInternalServerError {
			logRequestError(c, err)
		}
		WriteError(c, e.status, e.code, e.message)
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
