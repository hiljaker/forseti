package httpserver

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
)

// requestAuditActor mengambil aktor audit dari principal yang sedang login.
// Session menghasilkan actor user, API key menghasilkan actor system.
func requestAuditActor(c *gin.Context) (domain.AuditActorType, *uuid.UUID, bool) {
	principal, ok := principalFrom(c)
	if !ok {
		AbortUnauthorized(c)
		return "", nil, false
	}
	actorType, actorID := principal.Actor()
	return actorType, actorID, true
}
