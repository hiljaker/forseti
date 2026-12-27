package ingestion

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/hiljaker/forsetti/internal/domain"
)

const validBankCSV = `value_date,booking_date,description,reference,amount_minor,direction,balance_minor,currency
2026-12-12,2026-12-12,PAYOUT ALPHA,PO-1,972250,in,1972250,IDR
,2026-12-13,BANK FEE,FEE-1,5000,out,1967250,IDR
`

func TestParseBankStatementCSV(t *testing.T) {
	result, err := ParseBankStatementCSV(strings.NewReader(validBankCSV))
	if err != nil {
		t.Fatalf("ParseBankStatementCSV() error = %v", err)
	}
	if result.TotalRows != 2 || len(result.Rows) != 2 || len(result.Errors) != 0 {
		t.Fatalf("result = %+v", result)
	}
	if result.Rows[0].Direction != domain.BankDirectionIn || result.Rows[0].AmountMinor != 972250 {
		t.Errorf("first row = %+v", result.Rows[0])
	}
	if result.Rows[1].EffectiveDate.Format("2006-01-02") != "2026-12-13" {
		t.Errorf("effective date = %s, want booking date fallback", result.Rows[1].EffectiveDate)
	}
	if result.Rows[1].ValueDate != nil {
		t.Errorf("value date = %v, want nil", result.Rows[1].ValueDate)
	}
}

func TestParseBankStatementCSVErrors(t *testing.T) {
	input := `value_date,booking_date,description,reference,amount_minor,direction,balance_minor,currency
,,MISSING DATE,MISS-1,1000,in,,IDR
2026-12-12,,BAD AMOUNT,BAD-1,not-a-number,in,,IDR
2026-12-12,,BAD DIRECTION,BAD-2,1000,sideways,,IDR
2026-12-12,,BAD CURRENCY,BAD-3,1000,in,,USD
,,DUPLICATE,DUP-1,1000,in,,IDR
,,DUPLICATE,DUP-1,1000,in,,IDR
`
	result, err := ParseBankStatementCSV(strings.NewReader(input))
	if err != nil {
		t.Fatalf("ParseBankStatementCSV() error = %v", err)
	}
	if len(result.Rows) != 0 {
		t.Fatalf("rows = %+v, want none", result.Rows)
	}
	wantCodes := []string{"MISSING_DATE", "INVALID_AMOUNT", "INVALID_DIRECTION", "INVALID_CURRENCY", "MISSING_DATE", "DUPLICATE_ROW"}
	if len(result.Errors) != len(wantCodes) {
		t.Fatalf("errors = %+v, want %d", result.Errors, len(wantCodes))
	}
	for index, want := range wantCodes {
		if result.Errors[index].ErrorCode != want {
			t.Errorf("error[%d] = %q, want %q", index, result.Errors[index].ErrorCode, want)
		}
	}
}

func TestParseBankStatementCSVHeaderAndLimits(t *testing.T) {
	if _, err := ParseBankStatementCSV(strings.NewReader("a,b\n1,2\n")); !errors.Is(err, ErrBankInvalidHeader) {
		t.Errorf("header error = %v, want ErrBankInvalidHeader", err)
	}
	if _, err := ParseBankStatementCSVWithLimits(strings.NewReader(validBankCSV), 1, 0); !errors.Is(err, ErrTooManyRows) {
		t.Errorf("limit error = %v, want ErrTooManyRows", err)
	}
}

func TestParseBankStatementXLSX(t *testing.T) {
	buffer := bankWorkbook(t, [][]string{
		{"value_date", "booking_date", "description", "reference", "amount_minor", "direction", "balance_minor", "currency"},
		{"2026-12-12", "2026-12-12", "PAYOUT ALPHA", "PO-1", "972250", "in", "1972250", "IDR"},
	})
	result, err := ParseBankStatementXLSX(buffer, 0)
	if err != nil {
		t.Fatalf("ParseBankStatementXLSX() error = %v", err)
	}
	if len(result.Rows) != 1 || result.Rows[0].AmountMinor != 972250 {
		t.Fatalf("rows = %+v", result.Rows)
	}
}

func TestParseBankStatementXLSXRejectsMultipleSheets(t *testing.T) {
	file := excelize.NewFile()
	first := file.GetSheetName(0)
	writeBankSheet(t, file, first)
	if _, err := file.NewSheet("Second"); err != nil {
		t.Fatalf("NewSheet() error = %v", err)
	}
	writeBankSheet(t, file, "Second")
	buffer, err := file.WriteToBuffer()
	if err != nil {
		t.Fatalf("WriteToBuffer() error = %v", err)
	}
	if _, err := ParseBankStatementXLSX(buffer, 0); !errors.Is(err, ErrBankMultipleSheets) {
		t.Errorf("error = %v, want ErrBankMultipleSheets", err)
	}
}

func bankWorkbook(t *testing.T, rows [][]string) *bytes.Buffer {
	t.Helper()
	file := excelize.NewFile()
	sheet := file.GetSheetName(0)
	for rowIndex, row := range rows {
		for columnIndex, value := range row {
			cell, err := excelize.CoordinatesToCellName(columnIndex+1, rowIndex+1)
			if err != nil {
				t.Fatalf("CoordinatesToCellName() error = %v", err)
			}
			if err := file.SetCellValue(sheet, cell, value); err != nil {
				t.Fatalf("SetCellValue() error = %v", err)
			}
		}
	}
	buffer, err := file.WriteToBuffer()
	if err != nil {
		t.Fatalf("WriteToBuffer() error = %v", err)
	}
	return buffer
}

func writeBankSheet(t *testing.T, file *excelize.File, sheet string) {
	t.Helper()
	rows := [][]string{
		{"value_date", "booking_date", "description", "reference", "amount_minor", "direction", "balance_minor", "currency"},
		{"2026-12-12", "2026-12-12", "PAYOUT ALPHA", "PO-1", "972250", "in", "1972250", "IDR"},
	}
	for rowIndex, row := range rows {
		for columnIndex, value := range row {
			cell, err := excelize.CoordinatesToCellName(columnIndex+1, rowIndex+1)
			if err != nil {
				t.Fatalf("CoordinatesToCellName() error = %v", err)
			}
			if err := file.SetCellValue(sheet, cell, value); err != nil {
				t.Fatalf("SetCellValue() error = %v", err)
			}
		}
	}
}
