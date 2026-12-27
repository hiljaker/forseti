package httpserver

import (
	"log/slog"
	stdhttp "net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

type originPolicy struct {
	allowed map[string]struct{}
}

func newOriginPolicy(origins []string) originPolicy {
	allowed := make(map[string]struct{}, len(origins))
	for _, origin := range origins {
		if normalized, ok := normalizeOrigin(origin); ok {
			allowed[normalized] = struct{}{}
		}
	}
	return originPolicy{allowed: allowed}
}

func (p originPolicy) configured() bool {
	return len(p.allowed) > 0
}

func (p originPolicy) allows(origin string) bool {
	normalized, ok := normalizeOrigin(origin)
	if !ok {
		return false
	}
	_, allowed := p.allowed[normalized]
	return allowed
}

func normalizeOrigin(raw string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", false
	}
	if parsed.Path != "" && parsed.Path != "/" {
		return "", false
	}
	return strings.ToLower(parsed.Scheme + "://" + parsed.Host), true
}

func addVaryOrigin(c *gin.Context) {
	existing := strings.TrimSpace(c.Writer.Header().Get("Vary"))
	if existing == "" {
		c.Header("Vary", "Origin")
		return
	}
	if strings.Contains(strings.ToLower(existing), "origin") {
		return
	}
	c.Header("Vary", existing+", Origin")
}

func isUnsafeMethod(method string) bool {
	switch method {
	case stdhttp.MethodPost, stdhttp.MethodPut, stdhttp.MethodPatch, stdhttp.MethodDelete:
		return true
	default:
		return false
	}
}

// originProtectionMiddleware menegakkan allowlist Origin untuk CORS direct API
// dan melindungi mutasi cookie-session dari CSRF. Saat allowlist kosong
// (default development), pemeriksaan dilewati agar tooling lokal/E2E tetap
// berjalan; production mewajibkan ALLOWED_ORIGINS di config.
func originProtectionMiddleware(policy originPolicy, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !policy.configured() {
			c.Next()
			return
		}

		origin := strings.TrimSpace(c.GetHeader("Origin"))
		if origin != "" {
			if policy.allows(origin) {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Access-Control-Allow-Credentials", "true")
				addVaryOrigin(c)
				if c.Request.Method == stdhttp.MethodOptions && strings.TrimSpace(c.GetHeader("Access-Control-Request-Method")) != "" {
					c.Header("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
					c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization, Idempotency-Key, X-Request-ID, X-Forsetti-Timestamp, X-Forsetti-Signature")
					c.Header("Access-Control-Max-Age", "600")
					c.AbortWithStatus(stdhttp.StatusNoContent)
					return
				}
				c.Next()
				return
			}

			if isUnsafeMethod(c.Request.Method) {
				if logger != nil {
					logger.Warn("origin rejected", "request_id", RequestID(c), "origin", origin)
				}
				AbortForbidden(c)
				return
			}
			addVaryOrigin(c)
			c.Next()
			return
		}

		if isUnsafeMethod(c.Request.Method) {
			if _, err := c.Cookie(sessionCookieName); err == nil {
				if logger != nil {
					logger.Warn("session mutation rejected without origin", "request_id", RequestID(c), "method", c.Request.Method, "path", c.FullPath())
				}
				AbortForbidden(c)
				return
			}
		}
		c.Next()
	}
}
