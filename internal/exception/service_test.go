package exception

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeStore struct {
	Store

	listParams repository.ListExceptionsParams
	listItems  []domain.ExceptionCase
	listErr    error

	exception      domain.ExceptionCase
	exceptionErr   error
	actions        []domain.ExceptionAction
	auditEvents    []domain.AuditEvent
	actionsErr     error
	auditEventsErr error

	expectedPayment    domain.ExpectedPayment
	expectedPaymentErr error
	attempts           []domain.PaymentAttempt
	attemptsErr        error
	allocations        []domain.Allocation
	allocationsErr     error
	paymentAttempt     domain.PaymentAttempt
	paymentAttemptErr  error

	providerAccount    domain.ProviderAccount
	providerAccountErr error
	transactions       map[uuid.UUID]domain.ProviderTransaction
	transactionsErr    error

	financialEntry    domain.FinancialEntry
	financialEntryErr error

	bankAccount      domain.BankAccount
	bankAccountErr   error
	bankStatement    domain.BankStatement
	statementErr     error
	statementEntry   domain.BankStatementEntry
	entryErr         error
	statementList    []domain.BankStatementEntry
	statementListErr error
	bankEntries      []domain.BankEntry
	bankEntriesErr   error
	bankEntry        domain.BankEntry
	bankEntryErr     error

	payout             domain.Payout
	payoutErr          error
	settlementBatch    domain.SettlementBatchDetail
	settlementBatchErr error

	user         domain.User
	userErr      error
	roles        []domain.Role
	rolesErr     error
	assignParams repository.AssignExceptionParams
	assigned     domain.ExceptionCase
	assignErr    error
	assignCalled bool

	resolutionParams repository.SubmitExceptionResolutionParams
	resolutionResult repository.SubmitExceptionResolutionResult
	resolutionErr    error
	resolutionCalled bool

	reopenParams repository.RequestExceptionReopenParams
	reopenResult repository.RequestExceptionReopenResult
	reopenErr    error
	reopenCalled bool
}

func (f *fakeStore) ListExceptions(_ context.Context, params repository.ListExceptionsParams) ([]domain.ExceptionCase, error) {
	f.listParams = params
	return f.listItems, f.listErr
}

func (f *fakeStore) GetExceptionCase(context.Context, repository.Tenant, uuid.UUID) (domain.ExceptionCase, error) {
	return f.exception, f.exceptionErr
}

func (f *fakeStore) ListExceptionActions(context.Context, repository.Tenant, uuid.UUID) ([]domain.ExceptionAction, error) {
	return f.actions, f.actionsErr
}

func (f *fakeStore) ListAuditEventsByEntity(context.Context, repository.Tenant, string, uuid.UUID) ([]domain.AuditEvent, error) {
	return f.auditEvents, f.auditEventsErr
}

func (f *fakeStore) GetExpectedPayment(context.Context, repository.Tenant, uuid.UUID) (domain.ExpectedPayment, error) {
	return f.expectedPayment, f.expectedPaymentErr
}

func (f *fakeStore) GetPaymentAttempt(context.Context, repository.Tenant, uuid.UUID) (domain.PaymentAttempt, error) {
	return f.paymentAttempt, f.paymentAttemptErr
}

func (f *fakeStore) ListPaymentAttemptsByExpectedPayment(context.Context, repository.Tenant, uuid.UUID) ([]domain.PaymentAttempt, error) {
	return f.attempts, f.attemptsErr
}

func (f *fakeStore) ListAllocationsByExpectedPayment(context.Context, repository.Tenant, uuid.UUID) ([]domain.Allocation, error) {
	return f.allocations, f.allocationsErr
}

func (f *fakeStore) GetProviderAccount(context.Context, repository.Tenant, uuid.UUID) (domain.ProviderAccount, error) {
	return f.providerAccount, f.providerAccountErr
}

func (f *fakeStore) GetProviderTransaction(_ context.Context, _ repository.Tenant, id uuid.UUID) (domain.ProviderTransaction, error) {
	if f.transactionsErr != nil {
		return domain.ProviderTransaction{}, f.transactionsErr
	}
	transaction, ok := f.transactions[id]
	if !ok {
		return domain.ProviderTransaction{}, repository.ErrNotFound
	}
	return transaction, nil
}

func (f *fakeStore) GetFinancialEntry(context.Context, repository.Tenant, uuid.UUID) (domain.FinancialEntry, error) {
	return f.financialEntry, f.financialEntryErr
}

func (f *fakeStore) GetBankAccount(context.Context, repository.Tenant, uuid.UUID) (domain.BankAccount, error) {
	return f.bankAccount, f.bankAccountErr
}

func (f *fakeStore) GetBankStatement(context.Context, repository.Tenant, uuid.UUID) (domain.BankStatement, error) {
	return f.bankStatement, f.statementErr
}

func (f *fakeStore) GetBankStatementEntry(context.Context, repository.Tenant, uuid.UUID) (domain.BankStatementEntry, error) {
	return f.statementEntry, f.entryErr
}

func (f *fakeStore) ListBankStatementEntries(context.Context, repository.Tenant, uuid.UUID) ([]domain.BankStatementEntry, error) {
	return f.statementList, f.statementListErr
}

func (f *fakeStore) ListBankEntriesByStatement(context.Context, repository.Tenant, uuid.UUID) ([]domain.BankEntry, error) {
	return f.bankEntries, f.bankEntriesErr
}

func (f *fakeStore) GetBankEntry(context.Context, repository.Tenant, uuid.UUID) (domain.BankEntry, error) {
	return f.bankEntry, f.bankEntryErr
}

func (f *fakeStore) GetPayout(context.Context, repository.Tenant, uuid.UUID) (domain.Payout, error) {
	return f.payout, f.payoutErr
}

func (f *fakeStore) GetSettlementBatch(context.Context, repository.Tenant, uuid.UUID) (domain.SettlementBatchDetail, error) {
	return f.settlementBatch, f.settlementBatchErr
}

func (f *fakeStore) GetUserByID(context.Context, repository.Tenant, uuid.UUID) (domain.User, error) {
	return f.user, f.userErr
}

func (f *fakeStore) ListRolesByUser(context.Context, repository.Tenant, uuid.UUID) ([]domain.Role, error) {
	return f.roles, f.rolesErr
}

func (f *fakeStore) AssignException(_ context.Context, params repository.AssignExceptionParams) (domain.ExceptionCase, error) {
	f.assignParams = params
	f.assignCalled = true
	return f.assigned, f.assignErr
}

func (f *fakeStore) SubmitExceptionResolution(_ context.Context, params repository.SubmitExceptionResolutionParams) (repository.SubmitExceptionResolutionResult, error) {
	f.resolutionParams = params
	f.resolutionCalled = true
	return f.resolutionResult, f.resolutionErr
}

func (f *fakeStore) RequestExceptionReopen(_ context.Context, params repository.RequestExceptionReopenParams) (repository.RequestExceptionReopenResult, error) {
	f.reopenParams = params
	f.reopenCalled = true
	return f.reopenResult, f.reopenErr
}

func testTenant(t *testing.T) repository.Tenant {
	t.Helper()
	tenant, err := repository.NewTenant(uuid.New())
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	return tenant
}

func analystViewer(userID uuid.UUID) Viewer {
	return Viewer{
		UserID: &userID,
		Roles:  []domain.Role{{Name: domain.RoleAnalyst}},
	}
}

func TestListValidatesFilters(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store, Config{})
	tenant := testTenant(t)
	_, err := service.List(context.Background(), tenant, analystViewer(uuid.New()), ListInput{
		Layer:    "invalid",
		Severity: "urgent",
		Status:   "unknown",
		Cursor:   "not-base64",
		Limit:    500,
	})
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("List() error = %v, want ValidationError", err)
	}
	fields := make(map[string]bool, len(validation.Fields))
	for _, field := range validation.Fields {
		fields[field.Field] = true
	}
	for _, expected := range []string{"layer", "severity", "status", "cursor", "limit"} {
		if !fields[expected] {
			t.Errorf("missing validation field %q; fields=%+v", expected, validation.Fields)
		}
	}
}

func TestListAnalystScopeAndPagination(t *testing.T) {
	now := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	exceptions := []domain.ExceptionCase{
		{ID: uuid.New(), OpenedAt: now},
		{ID: uuid.New(), OpenedAt: now.Add(-time.Hour)},
		{ID: uuid.New(), OpenedAt: now.Add(-2 * time.Hour)},
	}
	store := &fakeStore{listItems: exceptions}
	service := NewService(store, Config{})
	tenant := testTenant(t)
	userID := uuid.New()
	assigneeID := uuid.New()
	result, err := service.List(context.Background(), tenant, analystViewer(userID), ListInput{
		Layer:      "PAYMENT",
		Type:       "Missing_Provider_Record",
		Severity:   "HIGH",
		Status:     "OPEN",
		AssigneeID: &assigneeID,
		Limit:      2,
	})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(result.Exceptions) != 2 || result.NextCursor == "" {
		t.Fatalf("result = %+v", result)
	}
	if !store.listParams.RestrictToAssignee {
		t.Error("analyst list must restrict to assignee scope")
	}
	if store.listParams.ViewerUserID == nil || *store.listParams.ViewerUserID != userID {
		t.Errorf("viewer user id = %v, want %s", store.listParams.ViewerUserID, userID)
	}
	if store.listParams.Layer == nil || *store.listParams.Layer != domain.ExceptionLayerPayment {
		t.Errorf("layer = %v, want payment", store.listParams.Layer)
	}
	if store.listParams.Type == nil || *store.listParams.Type != "missing_provider_record" {
		t.Errorf("type = %v", store.listParams.Type)
	}
	if store.listParams.Severity == nil || *store.listParams.Severity != domain.ExceptionSeverityHigh {
		t.Errorf("severity = %v", store.listParams.Severity)
	}
	if store.listParams.Status == nil || *store.listParams.Status != domain.ExceptionStatusOpen {
		t.Errorf("status = %v", store.listParams.Status)
	}
	if store.listParams.AssigneeID == nil || *store.listParams.AssigneeID != assigneeID {
		t.Errorf("assignee filter = %v", store.listParams.AssigneeID)
	}
	if store.listParams.Limit != 3 {
		t.Errorf("limit = %d, want 3 (limit+1)", store.listParams.Limit)
	}
	decodedAt, decodedID, err := decodeCursor(result.NextCursor)
	if err != nil {
		t.Fatalf("decodeCursor() error = %v", err)
	}
	if !decodedAt.Equal(exceptions[1].OpenedAt) || decodedID != exceptions[1].ID {
		t.Errorf("cursor = %s/%s, want %s/%s", decodedAt, decodedID, exceptions[1].OpenedAt, exceptions[1].ID)
	}

	store.listItems = exceptions[2:]
	_, err = service.List(context.Background(), tenant, Viewer{
		UserID: &userID,
		Roles:  []domain.Role{{Name: domain.RoleSupervisor}},
	}, ListInput{Cursor: result.NextCursor, Limit: 2})
	if err != nil {
		t.Fatalf("List(supervisor) error = %v", err)
	}
	if store.listParams.RestrictToAssignee {
		t.Error("supervisor list must not restrict to assignee scope")
	}
	if store.listParams.ViewerUserID != nil {
		t.Errorf("supervisor viewer user id = %v, want nil", store.listParams.ViewerUserID)
	}
	if store.listParams.BeforeOpenedAt == nil || !store.listParams.BeforeOpenedAt.Equal(exceptions[1].OpenedAt) {
		t.Errorf("before opened at = %v", store.listParams.BeforeOpenedAt)
	}
	if store.listParams.BeforeID == nil || *store.listParams.BeforeID != exceptions[1].ID {
		t.Errorf("before id = %v", store.listParams.BeforeID)
	}
}

func TestListLimitsAnalystWithoutUserToUnassigned(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store, Config{})
	_, err := service.List(context.Background(), testTenant(t), Viewer{
		Roles: []domain.Role{{Name: domain.RoleAnalyst}},
	}, ListInput{})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if !store.listParams.RestrictToAssignee || store.listParams.ViewerUserID != nil {
		t.Errorf("params = %+v, want restricted with nil viewer", store.listParams)
	}
	if store.listParams.Limit != 51 {
		t.Errorf("default limit = %d, want 51 (limit+1)", store.listParams.Limit)
	}
}

func TestGetAnalystVisibility(t *testing.T) {
	ownerID := uuid.New()
	otherID := uuid.New()
	store := &fakeStore{exception: domain.ExceptionCase{
		ID:         uuid.New(),
		AssigneeID: &ownerID,
		EntityType: "unknown",
	}}
	service := NewService(store, Config{})
	tenant := testTenant(t)
	_, err := service.Get(context.Background(), tenant, analystViewer(otherID), store.exception.ID)
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("Get(other analyst) error = %v, want ErrNotFound", err)
	}
	detail, err := service.Get(context.Background(), tenant, analystViewer(ownerID), store.exception.ID)
	if err != nil {
		t.Fatalf("Get(owner) error = %v", err)
	}
	if detail.Exception.ID != store.exception.ID {
		t.Errorf("exception id = %s", detail.Exception.ID)
	}
	if _, err := service.Get(context.Background(), tenant, Viewer{
		Roles: []domain.Role{{Name: domain.RoleSupervisor}},
	}, store.exception.ID); err != nil {
		t.Fatalf("Get(supervisor) error = %v", err)
	}
}

func TestGetBuildsMerchantProviderSources(t *testing.T) {
	ctx := context.Background()
	providerAccountID := uuid.New()
	expectedID := uuid.New()
	tx1ID := uuid.New()
	tx2ID := uuid.New()
	attemptID := uuid.New()
	actions := []domain.ExceptionAction{{ID: uuid.New(), Action: "create", ActorType: domain.AuditActorUser}}
	auditEvents := []domain.AuditEvent{{ID: uuid.New(), Action: "exception.create", EntityType: "exception"}}
	store := &fakeStore{
		exception: domain.ExceptionCase{
			ID:         uuid.New(),
			EntityType: "expected_payment",
			EntityID:   expectedID,
			Evidence: json.RawMessage(`{
				"provider_transaction_id":"` + tx2ID.String() + `",
				"bank_statement_id":"` + uuid.NewString() + `"
			}`),
		},
		actions:     actions,
		auditEvents: auditEvents,
		expectedPayment: domain.ExpectedPayment{
			ID:                expectedID,
			ProviderAccountID: providerAccountID,
			Currency:          "IDR",
		},
		attempts: []domain.PaymentAttempt{{ID: attemptID, ExpectedPaymentID: expectedID}},
		allocations: []domain.Allocation{
			{ProviderTransactionID: tx1ID},
			{ProviderTransactionID: tx2ID},
		},
		providerAccount: domain.ProviderAccount{ID: providerAccountID, ProviderCode: "alpha", Name: "Alpha"},
		transactions: map[uuid.UUID]domain.ProviderTransaction{
			tx1ID: {ID: tx1ID, ProviderAccountID: providerAccountID, ProviderTransactionID: "TRX-1"},
			tx2ID: {ID: tx2ID, ProviderAccountID: providerAccountID, ProviderTransactionID: "TRX-2"},
		},
		statementErr: repository.ErrNotFound,
	}
	service := NewService(store, Config{})
	detail, err := service.Get(ctx, testTenant(t), analystViewer(uuid.New()), store.exception.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if detail.Merchant.ExpectedPayment == nil || detail.Merchant.ExpectedPayment.ID != expectedID {
		t.Errorf("expected payment = %+v", detail.Merchant.ExpectedPayment)
	}
	if len(detail.Merchant.PaymentAttempts) != 1 || detail.Merchant.PaymentAttempts[0].ID != attemptID {
		t.Errorf("payment attempts = %+v", detail.Merchant.PaymentAttempts)
	}
	if detail.Provider.ProviderAccount == nil || detail.Provider.ProviderAccount.ID != providerAccountID {
		t.Errorf("provider account = %+v", detail.Provider.ProviderAccount)
	}
	if len(detail.Provider.ProviderTransactions) != 2 {
		t.Errorf("provider transactions = %+v", detail.Provider.ProviderTransactions)
	}
	if len(detail.Actions) != 1 || len(detail.AuditEvents) != 1 {
		t.Errorf("actions=%d audit=%d", len(detail.Actions), len(detail.AuditEvents))
	}
}

func TestGetBuildsBankSources(t *testing.T) {
	ctx := context.Background()
	bankAccountID := uuid.New()
	statementID := uuid.New()
	entryID := uuid.New()
	bankEntryID := uuid.New()
	store := &fakeStore{
		exception: domain.ExceptionCase{
			ID:         uuid.New(),
			EntityType: "bank_statement",
			EntityID:   statementID,
		},
		bankAccount:   domain.BankAccount{ID: bankAccountID, BankName: "Bank Demo"},
		bankStatement: domain.BankStatement{ID: statementID, BankAccountID: bankAccountID},
		statementList: []domain.BankStatementEntry{{ID: entryID, BankStatementID: statementID, RowNumber: 1}},
		bankEntries:   []domain.BankEntry{{ID: bankEntryID, BankAccountID: bankAccountID, StatementEntryID: &entryID}},
	}
	service := NewService(store, Config{})
	detail, err := service.Get(ctx, testTenant(t), analystViewer(uuid.New()), store.exception.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if detail.Bank.BankAccount == nil || detail.Bank.BankAccount.ID != bankAccountID {
		t.Errorf("bank account = %+v", detail.Bank.BankAccount)
	}
	if detail.Bank.BankStatement == nil || detail.Bank.BankStatement.ID != statementID {
		t.Errorf("bank statement = %+v", detail.Bank.BankStatement)
	}
	if len(detail.Bank.BankStatementEntries) != 1 || detail.Bank.BankStatementEntries[0].ID != entryID {
		t.Errorf("bank statement entries = %+v", detail.Bank.BankStatementEntries)
	}
	if len(detail.Bank.BankEntries) != 1 || detail.Bank.BankEntries[0].ID != bankEntryID {
		t.Errorf("bank entries = %+v", detail.Bank.BankEntries)
	}
}

func TestAssignAnalystSelfOnly(t *testing.T) {
	ctx := context.Background()
	tenant := testTenant(t)
	userID := uuid.New()
	otherID := uuid.New()
	store := &fakeStore{
		exception: domain.ExceptionCase{ID: uuid.New(), Status: domain.ExceptionStatusOpen},
		user:      domain.User{ID: userID, Status: domain.UserStatusActive},
		roles:     []domain.Role{{Name: domain.RoleAnalyst}},
		assigned:  domain.ExceptionCase{ID: uuid.New(), Status: domain.ExceptionStatusAssigned, AssigneeID: &userID},
	}
	service := NewService(store, Config{})
	audit := repository.AuditInfo{ActorType: domain.AuditActorUser, ActorID: &userID}
	updated, err := service.Assign(ctx, tenant, analystViewer(userID), audit, store.exception.ID, AssignInput{Note: "  self assign  "})
	if err != nil {
		t.Fatalf("Assign() error = %v", err)
	}
	if !store.assignCalled || store.assignParams.AssigneeID != userID || store.assignParams.Note != "self assign" {
		t.Errorf("assign params = %+v", store.assignParams)
	}
	if updated.Status != domain.ExceptionStatusAssigned {
		t.Errorf("status = %s", updated.Status)
	}

	store.assignCalled = false
	_, err = service.Assign(ctx, tenant, analystViewer(userID), audit, store.exception.ID, AssignInput{AssigneeID: &otherID})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("Assign(other) error = %v, want ErrForbidden", err)
	}
	if store.assignCalled {
		t.Error("repository must not be called for forbidden assignment")
	}

	store.exception.AssigneeID = &otherID
	_, err = service.Assign(ctx, tenant, analystViewer(userID), audit, store.exception.ID, AssignInput{})
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("Assign(invisible) error = %v, want ErrNotFound", err)
	}
}

func TestAssignSupervisorValidation(t *testing.T) {
	ctx := context.Background()
	tenant := testTenant(t)
	supervisorID := uuid.New()
	targetID := uuid.New()
	store := &fakeStore{
		exception: domain.ExceptionCase{ID: uuid.New(), Status: domain.ExceptionStatusOpen},
		user:      domain.User{ID: targetID, Status: domain.UserStatusActive},
		roles:     []domain.Role{{Name: domain.RoleAnalyst}},
		assigned:  domain.ExceptionCase{ID: uuid.New(), Status: domain.ExceptionStatusAssigned, AssigneeID: &targetID},
	}
	service := NewService(store, Config{})
	supervisor := Viewer{UserID: &supervisorID, Roles: []domain.Role{{Name: domain.RoleSupervisor}}}
	audit := repository.AuditInfo{ActorType: domain.AuditActorUser, ActorID: &supervisorID}
	if _, err := service.Assign(ctx, tenant, supervisor, audit, store.exception.ID, AssignInput{AssigneeID: &targetID}); err != nil {
		t.Fatalf("Assign(supervisor) error = %v", err)
	}
	if !store.assignCalled || store.assignParams.AssigneeID != targetID {
		t.Errorf("assign params = %+v", store.assignParams)
	}

	store.assignCalled = false
	store.roles = []domain.Role{{Name: domain.RoleAdmin}}
	_, err := service.Assign(ctx, tenant, supervisor, audit, store.exception.ID, AssignInput{AssigneeID: &targetID})
	var validation *ValidationError
	if !errors.As(err, &validation) || len(validation.Fields) == 0 || validation.Fields[0].Field != "assignee_id" {
		t.Fatalf("Assign(admin target) error = %v, want assignee_id ValidationError", err)
	}
	if store.assignCalled {
		t.Error("repository must not be called for invalid assignee")
	}

	store.roles = []domain.Role{{Name: domain.RoleAnalyst}}
	store.userErr = repository.ErrNotFound
	_, err = service.Assign(ctx, tenant, supervisor, audit, store.exception.ID, AssignInput{AssigneeID: &targetID})
	if !errors.As(err, &validation) {
		t.Fatalf("Assign(missing user) error = %v, want ValidationError", err)
	}

	store.userErr = nil
	store.user.Status = domain.UserStatusDisabled
	_, err = service.Assign(ctx, tenant, supervisor, audit, store.exception.ID, AssignInput{AssigneeID: &targetID})
	if !errors.As(err, &validation) {
		t.Fatalf("Assign(disabled user) error = %v, want ValidationError", err)
	}

	admin := Viewer{UserID: &supervisorID, Roles: []domain.Role{{Name: domain.RoleAdmin}}}
	if _, err := service.Assign(ctx, tenant, admin, audit, store.exception.ID, AssignInput{AssigneeID: &targetID}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("Assign(admin actor) error = %v, want ErrForbidden", err)
	}
}

func TestSubmitActionValidationAndForceMatch(t *testing.T) {
	ctx := context.Background()
	tenant := testTenant(t)
	userID := uuid.New()
	store := &fakeStore{}
	service := NewService(store, Config{})
	audit := repository.AuditInfo{ActorType: domain.AuditActorUser, ActorID: &userID}
	viewer := analystViewer(userID)

	if _, err := service.SubmitAction(ctx, tenant, viewer, audit, uuid.New(), ActionInput{
		ResolutionType: "Force Match",
	}); !errors.Is(err, ErrForceMatchForbidden) {
		t.Fatalf("force match error = %v, want ErrForceMatchForbidden", err)
	}

	_, err := service.SubmitAction(ctx, tenant, viewer, audit, uuid.New(), ActionInput{
		ResolutionType: "ACCEPT_VARIANCE",
		ReasonCode:     "UNKNOWN",
		Note:           "",
	})
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("validation error = %v", err)
	}
	fields := make(map[string]bool, len(validation.Fields))
	for _, field := range validation.Fields {
		fields[field.Field] = true
	}
	for _, expected := range []string{"resolution_type", "reason_code", "note"} {
		if !fields[expected] {
			t.Errorf("missing validation field %q; fields=%+v", expected, validation.Fields)
		}
	}
	_, err = service.SubmitAction(ctx, tenant, viewer, audit, uuid.New(), ActionInput{
		ResolutionType: "accept_variance",
		ReasonCode:     "BANK_FEE",
		Note:           "catatan",
	})
	if !errors.As(err, &validation) || len(validation.Fields) != 1 || validation.Fields[0].Field != "evidence" {
		t.Fatalf("missing evidence error = %v, want evidence ValidationError", err)
	}

	store.exception = domain.ExceptionCase{ID: uuid.New(), Status: domain.ExceptionStatusOpen}
	store.resolutionResult = repository.SubmitExceptionResolutionResult{
		Exception: domain.ExceptionCase{ID: store.exception.ID, Status: domain.ExceptionStatusInReview},
	}
	result, err := service.SubmitAction(ctx, tenant, viewer, audit, store.exception.ID, ActionInput{
		ResolutionType: "escalate",
		ReasonCode:     "bank_fee",
		Note:           "naik ke supervisor",
	})
	if err != nil {
		t.Fatalf("SubmitAction(escalate) error = %v", err)
	}
	if !store.resolutionCalled || store.resolutionParams.ResolutionType != domain.ExceptionResolutionEscalate {
		t.Errorf("resolution params = %+v", store.resolutionParams)
	}
	if store.resolutionParams.ReasonCode != "BANK_FEE" || store.resolutionParams.RequiresApproval {
		t.Errorf("resolution params = %+v", store.resolutionParams)
	}
	if result.Exception.Status != domain.ExceptionStatusInReview {
		t.Errorf("result = %+v", result)
	}

	admin := Viewer{UserID: &userID, Roles: []domain.Role{{Name: domain.RoleAdmin}}}
	if _, err := service.SubmitAction(ctx, tenant, admin, audit, store.exception.ID, ActionInput{
		ResolutionType: "auto_matched", ReasonCode: "BANK_FEE", Note: "ok", Evidence: json.RawMessage(`{"ref":"1"}`),
	}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin action error = %v, want ErrForbidden", err)
	}
}

func TestSubmitActionApprovalMatrixAndVisibility(t *testing.T) {
	ctx := context.Background()
	tenant := testTenant(t)
	userID := uuid.New()
	otherID := uuid.New()
	amount := int64(5_000)
	store := &fakeStore{
		exception: domain.ExceptionCase{
			ID:          uuid.New(),
			Status:      domain.ExceptionStatusAssigned,
			AssigneeID:  &userID,
			AmountMinor: &amount,
		},
		resolutionResult: repository.SubmitExceptionResolutionResult{
			Exception: domain.ExceptionCase{ID: uuid.New(), Status: domain.ExceptionStatusPendingApproval},
			Approval:  &domain.Approval{ID: uuid.New(), Status: domain.ApprovalStatusPending},
		},
	}
	service := NewService(store, Config{VarianceToleranceMinor: 1_000, ManualMatchApprovalThresholdMinor: 10_000})
	audit := repository.AuditInfo{ActorType: domain.AuditActorUser, ActorID: &userID}
	result, err := service.SubmitAction(ctx, tenant, analystViewer(userID), audit, store.exception.ID, ActionInput{
		ResolutionType: "accept_variance",
		ReasonCode:     "BANK_FEE",
		Note:           "biaya bank",
		Evidence:       json.RawMessage(`{"bank_entry_id":"` + uuid.NewString() + `"}`),
	})
	if err != nil {
		t.Fatalf("SubmitAction() error = %v", err)
	}
	if !store.resolutionParams.RequiresApproval {
		t.Error("accept_variance above tolerance must require approval")
	}
	if result.Approval == nil || result.Exception.Status != domain.ExceptionStatusPendingApproval {
		t.Errorf("result = %+v", result)
	}

	small := int64(500)
	store.exception.AmountMinor = &small
	store.resolutionResult = repository.SubmitExceptionResolutionResult{
		Exception: domain.ExceptionCase{ID: store.exception.ID, Status: domain.ExceptionStatusClosed},
	}
	if _, err := service.SubmitAction(ctx, tenant, analystViewer(userID), audit, store.exception.ID, ActionInput{
		ResolutionType: "accept_variance",
		ReasonCode:     "BANK_FEE",
		Note:           "biaya bank",
		Evidence:       json.RawMessage(`{"bank_entry_id":"` + uuid.NewString() + `"}`),
	}); err != nil {
		t.Fatalf("SubmitAction(small) error = %v", err)
	}
	if store.resolutionParams.RequiresApproval {
		t.Error("accept_variance within tolerance must not require approval")
	}

	store.exception.AssigneeID = &otherID
	if _, err := service.SubmitAction(ctx, tenant, analystViewer(userID), audit, store.exception.ID, ActionInput{
		ResolutionType: "auto_matched", ReasonCode: "BANK_FEE", Note: "ok", Evidence: json.RawMessage(`{"ref":"1"}`),
	}); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("invisible exception action error = %v, want ErrNotFound", err)
	}
}

func TestRequestApprovalAndReopen(t *testing.T) {
	ctx := context.Background()
	tenant := testTenant(t)
	analystID := uuid.New()
	supervisorID := uuid.New()
	store := &fakeStore{
		exception: domain.ExceptionCase{ID: uuid.New(), Status: domain.ExceptionStatusOpen},
		resolutionResult: repository.SubmitExceptionResolutionResult{
			Exception: domain.ExceptionCase{ID: uuid.New(), Status: domain.ExceptionStatusPendingApproval},
			Approval:  &domain.Approval{ID: uuid.New(), Status: domain.ApprovalStatusPending},
		},
		reopenResult: repository.RequestExceptionReopenResult{
			Exception: domain.ExceptionCase{ID: uuid.New(), Status: domain.ExceptionStatusClosed},
			Approval:  domain.Approval{ID: uuid.New(), Status: domain.ApprovalStatusPending},
		},
	}
	service := NewService(store, Config{})
	audit := repository.AuditInfo{ActorType: domain.AuditActorUser, ActorID: &analystID}
	result, err := service.RequestApproval(ctx, tenant, analystViewer(analystID), audit, store.exception.ID, ActionInput{
		ResolutionType: "auto_matched",
		ReasonCode:     "BANK_FEE",
		Note:           "minta approval",
		Evidence:       json.RawMessage(`{"ref":"1"}`),
	})
	if err != nil {
		t.Fatalf("RequestApproval() error = %v", err)
	}
	if !store.resolutionParams.RequiresApproval || result.Approval == nil {
		t.Errorf("request approval params=%+v result=%+v", store.resolutionParams, result)
	}
	if _, err := service.RequestApproval(ctx, tenant, analystViewer(analystID), audit, store.exception.ID, ActionInput{
		ResolutionType: "escalate", ReasonCode: "BANK_FEE", Note: "naik",
	}); err == nil {
		t.Fatal("RequestApproval(escalate) succeeded, want validation error")
	}

	supervisor := Viewer{UserID: &supervisorID, Roles: []domain.Role{{Name: domain.RoleSupervisor}}}
	if _, err := service.RequestReopen(ctx, tenant, analystViewer(analystID), audit, store.exception.ID, ReopenInput{Reason: "bukti baru"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("RequestReopen(analyst) error = %v, want ErrForbidden", err)
	}
	if _, err := service.RequestReopen(ctx, tenant, supervisor, audit, store.exception.ID, ReopenInput{Reason: ""}); err == nil {
		t.Fatal("RequestReopen(empty reason) succeeded, want validation error")
	}
	reopened, err := service.RequestReopen(ctx, tenant, supervisor, audit, store.exception.ID, ReopenInput{
		Reason: "bukti baru", Evidence: json.RawMessage(`{"provider_ref":"P-1"}`),
	})
	if err != nil {
		t.Fatalf("RequestReopen() error = %v", err)
	}
	if !store.reopenCalled || store.reopenParams.Reason != "bukti baru" || reopened.Approval.ID == uuid.Nil {
		t.Errorf("reopen params=%+v result=%+v", store.reopenParams, reopened)
	}
}

func TestGetIgnoresMissingEvidenceReference(t *testing.T) {
	store := &fakeStore{
		exception: domain.ExceptionCase{
			ID:         uuid.New(),
			EntityType: "expected_payment",
			EntityID:   uuid.New(),
			Evidence:   json.RawMessage(`{"provider_transaction_id":"` + uuid.NewString() + `"}`),
		},
		expectedPaymentErr: repository.ErrNotFound,
		transactions:       map[uuid.UUID]domain.ProviderTransaction{},
	}
	service := NewService(store, Config{})
	detail, err := service.Get(context.Background(), testTenant(t), analystViewer(uuid.New()), store.exception.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if detail.Merchant.ExpectedPayment != nil || len(detail.Provider.ProviderTransactions) != 0 {
		t.Errorf("detail = %+v", detail)
	}
}
