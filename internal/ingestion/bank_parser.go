package ingestion

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"

	"github.com/hiljaker/forsetti/internal/domain"
)

var (
	ErrBankInvalidHeader  = errors.New("ingestion: invalid bank statement header")
	ErrBankMultipleSheets = errors.New("ingestion: bank statement workbook must have exactly one non-empty worksheet")
	ErrBankInvalidSheet   = errors.New("ingestion: bank statement worksheet is empty")
)

var bankStatementHeader = []string{
	"value_date",
	"booking_date",
	"description",
	"reference",
	"amount_minor",
	"direction",
	"balance_minor",
	"currency",
}

type ParsedBankRow struct {
	RowNumber     int
	RawRowID      string
	ValueDate     *time.Time
	BookingDate   *time.Time
	EffectiveDate time.Time
	Direction     domain.BankDirection
	AmountMinor   int64
	Currency      string
	Reference     string
	Description   string
	BalanceMinor  *int64
	RowHash       string
}

type BankParseResult struct {
	Rows      []ParsedBankRow
	Errors    []RowError
	TotalRows int
}

func ParseBankStatementCSV(reader io.Reader) (BankParseResult, error) {
	return ParseBankStatementCSVWithLimits(reader, 0, 0)
}

// ParseBankStatementCSVWithLimits parses a bank statement CSV while enforcing
// row and error limits during parsing. Zero means unlimited.
func ParseBankStatementCSVWithLimits(reader io.Reader, maxRows, maxErrors int) (BankParseResult, error) {
	csvReader := csv.NewReader(reader)
	csvReader.FieldsPerRecord = -1
	csvReader.TrimLeadingSpace = true

	header, err := csvReader.Read()
	if errors.Is(err, io.EOF) {
		return BankParseResult{}, ErrEmptyFile
	}
	if err != nil {
		return BankParseResult{}, fmt.Errorf("read bank csv header: %w", err)
	}
	if err := validateBankHeader(header); err != nil {
		return BankParseResult{}, err
	}

	result := BankParseResult{}
	seenRows := make(map[string]struct{})
	rowNumber := 1
	for {
		if maxErrors > 0 && len(result.Errors) > maxErrors {
			return BankParseResult{}, ErrTooManyErrors
		}

		record, err := csvReader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return BankParseResult{}, fmt.Errorf("read bank csv row %d: %w", rowNumber+1, err)
		}
		rowNumber++
		if isBlankRecord(record) {
			continue
		}
		result.TotalRows++
		if maxRows > 0 && result.TotalRows > maxRows {
			return BankParseResult{}, ErrTooManyRows
		}

		record = padRecord(record, len(bankStatementHeader))
		if len(record) != len(bankStatementHeader) {
			result.Errors = append(result.Errors, RowError{
				RowNumber:    rowNumber,
				Field:        "row",
				ErrorCode:    "INVALID_COLUMNS",
				ErrorMessage: fmt.Sprintf("expected %d columns, got %d", len(bankStatementHeader), len(record)),
			})
			continue
		}
		if !validUTF8Record(record) {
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
			result.Errors = append(result.Errors, rowError(rowNumber, "row", "", "DUPLICATE_ROW", "row hash already exists in this file", rowHash))
			continue
		}
		seenRows[rowHash] = struct{}{}

		row, rowErr := parseBankRecord(record, rowNumber, rowHash)
		if rowErr != nil {
			result.Errors = append(result.Errors, *rowErr)
			continue
		}
		result.Rows = append(result.Rows, row)
	}
	if maxErrors > 0 && len(result.Errors) > maxErrors {
		return BankParseResult{}, ErrTooManyErrors
	}
	return result, nil
}

func ParseBankStatementXLSX(reader io.Reader, unzipLimit int64) (BankParseResult, error) {
	return ParseBankStatementXLSXWithLimits(reader, unzipLimit, 0, 0)
}

// ParseBankStatementXLSXWithLimits reads the first non-empty worksheet with
// excelize's streaming row iterator. A workbook with more than one non-empty
// worksheet is rejected to prevent silently ignoring statement data.
func ParseBankStatementXLSXWithLimits(reader io.Reader, unzipLimit int64, maxRows, maxErrors int) (BankParseResult, error) {
	options := excelize.Options{}
	if unzipLimit > 0 {
		options.UnzipSizeLimit = unzipLimit
		options.UnzipXMLSizeLimit = unzipLimit
	}
	file, err := excelize.OpenReader(reader, options)
	if err != nil {
		return BankParseResult{}, fmt.Errorf("open bank xlsx: %w", err)
	}
	defer func() {
		_ = file.Close()
	}()

	sheet, err := selectBankSheet(file)
	if err != nil {
		return BankParseResult{}, err
	}
	rows, err := file.Rows(sheet)
	if err != nil {
		return BankParseResult{}, fmt.Errorf("open bank worksheet rows: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	if !rows.Next() {
		if err := rows.Error(); err != nil {
			return BankParseResult{}, fmt.Errorf("read bank xlsx header: %w", err)
		}
		return BankParseResult{}, ErrEmptyFile
	}
	header, err := rows.Columns(excelize.Options{RawCellValue: true})
	if err != nil {
		return BankParseResult{}, fmt.Errorf("read bank xlsx header: %w", err)
	}
	if err := validateBankHeader(header); err != nil {
		return BankParseResult{}, err
	}

	result := BankParseResult{}
	seenRows := make(map[string]struct{})
	rowNumber := 1
	for rows.Next() {
		rowNumber++
		record, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil {
			return BankParseResult{}, fmt.Errorf("read bank xlsx row %d: %w", rowNumber, err)
		}
		if isBlankRecord(record) {
			continue
		}
		result.TotalRows++
		if maxRows > 0 && result.TotalRows > maxRows {
			return BankParseResult{}, ErrTooManyRows
		}
		if maxErrors > 0 && len(result.Errors) > maxErrors {
			return BankParseResult{}, ErrTooManyErrors
		}

		record = padRecord(record, len(bankStatementHeader))
		if len(record) != len(bankStatementHeader) {
			result.Errors = append(result.Errors, RowError{
				RowNumber:    rowNumber,
				Field:        "row",
				ErrorCode:    "INVALID_COLUMNS",
				ErrorMessage: fmt.Sprintf("expected %d columns, got %d", len(bankStatementHeader), len(record)),
			})
			continue
		}

		rowHash := hashFields(record)
		if _, exists := seenRows[rowHash]; exists {
			result.Errors = append(result.Errors, rowError(rowNumber, "row", "", "DUPLICATE_ROW", "row hash already exists in this file", rowHash))
			continue
		}
		seenRows[rowHash] = struct{}{}

		row, rowErr := parseBankRecord(record, rowNumber, rowHash)
		if rowErr != nil {
			result.Errors = append(result.Errors, *rowErr)
			continue
		}
		result.Rows = append(result.Rows, row)
	}
	if err := rows.Error(); err != nil {
		return BankParseResult{}, fmt.Errorf("iterate bank xlsx rows: %w", err)
	}
	if maxErrors > 0 && len(result.Errors) > maxErrors {
		return BankParseResult{}, ErrTooManyErrors
	}
	return result, nil
}

func selectBankSheet(file *excelize.File) (string, error) {
	var selected string
	nonEmpty := 0
	for _, sheet := range file.GetSheetList() {
		hasData, err := sheetHasData(file, sheet)
		if err != nil {
			return "", fmt.Errorf("inspect bank worksheet %q: %w", sheet, err)
		}
		if !hasData {
			continue
		}
		nonEmpty++
		if selected == "" {
			selected = sheet
		}
	}
	if nonEmpty == 0 {
		return "", ErrBankInvalidSheet
	}
	if nonEmpty > 1 {
		return "", ErrBankMultipleSheets
	}
	return selected, nil
}

func sheetHasData(file *excelize.File, sheet string) (bool, error) {
	dimension, err := file.GetSheetDimension(sheet)
	if err != nil {
		return false, err
	}
	dimension = strings.TrimSpace(dimension)
	if dimension == "" {
		return false, nil
	}
	if dimension != "A1" {
		return true, nil
	}
	cell, err := file.GetCellValue(sheet, "A1", excelize.Options{RawCellValue: true})
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(cell) != "", nil
}

func validateBankHeader(header []string) error {
	if len(header) == 0 {
		return ErrEmptyFile
	}
	for _, field := range header {
		if !utf8.ValidString(field) {
			return ErrInvalidEncoding
		}
	}
	header = padRecord(header, len(bankStatementHeader))
	if len(header) != len(bankStatementHeader) {
		return fmt.Errorf("%w: expected %d columns, got %d", ErrBankInvalidHeader, len(bankStatementHeader), len(header))
	}
	for index, expected := range bankStatementHeader {
		if strings.TrimSpace(header[index]) != expected {
			return fmt.Errorf("%w: column %d must be %s", ErrBankInvalidHeader, index+1, expected)
		}
	}
	return nil
}

func parseBankRecord(record []string, rowNumber int, rowHash string) (ParsedBankRow, *RowError) {
	valueDate, valueErr := parseBankDate(record[0])
	if valueErr != nil {
		return ParsedBankRow{}, rowErrorPtr(rowNumber, "value_date", record[0], "INVALID_DATE", "must use YYYY-MM-DD or Excel date serial", rowHash)
	}
	bookingDate, bookingErr := parseBankDate(record[1])
	if bookingErr != nil {
		return ParsedBankRow{}, rowErrorPtr(rowNumber, "booking_date", record[1], "INVALID_DATE", "must use YYYY-MM-DD or Excel date serial", rowHash)
	}
	if valueDate == nil && bookingDate == nil {
		return ParsedBankRow{}, rowErrorPtr(rowNumber, "value_date", "", "MISSING_DATE", "value_date or booking_date is required", rowHash)
	}
	effectiveDate := valueDate
	if effectiveDate == nil {
		effectiveDate = bookingDate
	}
	effective := effectiveDate.UTC()

	amount, err := strconv.ParseInt(strings.TrimSpace(record[4]), 10, 64)
	if err != nil || amount <= 0 {
		return ParsedBankRow{}, rowErrorPtr(rowNumber, "amount_minor", record[4], "INVALID_AMOUNT", "must be an integer greater than 0", rowHash)
	}
	direction := domain.BankDirection(strings.ToLower(strings.TrimSpace(record[5])))
	if direction != domain.BankDirectionIn && direction != domain.BankDirectionOut {
		return ParsedBankRow{}, rowErrorPtr(rowNumber, "direction", record[5], "INVALID_DIRECTION", "must be in or out", rowHash)
	}
	var balance *int64
	if raw := strings.TrimSpace(record[6]); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return ParsedBankRow{}, rowErrorPtr(rowNumber, "balance_minor", record[6], "INVALID_BALANCE", "must be an integer", rowHash)
		}
		balance = &parsed
	}
	currency := strings.ToUpper(strings.TrimSpace(record[7]))
	if currency != "IDR" {
		return ParsedBankRow{}, rowErrorPtr(rowNumber, "currency", record[7], "INVALID_CURRENCY", "must be IDR", rowHash)
	}

	return ParsedBankRow{
		RowNumber:     rowNumber,
		RawRowID:      rowHash,
		ValueDate:     valueDate,
		BookingDate:   bookingDate,
		EffectiveDate: effective,
		Direction:     direction,
		AmountMinor:   amount,
		Currency:      currency,
		Reference:     strings.TrimSpace(record[3]),
		Description:   strings.TrimSpace(record[2]),
		BalanceMinor:  balance,
		RowHash:       rowHash,
	}, nil
}

func parseBankDate(raw string) (*time.Time, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return nil, nil
	}
	if parsed, err := time.Parse("2006-01-02", value); err == nil {
		parsed = parsed.UTC()
		return &parsed, nil
	}
	serial, err := strconv.ParseFloat(value, 64)
	if err != nil || serial <= 0 || serial > 2958465 {
		return nil, errors.New("invalid bank date")
	}
	days := int(serial)
	parsed := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, days)
	parsed = parsed.UTC()
	return &parsed, nil
}

func padRecord(record []string, width int) []string {
	for len(record) < width {
		record = append(record, "")
	}
	return record
}

func isBlankRecord(record []string) bool {
	for _, value := range record {
		if strings.TrimSpace(value) != "" {
			return false
		}
	}
	return true
}

func validUTF8Record(record []string) bool {
	for _, value := range record {
		if !utf8.ValidString(value) {
			return false
		}
	}
	return true
}

func rowErrorPtr(rowNumber int, field, rawValue, code, message, rowHash string) *RowError {
	err := rowError(rowNumber, field, rawValue, code, message, rowHash)
	return &err
}
