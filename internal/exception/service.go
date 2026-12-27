package exception

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

const (
	defaultLimit = 50
	maxLimit     = 200
)

var (
	ErrForbidden           = errors.New("exception: forbidden")
	ErrForceMatchForbidden = errors.New("exception: force match is forbidden")
)

type Store interface {
	ListExceptions(ctx context.Context, params repository.ListExceptionsParams) ([]domain.ExceptionCase, error)
	GetExceptionCase(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.ExceptionCase, error)
	ListExceptionActions(ctx context.Context, tenant repository.Tenant, exceptionID uuid.UUID) ([]domain.ExceptionAction, error)
	ListAuditEventsByEntity(ctx context.Context, tenant repository.Tenant, entityType string, entityID uuid.UUID) ([]domain.AuditEvent, error)
	GetExpectedPayment(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.ExpectedPayment, error)
	GetPaymentAttempt(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.PaymentAttempt, error)
	ListPaymentAttemptsByExpectedPayment(ctx context.Context, tenant repository.Tenant, expectedPaymentID uuid.UUID) ([]domain.PaymentAttempt, error)
	ListAllocationsByExpectedPayment(ctx context.Context, tenant repository.Tenant, expectedPaymentID uuid.UUID) ([]domain.Allocation, error)
	GetProviderAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.ProviderAccount, error)
	GetProviderTransaction(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.ProviderTransaction, error)
	GetFinancialEntry(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.FinancialEntry, error)
	GetBankAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.BankAccount, error)
	GetBankStatement(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.BankStatement, error)
	GetBankStatementEntry(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.BankStatementEntry, error)
	ListBankStatementEntries(ctx context.Context, tenant repository.Tenant, bankStatementID uuid.UUID) ([]domain.BankStatementEntry, error)
	ListBankEntriesByStatement(ctx context.Context, tenant repository.Tenant, bankStatementID uuid.UUID) ([]domain.BankEntry, error)
	GetBankEntry(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.BankEntry, error)
	GetPayout(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.Payout, error)
	GetSettlementBatch(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.SettlementBatchDetail, error)
	GetUserByID(ctx context.Context, tenant repository.Tenant, userID uuid.UUID) (domain.User, error)
	ListRolesByUser(ctx context.Context, tenant repository.Tenant, userID uuid.UUID) ([]domain.Role, error)
	AssignException(ctx context.Context, params repository.AssignExceptionParams) (domain.ExceptionCase, error)
	SubmitExceptionResolution(ctx context.Context, params repository.SubmitExceptionResolutionParams) (repository.SubmitExceptionResolutionResult, error)
	RequestExceptionReopen(ctx context.Context, params repository.RequestExceptionReopenParams) (repository.RequestExceptionReopenResult, error)
}

type Config struct {
	VarianceToleranceMinor            int64
	ManualMatchApprovalThresholdMinor int64
}

type Service struct {
	store Store
	cfg   Config
}

func NewService(store Store, cfg Config) *Service {
	if cfg.VarianceToleranceMinor < 0 {
		cfg.VarianceToleranceMinor = 0
	}
	if cfg.ManualMatchApprovalThresholdMinor < 0 {
		cfg.ManualMatchApprovalThresholdMinor = 0
	}
	return &Service{store: store, cfg: cfg}
}

type FieldError struct {
	Field   string
	Message string
}

type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Fields))
	for _, field := range e.Fields {
		parts = append(parts, field.Field+": "+field.Message)
	}
	return "exception: validation failed: " + strings.Join(parts, ", ")
}

// Viewer adalah principal yang membaca exception. Analyst dibatasi ke
// exception unassigned dan yang di-assign ke dirinya; supervisor/admin
// melihat semua exception dalam organisasi.
type Viewer struct {
	UserID *uuid.UUID
	Roles  []domain.Role
}

func (v Viewer) hasRole(names ...domain.RoleName) bool {
	for _, role := range v.Roles {
		for _, name := range names {
			if role.Name == name {
				return true
			}
		}
	}
	return false
}

func (v Viewer) CanSeeAll() bool {
	return v.hasRole(domain.RoleSupervisor, domain.RoleAdmin)
}

func (v Viewer) CanInvestigate() bool {
	return v.hasRole(domain.RoleAnalyst, domain.RoleSupervisor)
}

func (v Viewer) canView(exception domain.ExceptionCase) bool {
	if v.CanSeeAll() {
		return true
	}
	if exception.AssigneeID == nil {
		return true
	}
	if v.UserID == nil || *v.UserID == uuid.Nil {
		return false
	}
	return *exception.AssigneeID == *v.UserID
}

func (v Viewer) scopedUserID() *uuid.UUID {
	if v.UserID == nil || *v.UserID == uuid.Nil {
		return nil
	}
	id := *v.UserID
	return &id
}

type AssignInput struct {
	AssigneeID *uuid.UUID
	Note       string
}

// Assign meng-assign atau me-reassign exception. Analyst hanya boleh
// self-assign; supervisor boleh assign ke analyst/supervisor aktif lain.
func (s *Service) Assign(ctx context.Context, tenant repository.Tenant, viewer Viewer, audit repository.AuditInfo, id uuid.UUID, input AssignInput) (domain.ExceptionCase, error) {
	if !viewer.CanInvestigate() {
		return domain.ExceptionCase{}, ErrForbidden
	}
	note := strings.TrimSpace(input.Note)
	if len(note) > 500 {
		return domain.ExceptionCase{}, &ValidationError{Fields: []FieldError{{Field: "note", Message: "must be at most 500 characters"}}}
	}
	current, err := s.store.GetExceptionCase(ctx, tenant, id)
	if err != nil {
		return domain.ExceptionCase{}, err
	}
	if !viewer.canView(current) {
		return domain.ExceptionCase{}, repository.ErrNotFound
	}
	assigneeID, err := s.resolveAssignee(ctx, tenant, viewer, input.AssigneeID)
	if err != nil {
		return domain.ExceptionCase{}, err
	}
	return s.store.AssignException(ctx, repository.AssignExceptionParams{
		Tenant:     tenant,
		ID:         id,
		AssigneeID: assigneeID,
		Note:       note,
		Audit:      audit,
	})
}

func (s *Service) resolveAssignee(ctx context.Context, tenant repository.Tenant, viewer Viewer, requested *uuid.UUID) (uuid.UUID, error) {
	self := viewer.scopedUserID()
	if !viewer.CanSeeAll() {
		if self == nil {
			return uuid.Nil, ErrForbidden
		}
		if requested != nil && *requested != *self {
			return uuid.Nil, ErrForbidden
		}
		if err := s.validateAssignee(ctx, tenant, *self); err != nil {
			return uuid.Nil, err
		}
		return *self, nil
	}
	target := requested
	if target == nil {
		if self == nil {
			return uuid.Nil, &ValidationError{Fields: []FieldError{{Field: "assignee_id", Message: "is required"}}}
		}
		target = self
	}
	if *target == uuid.Nil {
		return uuid.Nil, &ValidationError{Fields: []FieldError{{Field: "assignee_id", Message: "must be a valid UUID"}}}
	}
	if err := s.validateAssignee(ctx, tenant, *target); err != nil {
		return uuid.Nil, err
	}
	return *target, nil
}

func (s *Service) validateAssignee(ctx context.Context, tenant repository.Tenant, userID uuid.UUID) error {
	user, err := s.store.GetUserByID(ctx, tenant, userID)
	if errors.Is(err, repository.ErrNotFound) {
		return &ValidationError{Fields: []FieldError{{Field: "assignee_id", Message: "does not exist in this organization"}}}
	}
	if err != nil {
		return err
	}
	if user.Status != domain.UserStatusActive {
		return &ValidationError{Fields: []FieldError{{Field: "assignee_id", Message: "must be an active user"}}}
	}
	roles, err := s.store.ListRolesByUser(ctx, tenant, userID)
	if err != nil {
		return err
	}
	allowed := false
	for _, role := range roles {
		if role.Name == domain.RoleAnalyst || role.Name == domain.RoleSupervisor {
			allowed = true
			break
		}
	}
	if !allowed {
		return &ValidationError{Fields: []FieldError{{Field: "assignee_id", Message: "must be an analyst or supervisor"}}}
	}
	return nil
}

type ActionInput struct {
	ResolutionType string
	ReasonCode     string
	Note           string
	Evidence       json.RawMessage
}

type ActionResult struct {
	Exception domain.ExceptionCase
	Approval  *domain.Approval
}

type validatedAction struct {
	resolution domain.ExceptionResolutionType
	reasonCode string
	note       string
	evidence   json.RawMessage
	closes     bool
}

func (s *Service) validateActionInput(input ActionInput, requireApproval bool) (validatedAction, error) {
	fields := make([]FieldError, 0, 4)
	rawResolution := strings.TrimSpace(input.ResolutionType)
	if domain.IsForceMatchResolution(rawResolution) {
		return validatedAction{}, ErrForceMatchForbidden
	}
	resolution, validResolution := domain.ParseExceptionResolutionType(rawResolution)
	if !validResolution {
		fields = append(fields, FieldError{Field: "resolution_type", Message: "must be a valid lowercase snake_case resolution type"})
	}
	reasonCode := strings.ToUpper(strings.TrimSpace(input.ReasonCode))
	if reasonCode == "" {
		fields = append(fields, FieldError{Field: "reason_code", Message: "is required"})
	} else if _, ok := domain.LookupExceptionReason(reasonCode); !ok {
		fields = append(fields, FieldError{Field: "reason_code", Message: "is not a known exception reason code"})
	}
	note := strings.TrimSpace(input.Note)
	if note == "" {
		fields = append(fields, FieldError{Field: "note", Message: "is required"})
	} else if len(note) > 2000 {
		fields = append(fields, FieldError{Field: "note", Message: "must be at most 2000 characters"})
	}
	closes := validResolution && domain.ExceptionResolutionCloses(resolution)
	if requireApproval && validResolution && !closes {
		fields = append(fields, FieldError{Field: "resolution_type", Message: "escalate cannot request approval"})
	}
	evidence, err := normalizeResolutionEvidence(input.Evidence, closes)
	if err != nil {
		fields = append(fields, FieldError{Field: "evidence", Message: err.Error()})
	}
	if len(fields) > 0 {
		return validatedAction{}, &ValidationError{Fields: fields}
	}
	return validatedAction{
		resolution: resolution,
		reasonCode: reasonCode,
		note:       note,
		evidence:   evidence,
		closes:     closes,
	}, nil
}

// SubmitAction memvalidasi resolution type, reason code, catatan, evidence,
// dan approval matrix, lalu menerapkan resolution atau membuat approval.
func (s *Service) SubmitAction(ctx context.Context, tenant repository.Tenant, viewer Viewer, audit repository.AuditInfo, id uuid.UUID, input ActionInput) (ActionResult, error) {
	if !viewer.CanInvestigate() {
		return ActionResult{}, ErrForbidden
	}
	action, err := s.validateActionInput(input, false)
	if err != nil {
		return ActionResult{}, err
	}
	current, err := s.store.GetExceptionCase(ctx, tenant, id)
	if err != nil {
		return ActionResult{}, err
	}
	if !viewer.canView(current) {
		return ActionResult{}, repository.ErrNotFound
	}
	amountMinor := int64(0)
	if current.AmountMinor != nil {
		amountMinor = *current.AmountMinor
	}
	requiresApproval := action.closes && domain.ExceptionResolutionNeedsApproval(
		action.resolution,
		amountMinor,
		s.cfg.VarianceToleranceMinor,
		s.cfg.ManualMatchApprovalThresholdMinor,
	)
	result, err := s.store.SubmitExceptionResolution(ctx, repository.SubmitExceptionResolutionParams{
		Tenant:           tenant,
		ID:               id,
		ResolutionType:   action.resolution,
		ReasonCode:       action.reasonCode,
		Note:             action.note,
		Evidence:         action.evidence,
		RequiresApproval: requiresApproval,
		Audit:            audit,
	})
	if err != nil {
		return ActionResult{}, err
	}
	return ActionResult{Exception: result.Exception, Approval: result.Approval}, nil
}

// RequestApproval membuat approval untuk resolution yang tidak otomatis
// membutuhkan approval (misalnya auto_matched) atau untuk mempercepat review.
func (s *Service) RequestApproval(ctx context.Context, tenant repository.Tenant, viewer Viewer, audit repository.AuditInfo, id uuid.UUID, input ActionInput) (ActionResult, error) {
	if !viewer.CanInvestigate() {
		return ActionResult{}, ErrForbidden
	}
	action, err := s.validateActionInput(input, true)
	if err != nil {
		return ActionResult{}, err
	}
	current, err := s.store.GetExceptionCase(ctx, tenant, id)
	if err != nil {
		return ActionResult{}, err
	}
	if !viewer.canView(current) {
		return ActionResult{}, repository.ErrNotFound
	}
	result, err := s.store.SubmitExceptionResolution(ctx, repository.SubmitExceptionResolutionParams{
		Tenant:           tenant,
		ID:               id,
		ResolutionType:   action.resolution,
		ReasonCode:       action.reasonCode,
		Note:             action.note,
		Evidence:         action.evidence,
		RequiresApproval: true,
		Audit:            audit,
	})
	if err != nil {
		return ActionResult{}, err
	}
	return ActionResult{Exception: result.Exception, Approval: result.Approval}, nil
}

type ReopenInput struct {
	Reason   string
	Evidence json.RawMessage
}

type ReopenResult struct {
	Exception domain.ExceptionCase
	Approval  domain.Approval
}

// RequestReopen membuat approval reopen exception resolved/closed. Status
// exception berubah hanya setelah approval disetujui, dan history lama tetap
// tersimpan di action/audit.
func (s *Service) RequestReopen(ctx context.Context, tenant repository.Tenant, viewer Viewer, audit repository.AuditInfo, id uuid.UUID, input ReopenInput) (ReopenResult, error) {
	if !viewer.hasRole(domain.RoleSupervisor) {
		return ReopenResult{}, ErrForbidden
	}
	reason := strings.TrimSpace(input.Reason)
	if reason == "" || len(reason) > 1000 {
		message := "is required"
		if len(reason) > 1000 {
			message = "must be at most 1000 characters"
		}
		return ReopenResult{}, &ValidationError{Fields: []FieldError{{Field: "reason", Message: message}}}
	}
	evidence, err := normalizeResolutionEvidence(input.Evidence, false)
	if err != nil {
		return ReopenResult{}, &ValidationError{Fields: []FieldError{{Field: "evidence", Message: err.Error()}}}
	}
	current, err := s.store.GetExceptionCase(ctx, tenant, id)
	if err != nil {
		return ReopenResult{}, err
	}
	if !viewer.canView(current) {
		return ReopenResult{}, repository.ErrNotFound
	}
	result, err := s.store.RequestExceptionReopen(ctx, repository.RequestExceptionReopenParams{
		Tenant:   tenant,
		ID:       id,
		Reason:   reason,
		Evidence: evidence,
		Audit:    audit,
	})
	if err != nil {
		return ReopenResult{}, err
	}
	return ReopenResult{Exception: result.Exception, Approval: result.Approval}, nil
}

func normalizeResolutionEvidence(raw json.RawMessage, required bool) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		if required {
			return nil, errors.New("is required for resolution")
		}
		return json.RawMessage(`{}`), nil
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &object); err != nil {
		return nil, errors.New("must be a JSON object")
	}
	if required && len(object) == 0 {
		return nil, errors.New("must be a non-empty JSON object for resolution")
	}
	return json.RawMessage(trimmed), nil
}

type ListInput struct {
	Layer      string
	Type       string
	Severity   string
	Status     string
	AssigneeID *uuid.UUID
	Cursor     string
	Limit      int
}

type ListResult struct {
	Exceptions []domain.ExceptionCase
	NextCursor string
}

func (s *Service) List(ctx context.Context, tenant repository.Tenant, viewer Viewer, input ListInput) (ListResult, error) {
	limit := input.Limit
	if limit == 0 {
		limit = defaultLimit
	}
	fields := make([]FieldError, 0, 3)
	if limit < 1 || limit > maxLimit {
		fields = append(fields, FieldError{Field: "limit", Message: "must be between 1 and 200"})
	}

	var layer *domain.ExceptionLayer
	if raw := strings.TrimSpace(input.Layer); raw != "" {
		value := domain.ExceptionLayer(strings.ToLower(raw))
		if !value.Valid() {
			fields = append(fields, FieldError{Field: "layer", Message: "must be payment, settlement, or bank"})
		} else {
			layer = &value
		}
	}
	typeFilter := strings.ToLower(strings.TrimSpace(input.Type))
	if len(typeFilter) > 100 {
		fields = append(fields, FieldError{Field: "type", Message: "must be at most 100 characters"})
	}
	var typePtr *string
	if typeFilter != "" {
		typePtr = &typeFilter
	}
	var severity *domain.ExceptionSeverity
	if raw := strings.TrimSpace(input.Severity); raw != "" {
		value := domain.ExceptionSeverity(strings.ToLower(raw))
		if !value.Valid() {
			fields = append(fields, FieldError{Field: "severity", Message: "must be critical, high, medium, or low"})
		} else {
			severity = &value
		}
	}
	var status *domain.ExceptionStatus
	if raw := strings.TrimSpace(input.Status); raw != "" {
		value := domain.ExceptionStatus(strings.ToLower(raw))
		if !value.Valid() {
			fields = append(fields, FieldError{Field: "status", Message: "must be a valid exception status"})
		} else {
			status = &value
		}
	}

	var beforeOpenedAt *time.Time
	var beforeID *uuid.UUID
	if strings.TrimSpace(input.Cursor) != "" {
		openedAt, id, err := decodeCursor(input.Cursor)
		if err != nil {
			fields = append(fields, FieldError{Field: "cursor", Message: "is invalid"})
		} else {
			beforeOpenedAt = &openedAt
			beforeID = &id
		}
	}
	if len(fields) > 0 {
		return ListResult{}, &ValidationError{Fields: fields}
	}

	params := repository.ListExceptionsParams{
		Tenant:         tenant,
		Layer:          layer,
		Type:           typePtr,
		Severity:       severity,
		Status:         status,
		AssigneeID:     input.AssigneeID,
		BeforeOpenedAt: beforeOpenedAt,
		BeforeID:       beforeID,
		Limit:          limit + 1,
	}
	if !viewer.CanSeeAll() {
		params.RestrictToAssignee = true
		params.ViewerUserID = viewer.scopedUserID()
	}
	items, err := s.store.ListExceptions(ctx, params)
	if err != nil {
		return ListResult{}, err
	}
	result := ListResult{Exceptions: items}
	if len(items) > limit {
		result.Exceptions = items[:limit]
		last := result.Exceptions[len(result.Exceptions)-1]
		result.NextCursor = encodeCursor(last.OpenedAt, last.ID)
	}
	return result, nil
}

// Detail memuat exception beserta sumber merchant, provider, dan bank yang
// terkait, action history, dan audit event.
type Detail struct {
	Exception   domain.ExceptionCase
	Actions     []domain.ExceptionAction
	AuditEvents []domain.AuditEvent
	Merchant    MerchantRecord
	Provider    ProviderRecord
	Bank        BankRecord
}

type MerchantRecord struct {
	ExpectedPayment *domain.ExpectedPayment
	PaymentAttempts []domain.PaymentAttempt
	FinancialEntry  *domain.FinancialEntry
}

type ProviderRecord struct {
	ProviderAccount      *domain.ProviderAccount
	ProviderTransactions []domain.ProviderTransaction
	SettlementBatch      *domain.SettlementBatchDetail
	Payout               *domain.Payout
}

type BankRecord struct {
	BankAccount          *domain.BankAccount
	BankStatement        *domain.BankStatement
	BankStatementEntries []domain.BankStatementEntry
	BankEntries          []domain.BankEntry
}

func (s *Service) Get(ctx context.Context, tenant repository.Tenant, viewer Viewer, id uuid.UUID) (Detail, error) {
	exception, err := s.store.GetExceptionCase(ctx, tenant, id)
	if err != nil {
		return Detail{}, err
	}
	if !viewer.canView(exception) {
		return Detail{}, repository.ErrNotFound
	}
	actions, err := s.store.ListExceptionActions(ctx, tenant, id)
	if err != nil {
		return Detail{}, err
	}
	auditEvents, err := s.store.ListAuditEventsByEntity(ctx, tenant, "exception", id)
	if err != nil {
		return Detail{}, err
	}
	detail := Detail{Exception: exception, Actions: actions, AuditEvents: auditEvents}
	loader := &detailLoader{
		ctx:              ctx,
		store:            s.store,
		tenant:           tenant,
		detail:           &detail,
		seenTransactions: make(map[uuid.UUID]struct{}),
		seenBankEntries:  make(map[uuid.UUID]struct{}),
	}
	if err := loader.load(exception); err != nil {
		return Detail{}, err
	}
	return detail, nil
}

type evidenceRefs struct {
	ExpectedPaymentID      string `json:"expected_payment_id"`
	ProviderTransactionID  string `json:"provider_transaction_id"`
	PayoutID               string `json:"payout_id"`
	SettlementBatchID      string `json:"settlement_batch_id"`
	BankStatementID        string `json:"bank_statement_id"`
	BankEntryID            string `json:"bank_entry_id"`
	SourceFinancialEntryID string `json:"source_financial_entry_id"`
}

type detailLoader struct {
	ctx              context.Context
	store            Store
	tenant           repository.Tenant
	detail           *Detail
	seenTransactions map[uuid.UUID]struct{}
	seenBankEntries  map[uuid.UUID]struct{}
}

func (l *detailLoader) load(exception domain.ExceptionCase) error {
	switch exception.EntityType {
	case "expected_payment":
		if err := l.loadExpectedPayment(exception.EntityID); err != nil {
			return err
		}
	case "provider_transaction":
		if err := l.loadProviderTransaction(exception.EntityID); err != nil {
			return err
		}
	case "provider_account":
		if err := l.loadProviderAccount(exception.EntityID); err != nil {
			return err
		}
	case "settlement_batch":
		if err := l.loadSettlementBatch(exception.EntityID); err != nil {
			return err
		}
	case "payout":
		if err := l.loadPayout(exception.EntityID); err != nil {
			return err
		}
	case "bank_statement":
		if err := l.loadBankStatement(exception.EntityID); err != nil {
			return err
		}
	case "bank_statement_entry":
		if err := l.loadBankStatementEntry(exception.EntityID); err != nil {
			return err
		}
	case "bank_entry":
		if err := l.loadBankEntry(exception.EntityID); err != nil {
			return err
		}
	case "financial_entry":
		if err := l.loadFinancialEntry(exception.EntityID); err != nil {
			return err
		}
	}

	refs := parseEvidenceRefs(exception.Evidence)
	if refs.ExpectedPaymentID != "" && l.detail.Merchant.ExpectedPayment == nil {
		if id, ok := parseUUID(refs.ExpectedPaymentID); ok {
			if err := l.loadExpectedPayment(id); err != nil {
				return err
			}
		}
	}
	if id, ok := parseUUID(refs.ProviderTransactionID); ok {
		if err := l.loadProviderTransaction(id); err != nil {
			return err
		}
	}
	if refs.PayoutID != "" && l.detail.Provider.Payout == nil {
		if id, ok := parseUUID(refs.PayoutID); ok {
			if err := l.loadPayout(id); err != nil {
				return err
			}
		}
	}
	if refs.SettlementBatchID != "" && l.detail.Provider.SettlementBatch == nil {
		if id, ok := parseUUID(refs.SettlementBatchID); ok {
			if err := l.loadSettlementBatch(id); err != nil {
				return err
			}
		}
	}
	if refs.BankStatementID != "" && l.detail.Bank.BankStatement == nil {
		if id, ok := parseUUID(refs.BankStatementID); ok {
			if err := l.loadBankStatement(id); err != nil {
				return err
			}
		}
	}
	if id, ok := parseUUID(refs.BankEntryID); ok {
		if err := l.loadBankEntry(id); err != nil {
			return err
		}
	}
	if refs.SourceFinancialEntryID != "" && l.detail.Merchant.FinancialEntry == nil {
		if id, ok := parseUUID(refs.SourceFinancialEntryID); ok {
			if err := l.loadFinancialEntry(id); err != nil {
				return err
			}
		}
	}
	return nil
}

func parseEvidenceRefs(evidence json.RawMessage) evidenceRefs {
	var refs evidenceRefs
	if len(evidence) == 0 {
		return refs
	}
	_ = json.Unmarshal(evidence, &refs)
	return refs
}

func parseUUID(raw string) (uuid.UUID, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}

func (l *detailLoader) loadExpectedPayment(id uuid.UUID) error {
	expected, err := l.store.GetExpectedPayment(l.ctx, l.tenant, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	value := expected
	l.detail.Merchant.ExpectedPayment = &value
	attempts, err := l.store.ListPaymentAttemptsByExpectedPayment(l.ctx, l.tenant, id)
	if err != nil {
		return err
	}
	l.detail.Merchant.PaymentAttempts = attempts
	if err := l.loadProviderAccount(expected.ProviderAccountID); err != nil {
		return err
	}
	allocations, err := l.store.ListAllocationsByExpectedPayment(l.ctx, l.tenant, id)
	if err != nil {
		return err
	}
	for _, allocation := range allocations {
		if err := l.loadProviderTransaction(allocation.ProviderTransactionID); err != nil {
			return err
		}
	}
	return nil
}

func (l *detailLoader) loadProviderAccount(id uuid.UUID) error {
	if l.detail.Provider.ProviderAccount != nil {
		return nil
	}
	account, err := l.store.GetProviderAccount(l.ctx, l.tenant, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	l.detail.Provider.ProviderAccount = &account
	return nil
}

func (l *detailLoader) loadProviderTransaction(id uuid.UUID) error {
	if _, ok := l.seenTransactions[id]; ok {
		return nil
	}
	transaction, err := l.store.GetProviderTransaction(l.ctx, l.tenant, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	l.seenTransactions[id] = struct{}{}
	l.detail.Provider.ProviderTransactions = append(l.detail.Provider.ProviderTransactions, transaction)
	if err := l.loadProviderAccount(transaction.ProviderAccountID); err != nil {
		return err
	}
	if transaction.PaymentAttemptID != nil && l.detail.Merchant.ExpectedPayment == nil {
		attempt, err := l.store.GetPaymentAttempt(l.ctx, l.tenant, *transaction.PaymentAttemptID)
		if errors.Is(err, repository.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := l.loadExpectedPayment(attempt.ExpectedPaymentID); err != nil {
			return err
		}
	}
	return nil
}

func (l *detailLoader) loadFinancialEntry(id uuid.UUID) error {
	entry, err := l.store.GetFinancialEntry(l.ctx, l.tenant, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	l.detail.Merchant.FinancialEntry = &entry
	if err := l.loadProviderAccount(entry.ProviderAccountID); err != nil {
		return err
	}
	if entry.ProviderTransactionID != nil {
		return l.loadProviderTransaction(*entry.ProviderTransactionID)
	}
	return nil
}

func (l *detailLoader) loadSettlementBatch(id uuid.UUID) error {
	if l.detail.Provider.SettlementBatch != nil && l.detail.Provider.SettlementBatch.Batch.ID == id {
		return nil
	}
	batch, err := l.store.GetSettlementBatch(l.ctx, l.tenant, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	l.detail.Provider.SettlementBatch = &batch
	return l.loadProviderAccount(batch.Batch.ProviderAccountID)
}

func (l *detailLoader) loadPayout(id uuid.UUID) error {
	if l.detail.Provider.Payout != nil && l.detail.Provider.Payout.ID == id {
		return nil
	}
	payout, err := l.store.GetPayout(l.ctx, l.tenant, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	l.detail.Provider.Payout = &payout
	if err := l.loadProviderAccount(payout.ProviderAccountID); err != nil {
		return err
	}
	if err := l.loadBankAccount(payout.BankAccountID); err != nil {
		return err
	}
	if payout.SettlementBatchID != nil {
		return l.loadSettlementBatch(*payout.SettlementBatchID)
	}
	return nil
}

func (l *detailLoader) loadBankAccount(id uuid.UUID) error {
	if l.detail.Bank.BankAccount != nil {
		return nil
	}
	account, err := l.store.GetBankAccount(l.ctx, l.tenant, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	l.detail.Bank.BankAccount = &account
	return nil
}

func (l *detailLoader) loadBankStatement(id uuid.UUID) error {
	if l.detail.Bank.BankStatement != nil && l.detail.Bank.BankStatement.ID == id {
		return nil
	}
	statement, err := l.store.GetBankStatement(l.ctx, l.tenant, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	l.detail.Bank.BankStatement = &statement
	if err := l.loadBankAccount(statement.BankAccountID); err != nil {
		return err
	}
	entries, err := l.store.ListBankStatementEntries(l.ctx, l.tenant, id)
	if err != nil {
		return err
	}
	l.detail.Bank.BankStatementEntries = entries
	bankEntries, err := l.store.ListBankEntriesByStatement(l.ctx, l.tenant, id)
	if err != nil {
		return err
	}
	for _, entry := range bankEntries {
		l.addBankEntry(entry)
	}
	return nil
}

func (l *detailLoader) loadBankStatementEntry(id uuid.UUID) error {
	entry, err := l.store.GetBankStatementEntry(l.ctx, l.tenant, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := l.loadBankStatement(entry.BankStatementID); err != nil {
		return err
	}
	found := false
	for _, loaded := range l.detail.Bank.BankStatementEntries {
		if loaded.ID == entry.ID {
			found = true
			break
		}
	}
	if !found {
		l.detail.Bank.BankStatementEntries = append(l.detail.Bank.BankStatementEntries, entry)
	}
	return nil
}

func (l *detailLoader) loadBankEntry(id uuid.UUID) error {
	if _, ok := l.seenBankEntries[id]; ok {
		return nil
	}
	entry, err := l.store.GetBankEntry(l.ctx, l.tenant, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	l.addBankEntry(entry)
	if err := l.loadBankAccount(entry.BankAccountID); err != nil {
		return err
	}
	if entry.StatementEntryID == nil {
		return nil
	}
	statementEntry, err := l.store.GetBankStatementEntry(l.ctx, l.tenant, *entry.StatementEntryID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return l.loadBankStatement(statementEntry.BankStatementID)
}

func (l *detailLoader) addBankEntry(entry domain.BankEntry) {
	if _, ok := l.seenBankEntries[entry.ID]; ok {
		return
	}
	l.seenBankEntries[entry.ID] = struct{}{}
	l.detail.Bank.BankEntries = append(l.detail.Bank.BankEntries, entry)
}

func encodeCursor(openedAt time.Time, id uuid.UUID) string {
	value := openedAt.UTC().Format(time.RFC3339Nano) + "|" + id.String()
	return base64.RawURLEncoding.EncodeToString([]byte(value))
}

func decodeCursor(cursor string) (time.Time, uuid.UUID, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	parts := strings.SplitN(string(decoded), "|", 2)
	if len(parts) != 2 {
		return time.Time{}, uuid.Nil, fmt.Errorf("invalid cursor")
	}
	openedAt, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	return openedAt, id, nil
}
