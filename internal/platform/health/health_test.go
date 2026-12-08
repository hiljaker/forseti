package health

import (
	"context"
	"errors"
	"testing"
)

type fakeChecker struct {
	name string
	err  error
}

func (c fakeChecker) Name() string {
	return c.name
}

func (c fakeChecker) Check(context.Context) error {
	return c.err
}

func TestCheckAll(t *testing.T) {
	report := CheckAll(context.Background(), []Checker{
		fakeChecker{name: "database"},
		fakeChecker{name: "queue"},
		fakeChecker{name: "storage"},
	})

	if !report.OK {
		t.Error("OK = false, want true")
	}
	for _, name := range []string{"database", "queue", "storage"} {
		if report.Checks[name] != string(StatusOK) {
			t.Errorf("%s = %q, want %q", name, report.Checks[name], StatusOK)
		}
	}
}

func TestCheckAllFailures(t *testing.T) {
	report := CheckAll(context.Background(), []Checker{
		fakeChecker{name: "database", err: errors.New("connection refused")},
		fakeChecker{name: "queue", err: ErrNotConfigured},
		fakeChecker{name: "storage"},
	})

	if report.OK {
		t.Error("OK = true, want false")
	}
	if report.Checks["database"] != string(StatusUnavailable) {
		t.Errorf("database = %q, want %q", report.Checks["database"], StatusUnavailable)
	}
	if report.Checks["queue"] != string(StatusNotConfigured) {
		t.Errorf("queue = %q, want %q", report.Checks["queue"], StatusNotConfigured)
	}
	if report.Checks["storage"] != string(StatusOK) {
		t.Errorf("storage = %q, want %q", report.Checks["storage"], StatusOK)
	}
}

func TestUnconfiguredCheckers(t *testing.T) {
	tests := map[string]Checker{
		"database": NewDB(nil),
		"queue":    NewAMQP(""),
	}

	for name, checker := range tests {
		if err := checker.Check(context.Background()); !errors.Is(err, ErrNotConfigured) {
			t.Errorf("%s.Check() error = %v, want ErrNotConfigured", name, err)
		}
	}
}

func TestNewS3(t *testing.T) {
	checker, err := NewS3("", "", "", "", "")
	if err != nil {
		t.Fatalf("NewS3(empty) error = %v", err)
	}
	if err := checker.Check(context.Background()); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("Check() error = %v, want ErrNotConfigured", err)
	}

	if _, err := NewS3("not-a-url", "bucket", "auto", "key", "secret"); err == nil {
		t.Error("NewS3(invalid endpoint) error = nil, want error")
	}
}
