---
name: FORSETI Dashboard
description: Sistem visual Operate untuk rekonsiliasi tiga lapis yang tenang, monokrom, dan terukur.
colors:
  surface-0: "#FAFAFA"
  surface-1: "#FFFFFF"
  surface-2: "#F2F2F2"
  surface-3: "#E6E6E6"
  ink: "#111111"
  ink-soft: "#2A2A2A"
  ink-muted: "#5A5A5A"
  ink-faint: "#8A8A8A"
  line: "#E7E7E7"
  line-strong: "#CFCFCF"
  dark-raised: "#1A1A1A"
  dark-line: "#2E2E2E"
  on-dark-muted: "#A3A3A3"
  tie-accent: "#A6C23F"
  tie-deep: "#4D6112"
  tie-soft: "#F2F7E2"
  danger: "#B42318"
  danger-soft: "#FBEAE8"
  warning: "#A15C07"
  warning-soft: "#FBF2E1"
  info: "#4B5563"
typography:
  display:
    fontFamily: "Manrope, Helvetica Neue, Arial, sans-serif"
    fontSize: "2rem"
    fontWeight: 600
    lineHeight: 1.05
    letterSpacing: "-0.035em"
  headline:
    fontFamily: "Manrope, Helvetica Neue, Arial, sans-serif"
    fontSize: "1.5rem"
    fontWeight: 600
    lineHeight: 1.15
    letterSpacing: "-0.03em"
  title:
    fontFamily: "Manrope, Helvetica Neue, Arial, sans-serif"
    fontSize: "1.125rem"
    fontWeight: 600
    lineHeight: 1.25
    letterSpacing: "-0.02em"
  body:
    fontFamily: "Manrope, Helvetica Neue, Arial, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 400
    lineHeight: 1.55
    letterSpacing: "0em"
  body-dense:
    fontFamily: "Manrope, Helvetica Neue, Arial, sans-serif"
    fontSize: "0.8125rem"
    fontWeight: 400
    lineHeight: 1.5
    letterSpacing: "0em"
  label:
    fontFamily: "Manrope, Helvetica Neue, Arial, sans-serif"
    fontSize: "0.6875rem"
    fontWeight: 600
    lineHeight: 1.3
    letterSpacing: "0.06em"
  data:
    fontFamily: "Azeret Mono, SFMono-Regular, Consolas, monospace"
    fontSize: "0.8125rem"
    fontWeight: 500
    lineHeight: 1.4
    letterSpacing: "0em"
  metric:
    fontFamily: "Azeret Mono, SFMono-Regular, Consolas, monospace"
    fontSize: "1.375rem"
    fontWeight: 600
    lineHeight: 1.2
    letterSpacing: "-0.02em"
  ratio:
    fontFamily: "Azeret Mono, SFMono-Regular, Consolas, monospace"
    fontSize: "3rem"
    fontWeight: 500
    lineHeight: 1
    letterSpacing: "-0.04em"
rounded:
  small: "6px"
  control: "8px"
  panel: "14px"
  pill: "999px"
spacing:
  1: "4px"
  2: "8px"
  3: "12px"
  4: "16px"
  5: "20px"
  6: "24px"
  8: "32px"
  10: "40px"
components:
  button-primary:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.surface-0}"
    rounded: "{rounded.control}"
    padding: "9px 16px"
    height: "36px"
  button-secondary:
    backgroundColor: "{colors.surface-1}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    padding: "9px 16px"
    height: "36px"
  input:
    backgroundColor: "{colors.surface-1}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    padding: "9px 12px"
    height: "38px"
  panel:
    backgroundColor: "{colors.surface-1}"
    textColor: "{colors.ink}"
    rounded: "{rounded.panel}"
    padding: "20px"
  panel-dark:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.surface-0}"
    rounded: "{rounded.panel}"
    padding: "24px"
  nav-item:
    backgroundColor: "transparent"
    textColor: "{colors.ink-muted}"
    rounded: "{rounded.control}"
    padding: "9px 12px"
    height: "40px"
  nav-item-active:
    backgroundColor: "{colors.ink}"
    textColor: "{colors.surface-0}"
    rounded: "{rounded.control}"
    padding: "9px 12px"
    height: "40px"
  table-header:
    backgroundColor: "{colors.surface-0}"
    textColor: "{colors.ink-muted}"
    padding: "10px 14px"
---

# Design System: FORSETI Dashboard

## Overview

**Creative North Star: "The Exact Instrument"**

FORSETI adalah instrumen kerja untuk angka yang harus bisa dipertanggungjawabkan. Permukaannya tenang dan hampir seluruhnya netral: bidang near-white, panel putih beraturan rambut, dan satu bidang ink-hitam sebagai penyeimbang. Warna hanya muncul ketika ia membawa arti: satu aksen olive asam untuk state yang sudah cocok (tied), warna bahaya/peringatan untuk exception, dan tidak ada dekorasi lain.

Arah ini menggantikan dunia lama "ledger room" sepenuhnya. Tidak ada kertas hangat, hijau tua, atau kostum buku besar. Tidak ada template admin biru, gradient, glassmorphism, glow, atau kartu mengambang. Mode Operate tetap menentukan struktur: navigasi, kontrol, tabel, dan pola halaman adalah pola web app yang dikenal; dunia visual hanya menyumbang type, palette, density, dan satu signature move.

Signature move-nya adalah **tie mark**: titik atau cincin olive yang menandai state tied/verified, muncul di tombol primary, status, progress pencocokan, dan angka besar di panel gelap **Posisi rekonsiliasi**. Momen yang diingat setelah satu viewport adalah panel gelap dengan angka match rate besar dan pembanding tiga lapis di sebelahnya.

**Key Characteristics:**

- Near-white neutral scale dengan hairline border; ink-hitam dipakai untuk panel counterweight, tombol primary, dan nav aktif.
- Satu aksen olive (`tie-accent`) yang hanya berarti tied/verified; teks sukses memakai `tie-deep`.
- Manrope untuk UI dan Azeret Mono untuk angka, nominal, ID, kode, dan timestamp.
- Panel radius 14px, kontrol radius 8px, border 1px; bayangan hanya untuk overlay.
- Density operasional: tabel rapat tapi bernapas, label jelas, angka tabular rata kanan.
- Semua state (loading, empty, error, forbidden, sukses, sibuk) tampil dalam bahasa visual yang sama.

## Colors

Palet adalah skala netral yang dingin dan bersih dengan satu aksen olive yang jarang muncul. Warna state hanya untuk makna; tidak ada warna yang dipakai sebagai hiasan.

### Primary
- **Instrument Ink** (`ink`): teks utama, tombol primary, nav aktif, dan latar panel gelap Posisi rekonsiliasi. Ini satu-satunya "warna kuat" di surface terang.
- **Ink Soft** (`ink-soft`): hover tombol primary dan permukaan gelap yang sedikit terangkat.

### Secondary
- **Tie Olive** (`tie-accent`): titik status tied/verified, cincin pada tombol primary, isi progress pencocokan, highlight data pada chart gelap. Tidak pernah dipakai sebagai teks di atas surface terang.
- **Tie Deep** (`tie-deep`): teks atau label sukses di atas surface terang, serta ikon state tied bila perlu kontras.
- **Tie Soft** (`tie-soft`): latar halus untuk baris terpilih atau penanda tied yang butuh bidang, tidak untuk panel besar.

### Neutral
- **Surface 0** (`surface-0`): latar aplikasi dan latar header tabel.
- **Surface 1** (`surface-1`): panel, tabel, input, dan dialog.
- **Surface 2** (`surface-2`): isian tenang, hover baris/ikon, skeleton ringan, latar chip netral.
- **Surface 3** (`surface-3`): skeleton, track progress, state disabled.
- **Ink Muted** (`ink-muted`): teks sekunder, caption, label tabel, helper text; semua teks bermakna minimal memakai warna ini atau lebih gelap.
- **Ink Faint** (`ink-faint`): hanya untuk ikon dekoratif atau teks disabled; jangan untuk body, label tabel, atau placeholder.
- **Line** (`line`): hairline divider dan border panel.
- **Line Strong** (`line-strong`): border input, tombol outlined, dan pemisah yang perlu lebih tegas.
- **On-dark Muted** (`on-dark-muted`): teks sekunder di atas panel ink.
- **Dark Raised** (`dark-raised`) dan **Dark Line** (`dark-line`): permukaan dan divider di dalam panel ink.

### Tertiary (state)
- **Danger** (`danger`) dan **Danger Soft** (`danger-soft`): exception kritikal/terlambat SLA, error validasi, aksi destruktif.
- **Warning** (`warning`) dan **Warning Soft** (`warning-soft`): severity high, approval menunggu, peringatan yang butuh perhatian.
- **Info** (`info`): state netral informatif, tidak memakai biru.

**The Neutral Ground Rule.** Minimal 90% layar adalah skala netral. Warna hanya boleh muncul untuk state, data, seleksi, dan signature move; tidak ada gradient, glow, color wash, atau latar dekoratif.

**The One Tie Rule.** Olive hanya menandai sesuatu yang sudah cocok/terverifikasi atau menjadi cincin aksi primary. Olive tidak boleh menjadi dekorasi, highlight acak, atau teks di atas latar terang; untuk teks pakai `tie-deep`.

**The Meaning-Only Rule.** Danger, warning, dan info hanya untuk state yang benar-benar membawa arti tersebut. Jangan memakai merah untuk emphasis dekoratif atau olive untuk "branding" di area yang tidak berhubungan dengan pencocokan.

## Typography

**Display Font:** Manrope (fallback Helvetica Neue, Arial, sans-serif)
**Body Font:** Manrope
**Label/Mono Font:** Azeret Mono (fallback SFMono-Regular, Consolas, monospace)

**Character:** Manrope memberi bentuk geometris yang tenang dan modern pada UI yang padat; Azeret Mono memberi bobot pengukuran pada angka dan identitas tanpa terasa seperti terminal. Keduanya di-host lewat `next/font`.

### Hierarchy
- **Display** (600, `display`): pernyataan dashboard dan headline login; maksimal dua baris di desktop.
- **Headline** (600, `headline`): judul halaman di dalam konten (h2), misalnya "Ringkasan operasional", "Queue exception", "Periods".
- **Title** (600, `title`): judul panel dan seksi, misalnya "Perlu perhatian", "Run terakhir", "Merchant".
- **Body** (400, `body` / `body-dense`): paragraf penjelas, isi form, sel tabel. Teks panjang dibatasi 65–75ch.
- **Label** (600, `label`, uppercase, tracking 0.06em): label metrik, header tabel, label grup field. Bukan kicker di atas judul halaman.
- **Data** (500, `data`, tabular): nominal, ID, kode alasan, tanggal/waktu, hash, payload JSON. Nominal selalu rata kanan; angka selalu `font-variant-numeric: tabular-nums`.
- **Metric** (600, `metric`, tabular): nilai utama pada metric strip dan fakta ringkasan.
- **Ratio** (500, `ratio`, tabular): hanya untuk angka utama panel gelap Posisi rekonsiliasi.

### Named Rules
**The Mono-for-Measure Rule.** Azeret Mono hanya untuk angka, nominal, ID, kode, tanggal/waktu, hash, JSON, dan data terukur. Jangan memakai mono untuk body copy, judul, atau tombol; mono adalah alat ukur, bukan kostum teknis.

**The No-Kicker Rule.** Tidak ada eyebrow, kicker, atau label kecil di atas judul halaman. Judul langsung memulai hierarki; hapus label yang tidak menambah informasi.

**The Tabular Rule.** Semua angka finansial, persentase, jumlah, dan tanggal di kolom/tabel memakai numeral tabular dan perataan yang konsisten. Nominal rata kanan; teks rata kiri.

## Layout

Spatial grammar-nya adalah grid web app yang lapang: rail navigasi terang di kiri, konten di kanan, dan panel-panel putih yang dipisahkan hairline. Density tinggi di tabel dan angka, tetapi jarak antar-seksi cukup untuk memisahkan tugas.

### Shell
- **Rail (≥1200px):** 212px, sticky setinggi viewport, latar `surface-0` dengan border kanan `line`. Wordmark FORSETI di atas, daftar navigasi di bawahnya, dan blok konteks organisasi + GMT+7 di kaki rail.
- **Topbar (semua ukuran):** 60px sticky, latar `surface-0` dengan hairline bawah, tanpa shadow. Kiri: tombol menu mobile dan nama seksi aktif; kanan: chip organisasi, GMT+7, dan menu user (nama, role, avatar inisial).
- **Konten:** lebar maksimal 1480px, padding horizontal 20px (mobile), 28px (tablet), 32px (desktop); padding atas 20–28px; jarak antar-seksi 24–32px.
- **Drawer mobile:** panel terang 280px dari kiri, nav 44px touch target, tombol tutup jelas; tidak memakai latar gelap lama.
- **Skip link:** "Lewati ke konten utama" muncul saat fokus, memakai border ink dan latar `surface-1`.

### Page Patterns
- **Header halaman:** judul h2 + satu kalimat penjelas (maks 65ch) + aksi utama di kanan. Tanpa eyebrow. Aksi utama memakai tombol hitam dengan cincin olive; aksi sekunder outlined hairline.
- **Dashboard:** header dengan aksi "Buka exception" → metric strip 5 sel putih → panel putih tiga lapis bersebelahan dengan panel gelap Posisi rekonsiliasi → grid "Perlu perhatian" dan "Run terakhir" → "Exception terbaru" (tabel) → "Ingestion terbaru".
- **List pages** (Exceptions, Approvals, Ingestion, Runs, Periods, Audit): header → filter bar dalam panel putih → tabel/daftar dalam panel putih → footer jumlah data dan pagination. Filter tidak mengambang sebagai kartu terpisah.
- **Detail pages** (Exception detail, Import detail, Run summary): tautan kembali → judul + status + nominal → fact strip putih → panel konten. Dua kolom hanya dipakai bila panel samping benar-benar independen; di mobile selalu satu kolom.
- **Reports:** header + aksi export → tab seksi → filter bar → ringkasan angka/panel gelap bila ada angka utama → tabel/chart per seksi.
- **Settings:** header → tab seksi → panel-panel form per grup. Setiap panel punya judul, penjelasan singkat, grid field, dan aksi simpan di akhir form. Aksi sensitif (API key, organisasi) memakai dialog konfirmasi.
- **Login:** layar terbagi dua di desktop. Panel kiri ink-hitam dengan wordmark, pernyataan "Rekonsiliasi tiga lapis, tanpa menebak.", dan tiga lapis dengan tie mark; kanan `surface-0` dengan panel form putih maksimal 420px. Di mobile panel kiri disembunyikan dan wordmark tampil di atas form.
- **Error / 404:** panel putih terpusat di atas `surface-0`, judul jelas, penjelasan pemulihan, dan aksi "Coba lagi" / "Kembali ke dashboard".

Setiap surface mengikuti pola di atas dengan judul, label, URL, dan perilaku yang sudah ada di produk. Jangan menambah filter global atau kontrol yang tidak ada di API.

### Responsive
- **Breakpoint:** xs < 600px, sm 600–899px, md 900–1199px, lg ≥ 1200px.
- **Metric strip:** 5 kolom di desktop; 2 kolom + sel terakhir full-width di tablet/mobile.
- **Panel tiga lapis:** 3 kolom di desktop; 1 kolom bertumpuk dengan divider horizontal di bawah md.
- **Grid dua kolom** (attention/runs, detail/side): turun menjadi satu kolom di bawah lg.
- **Tabel:** selalu dapat di-scroll horizontal di layar sempit; jangan menyembunyikan kolom data. Aksi baris tetap terlihat, bukan hover-only.
- **Form/filter:** grid 2–6 kolom di desktop, 2 kolom di tablet, 1 kolom di mobile; tombol aksi menjadi full-width di mobile bila barisnya sempit.
- **Touch:** target minimal 44×44px untuk tombol/tautan/ikon pada mobile; dialog memakai lebar `calc(100% - 32px)` dan padding 20px.

### Surface Map
- **Login (`/login`):** autentikasi dengan slug organisasi, email, password; pesan error 401/429 spesifik; fokus keyboard jelas.
- **Shell (`(app)`):** rail + topbar + menu user + logout; role hanya menampilkan navigasi yang diizinkan.
- **Dashboard (`/dashboard`):** posisi rekonsiliasi, tiga lapis, aging, run, exception terbaru, ingestion terbaru, state error/skeleton per seksi.
- **Queue exception (`/exceptions`):** filter layer/severity/status/tipe/assignee/sort di URL, cursor pagination, empty state dengan reset filter.
- **Detail exception (`/exceptions/[id]`):** ringkasan fakta, tiga sumber (Merchant/Provider/Bank), aksi assign, form resolusi/approval, reopen, evidence history; state read-only untuk role terbatas.
- **Approvals (`/approvals`):** filter entity/status, kartu approval dengan payload JSON, catatan keputusan, approve/reject.
- **Ingestion (`/ingestion`):** upload CSV/XLSX, filter status/source, tabel import, detail import + error rows, polling status in-progress.
- **Runs (`/runs`):** buat run (payment/settlement/bank), filter status/layer, tabel run, ringkasan run, rerun.
- **Periods (`/periods`):** buat periode, filter status, tabel periode, dialog tutup periode dan minta reopen dengan gate/approval.
- **Reports (`/reports`):** tab summary/settlement variance/bank status/exception aging, filter periode/provider/layer, export, chart dan tabel.
- **Audit (`/audit`):** filter entity/actor/action/tanggal, tabel audit immutable, cursor pagination.
- **Settings (`/settings`):** tab provider & bank, fee & reserve, rules & windows, API keys, organisasi; form per grup dengan izin role.
- **Error/404 (`/error`, `/not-found`):** halaman gagal muat dan halaman tidak ditemukan.

**The One Surface Rule.** Panel putih berada langsung di atas `surface-0`; jangan menumpuk kartu di dalam kartu. Pemisahan di dalam panel memakai hairline divider atau subjudul, bukan panel baru.

**The No-Side-Stripe Rule.** Jangan pernah menaruh bar berwarna di satu sisi rounded box sebagai penanda state. Pakai titik/status dot, label, border penuh, atau latar tint yang lembut.

## Elevation & Depth

Sistem ini datar saat diam. Kedalaman datang dari kontras permukaan (`surface-0` vs `surface-1` vs `ink`) dan border hairline 1px, bukan dari bayangan. Tidak ada shadow pada panel, tabel, tombol, atau input. Satu-satunya bayangan adalah lift overlay untuk menu, dialog, dan drawer: `0 12px 32px rgba(17, 17, 17, 0.10)` untuk menu dan `0 18px 48px rgba(17, 17, 17, 0.12)` untuk dialog. Backdrop dialog memakai `rgba(17, 17, 17, 0.40)` tanpa blur.

Panel Posisi rekonsiliasi terasa "lebih berat" karena tonal kontras (ink di atas near-white), bukan karena bayangan atau glow.

**The Hairline Rule.** Di permukaan terang, kedalaman = hairline + kontras permukaan. Jangan menambah border dan shadow sekaligus pada elemen yang sama.

**The Overlay-Only Lift Rule.** Shadow hanya untuk elemen yang benar-benar mengambang di atas konten (menu, dialog, drawer). Jika elemen tidak menutupi konten lain, ia tidak punya shadow.

## Shapes

Bahasa bentuknya tegas dan sederhana: panel `14px`, kontrol `8px`, badge kecil `6px`, dan lingkaran penuh hanya untuk avatar atau titik status. Tombol dan input tidak berbentuk pill. Border selalu 1px dan penuh; tidak ada sudut terpotong, tidak ada decorative clip-path, tidak ada garis aksen satu sisi.

Focus ring adalah outline 2px solid `ink` dengan offset 2px di surface terang; di atas panel gelap memakai `surface-0`. Focus ring tidak boleh dihapus atau dikalahkan shadow.

**The Shape Hierarchy Rule.** Radius mencerminkan skala: panel lebih bulat daripada kontrol, kontrol lebih bulat daripada badge. Jangan memberi radius besar yang sama pada semua elemen.

**The Visible Focus Rule.** Setiap elemen interaktif yang dapat dicapai keyboard harus menampilkan focus ring 2px dengan offset. Gunakan `:focus-visible` dan `.Mui-focusVisible`, bukan outline yang disembunyikan.

## Components

### Page Header
- **Struktur:** judul h2 (Headline; Dashboard memakai Display), satu kalimat penjelas `ink-muted`, dan area aksi di kanan. Di mobile, aksi turun ke bawah judul.
- **Aturan:** tanpa eyebrow/kicker; jarak bawah 24px sebelum konten.

### Buttons & Links
- **Shape:** radius 8px, tinggi minimal 36px di desktop (44px di mobile), padding horizontal 16px, `text-transform: none`.
- **Primary:** latar `ink`, teks `surface-0`, dengan cincin olive 8px (border 2px `tie-accent`) di kiri label sebagai signature move. Hover `ink-soft`; disabled memakai `surface-3` dengan teks `ink-muted`.
- **Secondary:** latar `surface-1`, border 1px `line-strong`, teks `ink`; hover border `ink` + latar `surface-2`.
- **Text/Ghost:** tanpa border/latar, teks `ink`; hover `surface-2`.
- **Destructive:** outlined `danger` untuk reject/reopen; aksi destruktif yang perlu penekanan boleh contained `danger`.
- **Loading:** tombol menampilkan spinner kecil dan mempertahankan lebar; label busy tetap deskriptif ("Memeriksa kredensial...", "Menyimpan...").
- **Icon button:** 36×36px (44×44px mobile), radius 8px, hover `surface-2`.
- **Links:** tautan tabel memakai teks ink dengan underline tipis `line-strong` yang menguat saat hover; "Lihat semua →" memakai teks 12px semibold ink. Tautan dalam kalimat memakai underline.

### Inputs, Selects & Forms
- **Shape:** radius 8px, tinggi 38–40px di desktop (44px di mobile; textarea mengikuti baris), latar `surface-1`, border 1px `line-strong`.
- **Focus:** border 2px `ink`, label `ink`.
- **Label & helper:** label 13px `ink-muted`; helper/error 12px; error memakai `danger` dan pesan yang menyebut masalah + pemulihan.
- **Select/Menu:** menu radius 12px, border `line`, shadow overlay menu; item 36–40px, hover `surface-2`.
- **Form layout:** grid 2 kolom di desktop, 1 kolom di mobile; jarak antar-field 16px; grup field dalam panel putih; tombol submit di akhir, aksi sekunder di sebelahnya.
- **Read-only/disabled:** latar `surface-2`, teks `ink-muted`, tanpa focus ring.

### Panels & Dark Position Panel
- **Panel putih:** radius 14px, latar `surface-1`, border 1px `line`, padding 20px (24px untuk panel utama). Tanpa shadow.
- **Panel gelap (signature):** latar `ink`, teks `surface-0`, radius 14px, padding 24px; divider `dark-line`; teks sekunder `on-dark-muted`. Memuat label "Posisi rekonsiliasi", angka match rate besar (`ratio`) dengan tie mark olive, progress pencocokan setinggi 6px dengan isi `tie-accent`, dan baris ringkas Pending/Exception/Bank awaiting (Expected dan Matched sudah dibaca di metric strip).
- **Layer panel putih:** satu panel berisi tiga blok (Payment, Settlement, Bank) dipisahkan hairline vertikal di desktop dan horizontal di mobile; setiap blok memuat status dot open exception, metrik utama, dan tautan ke laporan/exception.
- **Nested content:** jangan membuat panel di dalam panel; gunakan divider, subjudul, atau latar `surface-0` untuk blok kode/JSON.

### Metric Strip
- **Struktur:** satu panel putih dengan 5 sel berbagi hairline; label `label` uppercase `ink-muted`, nilai `metric`, catatan 12px `ink-muted`.
- **Responsif:** 5 kolom → 2 kolom + sel terakhir penuh di bawah md.
- **Emphasis:** hanya nilai yang benar-benar merupakan jumlah exception yang boleh memakai `danger`; angka lain tetap ink.

### Data Table
- **Container:** panel putih radius 14px, border `line`, overflow horizontal; header latar `surface-0`; header label 11px uppercase `ink-muted` dengan sort label yang jelas.
- **Rows:** padding 10–12px vertikal (dense) / 14px; hairline bawah `line`; hover `surface-0`; tanpa zebra; baris terpilih memakai `tie-soft` bila ada.
- **Cells:** teks 13px; nominal rata kanan memakai `data`; ID/kode/timestamp memakai mono; status memakai `StatusDot`; aksi baris selalu terlihat (tautan teks atau tombol kecil outlined, tinggi minimal 28–32px di desktop, 36–44px di mobile).
- **Empty/loading/error:** skeleton mengikuti kolom tabel; empty state menjelaskan penyebab (filter aktif vs belum ada data) dan memberi aksi reset; error state dengan tombol "Coba lagi".
- **Pagination:** footer hairline dengan teks jumlah data di kiri dan tombol Sebelumnya/Berikutnya di kanan; state disabled jelas.

### Filter Bar
- **Struktur:** panel putih dengan grid field responsif: input teks, select, sort, lalu tombol "Terapkan" (primary) dan "Reset" (text).
- **Perilaku:** filter yang diterapkan tercermin di URL; draft tidak mengubah data sampai Terapkan; label dan placeholder spesifik ("contoh: amount_mismatch").
- **Mobile:** satu kolom; tombol menerapkan full-width; tinggi field 44px.

### Status, Tie Mark & Alerts
- **StatusDot:** titik 7px + label 12–13px; tone netral `ink-faint`, sukses `tie-accent` (label tetap terbaca), warning `warning`, danger `danger`, info `info`. Jangan mengandalkan warna saja; label selalu ada.
- **TieMark:** cincin olive 10–12px (stroke 2px) dipakai pada tombol primary, panel gelap, dan indikator tied/verified; bukan pengganti label.
- **Alerts/notice:** panel radius 8px dengan border 1px `currentColor`/tone, latar `danger-soft`, `warning-soft`, `surface-2`, atau `tie-soft`; ikon kecil + teks; tombol pemulihan bila relevan.
- **Forbidden notice:** panel putih dengan pesan role yang jelas, tanpa menyembunyikan alasan.

### Tabs, Dialog & Menu
- **Tabs:** garis bawah hairline, indikator 2px `ink`, label tab 13px `ink-muted`; tab aktif `ink` semibold. Scrollable di mobile dengan tombol gulir bawaan.
- **Dialog:** radius 14px, border `line`, shadow overlay, title 18px, body `ink-muted`, aksi kanan bawah (Batal text, aksi utama contained). Dipakai hanya untuk tugas yang butuh interrupt/protected focus: konfirmasi tutup periode, reopen, hapus/rotasi API key, atau konfirmasi destruktif lain.
- **Menu:** radius 12px, border `line`, shadow overlay; item 36–40px; item user menampilkan nama, email, organisasi, role.

### Navigation
- **Rail:** wordmark "FORSETI" Manrope 700 17px dengan tracking -0.03em; item nav 40px di desktop (44px di drawer mobile), ikon 18px + label 13px, radius 8px, default `ink-muted`, hover `surface-2`, active pill `ink` dengan teks/ikon `surface-0`. Item non-aktif tetap tenang, tanpa border.
- **Konteks organisasi:** blok kecil di kaki rail dengan border hairline, slug organisasi dan "GMT+7"; di topbar tampil sebagai chip netral (tersembunyi di xs).
- **Topbar:** judul seksi aktif (h1) tetap menjadi penanda orientasi; di mobile tampil bersama tombol menu. Menu user menampilkan inisial dalam lingkaran 28px di mobile.
- **Drawer:** rail yang sama di dalam Drawer terang; tombol tutup di kanan atas; focus trap dan Escape berfungsi.

### Signature: Tie Progress & Dark Position
- Progress pencocokan di panel gelap memakai track `dark-line` dan isi `tie-accent`, tinggi 6px, `role="progressbar"` dengan `aria-valuenow`; animasi mengisi sekali dari 0 ke nilai saat mount (240ms), dan langsung tampil penuh bila `prefers-reduced-motion: reduce`.
- Angka match rate besar memakai `ratio` dengan `font-variant-numeric: tabular-nums`; jangan dibungkus kartu lain.

### Charts & Mini Bars
- Horizontal bar chart accessible: label di kiri, track netral, isi memakai `tie-accent` untuk sukses/completed, `warning` untuk completed_with_errors, `danger` untuk failed, `info`/netral untuk state lain; nilai mono di kanan; `role="img"` + `aria-label` per bar.
- Tidak ada sparkline dekoratif, progress ring, atau chart tanpa data nyata.

### Feedback States
- **Loading:** skeleton sesuai bentuk konten (bukan spinner di tengah halaman); progress bar tipis 3px untuk refetch; tombol busy mempertahankan label.
- **Empty:** pesan singkat yang menjelaskan apa yang belum ada dan langkah berikutnya; aksi reset/upload/buat bila relevan.
- **Error:** `QueryErrorNotice` panel putih dengan pesan spesifik + tombol "Coba lagi"; error validasi inline di field; form-level alert di atas tombol submit.
- **Forbidden:** `ForbiddenNotice` menjelaskan role yang dibutuhkan tanpa jargon.
- **Read-only:** alert info untuk admin pada detail exception.

### Motion
- Durasi 160ms untuk hover/focus/state kecil, 240ms untuk buka/tutup overlay dan progress fill, easing `cubic-bezier(0.2, 0, 0, 1)`.
- Satu authored moment: pengisian progress tie di panel gelap saat dashboard tampil; tidak ada entrance berulang di setiap seksi, tidak ada page transition, tidak ada parallax/glow.
- Hormati `prefers-reduced-motion: reduce`: matikan transisi progress/animation.

## Do's and Don'ts

### Do:
- **Do** mulai setiap halaman dengan judul dan satu kalimat penjelas yang spesifik; tempatkan aksi utama di kanan sebagai tombol hitam dengan cincin olive.
- **Do** gunakan panel putih di atas `surface-0` dengan border 1px `line`; pakai divider hairline di dalam panel, bukan panel bersarang.
- **Do** gunakan `ink-muted` untuk teks sekunder dan label tabel; `ink-faint` hanya untuk ikon dekoratif atau disabled.
- **Do** pakai Azeret Mono untuk nominal, persentase, ID, kode, timestamp, dan payload JSON; nominal rata kanan dan tabular.
- **Do** pakai olive hanya untuk tied/verified dan cincin aksi primary; untuk teks sukses di latar terang pakai `tie-deep`.
- **Do** tampilkan state loading (skeleton), empty (penyebab + aksi), error (pesan + Coba lagi), forbidden, dan read-only di semua alur.
- **Do** pertahankan label, URL/filter, RBAC, kontrak API, dan semantics/aria yang sudah diuji; jangan mengubah perilaku produk saat mengganti visual.
- **Do** pastikan tabel dapat di-scroll horizontal di mobile, aksi baris selalu terlihat, dan target sentuh minimal 44px.
- **Do** pakai focus ring 2px ink (atau surface-0 di panel gelap) dengan offset 2px; hormati reduced motion.

### Don't:
- **Don't** memakai gradient, glow, glassmorphism, backdrop blur, noise texture, atau shadow di panel/tombol/input yang diam.
- **Don't** memakai olive sebagai teks di atas latar terang atau sebagai dekorasi tanpa makna tied/verified.
- **Don't** memakai bar berwarna di satu sisi rounded box, zebra stripe, atau border + shadow sekaligus pada elemen yang sama.
- **Don't** menaruh eyebrow/kicker di atas judul halaman, nomor seksi dekoratif, atau label uppercase yang hanya mengulang judul.
- **Don't** memakai pill untuk semua elemen; radius mengikuti hierarki (panel 14px, kontrol 8px, badge 6px).
- **Don't** membuat kartu di dalam kartu, KPI card mengambang dengan shadow, atau template admin biru.
- **Don't** menggunakan warna state untuk emphasis dekoratif atau menyembunyikan informasi penting di balik hover.
- **Don't** memakai font selain Manrope dan Azeret Mono; jangan kembali ke IBM Plex, Roboto, atau default MUI blue.
- **Don't** mengarang angka, klaim, atau data demo; semua angka berasal dari API dan format yang sudah ada.
- **Don't** menghapus atau mengganti label/role/aria yang dipakai test atau pengguna tanpa alasan perilaku yang jelas.
