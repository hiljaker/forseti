package matching

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeStore struct {
	result repository.CreateAllocationResult
	err    error
	params repository.CreateAllocationWithConstraintsParams
}

func (s *fakeStore) CreateAllocationWithConstraints(_ context.Context, params repository.CreateAllocationWithConstraintsParams) (repository.CreateAllocationResult, error) {
	s.params = params
	return s.result, s.err
}

func testTenant(t *testing.T) repository.Tenant {
	t.Helper()
	tenant, err := repository.NewTenant(uuid.New())
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	return tenant
}

func TestCreateAllocationValidation(t *testing.T) {
	service := NewService(&fakeStore{})
	ruleID := uuid.New()
	ruleVersion := 1

	tests := []struct {
		name      string
		input     CreateAllocationInput
		wantField string
	}{
		{name: "zero amount", input: CreateAllocationInput{ActorType: domain.ActorTypeSystem}, wantField: "amount_minor"},
		{name: "invalid actor", input: CreateAllocationInput{AmountMinor: 100, ActorType: "robot"}, wantField: "actor_type"},
		{name: "rule without version", input: CreateAllocationInput{AmountMinor: 100, ActorType: domain.ActorTypeSystem, RuleID: &ruleID}, wantField: "rule"},
		{name: "invalid evidence", input: CreateAllocationInput{AmountMinor: 100, ActorType: domain.ActorTypeSystem, RuleID: &ruleID, RuleVersion: &ruleVersion, Evidence: []byte(`{`)}, wantField: "evidence"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.CreateAllocation(context.Background(), testTenant(t), AuditInfo{}, test.input)
			var validation *ValidationError
			if !errors.As(err, &validation) {
				t.Fatalf("error = %v, want ValidationError", err)
			}
			found := false
			for _, field := range validation.Fields {
				if field.Field == test.wantField {
					found = true
				}
			}
			if !found {
				t.Errorf("fields = %+v, want %s", validation.Fields, test.wantField)
			}
		})
	}
}

func TestCreateAllocationPassesParams(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)
	expectedID := uuid.New()
	transactionID := uuid.New()
	ruleID := uuid.New()
	ruleVersion := 2
	actorID := uuid.New()

	_, err := service.CreateAllocation(context.Background(), testTenant(t), AuditInfo{ActorType: domain.AuditActorUser, ActorID: &actorID}, CreateAllocationInput{
		ExpectedPaymentID:     expectedID,
		ProviderTransactionID: transactionID,
		AmountMinor:           1000,
		RuleID:                &ruleID,
		RuleVersion:           &ruleVersion,
		Evidence:              []byte(`{"reference":"ORD-1"}`),
		ActorType:             domain.ActorTypeUser,
		ActorID:               &actorID,
		Status:                domain.AllocationStatusActive,
	})
	if err != nil {
		t.Fatalf("CreateAllocation() error = %v", err)
	}
	if store.params.ExpectedPaymentID != expectedID || store.params.ProviderTransactionID != transactionID {
		t.Errorf("params = %+v", store.params)
	}
	if store.params.RuleVersion == nil || *store.params.RuleVersion != ruleVersion {
		t.Errorf("rule version = %v", store.params.RuleVersion)
	}
	if store.params.Audit.ActorType != domain.AuditActorUser {
		t.Errorf("audit actor = %q", store.params.Audit.ActorType)
	}
}

func TestCreateAllocationOverpaymentError(t *testing.T) {
	store := &fakeStore{err: &repository.OverpaymentError{Exception: domain.ExceptionCase{ID: uuid.New()}}}
	service := NewService(store)

	_, err := service.CreateAllocation(context.Background(), testTenant(t), AuditInfo{}, CreateAllocationInput{
		ExpectedPaymentID:     uuid.New(),
		ProviderTransactionID: uuid.New(),
		AmountMinor:           1000,
		ActorType:             domain.ActorTypeSystem,
	})
	var overpayment *repository.OverpaymentError
	if !errors.As(err, &overpayment) {
		t.Errorf("error = %v, want OverpaymentError", err)
	}
}
