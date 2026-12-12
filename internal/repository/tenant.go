package repository

import (
	"errors"

	"github.com/google/uuid"
)

// ErrInvalidTenant menandakan scope tenant tanpa organization_id.
var ErrInvalidTenant = errors.New("repository: invalid tenant")

// Tenant membatasi operasi repository ke satu organisasi. Gunakan NewTenant
// agar organization_id tidak bisa kosong.
type Tenant struct {
	organizationID uuid.UUID
}

// NewTenant memvalidasi organization_id sebelum dipakai sebagai scope.
func NewTenant(organizationID uuid.UUID) (Tenant, error) {
	if organizationID == uuid.Nil {
		return Tenant{}, ErrInvalidTenant
	}
	return Tenant{organizationID: organizationID}, nil
}

// OrganizationID mengembalikan organization_id dari scope.
func (t Tenant) OrganizationID() uuid.UUID {
	return t.organizationID
}

// Valid melaporkan apakah scope berisi organization_id.
func (t Tenant) Valid() bool {
	return t.organizationID != uuid.Nil
}
