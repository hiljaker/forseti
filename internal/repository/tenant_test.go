package repository

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestNewTenant(t *testing.T) {
	id := uuid.New()

	tenant, err := NewTenant(id)
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	if tenant.OrganizationID() != id {
		t.Errorf("OrganizationID() = %s, want %s", tenant.OrganizationID(), id)
	}
	if !tenant.Valid() {
		t.Error("Valid() = false, want true")
	}
}

func TestNewTenantRejectsNil(t *testing.T) {
	if _, err := NewTenant(uuid.Nil); !errors.Is(err, ErrInvalidTenant) {
		t.Errorf("NewTenant(nil) error = %v, want ErrInvalidTenant", err)
	}
}
