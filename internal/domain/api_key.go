package domain

import (
	"time"

	"github.com/google/uuid"
)

type APIKeyStatus string

const (
	APIKeyStatusActive  APIKeyStatus = "active"
	APIKeyStatusRevoked APIKeyStatus = "revoked"
)

// APIKey adalah kredensial service client yang dibatasi ke satu organisasi.
// KeyHash tidak pernah dikembalikan ke client.
type APIKey struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	Name           string
	KeyHash        string
	Role           RoleName
	Status         APIKeyStatus
	CreatedAt      time.Time
	RevokedAt      *time.Time
}

func ValidAPIKeyRole(role RoleName) bool {
	switch role {
	case RoleAnalyst, RoleSupervisor, RoleAdmin:
		return true
	default:
		return false
	}
}
