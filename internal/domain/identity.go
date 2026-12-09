package domain

import (
	"time"

	"github.com/google/uuid"
)

type OrganizationStatus string

const (
	OrganizationStatusActive    OrganizationStatus = "active"
	OrganizationStatusSuspended OrganizationStatus = "suspended"
)

type Organization struct {
	ID        uuid.UUID
	Name      string
	Slug      string
	Status    OrganizationStatus
	CreatedAt time.Time
}

type UserStatus string

const (
	UserStatusActive   UserStatus = "active"
	UserStatusDisabled UserStatus = "disabled"
)

type User struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	Email          string
	PasswordHash   string
	Name           string
	Status         UserStatus
	CreatedAt      time.Time
}

type RoleName string

const (
	RoleAnalyst    RoleName = "analyst"
	RoleSupervisor RoleName = "supervisor"
	RoleAdmin      RoleName = "admin"
)

type Role struct {
	ID   uuid.UUID
	Name RoleName
}

type Session struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	UserID         uuid.UUID
	TokenHash      string
	CreatedAt      time.Time
	ExpiresAt      time.Time
}
