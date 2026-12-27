# ADR-0024 — Visual redesign: The Clearing Sheet

- Status: accepted
- Date: 2026-12-27
- Deciders: owner, implementation agent
- Supersedes (visual direction only): [ADR-0023](0023-monochrome-instrument-redesign.md)

## Context

Owner meminta redesign total seluruh surface Operate, lalu mengganti nama produk menjadi **FORSETTI** di seluruh repo. Arah "The Exact Instrument" (panel putih bulat, rail kiri, aksen olive, Manrope/Azeret Mono) dinilai sudah tidak dipakai sebagai bahasa visual utama. Product truth, perilaku, URL/filter, RBAC, kontrak API, label yang diuji, dan data sintetis tetap dipertahankan.

## Decision

- Mengadopsi arah **"The Clearing Sheet"**: canvas chalk `#F2F1EC`, panel putih berborder hairline, masthead ink-hitam 64px dengan navigasi horizontal (drawer ink di mobile), sudut panel 8px dan kontrol 4px.
- Warna fungsional: cobalt `#1D3CC9` untuk tombol primary, link, tab aktif, focus ring, dan progress; emerald `#177A55` hanya untuk matched/verified; danger/warning untuk exception. Tidak ada gradient, glow, atau shadow pada panel.
- Tipografi Host Grotesk (base 16px; h2 2.375rem; h3 1.375rem) dan Geist Mono untuk angka/nominal/ID; label sentence case tanpa uppercase tracking.
- Signature: brand mark tiga garis yang bertemu ke satu tepi, serta papan posisi ink full-width berisi rasio match besar, bar pembagian expected, dan lima sel angka utama (Expected, Matched, Pending, Exception, Bank awaiting) dalam satu blok. KPI strip terpisah dihapus.
- Panel tiga lapis menjadi satu panel full-width di bawah papan posisi; halaman list/detail/settings mengikuti theme baru (tabel, filter bar, tab, dialog, menu, status dot, feedback states).
- Login dibangun ulang: pita ink dengan headline "Setiap angka punya sumber." dan kartu form putih yang menumpang di tepi bawah pita, didampingi daftar tiga lapis.
- Copy microcopy dipertegas dalam Bahasa Indonesia; label yang diuji E2E dipertahankan.
- Rename FORSETI → FORSETTI dilakukan menyeluruh pada kode, konfigurasi, metrik, header webhook, nama cookie, module Go, dokumentasi, dan file dashboard Grafana. Panduan visual lengkap ada di `DESIGN.md`.

## Consequences

### Positif

- Hierarki dashboard lebih kuat: satu momen gelap dengan angka utama dan pembagian expected, bukan beberapa kartu yang bersaing.
- Area tabel lebih lebar karena rail kiri hilang; navigasi atas tetap sinkron dengan halaman lewat underline aktif.
- Skala teks dasar naik ke 16px (dari 15px), teks sekunder minimal 14px, tabel 15px, judul halaman 2.375rem/3rem sehingga lebih ramah dibaca.
- Kontras dan axe tetap 0 pelanggaran critical/serious pada halaman yang diuji.

### Negatif / Risiko

- Perubahan nama menyentuh kontrak operasional: cookie sesi, header webhook (`X-Forsetti-*`), metrik Prometheus (`forsetti_*`), nama database/role lokal, dan module path Go. Lingkungan dev yang sudah ada perlu disesuaikan atau di-seed ulang.
- Screenshot `docs/screenshots/` sudah diperbarui dari build produksi baru; angka bundle lama dihapus dari studi kasus dan dapat diukur ulang saat release.
- Seluruh token, override theme, dan beberapa komponen inti berubah; regresi dijaga dengan unit test, typecheck, lint, build, dan axe/Playwright.

## Alternatif

- Mempertahankan "The Exact Instrument" dengan polish ringan: tidak menjawab permintaan redesign total dan rename.
- Mengadopsi dark mode penuh: kontras baik tetapi melelahkan untuk membaca tabel padat dalam sesi panjang.
- Template admin biru SaaS: familiar tetapi menghapus diferensiasi dan melanggar batasan visual produk.
