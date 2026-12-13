package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/hiljaker/forseti/internal/platform/config"
	"github.com/hiljaker/forseti/internal/platform/database"
	"github.com/hiljaker/forseti/internal/platform/observability"
	"github.com/hiljaker/forseti/internal/repository"
	"github.com/hiljaker/forseti/internal/seed"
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

	result, err := seed.Run(ctx, repository.New(pool), plainPassword)
	if err != nil {
		return fmt.Errorf("seed: %w", err)
	}

	logger.Info("seed complete",
		"organizations_created", result.OrganizationsCreated,
		"users_created", result.UsersCreated,
		"existing_users", result.ExistingUsers,
	)
	return nil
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
