package domain

import (
	"encoding/json"

	"github.com/google/uuid"
)

type ProviderAccountStatus string

const (
	ProviderAccountStatusActive   ProviderAccountStatus = "active"
	ProviderAccountStatusInactive ProviderAccountStatus = "inactive"
)

type ProviderAccount struct {
	ID                 uuid.UUID
	OrganizationID     uuid.UUID
	ProviderCode       string
	Name               string
	ExternalAccountRef string
	Config             json.RawMessage
	Status             ProviderAccountStatus
}

type BankAccountStatus string

const (
	BankAccountStatusActive   BankAccountStatus = "active"
	BankAccountStatusInactive BankAccountStatus = "inactive"
)

type BankAccount struct {
	ID                  uuid.UUID
	OrganizationID      uuid.UUID
	BankName            string
	AccountNumberMasked string
	Currency            string
	Status              BankAccountStatus
}
