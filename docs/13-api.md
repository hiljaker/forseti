# API — FORSETTI v1

> Status: draft
> Depends on: SRS, data model
> Feeds: implementation, OpenAPI

## 1. Konvensi

- Base path: `/v1`.
- Format: JSON, kecuali upload/download.
- Auth UI: session cookie `forsetti_session`.
- Auth API: `Authorization: Bearer <token>`.
- Semua waktu: ISO 8601 UTC; tanggal lokal disertakan jika relevan.
- Nominal: integer rupiah (`amount_minor`).
- Currency: ISO 4217.
- ID: UUIDv7/ULID.
- Pagination: cursor-based.
- Idempotency: header `Idempotency-Key` untuk create/action penting.

## 2. Error format

```json
{
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "amount_minor must be greater than 0",
    "field_errors": [
      { "field": "amount_minor", "message": "must be greater than 0" }
    ],
    "request_id": "req_01H..."
  }
}
```

| HTTP | Code                   | Arti                                         |
| ---: | ---------------------- | -------------------------------------------- |
|  400 | `VALIDATION_ERROR`     | Input tidak valid                            |
|  401 | `UNAUTHORIZED`         | Belum login/token invalid                    |
|  403 | `FORBIDDEN`            | Role/tenant tidak diizinkan                  |
|  404 | `NOT_FOUND`            | Resource tidak ada                           |
|  409 | `IDEMPOTENCY_CONFLICT` | Key sama, payload beda                       |
|  409 | `DUPLICATE`            | Data sudah ada                               |
|  409 | `STATE_CONFLICT`       | Aksi tidak valid untuk status saat ini       |
|  422 | `UNPROCESSABLE`        | Valid secara format, melanggar aturan domain |
|  429 | `RATE_LIMITED`         | Terlalu banyak request                       |
|  500 | `INTERNAL_ERROR`       | Error server; sertakan `request_id`          |

## 3. Pagination dan filter

```
GET /v1/exceptions?status=open&severity=high&limit=50&cursor=...
```

Response:

```json
{
  "data": [],
  "next_cursor": null
}
```

Filter umum:

- `status`
- `provider_account_id`
- `bank_account_id`
- `period_id`
- `layer`
- `severity`
- `assignee_id`
- `from`, `to` (tanggal)
- `q` (search)

## 4. Endpoint

### 4.1 Auth

| Method | Path                             | Keterangan                                                              |
| ------ | -------------------------------- | ----------------------------------------------------------------------- |
| POST   | `/v1/auth/login`                 | Login UI (403 `ACCOUNT_PENDING` bila join request masih pending)        |
| POST   | `/v1/auth/logout`                | Logout                                                                  |
| POST   | `/v1/auth/register`              | Buat workspace baru + owner Admin + sesi; opsional `seed_demo_data`     |
| POST   | `/v1/auth/join-requests`         | Ajukan bergabung ke organisasi lewat slug; status pending               |
| GET    | `/v1/me`                         | Profil, role, dan status onboarding                                     |
| POST   | `/v1/me/onboarding/complete`     | Tandai onboarding user selesai                                          |
| GET    | `/v1/join-requests`              | Daftar join request pending (admin, `config.user.write`)                |
| POST   | `/v1/join-requests/{id}/approve` | Setujui join request dan tetapkan role (admin)                          |
| POST   | `/v1/join-requests/{id}/reject`  | Tolak join request (admin)                                              |

Contoh login:

```json
POST /v1/auth/login
{
  "organization_slug": "nus",
  "email": "analyst@example.test",
  "password": "..."
}
```

Respons login:

```json
{
  "user": {"id": "...", "email": "analyst@example.test", "name": "..."},
  "organization": {"id": "...", "slug": "nus", "name": "..."},
  "roles": ["analyst"],
  "onboarding": {"completed": true}
}
```

`organization_slug` wajib karena email unik per organisasi. Login tanpa slug hanya boleh jika deployment single-org. Registrasi mandiri tanpa verifikasi email, dibatasi rate limit per IP, dan dapat ditutup dengan `REGISTRATION_ENABLED=false`. Join request disimpan terpisah dari `users`; approve membuat user dengan role pilihan Admin dan menolak (409) bila email sudah menjadi anggota.

Cookie `forsetti_session` berisi token random; database menyimpan SHA-256 hash. Logout merevoke session dan menghapus cookie.

Production: browser memakai Vercel `/api/proxy` same-origin. Cookie `forsetti_session` host-only, `HttpOnly`, `Secure`, `SameSite=Lax`; backend tidak set `Domain`. Direct cross-site API tidak direkomendasikan.

### 4.2 Provider dan bank

| Method | Path                                          | Role  |
| ------ | --------------------------------------------- | ----- |
| GET    | `/v1/organization`                            | all   |
| PATCH  | `/v1/organization`                            | admin |
| GET    | `/v1/organizations`                           | admin |
| POST   | `/v1/organizations`                           | admin |
| GET    | `/v1/provider-accounts`                       | all   |
| POST   | `/v1/provider-accounts`                       | admin |
| GET    | `/v1/provider-accounts/{id}`                  | all   |
| PATCH  | `/v1/provider-accounts/{id}`                  | admin |
| GET    | `/v1/bank-accounts`                           | all   |
| POST   | `/v1/bank-accounts`                           | admin |
| PATCH  | `/v1/bank-accounts/{id}`                      | admin |
| GET    | `/v1/provider-accounts/{id}/fee-schedules`    | all   |
| POST   | `/v1/provider-accounts/{id}/fee-schedules`    | admin |
| PATCH  | `/v1/fee-schedules/{id}`                      | admin |
| GET    | `/v1/provider-accounts/{id}/reserve-policies` | all   |
| POST   | `/v1/provider-accounts/{id}/reserve-policies` | admin |
| PATCH  | `/v1/reserve-policies/{id}`                   | admin |

Fee schedule dan reserve policy versioned. POST selalu membuat versi baru; response memuat `version`. PATCH hanya menerima `status` dan, untuk fee schedule, `effective_to`. Perubahan rate atau nilai finansial lain harus lewat POST versi baru dan akan ditolak `409 STATE_CONFLICT` jika dikirim ke PATCH.

Contoh fee schedule:

```json
POST /v1/provider-accounts/pa_01H.../fee-schedules
{
  "percentage": 0.025,
  "fixed_fee_minor": 0,
  "vat_rate": 0.11,
  "withholding_rate": 0,
  "withholding_basis": "gross",
  "fee_timing": "at_settlement",
  "fee_tolerance_minor": 100,
  "effective_from": "2026-12-12"
}
```

Response `201`:

```json
{
  "id": "fee_01H...",
  "provider_account_id": "pa_01H...",
  "version": 1,
  "percentage": 0.0250,
  "fixed_fee_minor": 0,
  "vat_rate": 0.1100,
  "withholding_rate": 0.0000,
  "withholding_basis": "gross",
  "fee_timing": "at_settlement",
  "fee_tolerance_minor": 100,
  "effective_from": "2026-12-12",
  "effective_to": null,
  "status": "active",
  "created_at": "2026-12-12T07:15:00Z"
}
```

Versi baru menutup `effective_to` versi lama ke sehari sebelum `effective_from` versi baru. Rentang active tidak boleh overlap. Untuk reserve policy, versi baru menonaktifkan versi lama dan `effective_from` harus hari ini (GMT+7) karena hanya satu policy yang boleh active.

```json
POST /v1/provider-accounts/pa_01H.../reserve-policies
{
  "basis": "gross",
  "rate": 0.05,
  "release_delay_days": 90,
  "release_frequency": "monthly",
  "minimum_balance_minor": 0,
  "allowed_negative_minor": 0,
  "early_release_on_refund": false,
  "effective_from": "2026-12-12"
}
```

### 4.3 Expected payments

| Method | Path                              | Role               |
| ------ | --------------------------------- | ------------------ |
| POST   | `/v1/expected-payments`           | analyst/supervisor |
| GET    | `/v1/expected-payments`           | all                |
| GET    | `/v1/expected-payments/{id}`      | all                |
| POST   | `/v1/expected-payments/{id}/void` | supervisor         |
| POST   | `/v1/expected-payments/import`    | analyst/supervisor |

Contoh create:

```json
POST /v1/expected-payments
Idempotency-Key: 7d4c...

{
  "provider_account_id": "pa_01H...",
  "merchant_order_ref": "ORD-1001",
  "merchant_invoice_ref": "INV-2026-001",
  "expected_amount_minor": 1000000,
  "currency": "IDR",
  "due_at": "2026-12-08T00:00:00Z"
}
```

Response `201`:

```json
{
  "id": "exp_01H...",
  "provider_account_id": "pa_01H...",
  "merchant_order_ref": "ORD-1001",
  "expected_amount_minor": 1000000,
  "currency": "IDR",
  "status": "open",
  "reconciliation_status": "unmatched",
  "amount_allocated_minor": 0,
  "amount_unallocated_minor": 1000000,
  "due_at": "2026-12-08T00:00:00Z",
  "version": 1,
  "created_at": "2026-12-12T07:15:00Z"
}
```

`Idempotency-Key` wajib. Key sama + payload sama mengembalikan response pertama (replay). Key sama + payload berbeda mengembalikan `409 IDEMPOTENCY_CONFLICT`. TTL key 24 jam.

### 4.4 Import

| Method | Path                        | Role               |
| ------ | --------------------------- | ------------------ |
| POST   | `/v1/imports`               | analyst/supervisor |
| POST   | `/v1/import-uploads`        | analyst/supervisor |
| POST   | `/v1/import-uploads/complete` | analyst/supervisor |
| GET    | `/v1/imports`               | all                |
| GET    | `/v1/imports/{id}`          | all                |
| GET    | `/v1/imports/{id}/errors`   | all                |

Multipart:

```
POST /v1/imports
Content-Type: multipart/form-data

file=@beta-settlement-2026-12-01.csv
source_type=provider_report
provider_account_id=pa_01H...
```

Response `202`:

```json
{
  "import_id": "imp_01H...",
  "status": "received",
  "duplicate": false,
  "checksum": "..."
}
```

Upload bersifat async: API menyimpan raw source, import batch, dan outbox event; worker memproses parser. File dengan checksum sama mengembalikan import lama dengan `duplicate: true`. Status import: `received`, `parsing`, `validating`, `completed`, `completed_with_errors`, `failed`. Error baris tersedia di `GET /v1/imports/{id}/errors`.

Upload besar (>4 MB di dashboard) memakai presigned PUT ke object storage:

1. `POST /v1/import-uploads` dengan JSON `source_type`, `filename`, `size_bytes`, dan `provider_account_id` atau `bank_account_id` (opsional `supersedes_import_id`). Response `201`: `upload_url`, `method: "PUT"`, `headers` (termasuk `Content-Type`), `object_key`, dan `expires_at` (15 menit).
2. Client melakukan `PUT` file langsung ke `upload_url` dengan header dari response (bucket R2 perlu CORS origin dashboard, method `PUT`, header `Content-Type`).
3. `POST /v1/import-uploads/complete` dengan metadata yang sama + `object_key`. API memeriksa prefix organisasi/source type pada key, membaca object dari storage, memverifikasi ukuran dan SHA-256, lalu membuat import batch dan outbox event. Response `202` sama dengan upload multipart.

`object_key` wajib berada di prefix `org/<organization_id>/<source_type>/YYYY/MM/<raw_source_id>`; key dari organisasi atau source type lain ditolak `400 VALIDATION_ERROR`. Multipart `POST /v1/imports` tetap tersedia untuk file kecil.

Format CSV provider report Sprint 4:

```csv
provider_transaction_id,amount_minor,currency,status_raw,occurred_at,settled_at,parent_provider_transaction_id
py_beta_7001,1000000,IDR,SUCCEEDED,2026-12-12T10:00:00Z,,
```

Baris valid menjadi `provider_transactions` dengan status multi-axis. Baris invalid tidak menggagalkan seluruh file; error disimpan per baris dengan `error_code` seperti `INVALID_AMOUNT`, `INVALID_CURRENCY`, `INVALID_TIMESTAMP`, `UNKNOWN_STATUS`, `DUPLICATE_TRANSACTION`, `DUPLICATE_ROW`, dan `INVALID_COLUMNS`. Header/encoding/file invalid membuat import `failed`.

Format bank statement CSV/XLSX:

```csv
value_date,booking_date,description,reference,amount_minor,direction,balance_minor,currency
2026-12-12,2026-12-12,PAYOUT ALPHA,PO-2026-12-12,972250,in,1972250,IDR
```

`source_type=bank_statement` wajib membawa `bank_account_id`. Ekstensi `.csv` dan `.xlsx` diterima; workbook XLSX harus satu worksheet non-empty. `effective_date` memakai `value_date`, fallback `booking_date`. Satu baris valid menjadi `bank_statement_entries` dan `bank_entries` dengan provenance. Detail kontrak ada di [ADR-0014](adr/0014-bank-statement-import.md). Expected payment CSV tetap ditunda.

### 4.5 Webhook

| Method | Path                                                 | Keterangan       |
| ------ | ---------------------------------------------------- | ---------------- |
| POST   | `/v1/webhooks/{provider_code}/{provider_account_id}` | Webhook provider |

- Header `X-Forsetti-Timestamp` (Unix detik UTC) dan `X-Forsetti-Signature: sha256=<hex>`.
- Signature HMAC-SHA256 dari `provider_code + "\n" + provider_account_id + "\n" + timestamp + "\n" + rawBody`.
- Timestamp di luar toleransi 300 detik ditolak.
- Signature invalid menghasilkan `401`.
- Respons `202` cepat setelah validasi/dedup; pemrosesan async lewat outbox.
- Duplikat menaikkan `delivery_count` dan tidak diproses ulang.
- Payload dibatasi 1 MiB. Detail ada di [ADR-0015](adr/0015-webhook-signature-dedup.md).
- Sebelum disimpan ke `provider_events.payload`, field PII (nama, email, telepon, alamat, nomor kartu/rekening, ID pajak/identitas) diredaksi menjadi `[REDACTED]`; dedup key tetap dihitung dari payload asli.
- Payload dapat membawa objek `modification` (`provider_modification_id`, `type`, `amount_minor`, `currency`, `status`, `occurred_at`, `original_reference`). Modification ditautkan ke transaksi asal dan tidak membuat financial entry. Detail ada di [ADR-0017](adr/0017-retry-modification-scope.md).

### 4.6 Provider transactions

| Method | Path                                           |
| ------ | ---------------------------------------------- |
| GET    | `/v1/provider-transactions`                    |
| GET    | `/v1/provider-transactions/{id}`               |
| GET    | `/v1/provider-transactions/{id}/events`        |
| GET    | `/v1/provider-transactions/{id}/modifications` |

### 4.7 Reconciliation runs

| Method | Path                                   | Role    |
| ------ | -------------------------------------- | ------- |
| POST   | `/v1/reconciliation-runs`              | analyst |
| GET    | `/v1/reconciliation-runs`              | all     |
| GET    | `/v1/reconciliation-runs/{id}`         | all     |
| GET    | `/v1/reconciliation-runs/{id}/summary` | all     |
| POST   | `/v1/reconciliation-runs/{id}/rerun`   | analyst |

Contoh create:

```json
POST /v1/reconciliation-runs
{
  "provider_account_id": "pa_01H...",
  "layer": "payment",
  "from": "2026-12-01",
  "to": "2026-12-07"
}
```

Response `202`:

```json
{
  "run_id": "run_01H...",
  "status": "queued",
  "run_number": 1
}
```

`period_id` opsional; jika diisi, periode harus ada, berstatus `open`/`reopened`, dan rentang `from`/`to` harus berada dalam periode. Setiap run menyimpan `run_number` berurutan per scope `(provider_account_id, layer, period_id)`, `rule_set_hash`, `run_rule_versions`, `input_snapshot_hash`, dan daftar `run_inputs` (expected payment/provider transaction untuk layer payment; bank entry/financial entry payout debit untuk layer bank). Run tanpa rule aktif ditolak `422 UNPROCESSABLE`. Untuk `layer=bank`, `bank_account_id` wajib: matching mencocokkan `bank_credit` dengan `financial_entries` tipe `payout_debit`, dan `GET /v1/reconciliation-runs/{id}/summary` mengembalikan `bank_match_count`.

`POST /v1/reconciliation-runs/{id}/rerun` membuat run baru untuk scope, periode, dan rentang yang sama dengan run sumber, memakai rule aktif terkini dan snapshot input terkini; response `202` berisi `run_id`, `status`, `run_number`, dan `previous_run_id`. Run lama beserta hasil, exception, dan manual resolution tidak diubah; rerun tidak menggandakan allocation/financial entry.

### 4.8 Manual match

| Method | Path                                | Role               |
| ------ | ----------------------------------- | ------------------ |
| GET    | `/v1/matches`                       | all                |
| POST   | `/v1/matches/manual`                | analyst            |
| POST   | `/v1/matches/{id}/request-approval` | analyst            |
| POST   | `/v1/matches/{id}/reverse`          | supervisor         |
| GET    | `/v1/candidates`                    | analyst/supervisor |
| POST   | `/v1/candidates/{id}/accept`        | analyst            |
| POST   | `/v1/candidates/{id}/reject`        | analyst            |

Contoh:

```json
POST /v1/matches/manual
{
  "expected_payment_id": "exp_01H...",
  "provider_transaction_id": "ptx_01H...",
  "amount_minor": 1000000,
  "reason": "Reference tidak tersedia, bukti bank cocok"
}
```

Jika di atas threshold, response `202` memuat `approval_id`; approval record memakai `entity_type = manual_match`. Threshold dibaca dari `MANUAL_MATCH_APPROVAL_THRESHOLD_MINOR` (default `0`, artinya semua manual match positif membutuhkan approval). Allocation `pending_approval` tidak mengubah total/status expected payment maupun provider transaction sampai supervisor approve. Reject tidak memiliki efek finansial.

Kandidat matching disimpan di `candidate_matches`. `accept` membuat manual match untuk remaining amount saat itu dan mengikuti threshold approval; `reject` menutup kandidat. Kandidat tidak pernah auto-match. Kandidat dibuat oleh matching run dari rule `match_type=candidate`; skor amount/date/reference disimpan di evidence. Accept pada kandidat yang sudah tidak open atau tanpa remaining ditolak `409`.

### 4.9 Exception

| Method | Path                                   | Role               |
| ------ | -------------------------------------- | ------------------ |
| GET    | `/v1/exceptions`                       | all                |
| GET    | `/v1/exceptions/{id}`                  | all                |
| POST   | `/v1/exceptions/{id}/assign`           | analyst/supervisor |
| POST   | `/v1/exceptions/{id}/actions`          | analyst/supervisor |
| POST   | `/v1/exceptions/{id}/request-approval` | analyst            |
| POST   | `/v1/exceptions/{id}/reopen`           | supervisor         |
| POST   | `/v1/approvals/{id}/approve`           | supervisor         |
| POST   | `/v1/approvals/{id}/reject`            | supervisor         |

Untuk role analyst, list exception difilter ke `assignee_id = current_user OR assignee_id IS NULL`; supervisor/admin melihat semua dalam organisasi. Admin adalah superuser (seluruh permission, termasuk aksi finansial, approval, dan close/reopen period); tidak ada guard maker-checker untuk approval diri sendiri, namun audit tetap mencatat actor. Detail exception milik analyst lain dan exception dari organisasi lain dibalas `404`.

`GET /v1/exceptions` menerima filter `layer`, `type`, `severity`, `status`, `assignee_id`, `limit` (1–200, default 50), dan `cursor`; response memakai `{ "data": [...], "next_cursor": "..." | null }`. `GET /v1/exceptions/{id}` mengembalikan field exception, `evidence`, tiga sumber data (`merchant`: expected payment/payment attempts/financial entry, `provider`: provider account/provider transactions/settlement batch/payout, `bank`: bank account/bank statement/statement entries/bank entries), `actions`, dan `audit`. Sumber yang tidak tersedia untuk tipe exception tersebut bernilai kosong. List/detail juga memuat field turunan `aging_days`, `aging_bucket` (`0-1d`, `1-3d`, `3-7d`, `>7d`), `is_overdue`, dan `is_escalated`.

`POST /v1/exceptions/{id}/assign` menerima body `{"assignee_id":"...","note":"..."}`; `assignee_id` boleh kosong untuk self-assign analyst/supervisor. Analyst hanya boleh self-assign dan hanya untuk exception yang terlihat olehnya. Supervisor dapat assign/reassign ke user `analyst`/`supervisor` aktif dalam organisasi. Reassignment mengubah status ke `assigned`, menulis action `assign` dan audit `exception.assign`; assign ke PIC yang sama pada status `assigned`/`in_review` idempotent. Exception yang tidak bisa di-assign pada status saat ini dibalas `409`.

`POST /v1/exceptions/{id}/request-approval` (analyst/supervisor) menerima payload resolution yang sama dengan `/actions` tetapi selalu membuat approval `entity_type=exception` dan status `pending_approval` (`202` dengan `approval_id`), termasuk untuk resolution yang biasanya tidak membutuhkan approval. `POST /v1/exceptions/{id}/reopen` (supervisor) menerima `{"reason":"...","evidence":{...}}` untuk exception `resolved`/`closed`, membuat approval pending (`202` dengan `approval_id`) tanpa mengubah status. Approve reopen memulihkan exception ke `reopened` dan menyimpan history lama di `actions`/`audit`; reject mempertahankan status semula. `POST /v1/approvals/{id}/approve|reject` bersifat generik untuk `manual_match`, `exception`, dan `period_reopen`; `GET /v1/approvals` (supervisor) bisa difilter `entity_type`, `status`, `limit`.

Contoh action:

```json
POST /v1/exceptions/{id}/actions
{
  "resolution_type": "accept_variance",
  "reason_code": "BANK_FEE",
  "note": "Selisih Rp5.000 adalah biaya transfer bank",
  "evidence": {
    "bank_entry_id": "bne_01H..."
  }
}
```

`resolution_type` wajib lowercase snake_case (`auto_matched`, `manual_match`, `accept_variance`, `refund`, `write_off`, `adjustment`, `no_action`, `reopen_period`, `escalate`); variasi `force_match` ditolak `422`. `reason_code` wajib dikenal katalog, `note` wajib, dan `evidence` wajib object JSON non-kosong untuk resolution yang menutup exception. Jika butuh approval menurut approval matrix (`MANUAL_MATCH_APPROVAL_THRESHOLD_MINOR`/`EXCEPTION_VARIANCE_TOLERANCE_MINOR`; refund/write-off/adjustment/no-action/reopen period selalu butuh approval), response `202` memuat `approval_id` dan status exception menjadi `pending_approval`; efek resolution ditahan sampai approval diputuskan. Resolution tanpa approval menutup exception (`status=closed`, `resolved_at`, `closed_at`) dan `escalate` memindahkan ke `in_review`. Amount dan `evidence` asli tidak berubah; reason, evidence, actor, dan timestamp resolution disimpan di `resolution_reason_code`/`resolution_evidence`, `actions`, dan `audit`.

### 4.10 Period

| Method | Path                              | Role               |
| ------ | --------------------------------- | ------------------ |
| GET    | `/v1/periods`                     | all                |
| GET    | `/v1/periods/{id}`                | all                |
| POST   | `/v1/periods`                     | admin              |
| POST   | `/v1/periods/{id}/close`          | supervisor         |
| POST   | `/v1/periods/{id}/request-reopen` | analyst/supervisor |
| POST   | `/v1/periods/{id}/late-data`      | analyst/supervisor |

`GET /v1/periods` mendukung filter `status` dan `limit` (1–200). `POST /v1/periods` menerima `start_date` dan `end_date` (`YYYY-MM-DD`, inklusif) serta `timezone` opsional yang harus `GMT+7` (default `GMT+7`). Periode harian memakai `start_date = end_date`; periode bulanan memakai tanggal pertama dan terakhir bulan. Periode baru berstatus `open`, `version=1`. Overlap dengan periode lain dalam organisasi yang sama, termasuk overlap parsial, ditolak `409` oleh exclusion constraint database. Semua operasi dibatasi `organization_id`; periode organisasi lain dibalas `404`.

Contoh create:

```json
POST /v1/periods
{
  "start_date": "2026-01-01",
  "end_date": "2026-01-31",
  "timezone": "GMT+7"
}
```

Contoh close:

```json
POST /v1/periods/{id}/close
{
  "note": "Semua critical/high resolved"
}
```

`POST /v1/periods/{id}/close` (supervisor) menerima body opsional `{"note":"..."}` dan menutup periode `open`/`closing`. Close ditolak `409` jika masih ada exception open severity `critical` atau `high` yang terkait periode; exception tanpa run dianggap terkait bila `opened_at` masuk rentang tanggal GMT+7 periode. Jika ada exception open `medium`/`low`, `note` wajib diisi (`400` jika kosong). Response memuat field periode + `summary` (`open_critical`, `open_high`, `open_medium`, `open_low`, `open_total`, `resolved_total`, `run_count`, `last_run_id`) dan `note`. Close berulang pada periode `closed` idempotent mengembalikan periode yang sama tanpa audit baru. Exception tidak dihapus atau diubah.

Request reopen (`POST /v1/periods/{id}/request-reopen` dengan body `{"reason":"..."}`) hanya untuk periode `closed`, membuat status `pending_reopen` + approval record `entity_type = period_reopen`, dan membalas `202` dengan field periode + `approval_id`. Approve via `/v1/approvals/{id}/approve` mengubahnya ke `open` (`reopened_at`/`reopened_by` terisi); reject mengembalikan ke `closed`. Semua tercatat di audit.

`POST /v1/periods/{id}/late-data` menilai data terlambat untuk periode asal `closed`. Body:

```json
{
  "original_financial_entry_id": "fe_01H...",
  "amount_minor": 100000,
  "direction": "in",
  "record_count": 1,
  "reason": "Data provider terlambat",
  "evidence": { "source": "provider_report" }
}
```

`original_financial_entry_id` wajib milik periode asal. Materialitas dihitung dengan `LATE_DATA_MATERIAL_AMOUNT_MINOR`, `LATE_DATA_MATERIAL_PERCENT_BPS` (1% = `100`), dan `LATE_DATA_MATERIAL_RECORD_COUNT`; gross periode memakai `payment_credit` aktif pada currency entry asal. Di bawah threshold (`material=false`) system membuat financial entry `adjustment_credit` (`direction=in`) atau `adjustment_debit` (`direction=out`) di periode `open` terbaru beserta record `prior_period_adjustments` yang tertaut ke periode/entry asal, lalu membalas `201` dengan `classification=prior_period_adjustment` dan `adjustment`. Jika material, system membuat reopen candidate (`pending_reopen` + approval `period_reopen`) tanpa adjustment dan membalas `202` dengan `classification=reopen_candidate`, `reopen.period`, dan `reopen.approval_id`. Response selalu memuat `materiality` (`amount_threshold_met`, `percent_threshold_met`, `record_threshold_met`, `material`), `original_period_id`, dan `target_period_id`. Periode/entry asal tidak diubah.

### 4.11 Report

| Method | Path                                            |
| ------ | ----------------------------------------------- |
| GET    | `/v1/reports/summary?period_id=`                |
| GET    | `/v1/reports/exceptions/aging`                  |
| GET    | `/v1/reports/settlement-variance`               |
| GET    | `/v1/reports/bank-status`                       |
| GET    | `/v1/reports/export?type=exceptions&format=csv` |

Semua report menerima filter `period_id`, `provider_account_id`, `layer` (`payment`/`settlement`/`bank`), dan `bank_account_id` untuk bank status; filter periode dibaca sebagai rentang tanggal lokal GMT+7. `GET /v1/reports/summary` mengembalikan lima angka utama (`expected_minor`, `matched_minor`, `pending_minor`, `exception_count`, `bank_awaiting_minor`), `exception_minor`, `match_rate`, `last_run` terbaru sesuai filter, dan `layers` untuk payment/settlement/bank. `GET /v1/reports/exceptions/aging` mengelompokkan exception open ke bucket `0-1d`/`1-3d`/`3-7d`/`>7d` beserta rekap severity dan layer. `GET /v1/reports/settlement-variance` menampilkan batch settlement dengan `expected_fee_minor`/`actual_fee_minor`/`variance_minor` dari evidence `FEE_DISCREPANCY`. `GET /v1/reports/bank-status` menampilkan saldo mutasi per bank account: credit, fee, return, adjustment, `net_bank_credit_minor`, `matched_minor`, dan `awaiting_minor`.

`GET /v1/reports/export?type=...&format=csv` mengekspor laporan sebagai CSV (`Content-Type: text/csv; charset=utf-8`, `Content-Disposition: attachment; filename="<type>-YYYYMMDD.csv"`). `type` yang didukung: `exceptions`, `exception-aging`, `settlement-variance`, `bank-status`; `format` wajib `csv` (default `csv`). Filter yang berlaku sama dengan report terkait; khusus `exceptions` juga menerima `status`, `severity`, dan `assignee_id`. Export exception hanya memuat kolom operasional aman (tanpa raw evidence/payload) termasuk `aging_days`, `aging_bucket`, `is_overdue`, `is_escalated`; maksimal 10.000 baris per export.

### 4.12 Audit

| Method | Path               | Role                                                      |
| ------ | ------------------ | --------------------------------------------------------- |
| GET    | `/v1/audit-events` | all (scoped org; analyst hanya entity yang boleh diakses) |

Filter: `entity_type`, `entity_id`, `actor_id`, `action`, `from`, `to`, `limit`, `cursor`.
`from`/`to` menerima RFC3339 atau `YYYY-MM-DD`. Response memakai pagination cursor:

```json
{
  "data": [
    {
      "id": "aud_01H...",
      "actor_type": "user",
      "actor_id": "usr_01H...",
      "action": "provider_account.update",
      "entity_type": "provider_account",
      "entity_id": "pa_01H...",
      "before": {},
      "after": {},
      "reason": null,
      "request_id": "req_...",
      "created_at": "2026-12-12T07:15:00Z"
    }
  ],
  "next_cursor": null
}
```

Audit event immutable: tidak ada endpoint update/delete.

### 4.13 API keys

| Method | Path                        | Role  |
| ------ | --------------------------- | ----- |
| GET    | `/v1/api-keys`              | admin |
| POST   | `/v1/api-keys`              | admin |
| POST   | `/v1/api-keys/{id}/revoke`  | admin |

Create:

```json
POST /v1/api-keys
{
  "name": "Ingestion worker",
  "role": "analyst"
}
```

Response `201` memuat plaintext key satu kali:

```json
{
  "id": "key_01H...",
  "name": "Ingestion worker",
  "role": "analyst",
  "status": "active",
  "created_at": "2026-12-12T07:15:00Z",
  "key": "fsk_..."
}
```

List dan revoke tidak pernah mengembalikan `key` atau `key_hash`. Revoke idempotent. Request API memakai `Authorization: Bearer fsk_...`. Jika cookie session dan Bearer dikirim bersamaan, session cookie dipakai.

`GET /v1/me` untuk API key mengembalikan `auth_type = "api_key"` tanpa objek `user`:

```json
{
  "auth_type": "api_key",
  "api_key": {"id": "key_01H...", "name": "Ingestion worker", "role": "analyst"},
  "organization": {"id": "org_01H...", "slug": "nus", "name": "Nusantara Demo"},
  "roles": ["analyst"]
}
```

### 4.14 Resource pendukung

| Method | Path                          | Role               |
| ------ | ----------------------------- | ------------------ |
| GET    | `/v1/payouts`                 | all                |
| POST   | `/v1/payouts`                 | analyst            |
| GET    | `/v1/payouts/{id}`            | all                |
| PATCH  | `/v1/payouts/{id}/status`     | analyst            |
| POST   | `/v1/payouts/{id}/allocate`   | analyst            |
| POST   | `/v1/payouts/{id}/return`     | analyst            |
| GET    | `/v1/settlement-batches`      | all                |
| GET    | `/v1/settlement-batches/{id}` | all                |
| GET    | `/v1/bank-statements`         | all                |
| GET    | `/v1/bank-statements/{id}`    | all                |
| GET    | `/v1/bank-statement-entries`  | all                |
| GET    | `/v1/bank-entries`            | all                |
| GET    | `/v1/bank-entries/{id}`       | all                |
| PATCH  | `/v1/bank-entries/{id}`       | analyst            |
| GET    | `/v1/bank-accounts/{id}/bank-summary` | all        |
| GET    | `/v1/reserve-balances`        | all                |
| GET    | `/v1/reserve-movements`       | all                |
| POST   | `/v1/reserve-reconciliations` | analyst/supervisor |
| GET    | `/v1/approvals`               | supervisor         |
| GET    | `/v1/approvals/{id}`          | supervisor         |
| GET    | `/v1/rules`                   | all                |
| POST   | `/v1/rules`                   | supervisor/admin   |
| PATCH  | `/v1/rules/{id}`              | supervisor/admin   |
| GET    | `/v1/expected-windows`        | all                |
| POST   | `/v1/expected-windows`        | supervisor/admin   |
| PATCH  | `/v1/expected-windows/{id}`   | supervisor/admin   |
| GET    | `/v1/users`                   | admin              |
| POST   | `/v1/users`                   | admin              |
| PATCH  | `/v1/users/{id}`              | admin              |
| GET    | `/v1/roles`                   | admin              |
| POST   | `/v1/provider-sync`           | analyst/supervisor |

Catatan: endpoint ini adalah read/write model untuk dashboard dan admin. Resource worker-only tidak diekspos langsung. `/v1/approvals` bisa difilter `entity_type` (`exception`/`manual_match`/`period_reopen`) dan `status`.

`GET /v1/reserve-balances` mengembalikan saldo kumulatif reserve per provider account dan currency sampai `as_of`. `GET /v1/reserve-movements` menampilkan ledger movement dengan traceability ke financial entry, source entry (chargeback/refund), dan hold yang dipakai release/application. `POST /v1/reserve-reconciliations` membandingkan saldo internal dengan saldo laporan provider; selisih membuat exception `reserve_mismatch`.

### 4.15 Payout

`POST /v1/payouts` membuat payout Alpha dari `settlement_batch_id` atau payout Beta tanpa batch dengan `amount_minor` eksplisit. `Idempotency-Key` wajib. Payout Alpha memakai formula net settlement dikurangi reserve hold, ditambah release/application dan carry-forward. Setiap payout membuat satu `financial_entries` tipe `payout_debit` dan menautkan reserve movement batch ke `payout_id`. `PATCH /v1/payouts/{id}/status` memakai transisi kamus status; `paid_at` diisi otomatis saat status menjadi `paid_out`.

```json
POST /v1/payouts
{
  "provider_account_id": "pa_01H...",
  "bank_account_id": "ba_01H...",
  "settlement_batch_id": "sb_01H...",
  "payout_ref": "PO-2026-01-001",
  "currency": "IDR",
  "occurred_at": "2026-01-31T00:00:00Z",
  "source": "report"
}
```

Payout Beta memakai bentuk yang sama tanpa `settlement_batch_id` dan wajib membawa `amount_minor`. Formula yang menghasilkan nominal tidak positif ditolak `422`; nilai tersebut dicatat sebagai carry-forward, bukan payout negatif.

Payout Alpha otomatis dialokasikan penuh ke batch-nya. Payout Beta dimulai `unallocated` dan membuka exception `unallocated_payout`. `POST /v1/payouts/{id}/allocate` menerima `target_type` (`provider_transaction` atau `settlement_batch`), `target_id`, `amount_minor`, dan `reason`. Alokasi parsial diperbolehkan selama total alokasi aktif tidak melebihi nominal payout; alokasi ke provider transaction juga dibatasi nominal transaksi. Saat alokasi penuh, exception suspense ditutup. `GET /v1/payouts/{id}` mengembalikan payout beserta daftar alokasinya.

`POST /v1/payouts/{id}/return` mencatat payout yang dikembalikan bank. Jika `bank_entry_id` tidak dikirim, sistem membuat `bank_return_debit` manual. Payout asal tidak dihapus. Return penuh mengubah status menjadi `returned`, me-reverse bank match aktif, dan membuka kembali statement entry. Return parsial membuka exception `payout_partial_return`. Return menambah carry-forward positif karena provider masih berutang kepada merchant. `Idempotency-Key` wajib.

Carry-forward disimpan sebagai ledger movement signed per provider account dan currency. Payout berikutnya menyerap saldo secara otomatis. Formula yang tidak positif dicatat sebagai carry-forward negatif dan tidak membuat payout atau bank credit negatif.

`GET /v1/bank-entries` menampilkan ledger bank-side dengan filter rekening, tipe, status, dan tanggal efektif. `GET /v1/bank-accounts/{id}/bank-summary` menghitung `bank_credit`, `bank_fee_debit`, `bank_return_debit`, dan adjustment dalam rentang tanggal, lalu mengembalikan `net_bank_credit`. Matching bank baru menulis `bank_matches.payout_id`; match lama berbasis `financial_entry_id` tetap dihitung sebagai sisa payout agar tidak double match.

`PATCH /v1/bank-entries/{id}` mengklasifikasikan entry keluar menjadi `bank_fee_debit`, `bank_return_debit`, atau adjustment. Tipe wajib cocok dengan arah entry, entry yang sudah matched tidak boleh direklasifikasi, dan reklasifikasi menjadi `bank_return_debit` wajib membawa `payout_id` yang valid. Reklasifikasi return memanggil alur payout return sehingga status payout, bank match, dan carry-forward ikut berubah. Alasan perubahan dicatat di audit.

Saat import bank, sistem membandingkan `balance_minor` berurutan. Selisih membuat exception `bank_balance_mismatch` sekali per statement dan currency tanpa mengubah data. `effective_date` tetap memakai `value_date`, fallback `booking_date`; keduanya disimpan.

```json
POST /v1/reserve-reconciliations
{
  "provider_account_id": "pa_01H...",
  "currency": "IDR",
  "reported_balance_minor": 40000,
  "as_of": "2026-01-31"
}
```

Response `200`:

```json
{
  "provider_account_id": "pa_01H...",
  "currency": "IDR",
  "as_of": "2026-01-31",
  "internal_balance_minor": 50000,
  "reported_balance_minor": 40000,
  "variance_minor": 10000,
  "matched": false,
  "exception_id": "exc_01H..."
}
```

Exception yang sudah open untuk provider account yang sama tidak dibuat ulang saat rekonsiliasi diulang.

`POST /v1/provider-sync` menerima `provider_account_id`, menulis outbox `provider.sync.requested`, dan mengembalikan `202`. Worker menjalankan adapter sintetis deterministik; sync berulang idempotent karena memakai event ID deterministik. Tidak ada network call ke provider nyata.

Expected window dan matching rule juga versioned. POST membuat versi baru. PATCH hanya menerima `status` dan, untuk window, `effective_to`; perubahan nilai lain ditolak `409 STATE_CONFLICT`.

```json
POST /v1/expected-windows
{
  "provider_account_id": "pa_01H...",
  "payment_method": "va",
  "window_days": 2,
  "effective_from": "2026-12-12"
}
```

Response `201` memuat `version`. Hanya satu window `active` per provider/method. `effective_from` versi baru harus hari ini (GMT+7) karena versi lama langsung dinonaktifkan.

```json
POST /v1/rules
{
  "layer": "payment",
  "name": "Reference match",
  "priority": 1,
  "match_type": "exact",
  "tolerance_minor": 0,
  "conditions": [
    {"field": "merchant_order_ref", "operator": "eq", "value": "ORD-1001"}
  ]
}
```

Operator conditions yang didukung: `eq`, `neq`, `in`, `contains`, `starts_with`, `gte`, `lte`, `abs_diff_lte`. Satu versi `active` per `(layer, name)`. Priority harus unik di antara rule `active` pada layer yang sama.

### 4.15 Health

| Method | Path       |
| ------ | ---------- |
| GET    | `/healthz` |
| GET    | `/readyz`  |

## 5. Contoh response

### Exception

```json
{
  "id": "exc_01H...",
  "layer": "bank",
  "type": "unallocated_payout",
  "reason_code": "UNALLOCATED_PAYOUT",
  "severity": "high",
  "status": "in_review",
  "amount_minor": 1500000,
  "currency": "IDR",
  "assignee": { "id": "usr_01H...", "name": "Sari" },
  "opened_at": "2026-12-07T07:15:00Z",
  "due_at": "2026-12-10T07:15:00Z",
  "evidence": {
    "payout_id": "po_01H...",
    "candidate_count": 40
  }
}
```

### Run summary

```json
{
  "run_id": "run_01H...",
  "period_id": "per_01H...",
  "status": "completed",
  "match_rate": 94.8,
  "exception_count": 23,
  "started_at": "2026-12-07T07:10:00Z",
  "finished_at": "2026-12-07T07:15:00Z"
}
```

## 6. Idempotency

- Header `Idempotency-Key` wajib untuk create/action yang mengubah uang.
- Key sama + payload sama → response pertama.
- Key sama + payload beda → `409 IDEMPOTENCY_CONFLICT`.
- TTL 24 jam (contoh).
- Webhook memakai event ID provider, bukan idempotency key API.

## 7. Rate limit, CORS, dan CSRF

- Login: 5 percobaan/menit per IP+akun; `429 RATE_LIMITED` dengan `Retry-After`.
- Request API terautentikasi: default 600 request/menit per user atau API key (`API_RATE_LIMIT_PER_MINUTE`, 0 menonaktifkan), burst dibatasi; `429` dengan `Retry-After`.
- Upload file punya batas ukuran terpisah (`IMPORT_MAX_BYTES`).
- Direct API hanya mengizinkan origin di `ALLOWED_ORIGINS` (CORS allowlist + credentials); production mewajibkan `ALLOWED_ORIGINS`.
- Mutasi (`POST`/`PUT`/`PATCH`/`DELETE`) dengan Origin di luar allowlist ditolak `403`; mutasi cookie-session tanpa header `Origin` ditolak `403` (CSRF). Request tanpa cookie (mis. login/curl/webhook bertanda tangan) atau bearer API key tidak wajib Origin.
- `TRUSTED_PROXIES` berisi IP/CIDR proxy yang dipercaya untuk `X-Forwarded-For`/`X-Real-IP`; jika kosong, forwarded headers diabaikan dan `ClientIP` memakai remote address.

## 8. OpenAPI

Spesifikasi mesin ada di [`api/openapi.yaml`](../api/openapi.yaml) dan divalidasi dengan `make openapi-lint`. Kontrak ini dibekukan untuk dashboard (FST-87): `make openapi-lint` juga memeriksa bahwa seluruh route `/v1` di router tercakup di spec, dan tipe TypeScript digenerate dari spec ke `dashboard/src/api/schema.d.ts` dengan `cd dashboard && npm run api:generate`. Jangan menulis ulang tipe API secara manual. Dokumen ini tetap menjadi kontrak perilaku naratif.

## 9. Open questions

- Format error detail untuk field array.
- Apakah bulk endpoint diperlukan di v1.
- Format export CSV final.
- Versi API dan strategi deprecation.
