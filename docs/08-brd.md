# BRD — Business Requirements Document

> Status: draft
> Audience: owner, portfolio reviewer, stakeholder simulasi
> Depends on: project brief, Domain A–E
> Feeds: PRD, SRS

## 1. Ringkasan eksekutif

FORSETTI adalah platform rekonsiliasi pembayaran untuk merchant digital. Tujuannya membantu tim finance memastikan tiga hal:

1. Pembayaran yang diharapkan merchant cocok dengan catatan provider.
2. Settlement provider benar: biaya, pajak, refund, chargeback, reserve.
3. Payout provider benar-benar masuk ke rekening bank.

FORSETTI tidak memproses pembayaran dan tidak memindahkan uang. Ia menerima data, menormalisasi, mencocokkan, menemukan selisih, dan menyediakan alur investigasi yang bisa diaudit.

## 2. Latar belakang dan masalah bisnis

Merchant digital menerima pembayaran melalui beberapa provider. Data tersebar di tiga tempat:

- **Merchant:** pesanan dan ekspektasi pembayaran.
- **Provider:** transaksi, biaya, pajak, refund, chargeback, reserve, payout.
- **Bank:** mutasi rekening.

Data bisa berbeda karena:

- perbedaan status dan waktu,
- biaya dan pajak,
- refund dan chargeback,
- settlement batch dan payout,
- data terlambat, duplikat, atau tidak lengkap.

Akibatnya tim finance menghabiskan waktu mencocokkan manual, sulit membedakan pending dari masalah, dan sulit membuktikan bahwa suatu selisih sudah diselesaikan.

## 3. Tujuan bisnis

| ID      | Tujuan                                                                                   |
| ------- | ---------------------------------------------------------------------------------------- |
| OBJ-001 | Mengurangi pekerjaan manual dalam mencocokkan pembayaran                                 |
| OBJ-002 | Memberikan gambaran yang benar tentang settlement dan payout                             |
| OBJ-003 | Memisahkan pending, exception, dan matched secara jelas                                  |
| OBJ-004 | Menyediakan alur investigasi dan approval yang bisa diaudit                              |
| OBJ-005 | Menjadi proyek portofolio yang menunjukkan kemampuan backend, data, dan domain finansial |

## 4. Success metrics

| Metrik                                                     | Target v1 |
| ---------------------------------------------------------- | --------- |
| Match rate pada dataset sintetis untuk kasus deterministik | ≥ 90%     |
| Deteksi skenario uji yang di-seed                          | 100%      |
| Double allocation pada uji konkurensi                      | 0         |
| Traceability hasil rekonsiliasi ke input/rule/run          | 100%      |
| Waktu rekonsiliasi 100 ribu record (laptop/dev)            | ≤ 5 menit |
| Endpoint read p95                                          | ≤ 300 ms  |
| Dokumentasi domain + requirements sebelum implementasi     | Lengkap   |
| Demo berjalan dengan Docker Compose                        | Ya        |

Angka ini adalah target portofolio, bukan SLA produksi.

## 5. Scope

### In scope v1

- 1 organization demo, 2 provider account, 1 bank account.
- IDR.
- QRIS, VA, card (simulasi).
- File import (CSV/XLSX) dan API/webhook.
- Payment, settlement, bank reconciliation.
- Deterministic matching, group matching, candidate matching manual.
- Fee schedule.
- Rolling reserve.
- Payout allocation dan suspense.
- Exception lifecycle, approval, audit.
- Period close/reopen/rerun.
- Dashboard dan laporan.
- Dataset sintetis tanpa PII nyata.

### Out of scope v1

- Payment processing/gateway.
- Menyimpan dana/e-wallet.
- Transfer uang.
- Card issuing.
- General ledger/accounting system.
- Integrasi produksi/resmi provider.
- Multi-currency/FX.
- Direct bank API.
- AI-assisted matching.
- Mobile app.

## 6. Stakeholder dan role

| Stakeholder            | Kepentingan                             | Role di produk |
| ---------------------- | --------------------------------------- | -------------- |
| Pemilik proyek         | Portofolio, kualitas engineering        | Owner          |
| Reconciliation Analyst | Menemukan dan menyelesaikan selisih     | Analyst        |
| Finance Supervisor     | Approval, close period, override        | Supervisor     |
| System Administrator   | Konfigurasi provider, user, rule        | Admin          |
| Portfolio reviewer     | Melihat kualitas desain dan dokumentasi | Reader         |

## 7. Proses bisnis

### Proses saat ini (simulasi)

1. Finance mengunduh laporan provider dan bank.
2. Finance mencocokkan manual di spreadsheet.
3. Selisih dicatat di email/chat.
4. Tidak ada audit trail yang konsisten.
5. Pending dan exception sering tercampur.

### Proses target

```
Siapkan periode
    ↓
Impor data (file/API/webhook)
    ↓
Review hasil ingestion
    ↓
Jalankan rekonsiliasi
    ↓
Review matched / pending / exception
    ↓
Investigasi exception
    ↓
Usulkan resolusi
    ↓
Approval (jika perlu)
    ↓
Tutup periode
    ↓
Laporan
```

### Aturan bisnis utama

1. Correctness lebih penting daripada automation rate.
2. Pending bukan exception.
3. Payment match tidak otomatis menyelesaikan settlement/bank.
4. Manual correction tidak menghapus data asli.
5. Semua keputusan punya alasan dan audit.
6. Periode closed tidak diubah diam-diam.
7. Reserve bukan biaya.
8. Satu payout bisa menutup banyak transaksi; jangan paksa 1:1.
9. Materialitas late data mengikuti threshold Domain D: nominal, persentase gross, atau jumlah record. Di bawah threshold (<) menjadi prior-period adjustment; sama dengan atau di atas threshold (≥) reopen dengan approval.

## 8. Business requirements

| ID     | Requirement                                                                        | Prioritas | Trace         |
| ------ | ---------------------------------------------------------------------------------- | --------- | ------------- |
| BR-001 | Sistem harus merekonsiliasi expected payment dengan provider transaction           | Must      | Domain B      |
| BR-002 | Sistem harus merekonsiliasi transaksi/financial entry dengan settlement dan payout | Must      | Domain A      |
| BR-003 | Sistem harus merekonsiliasi payout dengan bank statement entry                     | Must      | Domain A      |
| BR-004 | Sistem harus menerima data dari file, API, dan webhook                             | Must      | Domain E      |
| BR-005 | Sistem harus menyimpan raw source immutable dan provenance                         | Must      | Domain E      |
| BR-006 | Sistem harus idempotent terhadap data duplikat                                     | Must      | Domain B/E    |
| BR-007 | Sistem harus mendeteksi dan mengklasifikasikan exception                           | Must      | Domain C      |
| BR-008 | Sistem harus menyediakan investigasi dan resolusi manual                           | Must      | Domain C      |
| BR-009 | Tindakan tertentu harus memerlukan approval supervisor                             | Must      | Domain C      |
| BR-010 | Sistem harus mendukung close/reopen period dan rerun                               | Must      | Domain D      |
| BR-011 | Sistem harus menyediakan dashboard dan laporan                                     | Must      | PRD           |
| BR-012 | Sistem harus memisahkan data antar organisasi                                      | Must      | SRS           |
| BR-013 | Sistem harus mendukung dua model provider (batch dan ledger)                       | Must      | Domain A/B    |
| BR-014 | Sistem harus menjaga invariants finansial (no double allocation, no double count)  | Must      | Domain A/B    |
| BR-015 | Sistem harus menyediakan autentikasi, RBAC, dan audit                              | Must      | SRS           |
| BR-016 | Sistem harus memenuhi target performa v1                                           | Should    | SRS           |
| BR-017 | Sistem harus bisa dijalankan dengan Docker Compose                                 | Should    | Architecture  |
| BR-018 | Sistem harus punya observability dasar (log, metric, trace)                        | Should    | SRS           |
| BR-019 | Sistem harus memakai data sintetis tanpa PII nyata                                 | Must      | Project brief |
| BR-020 | Dokumentasi harus lengkap sebelum implementasi                                     | Must      | Decision log  |

## 9. Asumsi dan constraint

- Proyek solo, tujuan portofolio.
- Tidak ada akses produksi ke provider/bank.
- Data sintetis.
- Stack kandidat: Go, PostgreSQL, RabbitMQ, object storage S3-compatible, Docker Compose.
- UI dashboard sederhana, bukan fokus utama.
- Implementasi menunggu konfirmasi owner.
- Angka tarif/pajak adalah contoh simulasi.

## 10. Risiko

| Risiko                        | Dampak                         | Mitigasi                                              |
| ----------------------------- | ------------------------------ | ----------------------------------------------------- |
| Scope creep                   | Proyek tidak selesai           | Scope v1 dikunci; future scope dicatat                |
| Over-modeling                 | Implementasi lambat            | Mulai dari model kanonik minimal; ADR untuk keputusan |
| Data sintetis tidak realistis | Demo kurang meyakinkan         | Skenario uji dari handoff + edge case                 |
| Waktu terbatas                | Dokumentasi/kode tidak selesai | Dokumentasi bertahap; milestone                       |
| PII/keamanan                  | Risiko etika                   | Data sintetis; redaksi PII; retention policy          |
| Dokumentasi provider berubah  | Model usang                    | Simpan referensi; verifikasi ulang                    |
| Konkurensi                    | Double allocation              | DB transaction/lock, invariant test                   |
| Terlalu banyak dokumen        | Waktu habis                    | Dokumen ringkas, saling merujuk                       |

## 11. Milestone

| Milestone | Deliverable                        |
| --------- | ---------------------------------- |
| M0        | Domain A–E + decision log          |
| M1        | BRD, PRD, SRS                      |
| M2        | Architecture, data model, API, ADR |
| M3        | Test strategy, acceptance, runbook |
| M4        | Implementasi backend + worker      |
| M5        | Dashboard minimal                  |
| M6        | Demo dataset + load test           |
| M7        | Case study + polish                |

## 12. Approval

| Peran    | Nama               | Status          |
| -------- | ------------------ | --------------- |
| Owner    | Pemilik proyek     | Menunggu review |
| Reviewer | Portfolio reviewer | -               |

## 13. Referensi

- [Project brief](00-project-brief.md)
- [Domain A](02-domain-a-settlement.md)
- [Domain B](03-domain-b-payment.md)
- [Domain C](04-domain-c-exception.md)
- [Domain D](05-domain-d-period.md)
- [Domain E](06-domain-e-ingestion.md)
- [Decision log](07-decision-log.md)
