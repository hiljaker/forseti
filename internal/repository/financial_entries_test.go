package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/matching"
	"github.com/hiljaker/forsetti/internal/settlement"
)

func TestSettlementServiceRecordsAndCalculatesNet(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	manualService, tenant, expected, transaction := manualMatchFixture(t, repo, 2_000_000)
	if _, err := manualService.CreateManualMatch(ctx, tenant, matching.AuditInfo{
		ActorType: domain.AuditActorUser,
		ActorID:   testAuditInfo().ActorID,
	}, matching.CreateManualMatchInput{
		ExpectedPaymentID:     expected.ID,
		ProviderTransactionID: transaction.ID,
		AmountMinor:           1_000_000,
		Reason:                "gross payment",
	}); err != nil {
		t.Fatalf("CreateManualMatch() error = %v", err)
	}

	service := settlement.NewService(repo)
	today := time.Now().UTC()
	for _, input := range []settlement.RecordInput{
		{
			ProviderAccountID:     transaction.ProviderAccountID,
			ProviderTransactionID: &transaction.ID,
			EntryType:             domain.FinancialEntryFeeDebit,
			Direction:             domain.FinancialDirectionOut,
			AmountMinor:           25_000,
			Currency:              "IDR",
			OccurredAt:            today,
			Source:                domain.FinancialEntrySourceManual,
			SourceKey:             "test:fee:1",
		},
		{
			ProviderAccountID:     transaction.ProviderAccountID,
			ProviderTransactionID: &transaction.ID,
			EntryType:             domain.FinancialEntryTaxDebit,
			Direction:             domain.FinancialDirectionOut,
			AmountMinor:           2_750,
			Currency:              "IDR",
			OccurredAt:            today,
			Source:                domain.FinancialEntrySourceManual,
			SourceKey:             "test:tax:1",
		},
	} {
		if _, err := service.Record(ctx, tenant, input); err != nil {
			t.Fatalf("Record() error = %v", err)
		}
	}

	net, err := service.Net(ctx, tenant, "IDR", today, today)
	if err != nil {
		t.Fatalf("Net() error = %v", err)
	}
	if net.Net != 972_250 {
		t.Errorf("net = %d, want 972250", net.Net)
	}
	if net.PaymentCredits != 1_000_000 || net.Fees != 25_000 || net.Taxes != 2_750 {
		t.Errorf("net breakdown = %+v", net)
	}
}
