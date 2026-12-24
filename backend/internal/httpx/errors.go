package httpx

import (
	"errors"
	"net/http"

	"github.com/RajVerma97/pulse-pay/internal/logger"
	"github.com/gin-gonic/gin"
)

type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

// FailureResponse writes the response for any error
func FailureResponse(c *gin.Context, err error) {
	var e *Error
	if errors.As(err, &e) {
		WriteError(c, e.Status, e.Code, e.Message)
		return
	}
	logger.Error("request failed", err)
	WriteError(c, http.StatusInternalServerError, "INTERNAL", "internal error")
}