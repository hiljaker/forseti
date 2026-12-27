//go:build load

package load

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hiljaker/forsetti/internal/accounts"
	"github.com/hiljaker/forsetti/internal/approval"
	"github.com/hiljaker/forsetti/internal/audit"
	"github.com/hiljaker/forsetti/internal/auth"
	"github.com/hiljaker/forsetti/internal/bank"
	"github.com/hiljaker/forsetti/internal/configuration"
	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/exception"
	"github.com/hiljaker/forsetti/internal/loadgen"
	"github.com/hiljaker/forsetti/internal/matching"
	"github.com/hiljaker/forsetti/internal/organization"
	"github.com/hiljaker/forsetti/internal/payout"
	"github.com/hiljaker/forsetti/internal/period"
	"github.com/hiljaker/forsetti/internal/platform/database"
	"github.com/hiljaker/forsetti/internal/platform/observability"
	"github.com/hiljaker/forsetti/internal/reporting"
	"github.com/hiljaker/forsetti/internal/repository"
	"github.com/hiljaker/forsetti/internal/reserve"
	transport "github.com/hiljaker/forsetti/internal/transport/http"
)

const maxReconciliationDuration = 5 * time.Minute

func TestLoadScenario100k(t *testing.T) {
	pool := newLoadDatabase(t)
	ctx := context.Background()

	t.Run("generate 100k dataset deterministically", func(t *testing.T) {
		result, err := loadgen.Generate(ctx, pool, loadgen.DefaultOptions())
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		want := loadgen.Counts{
			ExpectedPayments:     10_000,
			ProviderAttempts:     10_000,
			ProviderTransactions: 100_000,
			ProviderEvents:       100_000,
			FinancialEntries:     100_000,
			BankEntries:          10_000,
		}
		if result.Counts != want {
			t.Fatalf("counts = %+v, want %+v", result.Counts, want)
		}
		if len(result.ProviderAccounts) != 20 || len(result.BankAccounts) != 2 {
			t.Fatalf("accounts = %d provider, %d bank; want 20/2", len(result.ProviderAccounts), len(result.BankAccounts))
		}
		t.Logf("load dataset generated: elapsed=%s counts=%+v", result.Elapsed, result.Counts)

		rerun, err := loadgen.Generate(ctx, pool, loadgen.DefaultOptions())
		if err != nil {
			t.Fatalf("Generate(rerun) error = %v", err)
		}
		if !rerun.Reused || rerun.Counts != want {
			t.Fatalf("rerun result = %+v, want reused with same counts", rerun)
		}

		var piiCount int64
		if err := pool.QueryRow(ctx, `
			SELECT count(*) FROM provider_events
			WHERE organization_id = $1
			  AND (payload::text LIKE '%@%'
			       OR payload ?| ARRAY['email','phone','name','address','card_number','customer'])`,
			result.OrganizationID,
		).Scan(&piiCount); err != nil {
			t.Fatalf("check PII: %v", err)
		}
		if piiCount != 0 {
			t.Fatalf("provider_events with PII-like fields = %d, want 0", piiCount)
		}
	})

	result, err := loadgen.Generate(ctx, pool, loadgen.DefaultOptions())
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	tenant, err := repository.NewTenant(result.OrganizationID)
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	repo := repository.New(pool)
	runService := matching.NewRunService(repo)

	reconciliationElapsed := t.Run("reconcile full dataset within 5 minutes", func(t *testing.T) {
		start := time.Now()
		auditInfo := matching.AuditInfo{ActorType: domain.AuditActorSystem, RequestID: "load-test"}
		type runSpec struct {
			label string
			input matching.CreateRunInput
		}
		specs := make([]runSpec, 0, len(result.ProviderAccounts)+len(result.BankAccounts))
		for _, providerAccountID := range result.ProviderAccounts {
			specs = append(specs, runSpec{
				label: "payment",
				input: matching.CreateRunInput{
					ProviderAccountID: providerAccountID,
					Layer:             domain.RuleLayerPayment,
					From:              loadgen.WindowFrom,
					To:                loadgen.WindowTo,
				},
			})
		}
		for index := range result.BankAccounts {
			bankAccountID := result.BankAccounts[index]
			specs = append(specs, runSpec{
				label: "bank",
				input: matching.CreateRunInput{
					ProviderAccountID: result.ProviderAccounts[0],
					BankAccountID:     &bankAccountID,
					Layer:             domain.RuleLayerBank,
					From:              loadgen.WindowFrom,
					To:                loadgen.WindowTo,
				},
			})
		}

		// Simulasikan beberapa worker yang memproses run untuk provider/bank
		// account berbeda secara paralel.
		const runWorkers = 8
		semaphore := make(chan struct{}, runWorkers)
		runErrors := make(chan error, len(specs))
		var runWaitGroup sync.WaitGroup
		for _, spec := range specs {
			runWaitGroup.Add(1)
			go func(spec runSpec) {
				defer runWaitGroup.Done()
				semaphore <- struct{}{}
				defer func() { <-semaphore }()
				run, err := runService.CreateRun(ctx, tenant, auditInfo, spec.input)
				if err != nil {
					runErrors <- fmt.Errorf("CreateRun(%s) error = %w", spec.label, err)
					return
				}
				if err := runService.ProcessRun(ctx, tenant, run.ID); err != nil {
					runErrors <- fmt.Errorf("ProcessRun(%s %s) error = %w", spec.label, run.ID, err)
					return
				}
				completed, err := runService.Get(ctx, tenant, run.ID)
				if err != nil {
					runErrors <- fmt.Errorf("GetRun(%s %s) error = %w", spec.label, run.ID, err)
					return
				}
				if completed.Status != domain.ReconciliationRunStatusCompleted {
					runErrors <- fmt.Errorf("%s run %s status = %q error=%v, want completed", spec.label, run.ID, completed.Status, completed.ErrorMessage)
				}
			}(spec)
		}
		runWaitGroup.Wait()
		close(runErrors)
		for err := range runErrors {
			t.Fatal(err)
		}
		elapsed := time.Since(start)

		var completedRuns, activeAllocations, exceptions int
		if err := pool.QueryRow(ctx, `
			SELECT
				(SELECT count(*) FROM reconciliation_runs WHERE organization_id = $1 AND status = 'completed'),
				(SELECT count(*) FROM allocations WHERE organization_id = $1 AND status = 'active'),
				(SELECT count(*) FROM exception_cases WHERE organization_id = $1 AND reason_code = 'MISSING_PROVIDER_RECORD')`,
			result.OrganizationID,
		).Scan(&completedRuns, &activeAllocations, &exceptions); err != nil {
			t.Fatalf("query reconciliation result: %v", err)
		}
		if completedRuns != 22 {
			t.Errorf("completed runs = %d, want 22 (20 payment + 2 bank)", completedRuns)
		}
		if activeAllocations != 2_500 {
			t.Errorf("active allocations = %d, want 2500", activeAllocations)
		}
		if exceptions != 7_500 {
			t.Errorf("missing provider exceptions = %d, want 7500", exceptions)
		}
		t.Logf("reconciliation elapsed=%s (completed_runs=%d allocations=%d exceptions=%d)", elapsed, completedRuns, activeAllocations, exceptions)
		if elapsed > maxReconciliationDuration {
			t.Fatalf("reconciliation elapsed = %s, want <= %s", elapsed, maxReconciliationDuration)
		}
	})
	if !reconciliationElapsed {
		t.Fatal("reconciliation subtest failed")
	}

	t.Run("API read p95 <= 300ms", func(t *testing.T) {
		measureAPIReadP95(t, ctx, pool, repo, result.OrganizationID)
	})
}

func newLoadDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	adminURL := *parsed
	adminURL.Path = "/postgres"
	name := "forsetti_load_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	admin, err := pgx.Connect(ctx, adminURL.String())
	if err != nil {
		t.Fatalf("connect admin database: %v", err)
	}
	defer func() { _ = admin.Close(context.Background()) }()
	if _, err := admin.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s", name)); err != nil {
		t.Fatalf("create load test database: %v", err)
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
	if err := database.MigrateUp(testURL.String()); err != nil {
		t.Fatalf("MigrateUp() error = %v", err)
	}
	pool, err := database.Open(context.Background(), testURL.String(), 20)
	if err != nil {
		t.Fatalf("database.Open() error = %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func measureAPIReadP95(t *testing.T, ctx context.Context, pool *pgxpool.Pool, repo *repository.Repository, organizationID uuid.UUID) {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	authService := auth.NewService(repo, time.Hour)
	runService := matching.NewRunService(repo)
	manualMatchService := matching.NewManualService(repo, 0)
	router := transport.NewRouter(transport.RouterConfig{
		Logger:        logger,
		Metrics:       observability.NewMetrics(),
		Auth:          authService,
		APIKeys:       authService,
		Audit:         audit.NewService(repo),
		Configuration: configuration.NewService(repo),
		Accounts:      accounts.NewService(repo),
		Organizations: organization.NewService(repo),
		Runs:          runService,
		ManualMatch:   manualMatchService,
		Approvals:     approval.NewService(repo),
		Candidates:    matching.NewCandidateService(repo, manualMatchService),
		Exception:     exception.NewService(repo, exception.Config{}),
		Period:        period.NewService(repo, period.Config{}),
		Report:        reporting.NewService(repo),
		Reserve:       reserve.NewService(repo),
		Payout:        payout.NewService(repo),
		Bank:          bank.NewService(repo),
	})
	server := httptest.NewServer(router)
	defer server.Close()

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar: %v", err)
	}
	client := &http.Client{
		Jar:     jar,
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			MaxIdleConns:        64,
			MaxIdleConnsPerHost: 64,
		},
	}
	loginBody := []byte(`{"organization_slug":"` + loadgen.DefaultOrgSlug + `","email":"analyst@example.test","password":"forsetti-demo"}`)
	loginResponse, err := client.Post(server.URL+"/v1/auth/login", "application/json", bytes.NewReader(loginBody))
	if err != nil {
		t.Fatalf("login request: %v", err)
	}
	defer func() { _ = loginResponse.Body.Close() }()
	_, _ = io.Copy(io.Discard, loginResponse.Body)
	if loginResponse.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, want 200", loginResponse.StatusCode)
	}

	var exceptionID string
	if err := pool.QueryRow(ctx, `
		SELECT id::text FROM exception_cases
		WHERE organization_id = $1 AND status = 'open'
		ORDER BY opened_at DESC LIMIT 1`, organizationID).Scan(&exceptionID); err != nil {
		t.Fatalf("query exception id: %v", err)
	}
	endpoints := []string{
		"/v1/reports/summary",
		"/v1/reports/exceptions/aging",
		"/v1/reports/settlement-variance",
		"/v1/reports/bank-status",
		"/v1/exceptions?status=open&limit=50",
		"/v1/exceptions/" + exceptionID,
		"/v1/reconciliation-runs?limit=25",
		"/v1/bank-entries?limit=50",
		"/v1/payouts?limit=50",
		"/v1/periods",
		"/v1/audit-events?limit=50",
	}

	// Warm up koneksi dan cache sebelum pengukuran.
	for _, path := range endpoints {
		response, err := client.Get(server.URL + path)
		if err != nil {
			t.Fatalf("warmup GET %s: %v", path, err)
		}
		payload, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("warmup GET %s status = %d body=%s", path, response.StatusCode, payload)
		}
	}

	duration := 10 * time.Second
	if raw := strings.TrimSpace(os.Getenv("LOAD_TEST_API_DURATION")); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil || parsed <= 0 {
			t.Fatalf("LOAD_TEST_API_DURATION invalid: %q", raw)
		}
		duration = parsed
	}
	workers := 4
	if raw := strings.TrimSpace(os.Getenv("LOAD_TEST_API_WORKERS")); raw != "" {
		var parsed int
		if _, err := fmt.Sscanf(raw, "%d", &parsed); err != nil || parsed < 1 {
			t.Fatalf("LOAD_TEST_API_WORKERS invalid: %q", raw)
		}
		workers = parsed
	}

	type workerResult struct {
		latencies []time.Duration
		errors    []string
	}
	results := make(chan workerResult, workers)
	deadline := time.Now().Add(duration)
	var next atomic.Uint64
	var waitGroup sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			local := workerResult{latencies: make([]time.Duration, 0, 256)}
			for time.Now().Before(deadline) {
				index := next.Add(1) - 1
				path := endpoints[int(index%uint64(len(endpoints)))]
				start := time.Now()
				response, err := client.Get(server.URL + path)
				elapsed := time.Since(start)
				if err != nil {
					local.errors = append(local.errors, path+": "+err.Error())
					continue
				}
				_, _ = io.Copy(io.Discard, response.Body)
				_ = response.Body.Close()
				if response.StatusCode != http.StatusOK {
					local.errors = append(local.errors, fmt.Sprintf("%s: status %d", path, response.StatusCode))
					continue
				}
				local.latencies = append(local.latencies, elapsed)
			}
			results <- local
		}()
	}
	waitGroup.Wait()
	close(results)

	latencies := make([]time.Duration, 0, 1024)
	errors := make([]string, 0)
	for result := range results {
		latencies = append(latencies, result.latencies...)
		errors = append(errors, result.errors...)
	}
	if len(errors) > 0 {
		t.Fatalf("API load errors (%d): %s", len(errors), errors[0])
	}
	if len(latencies) == 0 {
		t.Fatal("no API requests recorded")
	}
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	percentile := func(p float64) time.Duration {
		index := int(float64(len(latencies)) * p)
		if index >= len(latencies) {
			index = len(latencies) - 1
		}
		return latencies[index]
	}
	p50 := percentile(0.50)
	p95 := percentile(0.95)
	p99 := percentile(0.99)
	maxLatency := latencies[len(latencies)-1]
	t.Logf("API read load: requests=%d workers=%d duration=%s p50=%s p95=%s p99=%s max=%s",
		len(latencies), workers, duration, p50, p95, p99, maxLatency)
	if p95 > 300*time.Millisecond {
		t.Fatalf("API read p95 = %s, want <= 300ms", p95)
	}
}
