# PRD — Product Requirements Document

> Status: draft
> Audience: implementation agent/engineer, portfolio reviewer
> Depends on: BRD, Domain A–E
> Feeds: SRS, architecture, API

## 1. Ringkasan produk

FORSETTI adalah aplikasi web untuk tim finance:

- melihat status rekonsiliasi tiga lapisan,
- mengimpor data provider dan bank,
- menjalankan rekonsiliasi,
- menelusuri exception,
- mengusulkan/menyetujui resolusi,
- menutup periode,
- melihat laporan.

Fokus v1 adalah backend dan alur operasional. UI dibuat sederhana, jelas, dan padat data.

## 2. Persona

### 2.1 Reconciliation Analyst

- Kebutuhan: melihat selisih dengan cepat, memahami penyebabnya, mengusulkan resolusi.
- Frustrasi: spreadsheet manual, status tercampur, tidak ada audit.
- Kesuksesan: exception selesai dengan bukti, tanpa menebak.

### 2.2 Finance Supervisor

- Kebutuhan: approval, close period, reopen, override.
- Frustrasi: tidak tahu siapa mengubah apa.
- Kesuksesan: keputusan tercatat, periode tertutup dengan yakin.

### 2.3 System Administrator

- Kebutuhan: konfigurasi provider, bank, fee schedule, user, rule.
- Frustrasi: konfigurasi tersebar, perubahan tidak terlacak.
- Kesuksesan: konfigurasi rapi dan auditable.

## 3. User journey

### 3.1 Analyst — rutinitas harian

1. Login.
2. Buka dashboard.
3. Cek status ingestion dan run terakhir.
4. Buka exception queue, urutkan berdasarkan prioritas/umur.
5. Buka exception detail.
6. Bandingkan catatan merchant/provider/bank.
7. Pilih resolusi: match, accept variance, refund, adjustment, escalate.
8. Isi reason, catatan, evidence.
9. Submit; jika butuh approval, status menjadi `pending_approval`.
10. Setelah approval, exception `resolved`/`closed`.

### 3.2 Supervisor — approval dan close

1. Buka approval queue.
2. Review evidence dan dampak.
3. Approve/reject dengan catatan.
4. Buka period, cek exception critical/high.
5. Close period jika syarat terpenuhi.
6. Jika ada data material, request/approve reopen dengan alasan; efek hanya setelah approval.

### 3.3 Admin — setup

1. Kelola user; provisioning organization lewat admin endpoint/seed.
2. Tambah provider account.
3. Konfigurasi fee schedule dan reserve policy.
4. Konfigurasi expected window dan tolerance.
5. Verifikasi format file (read-only); upload/import dilakukan analyst/supervisor.
6. Lihat audit konfigurasi.

### 3.4 Late data

1. Import file terlambat.
2. Sistem mengklasifikasikan berdasarkan threshold Domain D (nominal, persentase gross, jumlah record).
3. Di bawah threshold (<): prior-period adjustment di periode berjalan; run periode berjalan bisa dijalankan ulang.
4. Sama dengan atau di atas threshold (≥): reopen candidate; supervisor menyetujui; run baru dibuat untuk periode yang dibuka.
5. History lama tetap; tidak ada edit diam-diam.

## 4. Fitur dan prioritas

| ID    | Fitur                                  | Prioritas | Trace          |
| ----- | -------------------------------------- | --------- | -------------- |
| F-001 | Login dan sesi                         | P0        | BR-015         |
| F-002 | RBAC (Analyst/Supervisor/Admin)        | P0        | BR-015         |
| F-003 | Konfigurasi organization/provider/bank | P0        | BR-013         |
| F-004 | Expected payment via API               | P0        | BR-001/004     |
| F-005 | Expected payment via CSV               | P0        | BR-001/004     |
| F-006 | Import laporan provider                | P0        | BR-002/004     |
| F-007 | Import bank statement                  | P0        | BR-003/004     |
| F-008 | Webhook provider                       | P0        | BR-004/006     |
| F-009 | Review ingestion + row errors          | P0        | BR-004/005     |
| F-010 | Normalisasi data                       | P0        | BR-001/002/003 |
| F-011 | Dedup dan idempotency                  | P0        | BR-006         |
| F-012 | Payment matching                       | P0        | BR-001         |
| F-013 | Group matching + allocation            | P0        | BR-001/014     |
| F-014 | Candidate matching                     | P0        | BR-001         |
| F-015 | Settlement reconciliation              | P0        | BR-002         |
| F-016 | Fee schedule + fee discrepancy         | P0        | BR-002         |
| F-017 | Reserve hold/release/application       | P0        | BR-002/014     |
| F-018 | Payout allocation/suspense             | P0        | BR-002/003     |
| F-019 | Bank reconciliation                    | P0        | BR-003         |
| F-020 | Exception creation + reason codes      | P0        | BR-007         |
| F-021 | Exception queue/filter                 | P0        | BR-007/011     |
| F-022 | Exception detail                       | P0        | BR-008         |
| F-023 | Resolusi manual                        | P0        | BR-008         |
| F-024 | Approval workflow                      | P0        | BR-009         |
| F-025 | Audit trail                            | P0        | BR-009/015     |
| F-026 | Period close/reopen                    | P0        | BR-010         |
| F-027 | Rerun versioned                        | P0        | BR-010         |
| F-028 | Dashboard                              | P0        | BR-011         |
| F-029 | Laporan + export CSV                   | P0        | BR-011         |
| F-030 | Rule configuration                     | P0        | BR-001/014     |
| F-031 | Search/filter                          | P1        | BR-011         |
| F-032 | Notifikasi/eskalasi                    | P1        | BR-009         |
| F-033 | Bulk action                            | P1        | BR-008         |
| F-034 | Advanced reporting                     | P1        | BR-011         |
| F-035 | Multi-currency/FX                      | P2        | Future         |
| F-036 | Direct bank API                        | P2        | Future         |
| F-037 | AI-assisted matching                   | P2        | Future         |
| F-038 | Observability dasar untuk admin        | P1        | BR-018         |
| F-039 | Raw source dan provenance              | P0        | BR-005         |
| F-040 | Tenant isolation                       | P0        | BR-012         |

## 5. Functional requirements

| ID     | Requirement                                                     | Prioritas |
| ------ | --------------------------------------------------------------- | --------- |
| FR-001 | User dapat login dan logout dengan aman                         | P0        |
| FR-002 | Sistem membatasi akses berdasarkan role                         | P0        |
| FR-003 | Admin dapat membuat/mengubah provider account dan bank account  | P0        |
| FR-004 | Sistem menerima expected payment via API dengan idempotency key | P0        |
| FR-005 | Sistem menerima expected payment via CSV                        | P0        |
| FR-006 | Sistem menerima laporan transaksi/settlement provider           | P0        |
| FR-007 | Sistem menerima bank statement CSV/XLSX                         | P0        |
| FR-008 | Sistem menerima webhook provider dengan verifikasi signature    | P0        |
| FR-009 | Sistem menampilkan status import dan error per baris            | P0        |
| FR-010 | Sistem menormalisasi data ke model kanonik                      | P0        |
| FR-011 | Sistem mendeteksi dan menolak data duplikat                     | P0        |
| FR-012 | Sistem mencocokkan expected payment dan provider transaction    | P0        |
| FR-013 | Sistem mendukung one-to-many/many-to-one dengan allocation      | P0        |
| FR-014 | Sistem menampilkan kandidat matching untuk review               | P0        |
| FR-015 | Sistem menghitung gross-to-net, fee, tax, adjustment            | P0        |
| FR-016 | Sistem membandingkan fee aktual dengan fee schedule             | P0        |
| FR-017 | Sistem mencatat reserve hold/release/application                | P0        |
| FR-018 | Sistem mengalokasikan payout dan menandai suspense              | P0        |
| FR-019 | Sistem mencocokkan payout dengan bank statement                 | P0        |
| FR-020 | Sistem membuat exception dengan reason code dan severity        | P0        |
| FR-021 | Analyst dapat melihat/memfilter exception                       | P0        |
| FR-022 | Analyst dapat melihat detail evidence dan history               | P0        |
| FR-023 | Analyst dapat mengusulkan resolusi                              | P0        |
| FR-024 | Supervisor dapat approve/reject                                 | P0        |
| FR-025 | Sistem mencatat audit event untuk perubahan penting             | P0        |
| FR-026 | Supervisor dapat close/reopen period                            | P0        |
| FR-027 | Sistem dapat rerun rekonsiliasi dengan versi baru               | P0        |
| FR-028 | Dashboard menampilkan lima angka utama dan needs attention      | P0        |
| FR-029 | Sistem dapat mengekspor laporan dasar                           | P0        |
| FR-030 | Supervisor/Admin dapat mengubah rule, tolerance, dan window     | P0        |
| FR-031 | User dapat mencari exception berdasarkan ID/referensi           | P1        |
| FR-032 | Sistem dapat mengirim notifikasi/eskalasi                       | P1        |
| FR-033 | Analyst dapat melakukan bulk action                             | P1        |
| FR-034 | Laporan dapat difilter per provider/periode/layer               | P1        |
| FR-035 | Sistem menolak akses lintas organisasi                          | P0        |
| FR-036 | Sistem menyimpan raw source dan provenance                      | P0        |
| FR-037 | Sistem menerapkan retensi dan redaksi PII                       | P0        |
| FR-038 | Sistem menampilkan observability dasar untuk admin              | P1        |

## 6. Layar

| Layar                | Isi utama                                                                         |
| -------------------- | --------------------------------------------------------------------------------- |
| **Login**            | Email/password atau sesi demo                                                     |
| **Dashboard**        | Lima angka, tiga lapisan, needs attention, exception table, run, ingestion, chart |
| **Exception Queue**  | Filter layer/type/severity/status/assignee; sort umur/nominal                     |
| **Exception Detail** | Merchant record, provider record, bank record, evidence, history, actions         |
| **Ingestion**        | Daftar import, status, error baris, retry/download                                |
| **Runs**             | Daftar run, match rate, durasi, rule version                                      |
| **Periods**          | Status periode, close/reopen, ringkasan                                           |
| **Reports**          | Match rate, exception aging, settlement variance, bank status                     |
| **Settings**         | Provider, bank, fee schedule, reserve policy, rules, users                        |
| **Audit**            | Filter actor/action/entity/time                                                   |

## 7. Permission matrix

| Aksi                             | Analyst                    | Supervisor | Admin          |
| -------------------------------- | -------------------------- | ---------- | -------------- |
| Lihat dashboard/exception        | Ya                         | Ya         | Ya             |
| Lihat data finansial             | Ya (unassigned + assigned) | Ya         | Ya             |
| Create expected payment/import   | Ya                         | Ya         | Ya             |
| Investigasi exception            | Ya                         | Ya         | Ya             |
| Usul resolusi                    | Ya                         | Ya         | Ya             |
| Approve/reject                   | Tidak                      | Ya         | Ya             |
| Close/reopen period              | Tidak                      | Ya         | Ya             |
| Ubah rule/tolerance/window       | Tidak                      | Ya         | Ya             |
| Ubah provider/bank/user          | Tidak                      | Tidak      | Ya             |
| Lihat audit                      | Ya                         | Ya         | Ya             |
| Export laporan                   | Ya                         | Ya         | Ya             |

Catatan read scope:

- Analyst melihat exception yang belum di-assign atau di-assign ke dirinya; tidak melihat exception milik analyst lain.
- Supervisor dan Admin melihat semua exception dalam organisasi.
- Admin adalah superuser: seluruh permission finansial, investigasi, resolusi, approval, dan close/reopen period dimiliki Admin. Tidak ada guard maker-checker untuk approval diri sendiri; audit tetap mencatat actor.
- Semua read tetap dibatasi `organization_id`.

## 8. Non-functional summary

Detail di SRS. Target v1:

- Rekonsiliasi 100k record ≤ 5 menit di dev.
- API read p95 ≤ 300 ms.
- Idempotent ingestion.
- Tenant isolation.
- Audit immutable.
- Docker Compose.
- Log/metric/trace dasar.

## 9. Release scope

### v1 (P0)

Semua fitur P0 di atas.

### v1.1 (P1)

Search, notifikasi, bulk action, laporan lanjutan, observability UI.

### Future (P2)

Multi-currency, direct bank API, AI matching, mobile.

## 10. Out of scope

Sama dengan BRD: payment processing, fund transfer, GL, integrasi produksi, FX, AI, mobile.

## 11. Acceptance summary

- Semua skenario di `15-acceptance.md` lulus.
- Tidak ada double allocation pada uji konkurensi.
- Semua exception punya reason/evidence/audit.
- Close period mematuhi syarat.
- Cross-org ditolak.
- Dashboard menampilkan angka yang konsisten dengan data.

## 12. Metrics

| Metrik               | Cara ukur                    |
| -------------------- | ---------------------------- |
| Match rate           | matched / expected           |
| Exception aging      | bucket 0–1/1–3/3–7/>7 hari   |
| Time-to-close        | close timestamp - period end |
| Ingestion error rate | invalid rows / total rows    |
| Run duration         | started/finished             |
| Approval turnaround  | submit → approve             |

## 13. Dependencies

- Domain A–E accepted.
- Architecture dan data model.
- Dataset sintetis.
- Provider/bank format simulasi.
- Auth/RBAC.

## 14. Open questions

- Threshold nominal final untuk approval.
- SLA final per severity.
- Format laporan final.
- Notifikasi via apa (email/in-app).
- Apakah demo memakai login sederhana atau seeded session.
