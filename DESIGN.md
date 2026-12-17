# DESIGN — FORSETI Dashboard ("Ledger Room")

Sistem visual untuk surface Operate dashboard FORSETI. Implementasi token ada di `dashboard/src/theme/tokens.ts` dan `dashboard/src/theme/theme.ts`.

## Prinsip

- Operate mode: familiar, padat data, tenang, tanpa dekorasi yang mengganggu tugas.
- Arah "ledger room" dari ADR-0011: buku besar kertas hangat dengan aturan rambut, bukan kartu melayang atau template admin.
- Frontend tidak mengarang identitas visual baru per halaman; semua layar memakai token, komponen, dan pola status yang sama.

## Warna

- `paper` `#F7F3EA` — background utama.
- `paperRaised` `#FFFCF6` — permukaan panel/tabel.
- `paperMuted` `#EFE9DC` — kepala tabel dan field tenang.
- `ink` `#1D1C19`, `inkMuted` `#5B574D`, `inkFaint` `#7D786C` — teks utama, sekunder, nonaktif.
- `rule` `#D7D0C0`, `ruleStrong` `#B8B09F` — hairline border.
- `green` `#1E5740`, `greenDark` `#153F2F` — accent utama, sidebar, tombol primary.
- `rust` `#A8442A` — exception, variance negatif/menyolok, danger.
- `ochre` `#8A641C` — warning; `slate` `#3E5A66` — info.

Tidak ada gradient, glow, glassmorphism, atau shadow besar. Elevation MUI dimatikan global (0); kedalaman datang dari border hairline dan kontras permukaan.

## Tipografi

- UI: IBM Plex Sans (400/500/600) dimuat via `next/font` (self-hosted, tanpa request runtime ke Google Fonts).
- Nominal, ID, periode, kode: IBM Plex Mono (400/500/600), `font-variant-numeric: tabular-nums`.
- Skala tetap (bukan fluid): h1 1.75rem, h2 1.35rem, h3 1.125rem, body 0.875rem, caption 0.75rem.
- Label tombol tidak uppercase, tidak ada letter-spacing lebar; heading memakai weight 600.

## Layout

- Shell: sidebar tetap 236px (deep green) di ≥lg; Drawer sementara di mobile; topbar sticky 58px dengan judul halaman, menu organisasi/user, dan tombol menu mobile.
- Konten maksimal 1520px, padding responsif 16–32px.
- Grid responsif: KPI strip 5 kolom -> 2 kolom + sel terakhir full width di mobile; layer cards 3 -> 1 kolom; panel analitik 2 -> 1 kolom.
- Tabel padat memakai scroll horizontal di layar sempit, bukan menyembunyikan data liar.

## Komponen

- Panel: `Paper` radius 6px, border `rule`, background `paperRaised`.
- Tombol: radius 4px, tinggi minimal 34px, textTransform none, tanpa elevation; primary deep green, outlined hairline.
- Input: `OutlinedInput` radius 4px, background `paperRaised`, focus border 2px green.
- Tabel: `TanStack Table` + MUI Table; header uppercase kecil 0.6875rem, baris hover paper, nominal rata kanan mono, sort label memakai warna green saat aktif; pagination manual server-side.
- Status: `StatusDot` (bulatan 7px + label) untuk severity, status exception, run, import, periode, approval. Bukan pill di semua tempat.
- Chart kecil: horizontal bar accessible (label + nilai + aria-label) untuk aging, status import, exception per run; bukan sparkline dekoratif.
- Dialog: radius 6px dengan border hairline, dipakai untuk konfirmasi close/reopen period, bukan default untuk semua tugas.

## Motion

- Transisi 140–160ms `cubic-bezier(0.2, 0, 0, 1)` untuk hover, progress bar, dan buka/tutup state.
- Tidak ada page transition dekoratif.

## State

Setiap alur punya state: loading skeleton (bukan spinner di tengah konten), empty state yang menjelaskan langkah berikutnya, error state dengan tombol "Coba lagi", serta disabled/loading pada tombol aksi.

## Aksesibilitas

- Kontras teks memenuhi WCAG 2 AA; teks sekunder di atas greenDark memakai alpha ≥ 0.72.
- Focus ring global 2px outline green dengan offset 2px; tombol MUI juga memiliki `.Mui-focusVisible`.
- Skip link "Lewati ke konten utama" tampil saat difokuskan.
- Navigasi sidebar memakai struktur `ul > li > a` yang valid.
- Semua halaman utama diverifikasi axe (WCAG 2A/AA) tanpa pelanggaran critical/serious; alur login, navigasi, assign, dan submit resolusi exception diuji dengan keyboard.
