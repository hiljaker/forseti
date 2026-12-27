//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hiljaker/forsetti/internal/ingestion"
)

type e2eClient struct {
	baseURL string
	http    *http.Client
}

type importResponse struct {
	ID          uuid.UUID  `json:"id"`
	Status      string     `json:"status"`
	TotalRows   int        `json:"total_rows"`
	ValidRows   int        `json:"valid_rows"`
	InvalidRows int        `json:"invalid_rows"`
	Checksum    string     `json:"checksum"`
	CompletedAt *time.Time `json:"completed_at"`
}

type importUploadResponse struct {
	ImportID  uuid.UUID `json:"import_id"`
	Status    string    `json:"status"`
	Duplicate bool      `json:"duplicate"`
	Checksum  string    `json:"checksum"`
}

type importRowError struct {
	RowNumber int    `json:"row_number"`
	Field     string `json:"field"`
	ErrorCode string `json:"error_code"`
}

func TestIngestionEndToEnd(t *testing.T) {
	baseURL := strings.TrimRight(os.Getenv("E2E_BASE_URL"), "/")
	if baseURL == "" {
		t.Skip("E2E_BASE_URL is not set")
	}
	databaseURL := os.Getenv("E2E_DATABASE_URL")
	if databaseURL == "" {
		t.Fatal("E2E_DATABASE_URL is required")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect database: %v", err)
	}
	t.Cleanup(pool.Close)

	admin := newE2EClient(t, baseURL)
	login(t, admin, "nus", "admin@example.test", "forsetti-demo")
	providerAccountID := createProviderAccount(t, admin)
	analyst := newE2EClient(t, baseURL)
	login(t, analyst, "nus", "analyst@example.test", "forsetti-demo")

	csv := providerReportCSV()
	first := uploadImport(t, analyst, providerAccountID, csv)
	if first.Duplicate {
		t.Fatal("first upload marked duplicate")
	}

	batch := waitForImport(t, analyst, first.ImportID)
	if batch.Status != "completed_with_errors" {
		t.Fatalf("status = %q, want completed_with_errors", batch.Status)
	}
	if batch.TotalRows != 100 || batch.ValidRows != 97 || batch.InvalidRows != 3 {
		t.Fatalf("counters = total %d valid %d invalid %d, want 100/97/3", batch.TotalRows, batch.ValidRows, batch.InvalidRows)
	}

	rowErrors := listImportErrors(t, analyst, first.ImportID)
	if len(rowErrors) != 3 {
		t.Fatalf("row errors = %d, want 3", len(rowErrors))
	}
	wantCodes := map[string]bool{"INVALID_AMOUNT": false, "INVALID_CURRENCY": false, "INVALID_TIMESTAMP": false}
	for _, rowError := range rowErrors {
		if _, ok := wantCodes[rowError.ErrorCode]; ok {
			wantCodes[rowError.ErrorCode] = true
		}
	}
	for code, seen := range wantCodes {
		if !seen {
			t.Errorf("missing row error code %s", code)
		}
	}

	var transactionCount int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM provider_transactions
		WHERE organization_id = (SELECT id FROM organizations WHERE slug = 'nus')
		  AND provider_account_id = $1
		  AND raw_source_id IS NOT NULL
		  AND raw_row_id IS NOT NULL`, providerAccountID).Scan(&transactionCount); err != nil {
		t.Fatalf("count provider transactions: %v", err)
	}
	if transactionCount != 97 {
		t.Errorf("provider transactions = %d, want 97", transactionCount)
	}

	var outboxStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM outbox_events WHERE aggregate_id = $1`, first.ImportID).Scan(&outboxStatus); err != nil {
		t.Fatalf("query outbox: %v", err)
	}
	if outboxStatus != "published" {
		t.Errorf("outbox status = %q, want published", outboxStatus)
	}

	var auditCount int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM audit_events
		WHERE entity_type = 'import_batch' AND entity_id = $1 AND action = 'import.create'`, first.ImportID).Scan(&auditCount); err != nil {
		t.Fatalf("count audit events: %v", err)
	}
	if auditCount != 1 {
		t.Errorf("audit events = %d, want 1", auditCount)
	}

	second := uploadImport(t, analyst, providerAccountID, csv)
	if !second.Duplicate {
		t.Error("second upload Duplicate = false, want true")
	}
	if second.ImportID != first.ImportID {
		t.Errorf("duplicate import id = %s, want %s", second.ImportID, first.ImportID)
	}
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM provider_transactions
		WHERE organization_id = (SELECT id FROM organizations WHERE slug = 'nus')
		  AND provider_account_id = $1`, providerAccountID).Scan(&transactionCount); err != nil {
		t.Fatalf("count provider transactions after duplicate: %v", err)
	}
	if transactionCount != 97 {
		t.Errorf("provider transactions after duplicate = %d, want 97", transactionCount)
	}

	bankAccountID := createBankAccount(t, admin)
	bankCSV := bankStatementCSV()
	bankUpload := uploadBankStatement(t, analyst, bankAccountID, bankCSV)
	bankBatch := waitForImport(t, analyst, bankUpload.ImportID)
	if bankBatch.Status != "completed_with_errors" {
		t.Fatalf("bank status = %q, want completed_with_errors", bankBatch.Status)
	}
	if bankBatch.TotalRows != 3 || bankBatch.ValidRows != 2 || bankBatch.InvalidRows != 1 {
		t.Fatalf("bank counters = total %d valid %d invalid %d, want 3/2/1", bankBatch.TotalRows, bankBatch.ValidRows, bankBatch.InvalidRows)
	}

	var bankEntryCount int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM bank_entries
		WHERE organization_id = (SELECT id FROM organizations WHERE slug = 'nus')
		  AND import_batch_id = $1
		  AND raw_source_id IS NOT NULL
		  AND raw_row_id IS NOT NULL`, bankUpload.ImportID).Scan(&bankEntryCount); err != nil {
		t.Fatalf("count bank entries: %v", err)
	}
	if bankEntryCount != 2 {
		t.Errorf("bank entries = %d, want 2", bankEntryCount)
	}
	var creditCount, debitCount int
	if err := pool.QueryRow(ctx, `
		SELECT
			count(*) FILTER (WHERE entry_type = 'bank_credit'),
			count(*) FILTER (WHERE entry_type = 'bank_adjustment_debit')
		FROM bank_entries WHERE import_batch_id = $1`, bankUpload.ImportID).Scan(&creditCount, &debitCount); err != nil {
		t.Fatalf("count bank entry types: %v", err)
	}
	if creditCount != 1 || debitCount != 1 {
		t.Errorf("bank entry types credit=%d debit=%d, want 1/1", creditCount, debitCount)
	}
	bankDuplicate := uploadBankStatement(t, analyst, bankAccountID, bankCSV)
	if !bankDuplicate.Duplicate || bankDuplicate.ImportID != bankUpload.ImportID {
		t.Errorf("bank duplicate = %+v, want duplicate %s", bankDuplicate, bankUpload.ImportID)
	}

	webhookPayload, modificationID := webhookPayloadFor(t, pool, providerAccountID)
	sendWebhook(t, baseURL, providerAccountID, webhookPayload, true, http.StatusAccepted)
	sendWebhook(t, baseURL, providerAccountID, webhookPayload, true, http.StatusAccepted)
	sendWebhook(t, baseURL, providerAccountID, webhookPayload, false, http.StatusUnauthorized)

	var eventStatus string
	var deliveryCount int
	var storedPayload []byte
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		err := pool.QueryRow(ctx, `
			SELECT processing_status, delivery_count, payload
			FROM provider_events
			WHERE provider_account_id = $1 AND provider_event_id = $2`,
			providerAccountID, webhookEventID(webhookPayload)).Scan(&eventStatus, &deliveryCount, &storedPayload)
		if err == nil && eventStatus == "processed" {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if eventStatus != "processed" {
		t.Fatalf("webhook event status = %q, want processed", eventStatus)
	}
	if deliveryCount != 2 {
		t.Errorf("webhook delivery count = %d, want 2", deliveryCount)
	}
	if !bytes.Contains(storedPayload, []byte(`"event_id"`)) {
		t.Errorf("stored webhook payload = %s", storedPayload)
	}
	var modificationCount int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM modifications
		WHERE provider_account_id = $1 AND provider_modification_id = $2`, providerAccountID, modificationID).Scan(&modificationCount); err != nil {
		t.Fatalf("count modifications: %v", err)
	}
	if modificationCount != 1 {
		t.Errorf("modifications = %d, want 1", modificationCount)
	}
}

func createBankAccount(t *testing.T, client *e2eClient) uuid.UUID {
	t.Helper()
	body := map[string]string{
		"bank_name":             "E2E Bank",
		"account_number_masked": "****9999",
		"currency":              "IDR",
	}
	response, payload := client.postJSON(t, "/v1/bank-accounts", body)
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("create bank account status = %d body=%s", response.StatusCode, payload)
	}
	var created struct {
		ID uuid.UUID `json:"id"`
	}
	if err := json.Unmarshal(payload, &created); err != nil {
		t.Fatalf("decode bank account: %v", err)
	}
	return created.ID
}

func uploadBankStatement(t *testing.T, client *e2eClient, bankAccountID uuid.UUID, content []byte) importUploadResponse {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	if err := writer.WriteField("source_type", "bank_statement"); err != nil {
		t.Fatalf("write source_type: %v", err)
	}
	if err := writer.WriteField("bank_account_id", bankAccountID.String()); err != nil {
		t.Fatalf("write bank_account_id: %v", err)
	}
	part, err := writer.CreateFormFile("file", "bank-statement.csv")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	request, err := http.NewRequest(http.MethodPost, client.baseURL+"/v1/imports", body)
	if err != nil {
		t.Fatalf("create bank upload request: %v", err)
	}
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response, err := client.http.Do(request)
	if err != nil {
		t.Fatalf("upload bank statement: %v", err)
	}
	defer func() {
		_ = response.Body.Close()
	}()
	payload, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read bank upload response: %v", err)
	}
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("bank upload status = %d body=%s", response.StatusCode, payload)
	}
	var result importUploadResponse
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatalf("decode bank upload response: %v", err)
	}
	return result
}

func bankStatementCSV() []byte {
	reference := "E2E-" + uuid.NewString()[:8]
	return []byte("value_date,booking_date,description,reference,amount_minor,direction,balance_minor,currency\n" +
		"2026-12-12,2026-12-12,PAYOUT E2E," + reference + "-IN,972250,in,1972250,IDR\n" +
		"2026-12-12,2026-12-12,BANK FEE," + reference + "-OUT,5000,out,1967250,IDR\n" +
		"2026-12-12,2026-12-12,BAD FEE," + reference + "-BAD,0,out,1967250,IDR\n")
}

func webhookPayloadFor(t *testing.T, pool *pgxpool.Pool, providerAccountID uuid.UUID) ([]byte, string) {
	t.Helper()
	var transactionID string
	if err := pool.QueryRow(context.Background(), `
		SELECT provider_transaction_id FROM provider_transactions
		WHERE provider_account_id = $1
		ORDER BY id LIMIT 1`, providerAccountID).Scan(&transactionID); err != nil {
		t.Fatalf("get provider transaction for webhook: %v", err)
	}
	modificationID := "rf_e2e_" + uuid.NewString()
	payload, err := json.Marshal(map[string]any{
		"event_id":                "evt_e2e_" + uuid.NewString(),
		"event_type":              "payment.refunded",
		"occurred_at":             time.Now().UTC().Format(time.RFC3339),
		"provider_transaction_id": transactionID,
		"status":                  "SUCCEEDED",
		"modification": map[string]any{
			"provider_modification_id": modificationID,
			"type":                     "refund",
			"amount_minor":             1000,
			"currency":                 "IDR",
			"status":                   "succeeded",
			"occurred_at":              time.Now().UTC().Format(time.RFC3339),
			"original_reference":       transactionID,
		},
	})
	if err != nil {
		t.Fatalf("marshal webhook payload: %v", err)
	}
	return payload, modificationID
}

func webhookEventID(payload []byte) string {
	var value struct {
		EventID string `json:"event_id"`
	}
	_ = json.Unmarshal(payload, &value)
	return value.EventID
}

func sendWebhook(t *testing.T, baseURL string, providerAccountID uuid.UUID, payload []byte, validSignature bool, wantStatus int) {
	t.Helper()
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	secret := os.Getenv("WEBHOOK_SECRET_BETA")
	if secret == "" {
		t.Fatal("WEBHOOK_SECRET_BETA is required")
	}
	signature := ingestion.SignWebhook(secret, "beta", providerAccountID, timestamp, payload)
	if !validSignature {
		signature = "sha256=invalid"
	}
	request, err := http.NewRequest(http.MethodPost, baseURL+"/v1/webhooks/beta/"+providerAccountID.String(), bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("create webhook request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(ingestion.WebhookTimestampHeader, timestamp)
	request.Header.Set(ingestion.WebhookSignatureHeader, signature)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("send webhook: %v", err)
	}
	defer func() {
		_ = response.Body.Close()
	}()
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != wantStatus {
		t.Fatalf("webhook status = %d, want %d body=%s", response.StatusCode, wantStatus, body)
	}
}

func newE2EClient(t *testing.T, baseURL string) *e2eClient {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	return &e2eClient{
		baseURL: baseURL,
		http:    &http.Client{Jar: jar, Timeout: 15 * time.Second},
	}
}

func login(t *testing.T, client *e2eClient, organization, email, password string) {
	t.Helper()
	body := map[string]string{
		"organization_slug": organization,
		"email":             email,
		"password":          password,
	}
	response, payload := client.postJSON(t, "/v1/auth/login", body)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("login %s status = %d body=%s", email, response.StatusCode, payload)
	}
}

func createProviderAccount(t *testing.T, client *e2eClient) uuid.UUID {
	t.Helper()
	body := map[string]string{
		"provider_code":        "beta",
		"name":                 "E2E Beta",
		"external_account_ref": "e2e-" + uuid.NewString(),
	}
	response, payload := client.postJSON(t, "/v1/provider-accounts", body)
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("create provider account status = %d body=%s", response.StatusCode, payload)
	}
	var created struct {
		ID uuid.UUID `json:"id"`
	}
	if err := json.Unmarshal(payload, &created); err != nil {
		t.Fatalf("decode provider account: %v", err)
	}
	return created.ID
}

func uploadImport(t *testing.T, client *e2eClient, providerAccountID uuid.UUID, content []byte) importUploadResponse {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	if err := writer.WriteField("source_type", "provider_report"); err != nil {
		t.Fatalf("write source_type: %v", err)
	}
	if err := writer.WriteField("provider_account_id", providerAccountID.String()); err != nil {
		t.Fatalf("write provider_account_id: %v", err)
	}
	part, err := writer.CreateFormFile("file", "provider-report.csv")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	request, err := http.NewRequest(http.MethodPost, client.baseURL+"/v1/imports", body)
	if err != nil {
		t.Fatalf("create upload request: %v", err)
	}
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response, err := client.http.Do(request)
	if err != nil {
		t.Fatalf("upload import: %v", err)
	}
	defer func() {
		_ = response.Body.Close()
	}()
	payload, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read upload response: %v", err)
	}
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("upload status = %d body=%s", response.StatusCode, payload)
	}
	var result importUploadResponse
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatalf("decode upload response: %v", err)
	}
	return result
}

func waitForImport(t *testing.T, client *e2eClient, importID uuid.UUID) importResponse {
	t.Helper()
	timeout := 90 * time.Second
	if value := os.Getenv("E2E_TIMEOUT"); value != "" {
		parsed, err := time.ParseDuration(value)
		if err != nil {
			t.Fatalf("parse E2E_TIMEOUT: %v", err)
		}
		timeout = parsed
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		response, err := client.http.Get(client.baseURL + "/v1/imports/" + importID.String())
		if err != nil {
			t.Fatalf("get import: %v", err)
		}
		payload, err := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if err != nil {
			t.Fatalf("read import response: %v", err)
		}
		if response.StatusCode != http.StatusOK {
			t.Fatalf("get import status = %d body=%s", response.StatusCode, payload)
		}
		var batch importResponse
		if err := json.Unmarshal(payload, &batch); err != nil {
			t.Fatalf("decode import response: %v", err)
		}
		switch batch.Status {
		case "completed", "completed_with_errors", "failed":
			return batch
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("import %s did not finish within %s", importID, timeout)
	return importResponse{}
}

func listImportErrors(t *testing.T, client *e2eClient, importID uuid.UUID) []importRowError {
	t.Helper()
	response, err := client.http.Get(client.baseURL + "/v1/imports/" + importID.String() + "/errors")
	if err != nil {
		t.Fatalf("list import errors: %v", err)
	}
	defer func() {
		_ = response.Body.Close()
	}()
	payload, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read import errors: %v", err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("list import errors status = %d body=%s", response.StatusCode, payload)
	}
	var result struct {
		Data []importRowError `json:"data"`
	}
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatalf("decode import errors: %v", err)
	}
	return result.Data
}

func (c *e2eClient) postJSON(t *testing.T, path string, body any) (*http.Response, []byte) {
	t.Helper()
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	request, err := http.NewRequest(http.MethodPost, c.baseURL+path, bytes.NewReader(encoded))
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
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

func providerReportCSV() []byte {
	var builder strings.Builder
	builder.WriteString("provider_transaction_id,amount_minor,currency,status_raw,occurred_at,settled_at,parent_provider_transaction_id\n")
	prefix := "py_e2e_" + uuid.NewString()[:8]
	validIndex := 0
	for index := 0; index < 100; index++ {
		switch index {
		case 10:
			builder.WriteString(fmt.Sprintf("%s_invalid_amount,0,IDR,SUCCEEDED,2026-12-12T10:00:00Z,,\n", prefix))
			continue
		case 50:
			builder.WriteString(fmt.Sprintf("%s_invalid_currency,1000,RUPA,SUCCEEDED,2026-12-12T10:00:00Z,,\n", prefix))
			continue
		case 90:
			builder.WriteString(fmt.Sprintf("%s_invalid_time,1000,IDR,SUCCEEDED,not-a-time,,\n", prefix))
			continue
		}
		status := "SUCCEEDED"
		if validIndex%10 == 0 {
			status = "SETTLED"
		}
		builder.WriteString(fmt.Sprintf("%s_%03d,1000,IDR,%s,2026-12-12T10:00:00Z,,\n", prefix, validIndex, status))
		validIndex++
	}
	return []byte(builder.String())
}
