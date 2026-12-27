package app

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/hiljaker/forsetti/internal/platform/health"
	"github.com/hiljaker/forsetti/internal/platform/observability"
	transport "github.com/hiljaker/forsetti/internal/transport/http"
)

type APIDependencies struct {
	Logger                *slog.Logger
	Metrics               *observability.Metrics
	Checkers              []health.Checker
	Auth                  transport.AuthService
	APIKeys               transport.APIKeyService
	Audit                 transport.AuditService
	Configuration         transport.ConfigurationService
	Imports               transport.ImportService
	ImportMaxBytes        int64
	Webhook               transport.WebhookService
	ProviderSync          transport.ProviderSyncService
	ExpectedPayments      transport.ExpectedPaymentService
	Accounts              transport.AccountService
	Organizations         transport.OrganizationService
	Runs                  transport.RunService
	ManualMatch           transport.ManualMatchService
	Approvals             transport.ApprovalService
	Candidates            transport.CandidateService
	Exception             transport.ExceptionService
	Period                transport.PeriodService
	Report                transport.ReportService
	Reserve               transport.ReserveService
	Payout                transport.PayoutService
	Bank                  transport.BankService
	Registration          transport.RegistrationService
	RegistrationEnabled   bool
	SessionCookieSecure   bool
	AllowedOrigins        []string
	TrustedProxies        []string
	APIRateLimitPerMinute int
}

// NewAPI menyiapkan HTTP server API. Dependency wiring akan ditambahkan
// bertahap saat auth dan module lain tersedia.
func NewAPI(addr string, deps APIDependencies) *http.Server {
	server := &http.Server{
		Addr: addr,
		Handler: transport.NewRouter(transport.RouterConfig{
			Logger:                deps.Logger,
			Metrics:               deps.Metrics,
			Checkers:              deps.Checkers,
			Auth:                  deps.Auth,
			APIKeys:               deps.APIKeys,
			Audit:                 deps.Audit,
			Configuration:         deps.Configuration,
			Imports:               deps.Imports,
			ImportMaxBytes:        deps.ImportMaxBytes,
			Webhook:               deps.Webhook,
			ProviderSync:          deps.ProviderSync,
			ExpectedPayments:      deps.ExpectedPayments,
			Accounts:              deps.Accounts,
			Organizations:         deps.Organizations,
			Runs:                  deps.Runs,
			ManualMatch:           deps.ManualMatch,
			Approvals:             deps.Approvals,
			Candidates:            deps.Candidates,
			Exception:             deps.Exception,
			Period:                deps.Period,
			Report:                deps.Report,
			Reserve:               deps.Reserve,
			Payout:                deps.Payout,
			Bank:                  deps.Bank,
			Registration:          deps.Registration,
			RegistrationEnabled:   deps.RegistrationEnabled,
			SessionCookieSecure:   deps.SessionCookieSecure,
			AllowedOrigins:        deps.AllowedOrigins,
			TrustedProxies:        deps.TrustedProxies,
			APIRateLimitPerMinute: deps.APIRateLimitPerMinute,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	if deps.Logger != nil {
		server.ErrorLog = slog.NewLogLogger(deps.Logger.Handler(), slog.LevelError)
	}
	return server
}
