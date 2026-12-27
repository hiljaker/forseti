# ADR-0023 — Visual redesign: The Exact Instrument

- Status: superseded by [ADR-0024](0024-clearing-sheet-redesign.md)
- Date: 2026-12-18
- Deciders: owner, implementation agent
- Supersedes (visual direction only): [ADR-0011](0011-frontend-stack.md)

## Context

Arah visual v1 "ledger room" (kertas hangat, deep green, IBM Plex) dinilai owner kurang memiliki hierarki, kepadatan tabel, kontras, dan konsistensi lintas surface. Redesign diminta total untuk seluruh surface Operate: login, shell, dashboard, exception queue/detail, approvals, ingestion, runs, periods, reports, audit, settings, semua state, serta desktop dan mobile.

Product truth, perilaku, URL/filter, RBAC, kontrak API, label yang diuji, dan data sintetis tetap tidak berubah. Fokus perubahan ada pada sistem visual dan presentasi.

## Decision

- Mengadopsi arah **"The Exact Instrument"**, hasil adaptasi dunia katalog *Monochrome Product Marketing* (`digital-design-canon-monochrome-product-marketing`) ke mode Operate.
- Skala netral near-white untuk ground/panel, ink-black sebagai counterweight (rail aktif, tombol primary, panel Posisi rekonsiliasi), dan satu aksen olive untuk state tied/verified serta cincin tombol primary. Warna state hanya untuk makna.
- Tipografi Manrope untuk UI dan Azeret Mono untuk angka, nominal, ID, kode, timestamp, dan payload; nominal rata kanan dengan numeral tabular.
- Signature move: tie mark olive dan panel gelap Posisi rekonsiliasi dengan match rate besar serta progress pencocokan; gerakan mengisi progress 240ms dengan dukungan `prefers-reduced-motion`.
- Komponen tetap standar web app (rail terang, topbar, tabel, filter bar, tab, dialog, menu); panel datar dengan hairline border radius 14px, kontrol radius 8px, shadow hanya untuk overlay.
- Panduan lengkap disetujui lebih dulu dan didokumentasikan di `DESIGN.md`; `.impeccable/design.json` ditulis setelah implementasi untuk merepresentasikan token dan komponen nyata.
- Stack Next.js/MUI, TanStack Query/Table, React Hook Form/Zod, proxy, dan arsitektur pengujian dari ADR-0011 tetap berlaku.

## Consequences

### Positif

- Hierarki halaman dan dashboard lebih jelas; angka finansial dan status mudah dipindai.
- Satu sistem warna dan tipografi berlaku untuk semua surface, termasuk mobile.
- Kontras teks memenuhi WCAG 2 AA; axe tetap 0 pelanggaran critical/serious.
- Identitas visual lebih khas dan tidak lagi menyerupai template admin atau kostum buku besar.

### Negatif

- Seluruh token dan override tema berubah; screenshot dan dokumentasi visual harus diperbarui.
- Panel gelap dan aksen olive menuntut disiplin penggunaan agar tidak menjadi dekorasi.

### Risiko

- Regresi perilaku saat mengganti tema; dimitigasi dengan E2E Playwright, axe, unit test, dan live smoke semua role/route.
- Inkonsistensi antara DESIGN.md dan implementasi; dimitigasi dengan dokumentasi ulang dari build nyata di akhir.

## Alternatif

- Polish ringan "ledger room": tidak menjawab keluhan hierarki dan kesan kuno.
- Canon biru SaaS standar: familiar tetapi menghapus diferensiasi dan bertentangan dengan keputusan untuk mengganti dunia visual.
- Dunia lain dari kandidat grounded (mis. Tick & Tie Audit Worktable): dipertimbangkan pada decision round dan tidak dipilih owner.
