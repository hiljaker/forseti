package ingestion

import (
	"errors"
	"strings"
	"testing"

	"github.com/hiljaker/forsetti/internal/domain"
)

const providerHeader = "provider_transaction_id,amount_minor,currency,status_raw,occurred_at,settled_at,parent_provider_transaction_id\n"

func TestParseProviderReportValidRows(t *testing.T) {
	input := providerHeader +
		"py_1,1000,IDR,SUCCEEDED,2026-12-12T10:00:00Z,,\n" +
		"py_2,2000,IDR,SETTLED,2026-12-12T11:00:00Z,2026-12-13T11:00:00Z,\n"

	result, err := ParseProviderReport(strings.NewReader(input), "beta")
	if err != nil {
		t.Fatalf("ParseProviderReport() error = %v", err)
	}
	if result.TotalRows != 2 || len(result.Rows) != 2 || len(result.Errors) != 0 {
		t.Fatalf("result = %+v", result)
	}
	if result.Rows[0].Axes.Capture != domain.CaptureStatusCaptured {
		t.Errorf("capture = %q, want captured", result.Rows[0].Axes.Capture)
	}
	if result.Rows[1].Axes.Settlement != domain.SettlementStatusSettled {
		t.Errorf("settlement = %q, want settled", result.Rows[1].Axes.Settlement)
	}
	if result.Rows[1].SettledAt == nil {
		t.Error("SettledAt is nil")
	}
	if result.Rows[0].RawRowID == "" {
		t.Error("RawRowID is empty")
	}
}

func TestParseProviderReportPartialAcceptance(t *testing.T) {
	input := providerHeader +
		"py_1,0,IDR,SUCCEEDED,2026-12-12T10:00:00Z,,\n" +
		"py_2,1000,IDR,UNKNOWN_STATUS,2026-12-12T10:00:00Z,,\n" +
		"py_3,1000,IDR,SUCCEEDED,not-a-date,,\n" +
		"py_4,1000,IDR,SUCCEEDED,2026-12-12T10:00:00Z,,\n" +
		"py_4,2000,IDR,SUCCEEDED,2026-12-12T10:00:00Z,,\n" +
		"py_4,1000,IDR,SUCCEEDED,2026-12-12T10:00:00Z,,\n" +
		"py_5,1000,IDR,SUCCEEDED,2026-12-12T10:00:00Z,,\n"

	result, err := ParseProviderReport(strings.NewReader(input), "beta")
	if err != nil {
		t.Fatalf("ParseProviderReport() error = %v", err)
	}
	if result.TotalRows != 7 {
		t.Errorf("TotalRows = %d, want 7", result.TotalRows)
	}
	if len(result.Rows) != 2 {
		t.Errorf("Rows = %d, want 2", len(result.Rows))
	}
	codes := make(map[string]int)
	for _, rowError := range result.Errors {
		codes[rowError.ErrorCode]++
	}
	if codes["INVALID_AMOUNT"] != 1 || codes["UNKNOWN_STATUS"] != 1 || codes["INVALID_TIMESTAMP"] != 1 || codes["DUPLICATE_ROW"] != 1 || codes["DUPLICATE_TRANSACTION"] != 1 {
		t.Errorf("error codes = %+v", codes)
	}
}

func TestParseProviderReportLimits(t *testing.T) {
	input := providerHeader +
		"py_1,1000,IDR,SUCCEEDED,2026-12-12T10:00:00Z,,\n" +
		"py_2,2000,IDR,SUCCEEDED,2026-12-12T11:00:00Z,,\n"

	if _, err := ParseProviderReportWithLimits(strings.NewReader(input), "beta", 1, 0); !errors.Is(err, ErrTooManyRows) {
		t.Errorf("max rows error = %v, want ErrTooManyRows", err)
	}

	invalid := providerHeader +
		"py_1,0,IDR,SUCCEEDED,2026-12-12T10:00:00Z,,\n" +
		"py_2,0,IDR,SUCCEEDED,2026-12-12T11:00:00Z,,\n"
	if _, err := ParseProviderReportWithLimits(strings.NewReader(invalid), "beta", 0, 1); !errors.Is(err, ErrTooManyErrors) {
		t.Errorf("max errors error = %v, want ErrTooManyErrors", err)
	}

	mixed := providerHeader +
		"py_1,0,IDR,SUCCEEDED,2026-12-12T10:00:00Z,,\n" +
		"py_2,1000,IDR,SUCCEEDED,2026-12-12T11:00:00Z,,\n"
	result, err := ParseProviderReportWithLimits(strings.NewReader(mixed), "beta", 0, 1)
	if err != nil {
		t.Fatalf("max errors at limit error = %v, want nil", err)
	}
	if len(result.Errors) != 1 || len(result.Rows) != 1 {
		t.Errorf("result = %+v, want one error and one row", result)
	}
}

func TestParseProviderReportHeaderAndEncoding(t *testing.T) {
	if _, err := ParseProviderReport(strings.NewReader("wrong,header\n"), "beta"); !errors.Is(err, ErrInvalidHeader) {
		t.Errorf("header error = %v, want ErrInvalidHeader", err)
	}
	if _, err := ParseProviderReport(strings.NewReader(""), "beta"); !errors.Is(err, ErrEmptyFile) {
		t.Errorf("empty error = %v, want ErrEmptyFile", err)
	}
	invalid := []byte(providerHeader)
	invalid[0] = 0xff
	if _, err := ParseProviderReport(strings.NewReader(string(invalid)), "beta"); !errors.Is(err, ErrInvalidEncoding) {
		t.Errorf("encoding error = %v, want ErrInvalidEncoding", err)
	}
}
