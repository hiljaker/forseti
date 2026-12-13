package httpserver

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const maxJSONBodyBytes = 1 << 20

// securityHeadersMiddleware sets conservative defaults for an API that only
// returns JSON. It also prevents browsers and shared caches from storing
// authenticated responses or one-time credentials.
func securityHeadersMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("Strict-Transport-Security", "max-age=31536000")
		c.Header("Cache-Control", "no-store")
		c.Header("Vary", "Cookie, Authorization")
		c.Next()
	}
}

// requestGuardsMiddleware applies a small default body limit to JSON requests
// and rejects non-JSON bodies for mutation endpoints. Uploads are handled by
// handleUploadImport, which has its own, larger limit.
//
// Requiring application/json also blocks simple cross-site form posts from
// reaching JSON handlers: a browser form can send text/plain, but not
// application/json without a CORS preflight.
func requestGuardsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil && !isUploadRequest(c.Request) && !isWebhookRequest(c.Request) {
			if c.Request.ContentLength > maxJSONBodyBytes {
				AbortPayloadTooLarge(c)
				return
			}
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxJSONBodyBytes)
		}

		if isJSONMutation(c.Request) && !isJSONContentType(c.ContentType()) {
			AbortUnsupportedMediaType(c)
			return
		}

		c.Next()
	}
}

func isUploadRequest(request *http.Request) bool {
	return request.Method == http.MethodPost && request.URL.Path == "/v1/imports"
}

func isWebhookRequest(request *http.Request) bool {
	return request.Method == http.MethodPost && strings.HasPrefix(request.URL.Path, "/v1/webhooks/")
}

func isJSONMutation(request *http.Request) bool {
	if !strings.HasPrefix(request.URL.Path, "/v1/") || isUploadRequest(request) {
		return false
	}
	switch request.Method {
	case http.MethodPost, http.MethodPatch, http.MethodPut:
	default:
		return false
	}

	// Logout and API key revoke are POST endpoints without a JSON body.
	return request.ContentLength != 0
}

func isJSONContentType(value string) bool {
	mediaType := strings.ToLower(strings.TrimSpace(strings.SplitN(value, ";", 2)[0]))
	return mediaType == "application/json"
}
