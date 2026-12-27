package httpserver

import (
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"
	"golang.org/x/time/rate"

	"github.com/hiljaker/forsetti/internal/authz"
	"github.com/hiljaker/forsetti/internal/platform/health"
	"github.com/hiljaker/forsetti/internal/platform/observability"
)

type RouterConfig struct {
	Logger                *slog.Logger
	Metrics               *observability.Metrics
	Checkers              []health.Checker
	Auth                  AuthService
	APIKeys               APIKeyService
	Audit                 AuditService
	Configuration         ConfigurationService
	Imports               ImportService
	ImportMaxBytes        int64
	Webhook               WebhookService
	ProviderSync          ProviderSyncService
	ExpectedPayments      ExpectedPaymentService
	Accounts              AccountService
	Organizations         OrganizationService
	Runs                  RunService
	ManualMatch           ManualMatchService
	Approvals             ApprovalService
	Candidates            CandidateService
	Exception             ExceptionService
	Period                PeriodService
	Report                ReportService
	Reserve               ReserveService
	Payout                PayoutService
	Bank                  BankService
	Registration          RegistrationService
	RegistrationEnabled   bool
	SessionCookieSecure   bool
	AllowedOrigins        []string
	TrustedProxies        []string
	APIRateLimitPerMinute int
	loginRateLimiter      *rateLimiter
	apiRateLimiter        *rateLimiter
	registrationLimiter   *rateLimiter
}

// NewRouter menyiapkan router HTTP. Handler bisnis akan ditambahkan bertahap
// setelah module identity/config/ingestion tersedia.
func NewRouter(cfg RouterConfig) *gin.Engine {
	logger := cfg.Logger
	if logger == nil {
		logger = defaultLogger()
	}

	metrics := cfg.Metrics
	if metrics == nil {
		metrics = observability.NewMetrics()
	}

	gin.DefaultWriter = io.Discard

	loginRateLimiter := cfg.loginRateLimiter
	if loginRateLimiter == nil {
		loginRateLimiter = newRateLimiter(0, 0)
	}
	registrationLimiter := cfg.registrationLimiter
	if registrationLimiter == nil {
		registrationLimiter = newRateLimiter(0, 0)
	}
	apiRateLimiter := cfg.apiRateLimiter
	if apiRateLimiter == nil && cfg.APIRateLimitPerMinute > 0 {
		interval := time.Minute / time.Duration(cfg.APIRateLimitPerMinute)
		if interval < time.Nanosecond {
			interval = time.Nanosecond
		}
		burst := cfg.APIRateLimitPerMinute
		if burst > 60 {
			burst = 60
		}
		apiRateLimiter = newRateLimiter(rate.Every(interval), burst)
	}

	router := gin.New()
	router.HandleMethodNotAllowed = true
	if err := router.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		logger.Error("invalid trusted proxies; forwarded headers disabled", "error", err)
		_ = router.SetTrustedProxies([]string{})
	}
	router.Use(
		requestIDMiddleware(),
		otelgin.Middleware(observability.ServiceAPI),
		accessLogMiddleware(logger, metrics),
		recoveryMiddleware(logger),
		securityHeadersMiddleware(),
		originProtectionMiddleware(newOriginPolicy(cfg.AllowedOrigins), logger),
		requestGuardsMiddleware(),
	)

	router.NoRoute(handleNoRoute)
	router.NoMethod(handleNoMethod)

	router.GET("/healthz", handleHealth)
	router.GET("/readyz", handleReady(cfg.Checkers, logger, newReadinessCache(readinessTTL)))
	router.GET("/metrics", gin.WrapH(metrics.Handler()))

	v1 := router.Group("/v1")
	if cfg.Webhook != nil {
		v1.POST("/webhooks/:provider_code/:provider_account_id", handleWebhook(cfg.Webhook, logger))
	}

	if cfg.Auth != nil {
		authRoutes := v1.Group("/auth")
		authRoutes.POST("/login", handleLogin(cfg.Auth, cfg.SessionCookieSecure, loginRateLimiter, logger))
		authRoutes.POST("/logout", handleLogout(cfg.Auth, cfg.SessionCookieSecure, logger))
		if cfg.Registration != nil {
			authRoutes.POST("/register", handleRegister(cfg.Registration, cfg.Auth, cfg.SessionCookieSecure, registrationLimiter, cfg.RegistrationEnabled, logger))
			authRoutes.POST("/join-requests", handleCreateJoinRequest(cfg.Registration, registrationLimiter, cfg.RegistrationEnabled, logger))
		}

		protected := v1.Group("")
		protected.Use(requireAuth(cfg.Auth, cfg.APIKeys, logger))
		if apiRateLimiter != nil {
			protected.Use(rateLimitMiddleware(apiRateLimiter, logger))
		}
		protect(protected, http.MethodGet, "/me", authz.PermissionProfileRead, handleMe, logger)
		protect(protected, http.MethodPost, "/me/onboarding/complete", authz.PermissionProfileRead, handleCompleteOnboarding(cfg.Auth, logger), logger)
		if cfg.Registration != nil {
			protect(protected, http.MethodGet, "/join-requests", authz.PermissionConfigUserWrite, handleListJoinRequests(cfg.Registration, logger), logger)
			protect(protected, http.MethodPost, "/join-requests/:id/approve", authz.PermissionConfigUserWrite, handleApproveJoinRequest(cfg.Registration, logger), logger)
			protect(protected, http.MethodPost, "/join-requests/:id/reject", authz.PermissionConfigUserWrite, handleRejectJoinRequest(cfg.Registration, logger), logger)
		}
		if cfg.ProviderSync != nil {
			protect(protected, http.MethodPost, "/provider-sync", authz.PermissionFinancialWrite, handleProviderSync(cfg.ProviderSync, logger), logger)
		}

		if cfg.APIKeys != nil {
			protect(protected, http.MethodGet, "/api-keys", authz.PermissionAPIKeyWrite, handleListAPIKeys(cfg.APIKeys, logger), logger)
			protect(protected, http.MethodPost, "/api-keys", authz.PermissionAPIKeyWrite, handleCreateAPIKey(cfg.APIKeys, logger), logger)
			protect(protected, http.MethodPost, "/api-keys/:id/revoke", authz.PermissionAPIKeyWrite, handleRevokeAPIKey(cfg.APIKeys, logger), logger)
		}

		if cfg.Audit != nil {
			protect(protected, http.MethodGet, "/audit-events", authz.PermissionAuditRead, handleListAuditEvents(cfg.Audit, logger), logger)
		}

		if cfg.Configuration != nil {
			protect(protected, http.MethodGet, "/provider-accounts/:id/fee-schedules", authz.PermissionConfigRead, handleListFeeSchedules(cfg.Configuration, logger), logger)
			protect(protected, http.MethodPost, "/provider-accounts/:id/fee-schedules", authz.PermissionConfigProviderWrite, handleCreateFeeSchedule(cfg.Configuration, logger), logger)
			protect(protected, http.MethodPatch, "/fee-schedules/:id", authz.PermissionConfigProviderWrite, handleUpdateFeeSchedule(cfg.Configuration, logger), logger)

			protect(protected, http.MethodGet, "/provider-accounts/:id/reserve-policies", authz.PermissionConfigRead, handleListReservePolicies(cfg.Configuration, logger), logger)
			protect(protected, http.MethodPost, "/provider-accounts/:id/reserve-policies", authz.PermissionConfigProviderWrite, handleCreateReservePolicy(cfg.Configuration, logger), logger)
			protect(protected, http.MethodPatch, "/reserve-policies/:id", authz.PermissionConfigProviderWrite, handleUpdateReservePolicy(cfg.Configuration, logger), logger)

			protect(protected, http.MethodGet, "/expected-windows", authz.PermissionConfigRead, handleListExpectedWindows(cfg.Configuration, logger), logger)
			protect(protected, http.MethodPost, "/expected-windows", authz.PermissionConfigRuleWrite, handleCreateExpectedWindow(cfg.Configuration, logger), logger)
			protect(protected, http.MethodPatch, "/expected-windows/:id", authz.PermissionConfigRuleWrite, handleUpdateExpectedWindow(cfg.Configuration, logger), logger)

			protect(protected, http.MethodGet, "/rules", authz.PermissionConfigRead, handleListMatchingRules(cfg.Configuration, logger), logger)
			protect(protected, http.MethodPost, "/rules", authz.PermissionConfigRuleWrite, handleCreateMatchingRule(cfg.Configuration, logger), logger)
			protect(protected, http.MethodPatch, "/rules/:id", authz.PermissionConfigRuleWrite, handleUpdateMatchingRule(cfg.Configuration, logger), logger)
		}

		if cfg.ExpectedPayments != nil {
			protect(protected, http.MethodPost, "/expected-payments", authz.PermissionFinancialWrite, handleCreateExpectedPayment(cfg.ExpectedPayments, logger), logger)
		}

		if cfg.Runs != nil {
			protect(protected, http.MethodPost, "/reconciliation-runs", authz.PermissionFinancialWrite, handleCreateRun(cfg.Runs, logger), logger)
			protect(protected, http.MethodGet, "/reconciliation-runs", authz.PermissionFinancialRead, handleListRuns(cfg.Runs, logger), logger)
			protect(protected, http.MethodGet, "/reconciliation-runs/:id", authz.PermissionFinancialRead, handleGetRun(cfg.Runs, logger), logger)
			protect(protected, http.MethodGet, "/reconciliation-runs/:id/summary", authz.PermissionFinancialRead, handleRunSummary(cfg.Runs, logger), logger)
			protect(protected, http.MethodPost, "/reconciliation-runs/:id/rerun", authz.PermissionFinancialWrite, handleRerun(cfg.Runs, logger), logger)
		}

		if cfg.ManualMatch != nil {
			protect(protected, http.MethodPost, "/matches/manual", authz.PermissionFinancialWrite, handleCreateManualMatch(cfg.ManualMatch, logger), logger)
		}

		if cfg.Approvals != nil {
			protect(protected, http.MethodGet, "/approvals", authz.PermissionApprovalDecide, handleListApprovals(cfg.Approvals, logger), logger)
			protect(protected, http.MethodGet, "/approvals/:id", authz.PermissionApprovalDecide, handleGetGenericApproval(cfg.Approvals, logger), logger)
			protect(protected, http.MethodPost, "/approvals/:id/approve", authz.PermissionApprovalDecide, handleApproveGeneric(cfg.Approvals, logger), logger)
			protect(protected, http.MethodPost, "/approvals/:id/reject", authz.PermissionApprovalDecide, handleRejectGeneric(cfg.Approvals, logger), logger)
		} else if cfg.ManualMatch != nil {
			protect(protected, http.MethodGet, "/approvals/:id", authz.PermissionApprovalDecide, handleGetApproval(cfg.ManualMatch, logger), logger)
			protect(protected, http.MethodPost, "/approvals/:id/approve", authz.PermissionApprovalDecide, handleApproveManualMatch(cfg.ManualMatch, logger), logger)
			protect(protected, http.MethodPost, "/approvals/:id/reject", authz.PermissionApprovalDecide, handleRejectManualMatch(cfg.ManualMatch, logger), logger)
		}

		if cfg.Candidates != nil {
			protect(protected, http.MethodGet, "/candidates", authz.PermissionFinancialRead, handleListCandidates(cfg.Candidates, logger), logger)
			protect(protected, http.MethodGet, "/candidates/:id", authz.PermissionFinancialRead, handleGetCandidate(cfg.Candidates, logger), logger)
			protect(protected, http.MethodPost, "/candidates/:id/accept", authz.PermissionFinancialWrite, handleAcceptCandidate(cfg.Candidates, logger), logger)
			protect(protected, http.MethodPost, "/candidates/:id/reject", authz.PermissionFinancialWrite, handleRejectCandidate(cfg.Candidates, logger), logger)
		}

		if cfg.Exception != nil {
			protect(protected, http.MethodGet, "/exceptions", authz.PermissionFinancialRead, handleListExceptions(cfg.Exception, logger), logger)
			protect(protected, http.MethodGet, "/exceptions/:id", authz.PermissionFinancialRead, handleGetException(cfg.Exception, logger), logger)
			protect(protected, http.MethodPost, "/exceptions/:id/assign", authz.PermissionExceptionInvestigate, handleAssignException(cfg.Exception, logger), logger)
			protect(protected, http.MethodPost, "/exceptions/:id/actions", authz.PermissionExceptionResolve, handleExceptionAction(cfg.Exception, logger), logger)
			protect(protected, http.MethodPost, "/exceptions/:id/request-approval", authz.PermissionExceptionResolve, handleExceptionRequestApproval(cfg.Exception, logger), logger)
			protect(protected, http.MethodPost, "/exceptions/:id/reopen", authz.PermissionExceptionApprove, handleExceptionReopen(cfg.Exception, logger), logger)
		}

		if cfg.Period != nil {
			protect(protected, http.MethodGet, "/periods", authz.PermissionFinancialRead, handleListPeriods(cfg.Period, logger), logger)
			protect(protected, http.MethodGet, "/periods/:id", authz.PermissionFinancialRead, handleGetPeriod(cfg.Period, logger), logger)
			protect(protected, http.MethodPost, "/periods", authz.PermissionPeriodWrite, handleCreatePeriod(cfg.Period, logger), logger)
			protect(protected, http.MethodPost, "/periods/:id/close", authz.PermissionPeriodClose, handleClosePeriod(cfg.Period, logger), logger)
			protect(protected, http.MethodPost, "/periods/:id/request-reopen", authz.PermissionFinancialWrite, handlePeriodRequestReopen(cfg.Period, logger), logger)
			protect(protected, http.MethodPost, "/periods/:id/late-data", authz.PermissionFinancialWrite, handlePeriodLateData(cfg.Period, logger), logger)
		}

		if cfg.Report != nil {
			protect(protected, http.MethodGet, "/reports/summary", authz.PermissionFinancialRead, handleReportSummary(cfg.Report, logger), logger)
			protect(protected, http.MethodGet, "/reports/exceptions/aging", authz.PermissionFinancialRead, handleExceptionAgingReport(cfg.Report, logger), logger)
			protect(protected, http.MethodGet, "/reports/settlement-variance", authz.PermissionFinancialRead, handleSettlementVarianceReport(cfg.Report, logger), logger)
			protect(protected, http.MethodGet, "/reports/bank-status", authz.PermissionFinancialRead, handleBankStatusReport(cfg.Report, logger), logger)
			protect(protected, http.MethodGet, "/reports/export", authz.PermissionReportExport, handleReportExport(cfg.Report, logger), logger)
		}

		if cfg.Reserve != nil {
			protect(protected, http.MethodGet, "/reserve-balances", authz.PermissionFinancialRead, handleListReserveBalances(cfg.Reserve, logger), logger)
			protect(protected, http.MethodGet, "/reserve-movements", authz.PermissionFinancialRead, handleListReserveMovements(cfg.Reserve, logger), logger)
			protect(protected, http.MethodPost, "/reserve-reconciliations", authz.PermissionFinancialWrite, handleReconcileReserve(cfg.Reserve, logger), logger)
		}

		if cfg.Payout != nil {
			protect(protected, http.MethodPost, "/payouts", authz.PermissionFinancialWrite, handleCreatePayout(cfg.Payout, logger), logger)
			protect(protected, http.MethodGet, "/payouts", authz.PermissionFinancialRead, handleListPayouts(cfg.Payout, logger), logger)
			protect(protected, http.MethodGet, "/payouts/:id", authz.PermissionFinancialRead, handleGetPayout(cfg.Payout, logger), logger)
			protect(protected, http.MethodPost, "/payouts/:id/allocate", authz.PermissionFinancialWrite, handleAllocatePayout(cfg.Payout, logger), logger)
			protect(protected, http.MethodPost, "/payouts/:id/return", authz.PermissionFinancialWrite, handleReturnPayout(cfg.Payout, logger), logger)
			protect(protected, http.MethodPatch, "/payouts/:id/status", authz.PermissionFinancialWrite, handleUpdatePayoutStatus(cfg.Payout, logger), logger)
		}

		if cfg.Bank != nil {
			protect(protected, http.MethodGet, "/bank-entries", authz.PermissionFinancialRead, handleListBankEntries(cfg.Bank, logger), logger)
			protect(protected, http.MethodGet, "/bank-entries/:id", authz.PermissionFinancialRead, handleGetBankEntry(cfg.Bank, logger), logger)
			protect(protected, http.MethodPatch, "/bank-entries/:id", authz.PermissionFinancialWrite, handleClassifyBankEntry(cfg.Bank, logger), logger)
			protect(protected, http.MethodGet, "/bank-accounts/:id/bank-summary", authz.PermissionFinancialRead, handleBankNetCredit(cfg.Bank, logger), logger)
		}

		if cfg.Imports != nil {
			protect(protected, http.MethodPost, "/imports", authz.PermissionFinancialWrite, handleUploadImport(cfg.Imports, cfg.ImportMaxBytes, logger), logger)
			protect(protected, http.MethodGet, "/imports", authz.PermissionFinancialRead, handleListImports(cfg.Imports, logger), logger)
			protect(protected, http.MethodGet, "/imports/:id", authz.PermissionFinancialRead, handleGetImport(cfg.Imports, logger), logger)
			protect(protected, http.MethodGet, "/imports/:id/errors", authz.PermissionFinancialRead, handleListImportErrors(cfg.Imports, logger), logger)
			protect(protected, http.MethodPost, "/import-uploads", authz.PermissionFinancialWrite, handlePresignImportUpload(cfg.Imports, logger), logger)
			protect(protected, http.MethodPost, "/import-uploads/complete", authz.PermissionFinancialWrite, handleCompletePresignedImport(cfg.Imports, logger), logger)
		}

		if cfg.Accounts != nil {
			protect(protected, http.MethodGet, "/provider-accounts", authz.PermissionConfigRead, handleListProviderAccounts(cfg.Accounts, logger), logger)
			protect(protected, http.MethodPost, "/provider-accounts", authz.PermissionConfigProviderWrite, handleCreateProviderAccount(cfg.Accounts, logger), logger)
			protect(protected, http.MethodGet, "/provider-accounts/:id", authz.PermissionConfigRead, handleGetProviderAccount(cfg.Accounts, logger), logger)
			protect(protected, http.MethodPatch, "/provider-accounts/:id", authz.PermissionConfigProviderWrite, handleUpdateProviderAccount(cfg.Accounts, logger), logger)

			protect(protected, http.MethodGet, "/bank-accounts", authz.PermissionConfigRead, handleListBankAccounts(cfg.Accounts, logger), logger)
			protect(protected, http.MethodPost, "/bank-accounts", authz.PermissionConfigBankWrite, handleCreateBankAccount(cfg.Accounts, logger), logger)
			protect(protected, http.MethodGet, "/bank-accounts/:id", authz.PermissionConfigRead, handleGetBankAccount(cfg.Accounts, logger), logger)
			protect(protected, http.MethodPatch, "/bank-accounts/:id", authz.PermissionConfigBankWrite, handleUpdateBankAccount(cfg.Accounts, logger), logger)
		}

		if cfg.Organizations != nil {
			protect(protected, http.MethodGet, "/organization", authz.PermissionOrganizationRead, handleGetOrganization(cfg.Organizations, logger), logger)
			protect(protected, http.MethodPatch, "/organization", authz.PermissionOrganizationWrite, handleUpdateOrganization(cfg.Organizations, logger), logger)
			// List admin-only; organization.write dipakai sebagai capability admin.
			protect(protected, http.MethodGet, "/organizations", authz.PermissionOrganizationWrite, handleListOrganizations(cfg.Organizations, logger), logger)
			protect(protected, http.MethodPost, "/organizations", authz.PermissionOrganizationWrite, handleCreateOrganization(cfg.Organizations, logger), logger)
		}
	}

	return router
}
