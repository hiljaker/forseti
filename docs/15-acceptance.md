# Acceptance Scenarios — FORSETTI v1

> Status: draft
> Depends on: BRD, PRD, SRS, Domain A–E
> Feeds: implementation, QA

## 1. Cara pakai

- Setiap skenario punya ID `AC-xxx`.
- Setiap skenario merujuk requirement SRS/BR.
- Skenario otomatis diprioritaskan; manual untuk UI/observability.
- Dataset memakai fixture sintetis.
- Definisi lulus: hasil sesuai expected + audit/metric tercatat.

## 2. Definition of done

Sebuah skenario dianggap lulus jika:

1. Hasil sesuai expected.
2. Tidak ada efek samping yang tidak diinginkan.
3. Audit event tercatat.
4. Tidak ada cross-org leak.
5. Error path menghasilkan pesan yang jelas.
6. Test otomatis tersedia (kecuali UI/manual).

## 3. Ingestion

| ID     | Skenario                                                             | Expected                                                          | Trace       |
| ------ | -------------------------------------------------------------------- | ----------------------------------------------------------------- | ----------- |
| AC-001 | Create expected payment via API dua kali dengan idempotency key sama | Hanya satu expected payment                                       | ING-001     |
| AC-002 | Upload file CSV yang sama dua kali                                   | Tidak ada duplikasi record                                        | ING-007     |
| AC-003 | File berisi 3 baris invalid dari 100                                 | 97 valid diterima, 3 quarantine, status `completed_with_errors`   | ING-008/009 |
| AC-004 | Upload file koreksi dengan isi berbeda                               | Versi baru, link ke file lama                                     | ING-007     |
| AC-005 | Webhook event sama dikirim 3 kali                                    | Satu event diproses, delivery count 3                             | ING-005/007 |
| AC-006 | Webhook dengan signature invalid                                     | Ditolak, dicatat                                                  | ING-005     |
| AC-007 | Event datang tidak berurutan                                         | State tidak regress; event lama disimpan                          | IDN-010     |
| AC-008 | Cek asal normalized record                                           | Bisa dilacak ke file/baris/webhook, termasuk bank statement entry | ING-006     |

## 4. Identity dan lifecycle

| ID     | Skenario                                         | Expected                                         | Trace        |
| ------ | ------------------------------------------------ | ------------------------------------------------ | ------------ |
| AC-009 | Satu tagihan, satu attempt, satu transaksi       | Match, satu allocation                           | IDN-003..008 |
| AC-010 | Percobaan pertama gagal, percobaan kedua sukses  | Dua attempt, satu sukses, `retry_of` terisi      | IDN-004      |
| AC-011 | Failed attempt                                   | Tersimpan, tidak ada financial entry             | IDN-004      |
| AC-012 | Dua transaksi memakai `order_id` sama            | Tidak dedup by `order_id`; dua attempt/transaksi | IDN-002      |
| AC-013 | Refund                                           | Modification baru, linked ke transaksi asal      | IDN-006      |
| AC-014 | Authorization, capture, settlement berbeda waktu | Tiga sumbu status terpisah                       | IDN-009      |
| AC-015 | Dua pembayaran sukses untuk satu tagihan         | Overpayment exception                            | MAT-005      |
| AC-016 | Pembayaran sebagian dua kali                     | Allocation 400k + 600k, status paid              | IDN-008      |

## 5. Payment matching

| ID     | Skenario                                   | Expected                               | Trace   |
| ------ | ------------------------------------------ | -------------------------------------- | ------- |
| AC-017 | Referensi, account, nominal, currency sama | Deterministic match                    | MAT-001 |
| AC-018 | Tiga pembayaran → satu provider entry      | Group match + allocation               | MAT-002 |
| AC-019 | Tidak ada referensi, nominal/tanggal dekat | Kandidat, tidak auto-match             | MAT-003 |
| AC-020 | Nominal berbeda di atas toleransi          | Exception amount mismatch              | MAT-004 |
| AC-021 | Currency berbeda                           | Exception currency mismatch            | MAT-001 |
| AC-022 | Match lintas organisasi                    | Ditolak                                | MAT-010 |
| AC-023 | Allocation melebihi nominal                | Ditolak/exception                      | MAT-005 |
| AC-024 | Manual match                               | Evidence + actor + approval jika perlu | MAT-008 |

## 6. Settlement, fee, reserve

| ID     | Skenario                               | Expected                                                                | Trace        |
| ------ | -------------------------------------- | ----------------------------------------------------------------------- | ------------ |
| AC-025 | Gross 1.000.000, fee 25.000, VAT 2.750 | Net settlement 972.250                                                  | SET-001..003 |
| AC-026 | Alpha fee at settlement                | Net 972.250, payout 972.250                                             | SET-004      |
| AC-027 | Beta fee at payout + reserve           | Net 972.250; reserve 50.000; payout 922.250                             | SET-004/007  |
| AC-028 | Fee aktual 27.500 vs expected 25.000   | Exception fee discrepancy                                               | SET-005      |
| AC-029 | VAT dan PPh                            | VAT dari fee; PPh dari basis konfigurasi; entry terpisah; PPh 0 di base | SET-003      |
| AC-030 | Reserve hold 5% gross                  | Payout berkurang 50.000                                                 | SET-006/007  |
| AC-031 | Reserve release setelah 90 hari        | Payout berikutnya bertambah                                             | SET-008      |
| AC-032 | Chargeback ditutup reserve             | Reserve application, payout effect 0                                    | SET-009      |
| AC-033 | Saldo reserve beda dari laporan        | Exception reserve mismatch                                              | SET-010      |
| AC-034 | Application melebihi saldo             | Negative reserve + exception                                            | SET-010      |

## 7. Payout dan bank

| ID     | Skenario                                | Expected                                                                | Trace           |
| ------ | --------------------------------------- | ----------------------------------------------------------------------- | --------------- |
| AC-035 | Alpha batch → payout                    | Payout linked ke batch                                                  | PAY-001         |
| AC-036 | Beta payout tanpa line-link             | Unallocated/suspense                                                    | PAY-003         |
| AC-037 | Payout dialokasikan ke banyak transaksi | Allocation total ≤ payout                                               | PAY-002/008     |
| AC-038 | Payout dikembalikan bank                | `bank_return_debit`, status returned, bank reopen                       | PAY-004/BNK-007 |
| AC-039 | Net settlement negatif                  | `carry_forward_minor` negatif mengurangi payout berikutnya/reserve draw | PAY-005         |
| AC-040 | Payout dan bank entry exact             | Bank match                                                              | BNK-002         |
| AC-041 | Bank fee 5.000                          | Fee entry terpisah; net_bank_credit = gross - fee                       | BNK-004         |
| AC-042 | Bank credit tidak ditemukan             | Awaiting → exception                                                    | BNK-006         |
| AC-043 | Satu bank entry menutup dua payout      | Many-to-one match                                                       | BNK-003         |
| AC-044 | Value date beda dari booking date       | Memakai `effective_date = value_date`                                   | BNK-005         |

## 8. Exception

| ID     | Skenario                          | Expected                 | Trace   |
| ------ | --------------------------------- | ------------------------ | ------- |
| AC-045 | Masih dalam window                | Pending, bukan exception | EXC-001 |
| AC-046 | Melewati window                   | Exception                | EXC-001 |
| AC-047 | Assign exception                  | PIC tercatat             | EXC-003 |
| AC-048 | Resolusi manual                   | Reason, evidence, actor  | EXC-005 |
| AC-049 | Accept variance di atas toleransi | Butuh approval           | EXC-006 |
| AC-050 | Close tanpa evidence              | Ditolak                  | EXC-007 |
| AC-051 | Reopen                            | Approval + history aman  | EXC-008 |
| AC-052 | SLA lewat                         | Aging/flag               | EXC-009 |

## 9. Period dan rerun

| ID     | Skenario                                             | Expected                                 | Trace       |
| ------ | ---------------------------------------------------- | ---------------------------------------- | ----------- |
| AC-053 | Close dengan critical exception                      | Ditolak                                  | PER-002     |
| AC-054 | Close dengan semua critical/high resolved            | Berhasil                                 | PER-002     |
| AC-055 | Close dua kali                                       | Idempotent                               | PER-002     |
| AC-056 | Data terlambat Rp100.000 (< threshold) setelah close | Prior-period adjustment                  | PER-004     |
| AC-057 | Reopen request tanpa approval                        | Tetap `pending_reopen`; tidak diterapkan | PER-003     |
| AC-058 | Rerun                                                | Run baru, run lama aman                  | PER-005/006 |
| AC-059 | Rule version berubah                                 | Hasil lama tidak berubah                 | PER-007     |
| AC-060 | Periode overlap parsial (1–31 Jan vs 15 Jan–15 Feb)  | Ditolak                                  | PER-008     |

## 10. Security, audit, reporting

| ID     | Skenario                        | Expected                      | Trace       |
| ------ | ------------------------------- | ----------------------------- | ----------- |
| AC-061 | Analyst mencoba approve         | Ditolak                       | SEC-002     |
| AC-062 | Admin mencoba resolve finansial | Ditolak                       | SEC-002     |
| AC-063 | User org A mengakses org B      | Ditolak                       | SEC-003     |
| AC-064 | Rate limit                      | 429                           | SEC-007     |
| AC-065 | Audit filter                    | Hasil sesuai filter           | AUD-003     |
| AC-066 | Audit dihapus user biasa        | Ditolak                       | AUD-002     |
| AC-067 | Dashboard lima angka            | Konsisten dengan run terakhir | RPT-001/005 |
| AC-068 | Exception aging                 | Bucket benar                  | RPT-002     |
| AC-069 | Export CSV                      | File valid                    | RPT-003     |
| AC-070 | Laporan filter provider/periode | Hasil sesuai                  | RPT-004     |

## 11. Non-functional, ops, dan gap P0

| ID     | Skenario                                                 | Expected                                                                                   | Trace           |
| ------ | -------------------------------------------------------- | ------------------------------------------------------------------------------------------ | --------------- |
| AC-071 | Data terlambat material (≥ threshold) setelah close      | Reopen candidate + approval                                                                | PER-004         |
| AC-072 | Load test 100k record                                    | Rekonsiliasi ≤ 5 menit                                                                     | NFR-001/BR-016  |
| AC-073 | `docker compose up`                                      | API/worker/DB/queue/storage sehat                                                          | BR-017          |
| AC-074 | Observability                                            | Log, metric, trace, health tersedia                                                        | BR-018          |
| AC-075 | Fixture demo                                             | Tidak ada PII nyata                                                                        | BR-019          |
| AC-076 | Dokumentasi v1                                           | Semua dokumen ada dan saling merujuk                                                       | BR-020          |
| AC-077 | Akses tanpa login                                        | 401                                                                                        | SEC-001         |
| AC-078 | Secret di repo                                           | Tidak ditemukan                                                                            | SEC-005         |
| AC-079 | PII di raw payload                                       | Diredaksi                                                                                  | SEC-008         |
| AC-080 | Provider sync simulasi                                   | Data tersinkron, idempotent                                                                | ING-011         |
| AC-081 | File melebihi batas/encoding salah                       | Ditolak dengan pesan jelas                                                                 | ING-012         |
| AC-082 | Run menyimpan input snapshot                             | Snapshot + rule version tersimpan                                                          | MAT-009         |
| AC-083 | Periode harian dan reporting bulanan                     | Keduanya berfungsi                                                                         | PER-001         |
| AC-084 | Sanity check saldo statement                             | Mismatch ditandai                                                                          | BNK-008         |
| AC-085 | Analyst melihat audit                                    | Diizinkan, scoped ke org                                                                   | AUD-003         |
| AC-086 | Payment/settlement/bank memakai tanggal efektif berbeda  | Masing-masing masuk periode yang benar                                                     | PER-001         |
| AC-087 | `value_date` kosong, `booking_date` ada                  | `effective_date = booking_date`; tanggal asli tersimpan                                    | BNK-005         |
| AC-088 | Supervisor mengubah rule/window                          | Diizinkan, audit + rule version                                                            | FR-030/SEC-002  |
| AC-089 | Raw source diubah/dihapus                                | Ditolak; immutable                                                                         | ING-006/BR-005  |
| AC-090 | Retensi raw/audit lewat batas                            | Dibersihkan sesuai policy; audit tetap                                                     | SEC-008/BR-019  |
| AC-091 | Enkripsi in transit/at rest                              | TLS aktif; storage terenkripsi/config                                                      | SEC-004         |
| AC-092 | Admin mengubah organization                              | Diizinkan, audit                                                                           | F-003/BR-013    |
| AC-093 | Materialitas tepat di threshold (≥), 1% gross, 10 record | Reopen candidate/approval                                                                  | PER-004         |
| AC-094 | Cross-org bank entry/approval/run input                  | Ditolak                                                                                    | SEC-003         |
| AC-095 | Admin melihat data finansial                             | Read-only; tidak bisa resolve                                                              | PRD §7          |
| AC-096 | Analyst melihat exception                                | Unassigned + assigned ke dirinya; bukan milik analyst lain                                 | PRD §7/C.5      |
| AC-097 | PPh diaktifkan (rate > 0)                                | Entry PPh terpisah dari basis konfigurasi                                                  | SET-003         |
| AC-098 | Manual match di atas threshold                           | Allocation `pending_approval`; approval `entity_type=manual_match`; active setelah approve | EXC-006         |
| AC-099 | Period reopen                                            | Request reopen → `pending_reopen` + approval; approve → `open`                             | PER-003/EXC-006 |
| AC-100 | Admin create expected payment/import                     | Ditolak (403)                                                                              | PRD §7/D-083    |
| AC-101 | Email sama di dua organisasi                             | Login memakai `organization_slug`; user dibedakan per org                                  | SEC-001         |
| AC-102 | Bank match                                               | Traceable ke `run_id`/`match_group_id`/`rule_id`/`rule_version`                            | MAT-006/007     |
| AC-103 | Aksi system/worker                                       | Audit menyimpan `actor_type=system`                                                        | AUD-005         |
| AC-104 | Candidate match                                          | Tersimpan di `candidate_matches`; accept/reject tercatat                                   | MAT-003/F-014   |
| AC-105 | Admin create organization                                | Diizinkan; slug unik                                                                       | SEC-001/F-003   |
| AC-106 | Expected window versi baru                               | Versi + effective date; satu window active per provider/method                             | C.1/D-024       |
| AC-107 | Candidate provenance                                     | `rule_id`/`rule_version` + link ke hasil match/allocation                                  | MAT-006/007     |
| AC-108 | Carry-forward                                            | Nilai signed; tidak ada double count dengan entry terpisah                                 | PAY-005         |
| AC-109 | Bank statement entry provenance                          | `raw_source_id`/`import_batch_id`/`raw_row_id` terisi                                      | ING-006         |

Catatan: SEC-004/006/007 diuji di security test (`14-test-strategy.md`) dan/atau AC-064/AC-077.

## 12. Traceability matrix

| BR     | Acceptance                                         |
| ------ | -------------------------------------------------- |
| BR-001 | AC-009..024, AC-104, AC-107                        |
| BR-002 | AC-025..044, AC-097, AC-102, AC-108                |
| BR-003 | AC-040..044                                        |
| BR-004 | AC-001..008                                        |
| BR-005 | AC-008, AC-089, AC-109                             |
| BR-006 | AC-001/002/005                                     |
| BR-007 | AC-045/046                                         |
| BR-008 | AC-047/048                                         |
| BR-009 | AC-049/050/051, AC-095, AC-098                     |
| BR-010 | AC-053..060, AC-093, AC-099                        |
| BR-011 | AC-067..070                                        |
| BR-012 | AC-063, AC-094, AC-096, AC-101                     |
| BR-013 | AC-026/027/035/036, AC-092, AC-100, AC-105, AC-106 |
| BR-014 | AC-023/031/032/037                                 |
| BR-015 | AC-061..066, AC-091, AC-095, AC-103                |
| BR-016 | AC-072                                             |
| BR-017 | AC-073                                             |
| BR-018 | AC-074                                             |
| BR-019 | AC-075, AC-090                                     |
| BR-020 | AC-076                                             |

## 13. Test data

- `testdata/providers/alpha/` — batch, fee at settlement.
- `testdata/providers/beta/` — ledger, fee at payout, reserve.
- `testdata/bank/` — mutasi, bank fee, return.
- `testdata/scenarios/` — expected output per AC.
- Generator 100k record untuk load test.

## 14. Manual checklist

- Dashboard load < 2 detik.
- Exception detail menampilkan tiga sumber.
- Approval queue jelas.
- Close/reopen period punya konfirmasi.
- Error import bisa dilihat/diunduh.
- Audit bisa difilter.
- Tidak ada PII di raw payload demo.
