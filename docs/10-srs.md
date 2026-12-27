# SRS — System Requirements Specification

> Status: draft
> Audience: implementation agent/engineer
> Depends on: BRD, PRD, Domain A–E
> Feeds: architecture, data model, API, test strategy

## 1. Tujuan dan ruang lingkup

Dokumen ini mendefinisikan perilaku sistem FORSETTI v1: input, output, aturan, error, keamanan, performa, dan traceability.

Di luar scope: payment processing, fund transfer, GL, FX, direct bank API, AI matching, mobile app.

## 2. Konteks sistem

```
Merchant system ──API/CSV──┐
Provider Alpha ──file/API──┤
Provider Beta ──webhook────┼──> FORSETTI API + Worker ──> PostgreSQL
Bank ──CSV/XLSX────────────┘             │
                                         ├──> Object storage (raw)
                                         └──> Message broker (jobs)
```

FORSETTI terdiri dari:

- API process,
- worker process,
- PostgreSQL,
- object storage untuk raw source,
- message broker untuk job/retry,
- dashboard web.

## 3. Functional requirements

### 3.1 Ingestion

| ID      | Requirement                                                                                                              |
| ------- | ------------------------------------------------------------------------------------------------------------------------ |
| ING-001 | Sistem harus menerima expected payment via REST API dengan `Idempotency-Key`.                                            |
| ING-002 | Sistem harus menerima expected payment via CSV.                                                                          |
| ING-003 | Sistem harus menerima laporan transaksi/settlement provider via CSV/XLSX.                                                |
| ING-004 | Sistem harus menerima bank statement via CSV/XLSX.                                                                       |
| ING-005 | Sistem harus menerima webhook provider dan memverifikasi signature/token.                                                |
| ING-006 | Sistem harus menyimpan raw file/payload immutable beserta checksum, sumber, dan waktu terima.                            |
| ING-007 | Sistem harus mendeteksi duplikat file (checksum), baris (row hash), event (event ID), dan request API (idempotency key). |
| ING-008 | Sistem harus menerima baris valid dan mengarantina baris invalid (partial acceptance).                                   |
| ING-009 | Sistem harus menampilkan status import dan error per baris.                                                              |
| ING-010 | Sistem harus melakukan retry dengan backoff terkontrol untuk pemrosesan yang gagal.                                      |
| ING-011 | Sistem harus mendukung sinkronisasi simulasi ke provider.                                                                |
| ING-012 | Sistem harus memvalidasi ukuran, encoding, header, dan format file.                                                      |

### 3.2 Identitas dan lifecycle

| ID      | Requirement                                                                                           |
| ------- | ----------------------------------------------------------------------------------------------------- |
| IDN-001 | Sistem harus memberi ID internal unik (UUIDv7/ULID) untuk setiap objek.                               |
| IDN-002 | Sistem harus menegakkan keunikan external ID per provider account.                                    |
| IDN-003 | Sistem harus membuat Expected Payment dari API/CSV.                                                   |
| IDN-004 | Sistem harus membuat Payment Attempt dan menautkan retry (`retry_of_attempt_id`).                     |
| IDN-005 | Sistem harus menormalisasi Provider Transaction dengan status mentah + sumbu status.                  |
| IDN-006 | Sistem harus menormalisasi Modification (capture/refund/cancel/reversal) dengan ID provider sendiri.  |
| IDN-007 | Sistem harus menyimpan Provider Event dan melakukan dedup berdasarkan event ID/fallback.              |
| IDN-008 | Sistem harus menautkan Expected Payment dan Provider Transaction lewat Allocation.                    |
| IDN-009 | Sistem harus menyimpan status authorization, capture, settlement, dan reconciliation secara terpisah. |
| IDN-010 | Sistem harus menyimpan event lama tanpa menimpa state baru; konflik masuk quarantine.                 |

### 3.3 Matching

| ID      | Requirement                                                                                                                            |
| ------- | -------------------------------------------------------------------------------------------------------------------------------------- |
| MAT-001 | Sistem harus melakukan deterministic match berdasarkan referensi, provider account, nominal, dan currency.                             |
| MAT-002 | Sistem harus mendukung group matching one-to-many/many-to-one.                                                                         |
| MAT-003 | Sistem harus menghasilkan kandidat match untuk review manual dan menyimpannya di `candidate_matches`; kandidat tidak auto-match di v1. |
| MAT-004 | Sistem harus menerapkan tolerance yang dapat dikonfigurasi.                                                                            |
| MAT-005 | Sistem harus menolak allocation yang melebihi nominal transaksi/tagihan.                                                               |
| MAT-006 | Sistem harus mengevaluasi rule berdasarkan prioritas dan menyimpan versi rule.                                                         |
| MAT-007 | Sistem harus menyimpan evidence hasil matching (field, selisih, skor, rule) untuk payment, bank, dan payout.                           |
| MAT-008 | Sistem harus mendukung manual match dengan alasan dan approval jika diperlukan.                                                        |
| MAT-009 | Setiap run matching harus punya ID, periode, input snapshot, rule set version (`run_rule_versions` + `rule_set_hash`), dan hasil.      |
| MAT-010 | Sistem harus menolak match lintas organisasi.                                                                                          |

### 3.4 Settlement, fee, dan reserve

| ID      | Requirement                                                                                                           |
| ------- | --------------------------------------------------------------------------------------------------------------------- |
| SET-001 | Sistem harus menghitung net settlement dari payment, refund, chargeback, fee, tax, rounding, dan adjustment.          |
| SET-002 | Sistem harus menyimpan fee schedule per provider account dengan versi dan masa berlaku.                               |
| SET-003 | Sistem harus menghitung VAT (dari fee) dan PPh (dari basis konfigurasi) sebagai entry terpisah; base scenario PPh 0%. |
| SET-004 | Sistem harus mendukung fee timing `at_settlement` dan `at_payout`.                                                    |
| SET-005 | Sistem harus membandingkan fee aktual dengan fee schedule dan membuat exception jika di luar toleransi.               |
| SET-006 | Sistem harus menyimpan reserve policy per provider account.                                                           |
| SET-007 | Sistem harus mencatat reserve hold/release/application/adjustment sebagai ledger terpisah.                            |
| SET-008 | Sistem harus menghitung release berdasarkan `release_eligible_at`.                                                    |
| SET-009 | Sistem harus menutup chargeback/refund dari reserve jika policy mengizinkan.                                          |
| SET-010 | Sistem harus merekonsiliasi saldo reserve dengan laporan provider dan membuat exception jika mismatch.                |

### 3.5 Payout

| ID      | Requirement                                                                                                             |
| ------- | ----------------------------------------------------------------------------------------------------------------------- |
| PAY-001 | Sistem harus membuat Payout dari laporan/API provider.                                                                  |
| PAY-002 | Sistem harus mengalokasikan payout ke transaksi/batch dengan amount.                                                    |
| PAY-003 | Sistem harus menandai payout yang belum teralokasi sebagai `allocation_status = unallocated`/suspense.                  |
| PAY-004 | Sistem harus mencatat payout return/reversal tanpa menghapus payout asal.                                               |
| PAY-005 | Sistem harus mendukung negative payable via `carry_forward_minor` atau reserve draw.                                    |
| PAY-006 | Sistem harus menyimpan status payout: expected/initiated/paid_out/awaiting_bank_credit/bank_credited/returned/mismatch. |
| PAY-007 | Sistem harus menautkan payout ke bank credit.                                                                           |
| PAY-008 | Sistem harus mencegah alokasi payout melebihi nominal payout.                                                           |

### 3.6 Bank reconciliation

| ID      | Requirement                                                                                                                                    |
| ------- | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| BNK-001 | Sistem harus menyimpan bank statement entry dengan tanggal, nominal, arah, referensi, dan saldo (jika ada).                                    |
| BNK-002 | Sistem harus mencocokkan payout dan bank entry (`bank_credit`) secara exact.                                                                   |
| BNK-003 | Sistem harus mendukung many-to-many antara payout dan bank entry.                                                                              |
| BNK-004 | Sistem harus mencatat bank fee sebagai entry bank-side.                                                                                        |
| BNK-005 | Sistem harus menyimpan `value_date` dan `booking_date`; `effective_date` = `value_date`, fallback `booking_date`; v1 memakai `effective_date`. |
| BNK-006 | Sistem harus membuat exception jika bank credit tidak ditemukan setelah window.                                                                |
| BNK-007 | Sistem harus menangani payout return/reversal.                                                                                                 |
| BNK-008 | Sistem harus melakukan sanity check saldo statement jika tersedia.                                                                             |

### 3.7 Exception

| ID      | Requirement                                                                                                 |
| ------- | ----------------------------------------------------------------------------------------------------------- |
| EXC-001 | Sistem harus membuat exception dengan reason code, severity, layer, dan entity reference.                   |
| EXC-002 | Sistem harus menghitung severity berdasarkan tipe, nominal, dan umur.                                       |
| EXC-003 | Sistem harus mendukung assignment ke PIC.                                                                   |
| EXC-004 | Sistem harus mendukung lifecycle open/assigned/in_review/pending_approval/resolved/closed/reopened.         |
| EXC-005 | Sistem harus mendukung resolution types yang didefinisikan.                                                 |
| EXC-006 | Sistem harus menegakkan approval matrix untuk exception, manual match di atas threshold, dan period reopen. |
| EXC-007 | Sistem harus menolak closure tanpa evidence/approval yang diperlukan.                                       |
| EXC-008 | Sistem harus mendukung reopen dengan approval dan history.                                                  |
| EXC-009 | Sistem harus menghitung aging dan SLA.                                                                      |
| EXC-010 | Setiap perubahan exception harus tercatat di audit.                                                         |

### 3.8 Period dan rerun

| ID      | Requirement                                                                                                    |
| ------- | -------------------------------------------------------------------------------------------------------------- |
| PER-001 | Sistem harus mendukung periode harian dan reporting bulanan.                                                   |
| PER-002 | Sistem harus menutup periode hanya jika syarat terpenuhi.                                                      |
| PER-003 | Sistem harus mendukung request reopen (`pending_reopen`) dan approve/reject; efek hanya setelah approval.      |
| PER-004 | Sistem harus mencatat late data sebagai prior-period adjustment atau reopen.                                   |
| PER-005 | Sistem harus mendukung rerun versioned.                                                                        |
| PER-006 | Sistem harus menyimpan input snapshot dan rule version per run.                                                |
| PER-007 | Perubahan rule tidak boleh mengubah hasil historis.                                                            |
| PER-008 | Sistem harus mencegah periode tumpang tindih, termasuk overlap parsial (exclusion constraint/app transaction). |

### 3.9 Audit dan reporting

| ID      | Requirement                                                                                      |
| ------- | ------------------------------------------------------------------------------------------------ |
| AUD-001 | Sistem harus mencatat audit event untuk perubahan penting.                                       |
| AUD-002 | Audit event tidak boleh dihapus/diubah user biasa.                                               |
| AUD-003 | Audit harus bisa difilter berdasarkan actor/action/entity/time.                                  |
| AUD-004 | Audit harus menyimpan before/after, reason, dan reference.                                       |
| AUD-005 | Audit harus menyimpan `actor_type` + `actor_id` + timestamp; system actor boleh `actor_id` null. |
| RPT-001 | Dashboard harus menampilkan expected/matched/pending/exception/bank awaiting.                    |
| RPT-002 | Sistem harus menyediakan laporan match rate, exception aging, settlement variance, bank status.  |
| RPT-003 | Sistem harus bisa mengekspor laporan dasar (CSV).                                                |
| RPT-004 | Laporan harus bisa difilter per periode/provider/layer.                                          |
| RPT-005 | Angka dashboard harus konsisten dengan data run terakhir.                                        |

### 3.10 Security dan tenancy

| ID      | Requirement                                                                              |
| ------- | ---------------------------------------------------------------------------------------- |
| SEC-001 | Sistem harus menyediakan autentikasi; login multi-org memakai `organization_slug`.       |
| SEC-002 | Sistem harus menegakkan RBAC.                                                            |
| SEC-003 | Semua query tenant-owned harus dibatasi `organization_id`.                               |
| SEC-004 | Data sensitif harus dienkripsi in transit; at rest mengikuti kemampuan database/storage. |
| SEC-005 | Secret tidak boleh disimpan di repo.                                                     |
| SEC-006 | Input harus divalidasi dan disanitasi.                                                   |
| SEC-007 | Endpoint publik harus memiliki rate limit.                                               |
| SEC-008 | PII pada raw payload harus diredaksi sesuai policy.                                      |

## 4. External interfaces

| ID      | Interface              | Format                     |
| ------- | ---------------------- | -------------------------- |
| INT-001 | REST API               | JSON, HTTPS, auth token    |
| INT-002 | File import            | CSV/XLSX, multipart upload |
| INT-003 | Webhook                | JSON, signature header     |
| INT-004 | Bank statement         | CSV/XLSX                   |
| INT-005 | Provider sync simulasi | HTTP JSON                  |
| INT-006 | Object storage         | S3-compatible              |
| INT-007 | Message broker         | AMQP                       |
| INT-008 | Database               | PostgreSQL wire protocol   |

## 5. Data requirements

### 5.1 Entitas utama

- organization, user, role
- provider_account, bank_account
- expected_payment, payment_attempt
- provider_transaction, modification, provider_event
- allocation, match_group (evidence JSONB), candidate_match
- financial_entry
- reserve_movement, reserve_policy
- settlement_batch, payout, payout_allocation
- bank_statement, bank_statement_entry, bank_entry
- exception_case, exception_action, approval
- reconciliation_run, run_rule_version, period
- fee_schedule
- audit_event
- raw_source, import_batch, import_row_error
- idempotency_key
- outbox_event

### 5.2 Aturan data

- Nominal: `BIGINT` rupiah.
- Currency: `CHAR(3)` ISO 4217.
- Waktu: `TIMESTAMPTZ` UTC + tanggal efektif lokal (`effective_date`) GMT+7.
- Raw payload: `JSONB`/object storage.
- Audit: append-only.
- External ID unik per provider account.
- Allocation tidak boleh melebihi nominal.
- Reserve balance dihitung dari movement.
- Soft delete tidak dipakai untuk financial record; gunakan status/reversal.

### 5.3 Constraint penting

- `UNIQUE(provider_account_id, provider_transaction_id)`
- `UNIQUE(provider_account_id, provider_modification_id)`
- `UNIQUE(provider_account_id, dedup_key)` untuk provider event
- `UNIQUE(provider_account_id, provider_event_id)` jika tidak null
- `UNIQUE(organization_id, idempotency_key)`
- `UNIQUE(slug)` pada organizations
- `UNIQUE(run_id, rule_id)`
- `UNIQUE(bank_entry_id, payout_id)`
- `UNIQUE(payment_attempt_id)` jika tidak null
- `UNIQUE(expected_payment_id, provider_transaction_id)` untuk allocation
- `CHECK(amount_minor > 0)`

Invariant agregat — total allocation ≤ nominal transaksi/tagihan, payout allocation ≤ payout, reserve balance ≥ `allowed_negative_minor` — **tidak bisa** dijaga row-level CHECK. Jaga di transaksi aplikasi dengan `SELECT ... FOR UPDATE`, atau trigger/deferred constraint. `allowed_negative_minor` didefinisikan di `reserve_policies`.

## 6. State machines

### 6.0 Kamus status kanonik

| Objek                      | Nilai                                                                                                |
| -------------------------- | ---------------------------------------------------------------------------------------------------- |
| Expected Payment lifecycle | `open`, `partially_paid`, `paid`, `overpaid`, `void`                                                 |
| Reconciliation             | `unmatched`, `partially_matched`, `matched`, `exception`                                             |
| Payment Attempt            | `initiated`, `pending`, `succeeded`, `failed`, `canceled`, `expired`                                 |
| Authorization              | `not_required`, `pending`, `authorized`, `partially_authorized`, `failed`, `canceled`, `expired`     |
| Capture                    | `not_captured`, `pending`, `partially_captured`, `captured`, `failed`, `reversed`                    |
| Settlement                 | `not_settled`, `pending`, `settled`, `reversed`                                                      |
| Modification               | `pending`, `succeeded`, `failed`, `reversed`                                                         |
| Payout                     | `expected`, `initiated`, `paid_out`, `awaiting_bank_credit`, `bank_credited`, `returned`, `mismatch` |
| Payout allocation          | `unallocated`, `partially_allocated`, `allocated`                                                    |
| Allocation                 | `pending_approval`, `active`, `rejected`, `reversed`                                                 |
| Match group                | `pending_approval`, `matched`, `partially_matched`, `exception`, `rejected`                          |
| Candidate match            | `open`, `accepted`, `rejected`, `expired`                                                            |
| Approval                   | `pending`, `approved`, `rejected`                                                                    |
| Exception                  | `open`, `assigned`, `in_review`, `pending_approval`, `resolved`, `closed`, `reopened`                |
| Period                     | `open`, `closing`, `closed`, `pending_reopen`, `reopened`                                            |
| Run                        | `queued`, `running`, `completed`, `failed`                                                           |

Gunakan kamus ini di API, database, worker, dan test. Jangan memakai ejaan alternatif seperti `cancelled` atau `paid out`.

### 6.1 Payment attempt/transaction

```
authorization: not_required | pending | authorized | partially_authorized | failed | canceled | expired
capture:       not_captured | pending | partially_captured | captured | failed | reversed
settlement:    not_settled | pending | settled | reversed
```

### 6.2 Modification

```
pending → succeeded
        → failed
        → reversed
```

### 6.3 Payout

```
expected → initiated → paid_out → awaiting_bank_credit → bank_credited
                              ↘ returned
                              ↘ mismatch
```

### 6.4 Exception

```
open → assigned → in_review → pending_approval → resolved → closed
                                                         ↘ reopened → in_review
```

### 6.5 Period

```
open → closing → closed → pending_reopen → reopened → open
```

## 7. Concurrency dan konsistensi

1. Allocation memakai database transaction + row lock.
2. Unique constraint mencegah double ingestion.
3. Worker harus idempotent.
4. Retry tidak boleh menggandakan financial entry.
5. Transactional outbox untuk event internal.
6. Dead-letter queue untuk job gagal permanen.
7. Rerun tidak boleh menimpa run lama.
8. Close period harus idempotent.
9. Reserve balance dihitung dalam transaction.
10. Conflict antar-event masuk quarantine.

## 8. Performance

| ID      | Target                                              |
| ------- | --------------------------------------------------- |
| NFR-001 | Rekonsiliasi 100k financial record ≤ 5 menit di dev |
| NFR-002 | API read p95 ≤ 300 ms                               |
| NFR-003 | Ingestion 10k baris ≤ 1 menit                       |
| NFR-004 | Dashboard load ≤ 2 detik untuk dataset demo         |
| NFR-005 | Worker retry dengan backoff, tanpa busy loop        |

Angka adalah target portofolio, bukan SLA produksi.

## 9. Observability

- Structured log (JSON) dengan `request_id`, `run_id`, `import_id`, `event_id`.
- Metric: request count/latency, ingestion rows/errors, run duration, exception count, worker retry, DLQ.
- Trace: API → worker → DB/queue.
- Health endpoint: liveness/readiness.
- Admin bisa melihat status worker/queue.

## 10. Error handling

| Kondisi              | Perilaku                                    |
| -------------------- | ------------------------------------------- |
| Validasi input gagal | 400 dengan field errors                     |
| Auth gagal           | 401                                         |
| Akses ditolak        | 403                                         |
| Resource tidak ada   | 404                                         |
| Konflik idempotency  | 409                                         |
| Rate limit           | 429                                         |
| Error internal       | 500 + request_id, tanpa stack trace ke user |
| Webhook invalid      | 401/400, dicatat                            |
| File invalid         | import `failed`, error jelas                |
| Worker gagal         | retry + DLQ                                 |
| Event konflik        | quarantine                                  |

## 11. Retention

- Raw file/payload: 1 tahun (contoh).
- Normalized financial records: selama demo/portofolio.
- Audit: minimal 1 tahun, append-only.
- PII: redaksi; data sintetis tanpa PII.
- Backup: demo harian (opsional).

## 12. Traceability

| BR     | PRD Fitur         | SRS                            |
| ------ | ----------------- | ------------------------------ |
| BR-001 | F-012..F-014      | MAT-001..010, IDN-003..008     |
| BR-002 | F-015..F-018      | SET-001..010, PAY-001..008     |
| BR-003 | F-019             | BNK-001..008                   |
| BR-004 | F-004..F-009      | ING-001..012                   |
| BR-005 | F-039             | ING-006, AUD-001..005          |
| BR-006 | F-011             | ING-007, IDN-007               |
| BR-007 | F-020/F-021       | EXC-001..010                   |
| BR-008 | F-022/F-023       | EXC-003..008                   |
| BR-009 | F-024/F-025       | EXC-006, AUD-001..005          |
| BR-010 | F-026/F-027       | PER-001..008                   |
| BR-011 | F-028/F-029       | RPT-001..005                   |
| BR-012 | F-040             | SEC-003                        |
| BR-013 | F-003             | IDN-001..010                   |
| BR-014 | F-013/F-017/F-018 | MAT-005, SET-007..010, PAY-008 |
| BR-015 | F-001/F-002/F-025 | SEC-001..008, AUD-001..005     |
| BR-016 | -                 | NFR-001..005, AC-072           |
| BR-017 | -                 | Architecture/Runbook, AC-073   |
| BR-018 | F-038             | Observability, AC-074          |
| BR-019 | -                 | SEC-008, AC-075                |
| BR-020 | -                 | Dokumentasi, AC-076            |

## 13. Acceptance

Skenario lengkap ada di `15-acceptance.md`. SRS dianggap terpenuhi jika:

- semua requirement P0 punya test,
- invariant finansial terbukti,
- cross-org ditolak,
- close/reopen/rerun berperilaku benar,
- dashboard konsisten.

Traceability BR → acceptance ada di `15-acceptance.md` §12. Requirement P0 yang tidak punya AC eksplisit (mis. validasi input, rate limit) diuji di security test `14-test-strategy.md`.

## 14. Asumsi

- PostgreSQL mendukung `JSONB`, `TIMESTAMPTZ`, dan transaksi.
- Object storage S3-compatible tersedia.
- Message broker AMQP tersedia.
- Dataset sintetis cukup untuk demo.
- Tidak ada kebutuhan HA produksi di v1.
