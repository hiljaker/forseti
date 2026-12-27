package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/bank"
	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeBankService struct {
	entries []domain.BankEntry
	entry   domain.BankEntry
	summary bank.NetBankCredit
	err     error

	lastList      bank.ListInput
	lastSummary   bank.NetBankCredit
	lastAccountID uuid.UUID
	lastClassify  bank.ClassifyInput
	lastAudit     repository.AuditInfo
	lastEntryID   uuid.UUID
}

func (f *fakeBankService) List(_ context.Context, _ repository.Tenant, input bank.ListInput) ([]domain.BankEntry, error) {
	f.lastList = input
	return f.entries, f.err
}
func (f *fakeBankService) Get(_ context.Context, _ repository.Tenant, _ uuid.UUID) (domain.BankEntry, error) {
	return f.entry, f.err
}
func (f *fakeBankService) NetBankCredit(_ context.Context, _ repository.Tenant, bankAccountID uuid.UUID, from, to time.Time) (bank.NetBankCredit, error) {
	f.lastAccountID = bankAccountID
	f.lastSummary = bank.NetBankCredit{From: from, To: to}
	return f.summary, f.err
}
func (f *fakeBankService) Classify(_ context.Context, _ repository.Tenant, audit repository.AuditInfo, id uuid.UUID, input bank.ClassifyInput) (domain.BankEntry, error) {
	f.lastAudit = audit
	f.lastEntryID = id
	f.lastClassify = input
	return f.entry, f.err
}

func TestListBankEntriesEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	bankAccountID := uuid.New()
	service := &fakeBankService{entries: []domain.BankEntry{{
		ID:            uuid.New(),
		BankAccountID: bankAccountID,
		EntryType:     domain.BankEntryTypeFeeDebit,
		Direction:     domain.BankDirectionOut,
		AmountMinor:   5_000,
		Currency:      "IDR",
		EffectiveDate: time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
		Status:        "active",
		CreatedAt:     time.Now().UTC(),
	}}}
	router := NewRouter(RouterConfig{
		Auth: &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Bank: service,
	})
	request := authenticatedRequest(http.MethodGet, "/v1/bank-entries?bank_account_id="+bankAccountID.String()+"&entry_type=bank_fee_debit&status=active&from=2026-01-01&to=2026-01-31&limit=10", "")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	if service.lastList.BankAccountID == nil || *service.lastList.BankAccountID != bankAccountID {
		t.Error("bank account filter not forwarded")
	}
	if service.lastList.EntryType == nil || *service.lastList.EntryType != "bank_fee_debit" {
		t.Errorf("entry type = %v", service.lastList.EntryType)
	}
	var body struct {
		Data []bankEntryResponse `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Data) != 1 || body.Data[0].AmountMinor != 5_000 {
		t.Errorf("data = %+v", body.Data)
	}
}

func TestBankNetCreditEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	bankAccountID := uuid.New()
	service := &fakeBankService{summary: bank.NetBankCredit{
		BankAccountID:         bankAccountID,
		Currency:              "IDR",
		From:                  time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		To:                    time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
		BankCreditMinor:       1_000_000,
		BankFeeMinor:          5_000,
		BankReturnMinor:       100_000,
		AdjustmentCreditMinor: 10_000,
		AdjustmentDebitMinor:  2_000,
		NetBankCreditMinor:    903_000,
	}}
	router := NewRouter(RouterConfig{
		Auth: &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Bank: service,
	})
	request := authenticatedRequest(http.MethodGet, "/v1/bank-accounts/"+bankAccountID.String()+"/bank-summary?from=2026-01-01&to=2026-01-31", "")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	var body bankSummaryResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.NetBankCreditMinor != 903_000 || body.BankFeeMinor != 5_000 {
		t.Errorf("summary = %+v", body)
	}
	if service.lastAccountID != bankAccountID {
		t.Errorf("account id = %s", service.lastAccountID)
	}
}

func TestBankEntriesInvalidFilter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := NewRouter(RouterConfig{
		Auth: &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Bank: &fakeBankService{err: &bank.ValidationError{Field: "entry_type", Message: "is not a valid bank entry type"}},
	})
	request := authenticatedRequest(http.MethodGet, "/v1/bank-entries?entry_type=unknown", "")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", response.Code)
	}
}

func TestClassifyBankEntryEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	entryID := uuid.New()
	payoutID := uuid.New()
	service := &fakeBankService{entry: domain.BankEntry{
		ID:            entryID,
		EntryType:     domain.BankEntryTypeReturnDebit,
		Direction:     domain.BankDirectionOut,
		AmountMinor:   100_000,
		Currency:      "IDR",
		EffectiveDate: time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
		Status:        "active",
		CreatedAt:     time.Now().UTC(),
	}}
	router := NewRouter(RouterConfig{
		Auth: &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Bank: service,
	})
	request := authenticatedRequest(http.MethodPatch, "/v1/bank-entries/"+entryID.String(), `{
		"entry_type": "bank_return_debit",
		"payout_id": "`+payoutID.String()+`",
		"reason": "bank returned payout"
	}`)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	if service.lastEntryID != entryID || service.lastClassify.EntryType != "bank_return_debit" {
		t.Errorf("classify input = %+v id=%s", service.lastClassify, service.lastEntryID)
	}
	if service.lastAudit.ActorType != domain.AuditActorUser {
		t.Errorf("audit actor = %q", service.lastAudit.ActorType)
	}

	service.err = repository.ErrInvalidReference
	request = authenticatedRequest(http.MethodPatch, "/v1/bank-entries/"+entryID.String(), `{"entry_type":"bank_return_debit"}`)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusConflict {
		t.Errorf("invalid classification status = %d, want 409", response.Code)
	}
}
