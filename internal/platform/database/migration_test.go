package database

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func migrationAdminURL(t *testing.T) (*url.URL, string) {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	return parsed, raw
}

func TestMigrationsRoundTrip(t *testing.T) {
	parsed, _ := migrationAdminURL(t)
	adminURL := *parsed
	adminURL.Path = "/postgres"

	name := "forsetti_migrate_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	admin, err := pgx.Connect(ctx, adminURL.String())
	if err != nil {
		t.Fatalf("connect admin database: %v", err)
	}
	defer func() { _ = admin.Close(context.Background()) }()
	if _, err := admin.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s", name)); err != nil {
		t.Fatalf("create migration test database: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cleanupCancel()
		conn, err := pgx.Connect(cleanupCtx, adminURL.String())
		if err != nil {
			return
		}
		defer func() { _ = conn.Close(cleanupCtx) }()
		_, _ = conn.Exec(cleanupCtx, fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", name))
	})

	testURL := *parsed
	testURL.Path = "/" + name

	if err := MigrateUp(testURL.String()); err != nil {
		t.Fatalf("MigrateUp() error = %v", err)
	}
	status, err := MigrateStatus(testURL.String())
	if err != nil {
		t.Fatalf("MigrateStatus() error = %v", err)
	}
	if !status.Applied || status.Dirty || status.Version == 0 {
		t.Fatalf("status after up = %+v", status)
	}
	latest := status.Version

	if err := MigrateDown(testURL.String(), 1); err != nil {
		t.Fatalf("MigrateDown(1) error = %v", err)
	}
	status, err = MigrateStatus(testURL.String())
	if err != nil {
		t.Fatalf("MigrateStatus(after down) error = %v", err)
	}
	if !status.Applied || status.Version != latest-1 {
		t.Fatalf("status after down 1 = %+v, want version %d", status, latest-1)
	}

	if err := MigrateUp(testURL.String()); err != nil {
		t.Fatalf("MigrateUp(re-apply) error = %v", err)
	}
	status, err = MigrateStatus(testURL.String())
	if err != nil || status.Version != latest {
		t.Fatalf("status after re-apply = %+v err=%v", status, err)
	}

	// Roll back every migration, then apply again to prove reversibility.
	if err := MigrateDown(testURL.String(), int(latest)); err != nil {
		t.Fatalf("MigrateDown(all) error = %v", err)
	}
	status, err = MigrateStatus(testURL.String())
	if err != nil {
		t.Fatalf("MigrateStatus(after full down) error = %v", err)
	}
	if status.Applied && status.Dirty {
		t.Fatalf("status after full down dirty = %+v", status)
	}
	if err := MigrateUp(testURL.String()); err != nil {
		t.Fatalf("MigrateUp(after full down) error = %v", err)
	}
	status, err = MigrateStatus(testURL.String())
	if err != nil || !status.Applied || status.Version != latest || status.Dirty {
		t.Fatalf("status after final up = %+v err=%v", status, err)
	}
}
