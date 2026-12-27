# Data Model — FORSETTI v1

> Status: draft
> Depends on: Domain A–E, architecture
> Feeds: API, implementation, migrations

## 1. Konvensi

| Hal        | Aturan                                                             |
| ---------- | ------------------------------------------------------------------ |
| ID         | UUIDv7/ULID                                                        |
| Nominal    | `BIGINT` rupiah (minor unit exponent 0)                            |
| Currency   | `CHAR(3)` ISO 4217                                                 |
| Waktu      | `TIMESTAMPTZ` UTC + tanggal efektif lokal (`effective_date`) GMT+7 |
| JSON       | `JSONB` untuk payload/evidence/config                              |
| Nama tabel | snake_case, plural                                                 |
| Nama kolom | snake_case                                                         |
| Delete     | Tidak soft delete untuk financial record; gunakan status/reversal  |
| Tenant     | `organization_id` di semua tabel tenant-owned                      |

Catatan tenant: `fee_schedules`, `reserve_policies`, `expected_windows`, dan tabel child seperti `bank_statement_entries`, `bank_matches`, `payout_allocations`, `settlement_lines`, `exception_actions`, `approvals`, `run_inputs`, `import_row_errors` juga membawa `organization_id`. Repository wajib memfilter; RLS opsional.

## 2. ERD ringkas

```mermaid
erDiagram
    ORGANIZATIONS ||--o{ PROVIDER_ACCOUNTS : has
    ORGANIZATIONS ||--o{ BANK_ACCOUNTS : has
    ORGANIZATIONS ||--o{ EXPECTED_PAYMENTS : has
    ORGANIZATIONS ||--o{ EXCEPTION_CASES : has
    ORGANIZATIONS ||--o{ PERIODS : has

    PROVIDER_ACCOUNTS ||--o{ PROVIDER_TRANSACTIONS : reports
    PROVIDER_ACCOUNTS ||--o{ PROVIDER_EVENTS : sends
    PROVIDER_ACCOUNTS ||--o{ FEE_SCHEDULES : has
    PROVIDER_ACCOUNTS ||--o{ RESERVE_POLICIES : has
    PROVIDER_ACCOUNTS ||--o{ PAYOUTS : pays

    EXPECTED_PAYMENTS ||--o{ PAYMENT_ATTEMPTS : has
    EXPECTED_PAYMENTS ||--o{ ALLOCATIONS : receives

    PAYMENT_ATTEMPTS ||--o| PROVIDER_TRANSACTIONS : executes
    PROVIDER_TRANSACTIONS ||--o{ PROVIDER_EVENTS : produces
    PROVIDER_TRANSACTIONS ||--o{ MODIFICATIONS : changes
    PROVIDER_TRANSACTIONS ||--o{ ALLOCATIONS : allocated
    PROVIDER_TRANSACTIONS ||--o{ FINANCIAL_ENTRIES : creates

    FINANCIAL_ENTRIES ||--o{ RESERVE_MOVEMENTS : affects
    FINANCIAL_ENTRIES ||--o{ SETTLEMENT_LINES : groups
    SETTLEMENT_BATCHES ||--o{ SETTLEMENT_LINES : contains

    PAYOUTS ||--o{ PAYOUT_ALLOCATIONS : allocates
    PAYOUTS ||--o{ BANK_MATCHES : matched
    BANK_STATEMENTS ||--o{ BANK_STATEMENT_ENTRIES : contains
    BANK_ACCOUNTS ||--o{ BANK_ENTRIES : has
    BANK_STATEMENT_ENTRIES ||--o{ BANK_ENTRIES : posts
    BANK_ENTRIES ||--o{ BANK_MATCHES : matched

    RECONCILIATION_RUNS ||--o{ MATCH_GROUPS : produces
    RECONCILIATION_RUNS ||--o{ CANDIDATE_MATCHES : produces
    MATCH_GROUPS ||--o{ ALLOCATIONS : contains
    RECONCILIATION_RUNS ||--o{ EXCEPTION_CASES : creates
    PERIODS ||--o{ RECONCILIATION_RUNS : has
```

## 3. Tabel identity dan tenancy

### organizations

| Kolom      | Tipe        | Catatan                         |
| ---------- | ----------- | ------------------------------- |
| id         | UUID        | PK                              |
| name       | TEXT        |                                 |
| slug       | TEXT        | unique; dipakai login multi-org |
| status     | TEXT        | active/suspended                |
| created_at | TIMESTAMPTZ |                                 |

Unique: `slug`.

### users

| Kolom           | Tipe        | Catatan         |
| --------------- | ----------- | --------------- |
| id              | UUID        | PK              |
| organization_id | UUID        | FK              |
| email           | CITEXT      | unique per org  |
| password_hash   | TEXT        |                 |
| name            | TEXT        |                 |
| status          | TEXT        | active/disabled |
| created_at      | TIMESTAMPTZ |                 |

### roles / user_roles

- `roles`: id, name (analyst/supervisor/admin).
- `user_roles`: user_id, role_id.

### api_keys

| Kolom           | Tipe        | Catatan                  |
| --------------- | ----------- | ------------------------ |
| id              | UUID        | PK                       |
| organization_id | UUID        | FK                       |
| name            | TEXT        |                          |
| key_hash        | TEXT        | unique; hash SHA-256     |
| role            | TEXT        | analyst/supervisor/admin |
| status          | TEXT        | active/revoked           |
| created_at      | TIMESTAMPTZ |                          |
| revoked_at      | TIMESTAMPTZ | nullable                 |

API key mewarisi permission role-nya. Plaintext key hanya dikembalikan sekali saat create; database menyimpan hash. Aksi API key tercatat di audit sebagai `actor_type = system` dengan `actor_id = api_keys.id`.

### sessions

| Kolom           | Tipe        | Catatan                         |
| --------------- | ----------- | ------------------------------- |
| id              | UUID        | PK                              |
| organization_id | UUID        | FK; tenant scope                |
| user_id         | UUID        | FK                              |
| token_hash      | TEXT        | unique; hash token, bukan token |
| created_at      | TIMESTAMPTZ |                                 |
| expires_at      | TIMESTAMPTZ |                                 |
| revoked_at      | TIMESTAMPTZ | nullable; logout/revocation     |

Session aktif adalah `revoked_at IS NULL AND expires_at > now()`. Cookie berisi token asli; database hanya menyimpan hash.

## 4. Tabel konfigurasi

### provider_accounts

| Kolom                | Tipe  | Catatan          |
| -------------------- | ----- | ---------------- |
| id                   | UUID  | PK               |
| organization_id      | UUID  | FK               |
| provider_code        | TEXT  | alpha/beta       |
| name                 | TEXT  |                  |
| external_account_ref | TEXT  |                  |
| config               | JSONB | format, endpoint |
| status               | TEXT  | active/inactive  |

Unique: `(organization_id, provider_code, external_account_ref)`.

### bank_accounts

| Kolom                 | Tipe    | Catatan         |
| --------------------- | ------- | --------------- |
| id                    | UUID    | PK              |
| organization_id       | UUID    | FK              |
| bank_name             | TEXT    |                 |
| account_number_masked | TEXT    |                 |
| currency              | CHAR(3) |                 |
| status                | TEXT    | active/inactive |

Unique: `(organization_id, bank_name, account_number_masked)`.

### fee_schedules

| Kolom               | Tipe         | Catatan             |
| ------------------- | ------------ | ------------------- |
| id                  | UUID         | PK                  |
| organization_id     | UUID         | FK                  |
| provider_account_id | UUID         | FK                  |
| version             | INT          |                     |
| percentage          | NUMERIC(7,4) | contoh 0.0250       |
| fixed_fee_minor     | BIGINT       |                     |
| vat_rate            | NUMERIC(7,4) | contoh 0.11         |
| withholding_rate    | NUMERIC(7,4) | contoh 0.00 di base |
| withholding_basis   | TEXT         | gross/fee           |
| fee_timing          | TEXT         | at_settlement/at_payout |
| fee_tolerance_minor | BIGINT       | toleransi fee discrepancy |
| effective_from      | DATE         |                     |
| effective_to        | DATE         | nullable            |
| status              | TEXT         | active/inactive     |
| created_at          | TIMESTAMPTZ  |                     |

Unique: `(provider_account_id, version)`. Rentang `effective_from`/`effective_to` untuk versi active tidak boleh overlap. Versi baru otomatis menutup `effective_to` versi lama yang open-ended.

### reserve_policies

| Kolom                   | Tipe         | Catatan                          |
| ----------------------- | ------------ | -------------------------------- |
| id                      | UUID         | PK                               |
| organization_id         | UUID         | FK                               |
| provider_account_id     | UUID         | FK                               |
| version                 | INT          |                                  |
| basis                   | TEXT         | gross/net                        |
| rate                    | NUMERIC(7,4) |                                  |
| release_delay_days      | INT          |                                  |
| release_frequency       | TEXT         | daily/weekly/monthly             |
| minimum_balance_minor   | BIGINT       |                                  |
| allowed_negative_minor  | BIGINT       | batas saldo minus yang diizinkan |
| early_release_on_refund | BOOLEAN      |                                  |
| effective_from          | DATE         |                                  |
| status                  | TEXT         | active/inactive                  |
| created_at              | TIMESTAMPTZ  |                                  |

Partial unique: satu policy `active` per `provider_account_id`. Versi baru menonaktifkan versi lama. `effective_from` versi baru harus hari ini (GMT+7) karena tidak ada `effective_to`.

Catatan implementasi Sprint 8: lookup policy untuk hold memakai versi dengan
`effective_from` terbaru yang `<= effective_date` event, bukan hanya baris yang
saat ini `active`. Dengan begitu transaksi lama tetap memakai policy yang
berlaku saat itu dan policy baru tidak retroaktif.

### expected_windows

| Kolom               | Tipe | Catatan         |
| ------------------- | ---- | --------------- |
| id                  | UUID | PK              |
| organization_id     | UUID | FK              |
| provider_account_id | UUID | FK              |
| payment_method      | TEXT | qris/va/card    |
| version             | INT  |                 |
| window_days         | INT  |                 |
| effective_from      | DATE |                 |
| effective_to        | DATE | nullable        |
| status              | TEXT | active/inactive |
| created_at          | TIMESTAMPTZ |                       |

Unique: `(provider_account_id, payment_method, version)`.
Partial unique: satu window `active` per `(provider_account_id, payment_method)`. Versi baru menonaktifkan versi lama dan menutup `effective_to`-nya. `effective_from` versi baru harus hari ini (GMT+7).

### matching_rules

| Kolom           | Tipe   | Catatan                 |
| --------------- | ------ | ----------------------- |
| id              | UUID   | PK                      |
| organization_id | UUID   | FK                      |
| layer           | TEXT   | payment/settlement/bank |
| name            | TEXT   |                         |
| priority        | INT    |                         |
| version         | INT    |                         |
| conditions      | JSONB  | field/operator/value    |
| match_type      | TEXT   | exact/group/candidate   |
| tolerance_minor | BIGINT |                         |
| status          | TEXT   | active/inactive         |
| created_at      | TIMESTAMPTZ |                    |

Unique: `(organization_id, layer, name, version)`. Partial unique: satu rule `active` per `(organization_id, layer, priority)`. Versi baru menonaktifkan versi lama dengan nama yang sama; perubahan conditions/priority/tolerance tidak retroaktif dan harus lewat versi baru.

## 5. Tabel pembayaran

### expected_payments

| Kolom                    | Tipe        | Catatan                                       |
| ------------------------ | ----------- | --------------------------------------------- |
| id                       | UUID        | PK                                            |
| organization_id          | UUID        | FK                                            |
| provider_account_id      | UUID        | FK                                            |
| merchant_order_ref       | TEXT        | nullable                                      |
| merchant_invoice_ref     | TEXT        | nullable                                      |
| merchant_expected_ref    | TEXT        | nullable                                      |
| expected_amount_minor    | BIGINT      |                                               |
| currency                 | CHAR(3)     |                                               |
| status                   | TEXT        | open/partially_paid/paid/overpaid/void        |
| reconciliation_status    | TEXT        | unmatched/partially_matched/matched/exception |
| amount_allocated_minor   | BIGINT      | cached                                        |
| amount_unallocated_minor | BIGINT      | cached                                        |
| due_at                   | TIMESTAMPTZ |                                               |
| version                  | INT         | optimistic lock                               |
| created_at               | TIMESTAMPTZ |                                               |

Unique: `(organization_id, merchant_expected_ref)` jika tidak null.

### payment_attempts

| Kolom                  | Tipe        | Catatan                                             |
| ---------------------- | ----------- | --------------------------------------------------- |
| id                     | UUID        | PK                                                  |
| organization_id        | UUID        | FK                                                  |
| expected_payment_id    | UUID        | FK                                                  |
| attempt_ref            | TEXT        | unik per org                                        |
| provider_intent_ref    | TEXT        | pi*/pr*/psp\_                                       |
| payment_method         | TEXT        |                                                     |
| requested_amount_minor | BIGINT      |                                                     |
| currency               | CHAR(3)     |                                                     |
| status                 | TEXT        | initiated/pending/succeeded/failed/canceled/expired |
| retry_of_attempt_id    | UUID        | nullable                                            |
| created_at             | TIMESTAMPTZ |                                                     |
| completed_at           | TIMESTAMPTZ | nullable                                            |

Unique: `(organization_id, attempt_ref)`.

### provider_transactions

| Kolom                          | Tipe        | Catatan                                        |
| ------------------------------ | ----------- | ---------------------------------------------- |
| id                             | UUID        | PK                                             |
| organization_id                | UUID        | FK                                             |
| provider_account_id            | UUID        | FK                                             |
| payment_attempt_id             | UUID        | nullable                                       |
| provider_transaction_id        | TEXT        |                                                |
| type                           | TEXT        | payment (refund/chargeback lewat Modification) |
| amount_minor                   | BIGINT      |                                                |
| currency                       | CHAR(3)     |                                                |
| status_raw                     | TEXT        |                                                |
| authorization_status           | TEXT        |                                                |
| capture_status                 | TEXT        |                                                |
| settlement_status              | TEXT        |                                                |
| reconciliation_status          | TEXT        | unmatched/partially_matched/matched/exception  |
| occurred_at                    | TIMESTAMPTZ |                                                |
| settled_at                     | TIMESTAMPTZ | nullable                                       |
| parent_provider_transaction_id | TEXT        | nullable                                       |
| raw_source_id                  | UUID        | FK                                             |
| version                        | INT         |                                                |

Unique: `(provider_account_id, provider_transaction_id)`.
Unique: `(payment_attempt_id)` jika tidak null (v1: satu attempt = satu transaksi).

### modifications

| Kolom                    | Tipe        | Catatan                                   |
| ------------------------ | ----------- | ----------------------------------------- |
| id                       | UUID        | PK                                        |
| organization_id          | UUID        | FK                                        |
| provider_account_id      | UUID        | FK                                        |
| provider_transaction_id  | UUID        | FK                                        |
| provider_modification_id | TEXT        |                                           |
| type                     | TEXT        | capture/refund/cancel/reversal/chargeback |
| amount_minor             | BIGINT      |                                           |
| currency                 | CHAR(3)     |                                           |
| status                   | TEXT        | pending/succeeded/failed/reversed         |
| occurred_at              | TIMESTAMPTZ |                                           |
| original_reference       | TEXT        |                                           |
| raw_source_id            | UUID        | FK                                        |

Unique: `(provider_account_id, provider_modification_id)`.

### provider_events

| Kolom                   | Tipe        | Catatan                                         |
| ----------------------- | ----------- | ----------------------------------------------- |
| id                      | UUID        | PK                                              |
| organization_id         | UUID        | FK                                              |
| provider_account_id     | UUID        | FK                                              |
| provider_event_id       | TEXT        | nullable jika provider tidak memberi event ID   |
| event_type              | TEXT        |                                                 |
| provider_transaction_id | UUID        | nullable                                        |
| payload                 | JSONB       |                                                 |
| signature_valid         | BOOLEAN     |                                                 |
| occurred_at             | TIMESTAMPTZ |                                                 |
| received_at             | TIMESTAMPTZ |                                                 |
| processed_at            | TIMESTAMPTZ | nullable                                        |
| processing_status       | TEXT        | received/processed/duplicate/failed/quarantined |
| delivery_count          | INT         | default 1                                       |
| dedup_key               | TEXT        | event ID atau hash deterministik                |

Unique: `(provider_account_id, dedup_key)`.
Unique: `(provider_account_id, provider_event_id)` jika tidak null.
Catatan: `dedup_key` wajib; jika event ID tidak ada, isi dengan hash `(object_id, event_type, occurred_at)` yang dinormalisasi. Payload webhook disimpan di kolom ini sebagai JSONB immutable dan dibatasi 1 MiB; object storage tidak dipakai untuk payload webhook. Lihat [ADR-0015](adr/0015-webhook-signature-dedup.md).

### allocations

| Kolom                   | Tipe        | Catatan                                   |
| ----------------------- | ----------- | ----------------------------------------- |
| id                      | UUID        | PK                                        |
| organization_id         | UUID        | FK                                        |
| expected_payment_id     | UUID        | FK                                        |
| provider_transaction_id | UUID        | FK                                        |
| match_group_id          | UUID        | nullable                                  |
| amount_minor            | BIGINT      |                                           |
| rule_id                 | UUID        | nullable                                  |
| rule_version            | INT         | nullable                                  |
| evidence                | JSONB       |                                           |
| actor_type              | TEXT        | system/user                               |
| actor_id                | UUID        | nullable untuk system                     |
| status                  | TEXT        | pending_approval/active/rejected/reversed |
| created_at              | TIMESTAMPTZ |                                           |

Unique: `(expected_payment_id, provider_transaction_id)`.

### match_groups

| Kolom           | Tipe        | Catatan                                                       |
| --------------- | ----------- | ------------------------------------------------------------- |
| id              | UUID        | PK                                                            |
| organization_id | UUID        | FK                                                            |
| run_id          | UUID        | FK                                                            |
| layer           | TEXT        | payment/settlement/bank                                       |
| status          | TEXT        | pending_approval/matched/partially_matched/exception/rejected |
| rule_version    | INT         |                                                               |
| evidence        | JSONB       | ringkasan evidence                                            |
| created_at      | TIMESTAMPTZ |                                                               |

Catatan: evidence detail disimpan di `allocations.evidence`; tidak ada tabel `match_evidence` terpisah di v1. `match_groups.evidence` menyimpan ringkasan untuk UI/audit.

### candidate_matches

| Kolom                 | Tipe         | Catatan                                                 |
| --------------------- | ------------ | ------------------------------------------------------- |
| id                    | UUID         | PK                                                      |
| organization_id       | UUID         | FK                                                      |
| run_id                | UUID         | FK                                                      |
| layer                 | TEXT         | payment/settlement/bank                                 |
| left_entity_type      | TEXT         | expected_payment/provider_transaction/payout/bank_entry |
| left_entity_id        | UUID         |                                                         |
| right_entity_type     | TEXT         | expected_payment/provider_transaction/payout/bank_entry |
| right_entity_id       | UUID         |                                                         |
| score                 | NUMERIC(5,2) |                                                         |
| evidence              | JSONB        |                                                         |
| rule_id               | UUID         | nullable                                                |
| rule_version          | INT          | nullable                                                |
| result_match_group_id | UUID         | nullable                                                |
| result_allocation_id  | UUID         | nullable                                                |
| status                | TEXT         | open/accepted/rejected/expired                          |
| created_at            | TIMESTAMPTZ  |                                                         |

Catatan: candidate tidak auto-match. Accept menghasilkan manual match yang mengikuti approval jika di atas threshold; reject menutup kandidat.

### financial_entries

| Kolom                   | Tipe        | Catatan                      |
| ----------------------- | ----------- | ---------------------------- |
| id                      | UUID        | PK                           |
| organization_id         | UUID        | FK                           |
| provider_account_id     | UUID        | FK                           |
| provider_transaction_id | UUID        | nullable                     |
| modification_id         | UUID        | nullable                     |
| entry_type              | TEXT        | payment_credit/fee_debit/... |
| direction               | TEXT        | in/out                       |
| amount_minor            | BIGINT      |                              |
| currency                | CHAR(3)     |                              |
| occurred_at             | TIMESTAMPTZ |                              |
| effective_date          | DATE        | GMT+7                        |
| source                  | TEXT        | provider/report/manual       |
| provenance              | JSONB       |                              |
| status                  | TEXT        | active/reversed              |
| created_at              | TIMESTAMPTZ |                              |

Catatan implementasi Sprint 6:

- `reconciliation_runs.period_id` nullable sampai Sprint 10; `expected_total_minor` adalah snapshot nominal expected payment dalam rentang run.
- `run_number`, `input_snapshot_hash`, `run_inputs`, dan rerun belum diisi; scope T11.5.
- `match_groups.run_id` wajib. Setiap cluster expected payment membuat satu group, termasuk match tunggal.
- `allocations.match_group_id` sekarang memiliki FK composite `(organization_id, match_group_id)`.
- `run_rule_versions` menyimpan rule dan versi yang dipakai run; hash set disimpan di `reconciliation_runs.rule_set_hash`.
- `financial_entries.source_key` wajib dan unik per organisasi. Allocation aktif otomatis membuat `payment_credit` dengan source key `allocation:<id>:payment_credit`; entry fee/tax/refund/chargeback/adjustment/rounding dicatat oleh service. `effective_date` memakai GMT+7.
- `tax_debit` untuk VAT dan PPh dibedakan lewat `provenance.kind` (`vat_on_fee`/`withholding_tax`). Keduanya entry terpisah dengan source key deterministik.
- `settlement_lines.direction` ditambahkan agar adjustment dan rounding dapat direkonsiliasi bertanda. Batch net yang selisih 1 minor dari komponen dicatat sebagai rounding adjustment; selisih lebih besar ditolak.
- Index unik `modifications (organization_id, id)` ditambahkan agar financial entry bisa mereferensikan modification dengan FK composite.
- `candidate_matches.run_id` wajib di Sprint 6. Satu pasangan open unik per organisasi. Accept menautkan `result_allocation_id` dan menutup kandidat; reject/expired juga menutup. Kandidat stale tidak bisa di-accept.

Catatan implementasi Sprint 3:

- `provider_transactions.raw_source_id` dan `modifications.raw_source_id` nullable tanpa FK sampai tabel `raw_sources` dibuat di Sprint 4.
- `allocations.match_group_id` nullable tanpa FK sampai `match_groups` dibuat di Sprint 6.
- `allocations.rule_id` mereferensikan `matching_rules` lewat composite FK `(organization_id, rule_id)` agar rule lintas organisasi ditolak; `rule_version` disalin saat alokasi dibuat.
- `provider_events` immutable pada identity dan payload. Trigger database hanya mengizinkan perubahan `delivery_count`, `processing_status`, `processed_at`, dan `processing_error`.
- `provider_transactions.last_event_occurred_at` dipakai untuk menolak event lama yang akan meregresi state. Event konflik ditandai `processing_status = quarantined` beserta `processing_error`.
- Composite FK `(organization_id, id)` mencegah referensi lintas organisasi pada expected payment, attempt, transaction, dan config.

## 6. Tabel reserve dan settlement

### reserve_movements

| Kolom                     | Tipe        | Catatan                                  |
| ------------------------- | ----------- | ---------------------------------------- |
| id                        | UUID        | PK                                       |
| organization_id           | UUID        | FK                                       |
| provider_account_id       | UUID        | FK composite ke provider account         |
| reserve_policy_id         | UUID        | FK composite ke reserve policy           |
| movement_type             | TEXT        | hold/release/application/adjustment      |
| direction                 | TEXT        | in/out, arus kas sisi saldo tersedia     |
| amount_minor              | BIGINT      | selalu positif                           |
| currency                  | CHAR(3)     |                                          |
| effective_date            | DATE        |                                          |
| release_eligible_at       | DATE        | wajib untuk hold, null untuk tipe lain   |
| status                    | TEXT        | pending/settled/reversed                 |
| payout_id                 | UUID        | FK ke payout; nullable sampai payout dibuat |
| financial_entry_id        | UUID        | entry reserve yang dibuat atomik         |
| source_financial_entry_id | UUID        | chargeback/refund sumber application     |
| source_movement_id        | UUID        | hold yang dipakai release/application    |
| source_key                | TEXT        | idempotency key per organisasi           |
| actor_type                | TEXT        | user/system                              |
| actor_id                  | UUID        | nullable untuk system                    |
| evidence                  | JSONB       | konteks tambahan                         |
| created_at                | TIMESTAMPTZ |                                          |

Unique: `(organization_id, id)`, `(organization_id, source_key)`.
Unique parsial: satu release per hold; satu application allocation per
`source_financial_entry_id` + hold (termasuk satu baris unallocated).

Catatan implementasi Sprint 9: `reserve_movements.payout_id` sekarang memiliki
FK composite ke `payouts`. Payout Alpha menautkan hold batch beserta
release/application turunannya agar traceability payout utuh.
Hold wajib punya `release_eligible_at`; release/application/adjustment tidak.
`source_movement_id` tidak boleh menunjuk dirinya sendiri. Saldo reserve
dihitung dari movement non-reversed dengan `effective_date <= as_of`.
Carry-forward negatif tidak membuat baris baru: nilainya adalah
`min(balance_minor, 0)` pada saldo dan tidak boleh dicampur dengan
`settlement_batches.carry_forward_minor`.

### settlement_batches

| Kolom               | Tipe        | Catatan                                 |
| ------------------- | ----------- | --------------------------------------- |
| id                  | UUID        | PK                                      |
| organization_id     | UUID        | FK                                      |
| provider_account_id | UUID        | FK                                      |
| batch_ref           | TEXT        | nullable untuk ledger-centric           |
| period_start        | DATE        |                                         |
| period_end          | DATE        |                                         |
| currency            | CHAR(3)     |                                         |
| gross_minor         | BIGINT      |                                         |
| fee_minor           | BIGINT      |                                         |
| tax_minor           | BIGINT      |                                         |
| net_minor           | BIGINT      |                                         |
| carry_forward_minor | BIGINT      | signed: + menambah payout, - mengurangi |
| status              | TEXT        | open/settled/reversed                   |
| occurred_at         | TIMESTAMPTZ |                                         |

### settlement_lines

| Kolom               | Tipe   | Catatan |
| ------------------- | ------ | ------- |
| id                  | UUID   | PK      |
| organization_id     | UUID   | FK      |
| settlement_batch_id | UUID   | FK      |
| financial_entry_id  | UUID   | FK      |
| amount_minor        | BIGINT |         |
| type                | TEXT   |         |
| direction           | TEXT   | in/out; diperlukan untuk adjustment/rounding |

## 7. Tabel payout dan bank

### payouts

| Kolom                    | Tipe        | Catatan                                                                          |
| ------------------------ | ----------- | -------------------------------------------------------------------------------- |
| id                       | UUID        | PK                                                                               |
| organization_id          | UUID        | FK                                                                               |
| provider_account_id      | UUID        | FK                                                                               |
| bank_account_id          | UUID        | FK                                                                               |
| payout_ref               | TEXT        |                                                                                  |
| amount_minor             | BIGINT      |                                                                                  |
| carry_forward_minor      | BIGINT      | signed: + menambah payout, - mengurangi                                          |
| currency                 | CHAR(3)     |                                                                                  |
| status                   | TEXT        | expected/initiated/paid_out/awaiting_bank_credit/bank_credited/returned/mismatch |
| allocation_status        | TEXT        | unallocated/partially_allocated/allocated                                        |
| paid_at                  | TIMESTAMPTZ | nullable                                                                         |
| allocated_amount_minor   | BIGINT      |                                                                                  |
| unallocated_amount_minor | BIGINT      |                                                                                  |
| raw_source_id            | UUID        | FK                                                                               |
| created_at               | TIMESTAMPTZ |                                                                                  |

Unique: `(provider_account_id, payout_ref)`.

Catatan implementasi Sprint 9: `payouts` juga menyimpan `financial_entry_id`
unik ke `financial_entries` tipe `payout_debit`, dan `settlement_batch_id` unik
untuk payout Alpha. Payout Beta tidak memiliki batch. Setiap payout wajib
memiliki satu bank account tujuan dan satu financial entry payout.

### payout_allocations

Catatan implementasi Sprint 9: alokasi aktif tidak boleh melebihi nominal
payout. Target wajib tepat satu dari `provider_transaction_id` atau
`settlement_batch_id`, harus satu provider account dan currency dengan payout.
Payout Alpha dialokasikan penuh ke batch secara otomatis. Payout Beta yang belum
penuh memiliki exception `unallocated_payout` sampai alokasi selesai.

### payout_returns

Catatan implementasi Sprint 9: satu `bank_return_debit` hanya boleh menjadi
dasar satu payout return. Return penuh mengubah payout menjadi `returned` dan
me-reverse bank match aktif. Return parsial membuka exception
`payout_partial_return`. Payout asal dan financial entry payout tidak dihapus.

### payout_carry_forwards

Catatan implementasi Sprint 9: ledger movement signed per provider account dan
currency. Positif menambah payout berikutnya, negatif mengurangi. Negative
payable dan payout return menulis movement baru; payout yang menyerap saldo
menulis movement konsumsi. Tidak ada payout bernominal negatif dan tidak ada
bank credit negatif.

### payout_allocations

| Kolom                   | Tipe        | Catatan         |
| ----------------------- | ----------- | --------------- |
| id                      | UUID        | PK              |
| organization_id         | UUID        | FK              |
| payout_id               | UUID        | FK              |
| provider_transaction_id | UUID        | nullable        |
| settlement_batch_id     | UUID        | nullable        |
| amount_minor            | BIGINT      |                 |
| run_id                  | UUID        | nullable        |
| match_group_id          | UUID        | nullable        |
| rule_id                 | UUID        | nullable        |
| rule_version            | INT         | nullable        |
| evidence                | JSONB       |                 |
| actor_type              | TEXT        | system/user     |
| actor_id                | UUID        | nullable        |
| status                  | TEXT        | active/reversed |
| created_at              | TIMESTAMPTZ |                 |

### bank_statements

| Kolom           | Tipe        | Catatan                                                |
| --------------- | ----------- | ------------------------------------------------------ |
| id              | UUID        | PK                                                     |
| organization_id | UUID        | FK                                                     |
| bank_account_id | UUID        | FK                                                     |
| statement_ref   | TEXT        |                                                        |
| period_start    | DATE        |                                                        |
| period_end      | DATE        |                                                        |
| checksum        | TEXT        |                                                        |
| raw_source_id   | UUID        | FK                                                     |
| import_batch_id | UUID        | FK                                                     |
| status          | TEXT        | received/parsing/validating/completed/completed_with_errors/failed |
| imported_at     | TIMESTAMPTZ |                                                        |

Unique: `(bank_account_id, checksum)`.

### bank_statement_entries

| Kolom             | Tipe    | Catatan                                             |
| ----------------- | ------- | --------------------------------------------------- |
| id                | UUID    | PK                                                  |
| organization_id   | UUID    | FK                                                  |
| bank_statement_id | UUID    | FK                                                  |
| row_number        | INT     |                                                     |
| value_date        | DATE    | nullable                                            |
| booking_date      | DATE    | nullable                                            |
| effective_date    | DATE    | NOT NULL; `value_date` atau fallback `booking_date` |
| direction         | TEXT    | in/out                                              |
| amount_minor      | BIGINT  |                                                     |
| currency          | CHAR(3) |                                                     |
| reference         | TEXT    |                                                     |
| description       | TEXT    |                                                     |
| balance_minor     | BIGINT  | nullable                                            |
| row_hash          | TEXT    |                                                     |
| raw_source_id     | UUID    | FK                                                  |
| import_batch_id   | UUID    | FK                                                  |
| raw_row_id        | TEXT    |                                                     |
| status            | TEXT    | unmatched/matched/exception                         |

Unique: `(bank_statement_id, row_number)`, `(bank_statement_id, row_hash)`.
Check: minimal salah satu `value_date`/`booking_date` tidak null; `effective_date` wajib diisi saat ingestion.

### bank_entries

| Kolom              | Tipe        | Catatan                                                                                   |
| ------------------ | ----------- | ----------------------------------------------------------------------------------------- |
| id                 | UUID        | PK                                                                                        |
| organization_id    | UUID        | FK                                                                                        |
| bank_account_id    | UUID        | FK                                                                                        |
| statement_entry_id | UUID        | nullable                                                                                  |
| entry_type         | TEXT        | bank_credit/bank_fee_debit/bank_adjustment_debit/bank_adjustment_credit/bank_return_debit |
| direction          | TEXT        | in/out                                                                                    |
| amount_minor       | BIGINT      |                                                                                           |
| currency           | CHAR(3)     |                                                                                           |
| effective_date     | DATE        | tanggal efektif bank                                                                      |
| reference          | TEXT        |                                                                                           |
| raw_source_id      | UUID        | nullable; FK                                                                              |
| import_batch_id    | UUID        | nullable; FK                                                                              |
| raw_row_id         | TEXT        | nullable                                                                                  |
| provenance         | JSONB       | metadata tambahan                                                                         |
| status             | TEXT        | active/reversed                                                                           |
| created_at         | TIMESTAMPTZ |                                                                                           |

Catatan: `bank_entries` adalah ledger bank-side, terpisah dari `financial_entries` provider. Ini tempat `bank_credit`, `bank_fee_debit`, `bank_return_debit`, dan `bank_adjustment_*`. `net_bank_credit = bank_credit - bank_fee_debit - bank_return_debit + bank_adjustment_credit - bank_adjustment_debit`.

Catatan import bank: setiap baris statement valid membuat satu `bank_statement_entries` dan satu `bank_entries`. `statement_entry_id` unik. Arah `in` memetakan ke `bank_credit`; arah `out` awalnya `bank_adjustment_debit` netral sampai klasifikasi manual fee/return. Provenance eksplisit disimpan di `raw_source_id`, `import_batch_id`, dan `raw_row_id`; kolom nullable untuk entry manual. Lihat [ADR-0014](adr/0014-bank-statement-import.md).

Catatan implementasi Sprint 9: klasifikasi `bank_fee_debit`/`bank_return_debit` memakai endpoint manual dan audit. Entry yang sudah matched tidak dapat direklasifikasi. Sanity check saldo berurutan membuat exception `bank_balance_mismatch` pada `exception_cases` tanpa mengubah statement entry.

### bank_matches

| Kolom           | Tipe   | Catatan         |
| --------------- | ------ | --------------- |
| id              | UUID   | PK              |
| organization_id | UUID   | FK              |
| bank_entry_id   | UUID   | FK              |
| payout_id       | UUID   | FK              |
| amount_minor    | BIGINT |                 |
| run_id          | UUID   | nullable        |
| match_group_id  | UUID   | nullable        |
| rule_id         | UUID   | nullable        |
| rule_version    | INT    | nullable        |
| actor_type      | TEXT   | system/user     |
| actor_id        | UUID   | nullable        |
| status          | TEXT   | active/reversed |
| evidence        | JSONB  |                 |

Unique: `(bank_entry_id, payout_id)`.

Catatan implementasi Sprint 7: `bank_matches.financial_entry_id` menunjuk ke
`financial_entries` tipe `payout_debit` karena tabel `payouts` baru dibuat di
T9.1. `payout_id` tetap nullable dan wajib diisi saat payout record tersedia.
Hanya satu target (`financial_entry_id` atau `payout_id`) yang boleh terisi.
Unique pair berlaku per target. `reconciliation_runs.bank_account_id` wajib
untuk layer bank. Mulai Sprint 9, match baru menulis `payout_id`; match lama
berbasis `financial_entry_id` tetap dihitung sebagai histori.

## 8. Tabel exception, period, audit

Catatan implementasi Sprint 4:

- `exception_cases` dibuat lebih awal untuk mencatat `OVERPAYMENT` saat allocation melebihi nominal expected payment. Lifecycle assignment/action/approval tetap Sprint 10.
- Allocation memakai row lock pada expected payment dan provider transaction, menghitung total `active + pending_approval`, lalu menolak over-allocation. Overpayment membuat exception dan tidak membuat allocation.

### exception_cases

| Kolom           | Tipe        | Catatan                                                           |
| --------------- | ----------- | ----------------------------------------------------------------- |
| id              | UUID        | PK                                                                |
| organization_id | UUID        | FK                                                                |
| layer           | TEXT        | payment/settlement/bank                                           |
| type            | TEXT        |                                                                   |
| reason_code     | TEXT        |                                                                   |
| severity        | TEXT        | critical/high/medium/low                                          |
| status          | TEXT        | open/assigned/in_review/pending_approval/resolved/closed/reopened |
| entity_type     | TEXT        |                                                                   |
| entity_id       | UUID        |                                                                   |
| amount_minor    | BIGINT      | nullable                                                          |
| currency        | CHAR(3)     |                                                                   |
| assignee_id     | UUID        | nullable                                                          |
| run_id          | UUID        | nullable                                                          |
| opened_at       | TIMESTAMPTZ |                                                                   |
| due_at          | TIMESTAMPTZ |                                                                   |
| resolved_at     | TIMESTAMPTZ | nullable                                                          |
| closed_at       | TIMESTAMPTZ | nullable                                                          |
| resolution_type | TEXT        | nullable                                                          |
| resolution_note | TEXT        | nullable                                                          |
| resolution_reason_code | TEXT | nullable; ditambah migration 000030                             |
| resolution_evidence | JSONB   | default `{}`; object; ditambah migration 000030                  |
| evidence        | JSONB       | evidence asli exception, tidak diubah resolver                    |

### exception_actions

Catatan implementasi Sprint 10: tabel dibuat di migration `000029`. Setiap
pembuatan exception melalui service generik menulis action `create`; assignment,
resolution, closure, approval, dan reopen menulis action berikutnya. Audit event
tetap menjadi jejak immutable terpisah.

| Kolom           | Tipe        | Catatan     |
| --------------- | ----------- | ----------- |
| id              | UUID        | PK          |
| organization_id | UUID        | FK          |
| exception_id    | UUID        | FK          |
| action          | TEXT        |             |
| actor_type      | TEXT        | system/user |
| actor_id        | UUID        | nullable    |
| note            | TEXT        |             |
| before          | JSONB       |             |
| after           | JSONB       |             |
| created_at      | TIMESTAMPTZ |             |

### approvals

| Kolom             | Tipe        | Catatan                              |
| ----------------- | ----------- | ------------------------------------ |
| id                | UUID        | PK                                   |
| organization_id   | UUID        | FK                                   |
| entity_type       | TEXT        | exception/manual_match/period_reopen |
| entity_id         | UUID        |                                      |
| requested_by_type | TEXT        | system/user                          |
| requested_by      | UUID        | nullable                             |
| approved_by_type  | TEXT        | system/user                          |
| approved_by       | UUID        | nullable                             |
| payload           | JSONB       | snapshot usulan/aksi                 |
| status            | TEXT        | pending/approved/rejected            |
| note              | TEXT        |                                      |
| created_at        | TIMESTAMPTZ |                                      |
| decided_at        | TIMESTAMPTZ | nullable                             |

### periods

| Kolom           | Tipe        | Catatan                                     |
| --------------- | ----------- | ------------------------------------------- |
| id              | UUID        | PK                                          |
| organization_id | UUID        | FK                                          |
| start_date      | DATE        |                                             |
| end_date        | DATE        |                                             |
| timezone        | TEXT        | GMT+7                                       |
| status          | TEXT        | open/closing/closed/pending_reopen/reopened |
| closed_at       | TIMESTAMPTZ | nullable                                    |
| closed_by       | UUID        | nullable                                    |
| reopened_at     | TIMESTAMPTZ | nullable                                    |
| reopened_by     | UUID        | nullable                                    |
| version         | INT         |                                             |
| created_at      | TIMESTAMPTZ | ditambah migration 000031                   |

Unique: `(organization_id, start_date, end_date)`.
Exclusion: `EXCLUDE USING gist (organization_id WITH =, daterange(start_date, end_date, '[]') WITH &&)` dengan ekstensi `btree_gist`, untuk mencegah overlap parsial.

Catatan implementasi Sprint 10: migration `000031` membuat tabel `periods`
beserta constraint dan index `(organization_id, start_date DESC, id DESC)`.
Overlap parsial ditolak database (SQLSTATE `23P01` → `ErrConflict`).

### prior_period_adjustments

Migration `000032` menambah tabel `prior_period_adjustments` untuk late data tidak
material: `id`, `organization_id`, `original_period_id`, `target_period_id`,
`original_financial_entry_id`, `financial_entry_id`, `provider_account_id`,
`amount_minor`, `currency`, `direction`, `reason`, `evidence`, `created_by`,
`created_at`. Record dan financial entry adjustment dibuat atomik; keduanya
tertaut ke periode dan entry asal. Index tersedia per target dan original
period.

### reconciliation_runs

| Kolom               | Tipe         | Catatan                           |
| ------------------- | ------------ | --------------------------------- |
| id                  | UUID         | PK                                |
| organization_id     | UUID         | FK                                |
| period_id           | UUID         | FK                                |
| run_number          | INT          |                                   |
| layer               | TEXT         | all/payment/settlement/bank       |
| rule_version        | INT          | versi rule utama (kompatibilitas) |
| rule_set_hash       | TEXT         | hash set rule yang dipakai        |
| input_snapshot_hash | TEXT         | SHA-256 snapshot input; migration 000033 |
| status              | TEXT         | queued/running/completed/failed   |
| match_rate          | NUMERIC(5,2) |                                   |
| exception_count     | INT          |                                   |
| started_at          | TIMESTAMPTZ  |                                   |
| finished_at         | TIMESTAMPTZ  | nullable                          |
| triggered_by        | UUID         |                                   |

### run_inputs

| Kolom           | Tipe | Catatan |
| --------------- | ---- | ------- |
| id              | UUID | PK      |
| organization_id | UUID | FK      |
| run_id          | UUID | FK      |
| source_type     | TEXT | expected_payment/provider_transaction/bank_entry/financial_entry |
| source_id       | UUID |         |
| checksum        | TEXT | SHA-256 baris input |
| created_at      | TIMESTAMPTZ | ditambah migration 000033 |

Catatan implementasi Sprint 11: migration `000033` menambah kolom `run_number`,
`input_snapshot_hash`, unique index scope run, dan tabel `run_inputs` dengan FK
run serta unique `(organization_id, run_id, source_type, source_id)`.

### run_rule_versions

| Kolom           | Tipe        | Catatan |
| --------------- | ----------- | ------- |
| id              | UUID        | PK      |
| organization_id | UUID        | FK      |
| run_id          | UUID        | FK      |
| rule_id         | UUID        | FK      |
| rule_version    | INT         |         |
| created_at      | TIMESTAMPTZ |         |

Unique: `(run_id, rule_id)`.

### audit_events

| Kolom           | Tipe        | Catatan     |
| --------------- | ----------- | ----------- |
| id              | UUID        | PK          |
| organization_id | UUID        | FK          |
| actor_type      | TEXT        | system/user |
| actor_id        | UUID        | nullable    |
| action          | TEXT        |             |
| entity_type     | TEXT        |             |
| entity_id       | UUID        |             |
| before          | JSONB       |             |
| after           | JSONB       |             |
| reason          | TEXT        |             |
| request_id      | TEXT        |             |
| created_at      | TIMESTAMPTZ |             |

## 9. Tabel ingestion dan platform

### raw_sources

| Kolom           | Tipe        | Catatan          |
| --------------- | ----------- | ---------------- |
| id              | UUID        | PK               |
| organization_id | UUID        | FK               |
| source_type     | TEXT        | file/webhook/api |
| source_id       | TEXT        |                  |
| storage_uri     | TEXT        |                  |
| checksum        | TEXT        |                  |
| size_bytes      | BIGINT      |                  |
| content_type    | TEXT        |                  |
| received_at     | TIMESTAMPTZ |                  |

### import_batches

| Kolom                | Tipe        | Catatan                                                            |
| -------------------- | ----------- | ------------------------------------------------------------------ |
| id                   | UUID        | PK                                                                 |
| organization_id      | UUID        | FK                                                                 |
| source_type          | TEXT        |                                                                    |
| provider_account_id  | UUID        | nullable                                                           |
| bank_account_id      | UUID        | nullable                                                           |
| filename             | TEXT        |                                                                    |
| checksum             | TEXT        |                                                                    |
| status               | TEXT        | received/parsing/validating/completed/completed_with_errors/failed |
| total_rows           | INT         |                                                                    |
| valid_rows           | INT         |                                                                    |
| invalid_rows         | INT         |                                                                    |
| supersedes_import_id | UUID        | nullable                                                           |
| raw_source_id        | UUID        | FK                                                                 |
| received_at          | TIMESTAMPTZ |                                                                    |
| completed_at         | TIMESTAMPTZ | nullable                                                           |

Unique: `(organization_id, source_type, checksum)`.

### import_row_errors

| Kolom           | Tipe | Catatan |
| --------------- | ---- | ------- |
| id              | UUID | PK      |
| organization_id | UUID | FK      |
| import_batch_id | UUID | FK      |
| row_number      | INT  |         |
| field           | TEXT |         |
| raw_value       | TEXT |         |
| error_code      | TEXT |         |
| error_message   | TEXT |         |
| row_hash        | TEXT |         |

### idempotency_keys

| Kolom           | Tipe        | Catatan |
| --------------- | ----------- | ------- |
| id              | UUID        | PK      |
| organization_id | UUID        | FK      |
| key             | TEXT        |         |
| request_hash    | TEXT        |         |
| response_status | INT         |         |
| response_body   | JSONB       |         |
| created_at      | TIMESTAMPTZ |         |
| expires_at      | TIMESTAMPTZ |         |

Unique: `(organization_id, key)`. Request hash disimpan untuk mendeteksi payload berbeda. Response disimpan untuk replay. TTL default 24 jam.

Catatan implementasi Sprint 4:

- `raw_sources` immutable lewat trigger database; koreksi selalu membuat raw source baru.
- `import_batches` unik per `(organization_id, source_type, checksum)`.
- Upload API menulis `raw_sources`, `import_batches`, dan `outbox_events` dalam satu transaksi.
- `provider_transactions.raw_source_id` dan `modifications.raw_source_id` mereferensikan `raw_sources`.

### outbox_events

| Kolom          | Tipe        | Catatan                  |
| -------------- | ----------- | ------------------------ |
| id             | UUID        | PK                       |
| aggregate_type | TEXT        |                          |
| aggregate_id   | UUID        |                          |
| event_type     | TEXT        |                          |
| payload        | JSONB       |                          |
| status         | TEXT        | pending/published/failed |
| created_at     | TIMESTAMPTZ |                          |
| published_at   | TIMESTAMPTZ | nullable                 |
| retry_count    | INT         |                          |

## 10. Index penting

- `expected_payments (organization_id, status)`
- `expected_payments (provider_account_id, merchant_order_ref)`
- `payment_attempts (expected_payment_id, created_at)`
- `provider_transactions (provider_account_id, provider_transaction_id)` unique
- `provider_events (provider_account_id, provider_event_id)` unique
- `allocations (expected_payment_id, provider_transaction_id)` unique
- `financial_entries (organization_id, effective_date)`
- `financial_entries (provider_transaction_id)`
- `reserve_movements (organization_id, provider_account_id, currency, effective_date)`
- `reserve_movements (organization_id, movement_type, status, release_eligible_at)`
- `payouts (organization_id, status, paid_at)`
- `bank_statement_entries (bank_statement_id, row_number)` unique
- `bank_entries (statement_entry_id)` unique
- `exception_cases (organization_id, status, severity, due_at)`
- `audit_events (organization_id, created_at)`
- `outbox_events (status, created_at)`

## 11. Invariant yang dijaga database/aplikasi

1. `allocations.amount_minor > 0`.
2. Total allocation per transaksi ≤ nominal transaksi.
3. Total allocation per expected payment ≤ nominal, kecuali overpayment exception.
4. `payout_allocations` total ≤ payout amount.
5. `bank_matches` total ≤ bank entry amount.
6. Reserve balance = holds - releases - applications + adjustments.
7. `provider_transaction_id` unik per provider account.
8. `dedup_key` unik per provider account; `provider_event_id` unik jika tidak null.
9. Idempotency key unik per org.
10. Tenant ID tidak boleh null.

Invariant 2–6 bersifat agregat. Jaga di transaksi aplikasi dengan `SELECT ... FOR UPDATE` atau trigger/deferred constraint; bukan row-level CHECK.

## 12. Retensi

| Data             | Retensi                |
| ---------------- | ---------------------- |
| Raw source       | 1 tahun                |
| Import row error | 1 tahun                |
| Audit            | minimal 1 tahun        |
| Financial record | selama demo/portofolio |
| PII              | diredaksi              |

## 13. Open questions

- Trigger database vs aplikasi untuk invariant allocation.
- Partisi tabel besar (financial_entries, provider_events).
- Apakah `match_groups.evidence` perlu index JSONB.
- Apakah `provider_intent_ref` perlu unique.
- Strategi archive raw source.
