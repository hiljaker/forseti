package httpserver

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/hiljaker/forsetti/internal/authz"
)

// protect mendaftarkan route yang sudah pasti membutuhkan permission.
// Semua route bisnis di bawah group terautentikasi harus lewat helper ini agar
// permission tidak bisa terlewat.
func protect(
	group *gin.RouterGroup,
	method string,
	path string,
	permission authz.Permission,
	handler gin.HandlerFunc,
	logger *slog.Logger,
) {
	group.Handle(method, path, requirePermission(permission, logger), handler)
}

// requirePermission menolak request yang tidak memiliki principal atau
// permission yang diminta. Permission yang tidak terdaftar di matrix authz
// otomatis ditolak.
func requirePermission(permission authz.Permission, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		principal, ok := principalFrom(c)
		if !ok {
			AbortUnauthorized(c)
			return
		}

		if !authz.Can(principal.Roles, permission) {
			if logger != nil {
				logger.Warn("permission denied",
					"request_id", RequestID(c),
					"user_id", principal.User.ID,
					"organization_id", principal.Organization.ID,
					"permission", string(permission),
				)
			}
			AbortForbidden(c)
			return
		}

		c.Next()
	}
}
