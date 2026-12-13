# ADR-0014 — Bank statement import CSV/XLSX

- Status: accepted
- Date: 2026-12-13
- Deciders: owner, implementation agent
- Related: [ADR-0009](0009-money-time.md), [ADR-0013](0013-local-object-storage.md)

## Context

FST-21 mencakup import laporan provider dan bank statement. Implementasi Sprint 4 baru menerima `source_type=provider_report` dengan file CSV. SRS ING-004 dan PRD FR-007 mewajibkan bank statement CSV/XLSX, sedangkan `bank_statements`, `bank_statement_entries`, dan `bank_entries` sudah ada di data model tetapi belum ada migration atau parser.

Format bank statement tidak boleh dipaksakan sama dengan laporan provider. Baris bank membutuhkan tanggal efektif, arah dana, referensi, dan provenance yang berbeda. File XLSX juga tidak boleh dibaca dengan memuat seluruh workbook ke memori karena batas ukuran file tetap berlaku.

## Decision

### Sumber dan validasi file

- `source_type=bank_statement` wajib membawa `bank_account_id`; `provider_account_id` harus kosong.
- Ekstensi yang diterima: `.csv` dan `.xlsx`. Ekstensi lain ditolak sebelum file disimpan.
- CSV memakai `encoding/csv` streaming. XLSX memakai `github.com/xuri/excelize/v2` dengan API streaming (`OpenReader`/`Rows`), bukan `GetRows` untuk seluruh sheet. Versi awal yang dipakai adalah v2.11.1.
- Workbook hanya boleh memiliki satu worksheet non-empty. Worksheet pertama dipakai; jika ada worksheet non-empty lain, import `failed` dengan `MULTIPLE_SHEETS` daripada diam-diam mengabaikan data.
- Batas ukuran file, jumlah baris, dan jumlah error memakai konfigurasi import yang sama dengan provider report.
- XLSX macro tidak didukung. Formula dibaca sebagai nilai cache; formula tanpa nilai cache dianggap sel kosong.

### Header kanonik

CSV dan XLSX memakai urutan kolom yang sama:

```text
value_date,booking_date,description,reference,amount_minor,direction,balance_minor,currency
```

Aturan baris:

- Minimal salah satu `value_date` atau `booking_date` harus terisi.
- Tanggal memakai `YYYY-MM-DD`; sel tanggal XLSX dinormalisasi ke tanggal GMT+7.
- `effective_date = value_date`, fallback ke `booking_date`.
- `amount_minor` adalah integer positif. Arah dana ditentukan oleh `direction` (`in`/`out`), bukan tanda nominal.
- `currency` wajib `IDR` di v1.
- `description`, `reference`, dan `balance_minor` boleh kosong.
- `row_hash` dihitung dari nilai kanonik setelah normalisasi. Baris duplikat dalam satu statement masuk quarantine dengan `DUPLICATE_ROW`.

### Penyimpanan dan provenance

- Satu baris valid membuat satu `bank_statement_entries` dan satu `bank_entries` dalam transaksi yang sama.
- `bank_statements.statement_ref` memakai nama file tanpa ekstensi. `period_start` dan `period_end` dihitung dari `effective_date` minimum/maksimum.
- `bank_entries` mendapat kolom provenance eksplisit `raw_source_id`, `import_batch_id`, dan `raw_row_id`, semuanya nullable untuk entry manual. `statement_entry_id` unik agar satu baris statement tidak menghasilkan dua ledger entry.
- `bank_entries.entry_type` awal: `in` menjadi `bank_credit`; `out` menjadi `bank_adjustment_debit` netral. Klasifikasi `bank_fee_debit` atau `bank_return_debit` yang lebih spesifik ditunda ke sprint rekonsiliasi bank karena format statement v1 tidak membawa tipe biaya/return.
- Status statement mengikuti status import. Entry baru berstatus `unmatched`; bank entry baru berstatus `active`.
- Baris invalid memakai partial acceptance dan `import_row_errors`; header, encoding, worksheet, atau file yang tidak valid membuat import `failed`.

## Consequences

### Positif

- CSV dan XLSX memakai kontrak baris yang sama, sehingga parser dan test tidak bercabang pada level domain.
- Provenance bank dapat ditelusuri tanpa membuka JSONB.
- Satu baris statement tidak bisa menghasilkan dua bank entry.
- XLSX tetap dibatasi oleh ukuran, jumlah baris, dan jumlah error.

### Negatif

- Menambah dependency `excelize`.
- Workbook multi-sheet ditolak, sehingga operator harus mengekspor satu sheet.
- Entry `out` awalnya generik dan perlu klasifikasi lanjutan untuk fee/return.
- Format header bank menjadi kontrak baru yang harus dijaga.

### Risiko

- XLSX decompression bomb atau file rusak. Mitigasi: batas ukuran, streaming, dan validasi worksheet.
- Perbedaan format tanggal antar-bank. Mitigasi: format kanonik dan error per baris.
- Duplikat baris legitimate dengan nilai identik. Mitigasi: quarantine dan file koreksi, bukan auto-delete.
- `row_hash` berubah jika normalisasi berubah. Mitigasi: versioning parser dan test fixture.

## Alternatif

- **CSV saja**: lebih sederhana, tetapi tidak memenuhi ING-004 dan PRD FR-007.
- **Konversi XLSX ke CSV di luar aplikasi**: menambah langkah operator dan menghilangkan provenance file asli.
- **Library XLSX lain**: `tealeg/xlsx` sudah tidak aktif; `excelize` maintained dan mendukung streaming.
- **Muat seluruh workbook**: lebih mudah, tetapi melanggar batas memori untuk file besar.
- **Semua baris `out` tidak membuat bank entry**: menghindari tipe generik, tetapi membuat fee/return tidak terlihat di ledger bank.

## Referensi

- [Domain E — Ingestion](../06-domain-e-ingestion.md)
- [Data model — bank](../12-data-model.md#bank_statements)
- [API import](../13-api.md)
- [Test strategy](../14-test-strategy.md)
