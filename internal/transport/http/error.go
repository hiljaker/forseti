package httpserver

import (
	"log/slog"
	stdhttp "net/http"

	"github.com/gin-gonic/gin"
)

const (
	CodeValidation          = "VALIDATION_ERROR"
	CodeNotFound            = "NOT_FOUND"
	CodeDuplicate           = "DUPLICATE"
	CodeStateConflict       = "STATE_CONFLICT"
	CodeIdempotencyConflict = "IDEMPOTENCY_CONFLICT"
	CodeUnprocessable       = "UNPROCESSABLE"
	CodePayloadTooLarge     = "PAYLOAD_TOO_LARGE"
	CodeUnsupportedMedia    = "UNSUPPORTED_MEDIA_TYPE"
	CodeRateLimited         = "RATE_LIMITED"
	CodeUnavailable         = "SERVICE_UNAVAILABLE"
	CodeMethodNotAllowed    = "METHOD_NOT_ALLOWED"
	CodeUnauthorized        = "UNAUTHORIZED"
	CodeForbidden           = "FORBIDDEN"
	CodeAccountPending      = "ACCOUNT_PENDING"
	CodeInternal            = "INTERNAL_ERROR"
)

type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type ErrorBody struct {
	Code        string       `json:"code"`
	Message     string       `json:"message"`
	FieldErrors []FieldError `json:"field_errors,omitempty"`
	RequestID   string       `json:"request_id"`
}

type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

func Abort(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, ErrorResponse{
		Error: ErrorBody{
			Code:      code,
			Message:   message,
			RequestID: RequestID(c),
		},
	})
}

func AbortValidation(c *gin.Context, fields []FieldError) {
	c.AbortWithStatusJSON(stdhttp.StatusBadRequest, ErrorResponse{
		Error: ErrorBody{
			Code:        CodeValidation,
			Message:     "request validation failed",
			FieldErrors: fields,
			RequestID:   RequestID(c),
		},
	})
}

func AbortInternal(c *gin.Context) {
	Abort(c, stdhttp.StatusInternalServerError, CodeInternal, "internal server error")
}

func AbortNotFound(c *gin.Context) {
	Abort(c, stdhttp.StatusNotFound, CodeNotFound, "resource not found")
}

func AbortDuplicate(c *gin.Context) {
	Abort(c, stdhttp.StatusConflict, CodeDuplicate, "resource already exists")
}

func AbortStateConflict(c *gin.Context, message string) {
	Abort(c, stdhttp.StatusConflict, CodeStateConflict, message)
}

func AbortUnprocessable(c *gin.Context, message string) {
	Abort(c, stdhttp.StatusUnprocessableEntity, CodeUnprocessable, message)
}

func AbortPayloadTooLarge(c *gin.Context) {
	Abort(c, stdhttp.StatusRequestEntityTooLarge, CodePayloadTooLarge, "payload too large")
}

func AbortUnsupportedMediaType(c *gin.Context) {
	Abort(c, stdhttp.StatusUnsupportedMediaType, CodeUnsupportedMedia, "content type must be application/json")
}

func AbortRateLimited(c *gin.Context) {
	c.Header("Retry-After", "60")
	Abort(c, stdhttp.StatusTooManyRequests, CodeRateLimited, "too many requests")
}

func AbortUnavailable(c *gin.Context, message string) {
	Abort(c, stdhttp.StatusServiceUnavailable, CodeUnavailable, message)
}

func AbortUnauthorized(c *gin.Context) {
	c.Header("WWW-Authenticate", "Bearer")
	Abort(c, stdhttp.StatusUnauthorized, CodeUnauthorized, "unauthorized")
}

func AbortForbidden(c *gin.Context) {
	Abort(c, stdhttp.StatusForbidden, CodeForbidden, "forbidden")
}

func handleNoRoute(c *gin.Context) {
	Abort(c, stdhttp.StatusNotFound, CodeNotFound, "route not found")
}

func handleNoMethod(c *gin.Context) {
	Abort(c, stdhttp.StatusMethodNotAllowed, CodeMethodNotAllowed, "method not allowed")
}

func recoveryMiddleware(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}

			logger.Error("panic recovered", "panic", recovered, "request_id", RequestID(c))
			if !c.Writer.Written() {
				AbortInternal(c)
				return
			}
			c.Abort()
		}()

		c.Next()
	}
}
