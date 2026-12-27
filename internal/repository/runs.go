package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository/sqlcgen"
)

type CreateReconciliationRunParams struct {
	Tenant            Tenant
	ProviderAccountID uuid.UUID
	BankAccountID     *uuid.UUID
	PeriodID          *uuid.UUID
	Layer             domain.RuleLayer
	RangeFrom         time.Time
	RangeTo           time.Time
	RuleSetHash       string
	TriggeredBy       *uuid.UUID
	Rules             []domain.MatchingRule
	Audit             AuditInfo
}

func (r *Repository) CreateReconciliationRun(ctx context.Context, params CreateReconciliationRunParams) (domain.ReconciliationRun, error) {
	runID, err := newID()
	if err != nil {
		return domain.ReconciliationRun{}, err
	}

	var run domain.ReconciliationRun
	err = r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		if _, err := queries.LockProviderAccount(ctx, sqlcgen.LockProviderAccountParams{
			OrganizationID: params.Tenant.OrganizationID(),
			ID:             params.ProviderAccountID,
		}); err != nil {
			return mapError(err)
		}
		snapshot, snapshotHash, err := buildRunInputSnapshot(ctx, queries, params)
		if err != nil {
			return err
		}
		runNumber, err := queries.NextRunNumber(ctx, sqlcgen.NextRunNumberParams{
			OrganizationID:    params.Tenant.OrganizationID(),
			ProviderAccountID: params.ProviderAccountID,
			Layer:             string(params.Layer),
			PeriodID:          nullableUUID(params.PeriodID),
		})
		if err != nil {
			return mapError(err)
		}

		expectedTotal := int64(0)
		if params.Layer == domain.RuleLayerPayment {
			total, err := queries.SumExpectedPaymentsForRunRange(ctx, sqlcgen.SumExpectedPaymentsForRunRangeParams{
				OrganizationID:    params.Tenant.OrganizationID(),
				ProviderAccountID: params.ProviderAccountID,
				DueAt:             timestamptz(params.RangeFrom),
				DueAt_2:           timestamptz(params.RangeTo.AddDate(0, 0, 1)),
			})
			if err != nil {
				return mapError(err)
			}
			expectedTotal = total
		}

		row, err := queries.CreateReconciliationRun(ctx, sqlcgen.CreateReconciliationRunParams{
			ID:                 runID,
			OrganizationID:     params.Tenant.OrganizationID(),
			ProviderAccountID:  params.ProviderAccountID,
			BankAccountID:      nullableUUID(params.BankAccountID),
			PeriodID:           nullableUUID(params.PeriodID),
			Layer:              string(params.Layer),
			RangeFrom:          dateFromTime(params.RangeFrom),
			RangeTo:            dateFromTime(params.RangeTo),
			Status:             string(domain.ReconciliationRunStatusQueued),
			RuleSetHash:        params.RuleSetHash,
			ExpectedTotalMinor: expectedTotal,
			TriggeredBy:        nullableUUID(params.TriggeredBy),
			RunNumber:          runNumber,
			InputSnapshotHash:  snapshotHash,
		})
		if err != nil {
			return mapError(err)
		}
		for _, item := range snapshot {
			inputID, err := newID()
			if err != nil {
				return err
			}
			if _, err := queries.CreateRunInput(ctx, sqlcgen.CreateRunInputParams{
				ID:             inputID,
				OrganizationID: params.Tenant.OrganizationID(),
				RunID:          row.ID,
				SourceType:     item.SourceType,
				SourceID:       item.SourceID,
				Checksum:       item.Checksum,
			}); err != nil {
				return mapError(err)
			}
		}

		for _, rule := range params.Rules {
			id, err := newID()
			if err != nil {
				return err
			}
			if err := queries.CreateRunRuleVersion(ctx, sqlcgen.CreateRunRuleVersionParams{
				ID:             id,
				OrganizationID: params.Tenant.OrganizationID(),
				RunID:          row.ID,
				RuleID:         rule.ID,
				RuleVersion:    rule.Version,
			}); err != nil {
				return mapError(err)
			}
		}

		payload, err := json.Marshal(map[string]string{
			"run_id":          row.ID.String(),
			"organization_id": params.Tenant.OrganizationID().String(),
		})
		if err != nil {
			return fmt.Errorf("marshal matching run payload: %w", err)
		}
		outboxID, err := newID()
		if err != nil {
			return err
		}
		if _, err := queries.CreateOutboxEvent(ctx, sqlcgen.CreateOutboxEventParams{
			ID:            outboxID,
			AggregateType: "reconciliation_run",
			AggregateID:   row.ID,
			EventType:     "matching.run.requested",
			Payload:       payload,
			Status:        string(domain.OutboxStatusPending),
		}); err != nil {
			return mapError(err)
		}

		run = reconciliationRunFromRow(row)
		after, err := json.Marshal(reconciliationRunAuditPayload(run))
		if err != nil {
			return fmt.Errorf("marshal reconciliation run audit: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionReconciliationRunCreate,
			EntityType: auditEntityReconciliationRun,
			EntityID:   run.ID,
			After:      after,
		})
	})
	if err != nil {
		return domain.ReconciliationRun{}, err
	}
	return run, nil
}

type runInputSnapshotItem struct {
	SourceType string
	SourceID   uuid.UUID
	Checksum   string
}

func buildRunInputSnapshot(ctx context.Context, queries *sqlcgen.Queries, params CreateReconciliationRunParams) ([]runInputSnapshotItem, string, error) {
	items := make([]runInputSnapshotItem, 0)
	switch params.Layer {
	case domain.RuleLayerPayment:
		expectedRows, err := queries.ListExpectedPaymentsForMatching(ctx, sqlcgen.ListExpectedPaymentsForMatchingParams{
			OrganizationID:    params.Tenant.OrganizationID(),
			ProviderAccountID: params.ProviderAccountID,
			DueAt:             timestamptz(params.RangeFrom),
			DueAt_2:           timestamptz(params.RangeTo.AddDate(0, 0, 1)),
		})
		if err != nil {
			return nil, "", mapError(err)
		}
		for _, row := range expectedRows {
			checksum, err := runInputChecksum(struct {
				ID                   uuid.UUID `json:"id"`
				ExpectedAmountMinor  int64     `json:"expected_amount_minor"`
				Currency             string    `json:"currency"`
				Status               string    `json:"status"`
				ReconciliationStatus string    `json:"reconciliation_status"`
				DueAt                string    `json:"due_at"`
				AllocatedMinor       int64     `json:"allocated_minor"`
			}{
				ID:                   row.ID,
				ExpectedAmountMinor:  row.ExpectedAmountMinor,
				Currency:             row.Currency,
				Status:               row.Status,
				ReconciliationStatus: row.ReconciliationStatus,
				DueAt:                row.DueAt.Time.UTC().Format(time.RFC3339Nano),
				AllocatedMinor:       row.AllocatedMinor,
			})
			if err != nil {
				return nil, "", err
			}
			items = append(items, runInputSnapshotItem{SourceType: "expected_payment", SourceID: row.ID, Checksum: checksum})
		}
		transactionRows, err := queries.ListProviderTransactionsForMatching(ctx, sqlcgen.ListProviderTransactionsForMatchingParams{
			OrganizationID:    params.Tenant.OrganizationID(),
			ProviderAccountID: params.ProviderAccountID,
			OccurredAt:        timestamptz(params.RangeFrom),
			OccurredAt_2:      timestamptz(params.RangeTo.AddDate(0, 0, 1)),
		})
		if err != nil {
			return nil, "", mapError(err)
		}
		for _, row := range transactionRows {
			checksum, err := runInputChecksum(struct {
				ID                   uuid.UUID `json:"id"`
				ProviderTransaction  string    `json:"provider_transaction_id"`
				AmountMinor          int64     `json:"amount_minor"`
				Currency             string    `json:"currency"`
				StatusRaw            string    `json:"status_raw"`
				ReconciliationStatus string    `json:"reconciliation_status"`
				OccurredAt           string    `json:"occurred_at"`
				AllocatedMinor       int64     `json:"allocated_minor"`
			}{
				ID:                   row.ID,
				ProviderTransaction:  row.ProviderTransactionID,
				AmountMinor:          row.AmountMinor,
				Currency:             row.Currency,
				StatusRaw:            row.StatusRaw,
				ReconciliationStatus: row.ReconciliationStatus,
				OccurredAt:           row.OccurredAt.Time.UTC().Format(time.RFC3339Nano),
				AllocatedMinor:       row.AllocatedMinor,
			})
			if err != nil {
				return nil, "", err
			}
			items = append(items, runInputSnapshotItem{SourceType: "provider_transaction", SourceID: row.ID, Checksum: checksum})
		}
	case domain.RuleLayerBank:
		if params.BankAccountID == nil {
			return nil, "", fmt.Errorf("%w: bank layer requires bank_account_id", ErrInvalidReference)
		}
		creditRows, err := queries.ListBankCreditsForMatching(ctx, sqlcgen.ListBankCreditsForMatchingParams{
			OrganizationID:  params.Tenant.OrganizationID(),
			BankAccountID:   *params.BankAccountID,
			EffectiveDate:   dateFromTime(params.RangeFrom),
			EffectiveDate_2: dateFromTime(params.RangeTo),
		})
		if err != nil {
			return nil, "", mapError(err)
		}
		for _, row := range creditRows {
			checksum, err := runInputChecksum(struct {
				ID            uuid.UUID `json:"id"`
				EntryType     string    `json:"entry_type"`
				Direction     string    `json:"direction"`
				AmountMinor   int64     `json:"amount_minor"`
				Currency      string    `json:"currency"`
				EffectiveDate string    `json:"effective_date"`
				Reference     string    `json:"reference"`
				Status        string    `json:"status"`
				MatchedMinor  int64     `json:"matched_minor"`
			}{
				ID:            row.ID,
				EntryType:     row.EntryType,
				Direction:     row.Direction,
				AmountMinor:   row.AmountMinor,
				Currency:      row.Currency,
				EffectiveDate: row.EffectiveDate.Time.UTC().Format("2006-01-02"),
				Reference:     row.Reference,
				Status:        row.Status,
				MatchedMinor:  row.MatchedMinor,
			})
			if err != nil {
				return nil, "", err
			}
			items = append(items, runInputSnapshotItem{SourceType: "bank_entry", SourceID: row.ID, Checksum: checksum})
		}
		payoutRows, err := queries.ListPayoutDebitsForMatching(ctx, sqlcgen.ListPayoutDebitsForMatchingParams{
			OrganizationID:    params.Tenant.OrganizationID(),
			ProviderAccountID: params.ProviderAccountID,
			EffectiveDate:     dateFromTime(params.RangeFrom),
			EffectiveDate_2:   dateFromTime(params.RangeTo),
		})
		if err != nil {
			return nil, "", mapError(err)
		}
		for _, row := range payoutRows {
			checksum, err := runInputChecksum(struct {
				ID            uuid.UUID `json:"id"`
				EntryType     string    `json:"entry_type"`
				Direction     string    `json:"direction"`
				AmountMinor   int64     `json:"amount_minor"`
				Currency      string    `json:"currency"`
				EffectiveDate string    `json:"effective_date"`
				Status        string    `json:"status"`
				MatchedMinor  int64     `json:"matched_minor"`
			}{
				ID:            row.ID,
				EntryType:     row.EntryType,
				Direction:     row.Direction,
				AmountMinor:   row.AmountMinor,
				Currency:      row.Currency,
				EffectiveDate: row.EffectiveDate.Time.UTC().Format("2006-01-02"),
				Status:        row.Status,
				MatchedMinor:  row.MatchedMinor,
			})
			if err != nil {
				return nil, "", err
			}
			items = append(items, runInputSnapshotItem{SourceType: "financial_entry", SourceID: row.ID, Checksum: checksum})
		}
	default:
		return nil, "", fmt.Errorf("%w: unsupported run layer %q", ErrInvalidReference, params.Layer)
	}

	sorted := append([]runInputSnapshotItem(nil), items...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].SourceType == sorted[j].SourceType {
			return sorted[i].SourceID.String() < sorted[j].SourceID.String()
		}
		return sorted[i].SourceType < sorted[j].SourceType
	})
	hash := sha256.New()
	for _, item := range sorted {
		hash.Write([]byte(item.SourceType))
		hash.Write([]byte(":"))
		hash.Write([]byte(item.SourceID.String()))
		hash.Write([]byte(":"))
		hash.Write([]byte(item.Checksum))
		hash.Write([]byte("\n"))
	}
	return items, hex.EncodeToString(hash.Sum(nil)), nil
}

func runInputChecksum(value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("marshal run input snapshot: %w", err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

type RunInput struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	RunID          uuid.UUID
	SourceType     string
	SourceID       uuid.UUID
	Checksum       string
	CreatedAt      time.Time
}

func (r *Repository) ListRunInputs(ctx context.Context, tenant Tenant, runID uuid.UUID) ([]RunInput, error) {
	rows, err := r.queries.ListRunInputs(ctx, sqlcgen.ListRunInputsParams{
		OrganizationID: tenant.OrganizationID(),
		RunID:          runID,
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]RunInput, 0, len(rows))
	for _, row := range rows {
		items = append(items, RunInput{
			ID:             row.ID,
			OrganizationID: row.OrganizationID,
			RunID:          row.RunID,
			SourceType:     row.SourceType,
			SourceID:       row.SourceID,
			Checksum:       row.Checksum,
			CreatedAt:      row.CreatedAt.Time.UTC(),
		})
	}
	return items, nil
}

func (r *Repository) ListRunRuleVersions(ctx context.Context, tenant Tenant, runID uuid.UUID) ([]domain.RunRuleVersion, error) {
	rows, err := r.queries.ListRunRuleVersions(ctx, sqlcgen.ListRunRuleVersionsParams{
		OrganizationID: tenant.OrganizationID(),
		RunID:          runID,
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.RunRuleVersion, 0, len(rows))
	for _, row := range rows {
		items = append(items, domain.RunRuleVersion{
			ID:             row.ID,
			OrganizationID: row.OrganizationID,
			RunID:          row.RunID,
			RuleID:         row.RuleID,
			RuleVersion:    row.RuleVersion,
			CreatedAt:      row.CreatedAt.Time.UTC(),
		})
	}
	return items, nil
}

func (r *Repository) GetReconciliationRun(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.ReconciliationRun, error) {
	row, err := r.queries.GetReconciliationRun(ctx, sqlcgen.GetReconciliationRunParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.ReconciliationRun{}, mapError(err)
	}
	return reconciliationRunFromRow(row), nil
}

type ListReconciliationRunsParams struct {
	Tenant            Tenant
	ProviderAccountID *uuid.UUID
	Status            string
	Limit             int
}

func (r *Repository) ListReconciliationRuns(ctx context.Context, params ListReconciliationRunsParams) ([]domain.ReconciliationRun, error) {
	limit := params.Limit
	if limit < 1 || limit > 200 {
		limit = 50
	}
	rows, err := r.queries.ListReconciliationRuns(ctx, sqlcgen.ListReconciliationRunsParams{
		OrganizationID:    params.Tenant.OrganizationID(),
		Limit:             int32FromInt(limit),
		ProviderAccountID: nullableUUID(params.ProviderAccountID),
		Status:            nullableText(params.Status),
	})
	if err != nil {
		return nil, mapError(err)
	}
	runs := make([]domain.ReconciliationRun, 0, len(rows))
	for _, row := range rows {
		runs = append(runs, reconciliationRunFromRow(row))
	}
	return runs, nil
}

// MarkReconciliationRunRunning bersifat conditional: run yang sudah pernah
// diproses tidak akan dieksekusi ulang saat pesan queue terkirim ulang.
func (r *Repository) MarkReconciliationRunRunning(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.ReconciliationRun, bool, error) {
	row, err := r.queries.MarkReconciliationRunRunning(ctx, sqlcgen.MarkReconciliationRunRunningParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ReconciliationRun{}, false, nil
	}
	if err != nil {
		return domain.ReconciliationRun{}, false, mapError(err)
	}
	return reconciliationRunFromRow(row), true, nil
}

func (r *Repository) CompleteReconciliationRun(ctx context.Context, tenant Tenant, id uuid.UUID, exceptionCount int, audit AuditInfo) (domain.ReconciliationRun, error) {
	var run domain.ReconciliationRun
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		row, err := queries.CompleteReconciliationRun(ctx, sqlcgen.CompleteReconciliationRunParams{
			ID:             id,
			OrganizationID: tenant.OrganizationID(),
			ExceptionCount: exceptionCount,
		})
		if err != nil {
			return mapError(err)
		}
		run = reconciliationRunFromRow(row)
		after, err := json.Marshal(reconciliationRunAuditPayload(run))
		if err != nil {
			return fmt.Errorf("marshal reconciliation run audit: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     tenant,
			Audit:      audit,
			Action:     auditActionReconciliationRunComplete,
			EntityType: auditEntityReconciliationRun,
			EntityID:   run.ID,
			After:      after,
		})
	})
	if err != nil {
		return domain.ReconciliationRun{}, err
	}
	return run, nil
}

func (r *Repository) FailReconciliationRun(ctx context.Context, tenant Tenant, id uuid.UUID, message string, audit AuditInfo) (domain.ReconciliationRun, error) {
	var run domain.ReconciliationRun
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		row, err := queries.FailReconciliationRun(ctx, sqlcgen.FailReconciliationRunParams{
			ID:             id,
			OrganizationID: tenant.OrganizationID(),
			ErrorMessage:   nullableText(message),
		})
		if err != nil {
			return mapError(err)
		}
		run = reconciliationRunFromRow(row)
		after, err := json.Marshal(reconciliationRunAuditPayload(run))
		if err != nil {
			return fmt.Errorf("marshal reconciliation run audit: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     tenant,
			Audit:      audit,
			Action:     auditActionReconciliationRunFail,
			EntityType: auditEntityReconciliationRun,
			EntityID:   run.ID,
			After:      after,
			Reason:     message,
		})
	})
	if err != nil {
		return domain.ReconciliationRun{}, err
	}
	return run, nil
}

func (r *Repository) ListRunRules(ctx context.Context, tenant Tenant, runID uuid.UUID) ([]domain.MatchingRule, error) {
	rows, err := r.queries.ListRunRules(ctx, sqlcgen.ListRunRulesParams{
		OrganizationID: tenant.OrganizationID(),
		RunID:          runID,
	})
	if err != nil {
		return nil, mapError(err)
	}
	rules := make([]domain.MatchingRule, 0, len(rows))
	for _, row := range rows {
		rules = append(rules, matchingRuleFromRow(row))
	}
	return rules, nil
}

type MatchingExpectedPayment struct {
	Payment        domain.ExpectedPayment
	AllocatedMinor int64
}

func (p MatchingExpectedPayment) RemainingMinor() int64 {
	remaining := p.Payment.ExpectedAmountMinor - p.AllocatedMinor
	if remaining < 0 {
		return 0
	}
	return remaining
}

func (r *Repository) ListExpectedPaymentsForMatching(ctx context.Context, tenant Tenant, providerAccountID uuid.UUID, from, to time.Time) ([]MatchingExpectedPayment, error) {
	rows, err := r.queries.ListExpectedPaymentsForMatching(ctx, sqlcgen.ListExpectedPaymentsForMatchingParams{
		OrganizationID:    tenant.OrganizationID(),
		ProviderAccountID: providerAccountID,
		DueAt:             timestamptz(from),
		DueAt_2:           timestamptz(to.AddDate(0, 0, 1)),
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]MatchingExpectedPayment, 0, len(rows))
	for _, row := range rows {
		payment := domain.ExpectedPayment{
			ID:                     row.ID,
			OrganizationID:         row.OrganizationID,
			ProviderAccountID:      row.ProviderAccountID,
			MerchantOrderRef:       textPtr(row.MerchantOrderRef),
			MerchantInvoiceRef:     textPtr(row.MerchantInvoiceRef),
			MerchantExpectedRef:    textPtr(row.MerchantExpectedRef),
			ExpectedAmountMinor:    row.ExpectedAmountMinor,
			Currency:               row.Currency,
			Status:                 domain.ExpectedPaymentStatus(row.Status),
			ReconciliationStatus:   domain.ReconciliationStatus(row.ReconciliationStatus),
			AmountAllocatedMinor:   row.AmountAllocatedMinor,
			AmountUnallocatedMinor: row.AmountUnallocatedMinor,
			DueAt:                  row.DueAt.Time.UTC(),
			Version:                row.Version,
			CreatedAt:              row.CreatedAt.Time.UTC(),
		}
		items = append(items, MatchingExpectedPayment{Payment: payment, AllocatedMinor: row.AllocatedMinor})
	}
	return items, nil
}

type MatchingTransaction struct {
	Transaction       domain.ProviderTransaction
	AttemptRef        string
	ProviderIntentRef string
	AllocatedMinor    int64
}

func (t MatchingTransaction) RemainingMinor() int64 {
	remaining := t.Transaction.AmountMinor - t.AllocatedMinor
	if remaining < 0 {
		return 0
	}
	return remaining
}

func (r *Repository) ListProviderTransactionsForMatching(ctx context.Context, tenant Tenant, providerAccountID uuid.UUID, from, to time.Time) ([]MatchingTransaction, error) {
	rows, err := r.queries.ListProviderTransactionsForMatching(ctx, sqlcgen.ListProviderTransactionsForMatchingParams{
		OrganizationID:    tenant.OrganizationID(),
		ProviderAccountID: providerAccountID,
		OccurredAt:        timestamptz(from),
		OccurredAt_2:      timestamptz(to.AddDate(0, 0, 1)),
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]MatchingTransaction, 0, len(rows))
	for _, row := range rows {
		transaction := domain.ProviderTransaction{
			ID:                          row.ID,
			OrganizationID:              row.OrganizationID,
			ProviderAccountID:           row.ProviderAccountID,
			PaymentAttemptID:            uuidPtr(row.PaymentAttemptID),
			ProviderTransactionID:       row.ProviderTransactionID,
			Type:                        domain.ProviderTransactionType(row.Type),
			AmountMinor:                 row.AmountMinor,
			Currency:                    row.Currency,
			StatusRaw:                   row.StatusRaw,
			AuthorizationStatus:         domain.AuthorizationStatus(row.AuthorizationStatus),
			CaptureStatus:               domain.CaptureStatus(row.CaptureStatus),
			SettlementStatus:            domain.SettlementStatus(row.SettlementStatus),
			ReconciliationStatus:        domain.ReconciliationStatus(row.ReconciliationStatus),
			OccurredAt:                  row.OccurredAt.Time.UTC(),
			SettledAt:                   timePtr(row.SettledAt),
			ParentProviderTransactionID: textPtr(row.ParentProviderTransactionID),
			RawSourceID:                 uuidPtr(row.RawSourceID),
			RawRowID:                    textPtr(row.RawRowID),
			LastEventOccurredAt:         timePtr(row.LastEventOccurredAt),
			Version:                     row.Version,
			CreatedAt:                   row.CreatedAt.Time.UTC(),
		}
		items = append(items, MatchingTransaction{
			Transaction:       transaction,
			AttemptRef:        row.AttemptRef,
			ProviderIntentRef: row.ProviderIntentRef,
			AllocatedMinor:    row.AllocatedMinor,
		})
	}
	return items, nil
}

func (r *Repository) GetRunSummary(ctx context.Context, tenant Tenant, runID uuid.UUID) (domain.RunSummary, error) {
	run, err := r.GetReconciliationRun(ctx, tenant, runID)
	if err != nil {
		return domain.RunSummary{}, err
	}
	allocation, err := r.queries.GetRunAllocationSummary(ctx, sqlcgen.GetRunAllocationSummaryParams{
		OrganizationID: tenant.OrganizationID(),
		RunID:          runID,
	})
	if err != nil {
		return domain.RunSummary{}, mapError(err)
	}
	groupCount, err := r.queries.CountMatchGroupsForRun(ctx, sqlcgen.CountMatchGroupsForRunParams{
		OrganizationID: tenant.OrganizationID(),
		RunID:          runID,
	})
	if err != nil {
		return domain.RunSummary{}, mapError(err)
	}
	candidateCount, err := r.queries.CountOpenCandidatesForRun(ctx, sqlcgen.CountOpenCandidatesForRunParams{
		OrganizationID: tenant.OrganizationID(),
		RunID:          runID,
	})
	if err != nil {
		return domain.RunSummary{}, mapError(err)
	}
	bankMatchCount, err := r.queries.CountBankMatchesForRun(ctx, sqlcgen.CountBankMatchesForRunParams{
		OrganizationID: tenant.OrganizationID(),
		RunID:          pgtype.UUID{Bytes: runID, Valid: true},
	})
	if err != nil {
		return domain.RunSummary{}, mapError(err)
	}
	exceptionCount, err := r.queries.CountRunExceptions(ctx, sqlcgen.CountRunExceptionsParams{
		OrganizationID: tenant.OrganizationID(),
		RunID:          pgtype.UUID{Bytes: runID, Valid: true},
	})
	if err != nil {
		return domain.RunSummary{}, mapError(err)
	}

	summary := domain.RunSummary{
		RunID:                runID,
		ExpectedTotalMinor:   run.ExpectedTotalMinor,
		AllocatedMinor:       allocation.AllocatedMinor,
		AllocationCount:      allocation.AllocationCount,
		MatchedExpectedCount: allocation.MatchedExpectedCount,
		MatchedGroupCount:    groupCount,
		CandidateCount:       candidateCount,
		BankMatchCount:       bankMatchCount,
		ExceptionCount:       exceptionCount,
	}
	if run.ExpectedTotalMinor > 0 {
		summary.MatchRate = float64(allocation.AllocatedMinor) / float64(run.ExpectedTotalMinor) * 100
	}
	return summary, nil
}

type MatchAllocation struct {
	ProviderTransactionID uuid.UUID
	AmountMinor           int64
	Evidence              json.RawMessage
}

type CreateMatchGroupWithAllocationsParams struct {
	Tenant            Tenant
	RunID             uuid.UUID
	Layer             domain.RuleLayer
	RuleID            uuid.UUID
	RuleVersion       int
	Evidence          json.RawMessage
	ExpectedPaymentID uuid.UUID
	Allocations       []MatchAllocation
	Audit             AuditInfo
}

type CreateMatchGroupResult struct {
	Group           domain.MatchGroup
	Allocations     []domain.Allocation
	ExpectedPayment domain.ExpectedPayment
	Transactions    []domain.ProviderTransaction
}

func (r *Repository) CreateMatchGroupWithAllocations(ctx context.Context, params CreateMatchGroupWithAllocationsParams) (CreateMatchGroupResult, error) {
	if len(params.Allocations) == 0 {
		return CreateMatchGroupResult{}, ErrOverAllocation
	}
	groupID, err := newID()
	if err != nil {
		return CreateMatchGroupResult{}, err
	}
	groupEvidence := params.Evidence
	if len(groupEvidence) == 0 {
		groupEvidence = json.RawMessage(`{}`)
	}
	allocations := append([]MatchAllocation(nil), params.Allocations...)
	sort.SliceStable(allocations, func(i, j int) bool {
		return allocations[i].ProviderTransactionID.String() < allocations[j].ProviderTransactionID.String()
	})

	var result CreateMatchGroupResult
	err = r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		expectedRow, err := queries.LockExpectedPayment(ctx, sqlcgen.LockExpectedPaymentParams{
			ID:             params.ExpectedPaymentID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		expected := expectedPaymentFromRow(expectedRow)
		expectedTotal, err := queries.SumAllocationsForExpectedPayment(ctx, sqlcgen.SumAllocationsForExpectedPaymentParams{
			OrganizationID:    params.Tenant.OrganizationID(),
			ExpectedPaymentID: params.ExpectedPaymentID,
		})
		if err != nil {
			return mapError(err)
		}
		expectedRemaining := expected.ExpectedAmountMinor - expectedTotal
		if expectedRemaining <= 0 {
			return ErrOverAllocation
		}

		type lockedTransaction struct {
			transaction domain.ProviderTransaction
			total       int64
		}
		locked := make([]lockedTransaction, 0, len(allocations))
		var totalAllocated int64
		for _, allocation := range allocations {
			if allocation.AmountMinor <= 0 {
				return ErrOverAllocation
			}
			txRow, err := queries.LockProviderTransaction(ctx, sqlcgen.LockProviderTransactionParams{
				ID:             allocation.ProviderTransactionID,
				OrganizationID: params.Tenant.OrganizationID(),
			})
			if err != nil {
				return mapError(err)
			}
			transaction := providerTransactionFromRow(txRow)
			txTotal, err := queries.SumAllocationsForTransaction(ctx, sqlcgen.SumAllocationsForTransactionParams{
				OrganizationID:        params.Tenant.OrganizationID(),
				ProviderTransactionID: allocation.ProviderTransactionID,
			})
			if err != nil {
				return mapError(err)
			}
			if txTotal+allocation.AmountMinor > transaction.AmountMinor {
				return ErrOverAllocation
			}
			totalAllocated += allocation.AmountMinor
			locked = append(locked, lockedTransaction{transaction: transaction, total: txTotal})
		}
		if totalAllocated > expectedRemaining {
			return ErrOverAllocation
		}

		newExpectedTotal := expectedTotal + totalAllocated
		groupStatus := domain.MatchGroupStatusPartiallyMatched
		expectedStatus := domain.ExpectedPaymentStatusPartiallyPaid
		reconciliation := domain.ReconciliationStatusPartiallyMatched
		if newExpectedTotal >= expected.ExpectedAmountMinor {
			groupStatus = domain.MatchGroupStatusMatched
			expectedStatus = domain.ExpectedPaymentStatusPaid
			reconciliation = domain.ReconciliationStatusMatched
		}

		groupRow, err := queries.CreateMatchGroup(ctx, sqlcgen.CreateMatchGroupParams{
			ID:             groupID,
			OrganizationID: params.Tenant.OrganizationID(),
			RunID:          params.RunID,
			Layer:          string(params.Layer),
			Status:         string(groupStatus),
			RuleVersion:    params.RuleVersion,
			Evidence:       groupEvidence,
		})
		if err != nil {
			return mapError(err)
		}
		group := matchGroupFromRow(groupRow)

		actorType := params.Audit.ActorType
		if actorType == "" {
			actorType = domain.AuditActorSystem
		}
		created := make([]domain.Allocation, 0, len(allocations))
		for _, allocation := range allocations {
			id, err := newID()
			if err != nil {
				return err
			}
			evidence := allocation.Evidence
			if len(evidence) == 0 {
				evidence = groupEvidence
			}
			row, err := queries.CreateAllocation(ctx, sqlcgen.CreateAllocationParams{
				ID:                    id,
				OrganizationID:        params.Tenant.OrganizationID(),
				ExpectedPaymentID:     params.ExpectedPaymentID,
				ProviderTransactionID: allocation.ProviderTransactionID,
				MatchGroupID:          nullableUUID(&groupID),
				AmountMinor:           allocation.AmountMinor,
				RuleID:                nullableUUID(&params.RuleID),
				RuleVersion:           nullableInt4(&params.RuleVersion),
				Evidence:              evidence,
				ActorType:             string(actorType),
				ActorID:               nullableUUID(params.Audit.ActorID),
				Status:                string(domain.AllocationStatusActive),
			})
			if err != nil {
				return mapError(err)
			}
			created = append(created, allocationFromRow(row))
			// Expire open candidate untuk pasangan yang sudah match di dalam
			// transaksi yang sama agar tidak ada commit tambahan per allocation.
			if err := queries.ExpireOpenCandidateByPair(ctx, sqlcgen.ExpireOpenCandidateByPairParams{
				OrganizationID: params.Tenant.OrganizationID(),
				LeftEntityID:   params.ExpectedPaymentID,
				RightEntityID:  allocation.ProviderTransactionID,
			}); err != nil {
				return mapError(err)
			}
		}

		expectedRow, err = queries.UpdateExpectedPaymentAllocation(ctx, sqlcgen.UpdateExpectedPaymentAllocationParams{
			ID:                     expected.ID,
			OrganizationID:         params.Tenant.OrganizationID(),
			AmountAllocatedMinor:   newExpectedTotal,
			AmountUnallocatedMinor: expected.ExpectedAmountMinor - newExpectedTotal,
			Status:                 string(expectedStatus),
			ReconciliationStatus:   string(reconciliation),
		})
		if err != nil {
			return mapError(err)
		}
		expected = expectedPaymentFromRow(expectedRow)

		transactions := make([]domain.ProviderTransaction, 0, len(locked))
		for index, allocation := range allocations {
			newTransactionTotal := locked[index].total + allocation.AmountMinor
			transactionReconciliation := domain.ReconciliationStatusPartiallyMatched
			if newTransactionTotal >= locked[index].transaction.AmountMinor {
				transactionReconciliation = domain.ReconciliationStatusMatched
			}
			txRow, err := queries.UpdateProviderTransactionReconciliation(ctx, sqlcgen.UpdateProviderTransactionReconciliationParams{
				ID:                   locked[index].transaction.ID,
				OrganizationID:       params.Tenant.OrganizationID(),
				ReconciliationStatus: string(transactionReconciliation),
			})
			if err != nil {
				return mapError(err)
			}
			transactions = append(transactions, providerTransactionFromRow(txRow))
		}
		for index, allocation := range created {
			if err := r.createPaymentCredit(ctx, queries, params.Tenant, allocation, expected, transactions[index]); err != nil {
				return err
			}
		}

		afterGroup, err := json.Marshal(matchGroupAuditPayload(group))
		if err != nil {
			return fmt.Errorf("marshal match group audit: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionMatchGroupCreate,
			EntityType: auditEntityMatchGroup,
			EntityID:   group.ID,
			After:      afterGroup,
		}); err != nil {
			return err
		}
		for _, allocation := range created {
			after, err := json.Marshal(allocationAuditPayload(allocation))
			if err != nil {
				return fmt.Errorf("marshal allocation audit: %w", err)
			}
			if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
				Tenant:     params.Tenant,
				Audit:      params.Audit,
				Action:     auditActionAllocationCreate,
				EntityType: auditEntityAllocation,
				EntityID:   allocation.ID,
				After:      after,
			}); err != nil {
				return err
			}
		}

		result = CreateMatchGroupResult{
			Group:           group,
			Allocations:     created,
			ExpectedPayment: expected,
			Transactions:    transactions,
		}
		return nil
	})
	if err != nil {
		return CreateMatchGroupResult{}, err
	}
	return result, nil
}

func (r *Repository) ListMatchGroupsByRun(ctx context.Context, tenant Tenant, runID uuid.UUID) ([]domain.MatchGroup, error) {
	rows, err := r.queries.ListMatchGroupsByRun(ctx, sqlcgen.ListMatchGroupsByRunParams{
		OrganizationID: tenant.OrganizationID(),
		RunID:          runID,
	})
	if err != nil {
		return nil, mapError(err)
	}
	groups := make([]domain.MatchGroup, 0, len(rows))
	for _, row := range rows {
		groups = append(groups, matchGroupFromRow(row))
	}
	return groups, nil
}

func reconciliationRunFromRow(row sqlcgen.ReconciliationRun) domain.ReconciliationRun {
	return domain.ReconciliationRun{
		ID:                 row.ID,
		OrganizationID:     row.OrganizationID,
		ProviderAccountID:  row.ProviderAccountID,
		BankAccountID:      uuidPtr(row.BankAccountID),
		PeriodID:           uuidPtr(row.PeriodID),
		RunNumber:          row.RunNumber,
		Layer:              domain.RuleLayer(row.Layer),
		RangeFrom:          row.RangeFrom.Time.UTC(),
		RangeTo:            row.RangeTo.Time.UTC(),
		Status:             domain.ReconciliationRunStatus(row.Status),
		RuleSetHash:        row.RuleSetHash,
		InputSnapshotHash:  row.InputSnapshotHash,
		ExpectedTotalMinor: row.ExpectedTotalMinor,
		ExceptionCount:     row.ExceptionCount,
		ErrorMessage:       textPtr(row.ErrorMessage),
		StartedAt:          timePtr(row.StartedAt),
		FinishedAt:         timePtr(row.FinishedAt),
		TriggeredBy:        uuidPtr(row.TriggeredBy),
		CreatedAt:          row.CreatedAt.Time.UTC(),
	}
}

func matchGroupFromRow(row sqlcgen.MatchGroup) domain.MatchGroup {
	return domain.MatchGroup{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		RunID:          row.RunID,
		Layer:          domain.RuleLayer(row.Layer),
		Status:         domain.MatchGroupStatus(row.Status),
		RuleVersion:    row.RuleVersion,
		Evidence:       json.RawMessage(row.Evidence),
		CreatedAt:      row.CreatedAt.Time.UTC(),
	}
}

func timestamptz(value time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: value.UTC(), Valid: true}
}

type reconciliationRunAudit struct {
	ID                 uuid.UUID  `json:"id"`
	ProviderAccountID  uuid.UUID  `json:"provider_account_id"`
	BankAccountID      *uuid.UUID `json:"bank_account_id,omitempty"`
	PeriodID           *uuid.UUID `json:"period_id,omitempty"`
	RunNumber          int        `json:"run_number"`
	Layer              string     `json:"layer"`
	RangeFrom          string     `json:"range_from"`
	RangeTo            string     `json:"range_to"`
	Status             string     `json:"status"`
	RuleSetHash        string     `json:"rule_set_hash"`
	InputSnapshotHash  string     `json:"input_snapshot_hash"`
	ExpectedTotalMinor int64      `json:"expected_total_minor"`
	ExceptionCount     int        `json:"exception_count"`
	ErrorMessage       *string    `json:"error_message,omitempty"`
	StartedAt          *time.Time `json:"started_at,omitempty"`
	FinishedAt         *time.Time `json:"finished_at,omitempty"`
}

func reconciliationRunAuditPayload(run domain.ReconciliationRun) reconciliationRunAudit {
	return reconciliationRunAudit{
		ID:                 run.ID,
		ProviderAccountID:  run.ProviderAccountID,
		BankAccountID:      run.BankAccountID,
		PeriodID:           run.PeriodID,
		RunNumber:          run.RunNumber,
		Layer:              string(run.Layer),
		RangeFrom:          run.RangeFrom.Format("2006-01-02"),
		RangeTo:            run.RangeTo.Format("2006-01-02"),
		Status:             string(run.Status),
		RuleSetHash:        run.RuleSetHash,
		InputSnapshotHash:  run.InputSnapshotHash,
		ExpectedTotalMinor: run.ExpectedTotalMinor,
		ExceptionCount:     run.ExceptionCount,
		ErrorMessage:       run.ErrorMessage,
		StartedAt:          run.StartedAt,
		FinishedAt:         run.FinishedAt,
	}
}

type matchGroupAudit struct {
	ID          uuid.UUID       `json:"id"`
	RunID       uuid.UUID       `json:"run_id"`
	Layer       string          `json:"layer"`
	Status      string          `json:"status"`
	RuleVersion int             `json:"rule_version"`
	Evidence    json.RawMessage `json:"evidence"`
}

func matchGroupAuditPayload(group domain.MatchGroup) matchGroupAudit {
	return matchGroupAudit{
		ID:          group.ID,
		RunID:       group.RunID,
		Layer:       string(group.Layer),
		Status:      string(group.Status),
		RuleVersion: group.RuleVersion,
		Evidence:    group.Evidence,
	}
}
