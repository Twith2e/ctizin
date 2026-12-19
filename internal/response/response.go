// Package response is the JSON envelope every endpoint returns.
package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type APIResponse[T any] struct {
	Status  string    `json:"status"`
	Message string    `json:"message,omitempty"`
	Data    *T        `json:"data,omitempty"`
	Error   *APIError `json:"error,omitempty"`
	Page    int       `json:"page,omitempty"`
	Limit   int       `json:"limit,omitempty"`
	Total   int64     `json:"total,omitempty"`
}

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func OK[T any](c *gin.Context, data T) {
	c.JSON(http.StatusOK, APIResponse[T]{Status: "success", Data: &data})
}

func fail(c *gin.Context, status int, code, msg string) {
	c.AbortWithStatusJSON(status, APIResponse[struct{}]{
		Status: "error",
		Error:  &APIError{Code: code, Message: msg},
	})
}

func BadRequest(c *gin.Context, msg string) { fail(c, http.StatusBadRequest, "bad_request", msg) }
func NotFound(c *gin.Context, msg string)   { fail(c, http.StatusNotFound, "not_found", msg) }

// Internal hides the cause from the client; the caller should log it.
func Internal(c *gin.Context) {
	fail(c, http.StatusInternalServerError, "internal", "something went wrong")
}
