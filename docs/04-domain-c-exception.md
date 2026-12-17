# Domain C — Exception Lifecycle & Operational Policy

> Status: draft
> Depends on: Domain A, Domain B
> Feeds: Domain D, BRD, PRD, SRS

## C.0 Tujuan

Dokumen ini menjawab:

> **Kapan selisih masih wajar, kapan menjadi masalah, siapa yang memutuskan, dan kapan kasus boleh ditutup?**

Fokusnya bukan matching, tetapi **apa yang terjadi setelah matching menemukan selisih**.

## C.1 Pending vs exception

| Kondisi                                                    | Status                      | Tindakan                                      |
| ---------------------------------------------------------- | --------------------------- | --------------------------------------------- |
| Masih dalam expected window                                | **Pending**                 | Tidak ada tindakan; pantau                    |
| Melewati expected window                                   | **Exception**               | Masuk antrean investigasi                     |
| Melanggar aturan keras (nominal beda, duplikat, cross-org) | **Exception**               | Langsung masuk antrean                        |
| Selisih di bawah toleransi                                 | **Matched dengan variance** | Bisa auto-accept atau approval, sesuai policy |

**Expected window** diatur per provider/payment method, bukan hardcode T+1. Contoh:

| Provider | Metode | Window contoh |
| -------- | ------ | ------------- |
| Alpha    | VA     | T+2           |
| Alpha    | Card   | T+3           |
| Beta     | QRIS   | T+1           |
| Beta     | VA     | T+2           |

Window adalah konfigurasi, bukan kode. Window punya versi dan `effective_from`/`effective_to`; perubahan tidak retroaktif.

## C.2 Exception lifecycle

```
Open → Assigned → In review → Pending approval → Resolved → Closed
                                                              │
                                                              └── Reopened → In review
```

| Status             | Arti                                            |
| ------------------ | ----------------------------------------------- |
| `open`             | Baru dibuat, belum ada PIC                      |
| `assigned`         | Sudah ada PIC                                   |
| `in_review`        | Sedang diinvestigasi                            |
| `pending_approval` | Menunggu supervisor                             |
| `resolved`         | Sudah ada keputusan                             |
| `closed`           | Selesai dan terkunci                            |
| `reopened`         | Transien setelah reopen; kembali ke `in_review` |

## C.3 Reason codes

| Code                       | Arti                                           | Lapisan            |
| -------------------------- | ---------------------------------------------- | ------------------ |
| `MISSING_INTERNAL_RECORD`  | Provider punya transaksi, internal tidak       | Payment            |
| `MISSING_PROVIDER_RECORD`  | Internal punya tagihan, provider tidak         | Payment            |
| `AMOUNT_MISMATCH`          | Nominal berbeda di luar toleransi              | Payment/settlement |
| `CURRENCY_MISMATCH`        | Currency berbeda                               | Payment            |
| `DUPLICATE_TRANSACTION`    | Transaksi yang sama tercatat lebih dari sekali | Payment            |
| `LATE_SETTLEMENT`          | Settlement melewati window                     | Settlement         |
| `MISSING_PAYOUT`           | Payout dilaporkan, bank belum menerima         | Bank               |
| `PAYOUT_MISMATCH`          | Nominal payout berbeda dari bank credit        | Bank               |
| `FEE_DISCREPANCY`          | Fee di luar fee schedule/toleransi             | Settlement         |
| `UNKNOWN_ADJUSTMENT`       | Adjustment tanpa penjelasan                    | Settlement         |
| `UNALLOCATED_PAYOUT`       | Payout belum bisa dialokasikan                 | Payout             |
| `OVERPAYMENT`              | Total pembayaran melebihi tagihan              | Payment            |
| `UNDERPAYMENT`             | Pembayaran kurang dan tidak dilunasi           | Payment            |
| `BANK_FEE`                 | Selisih karena biaya bank                      | Bank               |
| `RESERVE_BALANCE_MISMATCH` | Saldo reserve tidak cocok                      | Settlement         |
| `NEGATIVE_RESERVE`         | Saldo reserve minus                            | Settlement         |
| `PAYOUT_RETURNED`          | Payout dikembalikan bank                       | Bank               |
| `PERIOD_CLOSED_ADJUSTMENT` | Koreksi setelah periode ditutup                | Period             |
| `RULE_CONFLICT`            | Dua rule/dua kandidat bertentangan             | Matching           |
| `STALE_ATTEMPT`            | Attempt tidak final melewati batas waktu       | Payment            |

## C.4 Severity

| Severity   | Kriteria contoh                                             | SLA contoh    |
| ---------- | ----------------------------------------------------------- | ------------- |
| `critical` | Potensi kerugian besar, double payment, payout besar hilang | 1 hari kerja  |
| `high`     | Amount mismatch, missing provider, unallocated payout       | 3 hari kerja  |
| `medium`   | Fee discrepancy, late settlement, bank fee                  | 5 hari kerja  |
| `low`      | Selisih pembulatan, variance kecil                          | 10 hari kerja |

Severity harus bisa dihitung dari nominal, tipe, dan umur. SLA adalah target, bukan jaminan.

Catatan implementasi Sprint 10: katalog reason code berada di
`internal/domain/exception_catalog.go`. Severity awal dihitung dari default
reason, override nominal (`EXCEPTION_CRITICAL_AMOUNT_MINOR` dan
`EXCEPTION_HIGH_AMOUNT_MINOR`), dan eskalasi umur melewati SLA. `due_at`
memakai hari kerja GMT+7 dan diisi di semua jalur pembuatan exception. Exception
window-based tidak dibuat sebelum window berakhir (`ErrPendingWindow`); kode
legacy tetap ada agar histori aman.

Flag turunan exception: `aging_days` dan `aging_bucket`
(`0-1d`/`1-3d`/`3-7d`/`>7d`) dihitung dari `opened_at` sampai
`resolved_at`/`closed_at` atau waktu sekarang; `is_overdue` membandingkan
`due_at` dengan waktu penyelesaian tersebut; `is_escalated` aktif untuk
exception yang belum `resolved`/`closed` bila overdue atau severity `critical`.

## C.5 Assignment

- Exception baru masuk antrean `open`.
- Analyst mengambil atau supervisor meng-assign.
- Satu exception punya satu PIC aktif.
- Reassignment dicatat di audit.
- Analyst melihat exception unassigned + assigned ke dirinya; tidak melihat milik analyst lain. Supervisor melihat semua dalam organisasi.

Catatan implementasi: `POST /v1/exceptions/{id}/assign` menerima
`assignee_id` (opsional untuk self-assign) dan `note`. Analyst hanya boleh
self-assign; supervisor dapat assign/reassign ke user `analyst`/`supervisor`
aktif dalam organisasi. Assignment mengubah status ke `assigned` dan menulis
action `assign` serta audit `exception.assign` dengan before/after. Assign ke PIC
yang sama pada status `assigned`/`in_review` bersifat idempotent tanpa action
atau audit baru. Exception `pending_approval`/`resolved`/`closed` ditolak `409`.

## C.6 Resolution types

| Resolution        | Arti                                       | Butuh approval?            |
| ----------------- | ------------------------------------------ | -------------------------- |
| `auto_matched`    | Sistem sudah cocok                         | Tidak                      |
| `manual_match`    | Analyst mencocokkan manual                 | Ya, di atas threshold      |
| `accept_variance` | Menerima selisih                           | Ya, di atas toleransi      |
| `refund`          | Mengembalikan dana                         | Ya                         |
| `write_off`       | Menghapus nilai dari pembukuan operasional | Ya                         |
| `adjustment`      | Mencatat koreksi                           | Ya, jika mengubah nilai    |
| `no_action`       | Tidak ada tindakan, dengan alasan          | Ya, jika menutup exception |
| `reopen_period`   | Membuka periode                            | Ya, supervisor             |
| `escalate`        | Naik ke supervisor/provider                | Tidak                      |

Catatan casing: resolution type memakai lowercase snake_case; reason code memakai UPPERCASE.

Aturan:

1. Resolution selalu punya reason code, catatan, actor (user/system), timestamp.
2. Evidence/reference disimpan jika relevan.
3. Resolution tidak mengubah nilai asli; ia menambah decision/adjustment.
4. `Force match` yang mengubah angka tanpa jejak tidak diperbolehkan.
5. Resolution yang butuh approval tidak bisa ditutup sebelum approval.

Catatan implementasi Sprint 10: `POST /v1/exceptions/{id}/actions` menerima
`resolution_type`, `reason_code`, `note`, dan `evidence`. Resolution type wajib
lowercase snake_case; variasi `force_match` ditolak `422`. Reason code wajib
terdaftar di katalog; note wajib; evidence wajib berupa object JSON non-kosong
untuk resolution yang menutup exception. Approval matrix memakai
`MANUAL_MATCH_APPROVAL_THRESHOLD_MINOR` (manual match di atas threshold) dan
`EXCEPTION_VARIANCE_TOLERANCE_MINOR` (accept variance di atas toleransi); refund,
write-off, adjustment, no-action, dan reopen period selalu butuh approval.
Resolution yang butuh approval membuat record `approvals` (`entity_type=exception`)
dan status `pending_approval` tanpa menutup exception. Resolution tanpa approval
menutup exception (`resolved_at` + `closed_at`) atau `escalate` memindahkan ke
`in_review`. Amount dan `evidence` asli tidak diubah; resolution disimpan di
`resolution_*`, action, dan audit. Exception `pending_approval`/`resolved`/`closed`
tidak bisa di-resolve ulang (`409`).

## C.7 Approval matrix

| Tindakan                               | Approver              |
| -------------------------------------- | --------------------- |
| Accept variance ≤ toleransi            | System/auto           |
| Accept variance > toleransi            | Supervisor            |
| Manual match di atas threshold nominal | Supervisor            |
| Write-off semua nominal                | Supervisor            |
| Refund/overpayment resolution          | Supervisor            |
| Reopen periode                         | Supervisor            |
| Override rule                          | Supervisor            |
| Perubahan konfigurasi provider         | Administrator + audit |

Threshold dan toleransi adalah konfigurasi, bukan hardcode.

Approval record memakai `entity_type`/`entity_id`, sehingga bisa menempel ke exception, manual match di atas threshold, atau period reopen.

Catatan implementasi Sprint 10: endpoint `GET /v1/approvals` dan
`GET /v1/approvals/{id}` (supervisor) membaca approval yang bisa difilter
`entity_type`/`status`. `POST /v1/approvals/{id}/approve|reject` bersifat
generik dan men-dispatch berdasarkan `entity_type`: `manual_match` memakai
alur allocation yang sudah ada, `exception` menerapkan resolution atau reopen,
dan `period_reopen` memulihkan periode. Approval yang sudah diputuskan ditolak
`409`. Keputusan approval menulis audit `approval.decide` dan audit/action pada
entity terkait.

## C.8 Closure

Exception boleh `closed` jika:

1. Ada resolution yang sah.
2. Ada reason code dan catatan.
3. Approval lengkap jika diperlukan.
4. Related financial entries sudah tercatat.
5. Tidak ada sub-exception yang masih terbuka.
6. Audit event tercatat.

Exception tidak boleh ditutup hanya karena "sudah lama".

## C.9 Reopen

- Reopen karena bukti baru, data terlambat, atau koreksi provider.
- Butuh approval supervisor.
- Status lama disimpan; reopen adalah event baru.
- Hasil rekonsiliasi lama tidak dihapus.
- Jika periode sudah closed, reopen periode mengikuti Domain D.

Catatan implementasi: `POST /v1/exceptions/{id}/reopen` (supervisor) menerima
`reason` dan `evidence` opsional, lalu membuat approval `entity_type=exception`
tanpa mengubah status exception. Approve memulihkan exception ke `reopened`
dengan `resolved_at`/`closed_at`/resolution dikosongkan; reject
mempertahankan status resolved/closed. Before/after action dan audit lama tidak
dihapus. `POST /v1/exceptions/{id}/request-approval` (analyst/supervisor) memakai
payload resolution yang sama dengan `/actions` tetapi selalu membuat approval
pending, termasuk untuk resolution yang biasanya tidak butuh approval.

## C.10 Audit

Setiap perubahan menyimpan:

- `actor_type` + `actor_id` (system/user),
- timestamp,
- action,
- before/after,
- reason,
- evidence,
- approval reference,
- run/rule version terkait.

Audit tidak bisa dihapus oleh user biasa.

## C.11 Acceptance scenarios

|  No | Skenario                          | Hasil                              |
| --: | --------------------------------- | ---------------------------------- |
|   1 | Masih dalam window                | Pending, bukan exception           |
|   2 | Melewati window                   | Exception                          |
|   3 | Amount mismatch di atas toleransi | Exception, tidak auto-match        |
|   4 | Overpayment                       | Exception + refund candidate       |
|   5 | Unallocated payout                | Exception                          |
|   6 | Fee discrepancy                   | Exception                          |
|   7 | Resolution butuh approval         | Tidak bisa closed sebelum approval |
|   8 | Closure tanpa evidence            | Ditolak                            |
|   9 | Reopen                            | History aman, approval tercatat    |
|  10 | SLA lewat                         | Eskalasi/flag                      |
|  11 | Cross-org access                  | Ditolak                            |
|  12 | Manual match di atas threshold    | Butuh approval                     |
|  13 | Write-off                         | Butuh approval + audit             |
|  14 | Rule conflict                     | Exception                          |
|  15 | Stale attempt                     | Exception                          |

## C.12 Keputusan

| Keputusan                                       | Status   |
| ----------------------------------------------- | -------- |
| Pending window configurable per provider/method | Accepted |
| Exception lifecycle dengan approval             | Accepted |
| Reason code terstandar                          | Accepted |
| Severity + SLA example                          | Accepted |
| Resolution tidak mengubah nilai asli            | Accepted |
| Closure butuh evidence/approval                 | Accepted |
| Reopen butuh approval dan menyimpan history     | Accepted |
| Audit immutable                                 | Accepted |

## C.13 Open items

- Threshold nominal final per organisasi → BRD/PRD.
- SLA final → PRD.
- Daftar reason code final → SRS.
- Integrasi notifikasi/eskalasi → PRD.
- Policy write-off → BRD.
- Escalation ke provider → future.
