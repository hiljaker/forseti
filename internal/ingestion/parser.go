package ingestion

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hiljaker/forsetti/internal/normalization"
)

var (
	ErrInvalidHeader   = errors.New("ingestion: invalid csv header")
	ErrInvalidEncoding = errors.New("ingestion: invalid utf-8 encoding")
	ErrTooManyRows     = errors.New("ingestion: too many rows")
	ErrTooManyErrors   = errors.New("ingestion: too many row errors")
)

var providerReportHeader = []string{
	"provider_transaction_id",
	"amount_minor",
	"currency",
	"status_raw",
	"occurred_at",
	"settled_at",
	"parent_provider_transaction_id",
}

type ParsedProviderRow struct {
	RowNumber                   int
	RawRowID                    string
	ProviderTransactionID       string
	AmountMinor                 int64
	Currency                    string
	StatusRaw                   string
	OccurredAt                  time.Time
	SettledAt                   *time.Time
	ParentProviderTransactionID string
	Axes                        normalization.Axes
}

type RowError struct {
	RowNumber    int
	Field        string
	RawValue     string
	ErrorCode    string
	ErrorMessage string
	RowHash      string
}

type ParseResult struct {
	Rows      []ParsedProviderRow
	Errors    []RowError
	TotalRows int
}

func ParseProviderReport(reader io.Reader, providerCode string) (ParseResult, error) {
	return ParseProviderReportWithLimits(reader, providerCode, 0, 0)
}

// ParseProviderReportWithLimits parses a provider report while enforcing
// caller-provided row and error limits. Limits are checked during parsing so a
// hostile or broken file cannot force the worker to build an unbounded result
// set before being rejected. Zero means unlimited.
func ParseProviderReportWithLimits(reader io.Reader, providerCode string, maxRows, maxErrors int) (ParseResult, error) {
	csvReader := csv.NewReader(reader)
	csvReader.FieldsPerRecord = -1
	csvReader.TrimLeadingSpace = true

	header, err := csvReader.Read()
	if errors.Is(err, io.EOF) {
		return ParseResult{}, ErrEmptyFile
	}
	if err != nil {
		return ParseResult{}, fmt.Errorf("read csv header: %w", err)
	}
	for _, field := range header {
		if !utf8.ValidString(field) {
			return ParseResult{}, ErrInvalidEncoding
		}
	}
	if len(header) != len(providerReportHeader) {
		return ParseResult{}, fmt.Errorf("%w: expected %d columns, got %d", ErrInvalidHeader, len(providerReportHeader), len(header))
	}
	for index, expected := range providerReportHeader {
		if strings.TrimSpace(header[index]) != expected {
			return ParseResult{}, fmt.Errorf("%w: column %d must be %s", ErrInvalidHeader, index+1, expected)
		}
	}

	result := ParseResult{}
	seenRows := make(map[string]struct{})
	seenTransactions := make(map[string]struct{})
	rowNumber := 1
	for {
		if maxErrors > 0 && len(result.Errors) > maxErrors {
			return ParseResult{}, ErrTooManyErrors
		}

		record, err := csvReader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return ParseResult{}, fmt.Errorf("read csv row %d: %w", rowNumber+1, err)
		}
		rowNumber++
		result.TotalRows++
		if maxRows > 0 && result.TotalRows > maxRows {
			return ParseResult{}, ErrTooManyRows
		}

		if len(record) != len(providerReportHeader) {
			result.Errors = append(result.Errors, RowError{
				RowNumber:    rowNumber,
				Field:        "row",
				ErrorCode:    "INVALID_COLUMNS",
				ErrorMessage: fmt.Sprintf("expected %d columns, got %d", len(providerReportHeader), len(record)),
			})
			continue
		}
		invalidEncoding := false
		for _, value := range record {
			if !utf8.ValidString(value) {
				invalidEncoding = true
				break
			}
		}
		if invalidEncoding {
			result.Errors = append(result.Errors, RowError{
				RowNumber:    rowNumber,
				Field:        "row",
				ErrorCode:    "INVALID_ENCODING",
				ErrorMessage: "row contains invalid utf-8",
			})
			continue
		}

		rowHash := hashFields(record)
		if _, exists := seenRows[rowHash]; exists {
			result.Errors = append(result.Errors, RowError{
				RowNumber:    rowNumber,
				Field:        "row",
				ErrorCode:    "DUPLICATE_ROW",
				ErrorMessage: "row hash already exists in this file",
				RowHash:      rowHash,
			})
			continue
		}
		seenRows[rowHash] = struct{}{}

		transactionID := strings.TrimSpace(record[0])
		if transactionID == "" {
			result.Errors = append(result.Errors, rowError(rowNumber, "provider_transaction_id", record[0], "REQUIRED", "is required", rowHash))
			continue
		}
		amount, err := strconv.ParseInt(strings.TrimSpace(record[1]), 10, 64)
		if err != nil || amount <= 0 {
			result.Errors = append(result.Errors, rowError(rowNumber, "amount_minor", record[1], "INVALID_AMOUNT", "must be an integer greater than 0", rowHash))
			continue
		}
		currency := strings.ToUpper(strings.TrimSpace(record[2]))
		if !validCurrency(currency) {
			result.Errors = append(result.Errors, rowError(rowNumber, "currency", record[2], "INVALID_CURRENCY", "must be a 3-letter ISO 4217 code", rowHash))
			continue
		}
		statusRaw := strings.TrimSpace(record[3])
		if statusRaw == "" {
			result.Errors = append(result.Errors, rowError(rowNumber, "status_raw", record[3], "REQUIRED", "is required", rowHash))
			continue
		}
		occurredAt, err := time.Parse(time.RFC3339, strings.TrimSpace(record[4]))
		if err != nil {
			result.Errors = append(result.Errors, rowError(rowNumber, "occurred_at", record[4], "INVALID_TIMESTAMP", "must use RFC3339", rowHash))
			continue
		}
		var settledAt *time.Time
		if value := strings.TrimSpace(record[5]); value != "" {
			parsed, err := time.Parse(time.RFC3339, value)
			if err != nil {
				result.Errors = append(result.Errors, rowError(rowNumber, "settled_at", record[5], "INVALID_TIMESTAMP", "must use RFC3339", rowHash))
				continue
			}
			settledAt = &parsed
		}
		if _, exists := seenTransactions[transactionID]; exists {
			result.Errors = append(result.Errors, rowError(rowNumber, "provider_transaction_id", transactionID, "DUPLICATE_TRANSACTION", "duplicate provider transaction id in file", rowHash))
			continue
		}
		seenTransactions[transactionID] = struct{}{}

		patch, err := normalization.Map(providerCode, statusRaw)
		if err != nil {
			result.Errors = append(result.Errors, rowError(rowNumber, "status_raw", statusRaw, "UNKNOWN_STATUS", err.Error(), rowHash))
			continue
		}
		axes, err := normalization.Apply(normalization.Axes{}, patch)
		if err != nil {
			result.Errors = append(result.Errors, rowError(rowNumber, "status_raw", statusRaw, "INVALID_TRANSITION", err.Error(), rowHash))
			continue
		}

		result.Rows = append(result.Rows, ParsedProviderRow{
			RowNumber:                   rowNumber,
			RawRowID:                    rowHash,
			ProviderTransactionID:       transactionID,
			AmountMinor:                 amount,
			Currency:                    currency,
			StatusRaw:                   statusRaw,
			OccurredAt:                  occurredAt.UTC(),
			SettledAt:                   settledAt,
			ParentProviderTransactionID: strings.TrimSpace(record[6]),
			Axes:                        axes,
		})
	}
	if maxErrors > 0 && len(result.Errors) > maxErrors {
		return ParseResult{}, ErrTooManyErrors
	}
	return result, nil
}

func hashFields(fields []string) string {
	hasher := sha256.New()
	for index, field := range fields {
		if index > 0 {
			_, _ = hasher.Write([]byte{0x1f})
		}
		_, _ = hasher.Write([]byte(strings.TrimSpace(field)))
	}
	return hex.EncodeToString(hasher.Sum(nil))
}

func rowError(rowNumber int, field, rawValue, code, message, rowHash string) RowError {
	return RowError{
		RowNumber:    rowNumber,
		Field:        field,
		RawValue:     rawValue,
		ErrorCode:    code,
		ErrorMessage: message,
		RowHash:      rowHash,
	}
}
