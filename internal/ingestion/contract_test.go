package ingestion

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hiljaker/forsetti/internal/domain"
)

// TestProviderAdapterContract membuktikan fixture adapter Alpha/Beta/bank di
// testdata/ dipetakan ke sumbu status kanonik dan provenance yang sama.
func TestProviderAdapterContract(t *testing.T) {
	read := func(parts ...string) *os.File {
		t.Helper()
		path := filepath.Join(append([]string{"..", "..", "testdata"}, parts...)...)
		file, err := os.Open(path)
		if err != nil {
			t.Fatalf("open fixture %s: %v", path, err)
		}
		t.Cleanup(func() { _ = file.Close() })
		return file
	}

	t.Run("alpha provider report", func(t *testing.T) {
		result, err := ParseProviderReport(read("providers", "alpha", "alpha-report.csv"), "alpha")
		if err != nil {
			t.Fatalf("ParseProviderReport(alpha) error = %v", err)
		}
		if result.TotalRows != 3 || len(result.Rows) != 3 || len(result.Errors) != 0 {
			t.Fatalf("result = %+v", result)
		}
		settled := result.Rows[0]
		if settled.ProviderTransactionID != "alpha_1001" || settled.AmountMinor != 1_000_000 || settled.Currency != "IDR" {
			t.Errorf("settled row = %+v", settled)
		}
		if settled.Axes.Capture != domain.CaptureStatusCaptured || settled.Axes.Settlement != domain.SettlementStatusSettled {
			t.Errorf("settled axes = %+v", settled.Axes)
		}
		if settled.SettledAt == nil || settled.RawRowID == "" {
			t.Errorf("settled provenance = %+v", settled)
		}
		captured := result.Rows[1]
		if captured.Axes.Capture != domain.CaptureStatusCaptured || captured.Axes.Settlement != domain.SettlementStatusNotSettled {
			t.Errorf("captured axes = %+v", captured.Axes)
		}
		authorised := result.Rows[2]
		if authorised.Axes.Authorization != domain.AuthorizationStatusAuthorized || authorised.Axes.Capture != domain.CaptureStatusNotCaptured {
			t.Errorf("authorised axes = %+v", authorised.Axes)
		}
	})

	t.Run("beta provider report", func(t *testing.T) {
		result, err := ParseProviderReport(read("providers", "beta", "beta-settlement.csv"), "beta")
		if err != nil {
			t.Fatalf("ParseProviderReport(beta) error = %v", err)
		}
		if result.TotalRows != 2 || len(result.Rows) != 2 || len(result.Errors) != 0 {
			t.Fatalf("result = %+v", result)
		}
		if result.Rows[0].Axes.Capture != domain.CaptureStatusCaptured || result.Rows[0].Axes.Settlement != domain.SettlementStatusNotSettled {
			t.Errorf("succeeded axes = %+v", result.Rows[0].Axes)
		}
		if result.Rows[1].Axes.Capture != domain.CaptureStatusCaptured || result.Rows[1].Axes.Settlement != domain.SettlementStatusSettled {
			t.Errorf("settled axes = %+v", result.Rows[1].Axes)
		}
	})

	t.Run("bank statement", func(t *testing.T) {
		result, err := ParseBankStatementCSV(read("bank", "bank-statement.csv"))
		if err != nil {
			t.Fatalf("ParseBankStatementCSV() error = %v", err)
		}
		if result.TotalRows != 2 || len(result.Rows) != 2 || len(result.Errors) != 0 {
			t.Fatalf("result = %+v", result)
		}
		if result.Rows[0].EffectiveDate.Format("2006-01-02") != "2026-12-12" || result.Rows[0].Direction != domain.BankDirectionIn || result.Rows[0].AmountMinor != 972_250 {
			t.Errorf("credit row = %+v", result.Rows[0])
		}
		if result.Rows[1].ValueDate != nil || result.Rows[1].EffectiveDate.Format("2006-01-02") != "2026-12-13" || result.Rows[1].Direction != domain.BankDirectionOut {
			t.Errorf("fee row = %+v", result.Rows[1])
		}
	})
}
