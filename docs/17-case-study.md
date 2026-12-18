# Case Study — FORSETI

> Status: reviewed (hasil implementasi v1 terisi)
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
- backend Go sebagai sumber kebenaran, dengan dashboard Next.js untuk operasi harian.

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

Yang dijalankan pada implementasi v1:

- Unit dan integration test Go: `make ci`, `make test-integration`, `make test-migrations`; CI juga menjalankan `go test -race`.
- Contract test adapter provider/bank dengan fixture sintetis (`testdata/`) dan migration round-trip test.
- E2E API + worker (`make test-e2e`): ingestion/duplikasi/webhook/outbox, alur utama admin → analyst → import → run → exception → resolution → approval konkuren → close period idempotent, serta idempotensi seed demo dan demo script.
- Security test: cross-org parent/child, admin read-only untuk 23 aksi write finansial, analyst scope/self-assign dan larangan approve, PII redaction payload webhook, secret tidak bocor, raw/audit immutable; `make security` (gitleaks, gosec, govulncheck) dan `make openapi-lint`.
- Frontend: lint, typecheck, 41 unit test, build produksi, dan 7 Playwright test termasuk axe scan (0 pelanggaran critical/serious).
- Load test 100k record: `make load-test` (database sementara, generator deterministik, rekonsiliasi 22 run, pengukuran p95 read API).

Detail: [test strategy](14-test-strategy.md), [acceptance](15-acceptance.md), [runbook](16-runbook.md).

## 8. Hasil

| Metrik                         |    Target | Hasil |
| ------------------------------ | --------: | ----: |
| Match rate dataset demo        |     ≥ 90% | 90,0% (18/20 expected matched; seed demo) |
| Waktu rekonsiliasi 100k record | ≤ 5 menit | 1 menit 42 detik (102,4s; 22 run, 8 worker paralel) |
| API read p95                   |  ≤ 300 ms | 43,5 ms (1.501 request, 4 worker, 5 detik) |
| Double allocation              |         0 | 0 (concurrency/invariant tests + race CI) |
| Acceptance scenarios lulus     |      100% | Seluruh gate otomatis v1 lulus (lihat §7) |
| Coverage domain                |     ≥ 85% | 97,5% (settlement 85,0%, reserve 93,3%) |

### 8.1 Frontend dashboard (design QA & bundle review)

Dashboard Next.js dibangun dengan arah **"The Exact Instrument"** (lihat [DESIGN.md](../DESIGN.md) dan [ADR-0023](adr/0023-monochrome-instrument-redesign.md)): skala netral near-white, ink-black sebagai panel counterweight, satu aksen olive untuk state tied/verified, hairline border tanpa shadow di panel, Manrope + Azeret Mono self-hosted, status dot + label, nominal rata kanan dengan angka tabular. Ini adalah adaptasi dunia *Monochrome Product Marketing* untuk mode Operate.

Temuan design QA yang diperbaiki sebelum selesai:

- Seluruh surface memakai token baru; sisa warna, font, dan komponen "ledger room" dihapus.
- Dashboard memakai metric strip 5 sel, panel tiga lapis putih, dan panel gelap Posisi rekonsiliasi dengan match rate besar, progress tie, serta tie mark olive.
- Tabel, filter bar, form, tab, dialog, menu, dan empty/error/loading state diseragamkan: panel datar radius 14px, kontrol radius 8px, shadow hanya untuk overlay, nominal rata kanan tabular.
- Upload ingestion memakai kontrol file yang konsisten dan tetap dapat diakses keyboard; dialog konfirmasi periode memakai overlay tanah dengan shadow lembut.
- Drawer navigasi mobile berada di atas topbar sehingga brand dan tombol tutup terlihat; rail desktop menjadi 212px terang dengan pill aktif hitam.
- Focus ring 2px, selection, caret, dan scrollbar mengikuti palet; `prefers-reduced-motion` mematikan animasi progress tie.
- Kontras teks sekunder dan label tabel diverifikasi AA; `ink-faint` hanya untuk ikon dekoratif/disabled.
- Filter bar di Ingestion, Runs, Periods, Reports, dan Approvals disatukan ke pola draft → Terapkan → Reset; parameter URL lain (section, detail terpilih) dipertahankan dan bug clear `entity_type` di Approvals diperbaiki.
- Target sentuh mobile 44px diberlakukan pada tombol, ikon, item drawer, input, dan tautan aksi tabel; retry `Coba lagi` tersedia di seluruh error state settings; favicon diperbarui ke palet ink/olive.

Aksesibilitas:

- Playwright + axe (WCAG 2A/AA) untuk login, dashboard, exceptions, detail, ingestion, runs, periods, reports, audit, settings (analyst), approvals + rules (supervisor), accounts + api-keys + organisasi (admin): **0 pelanggaran critical/serious**.
- Login sukses, navigasi sidebar/queue/detail, assign, dan submit resolusi exception diuji keyboard-only; skip link dan focus ring terlihat; tidak ada page error saat scan.

Review bundle (build produksi Next.js 16.5.3, Turbopack):

- Root main JS: 434,6 KB raw / **130,0 KB gzip**.
- Seluruh 36 file chunk JS: 1.546 KB raw / **478 KB gzip** (semua route, bukan hanya first load).
- Font self-hosted WOFF2 total 112,5 KB; tidak ada request runtime ke Google Fonts; hanya icon SVG dan tidak ada library chart (chart kecil memakai CSS/SVG ringan).
- `optimizePackageImports` aktif untuk `@mui/material`, `@mui/icons-material`, `@mui/system`; import icon/MUI dilakukan per modul.

Screenshot hasil build (data demo sintetis):

- [Dashboard desktop](screenshots/dashboard-desktop.png)
- [Dashboard mobile](screenshots/dashboard-mobile.png)
- [Detail exception](screenshots/exception-detail-desktop.png)
- [Approval queue](screenshots/approvals-desktop.png)
- [Login](screenshots/login-desktop.png)

### 8.2 Load test 100k record

Dataset dihasilkan `internal/loadgen` secara deterministik dalam satu transaksi COPY: 100.000 provider transaction, 100.000 provider event, 100.000 financial entry, 10.000 expected payment, 10.000 bank entry, dan 10.000 payment attempt (20 provider account, 2 bank account). Tidak ada field PII; payload event hanya berisi `event_type` dan `status`.

Hasil `make load-test` pada database PostgreSQL 16 sementara (Docker, mesin dev):

- Generate dataset: **13,2 detik**.
- Rekonsiliasi penuh 22 run (20 payment + 2 bank, 8 worker paralel untuk account berbeda): **1 menit 42 detik**; 22 run `completed`, 2.500 allocation aktif, 7.500 missing-provider exception.
- API read (reports summary/aging/settlement-variance/bank-status, exception list + detail, runs, bank entries, payouts, periods, audit): 1.501 request, 4 worker, 5 detik; **p50 6,8 ms, p95 43,5 ms, p99 60,4 ms**, 0 error.

### 8.3 Keamanan dan kualitas

- Cross-org parent/child ditolak di repository (FK komposit + filter tenant) dan diuji untuk expected payment, attempt, provider transaction, import, financial entry, bank statement, approval, payout, reserve, run, period, config, API key, dan exception.
- Admin terbukti read-only pada 23 aksi write finansial; analyst ditolak pada approval/close period dan dibatasi ke exception unassigned + miliknya.
- Payload webhook diredaksi field PII-nya sebelum disimpan; dedup key tetap dihitung dari payload asli. `make security`: gitleaks 0 leak, gosec bersih, govulncheck tanpa vulnerability.
- Raw source, provider event, dan audit event immutable di level database; test integrasi membuktikan update/delete ditolak.
- Coverage kritis: domain 97,5%, settlement 85,0%, reserve 93,3%.

## 9. Yang dipelajari

- Memisahkan intent, attempt, transaction, modification, dan event membuat retry, refund, dan duplikasi tidak saling menimpa; dedup dan idempotency harus berada di batas yang tepat.
- Reserve adalah bucket jaminan dengan ledger sendiri, bukan biaya; memisahkan hold/release/application mencegah double counting saat chargeback.
- Report-first lebih aman daripada auto-match agresif: kandidat dan exception membawa evidence yang bisa diaudit.
- Invariant finansial agregat (alokasi ≤ nominal) harus dijaga transaksi + row lock + unique constraint; concurrency test lebih meyakinkan daripada hanya happy path.
- Outbox + worker idempotent membuat ingestion file/webhook tahan retry tanpa efek ganda; memindahkan hal yang tidak perlu ke commit terpisah (mis. expiry kandidat) berdampak nyata pada latency load test.
- Dokumentasi keputusan (ADR) dan test per acceptance membuat perubahan lintas sprint tetap bisa dilacak.

## 10. Yang akan dilakukan berikutnya

- Multi-currency/FX.
- Direct bank API.
- Provider connector nyata (dengan izin).
- AI-assisted exception classification.
- Advanced reserve management.
- Retensi otomatis raw source/import error sesuai policy.
- Propagasi trace OTel melalui RabbitMQ.
- Deployment demo publik (butuh akun/kredensial eksternal).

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
