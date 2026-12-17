//go:build e2e

package e2e

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDemoSeedDataConsistentAndIdempotent(t *testing.T) {
	databaseURL := os.Getenv("E2E_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("E2E_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect database: %v", err)
	}
	defer pool.Close()

	var providerAccounts, expected, matched, transactions, bankEntries, completedRuns, openExceptions int
	if err := pool.QueryRow(ctx, `
		WITH demo_org AS (SELECT id FROM organizations WHERE slug = 'nus'),
		demo_expected AS (
			SELECT * FROM expected_payments
			WHERE organization_id = (SELECT id FROM demo_org)
			  AND merchant_order_ref LIKE 'DEMO-%'
		)
		SELECT
			(SELECT count(*) FROM provider_accounts
			 WHERE organization_id = (SELECT id FROM demo_org)
			   AND external_account_ref IN ('DEMO-ALPHA', 'DEMO-BETA')),
			(SELECT count(*) FROM demo_expected),
			(SELECT count(*) FROM demo_expected WHERE reconciliation_status = 'matched' AND amount_allocated_minor = expected_amount_minor),
			(SELECT count(*) FROM provider_transactions
			 WHERE organization_id = (SELECT id FROM demo_org)
			   AND provider_transaction_id LIKE 'DEMO-TX-%'),
			(SELECT count(*) FROM bank_entries
			 WHERE organization_id = (SELECT id FROM demo_org)
			   AND reference LIKE 'DEMO-BANK-%'),
			(SELECT count(*) FROM reconciliation_runs
			 WHERE organization_id = (SELECT id FROM demo_org)
			   AND layer = 'payment' AND status = 'completed'
			   AND provider_account_id IN (
			     SELECT id FROM provider_accounts
			     WHERE organization_id = (SELECT id FROM demo_org)
			       AND external_account_ref IN ('DEMO-ALPHA', 'DEMO-BETA')
			   )),
			(SELECT count(*) FROM exception_cases
			 WHERE organization_id = (SELECT id FROM demo_org)
			   AND reason_code = 'MISSING_PROVIDER_RECORD'
			   AND status = 'open'
			   AND entity_id IN (SELECT id FROM demo_expected))
	`).Scan(&providerAccounts, &expected, &matched, &transactions, &bankEntries, &completedRuns, &openExceptions); err != nil {
		t.Fatalf("query demo seed data: %v", err)
	}
	if providerAccounts != 2 || expected != 20 || matched != 18 || transactions != 18 || bankEntries != 3 || completedRuns != 2 || openExceptions != 2 {
		t.Errorf("demo seed counts = provider_accounts %d expected %d matched %d transactions %d bank_entries %d completed_runs %d open_exceptions %d; want 2/20/18/18/3/2/2",
			providerAccounts, expected, matched, transactions, bankEntries, completedRuns, openExceptions)
	}
}
