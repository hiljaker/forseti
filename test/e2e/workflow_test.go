//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

type workflowResponse struct {
	ID            uuid.UUID  `json:"id"`
	RunID         uuid.UUID  `json:"run_id"`
	Status        string     `json:"status"`
	RunNumber     int        `json:"run_number"`
	ClosedAt      *time.Time `json:"closed_at"`
	Version       int        `json:"version"`
	ApprovalID    *uuid.UUID `json:"approval_id"`
	EntityID      uuid.UUID  `json:"entity_id"`
	ReasonCode    string     `json:"reason_code"`
	Severity      string     `json:"severity"`
	ExpectedMinor int64      `json:"expected_minor"`
}

func TestMainWorkflowEndToEnd(t *testing.T) {
	baseURL := strings.TrimRight(os.Getenv("E2E_BASE_URL"), "/")
	if baseURL == "" {
		t.Skip("E2E_BASE_URL is not set")
	}
	password := os.Getenv("SEED_PASSWORD")
	if password == "" {
		password = "forsetti-demo"
	}

	admin := newE2EClient(t, baseURL)
	analyst := newE2EClient(t, baseURL)
	supervisor := newE2EClient(t, baseURL)
	login(t, admin, "nus", "admin@example.test", password)
	login(t, analyst, "nus", "analyst@example.test", password)
	login(t, supervisor, "nus", "supervisor@example.test", password)

	providerAccountID := createProviderAccount(t, admin)

	suffix := uuid.NewString()
	reference := "ORD-WF-" + suffix[:8]
	ruleStatus, ruleBody := admin.postJSON(t, "/v1/rules", map[string]any{
		"layer":           "payment",
		"name":            "workflow-rule-" + suffix[:8],
		"priority":        1,
		"match_type":      "exact",
		"tolerance_minor": 0,
		"conditions": []map[string]any{{
			"field":    "reference_match",
			"operator": "eq",
			"value":    true,
		}},
	})
	if ruleStatus.StatusCode != http.StatusCreated {
		t.Fatalf("create rule status = %d body=%s", ruleStatus.StatusCode, ruleBody)
	}

	now := time.Now().UTC()
	gmt7 := time.FixedZone("GMT+7", 7*60*60)
	localNow := now.In(gmt7)
	periodStart := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, gmt7).AddDate(0, 0, -3)
	periodEnd := periodStart.AddDate(0, 0, 6)
	startDate := periodStart.Format("2006-01-02")
	endDate := periodEnd.Format("2006-01-02")
	status, periodBody := admin.postJSON(t, "/v1/periods", map[string]any{
		"start_date": startDate,
		"end_date":   endDate,
		"timezone":   "GMT+7",
	})
	if status.StatusCode != http.StatusCreated {
		t.Fatalf("create period status = %d body=%s", status.StatusCode, periodBody)
	}
	var period workflowResponse
	if err := json.Unmarshal(periodBody, &period); err != nil {
		t.Fatalf("decode period: %v", err)
	}

	// Matched expected payment and one overdue payment that must open an exception.
	status, matchedBody := workflowPostWithKey(t, analyst, "/v1/expected-payments", "wf-match-"+suffix, map[string]any{
		"provider_account_id":   providerAccountID,
		"merchant_order_ref":    reference,
		"expected_amount_minor": 1_000_000,
		"currency":              "IDR",
		"due_at":                now.Format(time.RFC3339),
	})
	if status.StatusCode != http.StatusCreated {
		t.Fatalf("create matched expected payment status = %d body=%s", status.StatusCode, matchedBody)
	}
	var matchedPayment workflowResponse
	if err := json.Unmarshal(matchedBody, &matchedPayment); err != nil {
		t.Fatalf("decode matched expected payment: %v", err)
	}

	status, overdueBody := workflowPostWithKey(t, analyst, "/v1/expected-payments", "wf-overdue-"+suffix, map[string]any{
		"provider_account_id":   providerAccountID,
		"merchant_order_ref":    "ORD-WF-OVERDUE-" + suffix[:8],
		"expected_amount_minor": 500_000,
		"currency":              "IDR",
		"due_at":                now.Add(-time.Hour).Format(time.RFC3339),
	})
	if status.StatusCode != http.StatusCreated {
		t.Fatalf("create overdue expected payment status = %d body=%s", status.StatusCode, overdueBody)
	}
	var overduePayment workflowResponse
	if err := json.Unmarshal(overdueBody, &overduePayment); err != nil {
		t.Fatalf("decode overdue expected payment: %v", err)
	}

	reportCSV := fmt.Sprintf(
		"provider_transaction_id,amount_minor,currency,status_raw,occurred_at,settled_at,parent_provider_transaction_id\n%s,1000000,IDR,SUCCEEDED,%s,,%s\n",
		"wf-tx-"+suffix[:8], now.Format(time.RFC3339), reference,
	)
	upload := uploadImport(t, analyst, providerAccountID, []byte(reportCSV))
	batch := waitForImport(t, analyst, upload.ImportID)
	if batch.Status != "completed" || batch.ValidRows != 1 {
		t.Fatalf("import status = %+v, want completed with 1 valid row", batch)
	}

	status, runBody := analyst.postJSON(t, "/v1/reconciliation-runs", map[string]any{
		"provider_account_id": providerAccountID,
		"period_id":           period.ID,
		"layer":               "payment",
		"from":                startDate,
		"to":                  endDate,
	})
	if status.StatusCode != http.StatusAccepted {
		t.Fatalf("create run status = %d body=%s", status.StatusCode, runBody)
	}
	var accepted workflowResponse
	if err := json.Unmarshal(runBody, &accepted); err != nil {
		t.Fatalf("decode run accepted: %v", err)
	}
	waitForRun(t, analyst, accepted.RunID)

	status, summaryBody := workflowRequest(t, analyst, http.MethodGet, "/v1/reconciliation-runs/"+accepted.RunID.String()+"/summary", nil, nil)
	if status.StatusCode != http.StatusOK {
		t.Fatalf("run summary status = %d body=%s", status.StatusCode, summaryBody)
	}
	var summary struct {
		AllocatedMinor       int64 `json:"allocated_minor"`
		MatchedExpectedCount int   `json:"matched_expected_count"`
		ExceptionCount       int   `json:"exception_count"`
	}
	if err := json.Unmarshal(summaryBody, &summary); err != nil {
		t.Fatalf("decode run summary: %v", err)
	}
	if summary.AllocatedMinor != 1_000_000 || summary.MatchedExpectedCount != 1 || summary.ExceptionCount != 1 {
		t.Fatalf("run summary = %+v, want allocated 1000000 matched 1 exception 1", summary)
	}

	status, exceptionsBody := workflowRequest(t, analyst, http.MethodGet, "/v1/exceptions?status=open&severity=high", nil, nil)
	if status.StatusCode != http.StatusOK {
		t.Fatalf("list exceptions status = %d body=%s", status.StatusCode, exceptionsBody)
	}
	var exceptions struct {
		Data []struct {
			ID         uuid.UUID `json:"id"`
			EntityID   uuid.UUID `json:"entity_id"`
			ReasonCode string    `json:"reason_code"`
			Severity   string    `json:"severity"`
			Status     string    `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(exceptionsBody, &exceptions); err != nil {
		t.Fatalf("decode exceptions: %v", err)
	}
	var exceptionID uuid.UUID
	for _, item := range exceptions.Data {
		if item.EntityID == overduePayment.ID && item.ReasonCode == "MISSING_PROVIDER_RECORD" {
			exceptionID = item.ID
		}
	}
	if exceptionID == uuid.Nil {
		t.Fatalf("open exception for overdue payment %s not found in %s", overduePayment.ID, exceptionsBody)
	}

	// Close is blocked while a high exception is open.
	status, blockedBody := supervisor.postJSON(t, "/v1/periods/"+period.ID.String()+"/close", map[string]any{"note": "attempt"})
	if status.StatusCode != http.StatusConflict {
		t.Fatalf("close with open high exception status = %d body=%s, want 409", status.StatusCode, blockedBody)
	}

	status, actionBody := analyst.postJSON(t, "/v1/exceptions/"+exceptionID.String()+"/actions", map[string]any{
		"resolution_type": "refund",
		"reason_code":     "MISSING_PROVIDER_RECORD",
		"note":            "Workflow resolution",
		"evidence":        map[string]any{"reference": reference},
	})
	if status.StatusCode != http.StatusAccepted {
		t.Fatalf("submit resolution status = %d body=%s", status.StatusCode, actionBody)
	}
	var action workflowResponse
	if err := json.Unmarshal(actionBody, &action); err != nil {
		t.Fatalf("decode action response: %v", err)
	}
	if action.ApprovalID == nil || *action.ApprovalID == uuid.Nil {
		t.Fatalf("action approval_id missing: %s", actionBody)
	}

	// Concurrent approval requests: effect must happen once.
	var wg sync.WaitGroup
	results := make([]int, 2)
	bodies := make([][]byte, 2)
	errs := make([]error, 2)
	for index := range results {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			response, body, err := workflowRequestNoFatal(supervisor, http.MethodPost, "/v1/approvals/"+action.ApprovalID.String()+"/approve", map[string]any{"note": "approved"}, nil)
			if err != nil {
				errs[index] = err
				return
			}
			results[index] = response.StatusCode
			bodies[index] = body
		}(index)
	}
	wg.Wait()
	success, conflict := 0, 0
	for index := range results {
		if errs[index] != nil {
			t.Fatalf("concurrent approve error = %v", errs[index])
		}
		switch results[index] {
		case http.StatusOK:
			success++
		case http.StatusConflict:
			conflict++
		default:
			t.Fatalf("concurrent approve status[%d] = %d body=%s", index, results[index], bodies[index])
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatalf("concurrent approve success=%d conflict=%d, want 1/1", success, conflict)
	}

	status, detailBody := workflowRequest(t, analyst, http.MethodGet, "/v1/exceptions/"+exceptionID.String(), nil, nil)
	if status.StatusCode != http.StatusOK {
		t.Fatalf("exception detail status = %d body=%s", status.StatusCode, detailBody)
	}
	var detail struct {
		Status         string `json:"status"`
		ResolutionType string `json:"resolution_type"`
	}
	if err := json.Unmarshal(detailBody, &detail); err != nil {
		t.Fatalf("decode exception detail: %v", err)
	}
	if detail.Status != "closed" || detail.ResolutionType != "refund" {
		t.Fatalf("exception detail = %+v, want closed refund", detail)
	}

	status, closeBody := supervisor.postJSON(t, "/v1/periods/"+period.ID.String()+"/close", map[string]any{"note": "Workflow close"})
	if status.StatusCode != http.StatusOK {
		t.Fatalf("close period status = %d body=%s", status.StatusCode, closeBody)
	}
	var closed workflowResponse
	if err := json.Unmarshal(closeBody, &closed); err != nil {
		t.Fatalf("decode closed period: %v", err)
	}
	if closed.Status != "closed" || closed.ClosedAt == nil {
		t.Fatalf("closed period = %+v", closed)
	}
	status, closeAgainBody := supervisor.postJSON(t, "/v1/periods/"+period.ID.String()+"/close", map[string]any{"note": "again"})
	if status.StatusCode != http.StatusOK {
		t.Fatalf("idempotent close status = %d body=%s", status.StatusCode, closeAgainBody)
	}
	var closedAgain workflowResponse
	if err := json.Unmarshal(closeAgainBody, &closedAgain); err != nil {
		t.Fatalf("decode idempotent close: %v", err)
	}
	if closedAgain.Version != closed.Version || closedAgain.ClosedAt == nil || !closedAgain.ClosedAt.Equal(*closed.ClosedAt) {
		t.Fatalf("idempotent close changed period: before=%+v after=%+v", closed, closedAgain)
	}
	status, auditBody := workflowRequest(t, supervisor, http.MethodGet, "/v1/audit-events?entity_type=period&entity_id="+period.ID.String()+"&action=period.close", nil, nil)
	if status.StatusCode != http.StatusOK {
		t.Fatalf("list close audit status = %d body=%s", status.StatusCode, auditBody)
	}
	var auditList struct {
		Data []struct {
			Action string `json:"action"`
		} `json:"data"`
	}
	if err := json.Unmarshal(auditBody, &auditList); err != nil {
		t.Fatalf("decode audit list: %v", err)
	}
	if len(auditList.Data) != 1 {
		t.Errorf("period.close audit events = %d, want 1 (idempotent close must not add audit)", len(auditList.Data))
	}

	status, reportBody := workflowRequest(t, supervisor, http.MethodGet, "/v1/reports/summary?period_id="+period.ID.String(), nil, nil)
	if status.StatusCode != http.StatusOK {
		t.Fatalf("report summary status = %d body=%s", status.StatusCode, reportBody)
	}
	var reportSummary workflowResponse
	if err := json.Unmarshal(reportBody, &reportSummary); err != nil {
		t.Fatalf("decode report summary: %v", err)
	}
	if reportSummary.ExpectedMinor == 0 {
		t.Errorf("report expected_minor = 0, want >0: %s", reportBody)
	}
	if matchedPayment.ID == uuid.Nil {
		t.Error("matched expected payment id is nil")
	}
}

func workflowPostWithKey(t *testing.T, client *e2eClient, path, key string, body any) (*http.Response, []byte) {
	t.Helper()
	return workflowRequest(t, client, http.MethodPost, path, body, map[string]string{"Idempotency-Key": key})
}

func workflowRequest(t *testing.T, client *e2eClient, method, path string, body any, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	response, payload, err := workflowRequestNoFatal(client, method, path, body, headers)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	return response, payload
}

func workflowRequestNoFatal(client *e2eClient, method, path string, body any, headers map[string]string) (*http.Response, []byte, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, nil, err
		}
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(context.Background(), method, client.baseURL+path, reader)
	if err != nil {
		return nil, nil, err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response, err := client.http.Do(request)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = response.Body.Close() }()
	payload, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, nil, err
	}
	return response, payload, nil
}

func waitForRun(t *testing.T, client *e2eClient, runID uuid.UUID) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		status, body := workflowRequest(t, client, http.MethodGet, "/v1/reconciliation-runs/"+runID.String(), nil, nil)
		if status.StatusCode != http.StatusOK {
			t.Fatalf("get run status = %d body=%s", status.StatusCode, body)
		}
		var run struct {
			Status       string `json:"status"`
			ErrorMessage string `json:"error_message"`
		}
		if err := json.Unmarshal(body, &run); err != nil {
			t.Fatalf("decode run: %v", err)
		}
		switch run.Status {
		case "completed":
			return
		case "failed":
			t.Fatalf("run failed: %s", run.ErrorMessage)
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatalf("run %s did not complete in time", runID)
}
