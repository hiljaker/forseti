# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Stack

Next.js App Router + TypeScript di `dashboard/` (ADR-0005, ADR-0011): MUI v7 dengan custom theme, TanStack Query, Axios, React Hook Form + Zod, TanStack Table + MUI Table, Playwright + axe. Backend Go/Gin/PostgreSQL tetap sumber kebenaran.

## Users

Tiga role operasional dari `docs/09-prd.md`:

- Reconciliation Analyst: menelusuri selisih, memahami penyebab, mengusulkan resolusi dengan bukti.
- Finance Supervisor: approval, close/reopen period, keputusan yang tercatat.
- System Administrator: konfigurasi provider, bank, fee, reserve, rule, API key, dan organisasi.

## Product Purpose

FORSETTI membantu tim finance mencocokkan catatan merchant, transaksi/settlement provider, dan mutasi bank tiga lapis (payment, settlement, bank), menangani exception, menutup periode, dan melihat laporan tanpa spreadsheet manual.

## Positioning

Rekonsiliasi tiga lapis yang report-first dan dapat diaudit: setiap keputusan punya alasan, evidence, actor, dan timestamp; tidak ada force match; reserve bukan biaya; rerun tidak menimpa history.

## Operating Context

- Data sintetis; tidak ada integrasi produksi ke provider atau bank nyata.
- Periode dan batas hari memakai GMT+7; nominal disimpan sebagai integer minor.
- Dashboard dipakai di desktop dan mobile untuk membaca KPI, mengerjakan queue exception/approval, ingestion, run, period, report, audit, dan settings.
- Aksi tulis tetap ditegakkan API; UI hanya menyembunyikan aksi yang tidak diizinkan role.

## Capabilities and Constraints

- Halaman: login, register (buat workspace atau ajukan bergabung), onboarding tour sekali saat login pertama, dashboard, exceptions, exception detail, approvals, ingestion, runs, periods, reports, audit, settings (termasuk tab Pengguna untuk menyetujui permintaan bergabung).
- Backend Go adalah sumber kebenaran; frontend tidak menghitung net settlement, payout, atau reserve.
- OpenAPI dibekukan di `api/openapi.yaml`; tipe TypeScript digenerate ke `dashboard/src/api/schema.ts`/`schema.d.ts` dan tidak ditulis manual.
- Filter/pagination/sort relevan disimpan di URL; data server di-prefetch per request lalu dihidrasi dengan TanStack Query.
- Tidak ada Redux; state server di TanStack Query.
- Test: Vitest (unit), Playwright + axe (E2E dan aksesibilitas), CI frontend terpisah.

## Brand Commitments

Nama **FORSETTI** dengan arah visual **"The Clearing Sheet"**: canvas chalk, panel putih berborder hairline, masthead ink-hitam dengan navigasi atas, satu aksen cobalt untuk aksi/link, emerald hanya untuk state matched/verified, dan papan posisi ink dengan angka match rate besar serta lima sel angka utama. Host Grotesk untuk UI dan Geist Mono untuk angka/ID, nominal rata kanan dengan angka tabular, sudut panel 8px/kontrol 4px, tanpa shadow pada panel; menghindari default MUI blue/Roboto, gradient, dan glow.

## Evidence on Hand

- Dokumen produk/domain/arsitektur/API di `docs/`.
- Keputusan stack dan visual di `docs/adr/0011-frontend-stack.md`.
- Sistem visual terdokumentasi di `DESIGN.md`.
- Screenshot hasil build: `docs/screenshots/`.
- Dataset demo dan fixture test sepenuhnya sintetis. Tidak ada testimoni pelanggan, benchmark produksi, atau klaim kepatuhan yang boleh dikarang.

## Product Principles

1. Correctness dan auditability di atas otomasi.
2. Setiap angka finansial berasal dari API; UI hanya memformat dan menampilkan.
3. Status dan evidence harus bisa dipindai cepat oleh operator.
4. Aksi sesuai role, dengan konfirmasi untuk close/reopen period.
5. Keadaan kosong, loading, dan error harus menjelaskan langkah berikutnya.

## Accessibility & Inclusion

Target kontras WCAG 2 AA, navigasi keyboard untuk aksi utama, focus ring terlihat, skip link ke konten utama, dan axe scan tanpa pelanggaran critical/serious pada halaman utama (diverifikasi Playwright).
