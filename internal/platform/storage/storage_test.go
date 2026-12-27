package storage

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
)

func TestNewS3NotConfigured(t *testing.T) {
	store, err := NewS3("", "", "", "", "")
	if err != nil {
		t.Fatalf("NewS3(empty) error = %v", err)
	}
	if err := store.Put(context.Background(), "key", strings.NewReader("x"), 1, "text/csv"); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("Put() error = %v, want ErrNotConfigured", err)
	}
	if _, err := store.Get(context.Background(), "key"); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("Get() error = %v, want ErrNotConfigured", err)
	}
	if store.URI("key") != "key" {
		t.Errorf("URI() = %q, want key", store.URI("key"))
	}
}

func TestNewS3InvalidEndpoint(t *testing.T) {
	if _, err := NewS3("not-a-url", "bucket", "auto", "key", "secret"); err == nil {
		t.Error("NewS3(invalid endpoint) error = nil, want error")
	}
}

func TestNewS3URI(t *testing.T) {
	store, err := NewS3("http://localhost:9000", "forsetti-raw", "us-east-1", "key", "secret")
	if err != nil {
		t.Fatalf("NewS3() error = %v", err)
	}
	if got := store.URI("org/1/file/2026/12/id"); got != "s3://forsetti-raw/org/1/file/2026/12/id" {
		t.Errorf("URI() = %q", got)
	}
}

func TestS3PresignPut(t *testing.T) {
	store, err := NewS3("https://account.r2.cloudflarestorage.com", "forsetti-raw", "auto", "key", "secret")
	if err != nil {
		t.Fatalf("NewS3() error = %v", err)
	}
	signed, err := store.PresignPut(context.Background(), "org/1/provider_report/2026/12/abc", 15*time.Minute)
	if err != nil {
		t.Fatalf("PresignPut() error = %v", err)
	}
	parsed, err := url.Parse(signed)
	if err != nil {
		t.Fatalf("parse presigned URL: %v", err)
	}
	if parsed.Scheme != "https" || parsed.Host != "account.r2.cloudflarestorage.com" {
		t.Errorf("url = %q", signed)
	}
	if !strings.Contains(parsed.Path, "forsetti-raw/org/1/provider_report/2026/12/abc") {
		t.Errorf("path = %q", parsed.Path)
	}
	if parsed.Query().Get("X-Amz-Signature") == "" {
		t.Errorf("missing signature query: %q", signed)
	}

	if _, err := store.PresignPut(context.Background(), "key", time.Second-1); err == nil {
		t.Error("PresignPut(expiry too short) error = nil, want error")
	}
	if _, err := store.PresignPut(context.Background(), " ", time.Minute); err == nil {
		t.Error("PresignPut(empty key) error = nil, want error")
	}
}

func TestIsNotFound(t *testing.T) {
	if IsNotFound(nil) {
		t.Error("IsNotFound(nil) = true")
	}
	if !IsNotFound(ErrNotFound) {
		t.Error("IsNotFound(ErrNotFound) = false")
	}
	if !IsNotFound(fmt.Errorf("wrapped: %w", minio.ErrorResponse{Code: "NoSuchKey"})) {
		t.Error("IsNotFound(NoSuchKey) = false")
	}
	if IsNotFound(minio.ErrorResponse{Code: "AccessDenied"}) {
		t.Error("IsNotFound(AccessDenied) = true")
	}
}
