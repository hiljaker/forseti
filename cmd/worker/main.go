package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/hiljaker/forseti/internal/app"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Println("worker process started")
	if err := app.RunWorker(ctx); err != nil {
		log.Fatalf("worker: %v", err)
	}
	log.Println("worker process stopped")
}
