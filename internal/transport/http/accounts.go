package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	stdhttp "net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/accounts"
	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type AccountService interface {
	ListProviderAccounts(ctx context.Context, tenant repository.Tenant) ([]domain.ProviderAccount, error)
	GetProviderAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.ProviderAccount, error)
	CreateProviderAccount(ctx context.Context, tenant repository.Tenant, audit accounts.AuditInfo, input accounts.CreateProviderAccountInput) (domain.ProviderAccount, error)
	UpdateProviderAccount(ctx context.Context, tenant repository.Tenant, audit accounts.AuditInfo, accountID uuid.UUID, input accounts.UpdateProviderAccountInput) (domain.ProviderAccount, error)

	ListBankAccounts(ctx context.Context, tenant repository.Tenant) ([]domain.BankAccount, error)
	GetBankAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.BankAccount, error)
	CreateBankAccount(ctx context.Context, tenant repository.Tenant, audit accounts.AuditInfo, input accounts.CreateBankAccountInput) (domain.BankAccount, error)
	UpdateBankAccount(ctx context.Context, tenant repository.Tenant, audit accounts.AuditInfo, accountID uuid.UUID, input accounts.UpdateBankAccountInput) (domain.BankAccount, error)
}

type providerAccountCreateRequest struct {
	ProviderCode       string          `json:"provider_code"`
	Name               string          `json:"name"`
	ExternalAccountRef string          `json:"external_account_ref"`
	Config             json.RawMessage `json:"config"`
}

type providerAccountUpdateRequest struct {
	Name               *string          `json:"name"`
	ExternalAccountRef *string          `json:"external_account_ref"`
	Config             *json.RawMessage `json:"config"`
	Status             *string          `json:"status"`
}

type bankAccountCreateRequest struct {
	BankName            string `json:"bank_name"`
	AccountNumberMasked string `json:"account_number_masked"`
	Currency            string `json:"currency"`
}

type bankAccountUpdateRequest struct {
	BankName            *string `json:"bank_name"`
	AccountNumberMasked *string `json:"account_number_masked"`
	Currency            *string `json:"currency"`
	Status              *string `json:"status"`
}

type providerAccountResponse struct {
	ID                 uuid.UUID       `json:"id"`
	ProviderCode       string          `json:"provider_code"`
	Name               string          `json:"name"`
	ExternalAccountRef string          `json:"external_account_ref"`
	Config             json.RawMessage `json:"config"`
	Status             string          `json:"status"`
}

type bankAccountResponse struct {
	ID                  uuid.UUID `json:"id"`
	BankName            string    `json:"bank_name"`
	AccountNumberMasked string    `json:"account_number_masked"`
	Currency            string    `json:"currency"`
	Status              string    `json:"status"`
}

func handleListProviderAccounts(service AccountService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}

		accountsList, err := service.ListProviderAccounts(c.Request.Context(), tenant)
		if err != nil {
			handleAccountError(c, logger, "list provider accounts failed", err)
			return
		}

		items := make([]providerAccountResponse, 0, len(accountsList))
		for _, account := range accountsList {
			items = append(items, providerAccountResponseFrom(account))
		}
		c.JSON(stdhttp.StatusOK, gin.H{"data": items, "next_cursor": nil})
	}
}

func handleGetProviderAccount(service AccountService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		accountID, ok := accountIDParam(c)
		if !ok {
			return
		}

		account, err := service.GetProviderAccount(c.Request.Context(), tenant, accountID)
		if err != nil {
			handleAccountError(c, logger, "get provider account failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, providerAccountResponseFrom(account))
	}
}

func handleCreateProviderAccount(service AccountService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := accountRequestContext(c)
		if !ok {
			return
		}

		var request providerAccountCreateRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}

		account, err := service.CreateProviderAccount(c.Request.Context(), tenant, audit, accounts.CreateProviderAccountInput{
			ProviderCode:       request.ProviderCode,
			Name:               request.Name,
			ExternalAccountRef: request.ExternalAccountRef,
			Config:             request.Config,
		})
		if err != nil {
			handleAccountError(c, logger, "create provider account failed", err)
			return
		}
		c.JSON(stdhttp.StatusCreated, providerAccountResponseFrom(account))
	}
}

func handleUpdateProviderAccount(service AccountService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := accountRequestContext(c)
		if !ok {
			return
		}
		accountID, ok := accountIDParam(c)
		if !ok {
			return
		}

		var request providerAccountUpdateRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}

		account, err := service.UpdateProviderAccount(c.Request.Context(), tenant, audit, accountID, accounts.UpdateProviderAccountInput{
			Name:               request.Name,
			ExternalAccountRef: request.ExternalAccountRef,
			Config:             request.Config,
			Status:             request.Status,
		})
		if err != nil {
			handleAccountError(c, logger, "update provider account failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, providerAccountResponseFrom(account))
	}
}

func handleListBankAccounts(service AccountService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}

		accountsList, err := service.ListBankAccounts(c.Request.Context(), tenant)
		if err != nil {
			handleAccountError(c, logger, "list bank accounts failed", err)
			return
		}

		items := make([]bankAccountResponse, 0, len(accountsList))
		for _, account := range accountsList {
			items = append(items, bankAccountResponseFrom(account))
		}
		c.JSON(stdhttp.StatusOK, gin.H{"data": items, "next_cursor": nil})
	}
}

func handleGetBankAccount(service AccountService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		accountID, ok := accountIDParam(c)
		if !ok {
			return
		}

		account, err := service.GetBankAccount(c.Request.Context(), tenant, accountID)
		if err != nil {
			handleAccountError(c, logger, "get bank account failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, bankAccountResponseFrom(account))
	}
}

func handleCreateBankAccount(service AccountService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := accountRequestContext(c)
		if !ok {
			return
		}

		var request bankAccountCreateRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}

		account, err := service.CreateBankAccount(c.Request.Context(), tenant, audit, accounts.CreateBankAccountInput{
			BankName:            request.BankName,
			AccountNumberMasked: request.AccountNumberMasked,
			Currency:            request.Currency,
		})
		if err != nil {
			handleAccountError(c, logger, "create bank account failed", err)
			return
		}
		c.JSON(stdhttp.StatusCreated, bankAccountResponseFrom(account))
	}
}

func handleUpdateBankAccount(service AccountService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := accountRequestContext(c)
		if !ok {
			return
		}
		accountID, ok := accountIDParam(c)
		if !ok {
			return
		}

		var request bankAccountUpdateRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}

		account, err := service.UpdateBankAccount(c.Request.Context(), tenant, audit, accountID, accounts.UpdateBankAccountInput{
			BankName:            request.BankName,
			AccountNumberMasked: request.AccountNumberMasked,
			Currency:            request.Currency,
			Status:              request.Status,
		})
		if err != nil {
			handleAccountError(c, logger, "update bank account failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, bankAccountResponseFrom(account))
	}
}

func requestTenant(c *gin.Context) (repository.Tenant, bool) {
	principal, ok := principalFrom(c)
	if !ok {
		AbortUnauthorized(c)
		return repository.Tenant{}, false
	}

	tenant, err := repository.NewTenant(principal.Organization.ID)
	if err != nil {
		AbortInternal(c)
		return repository.Tenant{}, false
	}
	return tenant, true
}

func accountRequestContext(c *gin.Context) (repository.Tenant, accounts.AuditInfo, bool) {
	principal, ok := principalFrom(c)
	if !ok {
		AbortUnauthorized(c)
		return repository.Tenant{}, accounts.AuditInfo{}, false
	}

	tenant, err := repository.NewTenant(principal.Organization.ID)
	if err != nil {
		AbortInternal(c)
		return repository.Tenant{}, accounts.AuditInfo{}, false
	}

	actorType, actorID, ok := requestAuditActor(c)
	if !ok {
		return repository.Tenant{}, accounts.AuditInfo{}, false
	}
	return tenant, accounts.AuditInfo{
		ActorType: actorType,
		ActorID:   actorID,
		RequestID: RequestID(c),
	}, true
}

func accountIDParam(c *gin.Context) (uuid.UUID, bool) {
	accountID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		AbortValidation(c, []FieldError{{Field: "id", Message: "must be a valid UUID"}})
		return uuid.Nil, false
	}
	return accountID, true
}

func handleAccountError(c *gin.Context, logger *slog.Logger, action string, err error) {
	var validation *accounts.ValidationError
	switch {
	case errors.As(err, &validation):
		fields := make([]FieldError, 0, len(validation.Fields))
		for _, field := range validation.Fields {
			fields = append(fields, FieldError{Field: field.Field, Message: field.Message})
		}
		AbortValidation(c, fields)
	case errors.Is(err, repository.ErrNotFound):
		AbortNotFound(c)
	case errors.Is(err, repository.ErrConflict):
		AbortDuplicate(c)
	default:
		if logger != nil {
			logger.Error(action, "error", err, "request_id", RequestID(c))
		}
		AbortInternal(c)
	}
}

func providerAccountResponseFrom(account domain.ProviderAccount) providerAccountResponse {
	return providerAccountResponse{
		ID:                 account.ID,
		ProviderCode:       account.ProviderCode,
		Name:               account.Name,
		ExternalAccountRef: account.ExternalAccountRef,
		Config:             account.Config,
		Status:             string(account.Status),
	}
}

func bankAccountResponseFrom(account domain.BankAccount) bankAccountResponse {
	return bankAccountResponse{
		ID:                  account.ID,
		BankName:            account.BankName,
		AccountNumberMasked: account.AccountNumberMasked,
		Currency:            account.Currency,
		Status:              string(account.Status),
	}
}
