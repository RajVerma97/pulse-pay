package httpx

import "github.com/gin-gonic/gin"

type Response struct {
	Success bool       `json:"success"`
	Data    any        `json:"data,omitempty"`
	Error   *ErrorBody `json:"error,omitempty"`
}

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// SuccessResponse sends data with the given status
func SuccessResponse(c *gin.Context, status int, data any) {
	c.JSON(status, Response{Success: true, Data: data})
}

// WriteError sends an error built on the spot
func WriteError(c *gin.Context, status int, code, message string) {
	c.JSON(status, Response{Error: &ErrorBody{Code: code, Message: message}})
}
