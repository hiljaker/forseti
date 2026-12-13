package main

import (
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/hiljaker/forseti/internal/platform/config"
	"github.com/hiljaker/forseti/internal/platform/database"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}

	action := os.Args[1]

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	switch action {
	case "up":
		err = database.MigrateUp(cfg.MigrateDatabaseURL)
	case "down":
		err = runDown(cfg.MigrateDatabaseURL)
	case "status":
		err = printStatus(cfg.MigrateDatabaseURL)
	default:
		usage()
	}

	if err != nil {
		log.Fatalf("migrate %q: %v", action, err)
	}
}

func runDown(databaseURL string) error {
	steps := 1
	if len(os.Args) > 2 {
		parsed, err := strconv.Atoi(os.Args[2])
		if err != nil || parsed < 1 {
			return fmt.Errorf("step count must be a positive integer: %q", os.Args[2])
		}
		steps = parsed
	}
	return database.MigrateDown(databaseURL, steps)
}

func printStatus(databaseURL string) error {
	status, err := database.MigrateStatus(databaseURL)
	if err != nil {
		return err
	}
	if !status.Applied {
		fmt.Println("no migrations applied")
		return nil
	}

	fmt.Printf("version=%d dirty=%t\n", status.Version, status.Dirty)
	return nil
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: migrate <up|down [steps]|status>")
	os.Exit(2)
}
