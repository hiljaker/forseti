package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"github.com/hiljaker/forsetti/internal/platform/config"
	"github.com/hiljaker/forsetti/internal/platform/database"
	"github.com/hiljaker/forsetti/internal/platform/observability"
	"github.com/hiljaker/forsetti/internal/repository"
	"github.com/hiljaker/forsetti/internal/seed"
)

func main() {
	bootstrap := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(); err != nil {
		bootstrap.Error("seed failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	logger := observability.NewLogger(os.Stdout, cfg.LogLevel.SlogLevel(), observability.ServiceSeed, string(cfg.AppEnv))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Open(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer pool.Close()

	if err := validateSeedEnvironment(cfg.AppEnv); err != nil {
		return err
	}

	plainPassword := strings.TrimSpace(os.Getenv("SEED_PASSWORD"))
	if plainPassword == "" {
		plainPassword = seed.DefaultPassword
	}

	repo := repository.New(pool)
	result, err := seed.Run(ctx, repo, plainPassword)
	if err != nil {
		return fmt.Errorf("seed: %w", err)
	}
	var demo seed.DemoResult
	if shouldSeedDemoData() {
		demo, err = seed.RunDemo(ctx, repo)
		if err != nil {
			return fmt.Errorf("seed demo: %w", err)
		}
	}

	logger.Info("seed complete",
		"organizations_created", result.OrganizationsCreated,
		"users_created", result.UsersCreated,
		"existing_users", result.ExistingUsers,
		"demo_provider_accounts", demo.ProviderAccounts,
		"demo_bank_accounts", demo.BankAccounts,
		"demo_expected_payments", demo.ExpectedPayments,
		"demo_provider_transactions", demo.ProviderTransactions,
		"demo_bank_entries", demo.BankEntries,
		"demo_runs_completed", demo.RunsCompleted,
		"demo_exceptions", demo.Exceptions,
	)
	return nil
}

// shouldSeedDemoData memungkinkan harness yang hanya membutuhkan identity
// (misalnya UI E2E dengan fixture sendiri) menonaktifkan dataset demo.
func shouldSeedDemoData() bool {
	raw := strings.TrimSpace(os.Getenv("SEED_DEMO_DATA"))
	if raw == "" {
		return true
	}
	parsed, err := strconv.ParseBool(raw)
	if err != nil {
		return true
	}
	return parsed
}

// validateSeedEnvironment prevents the demo seed, which creates known
// credentials, from being run against production by accident.
func validateSeedEnvironment(appEnv config.AppEnv) error {
	if appEnv != config.AppEnvProduction {
		return nil
	}
	if strings.TrimSpace(os.Getenv("ALLOW_DEMO_SEED")) != "true" {
		return errors.New("refusing to seed demo data in production; set ALLOW_DEMO_SEED=true to override")
	}
	if strings.TrimSpace(os.Getenv("SEED_PASSWORD")) == "" {
		return errors.New("SEED_PASSWORD is required when seeding demo data in production")
	}
	return nil
}
