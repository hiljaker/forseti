package main

import (
	"context"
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
