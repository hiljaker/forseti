# Case Study — FORSETI

> Status: draft (hasil implementasi belum diisi)
> Audience: portfolio reviewer, recruiter, engineer
> Depends on: seluruh dokumen domain dan requirements

## 1. Ringkasan

FORSETI adalah payment reconciliation platform yang membantu tim finance mencocokkan tiga sumber data:

- catatan pembayaran merchant,
- catatan transaksi/settlement provider,
- mutasi bank.

FORSETI tidak memproses pembayaran. Fokusnya adalah **financial correctness, auditability, dan penanganan selisih**.

## 2. Konteks

Merchant digital menerima pembayaran lewat beberapa provider. Setiap provider punya:

- format laporan berbeda,
- status berbeda,
- waktu settlement berbeda,
- model biaya/pajak berbeda,
- reserve dan payout berbeda.

Tim finance sering mencocokkan manual di spreadsheet. Akibatnya sulit membedakan pending dari masalah, sulit melacak keputusan, dan sulit membuktikan bahwa selisih sudah diselesaikan.

## 3. Tujuan dan batasan

Tujuan:

- menunjukkan kemampuan backend, database, async processing, dan domain modeling,
- menghasilkan sistem yang bisa diuji dan diaudit,
- mendokumentasikan trade-off engineering.

Batasan:

- proyek solo,
- tujuan portofolio, bukan komersial,
- data sintetis,
- tidak ada integrasi produksi ke provider/bank,
- fokus backend; UI sederhana.

## 4. Solusi

Tiga lapisan rekonsiliasi:

1. **Payment** — expected payment vs provider transaction.
2. **Settlement** — transaksi + financial entry vs batch/payout.
3. **Bank** — payout vs bank statement.

Prinsip:

- correctness > automation rate,
- report-first,
- raw source immutable,
- status multi-sumbu,
- reserve bukan biaya,
- no force match.

## 5. Arsitektur

- Modular monolith + worker.
- Go + Gin + pgx/sqlc + PostgreSQL.
- RabbitMQ + transactional outbox.
- Object storage S3-compatible (S3Mock lokal, Cloudflare R2 untuk production).
- Next.js dashboard.
- Docker Compose.
- OpenTelemetry + Prometheus + Grafana.

Detail: [architecture](11-architecture.md), [data model](12-data-model.md), [API](13-api.md).

## 6. Masalah sulit dan keputusan

### 6.1 Identitas pembayaran

Satu pembayaran bisa punya banyak percobaan. Retry bukan duplicate.

Keputusan:

- Payment Attempt objek terpisah.
- Provider Transaction adalah eksekusi.
- Modification punya ID sendiri.
- Allocation many-to-many.

### 6.2 Reserve

Reserve adalah uang jaminan, bukan biaya.

Keputusan:

- Ledger reserve terpisah.
- Hold/release/application.
- Saldo direkonsiliasi.
- Release bukan inflow bank terpisah.

### 6.3 Double counting

Keputusan:

- Financial entry atomik.
- Reserve tidak masuk net settlement.
- Chargeback + reserve application tidak dihitung dua kali.
- Allocation dibatasi nominal.

### 6.4 Konkurensi

Keputusan:

- DB transaction + row lock.
- Unique constraint.
- Idempotent worker.
- Outbox.
- Concurrency test.

### 6.5 Periode dan late data

Keputusan:

- Periode versioned.
- Late data menjadi prior-period adjustment.
- Reopen butuh approval.
- Rerun tidak menimpa history.

## 7. Verifikasi

Rencana:

- Unit test domain.
- Integration test DB/queue/storage.
- Contract test adapter.
- End-to-end alur utama.
- Concurrency test.
- Load test 100k record.
- Security test cross-org/RBAC.

Detail: [test strategy](14-test-strategy.md), [acceptance](15-acceptance.md).

## 8. Hasil

> Bagian ini diisi setelah implementasi.

| Metrik                         |    Target | Hasil |
| ------------------------------ | --------: | ----: |
| Match rate dataset demo        |     ≥ 90% |   TBD |
| Waktu rekonsiliasi 100k record | ≤ 5 menit |   TBD |
| API read p95                   |  ≤ 300 ms |   TBD |
| Double allocation              |         0 |   TBD |
| Acceptance scenarios lulus     |      100% |   TBD |
| Coverage domain                |     ≥ 85% |   TBD |

### 8.1 Frontend dashboard (design QA & bundle review)

Dashboard Next.js dibangun dengan arah **"ledger room"** (lihat [DESIGN.md](../DESIGN.md)): kertas hangat, ink, deep green, rust untuk exception, hairline rules tanpa shadow, IBM Plex Sans + Mono self-hosted, status dot + label, nominal rata kanan tabular.

Temuan design QA yang diperbaiki sebelum selesai:

- Kontras teks sekunder sidebar di bawah AA dinaikkan (alpha ≥ 0.72) dan footer `slug · GMT+7` terverifikasi AA.
- Navigasi sidebar dibungkus `ListItem` agar struktur `ul > li > a` valid (axe rule `list`).
- KPI strip mobile: sel terakhir (Bank awaiting) dibuat full width sehingga tidak ada sel kosong berlatar divider.
- Nomor dekoratif 01/02/03 di panel login dihapus; copy login menyebut "slug organisasi".
- Empty state dashboard menjelaskan langkah berikutnya (trigger run dari Runs, upload dari Ingestion); settings organisasi memakai skeleton, bukan render kosong.
- Ditambahkan error boundary route (`error.tsx`) untuk kegagalan API/sesi.
- Font weight 700 yang tidak terpakai dihapus dari konfigurasi `next/font`.

Aksesibilitas:

- Playwright + axe (WCAG 2A/AA) untuk login, dashboard, exceptions, detail, ingestion, runs, periods, reports, audit, settings (analyst), approvals + rules (supervisor), accounts + api-keys + organisasi (admin): **0 pelanggaran critical/serious**.
- Login sukses, navigasi sidebar/queue/detail, assign, dan submit resolusi exception diuji keyboard-only; skip link dan focus ring terlihat; tidak ada page error saat scan.

Review bundle (build produksi Next.js 16.5.3, Turbopack):

- Root main JS: 434,6 KB raw / **130,3 KB gzip**.
- Seluruh 36 file chunk JS: 1.531 KB raw / **475 KB gzip** (semua route, bukan hanya first load).
- Font self-hosted WOFF2 total 238,8 KB; tidak ada request runtime ke Google Fonts; hanya icon SVG dan tidak ada library chart (chart kecil memakai CSS/SVG ringan).
- `optimizePackageImports` aktif untuk `@mui/material`, `@mui/icons-material`, `@mui/system`; import icon/MUI dilakukan per modul.

Screenshot hasil build (fixture sintetis):

- [Dashboard desktop](screenshots/dashboard-desktop.png)
- [Dashboard mobile](screenshots/dashboard-mobile.png)
- [Detail exception](screenshots/exception-detail-desktop.png)
- [Approval queue](screenshots/approvals-desktop.png)
- [Login](screenshots/login-desktop.png)

## 9. Yang dipelajari

> Diisi setelah implementasi.

Kandidat pelajaran:

- Memisahkan intent, attempt, transaction, modification, dan event.
- Reserve sebagai bucket, bukan expense.
- Pentingnya report-first.
- Pentingnya idempotency dan dedup per provider.
- Trade-off modular monolith vs microservices.
- Nilai dokumentasi keputusan.

## 10. Yang akan dilakukan berikutnya

- Multi-currency/FX.
- Direct bank API.
- Provider connector nyata (dengan izin).
- AI-assisted exception classification.
- Advanced reserve management.
- Dashboard lebih kaya.
- Deployment demo publik.

## 11. Tautan

- [Project brief](00-project-brief.md)
- [Domain A](02-domain-a-settlement.md)
- [Domain B](03-domain-b-payment.md)
- [Domain C](04-domain-c-exception.md)
- [Domain D](05-domain-d-period.md)
- [Domain E](06-domain-e-ingestion.md)
- [Decision log](07-decision-log.md)
- [BRD](08-brd.md)
- [PRD](09-prd.md)
- [SRS](10-srs.md)
- [PRODUCT.md](../PRODUCT.md)
- [DESIGN.md](../DESIGN.md)

## 12. Disclaimer

- Semua provider, bank, angka, dan tarif adalah simulasi.
- Tidak ada klaim integrasi resmi/produksi.
- Data sintetis, tanpa PII nyata.
- Proyek dibuat untuk pembelajaran dan portofolio.
