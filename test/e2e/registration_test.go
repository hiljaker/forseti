//go:build e2e

package e2e

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestRegisterWorkspaceWithDemoDataEndToEnd(t *testing.T) {
	baseURL := strings.TrimRight(os.Getenv("E2E_BASE_URL"), "/")
	if baseURL == "" {
		t.Skip("E2E_BASE_URL is not set")
	}

	suffix := uuid.NewString()
	slug := "ws-" + suffix[:8]
	email := "owner-" + suffix[:8] + "@example.test"
	client := newE2EClient(t, baseURL)

	response, payload := client.postJSON(t, "/v1/auth/register", map[string]any{
		"organization_name": "Workspace " + suffix[:8],
		"organization_slug": slug,
		"name":              "Owner Baru",
		"email":             email,
		"password":          "rahasia-panjang",
		"seed_demo_data":    true,
	})
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("register status = %d body=%s", response.StatusCode, payload)
	}
	var registered struct {
		AuthType     string   `json:"auth_type"`
		Roles        []string `json:"roles"`
		Organization struct {
			Slug string `json:"slug"`
		} `json:"organization"`
		Onboarding struct {
			Completed bool `json:"completed"`
		} `json:"onboarding"`
	}
	if err := json.Unmarshal(payload, &registered); err != nil {
		t.Fatalf("decode register response: %v", err)
	}
	if registered.AuthType != "session" || registered.Organization.Slug != slug {
		t.Fatalf("register response = %+v", registered)
	}
	if len(registered.Roles) != 1 || registered.Roles[0] != "admin" {
		t.Errorf("registered roles = %v, want admin", registered.Roles)
	}
	if registered.Onboarding.Completed {
		t.Error("new user onboarding.completed = true, want false")
	}

	// Admin superuser dapat mengakses approvals di workspace baru.
	response, payload = client.getJSON(t, "/v1/approvals")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("admin approvals status = %d body=%s", response.StatusCode, payload)
	}

	response, payload = client.getJSON(t, "/v1/provider-accounts")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("provider accounts status = %d body=%s", response.StatusCode, payload)
	}
	var accounts struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(payload, &accounts); err != nil {
		t.Fatalf("decode provider accounts: %v", err)
	}
	if len(accounts.Data) != 2 {
		t.Errorf("seeded provider accounts = %d, want 2", len(accounts.Data))
	}

	response, payload = client.getJSON(t, "/v1/reports/summary")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("report summary status = %d body=%s", response.StatusCode, payload)
	}
	var summary struct {
		ExpectedMinor  int64 `json:"expected_minor"`
		ExceptionCount int   `json:"exception_count"`
	}
	if err := json.Unmarshal(payload, &summary); err != nil {
		t.Fatalf("decode report summary: %v", err)
	}
	if summary.ExpectedMinor <= 0 || summary.ExceptionCount < 2 {
		t.Errorf("seeded demo summary = %+v, want expected > 0 and exceptions >= 2", summary)
	}

	response, payload = client.getJSON(t, "/v1/me")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("me status = %d body=%s", response.StatusCode, payload)
	}
	if err := json.Unmarshal(payload, &registered); err != nil {
		t.Fatalf("decode me response: %v", err)
	}
	if registered.Onboarding.Completed {
		t.Error("me onboarding.completed = true before complete, want false")
	}

	response, payload = client.postJSON(t, "/v1/me/onboarding/complete", nil)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("complete onboarding status = %d body=%s", response.StatusCode, payload)
	}
	var onboarding struct {
		Completed bool `json:"completed"`
	}
	if err := json.Unmarshal(payload, &onboarding); err != nil {
		t.Fatalf("decode onboarding response: %v", err)
	}
	if !onboarding.Completed {
		t.Error("complete onboarding completed = false, want true")
	}
	response, payload = client.getJSON(t, "/v1/me")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("me after onboarding status = %d body=%s", response.StatusCode, payload)
	}
	if err := json.Unmarshal(payload, &registered); err != nil {
		t.Fatalf("decode me response: %v", err)
	}
	if !registered.Onboarding.Completed {
		t.Error("me onboarding.completed = false after complete, want true")
	}

	// Join request + approve dalam workspace baru yang sama (client adalah Admin).
	joinEmail := "join-" + suffix[:8] + "@example.test"
	response, payload = client.postJSON(t, "/v1/auth/join-requests", map[string]any{
		"organization_slug": slug,
		"name":              "Anggota Baru",
		"email":             joinEmail,
		"password":          "rahasia-panjang",
	})
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("join request status = %d body=%s", response.StatusCode, payload)
	}
	var joinRequest struct {
		ID     uuid.UUID `json:"id"`
		Status string    `json:"status"`
	}
	if err := json.Unmarshal(payload, &joinRequest); err != nil {
		t.Fatalf("decode join request: %v", err)
	}
	if joinRequest.Status != "pending" {
		t.Fatalf("join request status = %q, want pending", joinRequest.Status)
	}

	response, payload = client.postJSON(t, "/v1/join-requests/"+joinRequest.ID.String()+"/approve", map[string]any{
		"role": "supervisor",
	})
	if response.StatusCode != http.StatusOK {
		t.Fatalf("approve join request status = %d body=%s", response.StatusCode, payload)
	}
	var approved struct {
		Status       string  `json:"status"`
		AssignedRole *string `json:"assigned_role"`
	}
	if err := json.Unmarshal(payload, &approved); err != nil {
		t.Fatalf("decode approved join request: %v", err)
	}
	if approved.Status != "approved" || approved.AssignedRole == nil || *approved.AssignedRole != "supervisor" {
		t.Errorf("approved = %+v", approved)
	}

	// Duplicate slug harus conflict.
	response, payload = client.postJSON(t, "/v1/auth/register", map[string]any{
		"organization_name": "Duplikat",
		"organization_slug": slug,
		"name":              "Orang Lain",
		"email":             "lain-" + suffix[:8] + "@example.test",
		"password":          "rahasia-panjang",
	})
	if response.StatusCode != http.StatusConflict {
		t.Errorf("duplicate slug status = %d, want 409 body=%s", response.StatusCode, payload)
	}
}

func (c *e2eClient) getJSON(t *testing.T, path string) (*http.Response, []byte) {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	response, err := c.http.Do(request)
	if err != nil {
		t.Fatalf("request %s: %v", path, err)
	}
	defer func() {
		_ = response.Body.Close()
	}()
	payload, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return response, payload
}
