package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/hiljaker/forsetti/internal/loadgen"
	"github.com/hiljaker/forsetti/internal/platform/config"
	"github.com/hiljaker/forsetti/internal/platform/database"
	"github.com/hiljaker/forsetti/internal/platform/observability"
)

func main() {
	bootstrap := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(); err != nil {
		bootstrap.Error("loadgen failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if err := validateLoadgenEnvironment(cfg.AppEnv); err != nil {
		return err
	}

	logger := observability.NewLogger(os.Stdout, cfg.LogLevel.SlogLevel(), observability.ServiceLoadgen, string(cfg.AppEnv))
	slog.SetDefault(logger)

	defaults := loadgen.DefaultOptions()
	org := flag.String("org", defaults.OrganizationSlug, "organization slug untuk dataset load")
	password := flag.String("password", defaults.Password, "password user analyst load test")
	providerAccounts := flag.Int("provider-accounts", defaults.ProviderAccounts, "jumlah provider account load")
	transactionsPerAccount := flag.Int("transactions-per-account", defaults.TransactionsPerAccount, "jumlah provider transaction per account")
	expectedPerAccount := flag.Int("expected-per-account", defaults.ExpectedPerAccount, "jumlah expected payment per account")
	bankAccounts := flag.Int("bank-accounts", defaults.BankAccounts, "jumlah bank account load")
	bankEntriesPerAccount := flag.Int("bank-entries-per-account", defaults.BankEntriesPerAccount, "jumlah bank entry per bank account")
	flag.Parse()

	options := loadgen.Options{
		OrganizationSlug:       strings.TrimSpace(*org),
		Password:               *password,
		ProviderAccounts:       *providerAccounts,
		TransactionsPerAccount: *transactionsPerAccount,
		ExpectedPerAccount:     *expectedPerAccount,
		BankAccounts:           *bankAccounts,
		BankEntriesPerAccount:  *bankEntriesPerAccount,
	}
	if err := options.Validate(); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Open(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer pool.Close()

	result, err := loadgen.Generate(ctx, pool, options)
	if err != nil {
		return err
	}

	logger.Info("loadgen complete",
		"organization_id", result.OrganizationID,
		"reused", result.Reused,
		"elapsed_ms", result.Elapsed.Milliseconds(),
		"provider_accounts", len(result.ProviderAccounts),
		"bank_accounts", len(result.BankAccounts),
		"expected_payments", result.Counts.ExpectedPayments,
		"payment_attempts", result.Counts.ProviderAttempts,
		"provider_transactions", result.Counts.ProviderTransactions,
		"provider_events", result.Counts.ProviderEvents,
		"financial_entries", result.Counts.FinancialEntries,
		"bank_entries", result.Counts.BankEntries,
	)
	return nil
}

// validateLoadgenEnvironment mencegah generator data sintetis besar dijalankan
// tanpa sengaja pada production.
func validateLoadgenEnvironment(appEnv config.AppEnv) error {
	if appEnv != config.AppEnvProduction {
		return nil
	}
	if strings.TrimSpace(os.Getenv("ALLOW_LOADGEN")) != "true" {
		return errors.New("refusing to generate load data in production; set ALLOW_LOADGEN=true to override")
	}
	if strings.TrimSpace(os.Getenv("DATABASE_URL")) == "" {
		return errors.New("DATABASE_URL is required in production")
	}
	return nil
}
