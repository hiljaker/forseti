package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/hiljaker/forseti/internal/app"
	"github.com/hiljaker/forseti/internal/platform/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Printf("worker process started (env=%s)", cfg.AppEnv)
	if err := app.RunWorker(ctx); err != nil {
		log.Fatalf("worker: %v", err)
	}
	log.Println("worker process stopped")
}
