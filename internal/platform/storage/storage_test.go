package storage

import (
	"context"
	"errors"
	"strings"
	"testing"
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
	store, err := NewS3("http://localhost:9000", "forseti-raw", "us-east-1", "key", "secret")
	if err != nil {
		t.Fatalf("NewS3() error = %v", err)
	}
	if got := store.URI("org/1/file/2026/12/id"); got != "s3://forseti-raw/org/1/file/2026/12/id" {
		t.Errorf("URI() = %q", got)
	}
}
